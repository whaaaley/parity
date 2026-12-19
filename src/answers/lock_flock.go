//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package answers

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/whaaaley/parity/src/config"
)

// Waits for this process's turn to change the project's answers, and returns what ends it.
// The lock is on the parity folder itself, one for every comparison's answers, so it adds no file, and the system drops it when a process dies.
func Lock(projectRoot string) (func(), error) {
	// Opened without waiting, so a named pipe in the folder's place reaches the config's own refusal.
	folder, err := os.OpenFile(filepath.Join(projectRoot, config.Folder), os.O_RDONLY|syscall.O_NONBLOCK, 0)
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
		defer folder.Close()
		return nil, &os.PathError{Op: "lock", Path: folder.Name(), Err: err}
	}
	return func() { folder.Close() }, nil
}

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}
