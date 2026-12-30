package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/pairs"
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

		code, err := runCheck(root, nil, io.Discard)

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

		code, err := runCheck(root, nil, &out)

		if err != nil || code != 1 || !strings.Contains(out.String(), "feed, tag") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("exits 2 for a project with no config", func(t *testing.T) {
		if code, err := runCheck(t.TempDir(), nil, io.Discard); err == nil || code != 2 {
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

		if code, err := runAnswer(root, []string{"a.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Starkeep sets 2"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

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

		if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Each domain lists its own"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("keys a one-sided file's answer as file", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "b.ts": "x\n"})

		code, err := runAnswer(root, []string{"b.ts", "--verdict", "align", "--why", "x"}, io.Discard)

		raw, readErr := os.ReadFile(filepath.Join(root, ".parity", "blueprint.answers.toml"))
		if err != nil || code != 0 || readErr != nil || !strings.Contains(string(raw), `"b.ts".file]]`) || strings.Contains(string(raw), `""]]`) {
			t.Fatalf("got %d, %v, %v:\n%s", code, err, readErr, raw)
		}
	})

	t.Run("records a folder answer covering one-sided files", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "billing/b.ts": "y\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

		if code, err := runAnswer(root, []string{"billing/**", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's billing"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	changed, domain := [2]map[string]string{{"a.ts": "1\n"}, {"a.ts": "2\n"}}, [2]map[string]string{{"domains/notes/note.router.ts": testtree.NoteRouter}, {"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"}}
	for _, c := range []struct {
		name    string
		sides   [2]map[string]string
		args    []string
		refusal string
	}{
		{"exits 2 for an id that does not exist", changed, []string{"a.ts", "000000000000", "--verdict", "project", "--behavior", "x", "--why", "x"}, ""},
		{"exits 2 for a folder glob matching no one-sided file", [2]map[string]string{{"a.ts": "1\n"}, {"a.ts": "1\n"}}, []string{"nothing/**", "--verdict", "project", "--behavior", "x", "--why", "x"}, ""},
		{"exits 2 for --every-hunk with an id", changed, []string{"a.ts", "000000000000", "--every-hunk", "--verdict", "align", "--why", "x"}, "--every-hunk answers every unanswered hunk, so it takes no id"},
		{"exits 2 for --every-hunk with an instance", changed, []string{"a.ts", "--every-hunk", "--instance", "tag", "--verdict", "align", "--why", "x"}, "a literal file's answer names no instances"},
		{"exits 2 for --every-hunk on a pattern's key", domain, []string{"domain:note.router.ts", "--every-hunk", "--verdict", "align", "--why", "x"}, "--every-hunk answers a literal file's hunks, never a pattern's blocks"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testtree.Projects(t, c.sides[0], c.sides[1])

			if code, err := runAnswer(root, c.args, io.Discard); err == nil || code != 2 || !strings.HasPrefix(err.Error(), c.refusal) {
				t.Fatalf("got %d, %v", code, err)
			}
		})
	}

	t.Run("answers every unanswered hunk of a file under its own id, keeping an answered one", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.md": "1\nx\n2\nx\n3\n"}, map[string]string{"a.md": "one\nx\ntwo\nx\nthree\n"})
		where := root
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		hunks := differences.Hunks["a.md"]
		if code, err := runAnswer(where, []string{"a.md", hunks[0].ID, "--verdict", "align", "--why", "first"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}

		// Act
		var out bytes.Buffer
		code, err := runAnswer(where, []string{"a.md", "--every-hunk", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's README"}, &out)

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

	t.Run("exits 2 for --every-hunk on a file with no unanswered hunk", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		where := root
		id := hunkID(t, root, "a.ts")
		if code, err := runAnswer(where, []string{"a.ts", id, "--verdict", "align", "--why", "first"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}

		// Act
		code, err := runAnswer(where, []string{"a.ts", "--every-hunk", "--verdict", "project", "--behavior", "x", "--why", "x"}, io.Discard)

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

}

func TestRunDiff(t *testing.T) {
	t.Run("prints each carriage return of a file only one side has as ^M", func(t *testing.T) {
		for _, c := range []struct {
			template, project map[string]string
			want              string
		}{
			{map[string]string{"b.ts": "1\n"}, map[string]string{"b.ts": "1\n", "a.ts": "x\r\ny\n"}, "a.ts, only in the project\nx^M\ny\n"},
			{map[string]string{"b.ts": "1\n", "a.ts": "x\r\ny\r"}, map[string]string{"b.ts": "1\n"}, "a.ts, only in the template\nx^M\ny^M\n"},
		} {
			var out bytes.Buffer
			if code, err := runDiff(testtree.Projects(t, c.template, c.project), []string{"a.ts"}, &out); err != nil || code != 0 || !strings.HasPrefix(out.String(), c.want) {
				t.Errorf("got %d, %v, %q; want it to start %q", code, err, out.String(), c.want)
			}
		}
	})

	for _, c := range []struct {
		name              string
		template, project map[string]string
		path              string
		want              []string
	}{
		{"prints a literal file's hunks with their ids", map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"}, "a.ts", []string{"-1", "+2"}},
		{"prints a pattern's template file as its lacking blocks", map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"}, "domains/notes/note.router.ts", []string{"func listNotes() {", "tag"}},
		{"prints a one-sided file whole", map[string]string{"copier.yml": "x\n"}, map[string]string{}, "copier.yml", []string{"x"}},
		{"prints a binary file holding the missing-newline marker's bytes as its size", map[string]string{"a.bin": diff.NoNewlineMarker}, map[string]string{"a.bin": ""}, "a.bin", []string{"\n-binary, 28 bytes\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer

			code, err := runDiff(testtree.Projects(t, c.template, c.project), []string{c.path}, &out)

			if err != nil || code != 0 || slices.ContainsFunc(c.want, func(want string) bool { return !strings.Contains(out.String(), want) }) {
				t.Fatalf("got %d, %v:\n%s", code, err, out.String())
			}
		})
	}

	for _, c := range []struct{ name, path, template, project, want string }{
		{"opens a literal file's diff with its match share over both sides, rounded down", "a.ts", "a\nb\nc\nd\n", "a\nx\nc\nd\ne\n", "a.ts matches the template on 3 lines, 66% of both sides' lines"},
		{"shares no line between two files that only both lack a final newline", "a.ts", "a", "b", "a.ts matches the template on 0 lines, 0% of both sides' lines"},
		{"shares every line of two files that differ only in their final newline", "a.ts", "a\nb", "a\nb\n", "a.ts matches the template on 2 lines, 100% of both sides' lines"},
		{"shares no line between a binary template and an empty project file", "a.bin", "\x00\x01", "", "a.bin matches the template on 0 lines, 0% of both sides' lines"},
		{"shares no line between a binary template holding the missing-newline marker's bytes and an empty project file", "a.bin", diff.NoNewlineMarker, "", "a.bin matches the template on 0 lines, 0% of both sides' lines"},
		{"shares no line between a binary template and a text project file", "a.bin", "\x00\x01", "a\nb\n", "a.bin matches the template on 0 lines, 0% of both sides' lines"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testtree.Projects(t, map[string]string{c.path: c.template}, map[string]string{c.path: c.project})
			var out bytes.Buffer

			code, err := runDiff(root, []string{c.path}, &out)

			first, _, _ := strings.Cut(out.String(), "\n")
			if err != nil || code != 0 || first != c.want {
				t.Fatalf("got %d, %v:\n%q", code, err, out.String())
			}
		})
	}

	t.Run("exits 2 for a path neither side holds", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runDiff(root, []string{"typo.ts"}, io.Discard); err == nil || code != 2 {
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
			if code, err := run(t.TempDir(), c.args, io.Discard); code != 2 || err == nil {
				t.Fatalf("got %d, %v", code, err)
			}
		})
	}
}

func TestRunHasNoSealCommands(t *testing.T) {
	for _, command := range []string{"decide", "unlock"} {
		var out, stderr strings.Builder
		if code := Run([]string{command}, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), `unknown command "`+command+`"`) {
			t.Errorf("%s: exit %d, stderr %q", command, code, stderr.String())
		}
	}
}

func TestRunNamesEachRefusal(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "3\n"})
	if code, err := run(root, []string{"answer", "b.ts", "--verdict", "align", "--why", "w"}, io.Discard); code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"check", "--nope"}, "flag provided but not defined: -nope"},
		{[]string{"check", "a.ts", "--all"}, "--all comes after a path, so put flags first"},
		{[]string{"diff", "--nope", "a.ts"}, "flag provided but not defined: -nope"},
		{[]string{"diff"}, "diff takes one path"},
		{[]string{"diff", "a.ts", "b.ts"}, "diff takes one path"},
		{[]string{"diff", "--against", "nope", "a.ts"}, "no comparison is named nope"},
		{[]string{"coverage", "--nope"}, "flag provided but not defined: -nope"},
		{[]string{"coverage", "x"}, "unexpected arguments [x]"},
		{[]string{"coverage", "--against", "nope"}, "no comparison is named nope"},
		{[]string{"answer", "--verdict", "align"}, "answer needs a key first"},
		{[]string{"answer", "a.ts", "x", "--nope"}, "flag provided but not defined: -nope"},
		{[]string{"answer", "a.ts", "x", "--why", "w", "extra"}, "unexpected arguments [extra]"},
		{[]string{"answer", "a.ts", "--instance", "x", "--verdict", "align", "--why", "w"}, "a literal file's answer names no instances"},
		{[]string{"forget", "a.ts", "--nope"}, "flag provided but not defined: -nope"},
		{[]string{"forget", "a.ts"}, "no answer is recorded for a.ts"},
		{[]string{"forget", "a.ts", "--against", "absent"}, "no comparison is named absent"},
		{[]string{"forget", "--against", "blueprint"}, "blueprint is still in the config, so forget its answers by key"},
		{[]string{"forget", "b.ts", "--instance", "tag"}, "no answer for b.ts names those instances"},
	} {
		expectRefusal(t, root, c.args, c.want)
	}
}

func expectRefusal(t *testing.T, root string, args []string, want string) {
	t.Helper()
	if code, err := run(root, args, io.Discard); code != 2 || err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("parity %q gave %d, %v; want 2 and %q", args, code, err, want)
	}
}

func TestRunDiffNeverPrintsSecrets(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", ".dev.vars": "SECRET=1\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{".dev.vars"}, &out)

	if err == nil || code != 2 || strings.Contains(out.String(), "SECRET") {
		t.Fatalf("got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerPatternFiles(t *testing.T) {
	template := map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/edges/notes.db.ts": "query a\nquery b\nquery c\n"}
	instances := map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/feed/feed.router.ts": testtree.NoteRouterFor("feed", "Feeds")}

	t.Run("names a bogus block and a reason on two lines as refusals", func(t *testing.T) {
		root := testtree.Projects(t, template, instances)

		expectRefusal(t, root, []string{"answer", "domain:note.router.ts", "bogus", "--verdict", "align", "--why", "test"}, `domain:note.router.ts has no block "bogus" lacking in those instances`)
		expectRefusal(t, root, []string{"answer", "domain:edges/notes.db.ts", "--verdict", "align", "--why", "one\ntwo"}, "a reason must be one line")
	})

	t.Run("records a whole-file answer with no id", func(t *testing.T) {
		root := testtree.Projects(t, template, instances)

		if code, err := runAnswer(root, []string{"domain:edges/notes.db.ts", "--verdict", "project", "--behavior", "x", "--why", "No domain keeps edges"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		if code, err := runCheck(root, nil, io.Discard); err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records an answer for named instances only", func(t *testing.T) {
		root := testtree.Projects(t, template, instances)

		if code, err := runAnswer(root, []string{"domain:edges/notes.db.ts", "--instance", "tag", "--verdict", "align", "--why", "Tag takes edges"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		var out bytes.Buffer
		code, err := runCheck(root, nil, &out)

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
	if _, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "project", "--behavior", "x", "--why", "Tag returns other"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains/tag/tag.router.ts"), []byte("import tag\nimport b\nimport c\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, err := runCheck(root, nil, io.Discard)
	if err != nil || code != 1 {
		t.Fatalf("a changed set of lacking lines asks again, got %d, %v", code, err)
	}
	if _, err := runAnswer(root, []string{"domain:note.router.ts", id, "--instance", "tag", "--verdict", "project", "--behavior", "x", "--why", "Tag lists nothing"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if code, err := runCheck(root, nil, io.Discard); err != nil || code != 0 {
		t.Fatalf("answering the instance alone settles it, got %d, %v", code, err)
	}
}

func TestRunDiffOnAnInstanceFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"domains/tag/tag.router.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag: lacks the whole block") {
		t.Fatalf("an instance's file prints its lacking blocks, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunDiffSummarizesBinary(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "logo.png": "\x00\x01PNG", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"logo.png"}, &out)

	if err != nil || code != 0 || strings.Contains(out.String(), "\x00") || !strings.Contains(out.String(), "binary, 5 bytes") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestRunAnswerTakesAColonPathAsLiteral(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows allows no colon in a file's name")
	}
	root := testtree.Projects(t, map[string]string{"a:b.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a:b.ts": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["a:b.ts"][0].ID
	var out bytes.Buffer

	code, err := runAnswer(root, []string{"a:b.ts", id, "--verdict", "project", "--behavior", "x", "--why", "kept"}, &out)

	if err != nil || code != 0 {
		t.Fatalf("a key whose prefix names no pattern is a file path, got %d, %v", code, err)
	}
}

func TestRunAnswerPrintsNoDoubleSpace(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	if _, err := runAnswer(root, []string{"billing/**", "--verdict", "project", "--behavior", "x", "--why", "own"}, &out); err != nil || strings.Contains(out.String(), "  ") {
		t.Fatalf("got %v: %q", err, out.String())
	}
}

func TestRunAnswerTakesAPatternNamedPathAsLiteral(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domain": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domain": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	code, err := runAnswer(root, []string{"domain", differences.Hunks["domain"][0].ID, "--verdict", "project", "--behavior", "x", "--why", "kept"}, io.Discard)

	if err != nil || code != 0 {
		t.Fatalf("a key with no colon is a path, got %d, %v", code, err)
	}
}

func TestRunCheckRefusesAPathNeitherSideHolds(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runCheck(root, []string{"nosuch/path"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a mistyped path must not read as a clean check, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedKeepsAWiderGlobAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "docs/a/x.md": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := runAnswer(root, []string{"docs/**", "--verdict", "project", "--behavior", "x", "--why", "no docs here"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := runCheck(root, []string{"docs/a"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("the glob answer covers the narrowed path too, got %d, %v", code, err)
	}
}

func TestRunAnswerTakesABracketedFileName(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"pages/[id].ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"pages/[id].ts": "2\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	if code, err := runAnswer(root, []string{"pages/[id].ts", differences.Hunks["pages/[id].ts"][0].ID, "--verdict", "project", "--behavior", "x", "--why", "kept"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunAnswerTakesAOneSidedFileByPath(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra/only.md": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runAnswer(root, []string{"extra/only.md", "--verdict", "project", "--behavior", "x", "--why", "Starkeep's own"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunForgetClearsAStaleAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "docs/x.md": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := run(root, []string{"answer", "docs/**", "--verdict", "align", "--why", "add docs"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "x.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := run(root, []string{"forget", "docs/**"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget: got %d, %v", code, err)
	}
	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check after forgetting the stale answer: got %d, %v", code, err)
	}
}

func TestMergedMovesInstancesOutOfAWiderAnswer(t *testing.T) {
	wide := answers.Answer{Why: "both", Verdict: answers.VerdictProject, Behavior: "x", Instances: []string{"a", "b"}}
	narrow := answers.Answer{Why: "a alone", Verdict: answers.VerdictAlign, Instances: []string{"a"}}

	list := merged([]answers.Answer{wide}, narrow, map[string]bool{"a": true})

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
	if code, err := run(root, []string{"answer", "domain:note.router.ts", id, "--instance", "feed", "--instance", "tag", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := run(root, []string{"forget", "domain:note.router.ts", id, "--instance", "tag"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget tag: got %d, %v", code, err)
	}
	recorded, err := answers.ReadAnswers(root, "blueprint")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := recorded.Patterns["domain"]["note.router.ts"][id][0].Lacking["tag"]; kept {
		t.Fatalf("a forgotten instance leaves the answer's lacking too, got %+v", recorded.Patterns)
	}

	if code, err := run(root, []string{"forget", "domain:note.router.ts", id}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget: got %d, %v", code, err)
	}
	recorded, err = answers.ReadAnswers(root, "blueprint")
	if err != nil || len(recorded.Patterns) != 0 {
		t.Fatalf("forgetting the last answer leaves no empty maps, got %+v, %v", recorded.Patterns, err)
	}
}

func TestRunCheckTakesAListedInstanceWithNoFolderAndAFileUnderIt(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	data, err := os.ReadFile(filepath.Join(root, ".parity", "blueprint.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".parity", "blueprint.toml"), bytes.Replace(data, []byte("to = \"domains/{name}\"\n"), []byte("to = \"domains/{name}\"\ninstances = [\"billing\"]\n"), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	// A listed instance with no folder yet is a path the check covers, and a file under it names that instance.
	for _, path := range []string{"domains/billing", "domains/billing/billing.router.ts"} {
		if code, err := runCheck(root, []string{path}, io.Discard); code == 2 {
			t.Errorf("%s: got %d, %v", path, code, err)
		}
	}
}

func TestRunAnswerRefusesAnUnknownInstance(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID

	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--instance", "tag", "--instance", "tagg", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a name that is no instance is a typo, got %d, %v", code, err)
	}
}

func TestRunDiffNamesAnInstancesOwnFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.extra.ts": "x\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"domains/tag/tag.extra.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag's own") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestRunCheckNarrowedToAnInstanceFileKeepsItsFindings(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	if code, err := runCheck(root, []string{"domains/tag/tag.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("the instance lacks a block, so the narrowed check fails, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedToATemplateFileOrGlobKeepsThePattern(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	for _, path := range []string{"domains/notes/note.router.ts", "**/*.ts"} {
		if code, err := runCheck(root, []string{path}, io.Discard); code != 1 || err != nil {
			t.Fatalf("%s covers the lacking block, got %d, %v", path, code, err)
		}
	}
}

func TestRunCheckNarrowedToTheExampleReportsAPatternWithNoInstance(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n"})
	var out bytes.Buffer

	if code, err := runCheck(root, []string{"domains/notes"}, &out); code != 1 || err != nil || !strings.Contains(out.String(), "no instance (1)\n  domain\n") {
		t.Fatalf("the example's folder names the empty pattern, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunCheckNarrowedByAGlobToAFileAnInstanceLacksReportsIt(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/note.test.ts": "x\n"}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	if code, err := runCheck(root, []string{"**/tag.test.ts"}, &out); code != 1 || err != nil || !strings.Contains(out.String(), "missing (1)\n") || !strings.Contains(out.String(), "note.test.ts") {
		t.Fatalf("a glob matching only the lacking file names its finding, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunCoverageCallsAFolderAPatternExcludesExcluded(t *testing.T) {
	root := diffRoot(t, "", "to = \"domains/{name}\"\nexclude = [\"domains/s*\"]\n", map[string]string{"domains/shared/a.ts": "a\n", "domains/style.md": "s\n", "domains/tag/x.ts": "x\n", "domains/tag/y.ts": "y\n"})
	var out bytes.Buffer

	if code, err := run(root, []string{"coverage"}, &out); code != 0 || err != nil || !strings.Contains(out.String(), "excluded (3)\n  .parity/_shared.toml\n  .parity/blueprint.toml\n  domains/shared/a.ts\nproject only (1)\n  domains/style.md\n") {
		t.Fatalf("got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunForgetClearsAnAnswerOfARemovedPattern(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	recorded := answers.EmptyAnswers()
	recorded.Patterns["gone"] = map[string]map[string][]answers.Answer{"x.ts": {answers.WholeFileID: {{Why: "old", Verdict: answers.VerdictProject, Behavior: "x"}}}}
	if err := answers.WriteAnswers(root, "blueprint", recorded); err != nil {
		t.Fatal(err)
	}

	if code, err := run(root, []string{"forget", "gone:x.ts"}, io.Discard); code != 0 || err != nil {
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

	if code, err := run(root, []string{"forget", "domain:y.ts"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("a literal key holding a colon is forgotten when no pattern answer matches, got %d, %v", code, err)
	}
	left, err := answers.ReadAnswers(root, "blueprint")
	if err != nil || len(left.Files) != 0 || len(left.Patterns["domain"]["x.ts"]) != 1 {
		t.Fatalf("only the literal answer goes, got %+v, %v", left, err)
	}
}

func TestRunCheckNarrowedOrByGlobKeepsAStalePatternAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "align", "--why", "add it"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains", "tag", "tag.router.ts"), []byte(testtree.NoteRouterFor("tag", "Tags")), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"domains/tag", "**/*.ts", "domains/*/note.router.ts"} {
		if code, err := runCheck(root, []string{path}, io.Discard); code != 1 || err != nil {
			t.Fatalf("a check of %s reports the answer gone stale, got %d, %v", path, code, err)
		}
	}
}

func TestRunCheckReportsAnEmptyInstanceFolder(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if err := os.MkdirAll(filepath.Join(root, "domains", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, nil, io.Discard); code != 1 || err != nil {
		t.Fatalf("an empty instance folder lacks every template file, got %d, %v", code, err)
	}
}

func TestRunDiffRefusesATemplatePathNeitherSideHolds(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})

	if code, err := runDiff(root, []string{"domains/notes/typo.ts"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a template path that does not exist is not compared, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesAProjectVerdictWithoutBehavior(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"copier.yml": "x\n"}, map[string]string{})

	code, err := runAnswer(root, []string{"copier.yml", "--verdict", "project", "--why", "Starkeep renders no template"}, io.Discard)

	if code != 2 || err == nil || !strings.Contains(err.Error(), "--behavior") {
		t.Fatalf("a project verdict names its behavior, got %d, %v", code, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".parity", "blueprint.answers.toml")); statErr == nil {
		t.Fatal("a refused answer writes nothing")
	}
}

func TestRunDiffShowsAWholeFileAnswer(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "copier.yml": "x\n", "domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/note.schema.ts": "schema\n"}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	if code, err := runAnswer(root, []string{"copier.yml", "--verdict", "project", "--behavior", "Starkeep is built by hand", "--why", "Starkeep renders no template", "--notes", "Checked by hand."}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if code, err := runAnswer(root, []string{"domain:note.schema.ts", "--verdict", "align", "--why", "add the schema"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	for path, want := range map[string]string{"copier.yml": "behavior: Starkeep is built by hand", "domains/notes/note.schema.ts": "answered align: add the schema"} {
		var out bytes.Buffer
		if code, err := runDiff(root, []string{path}, &out); err != nil || code != 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("%s shows its answer, got %d, %v:\n%s", path, code, err, out.String())
		}
	}
}

// Lays out a project whose comparison holds a domain example with x.ts and y.ts, under the config exclude entries and pattern lines given.
func diffRoot(t *testing.T, exclude, pattern string, project map[string]string) string {
	files := map[string]string{
		"blueprint/README.md":             "r\n",
		"blueprint/domains/notes/x.ts":    "x\n",
		"blueprint/domains/notes/y.ts":    "y\n",
		"starkeep/.parity/_shared.toml":   "version = 1\nsecrets = []\n",
		"starkeep/.parity/blueprint.toml": "reference = \"../blueprint\"\ninclude = [\"**\"]\nexclude = [\".parity/**\"" + exclude + "]\n\n[[patterns]]\nname = \"domain\"\nfrom = \"domains/notes\"\n" + pattern,
	}
	for name, content := range project {
		files["starkeep/"+name] = content
	}
	return filepath.Join(testtree.With(t, files), "starkeep")
}

func TestRunDiffAnswersFromPairing(t *testing.T) {
	excluded := diffRoot(t, "", "to = \"domains/{name}\"\nexclude = [\"domains/shared\"]\n", map[string]string{"README.md": "r\n", "domains/shared/a.ts": "a\n", "domains/tag/x.ts": "x\n", "domains/tag/y.ts": "y\n"})
	var out bytes.Buffer
	if code, err := runDiff(excluded, []string{"README.md"}, &out); code != 0 || err != nil || out.String() != "README.md does not differ\n" {
		t.Errorf("README.md pairs by path and matches, yet diff gave %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	if code, err := runDiff(excluded, []string{"domains/shared/a.ts"}, &out); code != 2 || err == nil {
		t.Errorf("the pattern's exclude leaves domains/shared/a.ts out, yet diff gave %d, %v:\n%s", code, err, out.String())
	}
	for _, test := range []struct{ pattern, target, instance, other string }{
		{"to = \"src/{name}\"\n", "src/tasks/x.ts", "tasks", ""},
		{"to = \"src/{name}\"\ninstances = [\"billing\"]\n", "src/billing/x.ts", "billing", "tasks"},
	} {
		root := diffRoot(t, "", test.pattern, map[string]string{"src/tasks/y.ts": "y\n"})
		if code, err := runAnswer(root, []string{"domain:x.ts", "--instance", test.instance, "--verdict", "align", "--why", "add x to " + test.instance}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		out.Reset()
		code, err := runDiff(root, []string{test.target}, &out)
		text := out.String()
		if code != 0 || err != nil || !strings.Contains(text, "domain:x.ts: "+test.instance+" lacks the whole file") || !strings.Contains(text, "add x to "+test.instance) || test.other != "" && strings.Contains(text, test.other+" lacks") {
			t.Errorf("%s is the file %s lacks, so diff shows that instance lacking it with its answer, and no other, yet it gave %d, %v:\n%s", test.target, test.instance, code, err, text)
		}
	}
}

func TestRunDiffReadsATemplateFileThroughItsPairs(t *testing.T) {
	var out bytes.Buffer
	root := diffRoot(t, `, "src/*/x.ts"`, "to = \"src/{name}\"\ninstances = [\"billing\"]\n", map[string]string{"src/tasks/y.ts": "y\n"})
	if code, err := runDiff(root, []string{"domains/notes/y.ts"}, &out); code != 0 || err != nil {
		t.Fatalf("y.ts pairs with src/tasks/y.ts, yet diff gave %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	if code, err := runDiff(root, []string{"domains/notes/x.ts"}, &out); code != 2 || err == nil {
		t.Errorf("the exclude leaves x.ts out of every instance, so no instance compares it, yet diff gave %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	literal := diffRoot(t, `, "src/*/x.ts"`, "to = \"src/{name}\"\ninstances = [\"billing\"]\n", map[string]string{"src/tasks/y.ts": "y\n", "domains/notes/x.ts": "x\n"})
	if code, err := runDiff(literal, []string{"domains/notes/x.ts"}, &out); code != 0 || err != nil || !strings.Contains(out.String(), "does not differ") {
		t.Errorf("the project keeps domains/notes/x.ts as the template has it, so it is compared by path and matches, yet diff gave %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	partial := diffRoot(t, `, "src/billing/x.ts"`, "to = \"src/{name}\"\ninstances = [\"billing\"]\n", map[string]string{"src/tasks/y.ts": "y\n", "src/tasks/x.ts": "x\n"})
	code, err := runDiff(partial, []string{"domains/notes/x.ts"}, &out)
	if text := out.String(); code != 0 || err != nil || !strings.Contains(text, "tasks") || strings.Contains(text, "billing") || strings.Contains(text, "every instance") {
		t.Errorf("only tasks compares x.ts, as the exclude leaves billing's out, so diff names tasks alone and claims no more, yet it gave %d, %v:\n%s", code, err, text)
	}
}

func TestRunDiffRefusesAnInstanceFileTheConfigLeavesOut(t *testing.T) {
	root := diffRoot(t, `, "src/tasks/x.ts"`, "to = \"src/{name}\"\n", map[string]string{"src/tasks/x.ts": "changed\n", "src/tasks/y.ts": "y\n", "src/tasks/z.ts": "z\n"})
	var out bytes.Buffer
	code, err := runDiff(root, []string{"src/tasks/x.ts"}, &out)
	if code != 2 || err == nil || strings.Contains(out.String(), "no template file pairs with") {
		t.Errorf("the config leaves src/tasks/x.ts out, so diff refuses it as not compared, as docs/reference.md says, yet it gave %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	code, err = runDiff(root, []string{"src/tasks/z.ts"}, &out)
	if text := out.String(); code != 0 || err != nil || !strings.Contains(text, "no template file pairs with") {
		t.Errorf("no template file pairs with src/tasks/z.ts, so diff names it the instance's own, yet it gave %d, %v:\n%s", code, err, text)
	}
}

// Lays out a project whose a.ts is compared with blueprint's, holding 1, and whose ci.yaml with crush's, holding x.
func twoComparisons(t *testing.T, projectA, projectCI string) string {
	t.Helper()
	parent := testtree.With(t, map[string]string{
		"blueprint/a.ts":                  "1\n",
		"crush/ci.yaml":                   "x\n",
		"starkeep/a.ts":                   projectA,
		"starkeep/ci.yaml":                projectCI,
		"starkeep/.parity/_shared.toml":   "version = 1\nsecrets = []\n",
		"starkeep/.parity/blueprint.toml": "reference = \"../blueprint\"\ninclude = [\"a.ts\"]\n",
		"starkeep/.parity/crush.toml":     "reference = \"../crush\"\ninclude = [\"ci.yaml\"]\n",
	})
	return filepath.Join(parent, "starkeep")
}

func TestRunCheckRunsEveryComparison(t *testing.T) {
	root := twoComparisons(t, "2\n", "y\n")
	var out bytes.Buffer

	code, err := runCheck(root, nil, &out)

	if err != nil || code != 1 || !strings.Contains(out.String(), "blueprint") || !strings.Contains(out.String(), "crush") || !strings.Contains(out.String(), "ci.yaml") {
		t.Fatalf("every comparison is checked under its name, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerNamesItsComparison(t *testing.T) {
	root := twoComparisons(t, "2\n", "y\n")
	configs, err := config.LoadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	differences, err := differencesOf(root, configs["crush"])
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["ci.yaml"][0].ID

	if code, err := runAnswer(root, []string{"ci.yaml", id, "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("with two comparisons an answer names one, got %d, %v", code, err)
	}
	if code, err := runAnswer(root, []string{"ci.yaml", id, "--against", "crush", "--verdict", "project", "--behavior", "x", "--why", "own"}, io.Discard); code != 0 || err != nil {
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

	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("a folder whose files are all ignored is no instance, got %d, %v", code, err)
	}
}

func TestRunCheckReportsAnswersOfADroppedComparison(t *testing.T) {
	root := twoComparisons(t, "2\n", "y\n")
	if err := os.WriteFile(filepath.Join(root, ".parity", "retired.answers.toml"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer

	if code, err := runCheck(root, []string{"a.ts"}, &out); code != 1 || err != nil || !strings.Contains(out.String(), "retired") {
		t.Fatalf("answers under a comparison the config dropped are stale, got %d, %v:\n%s", code, err, out.String())
	}
	if code, err := run(root, []string{"forget", "--against", "retired"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("forget clears a dropped comparison's answers, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedSkipsComparisonsThePathMisses(t *testing.T) {
	root := twoComparisons(t, "2\n", "y\n")
	var out bytes.Buffer

	if _, err := runCheck(root, []string{"a.ts"}, &out); err != nil || strings.Contains(out.String(), "crush") {
		t.Fatalf("a comparison the path does not touch prints nothing, got %v:\n%s", err, out.String())
	}
}

func TestRunCheckNarrowsEachComparisonToThePathsItHolds(t *testing.T) {
	parent := testtree.With(t, map[string]string{
		"blueprint/a.ts":                         "1\n",
		"blueprint/domains/notes/note.router.ts": testtree.NoteRouter,
		"crush/domains/notes/missing.ts":         "x\n",
		"starkeep/a.ts":                          "1\n",
		"starkeep/domains/notes/missing.ts":      "x\n",
		"starkeep/.parity/_shared.toml":          "version = 1\nsecrets = []\n",
		"starkeep/.parity/blueprint.toml":        "reference = \"../blueprint\"\ninclude = [\"a.ts\"]\n\n[[patterns]]\nname = \"domain\"\nfrom = \"domains/notes\"\nto = \"src/{name}\"\n",
		"starkeep/.parity/crush.toml":            "reference = \"../crush\"\ninclude = [\"domains/notes/missing.ts\"]\n",
	})
	var out bytes.Buffer

	if code, err := runCheck(filepath.Join(parent, "starkeep"), []string{"a.ts", "domains/notes/missing.ts"}, &out); code != 0 || err != nil {
		t.Fatalf("only crush holds domains/notes/missing.ts, so blueprint's pattern stays out, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunCheckReportsCoverage(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	if _, err := runCheck(root, nil, &out); err != nil {
		t.Fatal(err)
	}

	// a.ts and the tag router have counterparts; extra.ts, the tag's own file and the two config files do not.
	if !strings.Contains(out.String(), "coverage: 2 of 6 project files have a counterpart (33%)") {
		t.Fatalf("got:\n%s", out.String())
	}
}

func TestRunCoverageListsFilesWithNoCounterpart(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	code, err := run(root, []string{"coverage"}, &out)

	text := out.String()
	if err != nil || code != 0 || !strings.Contains(text, "extra.ts") || !strings.Contains(text, "domains/tag/tag.own.ts") || !strings.Contains(text, ".parity/blueprint.toml") || strings.Contains(text, "  a.ts") {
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
	data, err := os.ReadFile(filepath.Join(root, ".parity", "blueprint.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".parity", "blueprint.toml"), append([]byte("include = [\"domains/tag/**\"]\n"), data...), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"domains/notes/note.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("a template file whose instances are included narrows to its pattern, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesAnAnswersFileNamingComparisons(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "extra.md": "x\n"})
	name := filepath.Join(root, ".parity", "blueprint.answers.toml")
	writeFile(t, name, "version = 1\n\n[comparison.blueprint]\n")

	code, text := attempt(root, "answer", "extra.md", "--verdict", "project", "--behavior", "x", "--why", "own")

	if code != 2 || !strings.Contains(text, ".parity/blueprint.answers.toml") || readFile(t, name) != "version = 1\n\n[comparison.blueprint]\n" {
		t.Fatalf("a file in another shape is refused and left alone, got %d, %s", code, text)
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
	work, err := check.LoadWorkspace(root, "blueprint", comparisonConfig, "")
	return work.Differences, err
}

func TestCoverageCountsWhatEveryComparisonReads(t *testing.T) {
	parent := testtree.With(t, map[string]string{
		"t/services/a.ts":        "1\n",
		"p/services/a.ts":        "1\n",
		"p/docs/x.md":            "x\n",
		"p/.env":                 "SECRET=1\n",
		"p/.parity/_shared.toml": "version = 1\nsecrets = []\n",
		"p/.parity/a.toml":       "reference = \"../t\"\ninclude = [\"services/**\"]\n",
		"p/.parity/b.toml":       "reference = \"../t\"\ninclude = [\"**\"]\nexclude = [\".parity/**\", \"services/**\"]\nsecrets = [\".env\"]\n",
	})
	var out bytes.Buffer

	if _, err := run(filepath.Join(parent, "p"), []string{"coverage"}, &out); err != nil {
		t.Fatal(err)
	}

	text := out.String()
	if strings.Contains(text, ".env") || !strings.Contains(text, "coverage: 1 of 5 project files") {
		t.Fatalf("a file any comparison keeps secret is never counted or named, got:\n%s", text)
	}
	if !strings.Contains(text, "project only (1)\n  docs/x.md") {
		t.Fatalf("a file one comparison includes takes that comparison's reason, got:\n%s", text)
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Runs one command and returns its exit code and what it prints on standard error.
func attempt(root string, args ...string) (int, string) {
	var stderr bytes.Buffer
	code, err := run(root, args, &bytes.Buffer{})
	if err != nil {
		writeRefusal(&stderr, err)
	}
	return code, stderr.String()
}

// A project with one differing file and one answer recorded for it.
func answeredProject(t *testing.T) (string, string) {
	t.Helper()
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "b.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "2\n"})
	id := hunkID(t, root, "a.ts")
	if code, text := attempt(root, "answer", "a.ts", id, "--verdict", "align", "--why", "copy it"); code != 0 {
		t.Fatalf("answer: got %d, %s", code, text)
	}
	return root, id
}

func TestReadsAsItStands(t *testing.T) {
	t.Run("reads an answer edited by hand", func(t *testing.T) {
		root, _ := answeredProject(t)
		name := filepath.Join(root, ".parity", "blueprint.answers.toml")
		writeFile(t, name, strings.Replace(readFile(t, name), "copy it", "copy that", 1))
		var out bytes.Buffer

		code, err := run(root, []string{"diff", "a.ts"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "copy that") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("reads a config edited by hand", func(t *testing.T) {
		root, _ := answeredProject(t)
		name := filepath.Join(root, ".parity", "blueprint.toml")
		writeFile(t, name, `include = ["a.ts", "domains/**"]`+"\n"+readFile(t, name))
		var out bytes.Buffer

		_, err := run(root, []string{"coverage"}, &out)

		if err != nil || !strings.Contains(out.String(), "b.ts") {
			t.Fatalf("b.ts is listed as not included, got %v:\n%s", err, out.String())
		}
	})

	t.Run("still refuses a hand-edited answer that breaks an answer rule", func(t *testing.T) {
		root, _ := answeredProject(t)
		name := filepath.Join(root, ".parity", "blueprint.answers.toml")
		writeFile(t, name, strings.Replace(readFile(t, name), `verdict = "align"`, `verdict = "project"`, 1))

		code, text := attempt(root, "check")

		if code != 2 || !strings.Contains(text, "behavior") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("writes nothing under the home folder", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		root, id := answeredProject(t)
		code, text := attempt(root, "forget", "a.ts", id)

		entries, err := os.ReadDir(home)
		if code != 0 || err != nil || len(entries) != 0 {
			t.Fatalf("got %d, %s, %v, %v", code, text, entries, err)
		}
	})

	t.Run("refuses a config naming no comparison by config's own message", func(t *testing.T) {
		root, _ := answeredProject(t)
		if err := os.Remove(filepath.Join(root, ".parity", "blueprint.toml")); err != nil {
			t.Fatal(err)
		}

		_, text := attempt(root, "check")

		if !strings.HasPrefix(text, ".parity names no comparison") {
			t.Fatalf("got %s", text)
		}
	})
}

func TestAnswersAndForgetsAtTheSameTimeAreAllKept(t *testing.T) {
	const count = 12
	project := map[string]string{}
	for i := range count {
		project[fmt.Sprintf("old%d.ts", i)] = "1\n"
		project[fmt.Sprintf("new%d.ts", i)] = "1\n"
	}
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, project)
	for i := range count {
		if code, text := attempt(root, "answer", fmt.Sprintf("old%d.ts", i), "--verdict", "align", "--why", "old"); code != 0 {
			t.Fatalf("answer: got %d, %s", code, text)
		}
	}

	var group sync.WaitGroup
	for i := range count {
		group.Go(func() {
			if code, text := attempt(root, "answer", fmt.Sprintf("new%d.ts", i), "--verdict", "align", "--why", "new"); code != 0 {
				t.Errorf("answer: got %d, %s", code, text)
			}
		})
		group.Go(func() {
			if code, text := attempt(root, "forget", fmt.Sprintf("old%d.ts", i)); code != 0 {
				t.Errorf("forget: got %d, %s", code, text)
			}
		})
	}
	group.Wait()

	text := readFile(t, filepath.Join(root, ".parity", "blueprint.answers.toml"))
	if added, left := strings.Count(text, `why = "new"`), strings.Count(text, `why = "old"`); added != count || left != 0 {
		t.Fatalf("%d of %d answers were kept and %d of %d forgotten ones remain", added, count, left, count)
	}
}

func TestAnswersAgainstTwoComparisonsAtTheSameTimeStayInTheirOwnFiles(t *testing.T) {
	parent := t.TempDir()
	project := filepath.Join(parent, "p")
	for _, folder := range []string{"one", "two", "p/.parity"} {
		if err := os.MkdirAll(filepath.Join(parent, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(project, ".parity", "_shared.toml"), "version = 1\ninclude = [\"*.ts\"]\nsecrets = []\n")
	const count = 10
	for _, name := range []string{"one", "two"} {
		writeFile(t, filepath.Join(project, ".parity", name+".toml"), "reference = \"../"+name+"\"\n")
	}
	for i := range count {
		writeFile(t, filepath.Join(project, fmt.Sprintf("f%d.ts", i)), "1\n")
	}

	var group sync.WaitGroup
	for i := range count {
		for _, name := range []string{"one", "two"} {
			group.Go(func() {
				if code, text := attempt(project, "answer", fmt.Sprintf("f%d.ts", i), "--against", name, "--verdict", "align", "--why", "for "+name); code != 0 {
					t.Errorf("answer: got %d, %s", code, text)
				}
			})
		}
	}
	group.Wait()

	for _, name := range []string{"one", "two"} {
		text := readFile(t, filepath.Join(project, ".parity", name+".answers.toml"))
		if strings.Count(text, "why = ") != count || strings.Count(text, `why = "for `+name+`"`) != count {
			t.Errorf("%s holds its own %d answers alone, got:\n%s", name, count, text)
		}
	}
}

func TestForgetAgainstRefusesANameWithNoAnswersFile(t *testing.T) {
	root, _ := answeredProject(t)
	outside := filepath.Join(root, "kept.answers.toml")
	writeFile(t, outside, "")

	for _, name := range []string{"gone", "../kept"} {
		if code, text := attempt(root, "forget", "--against", name); code != 2 || !strings.HasPrefix(text, "no answers are recorded for") {
			t.Errorf("%s: got %d, %s", name, code, text)
		}
	}
	readFile(t, outside)
}

func TestASecretSharedByEveryComparisonIsNeverPrinted(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", ".dev.vars": "SECRET=1\n", "own.key": "SECRET=2\n"})
	name := filepath.Join(root, ".parity", "blueprint.toml")
	config := readFile(t, name)

	writeFile(t, name, "secrets = [\"*.key\"]\n"+config)
	for _, secret := range []string{".dev.vars", "own.key"} {
		if code, _ := attempt(root, "diff", secret); code != 2 {
			t.Errorf("%s is secret, got %d", secret, code)
		}
	}

	writeFile(t, name, "secrets = [\"!.dev.vars\"]\n"+config)
	if code, text := attempt(root, "check"); code != 2 || !strings.Contains(text, ".parity/blueprint.toml") {
		t.Errorf("a comparison that uncovers a shared secret is refused, got %d, %s", code, text)
	}
}

func TestEveryCommandOpensARefusalWithTheFileAtFault(t *testing.T) {
	for _, broken := range []struct{ file, content, want string }{
		{"_shared.toml", "version = 2\n", ".parity/_shared.toml needs"},
		{"blueprint.toml", "reference = \"../gone\"\n", ".parity/blueprint.toml: the reference ../gone"},
		{"blueprint.toml", "reference = 5\n", ".parity/blueprint.toml: reference should be"},
		{"blueprint.answers.toml", "files = 5\n", ".parity/blueprint.answers.toml: files should be"},
	} {
		root, id := answeredProject(t)
		writeFile(t, filepath.Join(root, ".parity", broken.file), broken.content)

		for _, args := range [][]string{{"check"}, {"coverage"}, {"diff", "a.ts"}, {"answer", "a.ts", id, "--verdict", "align", "--why", "x"}} {
			if code, text := attempt(root, args...); code != 2 || !strings.HasPrefix(text, broken.want) {
				t.Errorf("%s with %q: got %d, %s", args[0], broken.content, code, text)
			}
		}
	}
}

func TestEveryCommandRefusesAnUnreadableFolderAlike(t *testing.T) {
	for name, prepare := range map[string]func(root string) error{
		"no folder":           func(string) error { return nil },
		"a file in its place": func(root string) error { return os.WriteFile(filepath.Join(root, config.Folder), nil, 0o644) },
		"an empty folder":     func(root string) error { return os.Mkdir(filepath.Join(root, config.Folder), 0o755) },
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := prepare(root); err != nil {
				t.Fatal(err)
			}
			_, want := config.LoadConfigs(root)
			if want == nil || !strings.HasPrefix(want.Error(), ".parity/_shared.toml: ") {
				t.Fatalf("reading the config gives %v", want)
			}

			_, answerErr := runAnswer(root, []string{"a.ts", "abc", "--verdict", "align", "--why", "r"}, io.Discard)
			_, forgetErr := runForget(root, []string{"a.ts"}, io.Discard)

			for command, got := range map[string]error{"answer": answerErr, "forget": forgetErr} {
				if got == nil || got.Error() != want.Error() {
					t.Errorf("%s refuses with %v, want %v", command, got, want)
				}
			}
		})
	}
}

func TestAnswerAndForgetTestNamedInstancesAsSets(t *testing.T) {
	var names []string
	var instances []pairs.Instance
	var lacking []diff.Lacking
	for i := range 40000 {
		name := fmt.Sprintf("f%05d", i)
		names = append(names, name)
		instances = append(instances, pairs.Instance{Name: name})
		lacking = append(lacking, diff.Lacking{Block: diff.Block{ID: "b", Lines: []string{"x"}}, Instance: name, Hash: "h"})
	}
	differences := check.Differences{Instances: map[string][]pairs.Instance{"p": instances}, Lacking: map[string]map[string][]diff.Lacking{"p": {"x.ts": lacking}}}
	recorded := answers.EmptyAnswers()
	request := answerRequest{Key: "p:x.ts", ID: "b", Instances: names, Answer: answers.Answer{Why: "on purpose", Verdict: answers.VerdictReference}}

	start := testtree.Spent()
	for _, why := range []string{"on purpose", "replaced"} {
		request.Answer.Why = why
		if err := answerPattern(&recorded, differences, "p", "x.ts", request); err != nil {
			t.Fatal(err)
		}
	}
	answered := testtree.Spent() - start
	if list := recorded.Patterns["p"]["x.ts"]["b"]; len(list) != 1 || list[0].Why != "replaced" || len(list[0].Instances) != 40000 || len(list[0].Lacking) != 40000 {
		t.Fatalf("got %d answers", len(list))
	}
	start = testtree.Spent()
	if err := forget(&recorded, config.Config{Patterns: []config.Pattern{{Name: "p"}}}, "p:x.ts", "b", names[1:]); err != nil {
		t.Fatal(err)
	}
	forgot := testtree.Spent() - start
	if list := recorded.Patterns["p"]["x.ts"]["b"]; len(list) != 1 || list[0].Why != "replaced" || len(list[0].Instances) != 1 || list[0].Instances[0] != "f00000" || len(list[0].Lacking) != 1 || list[0].Lacking["f00000"] != "h" {
		t.Fatalf("forgetting all but one instance left %+v", list)
	}
	if answered > 500*time.Millisecond || forgot > 500*time.Millisecond {
		t.Errorf("recording and replacing an answer naming 40,000 instances took %v, and forgetting them %v, as if each instance scanned every named one", answered, forgot)
	}
}

func TestAnswerEveryHunkWalksTheHunksOnce(t *testing.T) {
	var hunks []diff.Hunk
	for i := range 40000 {
		hunks = append(hunks, diff.Hunk{ID: fmt.Sprintf("h%05d", i)})
	}
	hunks = append(hunks, diff.Hunk{ID: "h00000"})
	differences := check.Differences{Hunks: map[string][]diff.Hunk{"lib/a.ts": hunks}}
	recorded := answers.EmptyAnswers()
	request := answerRequest{Key: "lib/a.ts", EveryHunk: true, Answer: answers.Answer{Why: "on purpose", Verdict: answers.VerdictReference}}

	start := testtree.Spent()
	ids, err := answerEveryHunk(&recorded, differences, request)
	elapsed := testtree.Spent() - start
	if err != nil || len(ids) != 40000 || len(recorded.Files["lib/a.ts"]) != 40000 {
		t.Fatalf("got %d ids, %d answered, %v", len(ids), len(recorded.Files["lib/a.ts"]), err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("answering 40,000 hunks took %v, as if each hunk searched every other", elapsed)
	}
}

func TestRunPatternFindingsNameTheirPattern(t *testing.T) {
	lacking := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	whole := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	if code, err := run(lacking, []string{"check"}, &out); code != 1 || err != nil || !strings.Contains(out.String(), "next: run parity diff domains/notes/note.router.ts for domain:note.router.ts,") {
		t.Fatalf("check names the pattern in its next line, got %d, %v:\n%s", code, err, out.String())
	}
	differences, err := differencesOf(lacking, mustConfig(t, lacking))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := run(lacking, []string{"answer", "domain:note.router.ts", id, "--verdict", "align", "--why", "tag should hold the block"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	out.Reset()
	if code, err := run(lacking, []string{"check"}, &out); code != 0 || err != nil || !strings.Contains(out.String(), "next: align domain:note.router.ts "+id+" to the better design") {
		t.Fatalf("check names the pattern of a finding to align, got %d, %v:\n%s", code, err, out.String())
	}
	out.Reset()
	if code, err := run(whole, []string{"diff", "domains/tag/tag.router.ts"}, &out); code != 0 || err != nil || !strings.HasPrefix(out.String(), "domains/tag/tag.router.ts holds every block of domain:note.router.ts\n") {
		t.Fatalf("diff says an instance holds every block, got %d, %v:\n%s", code, err, out.String())
	}
	expectRefusal(t, whole, []string{"answer", "domain:note.router.ts", answers.WholeFileID, "--verdict", "project", "--behavior", "x", "--why", "own"}, "no instance lacks domain:note.router.ts")
}

func TestRunCoverageOfOneComparison(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "3\n"})
	var out bytes.Buffer

	code, err := run(root, []string{"coverage", "--against", "blueprint"}, &out)

	if code != 0 || err != nil || !strings.Contains(out.String(), "project only (1)\n  b.ts\n") || !strings.Contains(out.String(), "coverage: 2 of 5 ") {
		t.Fatalf("coverage --against blueprint, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunRunsInTheWorkingDirectory(t *testing.T) {
	t.Chdir(testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"}))
	var out, stderr bytes.Buffer

	if code := Run([]string{"check"}, &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("check in the working directory, got %d, stderr %q", code, stderr.String())
	}
	if code := Run([]string{"merge"}, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "merge") {
		t.Fatalf("an unknown command, got %d, stderr %q", code, stderr.String())
	}
}

func TestRunPrintsItsUsage(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"help"}, {"check", "--help"}, {"answer", "--help"}, {"forget", "--help"}} {
		var out, stderr bytes.Buffer
		if code := Run(args, &out, &stderr); code != 0 || out.String() != usage+"\n" || stderr.Len() != 0 {
			t.Fatalf("%v, got %d, stdout %q, stderr %q", args, code, out.String(), stderr.String())
		}
	}
}

func TestRunPrintsItsVersion(t *testing.T) {
	for _, flag := range []string{"--version", "-v"} {
		var out, stderr bytes.Buffer
		if code := Run([]string{flag}, &out, &stderr); code != 0 || out.String() != "parity (devel)\n" || stderr.Len() != 0 {
			t.Fatalf("%s, got %d, %q, stderr %q", flag, code, out.String(), stderr.String())
		}
	}
}
