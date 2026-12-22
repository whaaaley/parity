package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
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
	Project     string `json:"project"`
	Comparisons int    `json:"comparisons"`
	Differences int    `json:"differences"`
	Files       int    `json:"files"`
	Time        spread `json:"time"`
	Memory      spread `json:"memory"`
}

type results struct {
	Go       string `json:"go"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Runs     int    `json:"runs"`
	Rows     []row  `json:"rows"`
}

const (
	labelWidth = 230
	barWidth   = 400
	valueWidth = 90
	barHeight  = 14
	groupGap   = 14
	width      = labelWidth + barWidth + valueWidth
)

// Mid-tone colors that read on both GitHub's light and dark backgrounds.
var palette = map[string]string{"text": "#6e7781", "heading": "#8c959f", "bar": "#2f81f7"}

// Reads lines of "<project> <seconds> <MiB> <comparisons> <differences> <files>" from scripts/bench and writes results-projects.json and results-projects.svg, os.Args[1] naming the runs per project.
func main() {
	runs, err := strconv.Atoi(os.Args[1])
	if err != nil {
		fail("chart: the first argument is the number of runs")
	}
	var order []string
	times := map[string][]float64{}
	memories := map[string][]float64{}
	sizes := map[string][3]int{}
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) != 6 {
			fail("chart: each line is <project> <seconds> <MiB> <comparisons> <differences> <files>, not " + strconv.Quote(lines.Text()))
		}
		seconds, timeErr := strconv.ParseFloat(fields[1], 64)
		mib, memoryErr := strconv.ParseFloat(fields[2], 64)
		compared, comparedErr := strconv.Atoi(fields[3])
		differing, differingErr := strconv.Atoi(fields[4])
		listed, listedErr := strconv.Atoi(fields[5])
		if timeErr != nil || memoryErr != nil || comparedErr != nil || differingErr != nil || listedErr != nil {
			fail("chart: every field after the project is a number in " + strconv.Quote(lines.Text()))
		}
		name := fields[0]
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
		times[name] = append(times[name], seconds*1000)
		memories[name] = append(memories[name], mib)
		sizes[name] = [3]int{compared, differing, listed}
	}
	if len(order) == 0 {
		fail("chart: the input holds no runs")
	}

	out := results{Go: runtime.Version(), Platform: runtime.GOOS, Arch: runtime.GOARCH, Runs: runs}
	for _, name := range order {
		size := sizes[name]
		out.Rows = append(out.Rows, row{Project: name, Comparisons: size[0], Differences: size[1], Files: size[2], Time: spreadOf(times[name]), Memory: spreadOf(memories[name])})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fail("chart: " + err.Error())
	}
	write("results-projects.json", string(data)+"\n")
	write("results-projects.svg", draw(out))
	fmt.Printf("wrote results-projects.json and results-projects.svg for %d projects\n", len(order))
}

func spreadOf(values []float64) spread {
	sorted, n := slices.Sorted(slices.Values(values)), len(values)
	return spread{Min: sorted[0], Median: (sorted[(n-1)/2] + sorted[n/2]) / 2, Max: sorted[n-1]}
}

func draw(out results) string {
	sections := []struct{ heading, unit string }{
		{"Time per check, in ms", "ms"},
		{"Peak memory per check, in MiB", "MiB"},
	}
	var parts []string
	y := 16

	// Each section's bars share one scale, set by its largest value, so their lengths compare directly.
	for _, section := range sections {
		y += 34
		parts = append(parts, fmt.Sprintf(`<text x="0" y="%d" class="heading">%s</text>`, y, section.heading))
		y += 12
		values := make([]float64, len(out.Rows))
		for index, r := range out.Rows {
			values[index] = r.Time.Median
			if section.unit == "MiB" {
				values[index] = r.Memory.Median
			}
		}
		largest := slices.Max(values)
		for index, r := range out.Rows {
			parts = append(parts, fmt.Sprintf(`<text x="0" y="%d" class="label">%s</text>`, y+barHeight-3, r.Project))
			parts = append(parts, fmt.Sprintf(`<text x="0" y="%d" class="size">%d comparisons, %d differences, %d files</text>`, y+barHeight+11, r.Comparisons, r.Differences, r.Files))
			parts = append(parts, fmt.Sprintf(`<rect x="%d" y="%d" width="%.1f" height="%d" rx="3" class="bar"/>`, labelWidth, y, max(2, values[index]/largest*barWidth), barHeight))
			parts = append(parts, fmt.Sprintf(`<text x="%d" y="%d" text-anchor="end" class="value">%.1f %s</text>`, width, y+barHeight-3, values[index], section.unit))
			y += barHeight + 14 + groupGap
		}
	}

	title := "parity check on real projects"
	subtitle := fmt.Sprintf("Median of %d runs, %s on %s %s", out.Runs, out.Go, out.Platform, out.Arch)
	style := strings.Join([]string{
		fmt.Sprintf(".label, .size, .value, .title, .heading { font: 13px ui-sans-serif, system-ui, sans-serif; fill: %s }", palette["text"]),
		".title { font-size: 14px; font-weight: 600 }",
		".size { font-size: 11px }",
		".value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px }",
		fmt.Sprintf(".heading { font-weight: 600; fill: %s }", palette["heading"]),
		fmt.Sprintf(".bar { fill: %s }", palette["bar"]),
	}, " ")
	lines := []string{
		// Only a viewBox, with no fixed width or height, so the chart scales to fill the page it sits on.
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" aria-label="%s. %s">`, width, y, title, subtitle),
		"<style>" + style + "</style>",
		fmt.Sprintf(`<text x="0" y="16" class="title">%s</text>`, title),
		fmt.Sprintf(`<text x="%d" y="16" text-anchor="end" class="label">%s</text>`, width, subtitle),
	}
	lines = append(lines, parts...)
	lines = append(lines, "</svg>", "")
	return strings.Join(lines, "\n")
}

func write(name, text string) {
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		fail("chart: " + err.Error())
	}
}

var exit = os.Exit

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	exit(2)
}
