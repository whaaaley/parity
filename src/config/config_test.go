package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/testtree"
)

const validSection = `reference = "../blueprint"
swaps = [{ from = "blueprint", to = "starkeep" }]
include = ["**"]
secrets = []
exclude = ["packages/**"]

[[patterns]]
name = "domain"
from = "services/api/src/domains/notes"
to = "services/api/src/domains/{name}"
swaps = [{ from = "notes", to = "{names}" }]
plurals = { category = "categories" }
instances = ["billing"]
exclude = ["services/api/src/domains/legacy"]
files = { "edges/{name}.db.ts" = "{name}.db.ts" }
`

// Parses one comparison's file, named blueprint, with nothing shared.
func parseOne(body string) (Config, error) {
	return parseComparison("blueprint", []byte(body), shared{})
}

func TestParseConfig(t *testing.T) {
	t.Run("reads a comparison, patterns included", func(t *testing.T) {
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
		{"refuses a glob whose segment ends in its escape", `reference = "../b"
include = ['src\/main.go']
secrets = []`},
		{"refuses a glob whose bracket spans a slash", `reference = "../b"
include = ["src[a/b]c"]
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

func TestLoadConfigs(t *testing.T) {
	const common = "version = 1\ninclude = [\"**\"]\nsecrets = [\".env\", \"!*.example\"]\n"
	load := func(t *testing.T, files map[string]string) (map[string]Config, error) {
		t.Helper()
		placed := map[string]string{"a.ts": "1\n"}
		for name, content := range files {
			placed[".parity/"+name] = content
		}
		return LoadConfigs(testtree.With(t, placed))
	}

	t.Run("names each comparison by its file and starts it from the shared include and secrets", func(t *testing.T) {
		configs, err := load(t, map[string]string{
			"_shared.toml":         common,
			"blueprint.toml":       "reference = \"../blueprint\"\n",
			"crush.toml":           "reference = \"../crush\"\ninclude = [\".github/**\"]\nsecrets = [\"*.key\"]\n",
			"retired.answers.toml": "",
			"notes.md":             "x\n",
		})

		if err != nil || len(configs) != 2 {
			t.Fatalf("got %+v, %v", configs, err)
		}
		if got := configs["blueprint"]; got.Reference != "../blueprint" || !slices.Equal(got.Include, []string{"**"}) || !slices.Equal(got.Secrets, []string{".env", "!*.example"}) {
			t.Errorf("a comparison setting neither takes both shared lists, got %+v", got)
		}
		if got := configs["crush"]; !slices.Equal(got.Include, []string{".github/**"}) || !slices.Equal(got.Secrets, []string{".env", "!*.example", "*.key"}) {
			t.Errorf("its own include replaces the shared one and its own secrets add to it, got %+v", got)
		}
	})

	t.Run("reports a missing shared file", func(t *testing.T) {
		_, err := load(t, map[string]string{"crush.toml": "reference = \"../c\"\n"})

		if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), ".parity/_shared.toml: ") {
			t.Fatalf("got %v", err)
		}
	})

	const comparison = "reference = \"../c\"\n"
	refusals := []struct {
		name  string
		files map[string]string
		fault string
	}{
		{"a folder naming no comparison", map[string]string{"_shared.toml": common}, ".parity names no comparison"},
		{"a shared file with no version", map[string]string{"_shared.toml": "secrets = []\n", "crush.toml": comparison}, ".parity/_shared.toml needs version = 1"},
		{"another version", map[string]string{"_shared.toml": "version = 2\n", "crush.toml": comparison}, ".parity/_shared.toml needs version = 1"},
		{"a version that is text", map[string]string{"_shared.toml": "version = \"1\"\n", "crush.toml": comparison}, ".parity/_shared.toml: version should be a whole number, not text"},
		{"a shared key only a comparison holds", map[string]string{"_shared.toml": common + comparison, "crush.toml": comparison}, ".parity/_shared.toml holds the key \"reference\""},
		{"a malformed shared glob", map[string]string{"_shared.toml": "version = 1\ninclude = [\"a/[b\"]\nsecrets = []\n", "crush.toml": comparison}, ".parity/_shared.toml: "},
		{"a malformed shared secret", map[string]string{"_shared.toml": "version = 1\nsecrets = [\"!.env[1\"]\n", "crush.toml": comparison}, ".parity/_shared.toml: "},
		{"a shared file that is not TOML", map[string]string{"_shared.toml": "parity", "crush.toml": comparison}, ".parity/_shared.toml is not TOML"},
		{"a version in a comparison", map[string]string{"_shared.toml": common, "crush.toml": "version = 1\n" + comparison}, ".parity/crush.toml holds the key \"version\""},
		{"a comparison keeping a file from the secrets", map[string]string{"_shared.toml": common, "crush.toml": comparison + "secrets = [\"!.env\"]\n"}, ".parity/crush.toml: the secrets entry \"!.env\" keeps a file"},
		{"a comparison keeping a file after a line break", map[string]string{"_shared.toml": common, "crush.toml": comparison + "secrets = [\"a\\n!.env\"]\n"}, ".parity/crush.toml: the secrets entry \"a\\n!.env\" holds a line break"},
		{"a shared secret holding a carriage return", map[string]string{"_shared.toml": "version = 1\nsecrets = [\"a\\r\"]\n", "crush.toml": comparison}, ".parity/_shared.toml: the secrets entry \"a\\r\" holds a line break"},
		{"a second spelling of the shared secrets", map[string]string{"_shared.toml": "version = 1\nSecrets = [\".env\"]\nsecrets = []\n", "crush.toml": comparison}, ".parity/_shared.toml holds the key \"Secrets\""},
		{"a second spelling of a comparison's secrets", map[string]string{"_shared.toml": common, "crush.toml": comparison + "SECRETS = [\"*.key\"]\nsecrets = []\n"}, ".parity/crush.toml holds the key \"SECRETS\""},
		{"a capital key inside a pattern", map[string]string{"_shared.toml": common, "crush.toml": comparison + "[[patterns]]\nName = \"p\"\n"}, ".parity/crush.toml holds the key \"Name\""},
		{"a capital key inside an inline pattern's swap", map[string]string{"_shared.toml": common, "crush.toml": comparison + "patterns = [{ name = \"p\", swaps = [{ From = \"a\", to = \"b\" }] }]\n"}, ".parity/crush.toml holds the key \"From\""},
		{"a comparison with no reference", map[string]string{"_shared.toml": common, "crush.toml": "exclude = []\n"}, ".parity/crush.toml: it names no reference"},
		{"an include emptied by a comparison", map[string]string{"_shared.toml": common, "crush.toml": comparison + "include = []\n"}, ".parity/crush.toml: it includes no paths"},
		{"secrets nobody names", map[string]string{"_shared.toml": "version = 1\ninclude = [\"**\"]\n", "crush.toml": comparison}, ".parity/crush.toml: it names no secrets"},
		{"a comparison named with capitals", map[string]string{"_shared.toml": common, "Crush.toml": comparison}, ".parity/Crush.toml: "},
		{"answers named with a space", map[string]string{"_shared.toml": common, "crush.toml": comparison, "my crush.answers.toml": ""}, ".parity/my crush.answers.toml: "},
	}
	for _, refusal := range refusals {
		t.Run("refuses "+refusal.name+", naming the file", func(t *testing.T) {
			_, err := load(t, refusal.files)

			if err == nil || !strings.HasPrefix(err.Error(), refusal.fault) {
				t.Fatalf("got %v, want %q", err, refusal.fault)
			}
		})
	}
}

func TestAnsweredNamesEveryAnswersFile(t *testing.T) {
	root := testtree.With(t, map[string]string{".parity/b.answers.toml": "", ".parity/a.answers.toml": "", ".parity/a.toml": "", ".parity/.a.answers.toml.tmp": ""})

	if got, err := Answered(root); err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestAnsweredRefusesAMissingFolder(t *testing.T) {
	if got, err := Answered(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a project with no .parity folder gave %v, %v", got, err)
	}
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

func TestValidSwapsRefusesASwapAnEarlierOneAlwaysWinsOver(t *testing.T) {
	for swaps, fault := range map[[2]names.Swap]string{
		{{From: "note", To: "memo"}, {From: "note", To: "card"}}:         `the swaps from "note" to "memo" and to "card" share a from`,
		{{From: "Note", To: "Memo"}, {From: "NoteList", To: "Catalog"}}:  `the swap from "NoteList" to "Catalog" never applies, since the swap from "Note" to "Memo"`,
		{{From: "note", To: "memo"}, {From: "note-list", To: "catalog"}}: `the swap from "note-list" to "catalog" never applies, since the swap from "note" to "memo"`,
	} {
		if err := validSwaps(swaps[:]); err == nil || !strings.HasPrefix(err.Error(), fault) {
			t.Errorf("%v holds a swap the one before it always wins over, got %v", swaps, err)
		}
	}
	for _, swaps := range [][]names.Swap{
		{{From: "NoteList", To: "Catalog"}, {From: "Note", To: "Memo"}},
		{{From: "note", To: "memo"}, {From: "notes", To: "memos"}},
		{{From: "note", To: "memo"}, {From: "Note", To: "Memo"}},
	} {
		if err := validSwaps(swaps); err != nil {
			t.Errorf("%v applies every swap somewhere, got %v", swaps, err)
		}
	}
}

func TestValidPatternRefusesAFilesEntryNoPathCanBe(t *testing.T) {
	for _, bad := range []string{"./a.ts", "/a.ts", "x/", "a/../b.ts"} {
		for _, entry := range [][2]string{{bad, "a.ts"}, {"a.ts", bad}} {
			err := validPattern(Pattern{Name: "p", From: "domains/notes", To: "src/{name}", Files: map[string]string{entry[0]: entry[1]}})
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's files entry %q = %q ", entry[0], entry[1])) {
				t.Errorf("%q = %q names a path no clean path can be, got %v", entry[0], entry[1], err)
			}
		}
	}
}

func TestValidPatternRefusesAPluralsKeyNoFolderHas(t *testing.T) {
	for _, key := range []string{"a/b", "", ".", ".."} {
		err := validPattern(Pattern{Name: "p", From: "domains/notes", To: "src/{name}", Plurals: map[string]string{key: "items"}})
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's plurals key %q is not the name of one folder", key)) {
			t.Errorf("%q names no folder, got %v", key, err)
		}
	}
}

func TestValidPatternRefusesANameWithNoLetterOrDigit(t *testing.T) {
	for _, name := range []string{"_", "-", "__"} {
		err := validPattern(Pattern{Name: "p", From: "domains/notes", To: "src/{name}", Instances: []string{name}})
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's instances entry %q has no ASCII letter or digit", name)) {
			t.Errorf("the instances entry %q names no instance, got %v", name, err)
		}
		err = validPattern(Pattern{Name: "p", From: "domains/notes", To: "src/{name}", Plurals: map[string]string{name: "items"}})
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's plurals key %q has no ASCII letter or digit", name)) {
			t.Errorf("the plurals key %q names no instance, got %v", name, err)
		}
	}
}

func TestValidPatternChecksAFilesEntryOnceFilled(t *testing.T) {
	pattern := func(owner, plural, key, value string) Pattern {
		return Pattern{Name: "p", From: "domains/notes", To: "src/{name}", Instances: []string{"tasks"}, Plurals: map[string]string{owner: plural}, Files: map[string]string{key: value}}
	}
	for _, c := range [][4]string{
		{"notes", "a//b", "{names}.ts", "x.ts"},
		{"notes", "a/_/b", "{names}.ts", "x.ts"},
		{"tasks", "a//b", "x.ts", "{names}.ts"},
		{"tasks", "a/_/b", "x.ts", "{names}.ts"},
	} {
		err := validPattern(pattern(c[0], c[1], c[2], c[3]))
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's files entry %q = %q names", c[2], c[3])) || !strings.Contains(err.Error(), `"a//b.ts"`) {
			t.Errorf("with %s's plural %q, %q = %q fills to a path no clean path can be, got %v", c[0], c[1], c[2], c[3], err)
		}
	}
	for _, c := range [][4]string{
		{"tasks", "a//b", "{names}.ts", "x.ts"},
		{"notes", "a//b", "x.ts", "{names}.ts"},
		{"notes", "a/", "{names}file.ts", "x.ts"},
		{"tasks", "a/b", "x.ts", "{names}.ts"},
	} {
		if err := validPattern(pattern(c[0], c[1], c[2], c[3])); err != nil {
			t.Errorf("with %s's plural %q, %q = %q fills to clean paths, got %v", c[0], c[1], c[2], c[3], err)
		}
	}
}

func TestValidPatternRefusesAFromNoPathLiesIn(t *testing.T) {
	for _, from := range []string{"./notes", "notes/", "/notes", "a//notes", "a/../notes"} {
		err := validPattern(Pattern{Name: "p", From: from, To: "src/{name}"})
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's from %q can match nothing", from)) {
			t.Errorf("%q is a folder no clean path lies in, got %v", from, err)
		}
	}
}

func TestValidPatternRefusesAMissingFromAndABadSwap(t *testing.T) {
	if err := validPattern(Pattern{Name: "p", To: "src/{name}"}); err == nil || err.Error() != "the pattern p has no from" {
		t.Errorf("a pattern with no from is refused by name, got %v", err)
	}
	empty := []names.Swap{{From: "notes", To: ""}}
	for _, pattern := range []Pattern{{Swaps: empty}, {Paths: empty}} {
		pattern.Name, pattern.From, pattern.To = "p", "a/notes", "src/{name}"
		if err := validPattern(pattern); err == nil || !strings.Contains(err.Error(), "has an empty side") {
			t.Errorf("a pattern's swaps and paths are checked as a comparison's are, got %v for %+v", err, pattern)
		}
	}
}

func TestValidPatternReadsTheFirstNameAsItsSegment(t *testing.T) {
	for _, to := range []string{"src/pre{name}/{name}", "src/{name}x/{name}"} {
		if validPattern(Pattern{Name: "p", From: "a/x", To: to}) == nil {
			t.Errorf("%q holds {name} in a segment before its named one, where its parent and folders would be read, so it is refused", to)
		}
	}
	if err := validPattern(Pattern{Name: "p", From: "a/x", To: "src/{name}/x{name}"}); err != nil {
		t.Errorf("a {name} after the named segment is literal text, got %v", err)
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
secrets = [".env[1"]`); err == nil {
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

func TestNamesAPersonChoosesKeepTheirCase(t *testing.T) {
	pattern := "patterns = [{ name = \"p\", from = \"d/notes\", to = \"d/{name}\", plurals = { Category = \"Categories\" }, files = { \"Edges/A.ts\" = \"B.ts\" } }]\n"

	config, err := parseOne("reference = \"../t\"\ninclude = [\"**\"]\nsecrets = []\n" + pattern)

	if err != nil || config.Patterns[0].Plurals["Category"] != "Categories" || config.Patterns[0].Files["Edges/A.ts"] != "B.ts" {
		t.Fatalf("got %+v, %v", config, err)
	}
}

func TestRefusesAPathNoFileCanHave(t *testing.T) {
	const pattern = "patterns = [{ name = \"p\", from = \"d/notes\", "
	keys := map[string]struct{ text, fault string }{
		"include":           {"include = [%q]\n", "the include entry %q can match nothing"},
		"exclude":           {"include = [\"**\"]\nexclude = [%q]\n", "the exclude entry %q can match nothing"},
		"a pattern exclude": {"include = [\"**\"]\n" + pattern + "to = \"d/{name}\", exclude = [%q] }]\n", "the pattern p's exclude entry %q can match nothing"},
		"a pattern's to":    {"include = [\"**\"]\n" + pattern + "to = %q }]\n", "the pattern p's to %q can match nothing"},
	}
	for name, key := range keys {
		for _, entry := range []string{"", "./d/{name}", "/d/{name}", "d/{name}/", "../{name}", "d/../{name}", "d/./{name}", "d//{name}"} {
			if entry == "" && name == "a pattern's to" {
				continue
			}
			_, err := parseOne("reference = \"../t\"\nsecrets = []\n" + fmt.Sprintf(key.text, entry))

			if err == nil || !strings.HasPrefix(err.Error(), ".parity/blueprint.toml: "+fmt.Sprintf(key.fault, entry)) {
				t.Errorf("%s %q gives %v", name, entry, err)
			}
		}
	}
	for _, entry := range []string{"", ".", "..", "../x", "a/b", "x/"} {
		_, err := parseOne("reference = \"../t\"\nsecrets = []\ninclude = [\"**\"]\n" + pattern + fmt.Sprintf("to = \"d/{name}\", instances = [%q] }]\n", entry))

		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the pattern p's instances entry %q is not the name of one folder", entry)) {
			t.Errorf("instances %q gives %v", entry, err)
		}
	}
}

func TestTheSharedIncludeRefusesAPathNoFileCanHave(t *testing.T) {
	_, err := parseShared([]byte("version = 1\ninclude = [\"./a\"]\nsecrets = []\n"))

	if err == nil || !strings.HasPrefix(err.Error(), ".parity/_shared.toml: the include entry \"./a\" can match nothing") {
		t.Fatalf("got %v", err)
	}
}

func TestTakesEveryGlobAPathCouldMatch(t *testing.T) {
	_, err := parseOne("reference = \"../t\"\nsecrets = []\ninclude = [\"**\", \"**/*.ts\", \".github/**\", \"..a/b..\", \"app/[id]/*\", \" \", \"gone/**\"]\n")

	if err != nil {
		t.Fatal(err)
	}
}

func TestParseSharedRefusesASecretHoldingANulByte(t *testing.T) {
	_, err := parseShared([]byte("version = 1\ninclude = [\"**\"]\nsecrets = [\".env\", \"!.env\\u0000x\"]\n"))
	if err == nil || !strings.Contains(err.Error(), "NUL byte") {
		t.Fatalf("a secret holding a NUL byte would end there and re-include .env, so it is refused, got %v", err)
	}
}

func TestParseSharedChecksASecretAsItIsRead(t *testing.T) {
	_, err := parseShared([]byte("version = 1\ninclude = [\"**\"]\nsecrets = [\"private\\\\/ \"]\n"))
	if err == nil || !strings.Contains(err.Error(), "lone backslash") {
		t.Fatalf("private\\/ loses its space and slash and leaves a lone backslash, so it is refused, got %v", err)
	}
}
