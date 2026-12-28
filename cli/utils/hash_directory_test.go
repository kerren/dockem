package utils

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/mod/sumdb/dirhash"
)

// These are pure unit tests: they operate entirely inside t.TempDir() and never
// touch a registry or need any credentials.

func writeFileForHashTest(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("failed to create parent dir for %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", rel, err)
	}
}

func hashOrFatal(t *testing.T, dir string, patterns []string) string {
	t.Helper()
	h, err := HashDirectory(dir, patterns, osOpen)
	if err != nil {
		t.Fatalf("HashDirectory(%q, %v) returned an unexpected error: %v", dir, patterns, err)
	}
	return h
}

// TestHashDirectoryMatchesDirhashWhenNoPatterns is the load-bearing guarantee
// for this rung: with no exclude patterns, and no executables or symlinks,
// HashDirectory must be byte-identical to the dirhash.HashDir call it replaces.
func TestHashDirectoryMatchesDirhashWhenNoPatterns(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "README.md", "readme")
	writeFileForHashTest(t, dir, "src/main.go", "package main")
	writeFileForHashTest(t, dir, "src/util/helper.go", "package util")
	writeFileForHashTest(t, dir, "Dockerfile", "FROM scratch")
	writeFileForHashTest(t, dir, ".dockerignore", "node_modules\n")

	want, err := dirhash.HashDir(dir, "", dirhash.Hash1)
	if err != nil {
		t.Fatalf("dirhash.HashDir failed: %v", err)
	}

	for _, patterns := range [][]string{nil, {}} {
		if got := hashOrFatal(t, dir, patterns); got != want {
			t.Fatalf("HashDirectory(dir, %v) = %q, want byte-identical to dirhash.HashDir = %q", patterns, got, want)
		}
	}
}

// TestHashDirectoryExcludedFileDoesNotChangeHash: a file that matches an exclude
// pattern must not feed the hash.
func TestHashDirectoryExcludedFileDoesNotChangeHash(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "app.go", "package app")

	patterns := []string{"*.log"}
	before := hashOrFatal(t, dir, patterns)

	writeFileForHashTest(t, dir, "debug.log", "noise")
	after := hashOrFatal(t, dir, patterns)

	if before != after {
		t.Fatalf("adding an excluded file changed the hash: before=%q after=%q", before, after)
	}
}

// TestHashDirectoryNonMatchingFileChangesHash: a file that does not match any
// pattern must feed the hash.
func TestHashDirectoryNonMatchingFileChangesHash(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "app.go", "package app")

	patterns := []string{"*.log"}
	before := hashOrFatal(t, dir, patterns)

	writeFileForHashTest(t, dir, "data.json", "{}")
	after := hashOrFatal(t, dir, patterns)

	if before == after {
		t.Fatalf("adding a non-excluded file did not change the hash: %q", before)
	}
}

// TestHashDirectoryNegationPatternReincludesFile: a trailing "!keep.txt"
// re-includes a file that an earlier "*.txt" would have excluded.
func TestHashDirectoryNegationPatternReincludesFile(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "keep.txt", "keep me")
	writeFileForHashTest(t, dir, "drop.txt", "drop me")

	patterns := []string{"*.txt", "!keep.txt"}
	base := hashOrFatal(t, dir, patterns)

	// drop.txt stays excluded, so editing it must not move the hash.
	writeFileForHashTest(t, dir, "drop.txt", "drop me differently")
	if got := hashOrFatal(t, dir, patterns); got != base {
		t.Fatalf("editing an excluded file changed the hash: base=%q got=%q", base, got)
	}

	// keep.txt is re-included by the negation, so editing it MUST move the hash.
	writeFileForHashTest(t, dir, "keep.txt", "keep me differently")
	if got := hashOrFatal(t, dir, patterns); got == base {
		t.Fatalf("editing a re-included file did not change the hash: %q", got)
	}
}

// TestHashDirectoryAlwaysKeepsDockerfileAndDockerignore: even a "*" pattern that
// would exclude everything leaves the Dockerfile and .dockerignore in the hash,
// and editing .dockerignore itself must change the hash.
func TestHashDirectoryAlwaysKeepsDockerfileAndDockerignore(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "Dockerfile", "FROM scratch")
	writeFileForHashTest(t, dir, ".dockerignore", "*")
	writeFileForHashTest(t, dir, "app.go", "package app")

	patterns := []string{"*"}
	base := hashOrFatal(t, dir, patterns)

	// A normal file is excluded by "*", so editing it must not move the hash.
	writeFileForHashTest(t, dir, "app.go", "package app // changed")
	if got := hashOrFatal(t, dir, patterns); got != base {
		t.Fatalf("editing an excluded file changed the hash: base=%q got=%q", base, got)
	}

	// Editing .dockerignore MUST move the hash - it defines what is included.
	writeFileForHashTest(t, dir, ".dockerignore", "*\n# changed\n")
	afterIgnore := hashOrFatal(t, dir, patterns)
	if afterIgnore == base {
		t.Fatalf("editing .dockerignore did not change the hash: %q", afterIgnore)
	}

	// Editing the Dockerfile MUST move the hash too.
	writeFileForHashTest(t, dir, "Dockerfile", "FROM scratch\n# changed\n")
	if got := hashOrFatal(t, dir, patterns); got == afterIgnore {
		t.Fatalf("editing the Dockerfile did not change the hash: %q", got)
	}
}

// symlinkForHashTest creates a symlink, skipping the test where that needs
// privileges.
func symlinkForHashTest(t *testing.T, target, link string) {
	t.Helper()
	os.Remove(link)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are unsupported on this platform: %v", err)
	}
}

// TestHashDirectorySymlinks: a broken link, or a link to a directory, must not
// abort the hash. Where any link points must feed it, because Docker copies the
// link itself into the image.
func TestHashDirectorySymlinks(t *testing.T) {
	for _, tc := range []struct{ name, first, second string }{
		{"broken", "missing-one", "missing-two"},
		{"directory", "dir-one", "dir-two"},
		{"file with identical content", "same-one.txt", "same-two.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFileForHashTest(t, dir, "dir-one/a.txt", "a")
			writeFileForHashTest(t, dir, "dir-two/a.txt", "a")
			writeFileForHashTest(t, dir, "same-one.txt", "same")
			writeFileForHashTest(t, dir, "same-two.txt", "same")
			link := filepath.Join(dir, "link")

			without := hashOrFatal(t, dir, nil)
			symlinkForHashTest(t, tc.first, link)
			first := hashOrFatal(t, dir, nil)
			symlinkForHashTest(t, tc.second, link)
			second := hashOrFatal(t, dir, nil)

			if first == without {
				t.Errorf("adding the link did not change the hash")
			}
			if first == second {
				t.Errorf("re-pointing the link did not change the hash")
			}
			if excluded := hashOrFatal(t, dir, []string{"link"}); excluded != without {
				t.Errorf("an excluded link still feeds the hash")
			}
		})
	}
}

// TestHashDirectoryThroughSymlinkedRoot: a build directory that is itself a
// symlink must hash its files, not just the link.
func TestHashDirectoryThroughSymlinkedRoot(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "a.txt", "a")
	link := filepath.Join(t.TempDir(), "root")
	symlinkForHashTest(t, dir, link)

	if got, want := hashOrFatal(t, link, nil), hashOrFatal(t, dir, nil); got != want {
		t.Fatalf("hash through a symlinked root = %q, want %q", got, want)
	}
}

// TestHashDirectoryExecutableBit: chmod +x changes the image, so it must change
// the hash. Bits that only reflect the umask of the checkout must not.
func TestHashDirectoryExecutableBit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no execute bit")
	}
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "entrypoint.sh", "#!/bin/sh")
	script := filepath.Join(dir, "entrypoint.sh")
	hashWithMode := func(mode os.FileMode) string {
		if err := os.Chmod(script, mode); err != nil {
			t.Fatal(err)
		}
		return hashOrFatal(t, dir, nil)
	}

	plain := hashWithMode(0o644)
	executable := hashWithMode(0o755)
	if plain == executable {
		t.Errorf("chmod +x did not change the hash")
	}
	if hashWithMode(0o664) != plain || hashWithMode(0o775) != executable {
		t.Errorf("a umask difference changed the hash")
	}
}
