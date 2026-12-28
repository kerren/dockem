package utils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// npmLockFiles repeat the version of the package.json they sit next to, so npm
// rewrites them on every release. Blanking only package.json would still leave
// every version bump with a new hash.
var npmLockFiles = []string{"package-lock.json", "npm-shrinkwrap.json"}

// openWithoutVersion returns an openFunc for --ignore-version. It reads every
// file as it is, except for the version file and an npm lock file beside it:
// those are read with the project's own version blanked out. Dependency versions
// in the lock file are left alone, so a dependency change still changes the hash.
//
// Only the bytes of the version value are replaced, rather than re-encoding the
// JSON, so any other edit to the file still counts.
func openWithoutVersion(versionFile string) openFunc {
	return func(name string) (io.ReadCloser, error) {
		isVersionFile := isSameFile(name, versionFile)
		isLockFile := false
		for _, lockFile := range npmLockFiles {
			if isSameFile(name, filepath.Join(filepath.Dir(versionFile), lockFile)) {
				isLockFile = true
			}
		}
		if !isVersionFile && !isLockFile {
			return os.Open(name)
		}

		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		blanked, err := blankVersion(data, isLockFile)
		if err != nil {
			LogError("An error ocurred when removing the version from %s for --ignore-version, please check that it is valid JSON\n", name)
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(blanked)), nil
	}
}

// isSameFile compares files rather than spellings, so "./package.json" and an
// absolute path to it match.
func isSameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// blankVersion replaces the value of the top-level "version" key with "". For an
// npm lock file it also blanks packages[""].version, the second place npm
// records the project's own version. The key is matched the way
// ParseVersionFileJson matches it, ignoring case.
func blankVersion(data []byte, isLockFile bool) ([]byte, error) {
	return replaceJSONValues(data, func(key string, value []byte) ([]byte, error) {
		if strings.EqualFold(key, "version") {
			return []byte(`""`), nil
		}
		if isLockFile && key == "packages" {
			return replaceJSONValues(value, func(path string, entry []byte) ([]byte, error) {
				if path == "" {
					return blankVersion(entry, false)
				}
				return entry, nil
			})
		}
		return value, nil
	})
}

// replaceJSONValues passes the raw bytes of each value in a JSON object through
// replace, and copies everything between the values unchanged.
func replaceJSONValues(data []byte, replace func(key string, value []byte) ([]byte, error)) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if opening != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}

	var output []byte
	copied := 0
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		end := int(decoder.InputOffset())
		replacement, err := replace(key.(string), value)
		if err != nil {
			return nil, err
		}
		output = append(output, data[copied:end-len(value)]...)
		output = append(output, replacement...)
		copied = end
	}
	return append(output, data[copied:]...), nil
}
