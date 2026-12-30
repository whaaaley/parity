package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestPeakOfRefusesARunThatEndsUnlikeTheTimedOnes(t *testing.T) {
	// As the script that starts this finds it: macOS names GNU time gtime, and its own time has no such option.
	gnuTime, err := exec.LookPath("gtime")
	if err != nil {
		gnuTime, err = exec.LookPath("/usr/bin/time")
	}
	if err != nil || exec.Command(gnuTime, "--version").Run() != nil {
		t.Skip("GNU time is not installed")
	}
	for _, test := range []struct {
		name string
		row  row
		runs bool
	}{
		{"a program that does not exist", row{Tool: "gone", command: "/nonexistent/tool"}, false},
		{"a run that fails", row{Tool: "fails", command: "sh -c 'exit 3'"}, false},
		{"a run that ends as timed", row{Tool: "finds", command: "sh -c 'exit 1'", code: 1}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			peak, err := peakOf(gnuTime, filepath.Join(t.TempDir(), "peak"), t.TempDir(), &test.row)
			if (err == nil) != test.runs || (peak > 0) != test.runs {
				t.Fatalf("got a peak of %v KiB and the error %v", peak, err)
			}
		})
	}
}

func TestPeaksLeavesTheWarmupOut(t *testing.T) {
	count := 0.0
	got, err := peaks(2, func() (float64, error) { count++; return count, nil })
	if want := []float64{warmup + 1, warmup + 2}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v and %v, want %v", got, err, want)
	}
	broken := errors.New("broken")
	if got, err := peaks(2, func() (float64, error) { return 0, broken }); got != nil || err != broken {
		t.Errorf("a warmup that failed gave %v and %v", got, err)
	}
}
