package filelock

import (
	"os"
	"time"
)

// Rename puts a file in another's place, so a reader finds the old one or the new one, whole.
func Rename(from, to string) error {
	return WhenFree(func() error { return os.Rename(from, to) })
}

// pause waits before the next try.
func pause() { time.Sleep(retryEvery) }
