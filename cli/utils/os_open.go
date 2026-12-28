package utils

import (
	"io"
	"os"
)

// openFunc opens a file for hashing. It is a parameter of the hashing functions
// so that --ignore-version can substitute openWithoutVersion for osOpen.
type openFunc func(name string) (io.ReadCloser, error)

// osOpen This is the function that I'll use to open a SINGLE file

func osOpen(name string) (io.ReadCloser, error) {
	return os.Open(name)
}
