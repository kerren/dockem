package utils

import (
	"os"
	"runtime"
)

// DefaultPlatform returns the platform a build without --platform is expected to
// produce. It feeds the image hash, so that an amd64 and an arm64 runner do not
// share one hash and copy each other's images.
//
// buildx honours DOCKER_DEFAULT_PLATFORM; the classic path does not. Otherwise
// this assumes the builder runs on the same architecture as dockem. Asking the
// daemon would be exact, but a cache hit must not need a running daemon. With a
// remote builder of another architecture, set --platform.
func DefaultPlatform(resolvedBuilder string) string {
	if platform := os.Getenv("DOCKER_DEFAULT_PLATFORM"); platform != "" && resolvedBuilder == "buildx" {
		return platform
	}
	return "linux/" + runtime.GOARCH
}
