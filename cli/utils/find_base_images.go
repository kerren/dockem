package utils

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

// FindBaseImages returns the sorted, de-duplicated external images a Dockerfile
// uses: in FROM, in COPY --from, and in RUN --mount=...,from=. References to
// other stages and to scratch are left out. ARG defaults declared before the
// first FROM are substituted, and the TARGET*/BUILD* platform args are expanded
// for each of the given platforms.
//
// It walks the parsed syntax tree rather than using BuildKit's stricter
// instruction parser, which rejects any flag newer than the vendored version.
func FindBaseImages(dockerfilePath string, platforms []string) ([]string, error) {
	file, err := os.Open(dockerfilePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	dockerfile, err := parser.Parse(file)
	if err != nil {
		return nil, err
	}

	images := map[string]bool{}
	for _, platform := range platforms {
		if err := collectBaseImages(dockerfile, platform, images); err != nil {
			return nil, err
		}
	}

	sorted := make([]string, 0, len(images))
	for image := range images {
		sorted = append(sorted, image)
	}
	sort.Strings(sorted)
	return sorted, nil
}

func collectBaseImages(dockerfile *parser.Result, platform string, images map[string]bool) error {
	lex := shell.NewLex(dockerfile.EscapeToken)
	// Leave unknown variables in place so they can be reported below.
	lex.SkipUnsetEnv = true

	args := platformArgs(platform)
	stages := map[string]bool{}
	seenFrom := false

	add := func(reference string) error {
		image, err := lex.ProcessWordWithMap(reference, args)
		if err != nil {
			return err
		}
		_, notANumber := strconv.Atoi(image)
		if image == "scratch" || stages[strings.ToLower(image)] || (seenFrom && notANumber == nil) {
			return nil
		}
		if image == "" || strings.Contains(image, "$") {
			return fmt.Errorf("cannot work out which image %q refers to", reference)
		}
		images[image] = true
		return nil
	}

	for _, node := range dockerfile.AST.Children {
		switch strings.ToLower(node.Value) {
		case "arg":
			// Only args declared before the first FROM are usable in a FROM.
			for arg := node.Next; arg != nil && !seenFrom; arg = arg.Next {
				name, value, hasDefault := strings.Cut(arg.Value, "=")
				if !hasDefault {
					continue
				}
				expanded, err := lex.ProcessWordWithMap(value, args)
				if err != nil {
					return err
				}
				args[name] = expanded
			}
		case "from":
			if node.Next == nil {
				return fmt.Errorf("line %d: FROM has no image", node.StartLine)
			}
			if err := add(node.Next.Value); err != nil {
				return err
			}
			// FROM <image> AS <name>. Registered only now, because
			// "FROM alpine AS alpine" refers to the image.
			if as := node.Next.Next; as != nil && as.Next != nil {
				stages[strings.ToLower(as.Next.Value)] = true
			}
			seenFrom = true
		case "copy", "run":
			for _, flag := range node.Flags {
				if from, isFrom := strings.CutPrefix(flag, "--from="); isFrom {
					if err := add(from); err != nil {
						return err
					}
				}
				if mount, isMount := strings.CutPrefix(flag, "--mount="); isMount {
					for _, field := range strings.Split(mount, ",") {
						if from, isFrom := strings.CutPrefix(field, "from="); isFrom {
							if err := add(from); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}

// platformArgs returns the platform args BuildKit predefines for use in FROM.
func platformArgs(platform string) map[string]string {
	args := map[string]string{}
	parts := strings.SplitN(platform, "/", 3)
	parts = append(parts, "", "")
	for _, prefix := range []string{"TARGET", "BUILD"} {
		args[prefix+"PLATFORM"] = platform
		args[prefix+"OS"] = parts[0]
		args[prefix+"ARCH"] = parts[1]
		args[prefix+"VARIANT"] = parts[2]
	}
	return args
}
