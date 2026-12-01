package parity

import (
	"slices"
	"strings"
	"testing"
)

func TestExitCode(t *testing.T) {
	one := []Finding{{Path: "a.ts"}}
	cases := []struct {
		name   string
		report Report
		want   int
	}{
		{"passes with nothing left", Report{}, 0},
		{"passes with only explained findings and work listed", Report{Explained: one, ToAlign: one, ToAdopt: one}, 0},
		{"fails on an unexplained finding", Report{Unexplained: one}, 1},
		{"fails on a missing file", Report{Missing: one}, 1},
		{"fails on an extra file", Report{Extra: one}, 1},
		{"fails on a stale answer", Report{Stale: []StaleAnswer{{Key: "a.ts"}}}, 1},
		{"fails on a pattern with no instance", Report{Empty: []string{"feature"}}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := exitCode(c.report); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	report := Report{
		Explained:   []Finding{{Kind: kindHunk, Path: "env.ts", ID: "aaaaaaaaaaaa", Answer: Answer{Why: "binds R2"}}},
		Unexplained: []Finding{{Kind: kindBlock, Pattern: "domain", Path: "note.router.ts", ID: "bbbbbbbbbbbb", Instances: []string{"feed", "tag"}}},
		Missing:     []Finding{{Kind: kindFile, Path: "copier.yml"}},
		Extra:       []Finding{{Kind: kindFile, Path: "deno.json"}},
		ToAlign:     []Finding{{Kind: kindHunk, Path: "package.json", ID: "cccccccccccc", Answer: Answer{Why: "copy it"}}},
		ToAdopt:     []Finding{{Kind: kindHunk, Path: "konsistent.json", ID: "dddddddddddd", Answer: Answer{Why: "take it"}}},
		Stale:       []StaleAnswer{{Key: "README.md", ID: "eeeeeeeeeeee", Answer: Answer{Why: "old"}}},
		Empty:       []string{"feature"},
	}

	t.Run("prints every unsettled finding as one line under its heading", func(t *testing.T) {
		lines := strings.Split(render(report, false), "\n")

		for _, want := range []string{
			"unexplained (1)", "  domain:note.router.ts bbbbbbbbbbbb (feed, tag)",
			"missing (1)", "  copier.yml",
			"extra (1)", "  deno.json",
			"to align (1)", "  package.json cccccccccccc: copy it",
			"to adopt (1)", "  konsistent.json dddddddddddd: take it",
			"stale (1)", "  README.md eeeeeeeeeeee: old",
			"no instance (1)", "  feature",
		} {
			if !slices.Contains(lines, want) {
				t.Fatalf("missing line %q in:\n%s", want, strings.Join(lines, "\n"))
			}
		}
	})

	t.Run("leaves explained findings out unless all are asked for", func(t *testing.T) {
		if strings.Contains(render(report, false), "binds R2") || !strings.Contains(render(report, true), "binds R2") {
			t.Fatal("explained findings show only with --all")
		}
	})
}

func TestRenderHunks(t *testing.T) {
	hunks := []Hunk{{ID: "aaaaaaaaaaaa", Template: []string{"x = 1"}, Project: []string{"x = 2"}}}
	answers := Answers{Files: map[string]map[string][]Answer{"a.ts": {"aaaaaaaaaaaa": {{Why: "Starkeep sets 2", Verdict: verdictProject, Notes: "Checked."}}}}}

	lines := strings.Split(renderHunks("a.ts", hunks, answers), "\n")

	for _, want := range []string{"a.ts aaaaaaaaaaaa", "-x = 1", "+x = 2", "answered project: Starkeep sets 2", "notes: Checked."} {
		if !slices.Contains(lines, want) {
			t.Fatalf("missing line %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func TestRenderBlocks(t *testing.T) {
	block := Block{ID: "bbbbbbbbbbbb", Start: 4, Lines: []string{"func listNotes() {", "  return all()", "}"}}
	lacking := []Lacking{{Block: block, Instance: "tag", Missing: []int{1}}, {Block: block, Instance: "feed", Missing: []int{0, 1, 2}, Whole: true}}

	lines := strings.Split(renderBlocks("domain", "note.router.ts", lacking, Answers{}), "\n")

	for _, want := range []string{"domain:note.router.ts bbbbbbbbbbbb, lines 5 to 7", "  func listNotes() {", "  feed: lacks the whole block", "  tag: lacks line 6"} {
		if !slices.Contains(lines, want) {
			t.Fatalf("missing line %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func TestRenderBlocksCallsABlockWithABlankLineWhole(t *testing.T) {
	template := linesFrom("import a\n\nfunc f() {\n  x()\n}\n")
	lacking := lackingIn(cutBlocks(template), template, nil, linesFrom("q()\n"), "tag")

	if text := renderBlocks("domain", "r.ts", lacking, Answers{}); !strings.Contains(text, "tag: lacks the whole block") {
		t.Fatalf("a blank line inside a wholly absent block does not make it partial:\n%s", text)
	}
}

func TestRenderBlocksSummarizesBinary(t *testing.T) {
	block := Block{ID: "bbbbbbbbbbbb", Lines: []string{"\x89PNG\x00\x01"}}
	lacking := []Lacking{{Block: block, Instance: "tag", Missing: []int{0}, Whole: true}}

	if text := renderBlocks("domain", "logo.png", lacking, Answers{}); strings.Contains(text, "\x00") || !strings.Contains(text, "binary, 6 bytes") {
		t.Fatalf("got %q", text)
	}
}
