package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// runHyperfine runs it in the project and gives the results it wrote to the file.
func runHyperfine(project, file string, args []string) ([]byte, error) {
	command := exec.Command("hyperfine", args...)
	command.Dir, command.Stdout, command.Stderr = project, os.Stderr, os.Stderr
	if err := command.Run(); err != nil {
		return nil, err
	}
	return os.ReadFile(file)
}

// measure runs a command once under GNU time, which writes the peak to the file, and gives the code it ended with. The error is only of a run that never started.
// A process started from here counts this program's own memory in its peak on Linux, so the much smaller GNU time starts the one measured.
func measure(gnuTime, file, project, command string) (int, error) {
	measured := exec.Command("sh", "-c", `exec "$0" -q -f %M -o "$1" `+command, gnuTime, file)
	measured.Dir = project
	err := measured.Run()
	if measured.ProcessState == nil {
		return 0, err
	}
	return measured.ProcessState.ExitCode(), nil
}

// takeFile gives what a file holds and removes it, so that no later run reads it again.
func takeFile(path string) ([]byte, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return text, os.Remove(path)
}

// dateCharts writes today, this computer and each tool's version into the charts of charts.json.
func dateCharts(charts []string, rows []*row) error {
	text, err := os.ReadFile("charts.json")
	if err != nil {
		return err
	}
	// Only Linux has the file. Elsewhere the processor stays unknown, to be written by hand.
	cpuinfo, err := os.ReadFile("/proc/cpuinfo")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	computer := processor(string(cpuinfo)) + ", " + runtime.GOOS + " " + runtime.GOARCH
	text, err = dated(text, charts, time.Now().Format(time.DateOnly), computer, rows)
	if err != nil {
		return err
	}
	return os.WriteFile("charts.json", text, 0o644)
}

// readIn has stave take what a measuring tool wrote into a chart, and draw it.
func readIn(chart, tool, file string) error {
	read := exec.Command("go", "run", "github.com/whaaaley/stave@v0.1.2", "read", chart, tool, file)
	read.Stdout, read.Stderr = os.Stderr, os.Stderr
	return read.Run()
}
