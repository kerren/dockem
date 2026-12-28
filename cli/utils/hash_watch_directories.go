package utils

import (
	"path/filepath"
	"sort"
)

// HashWatchDirectories hashes the given list of directories and returns a
// combined hash. It sorts the list of watch directories before hashing to
// guarantee consistency, and returns an error if a directory does not exist.
//
// Each directory is filtered by its OWN .dockerignore (when respectDockerignore
// is set) plus the --exclude patterns. The build directory's .dockerignore must
// not be used here: its patterns are relative to the build directory, so an
// allowlist such as "*" + "!src" would exclude everything in a watched library
// and changes to it would go unnoticed.
func HashWatchDirectories(watchDirectories []string, respectDockerignore bool, exclude []string, open openFunc) (string, error) {
	finalHash := ""
	if len(watchDirectories) > 0 {
		// Compare cleaned paths so that "./libs" and "libs" sort the same way.
		sort.Slice(watchDirectories, func(i, j int) bool {
			return filepath.Clean(watchDirectories[i]) < filepath.Clean(watchDirectories[j])
		})

		for _, directory := range watchDirectories {
			ignoreFile := ""
			if respectDockerignore {
				ignoreFile = filepath.Join(directory, ".dockerignore")
			}
			excludePatterns, ignoreError := ReadIgnorePatterns(ignoreFile, exclude)
			if ignoreError != nil {
				return "", ignoreError
			}
			directoryHash, err := HashDirectory(directory, excludePatterns, open)
			if err != nil {
				LogError("An error ocurred when hashing the watch directories, please ensure they all exist, they are listed as follows:\n")
				for _, dir := range watchDirectories {
					LogInfo("%s", dir+"\n")
				}
				return "", err
			}
			finalHash += directoryHash
		}
		return finalHash, nil
	}
	return "", nil
}
