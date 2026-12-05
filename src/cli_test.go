package parity

import (
	"bytes"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseAnswerArgs(t *testing.T) {
	t.Run("reads the key, id, instances, verdict, reason and notes", func(t *testing.T) {
		request, err := parseAnswerArgs([]string{"domain:note.router.ts", "abc", "--instance", "billing", "--instance", "tag", "--verdict", "align", "--why", "copy it", "--notes", "checked"})

		want := AnswerRequest{Key: "domain:note.router.ts", ID: "abc", Instances: []string{"billing", "tag"}, Answer: Answer{Why: "copy it", Verdict: verdictAlign, Notes: "checked"}}
		if err != nil || !reflect.DeepEqual(request, want) {
			t.Fatalf("got %+v, %v", request, err)
		}
	})

	t.Run("reads a key with no id", func(t *testing.T) {
		request, err := parseAnswerArgs([]string{"domains/billing/**", "--verdict", "project", "--why", "Starkeep's"})

		if err != nil || request.ID != "" || request.Key != "domains/billing/**" {
			t.Fatalf("got %+v, %v", request, err)
		}
	})

	refusals := []struct {
		name string
		args []string
	}{
		{"refuses no key", []string{"--verdict", "project", "--why", "x"}},
		{"refuses an unknown verdict", []string{"a.ts", "abc", "--verdict", "keep", "--why", "x"}},
		{"refuses an empty reason", []string{"a.ts", "abc", "--verdict", "project", "--why", ""}},
		{"refuses an unknown flag", []string{"a.ts", "abc", "--verdict", "project", "--why", "x", "--hash", "y"}},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseAnswerArgs(refusal.args); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

// Lays out a template and a project beside each other, the project's config naming the template and one domain pattern.
func projects(t *testing.T, template, project map[string]string) string {
	t.Helper()
	parent := t.TempDir()
	write := func(side string, files map[string]string) {
		for name, content := range files {
			full := filepath.Join(parent, side, name)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A test laying out no domain gets the example and a matching instance, so the pattern the config names always has its template.
	holdsDomain := func(files map[string]string) bool {
		for name := range files {
			if strings.HasPrefix(name, "domains/") {
				return true
			}
		}
		return false
	}
	template = maps.Clone(template)
	project = maps.Clone(project)
	if !holdsDomain(template) && !holdsDomain(project) {
		template["domains/notes/note.router.ts"] = noteRouter
		project["domains/tag/tag.router.ts"] = noteRouterFor("tag", "Tags")
	}
	write("blueprint", template)
	project[configFile] = `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["**"], "exclude": ["tools.config.json", "parity.answers.json"],
  "secrets": [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"], "swaps": [{ "from": "blueprint", "to": "starkeep" }],
  "patterns": [{ "name": "domain", "from": "domains/notes", "to": "domains/{name}", "swaps": [{ "from": "notes", "to": "{names}" }, { "from": "Notes", "to": "{Names}" }, { "from": "note", "to": "{name}" }],
  "paths": [{ "from": "notes", "to": "{name}" }] }] } } }`
	write("starkeep", project)
	return filepath.Join(parent, "starkeep")
}

const noteRouter = "import note\nimport b\nimport c\n\nfunc listNotes() {\n  items := all()\n  return items\n}\n"

func TestDifferencesIn(t *testing.T) {
	t.Run("finds literal hunks, lacking blocks and one-sided files from disk", func(t *testing.T) {
		root := projects(t,
			map[string]string{"vite.config.ts": "x = 1\n", "copier.yml": "a\n", "domains/notes/note.router.ts": noteRouter},
			map[string]string{"vite.config.ts": "x = 2\n", "deno.json": "{}\n", "domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"},
		)
		configs, err := loadConfigs(root)
		config := configs["blueprint"]
		if err != nil {
			t.Fatal(err)
		}

		differences, err := differencesOf(root, config)

		if err != nil || len(differences.Hunks["vite.config.ts"]) != 1 || len(differences.OneSided) != 2 || len(differences.Lacking["domain"]["note.router.ts"]) != 1 || len(differences.Instances["domain"]) != 1 {
			t.Fatalf("got %+v, %v", differences, err)
		}
	})

	t.Run("refuses a reference folder that does not exist", func(t *testing.T) {
		root := treeWith(t, map[string]string{configFile: `{ "parity": { "blueprint": { "reference": "../missing", "include": ["**"], "secrets": [] } } }`})
		configs, err := loadConfigs(root)
		config := configs["blueprint"]
		if err != nil {
			t.Fatal(err)
		}

		if _, err := differencesOf(root, config); err == nil {
			t.Fatal("compared, want an error")
		}
	})
}

func TestNarrow(t *testing.T) {
	config := Config{Patterns: []Pattern{domainPattern}}
	differences := Differences{
		Hunks:     map[string][]Hunk{"vite.config.ts": {{ID: "a"}}, "services/api/env.ts": {{ID: "b"}}},
		Lacking:   map[string]map[string][]Lacking{"domain": {"note.router.ts": {{Instance: "tag"}}}},
		Instances: map[string][]Instance{"domain": {{Name: "tag", Folder: "domains/tag"}}},
		OneSided:  []LiteralPair{{ProjectPath: "services/api/extra.ts", Side: projectOnly}},
	}

	t.Run("keeps literal files under a path", func(t *testing.T) {
		narrowed := narrow(differences, config, []string{"services"}, nil)

		if len(narrowed.Hunks) != 1 || len(narrowed.Hunks["services/api/env.ts"]) != 1 || len(narrowed.OneSided) != 1 || len(narrowed.Lacking) != 0 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps a pattern whose instances lie under a path", func(t *testing.T) {
		narrowed := narrow(differences, config, []string{"domains/tag"}, nil)

		if len(narrowed.Hunks) != 0 || len(narrowed.Lacking["domain"]) != 1 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps everything with no path", func(t *testing.T) {
		if narrowed := narrow(differences, config, nil, nil); !reflect.DeepEqual(narrowed, differences) {
			t.Fatalf("got %+v", narrowed)
		}
	})
}

func TestRunCheck(t *testing.T) {
	t.Run("passes once every file and block matches after the swaps", func(t *testing.T) {
		root := projects(t,
			map[string]string{"a.ts": "blueprint\n", "domains/notes/note.router.ts": noteRouter},
			map[string]string{"a.ts": "starkeep\n", "domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n\nfunc listTags() {\n  items := all()\n  return items\n}\n"},
		)

		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("fails and lists a block every instance lacks", func(t *testing.T) {
		root := projects(t,
			map[string]string{"domains/notes/note.router.ts": noteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"},
		)
		var out bytes.Buffer

		code, err := runCheck(root, nil, &out)

		if err != nil || code != 1 || !strings.Contains(out.String(), "feed, tag") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("exits 2 for a flag after a path", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runCheck(root, []string{"a.ts", "--all"}, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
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
		root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "2\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		id := differences.Hunks["a.ts"][0].ID

		if code, err := runAnswer(root, []string{"a.ts", id, "--verdict", "project", "--why", "Starkeep sets 2"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records a block answer for every instance lacking it", func(t *testing.T) {
		root := projects(t,
			map[string]string{"domains/notes/note.router.ts": noteRouter},
			map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"},
		)
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID

		if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "project", "--why", "Each domain lists its own"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records a folder answer covering one-sided files", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "billing/b.ts": "y\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})

		if code, err := runAnswer(root, []string{"billing/**", "--verdict", "project", "--why", "Starkeep's billing"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		code, err := runCheck(root, nil, io.Discard)

		if err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for an id that does not exist", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})

		if code, err := runAnswer(root, []string{"a.ts", "000000000000", "--verdict", "project", "--why", "x"}, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("exits 2 for a folder glob matching no one-sided file", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		if code, err := runAnswer(root, []string{"nothing/**", "--verdict", "project", "--why", "x"}, io.Discard); err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})
}

func TestRunDiff(t *testing.T) {
	t.Run("prints a literal file's hunks with their ids", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		var out bytes.Buffer

		code, err := runDiff(root, []string{"a.ts"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "-1") || !strings.Contains(out.String(), "+2") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("prints a pattern's template file as its lacking blocks", func(t *testing.T) {
		root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
		var out bytes.Buffer

		code, err := runDiff(root, []string{"domains/notes/note.router.ts"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "func listNotes() {") || !strings.Contains(out.String(), "tag") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("prints a one-sided file whole", func(t *testing.T) {
		root := projects(t, map[string]string{"copier.yml": "x\n"}, map[string]string{})
		var out bytes.Buffer

		code, err := runDiff(root, []string{"copier.yml"}, &out)

		if err != nil || code != 0 || !strings.Contains(out.String(), "x") {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
	})

	t.Run("exits 2 for a path neither side holds", func(t *testing.T) {
		root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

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

// Builds a project's differences under a given config, the way loadWorkspace does from the config on disk.
func differencesOf(root string, config Config) (Differences, error) {
	reference, project, err := sidesIn(root, config)
	if err != nil {
		return Differences{}, err
	}
	return differencesBetween(withFolderInstances(config, reference, project), reference, project)
}

func mustConfig(t *testing.T, root string) Config {
	t.Helper()
	configs, err := loadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	return configs["blueprint"]
}

func TestRunDiffNeverPrintsSecrets(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", ".dev.vars": "SECRET=1\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{".dev.vars"}, &out)

	if err == nil || code != 2 || strings.Contains(out.String(), "SECRET") {
		t.Fatalf("got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerPatternFiles(t *testing.T) {
	template := map[string]string{"domains/notes/note.router.ts": noteRouter, "domains/notes/edges/notes.db.ts": "query a\nquery b\nquery c\n"}
	instances := map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags"), "domains/feed/feed.router.ts": noteRouterFor("feed", "Feeds")}

	t.Run("records a whole-file answer with no id", func(t *testing.T) {
		root := projects(t, template, instances)

		if code, err := runAnswer(root, []string{"domain:edges/notes.db.ts", "--verdict", "project", "--why", "No domain keeps edges"}, io.Discard); err != nil || code != 0 {
			t.Fatalf("answer: got %d, %v", code, err)
		}
		if code, err := runCheck(root, nil, io.Discard); err != nil || code != 0 {
			t.Fatalf("check: got %d, %v", code, err)
		}
	})

	t.Run("records an answer for named instances only", func(t *testing.T) {
		root := projects(t, template, instances)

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
	root := projects(t,
		map[string]string{"domains/notes/note.router.ts": noteRouter},
		map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n\nfunc listTags() {\n  items := other()\n  return items\n}\n"},
	)
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if _, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "project", "--why", "Tag returns other"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains/tag/tag.router.ts"), []byte("import tag\nimport b\nimport c\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, err := runCheck(root, nil, io.Discard)
	if err != nil || code != 1 {
		t.Fatalf("a changed set of lacking lines asks again, got %d, %v", code, err)
	}
	if _, err := runAnswer(root, []string{"domain:note.router.ts", id, "--instance", "tag", "--verdict", "project", "--why", "Tag lists nothing"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if code, err := runCheck(root, nil, io.Discard); err != nil || code != 0 {
		t.Fatalf("answering the instance alone settles it, got %d, %v", code, err)
	}
}

func TestDifferencesInBinaryPatternFile(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/icon.png": "png\x00a"}, map[string]string{"domains/tag/icon.png": "png\x00b"})

	differences, err := differencesOf(root, mustConfig(t, root))

	lacking := differences.Lacking["domain"]["icon.png"]
	if err != nil || len(lacking) != 1 || len(lacking[0].Block.Lines) != 1 {
		t.Fatalf("a binary template file is one block, got %+v, %v", lacking, err)
	}
}

func TestNarrowToTemplateExample(t *testing.T) {
	config := Config{Patterns: []Pattern{domainPattern}}
	differences := Differences{Lacking: map[string]map[string][]Lacking{"domain": {"note.router.ts": {{Instance: "tag"}}}}}

	if narrowed := narrow(differences, config, []string{"domains/notes"}, nil); len(narrowed.Lacking["domain"]) != 1 {
		t.Fatalf("a path naming the template example keeps its pattern, got %+v", narrowed)
	}
}

// The template's note router as one instance would hold it whole, its names swapped in.
func noteRouterFor(name, plural string) string {
	return "import " + name + "\nimport b\nimport c\n\nfunc list" + plural + "() {\n  items := all()\n  return items\n}\n"
}

func TestRunDiffOnAnInstanceFile(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"domains/tag/tag.router.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag: lacks the whole block") {
		t.Fatalf("an instance's file prints its lacking blocks, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunDiffSummarizesBinary(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "logo.png": "\x00\x01PNG", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"logo.png"}, &out)

	if err != nil || code != 0 || strings.Contains(out.String(), "\x00") || !strings.Contains(out.String(), "binary, 5 bytes") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestRunAnswerTakesAColonPathAsLiteral(t *testing.T) {
	root := projects(t, map[string]string{"a:b.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a:b.ts": "2\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["a:b.ts"][0].ID
	var out bytes.Buffer

	code, err := runAnswer(root, []string{"a:b.ts", id, "--verdict", "project", "--why", "kept"}, &out)

	if err != nil || code != 0 {
		t.Fatalf("a key whose prefix names no pattern is a file path, got %d, %v", code, err)
	}
}

func TestRunAnswerPrintsNoDoubleSpace(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "billing/a.ts": "x\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	var out bytes.Buffer

	if _, err := runAnswer(root, []string{"billing/**", "--verdict", "project", "--why", "own"}, &out); err != nil || strings.Contains(out.String(), "  ") {
		t.Fatalf("got %v: %q", err, out.String())
	}
}

func TestRunAnswerTakesAPatternNamedPathAsLiteral(t *testing.T) {
	root := projects(t, map[string]string{"domain": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"domain": "2\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	code, err := runAnswer(root, []string{"domain", differences.Hunks["domain"][0].ID, "--verdict", "project", "--why", "kept"}, io.Discard)

	if err != nil || code != 0 {
		t.Fatalf("a key with no colon is a path, got %d, %v", code, err)
	}
}

func TestRunCheckRefusesAPathNeitherSideHolds(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})

	if code, err := runCheck(root, []string{"nosuch/path"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a mistyped path must not read as a clean check, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedKeepsAWiderGlobAnswer(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "docs/a/x.md": "x\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	if code, err := runAnswer(root, []string{"docs/**", "--verdict", "project", "--why", "no docs here"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := runCheck(root, []string{"docs/a"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("the glob answer covers the narrowed path too, got %d, %v", code, err)
	}
}

func TestRunAnswerTakesABracketedFileName(t *testing.T) {
	root := projects(t, map[string]string{"pages/[id].ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"pages/[id].ts": "2\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}

	if code, err := runAnswer(root, []string{"pages/[id].ts", differences.Hunks["pages/[id].ts"][0].ID, "--verdict", "project", "--why", "kept"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunAnswerTakesAOneSidedFileByPath(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "extra/only.md": "x\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})

	if code, err := runAnswer(root, []string{"extra/only.md", "--verdict", "project", "--why", "Starkeep's own"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("got %d, %v", code, err)
	}
	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("check: got %d, %v", code, err)
	}
}

func TestRunForgetClearsAStaleAnswer(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "docs/x.md": "x\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	if code, err := runAnswer(root, []string{"docs/**", "--verdict", "align", "--why", "add docs"}, io.Discard); err != nil || code != 0 {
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
	wide := Answer{Why: "both", Verdict: verdictProject, Instances: []string{"a", "b"}}
	narrow := Answer{Why: "a alone", Verdict: verdictAlign, Instances: []string{"a"}}

	list := merged([]Answer{wide}, narrow)

	if err := validAnswerList(list, true); err != nil || len(list) != 2 || !reflect.DeepEqual(list[0].Instances, []string{"b"}) {
		t.Fatalf("answering a moves it out of [a, b], got %+v, %v", list, err)
	}
}

func TestRunForgetTrimsAPatternAnswer(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n", "domains/feed/feed.router.ts": "import feed\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--instance", "feed", "--instance", "tag", "--verdict", "project", "--why", "own"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	if code, err := run(root, []string{"forget", "domain:note.router.ts", id, "--instance", "tag"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget tag: got %d, %v", code, err)
	}
	answers, err := readAnswers(root, "blueprint")
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := answers.Patterns["domain"]["note.router.ts"][id][0].Lacking["tag"]; kept {
		t.Fatalf("a forgotten instance leaves the answer's lacking too, got %+v", answers.Patterns)
	}

	if code, err := run(root, []string{"forget", "domain:note.router.ts", id}, io.Discard); err != nil || code != 0 {
		t.Fatalf("forget: got %d, %v", code, err)
	}
	answers, err = readAnswers(root, "blueprint")
	if err != nil || len(answers.Patterns) != 0 {
		t.Fatalf("forgetting the last answer leaves no empty maps, got %+v, %v", answers.Patterns, err)
	}
}

func TestRunCheckTakesAListedInstanceWithNoFolder(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, configFile), bytes.Replace(data, []byte(`"to": "domains/{name}",`), []byte(`"to": "domains/{name}", "instances": ["billing"],`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"domains/billing"}, io.Discard); code == 2 {
		t.Fatalf("a listed instance with no folder yet is a path the check covers, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesAnUnknownInstance(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID

	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--instance", "tag", "--instance", "tagg", "--verdict", "project", "--why", "own"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a name that is no instance is a typo, got %d, %v", code, err)
	}
}

func TestRunCheckTakesAFileUnderAListedInstance(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, configFile), bytes.Replace(data, []byte(`"to": "domains/{name}",`), []byte(`"to": "domains/{name}", "instances": ["billing"],`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"domains/billing/billing.router.ts"}, io.Discard); code == 2 {
		t.Fatalf("a file under a listed instance names that instance, got %d, %v", code, err)
	}
}

func TestRunDiffNamesAnInstancesOwnFile(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags"), "domains/tag/tag.extra.ts": "x\n"})
	var out bytes.Buffer

	code, err := runDiff(root, []string{"domains/tag/tag.extra.ts"}, &out)

	if err != nil || code != 0 || !strings.Contains(out.String(), "tag's own") {
		t.Fatalf("got %d, %v: %q", code, err, out.String())
	}
}

func TestDifferencesInRefusesAReferenceThatIsAFile(t *testing.T) {
	root := treeWith(t, map[string]string{configFile: `{ "parity": { "blueprint": { "reference": "tools.config.json", "include": ["**"], "secrets": [] } } }`})

	if _, err := differencesOf(root, mustConfig(t, root)); err == nil {
		t.Fatal("a reference that is a file holds no template, so it is refused")
	}
}

func TestRunCheckNarrowedToAnInstanceFileKeepsItsFindings(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	if code, err := runCheck(root, []string{"domains/tag/tag.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("the instance lacks a block, so the narrowed check fails, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedToATemplateFileOrGlobKeepsThePattern(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})

	for _, path := range []string{"domains/notes/note.router.ts", "**/*.ts"} {
		if code, err := runCheck(root, []string{path}, io.Discard); code != 1 || err != nil {
			t.Fatalf("%s covers the lacking block, got %d, %v", path, code, err)
		}
	}
}

func TestDifferencesInRefusesAPatternWhoseFromIsMissing(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": "x\n"})

	if _, err := differencesOf(root, mustConfig(t, root)); err == nil {
		t.Fatal("a pattern whose from folder the template lacks compares nothing, so it is refused")
	}
}

func TestRunForgetClearsAnAnswerOfARemovedPattern(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	answers := emptyAnswers()
	answers.Patterns["gone"] = map[string]map[string][]Answer{"x.ts": {"": {{Why: "old", Verdict: verdictProject}}}}
	if err := writeAnswers(root, "blueprint", answers); err != nil {
		t.Fatal(err)
	}

	if code, err := run(root, []string{"forget", "gone:x.ts"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("a removed pattern's stale answer is cleared, got %d, %v", code, err)
	}
}

func TestDifferencesInRefusesAnExampleTheConfigExcludes(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	config := mustConfig(t, root)
	config.Exclude = append(config.Exclude, "domains/**/*.router.ts")

	if _, err := differencesOf(root, config); err == nil {
		t.Fatal("an example whose every file is excluded compares nothing, so it is refused")
	}
}

func TestRunForgetFallsBackToALiteralKeyWithAColon(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
	answers := emptyAnswers()
	answers.Patterns["domain"] = map[string]map[string][]Answer{"x.ts": {"": {{Why: "kept", Verdict: verdictProject}}}}
	answers.Files["domain:y.ts"] = map[string][]Answer{"": {{Why: "own", Verdict: verdictProject}}}
	if err := writeAnswers(root, "blueprint", answers); err != nil {
		t.Fatal(err)
	}

	if code, err := run(root, []string{"forget", "domain:y.ts"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("a literal key holding a colon is forgotten when no pattern answer matches, got %d, %v", code, err)
	}
}

func TestRunCheckNarrowedKeepsAStalePatternAnswer(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "align", "--why", "add it"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains", "tag", "tag.router.ts"), []byte(noteRouterFor("tag", "Tags")), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"domains/tag"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("the narrowed check reports the answer gone stale, got %d, %v", code, err)
	}
}

func TestDifferencesInTakesAnIncludeNamingOnlyTheProject(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	config := mustConfig(t, root)
	config.Include = []string{"domains/tag/**"}

	if _, err := differencesOf(root, config); err != nil {
		t.Fatalf("include matches the instance's paths, so the pattern compares, got %v", err)
	}
}

func TestRunCheckByGlobKeepsAStalePatternAnswer(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Lacking["domain"]["note.router.ts"][0].Block.ID
	if code, err := runAnswer(root, []string{"domain:note.router.ts", id, "--verdict", "align", "--why", "add it"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if err := os.WriteFile(filepath.Join(root, "domains", "tag", "tag.router.ts"), []byte(noteRouterFor("tag", "Tags")), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"**/*.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("a glob matching an instance's file judges its stale answers, got %d, %v", code, err)
	}
}

func TestRunCheckReportsAnEmptyInstanceFolder(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	if err := os.MkdirAll(filepath.Join(root, "domains", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, nil, io.Discard); code != 1 || err != nil {
		t.Fatalf("an empty instance folder lacks every template file, got %d, %v", code, err)
	}
}

func TestRunDiffRefusesATemplatePathNeitherSideHolds(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})

	if code, err := runDiff(root, []string{"domains/notes/typo.ts"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("a template path that does not exist is not compared, got %d, %v", code, err)
	}
}

func TestRunDiffShowsAWholeFileAnswer(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "copier.yml": "x\n", "domains/notes/note.router.ts": noteRouter, "domains/notes/note.schema.ts": "schema\n"}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags")})
	if code, err := runAnswer(root, []string{"copier.yml", "--verdict", "project", "--why", "Starkeep renders no template", "--notes", "Checked by hand."}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	if code, err := runAnswer(root, []string{"domain:note.schema.ts", "--verdict", "align", "--why", "add the schema"}, io.Discard); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}

	for path, want := range map[string]string{"copier.yml": "answered project: Starkeep renders no template", "domains/notes/note.schema.ts": "answered align: add the schema"} {
		var out bytes.Buffer
		if code, err := runDiff(root, []string{path}, &out); err != nil || code != 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("%s shows its answer, got %d, %v:\n%s", path, code, err, out.String())
		}
	}
}

// Lays out a project compared with two templates, blueprint and crush, each holding one differing file.
func twoComparisons(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	files := map[string]string{
		"blueprint/a.ts":         "1\n",
		"crush/ci.yaml":          "x\n",
		"starkeep/a.ts":          "2\n",
		"starkeep/ci.yaml":       "y\n",
		"starkeep/" + configFile: `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["a.ts"], "secrets": [] }, "crush": { "reference": "../crush", "include": ["ci.yaml"], "secrets": [] } } }`,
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

	code, err := runCheck(root, nil, &out)

	if err != nil || code != 1 || !strings.Contains(out.String(), "blueprint") || !strings.Contains(out.String(), "crush") || !strings.Contains(out.String(), "ci.yaml") {
		t.Fatalf("every comparison is checked under its name, got %d, %v:\n%s", code, err, out.String())
	}
}

func TestRunAnswerNamesItsComparison(t *testing.T) {
	root := twoComparisons(t)
	configs, err := loadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	differences, err := differencesOf(root, configs["crush"])
	if err != nil {
		t.Fatal(err)
	}
	id := differences.Hunks["ci.yaml"][0].ID

	if code, err := runAnswer(root, []string{"ci.yaml", id, "--verdict", "project", "--why", "own"}, io.Discard); code != 2 || err == nil {
		t.Fatalf("with two comparisons an answer names one, got %d, %v", code, err)
	}
	if code, err := runAnswer(root, []string{"ci.yaml", id, "--against", "crush", "--verdict", "project", "--why", "own"}, io.Discard); code != 0 || err != nil {
		t.Fatalf("answer against crush: got %d, %v", code, err)
	}
	crush, err := readAnswers(root, "crush")
	if err != nil || len(crush.Files["ci.yaml"][id]) != 1 {
		t.Fatalf("the answer sits under crush, got %+v, %v", crush, err)
	}
	blueprint, err := readAnswers(root, "blueprint")
	if err != nil || len(blueprint.Files) != 0 {
		t.Fatalf("blueprint's answers are untouched, got %+v, %v", blueprint, err)
	}
}

func TestReadAnswersRefusesTheOldShape(t *testing.T) {
	root := treeWith(t, map[string]string{answersFile: `{ "files": { "a.ts": { "abc": [{ "why": "x", "verdict": "project" }] } }, "patterns": {} }`})

	if _, err := readAnswers(root, "blueprint"); err == nil {
		t.Fatal("an answers file not keyed by comparison is refused, not read as empty")
	}
}

func TestRunCheckSkipsAFolderHoldingOnlyIgnoredFiles(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter, ".gitignore": "*.log\n"}, map[string]string{"domains/tag/tag.router.ts": noteRouterFor("tag", "Tags"), "domains/old/old.log": "x\n", ".gitignore": "*.log\n"})

	if code, err := runCheck(root, nil, io.Discard); code != 0 || err != nil {
		t.Fatalf("a folder whose files are all ignored is no instance, got %d, %v", code, err)
	}
}

func TestRunCheckReportsAnswersOfADroppedComparison(t *testing.T) {
	root := twoComparisons(t)
	if err := os.WriteFile(filepath.Join(root, answersFile), []byte(`{ "retired": { "files": {}, "patterns": {} } }`), 0o644); err != nil {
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
	root := twoComparisons(t)
	var out bytes.Buffer

	if _, err := runCheck(root, []string{"a.ts"}, &out); err != nil || strings.Contains(out.String(), "crush") {
		t.Fatalf("a comparison the path does not touch prints nothing, got %v:\n%s", err, out.String())
	}
}

func TestRunCheckReportsCoverage(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	if _, err := runCheck(root, nil, &out); err != nil {
		t.Fatal(err)
	}

	// a.ts and the tag router have counterparts; extra.ts, the tag's own file and tools.config.json do not.
	if !strings.Contains(out.String(), "coverage: 2 of 5 project files have a counterpart (40%)") {
		t.Fatalf("got:\n%s", out.String())
	}
}

func TestRunCoverageListsFilesWithNoCounterpart(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": noteRouter}, map[string]string{"a.ts": "1\n", "extra.ts": "x\n", "domains/tag/tag.router.ts": noteRouterFor("tag", "Tags"), "domains/tag/tag.own.ts": "own\n"})
	var out bytes.Buffer

	code, err := run(root, []string{"coverage"}, &out)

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

func TestCoverageCountsWhatEveryComparisonReads(t *testing.T) {
	parent := t.TempDir()
	files := map[string]string{
		"t/services/a.ts": "1\n",
		"p/services/a.ts": "1\n",
		"p/docs/x.md":     "x\n",
		"p/.env":          "SECRET=1\n",
		"p/" + configFile: `{ "parity": { "a": { "reference": "../t", "include": ["services/**"], "secrets": [] }, "b": { "reference": "../t", "include": ["**"], "exclude": ["tools.config.json"], "secrets": [".env"] } } }`,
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

	if _, err := run(filepath.Join(parent, "p"), []string{"coverage"}, &out); err != nil {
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

func TestRunCheckTakesATemplatePathTheIncludeLeavesOut(t *testing.T) {
	root := projects(t, map[string]string{"domains/notes/note.router.ts": noteRouter}, map[string]string{"domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"})
	data, err := os.ReadFile(filepath.Join(root, configFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, configFile), bytes.Replace(data, []byte(`"include": ["**"]`), []byte(`"include": ["domains/tag/**"]`), 1), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, err := runCheck(root, []string{"domains/notes/note.router.ts"}, io.Discard); code != 1 || err != nil {
		t.Fatalf("a template file whose instances are included narrows to its pattern, got %d, %v", code, err)
	}
}

func TestRunAnswerRefusesANullAnswersFile(t *testing.T) {
	root := projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "extra.md": "x\n"})
	if err := os.WriteFile(filepath.Join(root, answersFile), []byte("null\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, err := runAnswer(root, []string{"extra.md", "--verdict", "project", "--why", "own"}, io.Discard)

	if code != 2 || err == nil {
		t.Fatalf("an answers file of null is refused, got %d, %v", code, err)
	}
}
