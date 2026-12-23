//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package filelock

import (
	"os"
	"syscall"
)

// Lock waits for this process's turn with the file or folder, opened with flag, and returns what ends the turn.
// The system ends it too when a process dies.
func Lock(path string, flag int) (func(), error) {
	// Opened without waiting, so a named pipe in its place is not waited on.
	file, err := os.OpenFile(path, flag|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, &os.PathError{Op: "lock", Path: path, Err: err}
	}
	return func() { file.Close() }, nil
}

func held(error) bool { return false }
