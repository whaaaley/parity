package main

import (
	"os"
	"syscall"
)

// steadyPages keeps this program and all it starts from being given 2 MiB pages, which would move a peak by 2 MiB from run to run.
func steadyPages() error {
	const disableHugePages = 41 // PR_SET_THP_DISABLE
	if _, _, failed := syscall.RawSyscall6(syscall.SYS_PRCTL, disableHugePages, 1, 0, 0, 0, 0); failed != 0 {
		return os.NewSyscallError("prctl", failed)
	}
	return nil
}
