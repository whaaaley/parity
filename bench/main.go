// Command bench has hyperfine time each tool on one job and GNU time measure its memory, and writes results.json, results-time.svg and results-memory.svg.
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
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
	command string
}

// warmup rounds only warm the caches, and are not counted.
const warmup = 3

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
	for i, times := range hyperfine(runs, work, project, rows) {
		rows[i].Time = summary(times, 1000)
	}
	for _, r := range rows {
		r.Memory = summary(peaks(runs, gnuTime, work, project, r.command), 1.0/1024)
	}
	text, err := json.MarshalIndent(map[string]any{"go": runtime.Version(), "platform": runtime.GOOS, "arch": runtime.GOARCH, "load": os.Args[2], "runs": runs, "rows": rows}, "", "  ")
	check(err)
	check(os.WriteFile("results.json", append(text, '\n'), 0o644))
	check(os.WriteFile("results-time.svg", chart(os.Args[6], "ms", rows, func(r *row) float64 { return r.Time.Median }), 0o644))
	check(os.WriteFile("results-memory.svg", chart(os.Args[7], "MiB", rows, func(r *row) float64 { return r.Memory.Median }), 0o644))
}

// hyperfine gives the seconds each run of each command took. It runs them without a shell, whose own start would count, and through a pipe, since some tools do less when nobody reads them.
func hyperfine(runs int, work, project string, rows []*row) [][]float64 {
	file := filepath.Join(work, "times.json")
	args := []string{"--shell=none", "--output=pipe", "--ignore-failure", "--style=basic", "--warmup", strconv.Itoa(warmup), "--runs", strconv.Itoa(runs), "--export-json", file}
	for _, r := range rows {
		args = append(args, "--command-name", r.Tool, r.command)
	}
	command := exec.Command("hyperfine", args...)
	command.Dir, command.Stdout, command.Stderr = project, os.Stderr, os.Stderr
	check(command.Run())
	text, err := os.ReadFile(file)
	check(err)
	var timed struct {
		Results []struct {
			Times []float64 `json:"times"`
			Codes []int     `json:"exit_codes"`
		} `json:"results"`
	}
	check(json.Unmarshal(text, &timed))
	var times [][]float64
	for i, result := range timed.Results {
		// scripts/bench has checked what one run finds, so every run must end as the first did.
		if slices.ContainsFunc(result.Codes, func(code int) bool { return code != result.Codes[0] }) {
			fail(fmt.Sprintf("bench: %s did not end the same way each time: %v", rows[i].Tool, result.Codes))
		}
		times = append(times, result.Times)
	}
	return times
}

// peaks gives the peak KiB of each run. A process started from here counts this program's own memory in its peak on Linux, so the much smaller GNU time starts the one measured.
func peaks(runs int, gnuTime, work, project, command string) []float64 {
	file := filepath.Join(work, "peak")
	var kib []float64
	for i := range runs + warmup {
		measured := exec.Command("sh", "-c", `exec "$0" -q -f %M -o "$1" `+command, gnuTime, file)
		measured.Dir = project
		// The tool's own exit code says what it found, which hyperfine's runs were held to. A tool that never ran leaves no number.
		_ = measured.Run()
		text, err := os.ReadFile(file)
		peak, bad := strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
		check(cmp.Or(err, bad))
		check(os.Remove(file))
		if i >= warmup {
			kib = append(kib, peak)
		}
	}
	return kib
}

func summary(values []float64, scale float64) spread {
	slices.Sort(values)
	n := len(values)
	round := func(value float64) float64 { return math.Round(value*scale*1000) / 1000 }
	return spread{round(values[0]), round((values[(n-1)/2] + values[n/2]) / 2), round(values[n-1])}
}

func chart(title, unit string, rows []*row, pick func(*row) float64) []byte {
	var bars strings.Builder
	var tools []string
	most := 0.0
	for _, r := range rows {
		most = max(most, pick(r))
	}
	for i, r := range rows {
		y, class := 44+22*i, "theirs"
		if i == 0 {
			class = "ours"
		}
		tools = append(tools, r.Tool)
		fmt.Fprintf(&bars, `<text x="0" y="%d" class="label">%s %s</text>
<rect x="150" y="%d" width="%.1f" height="14" rx="3" class="%s"/>
<text x="720" y="%d" text-anchor="end" class="value">%.1f %s</text>
`, y, r.Tool, r.Version, y-11, pick(r)/most*460, class, y, pick(r), unit)
	}
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 720 %d" role="img" aria-label="%s, of %s">
<style>.label, .value, .title { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>
<text x="0" y="16" class="title">%s</text>
%s</svg>
`, 28+22*len(rows), title, strings.Join(tools, ", "), title, bars.String())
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
