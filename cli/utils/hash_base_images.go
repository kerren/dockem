package utils

import (
	"context"
	"strings"

	"github.com/regclient/regclient"
	"github.com/regclient/regclient/types/ref"
)

// HashBaseImages resolves each image to the digest its tag points at right now
// and hashes the result, so that a republished base image (node:20 with a
// security patch, say) changes the hash. It uses HEAD requests, which Docker Hub
// does not count as pulls.
//
// A digest that cannot be resolved is an error, never skipped: skipping would
// give one build two different hashes depending on the registry's health.
func HashBaseImages(images []string, client *regclient.RegClient) (string, error) {
	if len(images) == 0 {
		return "", nil
	}

	var lines strings.Builder
	for _, image := range images {
		r, err := ref.New(image)
		if err != nil {
			LogError("An error ocurred when trying to parse the base image %s, please check the Dockerfile\n", image)
			return "", err
		}
		digest := r.Digest
		if digest == "" {
			manifest, headErr := client.ManifestHead(context.Background(), r, regclient.WithManifestRequireDigest())
			if headErr != nil {
				LogError("Unable to look up the base image %s for --watch-base-images. Please check that it exists and that you are authenticated to its registry.\n", image)
				return "", headErr
			}
			digest = manifest.GetDescriptor().Digest.String()
		}
		LogInfo("Watching the base image %s, currently at %s\n", image, digest)
		lines.WriteString(image + "@" + digest + "\n")
	}
	return "base:" + HashString(lines.String()), nil
}
