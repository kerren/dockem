package utils

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// hashFileMetadata covers the two things about a file that end up in an image
// but that dirhash cannot see, because dirhash only reads names and contents:
//
//   - whether it is executable. Only the owner's execute bit counts, which is
//     the one permission git tracks. Folding in the full mode would make two
//     checkouts with a different umask disagree about identical sources.
//   - where a symlink points. Docker copies a link as a link, so re-pointing one
//     changes the image even when what it resolves to does not.
//
// files maps the name that goes into the hash to the path on disk. The result
// is the empty string when there is nothing to record, so a plain tree still
// hashes exactly as dirhash.HashDir would.
//
// Windows has no execute bit, so there executables are never recorded and a
// tree containing one hashes differently from the same tree on Linux.
func hashFileMetadata(files map[string]string) (string, error) {
	var lines []string
	for name, path := range files {
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, linkErr := os.Readlink(path)
			if linkErr != nil {
				return "", linkErr
			}
			lines = append(lines, fmt.Sprintf("link %q %q\n", name, target))
		} else if info.Mode()&0o100 != 0 {
			lines = append(lines, fmt.Sprintf("exec %q\n", name))
		}
	}
	if len(lines) == 0 {
		return "", nil
	}
	sort.Strings(lines)
	return "meta:" + HashString(strings.Join(lines, "")), nil
}
