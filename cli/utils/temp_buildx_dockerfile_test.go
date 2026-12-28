package utils

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTempBuildxDockerfileOnlyWhenPatternsDiffer: buildx gets the user's own
// Dockerfile whenever it would arrive at the hashed patterns by itself.
func TestTempBuildxDockerfileOnlyWhenPatternsDiffer(t *testing.T) {
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "api.Dockerfile", "FROM scratch")
	writeFileForHashTest(t, dir, ".dockerignore", "dist\n")
	params := BuildDockerImageParams{Directory: dir, DockerfilePath: filepath.Join(dir, "api.Dockerfile")}

	for _, tc := range []struct {
		name       string
		patterns   []string
		wantCopy   bool
		wantIgnore string
	}{
		{"same as .dockerignore", []string{"dist"}, false, ""},
		{"--exclude added", []string{"dist", "secret.txt"}, true, "# Written by dockem\ndist\nsecret.txt\n"},
		{"--no-respect-dockerignore", []string{}, true, "# Written by dockem\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, cleanup, err := TempBuildxDockerfile(params, tc.patterns)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if !tc.wantCopy {
				if got != params.DockerfilePath {
					t.Fatalf("got %s, want the original path", got)
				}
				return
			}
			if filepath.Base(got) != "api.Dockerfile" || filepath.Dir(got) == dir {
				t.Fatalf("got %s, want a same-named copy outside the build directory", got)
			}
			if content, _ := os.ReadFile(got); string(content) != "FROM scratch" {
				t.Errorf("copied Dockerfile = %q", content)
			}
			if content, _ := os.ReadFile(got + ".dockerignore"); string(content) != tc.wantIgnore {
				t.Errorf("ignore file = %q, want %q", content, tc.wantIgnore)
			}
			cleanup()
			if _, err := os.Stat(filepath.Dir(got)); !os.IsNotExist(err) {
				t.Errorf("cleanup left %s behind", filepath.Dir(got))
			}
		})
	}
}
