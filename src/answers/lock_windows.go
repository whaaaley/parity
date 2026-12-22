package answers

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/whaaaley/parity/src/config"
)

const (
	// Windows reports this when another process holds a file open and does not share it.
	sharingViolation = syscall.Errno(32)
	retryEvery       = 10 * time.Millisecond
	tries            = 200
)

// Waits for this process's turn to change the project's answers, and returns what ends it.
// The lock is one for the whole parity folder, a file in the temporary folder opened unshared, which the system closes when a process dies.
func Lock(projectRoot string) (func(), error) {
	absolute, err := filepath.Abs(filepath.Join(projectRoot, config.Folder))
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	name := filepath.Join(os.TempDir(), fmt.Sprintf("parity-%x.lock", sha256.Sum256([]byte(strings.ToLower(absolute)))))
	encoded, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	for {
		handle, err := syscall.CreateFile(encoded, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return func() { syscall.CloseHandle(handle) }, nil
		}
		if !errors.Is(err, sharingViolation) {
			return nil, &os.PathError{Op: "lock", Path: name, Err: err}
		}
		time.Sleep(retryEvery)
	}
}

// Windows refuses to replace a file while another process reads it, and to read one while another replaces it, so this tries again until the other is done.
func whenFree(act func() error) error {
	var err error
	for range tries {
		err = act()
		if !errors.Is(err, sharingViolation) && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(retryEvery)
	}
	return err
}
