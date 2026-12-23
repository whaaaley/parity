// Package filelock makes commands that change the same files take turns, and waits out Windows, which refuses to touch a file another process holds open.
// It knows nothing of approvals: a turn lasts as long as one command.
package filelock

import (
	"errors"
	"os"
	"time"
)

// ErrNone is what Lock gives on a system for which Go's standard library holds no file lock.
var ErrNone = errors.New("this system has no file lock")

const (
	retryEvery = 10 * time.Millisecond
	tries      = 200
)

// WhenFree runs act, and on Windows runs it again for up to two seconds while another process holds the file it needs.
func WhenFree(act func() error) error {
	err := act()
	for range tries {
		if !held(err) {
			break
		}
		time.Sleep(retryEvery)
		err = act()
	}
	return err
}

// Rename puts a file in another's place, so a reader finds the old one or the new one, whole.
func Rename(from, to string) error {
	return WhenFree(func() error { return os.Rename(from, to) })
}
