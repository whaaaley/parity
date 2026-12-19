package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

const validSection = `reference = "../blueprint"
swaps = [{ from = "blueprint", to = "starkeep" }]
include = ["**"]
secrets = []
exclude = ["packages/**"]

[[comparison.blueprint.patterns]]
name = "domain"
from = "services/api/src/domains/notes"
to = "services/api/src/domains/{name}"
swaps = [{ from = "notes", to = "{names}" }]
plurals = { category = "categories" }
instances = ["billing"]
exclude = ["services/api/src/domains/legacy"]
files = { "edges/{name}.db.ts" = "{name}.db.ts" }
`

// Parses one comparison's settings, named blueprint, since each comparison is validated on its own.
func parseOne(body string) (Config, error) {
	configs, err := parseConfigs([]byte("version = 1\n\n[comparison.blueprint]\n" + body))
	return configs["blueprint"], err
}

func TestParseConfig(t *testing.T) {
	t.Run("reads only the parity section, patterns included", func(t *testing.T) {
		config, err := parseOne(validSection)

		if err != nil {
			t.Fatal(err)
		}
		if config.Reference != "../blueprint" || len(config.Patterns) != 1 {
			t.Fatalf("got %+v", config)
		}
		pattern := config.Patterns[0]
		if pattern.Name != "domain" || pattern.Plurals["category"] != "categories" || pattern.Instances[0] != "billing" || pattern.Files["edges/{name}.db.ts"] != "{name}.db.ts" {
			t.Fatalf("got %+v", pattern)
		}
	})

	refusals := []struct {
		name string
		data string
	}{
		{"refuses a section with no reference", `include = ["**"]
secrets = []`},
		{"refuses a section with no include", `reference = "../b"`},
		{"refuses a key the section does not define", `reference = "../b"
include = ["**"]
secrets = []
ignore = []`},
		{"refuses a malformed glob", `reference = "../b"
include = ["a/[b"]
secrets = []`},
		{"refuses a swap with an empty side", `reference = "../b"
include = ["**"]
secrets = []
swaps = [{ from = "a", to = "" }]`},
		{"refuses a pattern with no name", `reference = "../b"
include = ["**"]
secrets = []
patterns = [{ from = "a/x", to = "a/{name}" }]`},
		{"refuses a pattern whose to has no name segment", `reference = "../b"
include = ["**"]
secrets = []
patterns = [{ name = "p", from = "a/x", to = "a/x" }]`},
		{"refuses a pattern whose to has two name segments", `reference = "../b"
include = ["**"]
secrets = []
patterns = [{ name = "p", from = "a/x", to = "{name}/{name}" }]`},
		{"refuses two patterns of one name", `reference = "../b"
include = ["**"]
secrets = []
patterns = [{ name = "p", from = "a/x", to = "a/{name}" }, { name = "p", from = "b/x", to = "b/{name}" }]`},
		{"refuses a file that is not TOML", `parity`},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseOne(refusal.data); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	t.Run("reads parity.toml from the project root", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"parity.toml": "version = 1\n\n[comparison.blueprint]\nreference = \"../blueprint\"\ninclude = [\"**\"]\nsecrets = []\n"})

		configs, err := LoadConfigs(root)

		if err != nil || configs["blueprint"].Reference != "../blueprint" {
			t.Fatalf("got %+v, %v", configs, err)
		}
	})

	t.Run("refuses a project with no parity.toml", func(t *testing.T) {
		_, err := LoadConfigs(t.TempDir())

		if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "parity.toml") {
			t.Fatalf("want parity.toml reported missing, got %v", err)
		}
	})
}

func TestReferenceRootOf(t *testing.T) {
	t.Run("resolves a relative reference against the project root", func(t *testing.T) {
		if got := ReferenceRootOf("/work/starkeep", Config{Reference: "../blueprint"}); got != "/work/blueprint" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("keeps an absolute reference as it is", func(t *testing.T) {
		absolute := filepath.Join(os.TempDir(), "blueprint")

		if got := ReferenceRootOf("/work/starkeep", Config{Reference: absolute}); got != absolute {
			t.Fatalf("got %q", got)
		}
	})
}

func TestValidPatternRefusesFilesNamingOneTemplateFileTwice(t *testing.T) {
	pattern := Pattern{Name: "domain", From: "domains/notes", To: "domains/{name}", Files: map[string]string{"{name}.ts": "a.ts", "notes.ts": "b.ts"}}

	if err := validPattern(pattern); err == nil {
		t.Fatal("two files keys naming notes.ts leave the pick to map order, so they are refused")
	}
}

func TestValidPatternRefusesARootPattern(t *testing.T) {
	if err := validPattern(Pattern{Name: "top", From: "notes", To: "{name}"}); err == nil {
		t.Fatal("a pattern at the root would make every top folder an instance, so it is refused")
	}
}

func TestParseConfigRequiresSecrets(t *testing.T) {
	if _, err := parseOne(`reference = "../t"
include = ["**"]`); err == nil {
		t.Fatal("a config naming no secrets could print one, so it is refused")
	}
	if _, err := parseOne(`reference = "../t"
include = ["**"]
secrets = []`); err != nil {
		t.Fatalf("an empty list states there are none, got %v", err)
	}
}

func TestParseConfigRefusesAMalformedSecret(t *testing.T) {
	if _, err := parseOne(`reference = "../t"
include = ["**"]
secrets = ["!.env[1"]`); err == nil {
		t.Fatal("a malformed secret matches nothing and lets the file through, so it is refused")
	}
	if _, err := parseOne(`reference = "../t"
include = ["**"]
secrets = [".env[[:nope:]]"]`); err == nil {
		t.Fatal("a secret naming no known class matches nothing, so it is refused")
	}
	if _, err := parseOne(`reference = "../t"
include = ["**"]
secrets = ["[![:digit:]].key"]`); err != nil {
		t.Fatalf("a secret takes the classes git reads, got %v", err)
	}
}

func TestValidPatternRefusesNamelessFromAndPlural(t *testing.T) {
	for _, pattern := range []Pattern{
		{Name: "p", From: "d/__", To: "d/{name}"},
		{Name: "p", From: "d/notes", To: "d/{name}", Plurals: map[string]string{"tag": ""}},
		{Name: "p", From: "d/!!!", To: "d/{name}"},
		{Name: "p", From: "d/notes", To: "d/{name}", Plurals: map[string]string{"tag": "!!!"}},
	} {
		if err := validPattern(pattern); err == nil {
			t.Fatalf("%+v has a name with no letters, so it is refused", pattern)
		}
	}
}

func TestParseConfigsReadsNamedComparisons(t *testing.T) {
	t.Run("reads each comparison under its name", func(t *testing.T) {
		configs, err := parseConfigs([]byte(`version = 1

[comparison.blueprint]
reference = "../blueprint"
include = ["**"]
secrets = []

[comparison.crush]
reference = "../crush"
include = [".github/**"]
secrets = []
`))

		if err != nil || len(configs) != 2 || configs["crush"].Reference != "../crush" {
			t.Fatalf("got %+v, %v", configs, err)
		}
	})

	refusals := []struct {
		name string
		data string
	}{
		{"refuses a file naming no comparison", "version = 1\n"},
		{"refuses a file with no version", "[comparison.crush]\nreference = \"../c\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses another version", "version = 2\n\n[comparison.crush]\nreference = \"../c\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses a dotted top-level key other than version and comparison", "version = 1\nparity.x = 1\n\n[comparison.crush]\nreference = \"../c\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses a top-level table other than comparison", "version = 1\n\n[parity.crush]\nreference = \"../c\"\n\n[comparison.crush]\nreference = \"../c\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses a top-level key other than version and comparison", "version = 1\nparity = 1\n\n[comparison.crush]\nreference = \"../c\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses a comparison name with capitals or spaces", "version = 1\n\n[comparison.\"Blue print\"]\nreference = \"../b\"\ninclude = [\"**\"]\nsecrets = []\n"},
		{"refuses a comparison that fails its own checks, naming it", "version = 1\n\n[comparison.crush]\ninclude = [\"**\"]\nsecrets = []\n"},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseConfigs([]byte(refusal.data)); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}
