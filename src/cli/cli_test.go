package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/testtree"
)

func TestParseAnswerArgs(t *testing.T) {
	t.Run("reads the key, id, instances, verdict, reason and notes", func(t *testing.T) {
		request, err := parseAnswerArgs([]string{"domain:note.router.ts", "abc", "--instance", "billing", "--instance", "tag", "--verdict", "align", "--why", "copy it", "--notes", "checked"})

		want := answerRequest{Key: "domain:note.router.ts", ID: "abc", Instances: []string{"billing", "tag"}, Answer: answers.Answer{Why: "copy it", Verdict: answers.VerdictAlign, Notes: "checked"}}
		if err != nil || !reflect.DeepEqual(request, want) {
			t.Fatalf("got %+v, %v", request, err)
		}
	})

	t.Run("reads a project verdict's behavior", func(t *testing.T) {
		request, err := parseAnswerArgs([]string{"a.ts", "abc", "--verdict", "project", "--why", "Starkeep binds R2", "--behavior", "Starkeep stores bookmarks in R2"})

		if err != nil || request.Answer.Behavior != "Starkeep stores bookmarks in R2" {
			t.Fatalf("got %+v, %v", request, err)
		}
	})

	t.Run("reads a key with no id", func(t *testing.T) {
		request, err := parseAnswerArgs([]string{"domains/billing/**", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's"})

		if err != nil || request.ID != answers.WholeFileID || request.Key != "domains/billing/**" {
			t.Fatalf("got %+v, %v", request, err)
		}
	})

	refusals := []struct {
		name string
		args []string
	}{
		{"refuses no key", []string{"--verdict", "project", "--behavior", "x", "--why", "x"}},
		{"refuses an unknown verdict", []string{"a.ts", "abc", "--verdict", "keep", "--why", "x"}},
		{"refuses an empty reason", []string{"a.ts", "abc", "--verdict", "project", "--behavior", "x", "--why", ""}},
		{"refuses an unknown flag", []string{"a.ts", "abc", "--verdict", "project", "--behavior", "x", "--why", "x", "--hash", "y"}},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseAnswerArgs(refusal.args); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

func TestRunCheck(t *testing.T) {
	t.Run("passes once every file and block matches after the swaps", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"a.ts": "blueprint\n", "domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"a.ts": "starkeep\n", "domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n\nfunc listTags() {\n  items := all()\n  return items\n}\n"},
		)

		code, err := runCheck(at(t, root), nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("fails and lists a block every instance lacks", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"},
		)
		var out bytes.Buffer

		code, err := runCheck(at(t, root), nil, &out)

		if err != nil || code != 1 || !strings.Contains(out.String(), "feed, tag") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("exits 2 for a flag after a path", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runCheck(at(t, root), []string{"a.ts", "--all"}, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for a project with no config", func(t *testing.T) {
		if code, err := runCheck(at(t, t.TempDir()), nil, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})
}

func TestRunAnswer(t *testing.T) {
	t.Run("records a hunk answer that makes the next check pass", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		id := differences.Hunks["a.ts"][0].ID

		if code, err := runAnswer(at(t, root), []string{"a.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Starkeep sets 2"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(at(t, root), nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records a block answer for every instance lacking it", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"},
		)
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID

		if code, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Each domain lists its own"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(at(t, root), nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("keys a one-sided file's answer as file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "b.ts": "x\n"})

		code, err := runAnswer(at(t, root), []string{"b.ts", "--verdict", "align", "--why", "x"}, io.Discard, &written{})

		raw, readErr := os.ReadFile(filepath.Join(root, "parity.answers.json"))
		if err != nil || code != 0 || readErr != nil || !strings.Contains(string(raw), `"file": [`) || strings.Contains(string(raw), `"": [`) {
			t.Fatalf("got %d, %v, %v:\n%s", code, err, readErr, raw)
		}
	})

	t.Run("reports an answer under the empty id as stale, naming the forget that clears it", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
		writeFile(t, filepath.Join(root, "parity.answers.json"), `{"blueprint": {"files": {"a.ts": {"": [{"why": "old", "verdict": "align"}]}}}}`+"\n")
		where := at(t, root)
		var out bytes.Buffer
		if code, err := run(where, []string{"check"}, &out); err != nil || code != 1 || !strings.Contains(out.String(), `next: run parity forget a.ts ""`) {
			t.Fatalf("check: got %d, %v:\n%s", code, err, out.String())
		}

		// Act
		forgetCode, forgetText := attempt(where, "forget", "a.ts", "")

		// Assert
		code, text := attempt(where, "check")
		if forgetCode != 0 || code != 0 {
			t.Fatalf("forget: got %d, %s; check: got %d, %s", forgetCode, forgetText, code, text)
		}
	})

	t.Run("reports a pattern's whole-file answer under the empty id as stale, naming the forget that clears it", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
		writeFile(t, filepath.Join(root, "parity.answers.json"), `{"blueprint": {"patterns": {"domain": {"note.router.ts": {"": [{"why": "old", "verdict": "align"}]}}}}}`+"\n")
		where := at(t, root)
		var out bytes.Buffer
		if code, err := run(where, []string{"check"}, &out); err != nil || code != 1 || !strings.Contains(out.String(), `next: run parity forget domain:note.router.ts ""`) {
			t.Fatalf("check: got %d, %v:\n%s", code, err, out.String())
		}

		// Act
		forgetCode, forgetText := attempt(where, "forget", "domain:note.router.ts", "")

		// Assert
		code, text := attempt(where, "check")
		if forgetCode != 0 || code != 0 {
			t.Fatalf("forget: got %d, %s; check: got %d, %s", forgetCode, forgetText, code, text)
		}
	})

	t.Run("records a folder answer covering one-sided files", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "billing/b.ts": "y\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

		if code, err := runAnswer(at(t, root), []string{"billing/**", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's billing"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(at(t, root), nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for an id that does not exist", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		if code, err := runAnswer(at(t, root), []string{"a.ts", "000000000000", "--verdict", "project", "--behavior", "x", "--why", "x"}, io.Discard, &written{}); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("answers every unanswered hunk of a file under its own id, keeping an answered one", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.md": "1\nx\n2\nx\n3\n"}, map[string]string{"a.md": "one\nx\ntwo\nx\nthree\n"})
		where := at(t, root)
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		hunks := differences.Hunks["a.md"]
		if code, err := runAnswer(where, []string{"a.md", hunks[0].ID, "--verdict", "align", "--why", "first"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}

		// Act
		var out bytes.Buffer
		code, err := runAnswer(where, []string{"a.md", "--every-hunk", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's README"}, &out, &written{})

		// Assert
		if err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		recorded, err := answers.ReadAnswers(root, "blueprint")
		if err != nil {
			t.Fatal(err)
		}
		if got := recorded.Files["a.md"][hunks[0].ID][0].Why; got != "first" {
			t.Fatalf("want the answered hunk kept, got %q", got)
		}
		for _, hunk := range hunks[1:] {
			if got := recorded.Files["a.md"][hunk.ID]; len(got) != 1 || got[0].Why != "Starkeep's README" {
				t.Fatalf("want hunk %s answered, got %v", hunk.ID, got)
			}
		}
		want := "answered a.md " + hunks[1].ID + ": project\nanswered a.md " + hunks[2].ID + ": project\n"
		if out.String() != want {
			t.Fatalf("want %q, got %q", want, out.String())
		}
	})

	t.Run("exits 2 for --every-hunk with an id", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		if code, err := runAnswer(at(t, root), []string{"a.ts", "000000000000", "--every-hunk", "--verdict", "align", "--why", "x"}, io.Discard, &written{}); err == nil || code != 2 || !strings.HasPrefix(err.Error(), "--every-hunk answers every unanswered hunk, so it takes no id") {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for --every-hunk with an instance", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		if code, err := runAnswer(at(t, root), []string{"a.ts", "--every-hunk", "--instance", "tag", "--verdict", "align", "--why", "x"}, io.Discard, &written{}); err == nil || code != 2 || !strings.HasPrefix(err.Error(), "a literal file's answer names no instances") {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for --every-hunk on a pattern's key", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"},
		)

		if code, err := runAnswer(at(t, root), []string{"domain:note.router.ts", "--every-hunk", "--verdict", "align", "--why", "x"}, io.Discard, &written{}); err == nil || code != 2 || !strings.HasPrefix(err.Error(), "--every-hunk answers a literal file's hunks, never a pattern's blocks") {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for --every-hunk on a file with no unanswered hunk", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		where := at(t, root)
		id := hunkID(t, root, "a.ts")
		if code, err := runAnswer(where, []string{"a.ts", id, "--verdict", "align", "--why", "first"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}

		// Act
		code, err := runAnswer(where, []string{"a.ts", "--every-hunk", "--verdict", "project", "--behavior", "x", "--why", "x"}, io.Discard, &written{})

		// Assert
		if err == nil || code != 2 || !strings.HasPrefix(err.Error(), "a.ts has no unanswered hunk") {
			t.Fatalf("got %d, %v", code, err)
		}
		recorded, err := answers.ReadAnswers(root, "blueprint")
		if err != nil {
			t.Fatal(err)
		}
		if got := recorded.Files["a.ts"][id]; len(got) != 1 || got[0].Why != "first" {
			t.Fatalf("want the answer kept, got %v", got)
		}
	})

	t.Run("exits 2 for a folder glob matching no one-sided file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runAnswer(at(t, root), []string{"nothing/**", "--verdict", "project", "--behavior", "x", "--why", "x"}, io.Discard, &written{}); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})
}

func TestRunDiff(t *testing.T) {
	t.Run("prints a literal file's hunks with their ids", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"a.ts"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "-1") || !strings.Contains(out.String(), "+2") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("opens a literal file's diff with its match share over both sides, rounded down", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "a\nb\nc\nd\n"}, map[string]string{"a.ts": "a\nx\nc\nd\ne\n"})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"a.ts"}, &out)

		first, _, _ := strings.Cut(out.String(), "\n")
		if err != nil || code != 0 || first != "a.ts matches the template on 3 lines, 66% of both sides' lines" {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("shares no line between a binary template and an empty project file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.bin": "\x00\x01"}, map[string]string{"a.bin": ""})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"a.bin"}, &out)

		first, _, _ := strings.Cut(out.String(), "\n")
		if err != nil || code != 0 || first != "a.bin matches the template on 0 lines, 0% of both sides' lines" {
			t.Fatalf("got %d, %v:\n%q", code, err, out.String())
		}
	})

	t.Run("shares no line between a binary template holding the missing-newline marker's bytes and an empty project file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.bin": diff.NoNewlineMarker}, map[string]string{"a.bin": ""})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"a.bin"}, &out)

		first, _, _ := strings.Cut(out.String(), "\n")
		if err != nil || code != 0 || first != "a.bin matches the template on 0 lines, 0% of both sides' lines" {
			t.Fatalf("got %d, %v:\n%q", code, err, out.String())
		}
	})

	t.Run("shares no line between a binary template and a text project file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.bin": "\x00\x01"}, map[string]string{"a.bin": "a\nb\n"})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"a.bin"}, &out)

		first, _, _ := strings.Cut(out.String(), "\n")
		if err != nil || code != 0 || first != "a.bin matches the template on 0 lines, 0% of both sides' lines" {
			t.Fatalf("got %d, %v:\n%q", code, err, out.String())
		}
	})

	t.Run("prints a pattern's template file as its lacking blocks", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"domains/notes/note.router.ts"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "func listNotes() {") || !strings.Contains(out.String(), "tag") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("prints a one-sided file whole", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"copier.yml": "x\n"}, map[string]string{})
		var out bytes.Buffer

		code, err := runDiff(at(t, root), []string{"copier.yml"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "x") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("exits 2 for a path neither side holds", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runDiff(at(t, root), []string{"typo.ts"}, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})
}

func TestRun(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"exits 2 with no command", nil},
		{"exits 2 for an unknown command", []string{"merge"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if code, err := run(at(t, t.TempDir()), c.args, io.Discard); code != 2 || err == nil {
				t.Fatalf("got %d, %v", code, err)
			}
		})
	}
}

func TestRunDiffNeverPrintsSecrets(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", ".dev.vars": "SECRET=1\n"})
	var out bytes.Buffer

	code, err := runDiff(at(t, root), []string{".dev.vars"}, &out)

	if err == nil || code != 2 || strings.Contains(out.String(), "SECRET") {
		t.Fatalf("got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerPatternFiles(t *testing.T) {
	template := map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/edges/notes.db.ts": "query a\nquery b\nquery c\n"}
	instances := map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/feed/feed.router.ts": testtree.NoteRouterFor("feed", "Feeds")}

	t.Run("records a whole-file answer with no id", func(t *testing.T) {
		root := testtree.Projects(t, template, instances)

		if code, err := runAnswer(at(t, root), []string{"domain:edges/notes.db.ts", "--verdict", "project", "--behavior", "x", "--why", "No domain keeps edges"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		if code, err := runCheck(at(t, root), nil, io.Discard); err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records an answer for named instances only", func(t *testing.T) {
		root := testtree.Projects(t, template, instances)

		if code, err := runAnswer(at(t, root), []string{"domain:edges/notes.db.ts", "--instance", "tag", "--verdict", "align", "--why", "Tag takes edges"}, io.Discard, &written{}); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		var out bytes.Buffer
		code, err := runCheck(at(t, root), nil, &out)

		if err != nil || code != 1 || !strings.Contains(out.String(), "(feed)") {
			t.Fatalf("feed is still unanswered, got %d, %v:\n%s", code, err, out.String())
		}
	})
}

func TestRunCheckReasksAChangedInstance(t *testing.T) {
	root := testtree.Projects(t,
		map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter},
		map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n\nfunc listTags() {\n  items := other()\n  return items\n}\n"},
	)
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if _, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Tag returns other"}, io.Discard, &written{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains/tag/tag.router.ts"), []byte("import tag\nimport b\nimport c\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, err := runCheck(at(t, root), nil, io.Discard)
	if err != nil || code != 1 {
		t.Fatalf("a changed set of lacking lines asks again, got %d, %v", code, err)
	}
	if _, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--instance", "tag", "--verdict", "project", "--behavior", "x", "--why", "Tag lists nothing"}, io.Discard, &written{}); err != nil {
		t.Fatal(err)
	}
	if code, err := runCheck(at(t, root), nil, io.Discard); err != nil || code != 0 {
		t.Fatalf("answering the instance alone settles it, got %d, %v", code, err)
	}
}

func TestRunDiffOnAnInstanceFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	var out bytes.Buffer

	code, err := runDiff(at(t, root), []string{"domains/tag/tag.router.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag: lacks the whole block") {
		t.Fatalf("an instance's file prints its lacking blocks, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunDiffSummarizesBinary(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "logo.png": "\x00\x01PNG", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	code, err := runDiff(at(t, root), []string{"logo.png"}, &out)

	if err != nil || code != 0 || strings.Contains(out.String(), "\x00") || !strings.Contains(out.String(), "binary, 5 bytes") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestRunAnswerTakesAColonPathAsLiteral(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a:b.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a:b.ts": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["a:b.ts"][0].ID
	var out bytes.Buffer

	code, err := runAnswer(at(t, root), []string{"a:b.ts", id, "--verdict", "project", "--behavior", "x", "--why", "kept"}, &out, &written{})

	if err != nil || code != 0 {
		t.Fatalf("a key whose prefix names no pattern is a file path, got %d, %v", code, err)
	}
}

func TestRunAnswerPrintsNoDoubleSpace(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	if _, err := runAnswer(at(t, root), []string{"billing/**", "--verdict", "project", "--behavior", "x", "--why", "own"}, &out, &written{}); err != nil || strings.Contains(out.String(), "  ") {
		t.Fatalf("got %v: %q", err, out.String())
	}
}

func TestRunAnswerTakesAPatternNamedPathAsLiteral(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domain": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domain": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	code, err := runAnswer(at(t, root), []string{"domain", differences.Hunks["domain"][0].ID, "--verdict", "project", "--behavior", "x", "--why", "kept"}, io.Discard, &written{})

	if err != nil || code != 0 {
		t.Fatalf("a key with no colon is a path, got %d, %v", code, err)
	}
}

func TestRunCheckRefusesAPathNeitherSideHolds(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runCheck(at(t, root), []string{"nosuch/path"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a mistyped path must not read as a clean check, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedKeepsAWiderGlobAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "docs/a/x.md": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := runAnswer(at(t, root), []string{"docs/**", "--verdict", "project", "--behavior", "x", "--why", "no docs here"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := runCheck(at(t, root), []string{"docs/a"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("the glob answer covers the narrowed path too, got %d, %v", code, err)
	}
}

func TestRunAnswerTakesABracketedFileName(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"pages/[id].ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"pages/[id].ts": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	if code, err := runAnswer(at(t, root), []string{"pages/[id].ts", differences.Hunks["pages/[id].ts"][0].ID, "--verdict", "project", "--behavior", "x", "--why", "kept"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(at(t, root), nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunAnswerTakesAOneSidedFileByPath(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra/only.md": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runAnswer(at(t, root), []string{"extra/only.md", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's own"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(at(t, root), nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunForgetClearsAStaleAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "docs/x.md": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := run(at(t, root), []string{"answer", "docs/**", "--verdict", "align", "--why", "add docs"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "x.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := run(at(t, root), []string{"forget", "docs/**"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget: got %d, %v", code, err)
	}
	if code, err := runCheck(at(t, root), nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check after forgetting the stale answer: got %d, %v", code, err)
	}
}

func TestMergedMovesInstancesOutOfAWiderAnswer(t *testing.T) {
	wide := answers.Answer{Why: "both", Verdict: answers.VerdictProject, Behavior: "x", Instances: []string{"a", "b"}}
	narrow := answers.Answer{Why: "a alone", Verdict: answers.VerdictAlign, Instances: []string{"a"}}

	list := merged([]answers.Answer{wide}, narrow)

	if err := answers.ValidAnswerList(list, true); err != nil || len(list) != 2 || !reflect.DeepEqual(list[0].Instances, []string{"b"}) {
		t.Fatalf("answering a moves it out of [a, b], got %+v, %v", list, err)
	}
}

func TestRunForgetTrimsAPatternAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := run(at(t, root), []string{"answer", "domain:note.router.ts", id, "--instance", "feed", "--instance", "tag", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := run(at(t, root), []string{"forget", "domain:note.router.ts", id, "--instance", "tag"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget tag: got %d, %v", code, err)
	}
	recorded, err := answers.ReadAnswers(root, "blueprint")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := recorded.Patterns["domain"]["note.router.ts"][id][0].Lacking["tag"]; kept {
		t.Fatalf("a forgotten instance leaves the answer's lacking too, got %+v", recorded.Patterns)
	}

	if code, err := run(at(t, root), []string{"forget", "domain:note.router.ts", id}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget: got %d, %v", code, err)
	}
	recorded, err = answers.ReadAnswers(root, "blueprint")
	if err != nil || len(recorded.Patterns) != 0 {
		t.Fatalf("forgetting the last answer leaves no empty maps, got %+v, %v", recorded.Patterns, err)
	}
}

func TestRunCheckTakesAListedInstanceWithNoFolder(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	data, err := os.ReadFile(filepath.Join(root, "tools.config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools.config.json"), bytes.Replace(data, []byte(`"to": "domains/{name}",`), []byte(`"to": "domains/{name}", "instances": ["billing"],`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), []string{"domains/billing"}, io.Discard); code == 2 {
		t.Fatalf("a listed instance with no folder yet is a path the check covers, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesAnUnknownInstance(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID

	if code, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--instance", "tag", "--instance", "tagg", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard, &written{}); code != 2 || err == nil {
		t.Fatalf("a name that is no instance is a typo, got %d, %v", code, err)
	}
}

func TestRunCheckTakesAFileUnderAListedInstance(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	data, err := os.ReadFile(filepath.Join(root, "tools.config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools.config.json"), bytes.Replace(data, []byte(`"to": "domains/{name}",`), []byte(`"to": "domains/{name}", "instances": ["billing"],`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), []string{"domains/billing/billing.router.ts"}, io.Discard); code == 2 {
		t.Fatalf("a file under a listed instance names that instance, got %d, %v", code, err)
	}
}

func TestRunDiffNamesAnInstancesOwnFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.extra.ts": "x\n"})
	var out bytes.Buffer

	code, err := runDiff(at(t, root), []string{"domains/tag/tag.extra.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag's own") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestRunCheckNarrowedToAnInstanceFileKeepsItsFindings(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	if code, err := runCheck(at(t, root), []string{"domains/tag/tag.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("the instance lacks a block, so the narrowed check fails, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedToATemplateFileOrGlobKeepsThePattern(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	for _, path := range []string{"domains/notes/note.router.ts", "**/*.ts"} {
		if code, err := runCheck(at(t, root), []string{path}, io.Discard); code != 1 || err != nil {
			t.Fatalf("%s covers the lacking block, got %d, %v", path, code, err)
		}
	}
}

func TestRunForgetClearsAnAnswerOfARemovedPattern(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	recorded := answers.EmptyAnswers()
	recorded.Patterns["gone"] = map[string]map[string][]answers.Answer{"x.ts": {answers.WholeFileID: {{Why: "old", Verdict: answers.VerdictProject, Behavior: "x"}}}}
	if err := answers.WriteAnswers(root, "blueprint", recorded); err != nil {
		t.Fatal(err)
	}

	if code, err := run(at(t, root), []string{"forget", "gone:x.ts"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("a removed pattern's stale answer is cleared, got %d, %v", code, err)
	}
}

func TestRunForgetFallsBackToALiteralKeyWithAColon(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
	recorded := answers.EmptyAnswers()
	recorded.Patterns["domain"] = map[string]map[string][]answers.Answer{"x.ts": {answers.WholeFileID: {{Why: "kept", Verdict: answers.VerdictProject, Behavior: "x"}}}}
	recorded.Files["domain:y.ts"] = map[string][]answers.Answer{answers.WholeFileID: {{Why: "own", Verdict: answers.VerdictProject, Behavior: "x"}}}
	if err := answers.WriteAnswers(root, "blueprint", recorded); err != nil {
		t.Fatal(err)
	}

	if code, err := run(at(t, root), []string{"forget", "domain:y.ts"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("a literal key holding a colon is forgotten when no pattern answer matches, got %d, %v", code, err)
	}
	if _, text := attempt(at(t, root), "check"); strings.Contains(text, "outside parity") {
		t.Fatalf("the forget re-pins the literal answer it removed, got %s", text)
	}
}

func TestRunCheckNarrowedKeepsAStalePatternAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--verdict", "align", "--why", "add it"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains", "tag", "tag.router.ts"), []byte(testtree.NoteRouterFor("tag", "Tags")), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), []string{"domains/tag"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("the narrowed check reports the answer gone stale, got %d, %v", code, err)
	}
}

func TestRunCheckByGlobKeepsAStalePatternAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(at(t, root), []string{"domain:note.router.ts", id, "--verdict", "align", "--why", "add it"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains", "tag", "tag.router.ts"), []byte(testtree.NoteRouterFor("tag", "Tags")), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), []string{"**/*.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("a glob matching an instance's file judges its stale answers, got %d, %v", code, err)
	}
}

func TestRunCheckReportsAnEmptyInstanceFolder(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if err := os.MkdirAll(filepath.Join(root, "domains", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), nil, io.Discard); code != 1 || err != nil {
		t.Fatalf("an empty instance folder lacks every template file, got %d, %v", code, err)
	}
}

func TestRunDiffRefusesATemplatePathNeitherSideHolds(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runDiff(at(t, root), []string{"domains/notes/typo.ts"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a template path that does not exist is not compared, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesAProjectVerdictWithoutBehavior(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"copier.yml": "x\n"}, map[string]string{})

	code, err := runAnswer(at(t, root), []string{"copier.yml", "--verdict", "project", "--why", "Starkeep renders no template"}, io.Discard, &written{})

	if code != 2 || err == nil || !strings.Contains(err.Error(), "--behavior") {
		t.Fatalf("a project verdict names its behavior, got %d, %v", code, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "parity.answers.json")); statErr == nil {
		t.Fatal("a refused answer writes nothing")
	}
}

func TestRunDiffShowsAWholeFileAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "copier.yml": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/note.schema.ts": "schema\n"}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := runAnswer(at(t, root), []string{"copier.yml", "--verdict", "project", "--behavior", "Starkeep is built by hand", "--why", "Starkeep renders no template", "--notes", "Checked by hand."}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if code, err := runAnswer(at(t, root), []string{"domain:note.schema.ts", "--verdict", "align", "--why", "add the schema"}, io.Discard, &written{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	for path, want := range map[string]string{"copier.yml": "behavior: Starkeep is built by hand", "domains/notes/note.schema.ts": "answered align: add the schema"} {
		var out bytes.Buffer
		if code, err := runDiff(at(t, root), []string{path}, &out); err != nil || code != 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("%s shows its answer, got %d, %v:\n%s", path, code, err, out.String())
		}
	}
}

// Lays out a project compared with two templates, blueprint and crush, each holding one differing file.
func twoComparisons(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	files := map[string]string{
		"blueprint/a.ts":             "1\n",
		"crush/ci.yaml":              "x\n",
		"starkeep/a.ts":              "2\n",
		"starkeep/ci.yaml":           "y\n",
		"starkeep/tools.config.json": `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["a.ts"], "secrets": [] }, "crush": { "reference": "../crush", "include": ["ci.yaml"], "secrets": [] } } }`,
	}
	for name, content := range files {
		full := filepath.Join(parent, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(parent, "starkeep")
}

func TestRunCheckRunsEveryComparison(t *testing.T) {
	root := twoComparisons(t)
	var out bytes.Buffer

	code, err := runCheck(at(t, root), nil, &out)

	if err != nil || code != 1 || !strings.Contains(out.String(), "blueprint") || !strings.Contains(out.String(), "crush") || !strings.Contains(out.String(), "ci.yaml") {
		t.Fatalf("every comparison is checked under its name, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerNamesItsComparison(t *testing.T) {
	root := twoComparisons(t)
	configs, err := config.LoadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	differences, err := differencesOf(root, configs["crush"])
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["ci.yaml"][0].ID

	if code, err := runAnswer(at(t, root), []string{"ci.yaml", id, "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard, &written{}); code != 2 || err == nil {
		t.Fatalf("with two comparisons an answer names one, got %d, %v", code, err)
	}
	if code, err := runAnswer(at(t, root), []string{"ci.yaml", id, "--against", "crush", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard, &written{}); code != 0 || err != nil {
		t.Fatalf("answer against crush: got %d, %v", code, err)
	}
	crush, err := answers.ReadAnswers(root, "crush")
	if err != nil || len(crush.Files["ci.yaml"][id]) != 1 {
		t.Fatalf("the answer sits under crush, got %+v, %v", crush, err)
	}
	blueprint, err := answers.ReadAnswers(root, "blueprint")
	if err != nil || len(blueprint.Files) != 0 {
		t.Fatalf("blueprint's answers are untouched, got %+v, %v", blueprint, err)
	}
}

func TestRunCheckSkipsAFolderHoldingOnlyIgnoredFiles(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter, ".gitignore": "*.log\n"}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/old/old.log": "x\n", ".gitignore": "*.log\n"})

	if code, err := runCheck(at(t, root), nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("a folder whose files are all ignored is no instance, got %d, %v", code, err)
	}
}

func TestRunCheckReportsAnswersOfADroppedComparison(t *testing.T) {
	root := twoComparisons(t)
	if err := os.WriteFile(filepath.Join(root, "parity.answers.json"), []byte(`{ "retired": { "files": {}, "patterns": {} } }`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer

	if code, err := runCheck(at(t, root), []string{"a.ts"}, &out); code != 1 || err != nil || !strings.Contains(out.String(), "retired") {
		t.Fatalf("answers under a comparison the config dropped are stale, got %d, %v:\n%s", code, err, out.String())
	}
	if code, err := run(at(t, root), []string{"forget", "--against", "retired"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("forget clears a dropped comparison's answers, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedSkipsComparisonsThePathMisses(t *testing.T) {
	root := twoComparisons(t)
	var out bytes.Buffer

	if _, err := runCheck(at(t, root), []string{"a.ts"}, &out); err != nil || strings.Contains(out.String(), "crush") {
		t.Fatalf("a comparison the path does not touch prints nothing, got %v:\n%s", err, out.String())
	}
}

func TestRunCheckReportsCoverage(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	if _, err := runCheck(at(t, root), nil, &out); err != nil {
		t.Fatal(err)
	}

	// a.ts and the tag router have counterparts; extra.ts, the tag's own file and tools.config.json do not.
	if !strings.Contains(out.String(), "coverage: 2 of 5 project files have a counterpart (40%)") {
		t.Fatalf("got:\n%s", out.String())
	}
}

func TestRunCoverageListsFilesWithNoCounterpart(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	code, err := run(at(t, root), []string{"coverage"}, &out)

	text := out.String()
	if err != nil || code != 0 || !strings.Contains(text, "extra.ts") || !strings.Contains(text, "domains/tag/tag.own.ts") || !strings.Contains(text, "tools.config.json") || strings.Contains(text, "  a.ts") {
		t.Fatalf("got %d, %v:\n%s", code, err, text)
	}
	for _, heading := range []string{"project only", "instance's own", "excluded"} {
		if !strings.Contains(text, heading) {
			t.Fatalf("missing heading %q in:\n%s", heading, text)
		}
	}
}

func TestRunCheckTakesATemplatePathTheIncludeLeavesOut(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	data, err := os.ReadFile(filepath.Join(root, "tools.config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools.config.json"), bytes.Replace(data, []byte(`"include": ["**"]`), []byte(`"include": ["domains/tag/**"]`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(at(t, root), []string{"domains/notes/note.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("a template file whose instances are included narrows to its pattern, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesANullAnswersFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "extra.md": "x\n"})
	if err := os.WriteFile(filepath.Join(root, "parity.answers.json"), []byte("null\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, err := runAnswer(at(t, root), []string{"extra.md", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard, &written{})

	if code != 2 || err == nil {
		t.Fatalf("an answers file of null is refused, got %d, %v", code, err)
	}
}

func mustConfig(t *testing.T, root string) config.Config {
	t.Helper()
	configs, err := config.LoadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	return configs["blueprint"]
}

func differencesOf(root string, comparisonConfig config.Config) (check.Differences, error) {
	work, err := check.LoadWorkspace(root, "blueprint", comparisonConfig)
	return work.Differences, err
}

func TestCoverageCountsWhatEveryComparisonReads(t *testing.T) {
	parent := t.TempDir()
	files := map[string]string{
		"t/services/a.ts":     "1\n",
		"p/services/a.ts":     "1\n",
		"p/docs/x.md":         "x\n",
		"p/.env":              "SECRET=1\n",
		"p/tools.config.json": `{ "parity": { "a": { "reference": "../t", "include": ["services/**"], "secrets": [] }, "b": { "reference": "../t", "include": ["**"], "exclude": ["tools.config.json"], "secrets": [".env"] } } }`,
	}
	for name, content := range files {
		full := filepath.Join(parent, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer

	if _, err := run(at(t, filepath.Join(parent, "p")), []string{"coverage"}, &out); err != nil {
		t.Fatal(err)
	}

	text := out.String()
	if strings.Contains(text, ".env") || !strings.Contains(text, "coverage: 1 of 3 project files") {
		t.Fatalf("a file any comparison keeps secret is never counted or named, got:\n%s", text)
	}
	if !strings.Contains(text, "project only (1)\n  docs/x.md") {
		t.Fatalf("a file one comparison includes takes that comparison's reason, got:\n%s", text)
	}
}

// Places a test project beside its own state folder, so no test reads or writes the user's state.
func unpinned(root string) place {
	return place{Root: root, StateHome: root + "-state"}
}

// A project's place, its config and answers accepted as they stand the first time, as the user's press in the window would.
func at(t *testing.T, root string) place {
	t.Helper()
	where := unpinned(root)
	if _, err := os.Stat(filepath.Join(stateFolder(where), "secret")); err == nil {
		return where
	}
	attempt(where, "check")
	names, _ := filepath.Glob(filepath.Join(requestFolder(where), "*.toml"))
	for _, name := range names {
		id := strings.TrimSuffix(filepath.Base(name), ".toml")
		attempt(where, "decide", id, "accept", "--key", keyOf(t, where, id))
	}
	return where
}
