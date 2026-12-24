package report

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/testtree"
)

func TestExitCode(t *testing.T) {
	one := []check.Finding{{Path: "a.ts"}}
	cases := []struct {
		name   string
		report check.Report
		want   int
	}{
		{"passes with nothing left", check.Report{}, 0},
		{"passes with only explained findings and work listed", check.Report{Explained: one, ToAlign: one, ToAdopt: one}, 0},
		{"fails on an unexplained finding", check.Report{Unexplained: one}, 1},
		{"fails on a missing file", check.Report{Missing: one}, 1},
		{"fails on an extra file", check.Report{Extra: one}, 1},
		{"fails on a stale answer", check.Report{Stale: []check.StaleAnswer{{Key: "a.ts"}}}, 1},
		{"fails on a pattern with no instance", check.Report{Empty: []string{"feature"}}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ExitCode(c.report); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	report := check.Report{
		Explained:   []check.Finding{{Path: "env.ts", ID: "aaaaaaaaaaaa", Answer: answers.Answer{Why: "binds R2"}}},
		Unexplained: []check.Finding{{Pattern: "domain", Path: "note.router.ts", ID: "bbbbbbbbbbbb", Instances: []string{"feed", "tag"}}},
		Missing:     []check.Finding{{Path: "copier.yml"}},
		Extra:       []check.Finding{{Path: "deno.json"}},
		ToAlign:     []check.Finding{{Path: "package.json", ID: "cccccccccccc", Answer: answers.Answer{Why: "copy it"}}},
		ToAdopt:     []check.Finding{{Path: "konsistent.json", ID: "dddddddddddd", Answer: answers.Answer{Why: "take it"}}},
		Stale:       []check.StaleAnswer{{Key: "README.md", ID: "eeeeeeeeeeee", Answer: answers.Answer{Why: "old"}}},
		Empty:       []string{"feature"},
	}

	t.Run("prints every unsettled finding as one line under its heading", func(t *testing.T) {
		lines := strings.Split(Render(report, false), "\n")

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
		if strings.Contains(Render(report, false), "binds R2") || !strings.Contains(Render(report, true), "binds R2") {
			t.Fatal("explained findings show only with --all")
		}
	})
}

func TestRenderHunks(t *testing.T) {
	hunks := []diff.Hunk{{ID: "aaaaaaaaaaaa", Template: []string{"x = 1"}, Project: []string{"x = 2"}}}
	recorded := answers.Answers{Files: map[string]map[string][]answers.Answer{"a.ts": {"aaaaaaaaaaaa": {{Why: "Starkeep sets 2", Verdict: answers.VerdictProject, Behavior: "Starkeep counts to 2", Notes: "Checked."}}}}}

	lines := strings.Split(RenderHunks("a.ts", hunks, recorded), "\n")

	for _, want := range []string{"a.ts aaaaaaaaaaaa", "-x = 1", "+x = 2", "answered project: Starkeep sets 2", "behavior: Starkeep counts to 2", "notes: Checked."} {
		if !slices.Contains(lines, want) {
			t.Fatalf("missing line %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func TestShowReturns(t *testing.T) {
	for text, want := range map[string]string{"": "", "a": "a", "a\r": "a^M", "a\r\nb\n": "a^M\nb\n", "a\r\nb\r": "a^M\nb^M", "a\rb": "a\rb"} {
		if got := ShowReturns(text); got != want {
			t.Errorf("ShowReturns(%q) = %q, want %q", text, got, want)
		}
	}

	hunks := []diff.Hunk{{ID: "aaaaaaaaaaaa", Template: []string{"same"}, Project: []string{"same\r"}}}
	if got := RenderHunks("a.txt", hunks, answers.Answers{}); got != "a.txt aaaaaaaaaaaa\n-same\n+same^M\n" {
		t.Fatalf("a hunk of one line ending prints %q", got)
	}
}

func TestRenderBlocks(t *testing.T) {
	block := diff.Block{ID: "bbbbbbbbbbbb", Start: 4, Lines: []string{"func listNotes() {", "  return all()", "}"}}
	lacking := []diff.Lacking{{Block: block, Instance: "tag", Missing: []int{1}}, {Block: block, Instance: "feed", Missing: []int{0, 1, 2}, Whole: true}}

	lines := strings.Split(RenderBlocks("domain", "note.router.ts", lacking, answers.Answers{}), "\n")

	for _, want := range []string{"domain:note.router.ts bbbbbbbbbbbb, lines 5 to 7", "  func listNotes() {", "  feed: lacks the whole block", "  tag: lacks line 6"} {
		if !slices.Contains(lines, want) {
			t.Fatalf("missing line %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
}

func TestRenderBlocksCallsABlockWithABlankLineWhole(t *testing.T) {
	template := diff.LinesOf("import a\n\nfunc f() {\n  x()\n}\n")
	lacking := diff.LackingIn(diff.CutBlocks(template), template, nil, diff.LinesOf("q()\n"), "tag")

	if text := RenderBlocks("domain", "r.ts", lacking, answers.Answers{}); !strings.Contains(text, "tag: lacks the whole block") {
		t.Fatalf("a blank line inside a wholly absent block does not make it partial:\n%s", text)
	}
}

func TestRenderBlocksSummarizesBinary(t *testing.T) {
	block := diff.Block{ID: "bbbbbbbbbbbb", Lines: []string{"\x89PNG\x00\x01"}}
	lacking := []diff.Lacking{{Block: block, Instance: "tag", Missing: []int{0}, Whole: true}}

	if text := RenderBlocks("domain", "logo.png", lacking, answers.Answers{}); strings.Contains(text, "\x00") || !strings.Contains(text, "binary, 6 bytes") {
		t.Fatalf("got %q", text)
	}
}

func TestAModeHunkSaysWhichSideRuns(t *testing.T) {
	hunks := []diff.Hunk{diff.ModeHunk(true)}
	if got := RenderHunks("run.sh", hunks, answers.EmptyAnswers()); !strings.Contains(got, "-\\ Executable\n+\\ Not executable\n") {
		t.Errorf("got %q", got)
	}
	for text, want := range map[string]string{"a\nb\nc\n": "on 3 lines, 100%", "": "on 0 lines, 100%"} {
		if got := MatchShare("run.sh", diff.LinesOf(text), hunks); !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestEachInstanceFindsItsAnswerThroughAnIndex(t *testing.T) {
	answer := answers.Answer{Why: "on purpose", Verdict: answers.VerdictReference, Lacking: map[string]string{}}
	var lacking []diff.Lacking
	var instances []pairs.Instance
	for i := range 40000 {
		name := fmt.Sprintf("f%05d", i)
		lacking = append(lacking, diff.Lacking{Block: diff.Block{ID: "b", Lines: []string{"x"}}, Instance: name, Hash: "h"})
		instances = append(instances, pairs.Instance{Name: name})
		answer.Instances = append(answer.Instances, name)
		answer.Lacking[name] = "h"
	}
	whole := answers.Answer{Why: "on purpose", Verdict: answers.VerdictReference, Instances: answer.Instances}
	recorded := answers.EmptyAnswers()
	recorded.Patterns["p"] = map[string]map[string][]answers.Answer{"x.ts": {"b": {answer}}, "y.ts": {answers.WholeFileID: {whole}}}
	differences := check.Differences{
		Lacking:      map[string]map[string][]diff.Lacking{"p": {"x.ts": lacking}},
		LackingFiles: map[string]map[string][]pairs.Instance{"p": {"y.ts": instances}},
		Instances:    map[string][]pairs.Instance{"p": instances},
	}

	start := testtree.Spent()
	report := check.Check(differences, recorded)
	if elapsed := testtree.Spent() - start; len(report.Unexplained)+len(report.Missing)+len(report.Stale) != 0 || len(report.ToAdopt) != 2 || len(report.ToAdopt[0].Instances) != 40000 || len(report.ToAdopt[1].Instances) != 40000 || elapsed > 500*time.Millisecond {
		t.Fatalf("checking 40,000 instances lacking a block and a file gave %+v findings to adopt in %v", len(report.ToAdopt), elapsed)
	}
	start = testtree.Spent()
	if text := RenderBlocks("p", "x.ts", lacking, recorded); strings.Count(text, "on purpose") != 40000 || testtree.Spent()-start > 500*time.Millisecond {
		t.Errorf("rendering 40,000 instances lacking a block showed %d answers in %v", strings.Count(text, "on purpose"), testtree.Spent()-start)
	}
	start = testtree.Spent()
	if text := RenderLackedFiles("p", "y.ts", instances, recorded); strings.Count(text, "lacks the whole file") != 40000 || strings.Count(text, "on purpose") != 40000 || testtree.Spent()-start > 500*time.Millisecond {
		t.Errorf("rendering 40,000 instances lacking a file showed %d answers in %v", strings.Count(text, "on purpose"), testtree.Spent()-start)
	}
}

func TestRenderBlocksSeparatesBlocksWithABlankLine(t *testing.T) {
	first := diff.Block{ID: "aaaaaaaaaaaa", Start: 0, Lines: []string{"import a"}}
	second := diff.Block{ID: "bbbbbbbbbbbb", Start: 2, Lines: []string{"x()"}}
	lacking := []diff.Lacking{{Block: second, Instance: "tag", Missing: []int{0}, Whole: true}, {Block: first, Instance: "tag", Missing: []int{0}, Whole: true}}

	text := RenderBlocks("domain", "r.ts", lacking, answers.Answers{})

	if !strings.HasPrefix(text, "domain:r.ts aaaaaaaaaaaa, lines 1 to 1\n") || !strings.Contains(text, "\n\ndomain:r.ts bbbbbbbbbbbb, lines 3 to 3\n") {
		t.Fatalf("two blocks print in file order with a blank line between:\n%s", text)
	}
}

func TestRenderCoverageKeepsEachNameOnItsLine(t *testing.T) {
	got := RenderCoverage(check.Coverage{Total: 3, Uncovered: map[string][]string{"not included": {"x\nnext: y", "b\xffd", "é a"}}})
	if want := "not included (3)\n  \"x\\nnext: y\"\n  \"b\\xffd\"\n  é a\ncoverage: 0 of 3 project files have a counterpart (0%)\n"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
