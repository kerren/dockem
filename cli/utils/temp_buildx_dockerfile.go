package utils

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TempBuildxDockerfile returns the --file path to give buildx so that it builds
// from exactly the files that were hashed.
//
// buildx has no flag for ignore patterns; it only reads ignore files. Without
// help it would know nothing about --exclude, --ignore-file or
// --no-respect-dockerignore, so an excluded file could change inside the image
// without changing the hash. It does give a <Dockerfile>.dockerignore beside the
// Dockerfile precedence over everything else, so when the patterns differ from
// what buildx would read by itself, this copies the Dockerfile to a temporary
// directory with the hashed patterns written beside it. The build context stays
// the real directory and nothing is written into it.
//
// When the patterns already match, the real path is returned and nothing is
// created. The returned cleanup is always safe to call.
func TempBuildxDockerfile(params BuildDockerImageParams, excludePatterns []string) (string, func(), error) {
	noop := func() {}

	buildxPatterns, err := ReadDockerignore(params.Directory, params.DockerfilePath, "", nil)
	if err != nil {
		return "", noop, err
	}
	if slices.Equal(buildxPatterns, excludePatterns) {
		return params.DockerfilePath, noop, nil
	}

	dockerfile, err := os.ReadFile(params.DockerfilePath)
	if err != nil {
		LogError("An error ocurred when trying to read the Dockerfile, please check your entry for %s\n", params.DockerfilePath)
		return "", noop, err
	}

	dir, err := os.MkdirTemp("", "dockem-dockerfile-")
	if err != nil {
		LogError("Unable to create a temporary directory for the Dockerfile. Please check the permissions of your system's temp directory.\n")
		return "", noop, err
	}
	cleanup := func() { os.RemoveAll(dir) }

	// The comment keeps the file from being empty, which still has to override
	// the context's .dockerignore when --no-respect-dockerignore is set.
	ignoreContent := "# Written by dockem\n" + strings.Join(excludePatterns, "\n") + "\n"

	// Keep the original file name, since buildx shows it in its output.
	dockerfilePath := filepath.Join(dir, filepath.Base(params.DockerfilePath))
	for path, content := range map[string][]byte{
		dockerfilePath:                   dockerfile,
		dockerfilePath + ".dockerignore": []byte(ignoreContent),
	} {
		if writeErr := os.WriteFile(path, content, 0o600); writeErr != nil {
			cleanup()
			LogError("Unable to write the temporary file %s. Please check the permissions of your system's temp directory.\n", path)
			return "", noop, writeErr
		}
	}
	return dockerfilePath, cleanup, nil
}
