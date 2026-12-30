package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

const skillLine = "skill: read the parity skill before acting on this output"

const findingsHint = "hint: each finding asks which side holds the better design; a project answer needs the product behavior aligning would change"

// Runs one command against a project and returns its standard output, failing the test on an error.
func outputOf(t *testing.T, root string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if _, err := run(root, args, &out); err != nil {
		t.Fatalf("%s: %v", strings.Join(args, " "), err)
	}
	return out.String()
}

// Runs one command and returns what it prints on standard error, failing the test unless it refuses.
func refusalOf(t *testing.T, root string, args ...string) string {
	t.Helper()
	code, stderr := attempt(root, args...)
	if code != 2 {
		t.Fatalf("%s: got %d, want a refusal:\n%s", strings.Join(args, " "), code, stderr)
	}
	return stderr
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
	for _, c := range []struct {
		name              string
		template, project map[string]string
		args, ending      []string
	}{
		{"sends an unexplained literal finding to diff by its path", map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"}, []string{"check"}, []string{findingsHint, skillLine, "next: run parity diff a.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next"}},
		{"sends a pattern finding to diff by its template file, naming its key after for", map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"}, []string{"check"}, []string{findingsHint, skillLine, "next: run parity diff domains/notes/note.router.ts for domain:note.router.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next"}},
		{"asks for a pattern's instances when it has none", map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n"}, []string{"check"}, []string{skillLine, "next: list the pattern's instances in .parity/blueprint.toml, or fix its to or exclude"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			output := outputOf(t, testtree.Projects(t, c.template, c.project), c.args...)

			endsWithBlock(t, output, c.ending...)
		})
	}

	t.Run("names the comparison of the first finding when the config names several", func(t *testing.T) {
		root := twoComparisons(t, "2\n", "y\n")

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, "next: run parity diff --against blueprint a.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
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
		if err := os.WriteFile(filepath.Join(root, ".parity", "old.answers.toml"), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, skillLine, "next: run parity forget --against old")
	})

	for _, c := range []struct {
		name, verdict, why string
		ending             func(id string) []string
	}{
		{"names the first to-align work once every difference has a verdict", "align", "copy it", func(id string) []string {
			return []string{skillLine, "next: align a.ts " + id + " to the better design"}
		}},
		{"points only to-adopt work at the template's to-do list", "reference", "the template takes 2", func(id string) []string {
			return []string{"hint: to-adopt work is finished in the template, whose own loop takes the project's version, after which this answer goes stale and is forgotten", skillLine, "next: check the template's to-do list holds a.ts " + id + ", then stop"}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
			id := hunkID(t, root, "a.ts")
			outputOf(t, root, "answer", "a.ts", id, "--verdict", c.verdict, "--why", c.why)

			endsWithBlock(t, outputOf(t, root, "check"), c.ending(id)...)
		})
	}

	t.Run("takes an unexplained finding before to-align work and a stale answer", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "b.ts": "1\n", "c.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "2\n", "c.ts": "2\n"})
		outputOf(t, root, "answer", "a.ts", hunkID(t, root, "a.ts"), "--verdict", "align", "--why", "copy it")
		outputOf(t, root, "answer", "b.ts", hunkID(t, root, "b.ts"), "--verdict", "align", "--why", "copy it")
		if err := os.WriteFile(filepath.Join(root, "b.ts"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, "next: run parity diff c.ts, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
	})

	t.Run("takes a later comparison's unexplained finding before an earlier one's to-align work", func(t *testing.T) {
		root := twoComparisons(t, "2\n", "y\n")
		outputOf(t, root, "answer", "a.ts", hunkID(t, root, "a.ts"), "--against", "blueprint", "--verdict", "align", "--why", "copy it")

		output := outputOf(t, root, "check")

		endsWithBlock(t, output, findingsHint, skillLine, "next: run parity diff --against crush ci.yaml, judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next")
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

		endsWithBlock(t, stderr, skillLine, "next: run parity answer again with --behavior naming the product behavior aligning would change, or align the two sides")
	})

	for _, c := range []struct {
		name              string
		template, project map[string]string
		args, ending      []string
	}{
		{"a path no comparison holds sends the agent to coverage", map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"}, []string{"check", "nowhere.ts"}, []string{skillLine, "next: run parity coverage"}},
		{"any other refusal names no step", map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"}, []string{"merge"}, []string{skillLine}},
	} {
		t.Run(c.name, func(t *testing.T) {
			output := refusalOf(t, testtree.Projects(t, c.template, c.project), c.args...)

			endsWithBlock(t, output, c.ending...)
		})
	}

}
