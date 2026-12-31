package answers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/whaaaley/parity/lib/filelock"
)

// Opens a failed write with the answers file's own name, since the system names the copy beside it, by its full path.
func unwritten(file string, err error) error {
	if err == nil {
		return nil
	}
	var onPath *os.PathError
	var onRename *os.LinkError
	switch {
	case errors.As(err, &onPath):
		err = onPath.Err
	case errors.As(err, &onRename):
		err = onRename.Err
	}
	return fmt.Errorf("%s: cannot be changed: %w", file, err)
}

func removeFile(name string) error { return os.Remove(name) }

// Replaces the answers file whole, so a command reading it beside this one never finds half of it.
func replaceAnswers(target string, data []byte) error {
	// The copy a write fills first is named after the comparison, so the next write clears one a killed command left.
	copyName := "." + filepath.Base(target) + ".tmp"
	target, mode, exists := standing(target)
	partial := filepath.Join(filepath.Dir(target), copyName)
	file, err := createCopy(partial, mode)
	if errors.Is(err, fs.ErrExist) {
		if err := clearCopy(partial, target); err != nil {
			return err
		}
		file, err = createCopy(partial, mode)
	}
	if err != nil {
		return err
	}
	if err := fillCopy(file, data, mode, exists); err != nil {
		os.Remove(partial)
		return err
	}
	if err := filelock.Rename(partial, target); err != nil {
		os.Remove(partial)
		return err
	}
	return nil
}

// Finds what stands at the target: a symlink stays one, so the file it points to is replaced, with the mode it has.
func standing(target string) (resolved string, mode fs.FileMode, exists bool) {
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	info, err := os.Stat(target)
	if err != nil {
		return target, 0o644, false
	}
	return target, info.Mode().Perm(), true
}

func createCopy(partial string, mode fs.FileMode) (*os.File, error) {
	return os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}

// Clears a copy a killed command left, but a link there may be one the answers file is reached through, and a file there may be the answers themselves.
func clearCopy(partial, target string) error {
	held, err := os.Lstat(partial)
	if err != nil {
		return err
	}
	info, statErr := os.Stat(target)
	if held.Mode()&fs.ModeSymlink != 0 || statErr == nil && os.SameFile(held, info) {
		return fmt.Errorf("%s is a symlink or the answers file itself, so it cannot hold the partial copy", partial)
	}
	return os.Remove(partial)
}

func fillCopy(file *os.File, data []byte, mode fs.FileMode, replaces bool) error {
	_, err := file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && replaces {
		// Creating a file masks its mode, so an existing file's is set again.
		err = os.Chmod(file.Name(), mode)
	}
	return err
}
