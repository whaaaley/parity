package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

const skillLine = "skill: read the parity skill before acting on this output"

const findingsHint = "hint: each finding asks which side holds the better design; a project answer needs the product behavior aligning would change"

const findingsDont = "don't: answer project on a difference no product behavior needs"

const refusalDont = "don't: edit parity.answers.json by hand to get past a refusal"

// Runs one command against a project and returns its standard output, failing the test on an error.
func outputOf(t *testing.T, root string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if _, err := run(root, args, &out); err != nil {
		t.Fatalf("%s: %v", strings.Join(args, " "), err)
	}
	return out.String()
}

// Runs one command through Run from the project's root and returns its standard error.
func refusalOf(t *testing.T, root string, args ...string) string {
	t.Helper()
	t.Chdir(root)
	var stderr bytes.Buffer
	if code := Run(args, io.Discard, &stderr); code != 2 {
		t.Fatalf("%s: got %d, want a refusal:\n%s", strings.Join(args, " "), code, stderr.String())
	}
	return stderr.String()
}

func endsWithBlock(t *testing.T, output string, lines ...string) {
	t.Helper()
	if want := "\n\n" + strings.Join(lines, "\n") + "\n"; !strings.HasSuffix(output, want) {
		t.Fatalf("want the output to end with:%s\ngot:\n%s", want, output)
	}
}

func hunkID(t *testing.T, root, path string) string {
	t.Helper()
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	hunks := differences.Hunks[path]
	if len(hunks) != 1 {
		t.Fatalf("want one hunk in %s, got %+v", path, hunks)
	}
	return hunks[0].ID
}

func TestCheckGuidance(t *testing.T) {
	t.Run("sends an unexplained literal finding to diff by its path", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, findingsDont, "next: run parity diff a.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("sends a pattern finding to diff by its template file, naming its key after for", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"},
		)

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, findingsDont, "next: run parity diff domains/notes/note.router.ts for domain:note.router.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("names the comparison of the first finding when the config names several", func(t *testing.T) {
		root := twoComparisons(t)

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, findingsDont, "next: run parity diff --against blueprint a.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("sends a stale answer to forget by its key and id", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		id := hunkID(t, root, "a.ts")
		outputOf(t, root, "answer", "a.ts", id, "--verdict", "align", "--why", "copy it")
		if err := os.WriteFile(filepath.Join(root, "a.ts"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, "hint: a stale answer names a difference that changed or is gone, so its reason may no longer hold", skillLine, "next: run parity forget a.ts "+id)
	})

	t.Run("sends a comparison the config no longer names to forget", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
		if err := os.WriteFile(filepath.Join(root, "parity.answers.json"), []byte(`{ "old": { "files": {}, "patterns": {} } }`), 0o644); err != nil {
			t.Fatal(err)
		}

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, skillLine, "next: run parity forget --against old")
	})

	t.Run("asks for a pattern's instances when it has none", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n"})

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, skillLine, "next: list the pattern's instances in tools.config.json, or fix its to or exclude")
	})

	t.Run("names the first to-align work once every difference has a verdict", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		id := hunkID(t, root, "a.ts")
		outputOf(t, root, "answer", "a.ts", id, "--verdict", "align", "--why", "copy it")

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, skillLine, "next: align a.ts "+id+" to the better design")
	})

	t.Run("points only to-adopt work at the template's to-do list", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		id := hunkID(t, root, "a.ts")
		outputOf(t, root, "answer", "a.ts", id, "--verdict", "reference", "--why", "the template takes 2")

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, "hint: to-adopt work is finished in the template, whose own loop takes the project's version, after which this answer goes stale and is forgotten", skillLine, "next: check the template's to-do list holds a.ts "+id+", then stop")
	})

	t.Run("takes an unexplained finding before to-align work and a stale answer", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "b.ts": "1\n", "c.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "2\n", "c.ts": "2\n"})
		outputOf(t, root, "answer", "a.ts", hunkID(t, root, "a.ts"), "--verdict", "align", "--why", "copy it")
		outputOf(t, root, "answer", "b.ts", hunkID(t, root, "b.ts"), "--verdict", "align", "--why", "copy it")
		if err := os.WriteFile(filepath.Join(root, "b.ts"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, findingsDont, "next: run parity diff c.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("takes a later comparison's unexplained finding before an earlier one's to-align work", func(t *testing.T) {
		root := twoComparisons(t)
		outputOf(t, root, "answer", "a.ts", hunkID(t, root, "a.ts"), "--against", "blueprint", "--verdict", "align", "--why", "copy it")

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, findingsDont, "next: run parity diff --against crush ci.yaml, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("prints no block when nothing is outstanding", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		output := outputOf(t, root, "check")

		if strings.Contains(output, "skill:") || strings.Contains(output, "next:") {
			t.Fatalf("a settled check adds no block, got:\n%s", output)
		}
	})
}

func TestCommandGuidance(t *testing.T) {
	t.Run("diff asks to align, propose or ask the maintainer", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		output := outputOf(t, root, "diff", "a.ts")

		endsWithBlock(t, output, "hint: a difference the code can remove is removed, not answered; where the files cannot show which side is better, ask the maintainer", skillLine, "next: align the two sides, or propose a verdict with its reason, or put the question to the maintainer with both sides")
	})

	t.Run("diff of a one-sided file with no final newline still sets the block apart", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "b.ts": "x"})

		output := outputOf(t, root, "diff", "b.ts")

		if !strings.Contains(output, "x\n\nhint: ") {
			t.Fatalf("the block starts after a blank line, got:\n%s", output)
		}
	})

	t.Run("answer and forget send the agent back to check", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		id := hunkID(t, root, "a.ts")

		answered := outputOf(t, root, "answer", "a.ts", id, "--verdict", "align", "--why", "copy it")
		forgotten := outputOf(t, root, "forget", "a.ts", id)

		endsWithBlock(t, answered, skillLine, "next: run parity check")
		endsWithBlock(t, forgotten, skillLine, "next: run parity check")
	})

	t.Run("coverage prints no block", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "b.ts": "x\n"})

		output := outputOf(t, root, "coverage")

		if strings.Contains(output, "skill:") {
			t.Fatalf("coverage's listing is the work, got:\n%s", output)
		}
	})
}

func TestRefusalGuidance(t *testing.T) {
	t.Run("a project verdict with no behavior names the flag", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"copier.yml": "x\n"}, map[string]string{})

		stderr := refusalOf(t, root, "answer", "copier.yml", "--verdict", "project", "--why", "Starkeep renders no template")

		endsWithBlock(t, stderr, skillLine, refusalDont, "next: run parity answer again with --behavior naming the product behavior aligning would change, or align the two sides")
	})

	t.Run("a path no comparison holds sends the agent to coverage", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		stderr := refusalOf(t, root, "check", "nowhere.ts")

		endsWithBlock(t, stderr, skillLine, refusalDont, "next: run parity coverage")
	})

	t.Run("any other refusal warns off a hand edit and names no step", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		stderr := refusalOf(t, root, "merge")

		endsWithBlock(t, stderr, skillLine, refusalDont)
	})
}
