//go:build unix

package testtree

import (
	"syscall"
	"time"
)

// Spent returns the CPU time this process has used, which a test holds to a limit in place of the clock, so a busy machine, which only makes it wait, does not fail it.
func Spent() time.Duration {
	var used syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &used); err != nil {
		panic(err)
	}
	return time.Duration(used.Utime.Nano() + used.Stime.Nano())
}
