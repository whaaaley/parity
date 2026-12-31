package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Reads a file of the project, opening any refusal with the file's own name rather than its full path.
// A pipe, socket or device is refused before it is opened, since opening one can wait forever.
func ReadFile(projectRoot, file string) ([]byte, error) {
	name := filepath.Join(projectRoot, file)
	if info, err := os.Stat(name); err == nil && !info.IsDir() && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: is a pipe, socket or device, not a file", file)
	}
	data, err := os.ReadFile(name)
	var failed *fs.PathError
	if errors.As(err, &failed) {
		return nil, fmt.Errorf("%s: %w", file, failed.Err)
	}
	return data, err
}

func filesIn(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name()
	}
	return names, nil
}
