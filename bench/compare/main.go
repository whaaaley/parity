// Command compare times parity against GNU diff and Copier on one project and its template, and writes results.json, results-time.svg and results-memory.svg.
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type spread struct {
	Min    float64 `json:"min"`
	Median float64 `json:"median"`
	Max    float64 `json:"max"`
}

type row struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Time    spread `json:"time"`
	Memory  spread `json:"memory"`
	times   []float64
	peaks   []float64
	command []string
	exit    int
	// reports finds each path the tool says is changed, missing or extra.
	reports *regexp.Regexp
}

// The files that differ between the two sides scripts/bench-compare writes, which every tool must report, and no other.
var changed = []string{
	"src/changed-00.txt", "src/changed-01.txt", "src/changed-02.txt", "src/changed-03.txt", "src/changed-04.txt",
	"src/changed-05.txt", "src/changed-06.txt", "src/changed-07.txt", "src/changed-08.txt", "src/changed-09.txt",
}

func main() {
	if len(os.Args) != 10 {
		fail("usage: compare <runs> <load> <GNU time> <folder> <parity> <version> <diff's version> <copier> <version>")
	}
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil || runs < 1 {
		fail("compare: the runs must be a positive number")
	}
	gnuTime, folder, peak := os.Args[3], os.Args[4], filepath.Join(os.Args[4], "peak")
	rows := []*row{
		{Tool: "parity", Version: os.Args[6], exit: 1, command: []string{os.Args[5], "check"}, reports: regexp.MustCompile(`(?m)^  (\S+)(?: [0-9a-f]{12})?$`)},
		{Tool: "diffutils", Version: os.Args[7], exit: 1, command: []string{"diff", "--recursive", "--brief", "../template/project/src", "src"}, reports: regexp.MustCompile(`(?m)^(?:Files \S+ and )?(\S.*?)(?: differ)?$`)},
		{Tool: "copier", Version: os.Args[9], command: []string{os.Args[8], "recopy", "--pretend", "--defaults", "--overwrite"}, reports: regexp.MustCompile(`(?:conflict|create)\x1b\S+ +(\S+)`)},
	}
	// The tools take turns, so a busy moment slows them all, and the first three rounds only warm the caches.
	for i := range runs + 3 {
		for _, r := range rows {
			took := run(folder, r, r.command)
			// A process started from here counts this program's own memory in its peak on Linux, so the much smaller GNU time starts the one measured.
			run(folder, r, append([]string{gnuTime, "-q", "-f", "%M", "-o", peak}, r.command...))
			text, err := os.ReadFile(peak)
			kib, bad := strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
			if err := cmp.Or(err, bad); err != nil {
				fail("compare: " + err.Error())
			}
			if i >= 3 {
				r.times, r.peaks = append(r.times, took), append(r.peaks, kib/1024)
			}
		}
	}
	for _, r := range rows {
		r.Time, r.Memory = summary(r.times), summary(r.peaks)
	}
	text, err := json.MarshalIndent(map[string]any{"go": runtime.Version(), "platform": runtime.GOOS, "arch": runtime.GOARCH, "load": os.Args[2], "runs": runs, "rows": rows}, "", "  ")
	if err != nil {
		fail("compare: " + err.Error())
	}
	write("results.json", string(text)+"\n")
	write("results-time.svg", chart("Time to compare 1,000 files, median", "ms", rows, func(r *row) spread { return r.Time }))
	write("results-memory.svg", chart("Peak memory of the largest process, median", "MiB", rows, func(r *row) spread { return r.Memory }))
}

// run gives the milliseconds the command took, and stops the benchmark unless it exited as the tool does and named the changed files and no other.
func run(folder string, r *row, argv []string) float64 {
	command := exec.Command(argv[0], argv[1:]...)
	command.Dir = filepath.Join(folder, "project")
	start := time.Now()
	out, _ := command.CombinedOutput()
	took := time.Since(start)
	var named []string
	for _, found := range r.reports.FindAllStringSubmatch(string(out), -1) {
		named = append(named, found[1])
	}
	slices.Sort(named)
	if code := command.ProcessState.ExitCode(); code != r.exit || !slices.Equal(named, changed) {
		fail(fmt.Sprintf("compare: %s exited %d and reported %q: %s", r.Tool, code, named, out))
	}
	return float64(took.Microseconds()) / 1000
}

func summary(values []float64) spread {
	slices.Sort(values)
	n := len(values)
	return spread{values[0], (values[(n-1)/2] + values[n/2]) / 2, values[n-1]}
}

func chart(title, unit string, rows []*row, pick func(*row) spread) string {
	var out strings.Builder
	most := 0.0
	for _, r := range rows {
		most = max(most, pick(r).Median)
	}
	for i, r := range rows {
		value, y, class := pick(r).Median, 44+22*i, "theirs"
		if i == 0 {
			class = "ours"
		}
		fmt.Fprintf(&out, `<text x="0" y="%d" class="label">%s %s</text>
<rect x="130" y="%d" width="%.1f" height="14" rx="3" class="%s"/>
<text x="720" y="%d" text-anchor="end" class="value">%.1f %s</text>
`, y, r.Tool, r.Version, y-11, value/most*480, class, y, value, unit)
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 720 %d" role="img" aria-label="%s, of parity, GNU diff and Copier">
<style>.label, .value, .title { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>
<text x="0" y="16" class="title">%s</text>
%s</svg>
`, 28+22*len(rows), title, title, out.String())
}

func write(name, text string) {
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		fail("compare: " + err.Error())
	}
}

func fail(reason string) {
	fmt.Fprintln(os.Stderr, reason)
	os.Exit(2)
}
