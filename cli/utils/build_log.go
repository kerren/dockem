package utils

/**
 * This struct is used to save the process of the build and any variables as well.
 * I use this in testing to ensure that the expected outcomes are met.
 */
type BuildLog struct {
	baseImages          []string
	builder             string
	customDockerfile    bool
	customHost          bool
	dockerPassword      string
	dockerRegistry      string
	dockerUsername      string
	durationMs          int64
	excludePatterns     []string
	headCheckError      error
	headCheckSkipped    bool
	hashExists          bool
	hashedImageName     string
	ignoreFileOverride  bool
	imageHash           string
	localTag            string
	outputTags          []string
	platforms           []string
	respectDockerignore bool
	version             string
}
