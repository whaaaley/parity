package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type row struct {
	Tool    string
	Version string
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

// timedWell refuses hyperfine's results when a run is missing or ended otherwise, and keeps the code each row's runs ended with.
func timedWell(text []byte, runs int, rows []*row) error {
	var timed struct {
		Results []struct {
			Times []float64 `json:"times"`
			Codes []int     `json:"exit_codes"`
		} `json:"results"`
	}
	if err := json.Unmarshal(text, &timed); err != nil {
		return err
	}
	if len(timed.Results) != len(rows) {
		return fmt.Errorf("hyperfine gave %d results for %d commands", len(timed.Results), len(rows))
	}
	for i, result := range timed.Results {
		if len(result.Times) != runs || len(result.Codes) != runs {
			return fmt.Errorf("hyperfine gave %d times and %d exit codes for %d runs of %s", len(result.Times), len(result.Codes), runs, rows[i].Tool)
		}
		// The script that starts this has checked what one run finds, so every run must end as the first did.
		if slices.ContainsFunc(result.Codes, func(code int) bool { return code != result.Codes[0] }) {
			return fmt.Errorf("%s did not end the same way each time: %v", rows[i].Tool, result.Codes)
		}
		rows[i].code = result.Codes[0]
	}
	return nil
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
