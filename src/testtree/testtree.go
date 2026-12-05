package testtree

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Writes the given files under a new temporary folder, creating their folders, and returns its path.
func With(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// Lays out a template and a project beside each other, the project's config naming the template and one domain pattern.
func Projects(t *testing.T, template, project map[string]string) string {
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
		template["domains/notes/note.router.ts"] = NoteRouter
		project["domains/tag/tag.router.ts"] = NoteRouterFor("tag", "Tags")
	}
	write("blueprint", template)
	project["tools.config.json"] = `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["**"], "exclude": ["tools.config.json", "parity.answers.json"],
  "secrets": [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"], "swaps": [{ "from": "blueprint", "to": "starkeep" }],
  "patterns": [{ "name": "domain", "from": "domains/notes", "to": "domains/{name}", "swaps": [{ "from": "notes", "to": "{names}" }, { "from": "Notes", "to": "{Names}" }, { "from": "note", "to": "{name}" }],
  "paths": [{ "from": "notes", "to": "{name}" }] }] } } }`
	write("starkeep", project)
	return filepath.Join(parent, "starkeep")
}

const NoteRouter = "import note\nimport b\nimport c\n\nfunc listNotes() {\n  items := all()\n  return items\n}\n"

// The template's note router as one instance would hold it whole, its names swapped in.
func NoteRouterFor(name, plural string) string {
	return "import " + name + "\nimport b\nimport c\n\nfunc list" + plural + "() {\n  items := all()\n  return items\n}\n"
}
