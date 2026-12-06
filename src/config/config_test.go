package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

const validSection = `{
  "tail-log": { "defaultService": "api" },
  "parity": {
    "reference": "../blueprint",
    "swaps": [{ "from": "blueprint", "to": "starkeep" }],
    "include": ["**"], "secrets": [],
    "exclude": ["packages/**"],
    "patterns": [{
      "name": "domain",
      "from": "services/api/src/domains/notes",
      "to": "services/api/src/domains/{name}",
      "swaps": [{ "from": "notes", "to": "{names}" }],
      "plurals": { "category": "categories" },
      "instances": ["billing"],
      "exclude": ["services/api/src/domains/legacy"],
      "files": { "edges/{name}.db.ts": "{name}.db.ts" }
    }]
  }
}`

// Parses a file whose parity section holds one comparison's settings, named blueprint, since each comparison is validated on its own.
func parseOne(data []byte) (Config, error) {
	var file map[string]json.RawMessage
	if err := json.Unmarshal(data, &file); err != nil || file["parity"] == nil {
		configs, err := parseConfigs(data)
		return configs["blueprint"], err
	}
	wrapped, err := json.Marshal(map[string]map[string]json.RawMessage{"parity": {"blueprint": file["parity"]}})
	if err != nil {
		return Config{}, err
	}
	configs, err := parseConfigs(wrapped)
	return configs["blueprint"], err
}

func TestParseConfig(t *testing.T) {
	t.Run("reads only the parity section, patterns included", func(t *testing.T) {
		config, err := parseOne([]byte(validSection))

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
		{"refuses a file with no parity section", `{ "tail-log": {} }`},
		{"refuses a section with no reference", `{ "parity": { "include": ["**"], "secrets": [] } }`},
		{"refuses a section with no include", `{ "parity": { "reference": "../b" } }`},
		{"refuses a key the section does not define", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "ignore": [] } }`},
		{"refuses a malformed glob", `{ "parity": { "reference": "../b", "include": ["a/[b"] } }`},
		{"refuses a swap with an empty side", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "swaps": [{ "from": "a", "to": "" }] } }`},
		{"refuses a pattern with no name", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "patterns": [{ "from": "a/x", "to": "a/{name}" }] } }`},
		{"refuses a pattern whose to has no name segment", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "patterns": [{ "name": "p", "from": "a/x", "to": "a/x" }] } }`},
		{"refuses a pattern whose to has two name segments", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "patterns": [{ "name": "p", "from": "a/x", "to": "{name}/{name}" }] } }`},
		{"refuses two patterns of one name", `{ "parity": { "reference": "../b", "include": ["**"], "secrets": [], "patterns": [{ "name": "p", "from": "a/x", "to": "a/{name}" }, { "name": "p", "from": "b/x", "to": "b/{name}" }] } }`},
		{"refuses a file that is not JSON", `parity`},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseOne([]byte(refusal.data)); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	t.Run("reads tools.config.json from the project root", func(t *testing.T) {
		root := testtree.With(t, map[string]string{configFile: `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["**"], "secrets": [] } } }`})

		configs, err := LoadConfigs(root)

		if err != nil || configs["blueprint"].Reference != "../blueprint" {
			t.Fatalf("got %+v, %v", configs, err)
		}
	})

	t.Run("refuses a project with no tools.config.json", func(t *testing.T) {
		if _, err := LoadConfigs(t.TempDir()); err == nil {
			t.Fatal("loaded, want an error")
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
	if _, err := parseOne([]byte(`{ "parity": { "reference": "../t", "include": ["**"] } }`)); err == nil {
		t.Fatal("a config naming no secrets could print one, so it is refused")
	}
	if _, err := parseOne([]byte(`{ "parity": { "reference": "../t", "include": ["**"], "secrets": [] } }`)); err != nil {
		t.Fatalf("an empty list states there are none, got %v", err)
	}
}

func TestParseConfigRefusesAMalformedSecret(t *testing.T) {
	if _, err := parseOne([]byte(`{ "parity": { "reference": "../t", "include": ["**"], "secrets": ["!.env[1"] } }`)); err == nil {
		t.Fatal("a malformed secret matches nothing and lets the file through, so it is refused")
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
		configs, err := parseConfigs([]byte(`{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["**"], "secrets": [] }, "crush": { "reference": "../crush", "include": [".github/**"], "secrets": [] } } }`))

		if err != nil || len(configs) != 2 || configs["crush"].Reference != "../crush" {
			t.Fatalf("got %+v, %v", configs, err)
		}
	})

	refusals := []struct {
		name string
		data string
	}{
		{"refuses a parity section naming no comparison", `{ "parity": {} }`},
		{"refuses a comparison name with capitals or spaces", `{ "parity": { "Blue print": { "reference": "../b", "include": ["**"], "secrets": [] } } }`},
		{"refuses a comparison that fails its own checks, naming it", `{ "parity": { "crush": { "include": ["**"], "secrets": [] } } }`},
	}
	for _, refusal := range refusals {
		t.Run(refusal.name, func(t *testing.T) {
			if _, err := parseConfigs([]byte(refusal.data)); err == nil {
				t.Fatal("parsed, want an error")
			}
		})
	}
}
