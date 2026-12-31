package main

import (
	"strings"
	"testing"
)

const data = `{"version":1,"charts":[
{"file":"assets/time.svg","title":"Time","unit":"ms","date":"2026-01-01","computer":"old","rows":[{"name":"ours","version":"v1","value":2,"ours":true},{"name":"theirs","version":"v1","value":3}]},
{"file":"assets/size.svg","title":"Lines","unit":"lines","date":"2026-01-01","rows":[{"name":"ours","value":5}]}]}`

func TestDatedChangesOnlyTheChartsMeasured(t *testing.T) {
	got, err := dated([]byte(data), []string{"assets/time.svg"}, "2026-12-31", "new", []*row{{Tool: "theirs", Version: "v3"}, {Tool: "ours", Version: "v2"}})
	want := `{"version":1,"charts":[` +
		`{"computer":"new","date":"2026-12-31","file":"assets/time.svg","rows":[{"name":"ours","ours":true,"value":2,"version":"v2"},{"name":"theirs","value":3,"version":"v3"}],"title":"Time","unit":"ms"},` +
		`{"date":"2026-01-01","file":"assets/size.svg","rows":[{"name":"ours","value":5}],"title":"Lines","unit":"lines"}]}`
	if err != nil || string(got) != want {
		t.Fatalf("got the error %v and\n%s\nwant\n%s", err, got, want)
	}
}

func TestDatedRefusesWhatItCannotPlace(t *testing.T) {
	for _, test := range []struct{ name, text, chart, tool, want string }{
		{"a chart that is not there", data, "assets/memory.svg", "ours", "charts.json has 0 of the charts assets/memory.svg"},
		{"a tool without a row", data, "assets/time.svg", "other", "no row is named other"},
		{"a file that is no JSON", "{", "assets/time.svg", "ours", "unexpected end"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := dated([]byte(test.text), []string{test.chart}, "", "", []*row{{Tool: test.tool}}); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got the error %v, want %s", err, test.want)
			}
		})
	}
}

func TestPeakLinesReadAsGNUTimeWritesThem(t *testing.T) {
	want := "Command being timed: \"tool\"\nMaximum resident set size (kbytes): 2048\nCommand being timed: \"tool\"\nMaximum resident set size (kbytes): 2050\n"
	if got := peakLines("tool", []float64{2048, 2050}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestProcessorIsNamedShort(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{"processor\t: 0\nmodel name\t: Intel(R) Core(TM) i7-8700K CPU @ 3.70GHz\n", "Core i7-8700K"},
		{"model name\t: AMD Ryzen 9 7950X\n", "AMD Ryzen 9 7950X"},
		{"", "unknown processor"},
	} {
		if got := processor(test.text); got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}
