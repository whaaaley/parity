// Command bench has hyperfine time each tool on one job and GNU time measure its memory, and has stave put both into charts.json and draw them.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 10 || (len(os.Args)-7)%3 != 0 {
		fail("usage: bench <runs> <GNU time> <work folder> <project folder> <time chart> <memory chart, or - for none> (<tool> <version> <command>)...")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("bench: the runs must be a positive number")
	}
	gnuTime, work, project, charts := os.Args[2], os.Args[3], os.Args[4], os.Args[5:7]
	var rows []*row
	for tool := range slices.Chunk(os.Args[7:], 3) {
		rows = append(rows, &row{Tool: tool[0], Version: tool[1], command: tool[2]})
	}
	times, memory := filepath.Join(work, "times.json"), filepath.Join(work, "peaks.txt")
	text, err := runHyperfine(project, times, hyperfineArgs(runs, times, rows))
	check(err)
	check(timedWell(text, runs, rows))
	if charts[1] == "-" {
		check(dateCharts(charts[:1], rows))
		check(readIn(charts[0], "hyperfine", times))
		return
	}
	check(steadyPages())
	var lines strings.Builder
	for _, r := range rows {
		kib, err := peaks(runs, func() (float64, error) { return peakOf(gnuTime, filepath.Join(work, "peak"), project, r) })
		check(err)
		lines.WriteString(peakLines(r.Tool, kib))
	}
	check(os.WriteFile(memory, []byte(lines.String()), 0o644))
	check(dateCharts(charts, rows))
	check(readIn(charts[0], "hyperfine", times))
	check(readIn(charts[1], "time", memory))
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
