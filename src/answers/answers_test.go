package answers

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/testtree"
)

func TestCoversReadsBracketsAsAName(t *testing.T) {
	for _, c := range []struct {
		key, path string
		want      bool
	}{
		{"app/[id]/page.ts", "app/[id]/page.ts", true},
		{"app/[id]/page.ts", "app/i/page.ts", false},
		{"app/*/page.ts", "app/[id]/page.ts", true},
		{"app/*/page.ts", "app/i/page.ts", true},
		{"domains/billing/**", "domains/billing/a/b.ts", true},
		{"a?.ts", "ab.ts", true},
		{"services/api/src/env.ts", "services/api/src/env.ts", true},
	} {
		if got := Covers(c.key, c.path); got != c.want {
			t.Errorf("Covers(%q, %q) is %v, want %v", c.key, c.path, got, c.want)
		}
	}
}

func TestFolderAnswerReadsBracketsAsAName(t *testing.T) {
	recorded := EmptyAnswers()
	recorded.Files["app/[id]/page.ts"] = map[string][]Answer{WholeFileID: {{Why: "r", Verdict: VerdictAlign}}}
	if _, found := FolderAnswer(recorded, new([]string), "app/[id]/page.ts"); !found {
		t.Error("the file named is answered")
	}
	if _, found := FolderAnswer(recorded, new([]string), "app/i/page.ts"); found {
		t.Error("a file nobody named is not answered")
	}
}

func TestValidAnswer(t *testing.T) {
	good := Answer{Why: "Starkeep binds R2", Verdict: VerdictProject, Behavior: "x"}
	if err := ValidAnswer(good, false); err != nil {
		t.Fatalf("refused a valid answer: %v", err)
	}

	refusals := []struct {
		name      string
		answer    Answer
		isPattern bool
	}{
		{"refuses an empty reason", Answer{Why: " ", Verdict: VerdictProject, Behavior: "x"}, false},
		{"refuses a reason past 160 characters", Answer{Why: strings.Repeat("a", whyLimit+1), Verdict: VerdictProject, Behavior: "x"}, false},
		{"refuses a reason holding a newline", Answer{Why: "one\ntwo", Verdict: VerdictProject, Behavior: "x"}, false},
		{"refuses an unknown verdict", Answer{Why: "x", Verdict: "keep"}, false},
		{"refuses notes past 2,048 characters", Answer{Why: "x", Verdict: VerdictProject, Behavior: "x", Notes: strings.Repeat("a", notesLimit+1)}, false},
		{"refuses instances on a literal file's answer", Answer{Why: "x", Verdict: VerdictProject, Behavior: "x", Instances: []string{"tag"}}, false},
		{"refuses a project verdict with no behavior", Answer{Why: "x", Verdict: VerdictProject}, false},
		{"refuses a project verdict whose behavior is only spaces", Answer{Why: "x", Verdict: VerdictProject, Behavior: "  "}, false},
		{"refuses a behavior past 160 characters", Answer{Why: "x", Verdict: VerdictProject, Behavior: strings.Repeat("a", whyLimit+1)}, false},
		{"refuses a behavior holding a newline", Answer{Why: "x", Verdict: VerdictProject, Behavior: "one\ntwo"}, false},
		{"refuses a behavior on an align verdict", Answer{Why: "x", Verdict: VerdictAlign, Behavior: "x"}, false},
		{"refuses a behavior on a reference verdict", Answer{Why: "x", Verdict: VerdictReference, Behavior: "x"}, false},
		{"refuses lacking hashes on a literal file's answer", Answer{Why: "x", Verdict: VerdictProject, Behavior: "x", Lacking: map[string]string{"tag": "abc"}}, false},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if err := ValidAnswer(refusal.answer, refusal.isPattern); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}

	t.Run("accepts instances and lacking hashes on a pattern's answer", func(t *testing.T) {
		answer := Answer{Why: "x", Verdict: VerdictAlign, Instances: []string{"tag"}, Lacking: map[string]string{"tag": "abc"}}

		if err := ValidAnswer(answer, true); err != nil {
			t.Fatal(err)
		}
	})
}

func TestValidAnswerList(t *testing.T) {
	general := Answer{Why: "x", Verdict: VerdictProject, Behavior: "x"}
	billing := Answer{Why: "y", Verdict: VerdictAlign, Instances: []string{"billing"}}
	cases := []struct {
		name    string
		answers []Answer
		valid   bool
	}{
		{"accepts one general answer beside one naming instances", []Answer{general, billing}, true},
		{"refuses two answers naming no instance", []Answer{general, general}, false},
		{"refuses two answers whose instance lists share an instance", []Answer{billing, {Why: "z", Verdict: VerdictProject, Behavior: "x", Instances: []string{"billing", "tag"}}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidAnswerList(c.answers, true); (err == nil) != c.valid {
				t.Fatalf("got %v", err)
			}
		})
	}
}

const answersTOML = `[[files."vite.config.ts".8b1e04c2aa90]]
why = "Starkeep runs a search database"
verdict = "project"
behavior = "x"

[[files."domains/billing/**".file]]
why = "Starkeep's billing domain"
verdict = "project"
behavior = "x"

[[patterns.domain."note.router.ts".3f9a2c1e0b7d]]
why = "Each domain defines its own procedures"
verdict = "project"
behavior = "x"
lacking = { tag = "5c01d2e9a4b3" }

[[patterns.domain."note.router.ts".file]]
why = "No domain keeps edges"
verdict = "project"
behavior = "x"
`

const blueprintAnswers = ".parity/blueprint.answers.toml"

// A project holding an empty parity folder, where answers are written.
func withFolder(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, config.Folder), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestParseAnswers(t *testing.T) {
	t.Run("reads literal, folder, block and whole-file answers", func(t *testing.T) {
		answers, err := parseAnswers(blueprintAnswers, []byte(answersTOML))

		if err != nil {
			t.Fatal(err)
		}
		if answers.Files["vite.config.ts"]["8b1e04c2aa90"][0].Why != "Starkeep runs a search database" || answers.Patterns["domain"]["note.router.ts"]["3f9a2c1e0b7d"][0].Lacking["tag"] != "5c01d2e9a4b3" {
			t.Fatalf("got %+v", answers)
		}
	})

	refusals := []struct {
		name string
		data string
	}{
		{"refuses an invalid answer", "[[files.\"a.ts\".abc]]\nwhy = \"\"\nverdict = \"project\"\nbehavior = \"x\"\n"},
		{"refuses an unknown field", "[files]\n[extra]\n"},
		{"refuses a file that is not TOML", `answers`},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseAnswers(blueprintAnswers, []byte(refusal.data)); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

func TestReadAnswers(t *testing.T) {
	t.Run("reads empty answers from a project with no answers file", func(t *testing.T) {
		answers, err := ReadAnswers(t.TempDir(), "blueprint")

		if err != nil || answers.Files == nil || answers.Patterns == nil || len(answers.Files)+len(answers.Patterns) != 0 {
			t.Fatalf("got %+v, %v", answers, err)
		}
	})
}

func TestWriteAnswers(t *testing.T) {
	t.Run("writes what readAnswers reads back, in the comparison's own file", func(t *testing.T) {
		root := withFolder(t)
		answers, err := parseAnswers(blueprintAnswers, []byte(answersTOML))
		if err != nil {
			t.Fatal(err)
		}

		if err := WriteAnswers(root, "blueprint", answers); err != nil {
			t.Fatal(err)
		}
		data, readErr := os.ReadFile(filepath.Join(root, blueprintAnswers))
		read, err := ReadAnswers(root, "blueprint")

		if readErr != nil || err != nil || !reflect.DeepEqual(read, answers) || !strings.HasPrefix(string(data), "[files]\n") || !strings.Contains(string(data), "\nwhy = \"Starkeep's billing domain\"\nverdict = \"project\"\nbehavior = \"x\"\n") {
			t.Fatalf("got %s, %v, %v", data, readErr, err)
		}
	})
}

func TestHunkAnswer(t *testing.T) {
	answers, err := parseAnswers(blueprintAnswers, []byte(answersTOML))
	if err != nil {
		t.Fatal(err)
	}

	if answer, found := HunkAnswer(answers, "vite.config.ts", "8b1e04c2aa90"); !found || answer.Verdict != VerdictProject {
		t.Fatalf("got %+v, %v", answer, found)
	}
	if _, found := HunkAnswer(answers, "vite.config.ts", "000000000000"); found {
		t.Fatal("found an answer for an id no answer names")
	}
}

func TestFolderAnswer(t *testing.T) {
	answers, err := parseAnswers(blueprintAnswers, []byte(answersTOML))
	if err != nil {
		t.Fatal(err)
	}

	if answer, found := FolderAnswer(answers, new([]string), "domains/billing/billing.db.ts"); !found || answer.Why != "Starkeep's billing domain" {
		t.Fatalf("got %+v, %v", answer, found)
	}
	if _, found := FolderAnswer(answers, new([]string), "domains/tag/tag.db.ts"); found {
		t.Fatal("found a folder answer for a path no glob matches")
	}
}

func TestFileAnswers(t *testing.T) {
	answers := Answers{Patterns: map[string]map[string]map[string][]Answer{"domain": {"edges/notes.db.ts": {WholeFileID: {
		{Why: "No domain keeps edges", Verdict: VerdictProject, Behavior: "x"},
		{Why: "Billing takes edges", Verdict: VerdictAlign, Instances: []string{"billing"}},
		{Why: "A later answer naming billing", Verdict: VerdictReference, Instances: []string{"billing"}},
	}}}}}

	// One lookup scans the list and later ones read its index, so each is asked of both.
	answerFor := FileAnswers(answers, "domain", "edges/notes.db.ts")
	for range 2 {
		if answer, _ := answerFor("billing"); answer.Verdict != VerdictAlign {
			t.Fatalf("an answer naming the instance wins, got %+v", answer)
		}
		if answer, found := answerFor("tag"); !found || answer.Verdict != VerdictProject {
			t.Fatalf("the general answer covers the rest, got %+v", answer)
		}
	}
	if _, found := FileAnswers(answers, "domain", "notes.router.ts")("tag"); found {
		t.Fatal("found a whole-file answer for a template file with none")
	}
}

func TestBlockAnswers(t *testing.T) {
	block := diff.Block{ID: "3f9a2c1e0b7d"}
	answers := Answers{Patterns: map[string]map[string]map[string][]Answer{"domain": {"note.router.ts": {block.ID: {
		{Why: "Each domain defines its own", Verdict: VerdictProject, Behavior: "x", Lacking: map[string]string{"tag": "aaa", "feed": "bbb"}},
		{Why: "Billing takes the template's", Verdict: VerdictAlign, Instances: []string{"billing"}, Lacking: map[string]string{"billing": "ccc"}},
	}}}}}
	cases := []struct {
		name     string
		instance string
		hash     string
		want     Verdict
		found    bool
	}{
		{"finds the general answer for an instance whose lacking lines match", "tag", "aaa", VerdictProject, true},
		{"finds an answer naming the instance before the general one", "billing", "ccc", VerdictAlign, true},
		{"finds nothing once the instance's lacking lines changed", "tag", "zzz", "", false},
		{"finds nothing for an instance the answer holds no hash for", "bookmark", "aaa", "", false},
		{"never falls back to the general answer once an instance's own answer went stale", "billing", "zzz", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			answerFor := BlockAnswers(answers, "domain", "note.router.ts", block.ID)
			for range 2 {
				answer, found := answerFor(diff.Lacking{Block: block, Instance: c.instance, Hash: c.hash})
				if found != c.found || answer.Verdict != c.want {
					t.Fatalf("got %+v, %v", answer, found)
				}
			}
		})
	}
}

func TestFileAnswersFindsNothingForAnInstanceNoAnswerNames(t *testing.T) {
	recorded := EmptyAnswers()
	recorded.Patterns["domain"] = map[string]map[string][]Answer{"r.ts": {WholeFileID: {{Why: "x", Verdict: VerdictAlign, Instances: []string{"billing"}}}}}
	answerFor := FileAnswers(recorded, "domain", "r.ts")

	for range 3 {
		if answer, found := answerFor("tag"); found {
			t.Fatalf("the only answer names another instance, got %+v", answer)
		}
	}
	if _, found := answerFor("billing"); !found {
		t.Fatal("the named instance keeps its answer")
	}
}

func TestValidAnswerCountsCharacters(t *testing.T) {
	if err := ValidAnswer(Answer{Why: strings.Repeat("é", whyLimit), Verdict: VerdictProject, Behavior: "x"}, false); err != nil {
		t.Fatalf("160 characters fit, got %v", err)
	}
}

func TestParseAnswersRefusesABlockAnswerWithoutLacking(t *testing.T) {
	data := []byte("[[patterns.domain.\"r.ts\".bbbbbbbbbbbb]]\nwhy = \"x\"\nverdict = \"align\"\n")

	if _, err := parseAnswers(blueprintAnswers, data); err == nil {
		t.Fatal("a block answer records what each instance lacked, so one without is refused")
	}
}

func TestValidAnswerCountsNotesInCharacters(t *testing.T) {
	if err := ValidAnswer(Answer{Why: "x", Verdict: VerdictProject, Behavior: "x", Notes: strings.Repeat("é", notesLimit)}, false); err != nil {
		t.Fatalf("2,048 characters of notes fit, got %v", err)
	}
}

func TestReadAnswersRefusesAFileParityCannotRead(t *testing.T) {
	refusals := []struct {
		name string
		data string
		at   string
	}{
		{"refuses an answer's key spelled in capitals", "[[files.\"a.ts\".abc]]\nWhy = \"x\"\nwhy = \"y\"\nverdict = \"align\"\n", ""},
		{"refuses a version, which only the shared file states", "version = 1\n", ""},
		{"refuses answers kept under a comparison's name", "[[comparison.blueprint.files.\"a.ts\".abc]]\nwhy = \"x\"\nverdict = \"align\"\n", ""},
		{"refuses an answer holding a key answers do not have", "[[files.\"a.ts\".abc]]\nwhy = \"x\"\nverdict = \"project\"\nbehavior = \"x\"\nreason = \"y\"\n", ""},
		{"refuses a wrong pattern answer by the pattern and file it is under", "[[patterns.domain.\"r.ts\".file]]\nwhy = \"x\"\nverdict = \"maybe\"\n", ": domain:r.ts: "},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			root := testtree.With(t, map[string]string{blueprintAnswers: refusal.data})

			if _, err := ReadAnswers(root, "blueprint"); err == nil || !strings.HasPrefix(err.Error(), blueprintAnswers+refusal.at) {
				t.Fatalf("want a refusal naming the file, got %v", err)
			}
		})
	}
}

func TestWriteAnswersEscapesText(t *testing.T) {
	root := withFolder(t)
	answers := EmptyAnswers()
	answers.Files["a \"b\".ts"] = map[string][]Answer{WholeFileID: {{Why: `a "quoted" \\ reason`, Verdict: VerdictProject, Behavior: "x", Notes: "line one\nline two\ttab"}}}

	if err := WriteAnswers(root, "blueprint", answers); err != nil {
		t.Fatal(err)
	}
	read, err := ReadAnswers(root, "blueprint")

	if err != nil || !reflect.DeepEqual(read, answers) {
		t.Fatalf("got %+v, %v", read, err)
	}
}

func TestWriteAnswersWritesTheSameBytesInSortedOrder(t *testing.T) {
	answers := EmptyAnswers()
	for _, path := range []string{"c.ts", "a.ts", "b.ts"} {
		answers.Files[path] = map[string][]Answer{WholeFileID: {{Why: "x", Verdict: VerdictAlign}}}
	}
	first, second := withFolder(t), withFolder(t)

	if err := WriteAnswers(first, "blueprint", answers); err != nil {
		t.Fatal(err)
	}
	if err := WriteAnswers(second, "blueprint", answers); err != nil {
		t.Fatal(err)
	}
	one, oneErr := os.ReadFile(filepath.Join(first, blueprintAnswers))
	two, twoErr := os.ReadFile(filepath.Join(second, blueprintAnswers))

	text := string(one)
	a, b, c := strings.Index(text, `"a.ts".file]]`), strings.Index(text, `"b.ts".file]]`), strings.Index(text, `"c.ts".file]]`)
	if oneErr != nil || twoErr != nil || string(one) != string(two) || a < 0 || !(a < b && b < c) {
		t.Fatalf("want the same sorted bytes twice, got:\n%s\n%s", one, two)
	}
}

func TestAnAnswersMistakeIsNamedInTheFilesOwnTerms(t *testing.T) {
	for text, want := range map[string]string{
		"[[files.\"a.ts\".file]]\nwhy = 5":        ".parity/x.answers.toml: files.a.ts.file.why should be text, not a number",
		"[[files.\"a.ts\".file]]\nreason = \"r\"": `.parity/x.answers.toml holds the key "reason", which parity does not know`,
		"files = 5": ".parity/x.answers.toml: files should be a table, not a number",
	} {
		root := testtree.With(t, map[string]string{config.AnswersFile("x"): text + "\n"})
		_, err := ReadAnswers(root, "x")
		if err == nil || err.Error() != want {
			t.Errorf("%q is refused with %v, want %q", text, err, want)
		}
	}
}

func TestAFailedWriteNamesTheAnswersFile(t *testing.T) {
	const want = ".parity/x.answers.toml: cannot be changed: "

	root := t.TempDir()
	if err := WriteAnswers(root, "x", EmptyAnswers()); err == nil || !strings.HasPrefix(err.Error(), want) || strings.Contains(err.Error(), root) {
		t.Errorf("writing with no folder gives %v", err)
	}
	if err := RemoveAnswers(root, "x"); !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), want) || strings.Contains(err.Error(), root) {
		t.Errorf("removing no file gives %v", err)
	}

	// A folder in the file's place lets the copy be written and refuses only the rename.
	if err := os.MkdirAll(filepath.Join(root, ".parity/x.answers.toml/inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteAnswers(root, "x", EmptyAnswers()); err == nil || !strings.HasPrefix(err.Error(), want) || strings.Contains(err.Error(), root) {
		t.Errorf("replacing a folder gives %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".parity/.x.answers.toml.tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a failed rewrite should leave no partial copy, got %v", err)
	}
}

func TestWriteAnswersRefusesTextThatIsNotUTF8(t *testing.T) {
	root := withFolder(t)
	if err := WriteAnswers(root, "blueprint", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(root, blueprintAnswers))
	if err != nil {
		t.Fatal(err)
	}
	for path, why := range map[string]string{"b\xffd.ts": "x", "a.ts": "b\xffd"} {
		answers := EmptyAnswers()
		answers.Files[path] = map[string][]Answer{WholeFileID: {{Why: why, Verdict: VerdictAlign}}}
		err := WriteAnswers(root, "blueprint", answers)
		after, readErr := os.ReadFile(filepath.Join(root, blueprintAnswers))
		if err == nil || err.Error() != blueprintAnswers+": a path or a text given is not UTF-8, which the file cannot hold" || readErr != nil || !bytes.Equal(before, after) {
			t.Errorf("%q, %q: got %v, %v and %s", path, why, err, readErr, after)
		}
	}
}
