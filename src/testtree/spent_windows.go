package testtree

import (
	"syscall"
	"time"
)

// Spent returns the CPU time this process has used, which a test holds to a limit in place of the clock, so a busy machine, which only makes it wait, does not fail it.
func Spent() time.Duration {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		panic(err)
	}
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(process, &created, &exited, &kernel, &user); err != nil {
		panic(err)
	}
	// A Filetime holding a length of time counts it in units of 100 nanoseconds.
	return 100 * time.Duration(int64(kernel.HighDateTime)<<32+int64(kernel.LowDateTime)+int64(user.HighDateTime)<<32+int64(user.LowDateTime))
}
