package utils

import (
	"io"
	"os"
	"path/filepath"

	"github.com/moby/patternmatcher"
	"golang.org/x/mod/sumdb/dirhash"
)

// HashDirectory hashes the contents of dir, dropping every file that matches
// one of excludePatterns. It is an exclusion-aware replacement for
// dirhash.HashDir(dir, "", dirhash.Hash1): with an empty excludePatterns it
// produces a byte-identical hash, so builds that have not opted into
// .dockerignore handling see no change to their cache identity.
//
// The excludePatterns passed here MUST be the very same slice handed to
// TarBuildContext, so that the files that feed the hash are exactly the files
// streamed to the daemon. See ReadDockerignore, which computes that slice once.
//
// Two files are always retained regardless of the patterns:
//   - Dockerfile     - mirrors Docker, which never lets you ignore the
//     Dockerfile out of its own build.
//   - .dockerignore  - it defines what is included, so a change to it must
//     change the hash and invalidate the cache.
//
// Executable bits and symlink targets are folded in through hashFileMetadata,
// which adds nothing for a tree that has neither. A symlink whose target cannot
// be read as a file - it is broken, or it points at a directory - contributes
// only its target path, never contents. Docker likewise ships just the link, and
// a linked directory inside dir is hashed where it really lives.
//
// Files are read through open, which is osOpen unless --ignore-version is set
// (see openWithoutVersion).
func HashDirectory(dir string, excludePatterns []string, open openFunc) (string, error) {
	// Resolve dir itself first. The walk below does not follow symlinks, so a
	// build directory that IS a symlink would otherwise be treated as one link
	// with no files in it.
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}

	files, err := dirhash.DirFiles(dir, "")
	if err != nil {
		return "", err
	}

	matcher, err := patternmatcher.New(excludePatterns)
	if err != nil {
		return "", err
	}

	kept := make([]string, 0, len(files))
	metadata := make(map[string]string, len(files))
	for _, file := range files {
		if !isAlwaysHashed(file) {
			excluded, matchErr := matcher.MatchesOrParentMatches(file)
			if matchErr != nil {
				return "", matchErr
			}
			if excluded {
				continue
			}
		}

		fullPath := filepath.Join(dir, file)
		metadata[file] = fullPath

		// os.Stat follows links, so this is what the link resolves to.
		info, statErr := os.Stat(fullPath)
		if os.IsNotExist(statErr) {
			if _, lstatErr := os.Lstat(fullPath); os.IsNotExist(lstatErr) {
				// Not a broken link: the file vanished mid-walk.
				delete(metadata, file)
			}
			continue
		}
		if statErr != nil {
			return "", statErr
		}
		if info.IsDir() {
			continue
		}

		kept = append(kept, file)
	}

	// Joining dir here is exactly what dirhash.HashDir does internally (with an
	// empty prefix), which is what keeps the result byte-identical to it.
	contentHash, err := dirhash.Hash1(kept, func(name string) (io.ReadCloser, error) {
		return open(filepath.Join(dir, name))
	})
	if err != nil {
		return "", err
	}

	metadataHash, err := hashFileMetadata(metadata)
	if err != nil {
		return "", err
	}
	return contentHash + metadataHash, nil
}

// isAlwaysHashed reports whether a context-relative path is one of the two
// files that survive the ignore patterns no matter what.
func isAlwaysHashed(file string) bool {
	return file == "Dockerfile" || file == ".dockerignore"
}
