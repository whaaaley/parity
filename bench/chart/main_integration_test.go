package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// run charts the input with the given number of runs in a new folder, and gives what it printed on stderr when it exited.
func run(t *testing.T, runs, input string) (refusal string) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("runs", []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	in, inErr := os.Open("runs")
	printed, outErr := os.Create("printed")
	if inErr != nil || outErr != nil {
		t.Fatal(inErr, outErr)
	}
	stdin, stderr, args, leave := os.Stdin, os.Stderr, os.Args, exit
	os.Stdin, os.Stderr, os.Args = in, printed, []string{"chart", runs}
	exit = func(code int) { panic(code) }
	defer func() {
		os.Stdin, os.Stderr, os.Args, exit = stdin, stderr, args, leave
		in.Close()
		printed.Close()
		if code := recover(); code != nil {
			text, err := os.ReadFile("printed")
			if code != 2 || err != nil {
				t.Fatalf("exited with %v: %v", code, err)
			}
			refusal = string(text)
		}
	}()
	main()
	return ""
}

func TestChartsTheMedianOfEachProject(t *testing.T) {
	if refusal := run(t, "4", "even 4 4 1 2 3\nodd 3 3 1 2 3\neven 1 1 1 2 3\nodd 1 1 1 2 3\neven 3 3 1 2 3\nodd 2 2 1 2 3\neven 2 2 1 2 3\n"); refusal != "" {
		t.Fatal(refusal)
	}
	text, err := os.ReadFile("results-projects.json")
	if err != nil {
		t.Fatal(err)
	}
	var out results
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	for i, want := range []row{
		{"even", 1, 2, 3, spread{1000, 2500, 4000}, spread{1, 2.5, 4}},
		{"odd", 1, 2, 3, spread{1000, 2000, 3000}, spread{1, 2, 3}},
	} {
		if out.Rows[i] != want {
			t.Errorf("row %d is %+v, want %+v", i, out.Rows[i], want)
		}
	}
	if chart, err := os.ReadFile("results-projects.svg"); err != nil || !strings.Contains(string(chart), ">2.5 MiB<") {
		t.Errorf("the chart lacks the median 2.5 MiB: %v", err)
	}
}

func TestRefusesInputItCannotChart(t *testing.T) {
	for _, c := range []struct{ runs, input, want string }{
		{"x", "", "the first argument is the number of runs"},
		{"1", "p 1 2\n", "each line is <project>"},
		{"1", "p 1 2 3 4 x\n", "every field after the project is a number"},
		{"1", "", "the input holds no runs"},
	} {
		if refusal := run(t, c.runs, c.input); !strings.Contains(refusal, c.want) {
			t.Errorf("%q with %s runs: %q, want %q", c.input, c.runs, refusal, c.want)
		}
	}
}
