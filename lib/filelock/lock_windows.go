package filelock

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// Windows reports this when another process holds a file open and does not share it.
const sharingViolation = syscall.Errno(32)

// Lock waits for this process's turn with the file, made when it is missing whatever flag says, and returns what ends the turn.
// The file is opened unshared, and the system closes it when a process dies. Windows opens no folder this way.
func Lock(path string, _ int) (func(), error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	for {
		handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { syscall.CloseHandle(handle) }, nil
		}
		if !errors.Is(err, sharingViolation) {
			return nil, &os.PathError{Op: "lock", Path: path, Err: err}
		}
		time.Sleep(retryEvery)
	}
}

// A replace also gives access denied while a reader holds the file.
func held(err error) bool {
	return errors.Is(err, sharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
