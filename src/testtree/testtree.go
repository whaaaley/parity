package testtree

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Writes the given files under a new temporary folder, creating their folders, and returns its path.
func With(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, files)
	return root
}

func write(t testing.TB, root string, files map[string]string) {
	t.Helper()
	if err := writeFiles(root, files); err != nil {
		t.Fatal(err)
	}
}

// Spent returns the CPU time this process has used, which a test holds to a limit in place of the clock, so a busy machine, which only makes it wait, does not fail it.
func Spent() time.Duration {
	used, err := spent()
	if err != nil {
		panic(err)
	}
	return used
}

// Lays out a template and a project beside each other, the project's config naming the template and one domain pattern.
func Projects(t testing.TB, template, project map[string]string) string {
	t.Helper()
	parent := t.TempDir()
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
	write(t, filepath.Join(parent, "blueprint"), template)
	project[".parity/_shared.toml"] = `version = 1
include = ["**"]
secrets = [".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"]
`
	project[".parity/blueprint.toml"] = `reference = "../blueprint"
exclude = [".parity/**"]
swaps = [{ from = "blueprint", to = "starkeep" }]

[[patterns]]
name = "domain"
from = "domains/notes"
to = "domains/{name}"
swaps = [{ from = "notes", to = "{names}" }, { from = "Notes", to = "{Names}" }, { from = "note", to = "{name}" }]
paths = [{ from = "notes", to = "{name}" }]
`
	write(t, filepath.Join(parent, "starkeep"), project)
	return filepath.Join(parent, "starkeep")
}

const NoteRouter = "import note\nimport b\nimport c\n\nfunc listNotes() {\n  items := all()\n  return items\n}\n"

// The template's note router as one instance would hold it whole, its names swapped in.
func NoteRouterFor(name, plural string) string {
	return "import " + name + "\nimport b\nimport c\n\nfunc list" + plural + "() {\n  items := all()\n  return items\n}\n"
}
