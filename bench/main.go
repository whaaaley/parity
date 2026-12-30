// Command bench has hyperfine time each tool on one job and GNU time measure its memory, and writes results.json, assets/results-time.svg and assets/results-memory.svg.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
)

func main() {
	if len(os.Args) < 11 || (len(os.Args)-8)%3 != 0 {
		fail("usage: bench <runs> <load> <GNU time> <work folder> <project folder> <time's title> <memory's title> (<tool> <version> <command>)...")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("bench: the runs must be a positive number")
	}
	gnuTime, work, project := os.Args[3], os.Args[4], os.Args[5]
	var rows []*row
	for tool := range slices.Chunk(os.Args[8:], 3) {
		rows = append(rows, &row{Tool: tool[0], Version: tool[1], command: tool[2]})
	}
	file := filepath.Join(work, "times.json")
	text, err := runHyperfine(project, file, hyperfineArgs(runs, file, rows))
	check(err)
	timed, err := timings(text, runs, rows)
	check(err)
	for i, times := range timed {
		rows[i].Time = summary(times, 1000)
	}
	check(steadyPages())
	for _, r := range rows {
		kib, err := peaks(runs, func() (float64, error) { return peakOf(gnuTime, filepath.Join(work, "peak"), project, r) })
		check(err)
		r.Memory = summary(kib, 1.0/1024)
	}
	text, err = json.MarshalIndent(map[string]any{"go": runtime.Version(), "platform": runtime.GOOS, "arch": runtime.GOARCH, "load": os.Args[2], "runs": runs, "rows": rows}, "", "  ")
	check(err)
	check(os.WriteFile("results.json", append(text, '\n'), 0o644))
	check(os.WriteFile("assets/results-time.svg", chart(os.Args[6], "ms", rows, func(r *row) float64 { return r.Time.Median }), 0o644))
	check(os.WriteFile("assets/results-memory.svg", chart(os.Args[7], "MiB", rows, func(r *row) float64 { return r.Memory.Median }), 0o644))
}

func check(err error) {
	if err != nil {
		fail("bench: " + err.Error())
	}
}

func fail(reason string) {
	fmt.Fprintln(os.Stderr, reason)
	os.Exit(2)
}
