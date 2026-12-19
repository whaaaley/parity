//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package answers

import (
	"os"
	"syscall"
)

// Waits for this process's turn to change the project's answers, and returns what ends it.
// The lock is on the project folder itself, so it adds no file, and the system drops it when a process dies.
func Lock(projectRoot string) (func(), error) {
	folder, err := os.Open(projectRoot)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(folder.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		folder.Close()
		return nil, &os.PathError{Op: "lock", Path: projectRoot, Err: err}
	}
	return func() { folder.Close() }, nil
}

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}
