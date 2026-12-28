package utils

import (
	"os"
	"path/filepath"
)

// ReadDockerignore resolves the single ignore/exclude pattern list that drives
// the build-directory hash (HashDirectory) AND what reaches the builder, on both
// build paths: the build-context tar (TarBuildContext) and the ignore file given
// to buildx (TempBuildxDockerfile). Computing it in one place is what keeps them
// in lock-step: if the hash and the build ever derived from different pattern
// lists, dockem would build something other than what it hashed, which is the
// worst failure this tool can have.
//
// The first of these that applies is read, then the --exclude patterns are
// appended:
//
//  1. ignoreFile, when --ignore-file is supplied
//  2. <dockerfilePath>.dockerignore, if it exists - BuildKit gives a
//     Dockerfile-specific ignore file precedence, so buildx would use it
//  3. .dockerignore at the root of contextDir
//
// A missing ignore file is not an error: it simply contributes no patterns.
func ReadDockerignore(contextDir string, dockerfilePath string, ignoreFile string, exclude []string) ([]string, error) {
	ignorePath := ignoreFile
	if ignorePath == "" {
		ignorePath = filepath.Join(contextDir, ".dockerignore")
		if dockerfilePath != "" {
			specific := dockerfilePath + ".dockerignore"
			if _, statErr := os.Stat(specific); statErr == nil {
				ignorePath = specific
			}
		}
	}
	return ReadIgnorePatterns(ignorePath, exclude)
}
