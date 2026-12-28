package utils

import (
	"os"
	"strings"

	"github.com/moby/patternmatcher/ignorefile"
)

// ReadIgnorePatterns parses the ignore file at ignorePath and appends the
// --exclude patterns. An empty ignorePath, or a file that does not exist,
// contributes no patterns.
//
// The --exclude patterns go through the same parser as the file. They are handed
// to buildx inside an ignore file (see TempBuildxDockerfile), so they must mean
// the same thing here as they will once buildx has parsed them.
func ReadIgnorePatterns(ignorePath string, exclude []string) ([]string, error) {
	patterns := []string{}

	if ignorePath != "" {
		file, openErr := os.Open(ignorePath)
		if openErr != nil && !os.IsNotExist(openErr) {
			LogError("An error ocurred when trying to open the ignore file, please check that it exists and is readable. You specified %s as the ignore file\n", ignorePath)
			return nil, openErr
		}
		if openErr == nil {
			defer file.Close()
			parsed, parseErr := ignorefile.ReadAll(file)
			if parseErr != nil {
				LogError("An error ocurred when trying to parse the ignore file %s\n", ignorePath)
				return nil, parseErr
			}
			patterns = append(patterns, parsed...)
		}
	}

	parsedExclude, parseErr := ignorefile.ReadAll(strings.NewReader(strings.Join(exclude, "\n")))
	if parseErr != nil {
		LogError("An error ocurred when trying to parse the --exclude patterns, please check them: %v\n", exclude)
		return nil, parseErr
	}
	return append(patterns, parsedExclude...), nil
}
