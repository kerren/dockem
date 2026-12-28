package utils

import (
	"io"
	"path/filepath"

	"golang.org/x/mod/sumdb/dirhash"
)

// HashWatchFiles Hashes the given list of files and returns a combined hash. It will sort the list of watch files before hashing to
// guarantee consistency. If a file does not exist it will throw an error.
//
// Each file is named in the hash by its path relative to baseDir (the build
// directory), not by the path that was passed in. Otherwise "./a", "a" and
// "/ci/workspace/a" would be three different builds.
func HashWatchFiles(watchFiles []string, baseDir string, open openFunc) (string, error) {

	if len(watchFiles) == 0 {
		return "", nil
	}

	paths := make(map[string]string, len(watchFiles))
	names := make([]string, 0, len(watchFiles))
	for _, file := range watchFiles {
		name := relativeToDirectory(baseDir, file)
		if _, seen := paths[name]; seen {
			continue
		}
		paths[name] = file
		names = append(names, name)
	}

	// Note: No need to sort the files as they are sorted in the Hash1 function
	watchFileHash, err := dirhash.Hash1(names, func(name string) (io.ReadCloser, error) {
		return open(paths[name])
	})
	metadataHash := ""
	if err == nil {
		metadataHash, err = hashFileMetadata(paths)
	}
	if err != nil {
		LogError("An error ocurred when hashing the watch files, please ensure they all exist, they are listed as follows:\n")
		for _, file := range watchFiles {
			LogInfo("%s", file+"\n")
		}
		return "", err
	}

	return watchFileHash + metadataHash, nil
}

// relativeToDirectory returns path relative to dir, with forward slashes. Where
// no relative path exists (another drive on Windows) it falls back to path.
func relativeToDirectory(dir, path string) string {
	absDir, dirErr := filepath.Abs(dir)
	absPath, pathErr := filepath.Abs(path)
	if dirErr != nil || pathErr != nil {
		return filepath.ToSlash(path)
	}
	relative, err := filepath.Rel(absDir, absPath)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(relative)
}
