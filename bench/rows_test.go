package main

import (
	"slices"
	"strings"
	"testing"
)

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

func TestARunEndsAsTheTimedOnesDid(t *testing.T) {
	timed := row{Tool: "tool", code: 1}
	if err := timed.endsAsTimed(1); err != nil {
		t.Errorf("a run that ended with 1 was refused: %v", err)
	}
	if err := timed.endsAsTimed(3); err == nil || !strings.Contains(err.Error(), "tool ended with 3") {
		t.Errorf("a run that ended with 3 gave %v", err)
	}
}

func TestKibOfReadsOneNumber(t *testing.T) {
	if got, err := kibOf([]byte("2048\n")); got != 2048 || err != nil {
		t.Errorf("got %v and %v", got, err)
	}
	if _, err := kibOf([]byte("Command exited with non-zero status 1\n2048\n")); err == nil {
		t.Error("a line of words was read as a number")
	}
}

func TestHyperfineArgsNameEachCommand(t *testing.T) {
	args := hyperfineArgs(40, "times.json", []*row{{Tool: "ours", command: "motto help"}, {Tool: "theirs", command: "other"}})
	for _, want := range [][]string{{"--runs", "40", "--export-json", "times.json"}, {"--command-name", "ours", "motto help", "--command-name", "theirs", "other"}} {
		if !strings.Contains(strings.Join(args, "|"), strings.Join(want, "|")) {
			t.Errorf("%q lacks %q", args, want)
		}
	}
}

func TestSummaryAndChart(t *testing.T) {
	values := []float64{0.004, 0.001, 0.002, 0.003}
	if got, want := summary(slices.Clone(values), 1000), (spread{1, 2.5, 4}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	rows := []*row{{Tool: "ours", Time: spread{Median: 1126.15}}, {Tool: "theirs", Time: spread{Median: 2252.3}}}
	got := string(chart("Time", "ms", rows, func(r *row) float64 { return r.Time.Median }))
	for _, want := range []string{`aria-label="Time, of ours, theirs"`, `width="230.0" height="14" rx="3" class="ours"`, `width="460.0" height="14" rx="3" class="theirs"`, `>2,252.3 ms</text>`} {
		if !strings.Contains(got, want) {
			t.Errorf("the chart lacks %s:\n%s", want, got)
		}
	}
}
