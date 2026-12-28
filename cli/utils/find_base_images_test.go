package utils

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func findBaseImagesIn(t *testing.T, content string, platforms ...string) ([]string, error) {
	t.Helper()
	dir := t.TempDir()
	writeFileForHashTest(t, dir, "Dockerfile", content)
	return FindBaseImages(filepath.Join(dir, "Dockerfile"), platforms)
}

func TestFindBaseImages(t *testing.T) {
	got, err := findBaseImagesIn(t, `# syntax=docker/dockerfile:1
ARG NODE=20 VARIANT="alpine"
ARG BASE=node:${NODE}-${VARIANT}
FROM --platform=$BUILDPLATFORM ${BASE} AS Build
ARG NODE=ignored-after-from
COPY --exclude=*.md --parents . .
RUN --mount=type=bind,from=tools:1,target=/t \
    make
FROM build AS test
FROM scratch
COPY --from=build /a /a
COPY --from=0 /b /b
COPY --from=nginx:1.27 /c /c
FROM agent:${TARGETARCH}
FROM nginx:1.27 AS nginx
`, "linux/amd64", "linux/arm64")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"agent:amd64", "agent:arm64", "nginx:1.27", "node:20-alpine", "tools:1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	if got, err := findBaseImagesIn(t, "ARG TAG\nFROM node:$TAG\n", "linux/amd64"); err == nil {
		t.Errorf("an ARG with no default must be an error, got %v", got)
	}
}

// TestHashBaseImagesFollowsTheTag: the hash moves when a tag is republished, and
// an image that cannot be looked up is an error.
func TestHashBaseImagesFollowsTheTag(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
		w.Header().Set("Docker-Content-Digest", digest)
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(status)
	}))
	defer server.Close()
	client, r := newCheckManifestHeadTestClient(t, server.URL)
	images := []string{r.CommonName()}

	before, err := HashBaseImages(images, client)
	if err != nil {
		t.Fatal(err)
	}
	digest = "sha256:" + strings.Repeat("b", 64)
	after, err := HashBaseImages(images, client)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Errorf("republishing the base image did not change the hash")
	}

	status = http.StatusNotFound
	if _, err := HashBaseImages(images, client); err == nil {
		t.Errorf("a base image that does not exist must be an error")
	}
}
