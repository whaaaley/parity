package check

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/testtree"
)

// Builds a project's differences under a given config, the way loadWorkspace does from the config on disk.
func differencesOf(root string, comparisonConfig config.Config) (Differences, error) {
	reference, project, err := sidesIn(root, "blueprint", comparisonConfig)
	if err != nil {
		return Differences{}, err
	}
	return differencesBetween(withFolderInstances(comparisonConfig, reference, project), reference, project, "")
}

func mustConfig(t *testing.T, root string) config.Config {
	t.Helper()
	configs, err := config.LoadConfigs(root)
	if err != nil {
		t.Fatal(err)
	}
	return configs["blueprint"]
}

func TestDifferencesIn(t *testing.T) {
	t.Run("finds literal hunks, lacking blocks and one-sided files from disk", func(t *testing.T) {
		root := testtree.Projects(t,
			map[string]string{"vite.config.ts": "x = 1\n", "copier.yml": "a\n", "domains/notes/note.router.ts": testtree.NoteRouter},
			map[string]string{"vite.config.ts": "x = 2\n", "deno.json": "{}\n", "domains/tag/tag.router.ts": "import tag\nimport b\nimport c\n"},
		)
		configs, err := config.LoadConfigs(root)
		comparisonConfig := configs["blueprint"]
		if err != nil {
			t.Fatal(err)
		}

		differences, err := differencesOf(root, comparisonConfig)

		if err != nil || len(differences.Hunks["vite.config.ts"]) != 1 || len(differences.OneSided) != 2 || len(differences.Lacking["domain"]["note.router.ts"]) != 1 || len(differences.Instances["domain"]) != 1 {
			t.Fatalf("got %+v, %v", differences, err)
		}
	})

	t.Run("refuses a reference folder that does not exist", func(t *testing.T) {
		root := testtree.With(t, map[string]string{".parity/_shared.toml": "version = 1\nsecrets = []\n", ".parity/blueprint.toml": "reference = \"../missing\"\ninclude = [\"**\"]\n"})
		configs, err := config.LoadConfigs(root)
		comparisonConfig := configs["blueprint"]
		if err != nil {
			t.Fatal(err)
		}

		if _, err := differencesOf(root, comparisonConfig); err == nil {
			t.Fatal("compared, want an error")
		}
	})
}

func TestDifferencesInBinaryPatternFile(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/icon.png": "png\x00a"}, map[string]string{"domains/tag/icon.png": "png\x00b"})

	differences, err := differencesOf(root, mustConfig(t, root))

	lacking := differences.Lacking["domain"]["icon.png"]
	if err != nil || len(lacking) != 1 || len(lacking[0].Block.Lines) != 1 {
		t.Fatalf("a binary template file is one block, got %+v, %v", lacking, err)
	}
}

func TestDifferencesInRefusesAReferenceThatIsAFile(t *testing.T) {
	root := testtree.With(t, map[string]string{".parity/_shared.toml": "version = 1\nsecrets = []\n", ".parity/blueprint.toml": "reference = \".parity/_shared.toml\"\ninclude = [\"**\"]\n"})

	if _, err := differencesOf(root, mustConfig(t, root)); err == nil {
		t.Fatal("a reference that is a file holds no template, so it is refused")
	}
}

func TestDifferencesInRefusesAPatternWhoseFromIsMissing(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": "x\n"})

	if _, err := differencesOf(root, mustConfig(t, root)); err == nil {
		t.Fatal("a pattern whose from folder the template lacks compares nothing, so it is refused")
	}
}

func TestDifferencesInRefusesAnExampleTheConfigExcludes(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"a.ts": "1\n", "domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	config := mustConfig(t, root)
	config.Exclude = append(config.Exclude, "domains/**/*.router.ts")

	if _, err := differencesOf(root, config); err == nil {
		t.Fatal("an example whose every file is excluded compares nothing, so it is refused")
	}
}

func TestDifferencesInTakesAnIncludeNamingOnlyTheProject(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouterFor("tag", "Tags")})
	config := mustConfig(t, root)
	config.Include = []string{"domains/tag/**"}

	if _, err := differencesOf(root, config); err != nil {
		t.Fatalf("include matches the instance's paths, so the pattern compares, got %v", err)
	}
}

func TestDifferencesInComparesTheExecutableBitOfLiteralFiles(t *testing.T) {
	if !comparesModes {
		t.Skip("this system keeps no executable bit")
	}
	same := map[string]string{"run.sh": "x\n", "tool": "\x00", "both.sh": "x\n", "empty": ""}
	root := testtree.Projects(t, same, same)
	template := filepath.Join(config.ReferenceRootOf(root, mustConfig(t, root)))
	for _, name := range []string{filepath.Join(template, "run.sh"), filepath.Join(root, "tool"), filepath.Join(template, "both.sh"), filepath.Join(root, "both.sh"), filepath.Join(root, "empty")} {
		if err := os.Chmod(name, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]diff.Hunk{"run.sh": {diff.ModeHunk(true)}, "tool": {diff.ModeHunk(false)}, "empty": {diff.ModeHunk(false)}}
	if !reflect.DeepEqual(differences.Hunks, want) {
		t.Fatalf("got %+v, want %+v", differences.Hunks, want)
	}
}

func TestDifferencesInNeverComparesASymlinksBit(t *testing.T) {
	root := testtree.Projects(t, map[string]string{"link": "link:a"}, map[string]string{})
	template := config.ReferenceRootOf(root, mustConfig(t, root))
	if err := os.Chmod(filepath.Join(template, "link"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}

	differences, err := differencesOf(root, mustConfig(t, root))
	if err != nil {
		t.Fatal(err)
	}
	for _, hunk := range differences.Hunks["link"] {
		if hunk.Mode {
			t.Fatal("a symlink has no bit of its own to compare")
		}
	}
}

func TestFolderInstancesTestListedNamesAsASet(t *testing.T) {
	// Listed out of sorted order, each with a file, so dropping the listed test or the list's order shows.
	var listed, folders, files []string
	for i := range 40000 {
		name := fmt.Sprintf("f%05d", i*7919%40000)
		listed = append(listed, name)
		folders = append(folders, "src/"+name)
		files = append(files, "src/"+name+"/a.ts")
	}
	folders = append(folders, "src/zz")
	files = append(files, "src/zz/a.ts")
	slices.Sort(folders)
	slices.Sort(files)
	project := Tree{Folders: folders, Files: files}
	cfg := config.Config{Patterns: []config.Pattern{{Name: "p", From: "tpl/x", To: "src/{name}", Instances: slices.Clone(listed)}}}

	start := time.Now()
	got := withFolderInstances(cfg, Tree{}, project).Patterns[0].Instances
	elapsed := time.Since(start)
	if len(got) != 40001 || got[40000] != "zz" || !slices.Equal(got[:40000], listed) {
		t.Fatalf("got %d instances", len(got))
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("listing 40,000 instances over 40,000 folders took %v, as if each folder scanned every listed name", elapsed)
	}
}

func TestLoadWorkspaceRefusesWhatItCannotPair(t *testing.T) {
	router := map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter}
	for _, c := range []struct {
		template, project map[string]string
		want              string
	}{
		{router, map[string]string{"domains/_/_.router.ts": testtree.NoteRouter}, "no letters or digits"},
		{map[string]string{"blueprint.txt": "a\n", "starkeep.txt": "b\n"}, map[string]string{}, "both become"},
		{map[string]string{"domains/notes/note.router.ts": testtree.NoteRouter, "domains/notes/tag.router.ts": "x\n"}, map[string]string{"domains/tag/tag.router.ts": testtree.NoteRouter}, "both become"},
	} {
		root := testtree.Projects(t, c.template, c.project)
		configs, err := config.LoadConfigs(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LoadWorkspace(root, "blueprint", configs["blueprint"], ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%q: got %v, want %q", c.template, err, c.want)
		}
	}
}
