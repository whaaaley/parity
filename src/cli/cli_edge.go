package cli

import (
	"errors"
	"io/fs"
	"os"
)

func workingFolder() (string, error) { return os.Getwd() }

func isMissing(name string) bool {
	_, err := os.Stat(name)
	return errors.Is(err, fs.ErrNotExist)
}
