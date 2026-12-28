package utils

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// These tests check the finished image hash of a whole BuildDockerImage run, so
// they cover how the inputs are wired together as well as how each is hashed.
// The image name is deliberately not a valid reference, so the run stops while
// parsing it, right after computing the hash and before touching the network.

func chdirForTest(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(previous) })
}

// newHashProject creates <tmp>/app with a Dockerfile, a package.json and a
// source file, makes it the working directory, and returns params to build it.
func newHashProject(t *testing.T) BuildDockerImageParams {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	writeFileForHashTest(t, dir, "Dockerfile", "FROM scratch\nCOPY src /src\n")
	writeFileForHashTest(t, dir, "package.json", `{"name": "app", "version": "1.0.0"}`)
	writeFileForHashTest(t, dir, "src/index.js", "one")
	chdirForTest(t, dir)
	return BuildDockerImageParams{
		Builder:             "docker",
		Directory:           "./",
		DockerfilePath:      "./Dockerfile",
		ImageName:           "NOT A VALID IMAGE",
		RespectDockerignore: true,
		VersionFile:         "./package.json",
	}
}

func imageHashOf(t *testing.T, params BuildDockerImageParams) string {
	t.Helper()
	buildLog, _ := BuildDockerImage(params)
	if buildLog.imageHash == "" {
		t.Fatal("the run stopped before computing an image hash")
	}
	return buildLog.imageHash
}

func TestImageHashIgnoresPathSpelling(t *testing.T) {
	params := newHashProject(t)
	params.WatchFile = []string{"src/index.js"}
	want := imageHashOf(t, params)

	absolute, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	params.Directory = absolute
	params.DockerfilePath = filepath.Join(absolute, "Dockerfile")
	params.WatchFile = []string{filepath.Join(absolute, "src", "index.js")}
	if got := imageHashOf(t, params); got != want {
		t.Errorf("absolute paths hash to %s, relative ones to %s", got, want)
	}
}

// The build directory's allowlist must not blind dockem to a watched library.
func TestImageHashSeesWatchedDirectoryDespiteAllowlist(t *testing.T) {
	params := newHashProject(t)
	params.WatchDirectory = []string{"../lib"}
	writeFileForHashTest(t, ".", ".dockerignore", "*\n!src\n")
	writeFileForHashTest(t, "../lib", "shared.js", "one")
	before := imageHashOf(t, params)

	writeFileForHashTest(t, "../lib", "shared.js", "two")
	if imageHashOf(t, params) == before {
		t.Errorf("changing a watched library did not change the hash")
	}
}

func TestImageHashDependsOnDefaultPlatform(t *testing.T) {
	params := newHashProject(t)
	unset := imageHashOf(t, params)

	params.Platform = []string{"linux/" + runtime.GOARCH}
	if imageHashOf(t, params) == unset {
		t.Errorf("an assumed platform must not share a hash with a requested one")
	}

	// Two runners of different architectures, seen through the environment
	// variable buildx reads its default from.
	installFakeDocker(t, 0)
	params.Platform = nil
	params.Builder = "buildx"
	t.Setenv("DOCKER_DEFAULT_PLATFORM", "linux/amd64")
	amd64 := imageHashOf(t, params)
	t.Setenv("DOCKER_DEFAULT_PLATFORM", "linux/arm64")
	if imageHashOf(t, params) == amd64 {
		t.Errorf("builds for two default platforms share a hash")
	}
}

func TestImageHashIgnoreVersion(t *testing.T) {
	params := newHashProject(t)
	lock := func(version, dependency string) string {
		return `{"name": "app", "version": "` + version + `", "packages": {"": {"version": "` + version +
			`"}, "node_modules/x": {"version": "` + dependency + `"}}}`
	}
	writeFileForHashTest(t, ".", "package-lock.json", lock("1.0.0", "5.0.0"))
	strict := imageHashOf(t, params)
	params.IgnoreVersion = true
	before := imageHashOf(t, params)

	writeFileForHashTest(t, ".", "package.json", `{"name": "app", "version": "1.0.1"}`)
	writeFileForHashTest(t, ".", "package-lock.json", lock("1.0.1", "5.0.0"))
	if imageHashOf(t, params) != before {
		t.Errorf("a version bump changed the hash despite IgnoreVersion")
	}
	params.IgnoreVersion = false
	if imageHashOf(t, params) == strict {
		t.Errorf("a version bump must still change the hash by default")
	}

	params.IgnoreVersion = true
	writeFileForHashTest(t, ".", "package-lock.json", lock("1.0.1", "5.0.1"))
	if imageHashOf(t, params) == before {
		t.Errorf("a dependency bump in the lock file did not change the hash")
	}
}

func TestBlankVersionTouchesOnlyTheVersion(t *testing.T) {
	in := "{\n  \"version\" : \"1.0.0\",\n  \"nested\": {\"version\": 2},\n  \"n\": 1\n}\n"
	want := strings.Replace(in, `"1.0.0"`, `""`, 1)
	got, err := blankVersion([]byte(in), false)
	if err != nil || string(got) != want {
		t.Errorf("blankVersion = %q, %v, want %q", got, err, want)
	}
	for _, invalid := range []string{"", "[]", `{"version": `} {
		if _, err := blankVersion([]byte(invalid), false); err == nil {
			t.Errorf("blankVersion(%q) returned no error", invalid)
		}
	}
}
