package main

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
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
	code    int
}

// warmup rounds only warm the caches, and are not counted.
const warmup = 3

// hyperfineArgs times the rows' commands. They run without a shell, whose own start would count, and through a pipe, since some tools do less when nobody reads them.
func hyperfineArgs(runs int, file string, rows []*row) []string {
	args := []string{"--shell=none", "--output=pipe", "--ignore-failure", "--style=basic", "--warmup", strconv.Itoa(warmup), "--runs", strconv.Itoa(runs), "--export-json", file}
	for _, r := range rows {
		args = append(args, "--command-name", r.Tool, r.command)
	}
	return args
}

// timings gives each row's times out of hyperfine's results, and keeps the code its runs ended with.
func timings(text []byte, runs int, rows []*row) ([][]float64, error) {
	var timed struct {
		Results []struct {
			Times []float64 `json:"times"`
			Codes []int     `json:"exit_codes"`
		} `json:"results"`
	}
	if err := json.Unmarshal(text, &timed); err != nil {
		return nil, err
	}
	if len(timed.Results) != len(rows) {
		return nil, fmt.Errorf("hyperfine gave %d results for %d commands", len(timed.Results), len(rows))
	}
	var times [][]float64
	for i, result := range timed.Results {
		if len(result.Times) != runs || len(result.Codes) != runs {
			return nil, fmt.Errorf("hyperfine gave %d times and %d exit codes for %d runs of %s", len(result.Times), len(result.Codes), runs, rows[i].Tool)
		}
		// The script that starts this has checked what one run finds, so every run must end as the first did.
		if slices.ContainsFunc(result.Codes, func(code int) bool { return code != result.Codes[0] }) {
			return nil, fmt.Errorf("%s did not end the same way each time: %v", rows[i].Tool, result.Codes)
		}
		rows[i].code = result.Codes[0]
		times = append(times, result.Times)
	}
	return times, nil
}

// endsAsTimed refuses a measured run that ended otherwise than the timed ones, since GNU time writes a peak for a tool that never ran too.
func (r *row) endsAsTimed(code int) error {
	if code != r.code {
		return fmt.Errorf("%s ended with %d while its memory was measured, and with %d while it was timed", r.Tool, code, r.code)
	}
	return nil
}

// kibOf reads the peak that GNU time wrote.
func kibOf(text []byte) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(string(text)), 64)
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
<text x="720" y="%d" text-anchor="end" class="value">%s %s</text>
`, y, r.Tool, r.Version, y-11, pick(r)/most*460, class, y, grouped(fmt.Sprintf("%.1f", pick(r))), unit)
	}
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 720 %d" role="img" aria-label="%s, of %s">
<style>.label, .value, .title { font: 13px ui-sans-serif, system-ui, sans-serif; fill: #6e7781 } .title { font-size: 14px; font-weight: 600 } .value { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px } .theirs { fill: #8c959f; fill-opacity: 0.6 } .ours { fill: #2f81f7 }</style>
<text x="0" y="16" class="title">%s</text>
%s</svg>
`, 28+22*len(rows), title, strings.Join(tools, ", "), title, bars.String())
}

var long = regexp.MustCompile(`\d{4,}`)

// grouped writes 2252.3 as 2,252.3.
func grouped(text string) string {
	return long.ReplaceAllStringFunc(text, func(n string) string {
		for at := len(n) - 3; at > 0; at -= 3 {
			n = n[:at] + "," + n[at:]
		}
		return n
	})
}
