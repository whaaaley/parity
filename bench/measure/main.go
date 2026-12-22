//go:build unix

package main

import (
	"fmt"
	"maps"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
)

// Prints the seconds parity's check takes on the project in the folder os.Args[1], the process's peak resident memory in MiB, and the project's comparisons, differences and files, collecting garbage at the percent os.Args[2] names.
func main() {
	dir := os.Args[1]
	percent, err := strconv.Atoi(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure: the second argument is a garbage collection percent")
		os.Exit(2)
	}
	debug.SetGCPercent(percent)

	start := time.Now()
	configs, err := config.LoadConfigs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure: "+err.Error())
		os.Exit(2)
	}
	var works []check.Workspace
	differences := 0
	for _, name := range slices.Sorted(maps.Keys(configs)) {
		work, err := check.LoadWorkspace(dir, name, configs[name], "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "measure: the comparison %s: %v\n", name, err)
			os.Exit(2)
		}
		works = append(works, work)
		report := check.Check(work.Differences, work.Answers)
		differences += len(report.Explained) + len(report.Unexplained) + len(report.Missing) + len(report.Extra) + len(report.ToAlign) + len(report.ToAdopt)
	}
	coverage, err := check.CoverageOf(works)
	if err != nil {
		fmt.Fprintln(os.Stderr, "measure: "+err.Error())
		os.Exit(2)
	}
	seconds := time.Since(start).Seconds()

	var usage syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	// Linux reports Maxrss in KiB and macOS in bytes.
	peak := float64(usage.Maxrss) / 1024
	if runtime.GOOS == "darwin" {
		peak /= 1024
	}
	fmt.Printf("%.6f %.2f %d %d %d\n", seconds, peak, len(configs), differences, coverage.Total)
}
