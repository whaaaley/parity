package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
)

// Reads the runs scripts/bench prints and writes results-projects.json and results-projects.svg, os.Args[1] naming the runs per project.
func main() {
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil {
		fail("chart: the first argument is the number of runs")
	}
	text, err := io.ReadAll(os.Stdin)
	must(err)
	rows, err := rowsOf(string(text))
	if err != nil {
		fail(err.Error())
	}
	out := results{Go: runtime.Version(), Platform: runtime.GOOS, Arch: runtime.GOARCH, Runs: runs, Rows: rows}
	data, err := json.MarshalIndent(out, "", "  ")
	must(err)
	must(os.WriteFile("results-projects.json", append(data, '\n'), 0o644))
	must(os.WriteFile("results-projects.svg", []byte(draw(out)), 0o644))
	fmt.Printf("wrote results-projects.json and results-projects.svg for %d projects\n", len(rows))
}

func must(err error) {
	if err != nil {
		fail("chart: " + err.Error())
	}
}

var exit = os.Exit

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	exit(2)
}
