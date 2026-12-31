package files

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"unsafe"
)

// Reads a file, or a symlink as the path it points to, never following it.
func ReadEntry(name string) (Entry, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return Entry{}, err
	}

	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(name)
		if err != nil {
			return Entry{}, err
		}
		// Windows gives a target with backslashes, and a relative one then reads as it does elsewhere.
		return Entry{Data: "link:" + filepath.ToSlash(target), Symlink: true}, nil
	}

	data, err := readSized(name, info.Size())
	if err != nil {
		return Entry{}, err
	}
	// Git reads the owner's bit alone, so a difference in the others never shows. Nothing else holds the buffer read, or writes to it again, so it becomes the string without a copy.
	return Entry{Data: unsafe.String(unsafe.SliceData(data), len(data)), Executable: info.Mode()&0o100 != 0}, nil
}

// Reads a file into a buffer of the size it was listed at, so its content holds no spare room; one that changed size since is read to its end all the same, into a buffer of the size it turned out to be.
func readSized(name string, size int64) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data := make([]byte, size)
	read, err := io.ReadFull(file, data)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return bytes.Clone(data[:read]), nil
	}
	if err != nil {
		return nil, err
	}
	var probe [1]byte
	count, err := file.Read(probe[:])
	if err != nil && err != io.EOF {
		return nil, err
	}
	if count == 0 {
		return data, nil
	}
	rest, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	return slices.Concat(data, probe[:], rest), nil
}
