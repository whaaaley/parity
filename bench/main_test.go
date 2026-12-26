package main

import (
	"os/exec"
	"path/filepath"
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

func TestTimingsRefusesResultsWithNumbersMissing(t *testing.T) {
	for _, test := range []struct {
		name string
		text string
		want string
	}{
		{"every run ended the same way", `{"results":[{"times":[0.1,0.2],"exit_codes":[1,1]}]}`, ""},
		{"no exit codes", `{"results":[{"times":[0.1,0.2]}]}`, "hyperfine gave 2 times and 0 exit codes for 2 runs of tool"},
		{"an empty list of exit codes", `{"results":[{"times":[0.1,0.2],"exit_codes":[]}]}`, "hyperfine gave 2 times and 0 exit codes for 2 runs of tool"},
		{"a time too few", `{"results":[{"times":[0.1],"exit_codes":[1,1]}]}`, "hyperfine gave 1 times and 2 exit codes for 2 runs of tool"},
		{"a command without a result", `{"results":[]}`, "hyperfine gave 0 results for 1 commands"},
		{"a run that ended otherwise", `{"results":[{"times":[0.1,0.2],"exit_codes":[1,2]}]}`, "tool did not end the same way each time: [1 2]"},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := []*row{{Tool: "tool"}}
			times, err := timings([]byte(test.text), 2, rows)
			if test.want != "" {
				if err == nil || err.Error() != test.want {
					t.Fatalf("got the error %v, want %s", err, test.want)
				}
				return
			}
			if err != nil || len(times) != 1 || rows[0].code != 1 {
				t.Fatalf("got the times %v, the code %d and the error %v", times, rows[0].code, err)
			}
		})
	}
}
