package parity

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIsGlob(t *testing.T) {
	if !isGlob("domains/billing/**") || !isGlob("a?.ts") || isGlob("services/api/src/env.ts") {
		t.Fatal("a key holding *, ? or [ is a glob, and a plain path is not")
	}
}

func TestValidAnswer(t *testing.T) {
	good := Answer{Why: "Starkeep binds R2", Verdict: verdictProject}
	if err := validAnswer(good, false); err != nil {
		t.Fatalf("refused a valid answer: %v", err)
	}

	refusals := []struct {
		name      string
		answer    Answer
		isPattern bool
	}{
		{"refuses an empty reason", Answer{Why: " ", Verdict: verdictProject}, false},
		{"refuses a reason past 160 characters", Answer{Why: strings.Repeat("a", whyLimit+1), Verdict: verdictProject}, false},
		{"refuses a reason holding a newline", Answer{Why: "one\ntwo", Verdict: verdictProject}, false},
		{"refuses an unknown verdict", Answer{Why: "x", Verdict: "keep"}, false},
		{"refuses notes past 2,048 characters", Answer{Why: "x", Verdict: verdictProject, Notes: strings.Repeat("a", notesLimit+1)}, false},
		{"refuses instances on a literal file's answer", Answer{Why: "x", Verdict: verdictProject, Instances: []string{"tag"}}, false},
		{"refuses lacking hashes on a literal file's answer", Answer{Why: "x", Verdict: verdictProject, Lacking: map[string]string{"tag": "abc"}}, false},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if err := validAnswer(refusal.answer, refusal.isPattern); err == nil {
				t.Fatal("accepted, want an error")
			}
		})
	}

	t.Run("accepts instances and lacking hashes on a pattern's answer", func(t *testing.T) {
		answer := Answer{Why: "x", Verdict: verdictAlign, Instances: []string{"tag"}, Lacking: map[string]string{"tag": "abc"}}

		if err := validAnswer(answer, true); err != nil {
			t.Fatal(err)
		}
	})
}

func TestValidAnswerList(t *testing.T) {
	general := Answer{Why: "x", Verdict: verdictProject}
	billing := Answer{Why: "y", Verdict: verdictAlign, Instances: []string{"billing"}}
	cases := []struct {
		name    string
		answers []Answer
		valid   bool
	}{
		{"accepts one general answer beside one naming instances", []Answer{general, billing}, true},
		{"refuses two answers naming no instance", []Answer{general, general}, false},
		{"refuses two answers whose instance lists share an instance", []Answer{billing, {Why: "z", Verdict: verdictProject, Instances: []string{"billing", "tag"}}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := validAnswerList(c.answers, true); (err == nil) != c.valid {
				t.Fatalf("got %v", err)
			}
		})
	}
}

const answersJSON = `{
  "files": {
    "vite.config.ts": { "8b1e04c2aa90": [{ "why": "Starkeep runs a search database", "verdict": "project" }] },
    "domains/billing/**": { "": [{ "why": "Starkeep's billing domain", "verdict": "project" }] }
  },
  "patterns": {
    "domain": {
      "note.router.ts": {
        "3f9a2c1e0b7d": [{ "why": "Each domain defines its own procedures", "verdict": "project", "lacking": { "tag": "5c01d2e9a4b3" } }],
        "": [{ "why": "No domain keeps edges", "verdict": "project" }]
      }
    }
  }
}`

func TestParseAnswers(t *testing.T) {
	t.Run("reads literal, folder, block and whole-file answers", func(t *testing.T) {
		answers, err := parseAnswers([]byte(answersJSON))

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
		{"refuses an invalid answer", `{ "files": { "a.ts": { "abc": [{ "why": "", "verdict": "project" }] } } }`},
		{"refuses an unknown field", `{ "files": {}, "extra": {} }`},
		{"refuses a file that is not JSON", `answers`},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseAnswers([]byte(refusal.data)); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

func TestReadAnswers(t *testing.T) {
	t.Run("reads empty answers from a project with no answers file", func(t *testing.T) {
		answers, err := readAnswers(t.TempDir(), "blueprint")

		if err != nil || answers.Files == nil || answers.Patterns == nil || len(answers.Files)+len(answers.Patterns) != 0 {
			t.Fatalf("got %+v, %v", answers, err)
		}
	})
}

func TestWriteAnswers(t *testing.T) {
	t.Run("writes what readAnswers reads back under the comparison's name, indented two spaces and ending in a newline", func(t *testing.T) {
		root := t.TempDir()
		answers, err := parseAnswers([]byte(answersJSON))
		if err != nil {
			t.Fatal(err)
		}

		if err := writeAnswers(root, "blueprint", answers); err != nil {
			t.Fatal(err)
		}
		data, readErr := os.ReadFile(filepath.Join(root, answersFile))
		read, err := readAnswers(root, "blueprint")

		if readErr != nil || err != nil || !reflect.DeepEqual(read, answers) || !strings.HasPrefix(string(data), "{\n  \"blueprint\": {\n    \"files\"") || !strings.HasSuffix(string(data), "}\n") {
			t.Fatalf("got %s, %v, %v", data, readErr, err)
		}
	})
}

func TestHunkAnswer(t *testing.T) {
	answers, err := parseAnswers([]byte(answersJSON))
	if err != nil {
		t.Fatal(err)
	}

	if answer, found := hunkAnswer(answers, "vite.config.ts", "8b1e04c2aa90"); !found || answer.Verdict != verdictProject {
		t.Fatalf("got %+v, %v", answer, found)
	}
	if _, found := hunkAnswer(answers, "vite.config.ts", "000000000000"); found {
		t.Fatal("found an answer for an id no answer names")
	}
}

func TestFolderAnswer(t *testing.T) {
	answers, err := parseAnswers([]byte(answersJSON))
	if err != nil {
		t.Fatal(err)
	}

	if answer, found := folderAnswer(answers, "domains/billing/billing.db.ts"); !found || answer.Why != "Starkeep's billing domain" {
		t.Fatalf("got %+v, %v", answer, found)
	}
	if _, found := folderAnswer(answers, "domains/tag/tag.db.ts"); found {
		t.Fatal("found a folder answer for a path no glob matches")
	}
}

func TestFileAnswer(t *testing.T) {
	answers := Answers{Patterns: map[string]map[string]map[string][]Answer{"domain": {"edges/notes.db.ts": {wholeFileID: {
		{Why: "No domain keeps edges", Verdict: verdictProject},
		{Why: "Billing takes edges", Verdict: verdictAlign, Instances: []string{"billing"}},
	}}}}}

	if answer, _ := fileAnswer(answers, "domain", "edges/notes.db.ts", "billing"); answer.Verdict != verdictAlign {
		t.Fatalf("an answer naming the instance wins, got %+v", answer)
	}
	if answer, found := fileAnswer(answers, "domain", "edges/notes.db.ts", "tag"); !found || answer.Verdict != verdictProject {
		t.Fatalf("the general answer covers the rest, got %+v", answer)
	}
	if _, found := fileAnswer(answers, "domain", "notes.router.ts", "tag"); found {
		t.Fatal("found a whole-file answer for a template file with none")
	}
}

func TestBlockAnswer(t *testing.T) {
	block := Block{ID: "3f9a2c1e0b7d"}
	answers := Answers{Patterns: map[string]map[string]map[string][]Answer{"domain": {"note.router.ts": {block.ID: {
		{Why: "Each domain defines its own", Verdict: verdictProject, Lacking: map[string]string{"tag": "aaa", "feed": "bbb"}},
		{Why: "Billing takes the template's", Verdict: verdictAlign, Instances: []string{"billing"}, Lacking: map[string]string{"billing": "ccc"}},
	}}}}}
	cases := []struct {
		name     string
		instance string
		hash     string
		want     Verdict
		found    bool
	}{
		{"finds the general answer for an instance whose lacking lines match", "tag", "aaa", verdictProject, true},
		{"finds an answer naming the instance before the general one", "billing", "ccc", verdictAlign, true},
		{"finds nothing once the instance's lacking lines changed", "tag", "zzz", "", false},
		{"finds nothing for an instance the answer holds no hash for", "bookmark", "aaa", "", false},
		{"never falls back to the general answer once an instance's own answer went stale", "billing", "zzz", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			answer, found := blockAnswer(answers, Lacking{Block: block, Instance: c.instance, Hash: c.hash}, "domain", "note.router.ts")

			if found != c.found || answer.Verdict != c.want {
				t.Fatalf("got %+v, %v", answer, found)
			}
		})
	}
}

func TestValidAnswerCountsCharacters(t *testing.T) {
	if err := validAnswer(Answer{Why: strings.Repeat("é", whyLimit), Verdict: verdictProject}, false); err != nil {
		t.Fatalf("160 characters fit, got %v", err)
	}
}

func TestParseAnswersRefusesABlockAnswerWithoutLacking(t *testing.T) {
	data := []byte(`{"files":{},"patterns":{"domain":{"r.ts":{"bbbbbbbbbbbb":[{"why":"x","verdict":"project"}]}}}}`)

	if _, err := parseAnswers(data); err == nil {
		t.Fatal("a block answer records what each instance lacked, so one without is refused")
	}
}

func TestValidAnswerCountsNotesInCharacters(t *testing.T) {
	if err := validAnswer(Answer{Why: "x", Verdict: verdictProject, Notes: strings.Repeat("é", notesLimit)}, false); err != nil {
		t.Fatalf("2,048 characters of notes fit, got %v", err)
	}
}
