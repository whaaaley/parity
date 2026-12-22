package pairs

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/testtree"
)

var domainPattern = config.Pattern{
	Name:  "domain",
	From:  "domains/notes",
	To:    "domains/{name}",
	Swaps: []names.Swap{{From: "notes", To: "{names}"}, {From: "note", To: "{name}"}},
}

func TestInstancesOf(t *testing.T) {
	reference := []string{"domains/notes/note.router.ts", "domains/account/account.router.ts"}

	t.Run("finds each project folder under the pattern's parent, sorted, each with its swaps", func(t *testing.T) {
		project := []string{"domains/tag/tag.router.ts", "domains/bookmark/bookmark.router.ts"}

		instances, err := InstancesOf(domainPattern, reference, project)

		if err != nil || len(instances) != 2 || instances[0].Name != "bookmark" || instances[1].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
		if instances[0].Folder != "domains/bookmark" || instances[0].Swaps[1] != (names.Swap{From: "note", To: "bookmark"}) {
			t.Fatalf("got %+v", instances[0])
		}
	})

	t.Run("leaves out a folder the template also has by name, which pairs by path", func(t *testing.T) {
		project := []string{"domains/account/account.router.ts", "domains/tag/tag.router.ts"}

		instances, err := InstancesOf(domainPattern, reference, project)

		if err != nil || len(instances) != 1 || instances[0].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})

	t.Run("leaves out a folder the pattern's exclude names", func(t *testing.T) {
		pattern := domainPattern
		pattern.Exclude = []string{"domains/legacy"}

		instances, err := InstancesOf(pattern, reference, []string{"domains/legacy/a.ts", "domains/tag/tag.router.ts"})

		if err != nil || len(instances) != 1 || instances[0].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})

	t.Run("adds a listed instance the project has no folder for yet", func(t *testing.T) {
		pattern := domainPattern
		pattern.Instances = []string{"billing"}

		instances, err := InstancesOf(pattern, reference, nil)

		if err != nil || len(instances) != 1 || instances[0].Name != "billing" || instances[0].Folder != "domains/billing" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})
}

func TestPairLiteral(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "blueprint", To: "starkeep"}}, Patterns: []config.Pattern{domainPattern}}

	t.Run("pairs files outside every pattern by swapped path, sorted, one-sided ones included", func(t *testing.T) {
		reference := []string{"vite.config.ts", "blueprint.ts", "copier.yml", "domains/notes/note.router.ts"}
		project := []string{"vite.config.ts", "starkeep.ts", "deno.json", "domains/tag/tag.router.ts", "domains/tag/extra.ts"}

		pairs, err := PairLiteral(comparisonConfig, reference, project, nil)

		want := []LiteralPair{
			{ProjectPath: "copier.yml", ReferencePath: "copier.yml", Side: ReferenceOnly},
			{ProjectPath: "deno.json", Side: ProjectOnly},
			{ProjectPath: "starkeep.ts", ReferencePath: "blueprint.ts", Side: BothSides},
			{ProjectPath: "vite.config.ts", ReferencePath: "vite.config.ts", Side: BothSides},
		}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("pairs a folder the template also has under a pattern's parent by path", func(t *testing.T) {
		reference := []string{"domains/notes/note.router.ts", "domains/account/account.router.ts"}
		project := []string{"domains/account/account.router.ts"}

		pairs, err := PairLiteral(comparisonConfig, reference, project, nil)

		want := []LiteralPair{{ProjectPath: "domains/account/account.router.ts", ReferencePath: "domains/account/account.router.ts", Side: BothSides}}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("leaves out what exclude names and paths include does not name", func(t *testing.T) {
		narrow := config.Config{Include: []string{"src/**"}, Exclude: []string{"**/pnpm-lock.yaml"}}

		pairs, err := PairLiteral(narrow, []string{"src/a.ts", "README.md", "src/pnpm-lock.yaml"}, []string{"src/a.ts"}, nil)

		want := []LiteralPair{{ProjectPath: "src/a.ts", ReferencePath: "src/a.ts", Side: BothSides}}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("refuses two reference files swapped onto one project path", func(t *testing.T) {
		merging := config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "old", To: "name"}, {From: "older", To: "name"}}}

		if _, err := PairLiteral(merging, []string{"old.ts", "older.ts"}, nil, nil); err == nil {
			t.Fatal("paired, want an error")
		}
	})
}

func TestPairPatterns(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{domainPattern}}

	t.Run("pairs each template file with its counterpart in every instance, marking the ones an instance lacks", func(t *testing.T) {
		reference := []string{"domains/notes/note.router.ts", "domains/notes/note.schema.ts"}
		project := []string{"domains/tag/tag.router.ts"}

		pairs, err := PairPatterns(comparisonConfig, reference, project, nil)

		want := []PatternPair{
			{Pattern: "domain", TemplatePath: "note.router.ts", Instance: pairs[0].Instance, ProjectPath: "domains/tag/tag.router.ts", Present: true},
			{Pattern: "domain", TemplatePath: "note.schema.ts", Instance: pairs[0].Instance, ProjectPath: "domains/tag/tag.schema.ts", Present: false},
		}
		if err != nil || !reflect.DeepEqual(pairs, want) || pairs[0].Instance.Name != "tag" {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("refuses two patterns whose to can match one folder", func(t *testing.T) {
		overlapping := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{domainPattern, {Name: "other", From: "domains/tags", To: "domains/{name}"}}}

		if _, err := PairPatterns(overlapping, []string{"domains/notes/a.ts", "domains/tags/a.ts"}, nil, nil); err == nil {
			t.Fatal("paired, want an error")
		}
	})

	t.Run("refuses two template files landing on one instance path", func(t *testing.T) {
		pattern := domainPattern
		pattern.Paths = []names.Swap{{From: "notes", To: "{name}"}}
		pattern.Files = map[string]string{"edges/{name}.db.ts": "{name}.db.ts"}
		colliding := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{pattern}}

		if _, err := PairPatterns(colliding, []string{"domains/notes/edges/notes.db.ts", "domains/notes/notes.db.ts"}, []string{"domains/tag/tag.db.ts"}, nil); err == nil {
			t.Fatal("paired, want an error")
		}
	})
}

func TestInstancesOfListsEachOnce(t *testing.T) {
	pattern := domainPattern
	pattern.Instances = []string{"tag"}

	instances, err := InstancesOf(pattern, nil, []string{"domains/tag/tag.router.ts"})

	if err != nil || len(instances) != 1 {
		t.Fatalf("an instance both listed and present appears once, got %+v, %v", instances, err)
	}
}

func TestPairPatternsSwapsOrder(t *testing.T) {
	pattern := domainPattern
	pattern.Paths = []names.Swap{{From: "notes", To: "{name}"}}
	comparisonConfig := config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "blueprint", To: "starkeep"}}, Patterns: []config.Pattern{pattern}}

	pairs, err := PairPatterns(comparisonConfig, []string{"domains/notes/notes.router.ts"}, []string{"domains/tag/tag.router.ts"}, nil)

	if err != nil || len(pairs) != 1 || !pairs[0].Present {
		t.Fatalf("got %+v, %v", pairs, err)
	}
	swaps := pairs[0].Instance.Swaps
	if swaps[0] != (names.Swap{From: "notes", To: "tags"}) || swaps[len(swaps)-1] != (names.Swap{From: "blueprint", To: "starkeep"}) {
		t.Fatalf("the pattern's swaps come before the global ones, got %+v", swaps)
	}
}

func TestPairPatternsRefusesNestedParents(t *testing.T) {
	outer := config.Pattern{Name: "outer", From: "a/example", To: "a/{name}"}
	inner := config.Pattern{Name: "inner", From: "a/x/example", To: "a/x/{name}"}

	if _, err := PairPatterns(config.Config{Include: []string{"**"}, Patterns: []config.Pattern{outer, inner}}, nil, nil, nil); err == nil {
		t.Fatal("a/{name} and a/x/{name} can both match a/x/y, so the pair is refused")
	}
}

func TestPairLiteralPairsAFolderNamedLikeTheExample(t *testing.T) {
	files := []string{"domains/notes/note.router.ts"}
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{domainPattern}}

	pairs, err := PairLiteral(comparisonConfig, files, files, nil)

	if err != nil || len(pairs) != 1 || pairs[0].Side != BothSides {
		t.Fatalf("a project folder the template also has pairs by path, got %+v, %v", pairs, err)
	}
}

func TestPairLiteralLeavesAnInstanceFolderOutOfLiteralPairs(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{domainPattern}}
	found := map[string][]Instance{"domain": {{Name: "tag", Folder: "domains/tag"}}}

	pairs, err := PairLiteral(comparisonConfig, []string{"domains/notes/note.router.ts", "domains/tag/x.ts", "README.md"}, []string{"domains/tag/x.ts", "README.md"}, found)

	if err != nil || len(pairs) != 1 || pairs[0].ProjectPath != "README.md" {
		t.Fatalf("a template file under an instance folder is left out of literal pairing, not reported as only in the template, got %+v, %v", pairs, err)
	}
}

func TestPairLiteralKeepsTheExampleOnlyThroughAFileInsideIt(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{domainPattern}}

	pairs, err := PairLiteral(comparisonConfig, []string{"domains/notes/note.router.ts"}, []string{"domains/notesX/a.ts"}, nil)

	if err != nil || len(pairs) != 0 {
		t.Fatalf("a folder whose name only starts with the example's does not keep it, got %+v, %v", pairs, err)
	}
}

func TestInstancesOfRefusesANameWithNoLetters(t *testing.T) {
	if _, err := InstancesOf(domainPattern, nil, []string{"domains/_/x.ts"}); err == nil {
		t.Fatal("a folder named _ gives no name forms, so it is refused")
	}
	if _, err := InstancesOf(domainPattern, nil, []string{"domains/!!!/x.ts"}); err == nil {
		t.Fatal("a folder named only with punctuation has no letter or digit, so it is refused")
	}
	withDomain := config.Config{Patterns: []config.Pattern{domainPattern}}
	if _, err := PairLiteral(withDomain, nil, []string{"domains/_/x.ts"}, nil); err == nil {
		t.Fatal("PairLiteral finding the instances itself refuses a folder named _")
	}
	if _, err := PairPatterns(withDomain, nil, []string{"domains/_/x.ts"}, nil); err == nil {
		t.Fatal("PairPatterns finding the instances itself refuses a folder named _")
	}
}

func TestPairPatternsExcludesBySwappedPath(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Exclude: []string{"**/tag.router.ts"}, Patterns: []config.Pattern{domainPattern}}

	pairs, err := PairPatterns(comparisonConfig, []string{"domains/notes/note.router.ts"}, []string{"domains/tag/x.ts"}, nil)

	if err != nil || len(pairs) != 0 {
		t.Fatalf("exclude matches the project's path in a pattern as for a literal file, got %+v, %v", pairs, err)
	}
}

func TestPairLiteralLeavesOutAPatternsExcludedFolder(t *testing.T) {
	pattern := domainPattern
	pattern.Exclude = []string{"domains/shared"}
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{pattern}}

	pairs, err := PairLiteral(comparisonConfig, []string{"domains/notes/note.router.ts"}, []string{"domains/shared/a.ts", "domains/tag/tag.router.ts"}, nil)

	if err != nil || len(pairs) != 0 {
		t.Fatalf("a folder the pattern excludes is out of the check, got %+v, %v", pairs, err)
	}
}

func TestInstancePath(t *testing.T) {
	pattern := config.Pattern{From: "services/api/src/domains/notes", To: "services/api/src/domains/{name}", Files: map[string]string{"edges/{name}.db.ts": "{name}.db.ts"}}
	instance := Instance{Name: "bookmark", Folder: "services/api/src/domains/bookmark", Swaps: []names.Swap{{From: "notes", To: "bookmarks"}}, PathSwaps: []names.Swap{{From: "notes", To: "bookmark"}}}
	cases := []struct {
		name         string
		templatePath string
		want         string
	}{
		{"swaps a plural template file name to the instance's singular through the path swaps", "notes.router.ts", "services/api/src/domains/bookmark/bookmark.router.ts"},
		{"takes a path the files map names, its key naming the template example", "edges/notes.db.ts", "services/api/src/domains/bookmark/bookmark.db.ts"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := InstancePath(pattern, instance, c.templatePath); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPairingRefusesAProjectPathNoFileCanBe(t *testing.T) {
	swapped := config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "notes", To: "a//b"}}}
	if _, err := PairLiteral(swapped, []string{"notes.ts"}, nil, nil); err == nil || err.Error() != "the swaps make notes.ts into a//b.ts, which no file can be, so swap it elsewhere" {
		t.Errorf("a swap to a//b makes a path no file has, got %v", err)
	}
	found := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "src/{name}", Plurals: map[string]string{"tasks": "a//b"}, Files: map[string]string{"x.ts": "{names}.ts"}}}}
	if _, err := PairPatterns(found, []string{"domains/notes/x.ts"}, []string{"src/tasks/other.ts"}, nil); err == nil || err.Error() != "the pattern p makes x.ts into src/tasks/a//b.ts in tasks, which no file can be" {
		t.Errorf("a found instance's plural a//b makes a path no file has, got %v", err)
	}
	found.Patterns[0].Plurals["tasks"] = "jobs"
	if got, err := PairPatterns(found, []string{"domains/notes/x.ts"}, []string{"src/tasks/other.ts"}, nil); err != nil || len(got) != 1 || got[0].TemplatePath != "x.ts" || got[0].ProjectPath != "src/tasks/jobs.ts" || got[0].Instance.Name != "tasks" {
		t.Errorf("a found instance's plural jobs pairs x.ts with src/tasks/jobs.ts, got %+v, %v", got, err)
	}
	nested := config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "notes", To: "a/b"}}}
	if got, err := PairLiteral(nested, []string{"notes.ts"}, []string{"a/b.ts"}, nil); err != nil || !reflect.DeepEqual(got, []LiteralPair{{ProjectPath: "a/b.ts", ReferencePath: "notes.ts", Side: BothSides}}) {
		t.Errorf("a swap to the nested a/b pairs notes.ts with a/b.ts, got %+v, %v", got, err)
	}
}

func TestPairingReadsTheInstancesItIsGiven(t *testing.T) {
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "src/{name}"}}}
	reference, project := []string{"domains/notes/x.ts"}, []string{"src/stored/x.ts"}
	found := map[string][]Instance{"p": {{Name: "stored", Folder: "src/stored"}}}
	paired, err := PairPatterns(comparisonConfig, reference, nil, found)
	if err != nil || len(paired) != 1 || paired[0].ProjectPath != "src/stored/x.ts" {
		t.Errorf("PairPatterns should pair x.ts into the stored instance it was given, got %+v, %v", paired, err)
	}
	literal, err := PairLiteral(comparisonConfig, reference, project, map[string][]Instance{"p": nil})
	if err != nil || len(literal) != 1 || literal[0].ProjectPath != "src/stored/x.ts" || literal[0].Side != ProjectOnly {
		t.Errorf("given that p has no instances, PairLiteral should take src/stored/x.ts as a project-only file rather than find stored again, got %+v, %v", literal, err)
	}
	if paired, err := PairPatterns(comparisonConfig, reference, project, nil); err != nil || len(paired) != 1 {
		t.Errorf("given no instances, PairPatterns should find its own, got %+v, %v", paired, err)
	}
}

// The bytes one run allocates, averaged over ten.
func bytesPerRun(run func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 10 {
		run()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / 10
}

func TestPairLiteralReadsTheFileListsInPlace(t *testing.T) {
	var files []string
	for i := range 1000 {
		files = append(files, fmt.Sprintf("src/file%04d.go", i))
	}
	bare := config.Config{Include: []string{"**"}}
	patterned := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "domains/{name}"}}}
	found := map[string][]Instance{"p": nil}
	without := bytesPerRun(func() { PairLiteral(bare, files, files, found) })
	with := bytesPerRun(func() { PairLiteral(patterned, files, files, found) })
	if with > without+8192 {
		t.Errorf("a pattern with no exclude costs %d more bytes per pairing of 1000 files a side, as if both lists were copied", with-without)
	}
	patterned.Patterns[0].Exclude = []string{"domains/none"}
	excluding := bytesPerRun(func() { PairLiteral(patterned, files, files, found) })
	if excluding > without+8192 {
		t.Errorf("a pattern whose exclude matches nothing costs %d more bytes per pairing of 1000 files a side, as if both lists were copied", excluding-without)
	}
}

func TestPairLiteralTestsFoldersAsASet(t *testing.T) {
	var project []string
	for i := range 20000 {
		project = append(project, fmt.Sprintf("domains/shared/s%05d.ts", i), fmt.Sprintf("lib/l%05d.ts", i))
	}
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "domains/{name}", Exclude: []string{"domains/shared"}}}}
	start := testtree.Spent()
	paired, err := PairLiteral(comparisonConfig, []string{"domains/notes/a.ts"}, project, map[string][]Instance{"p": nil})
	if elapsed := testtree.Spent() - start; err != nil || len(paired) != 20000 || elapsed > 300*time.Millisecond {
		t.Errorf("pairing kept %d of the 20,000 lib files in %v, %v, as if the excluded folder were listed once per file", len(paired), elapsed, err)
	}

	var files []string
	var instances []Instance
	for i := range 20000 {
		folder := fmt.Sprintf("domains/f%05d", i)
		files = append(files, folder+"/a.ts")
		instances = append(instances, Instance{Name: fmt.Sprintf("f%05d", i), Folder: folder})
	}
	comparisonConfig.Patterns[0].Exclude = nil
	start = testtree.Spent()
	paired, err = PairLiteral(comparisonConfig, []string{"domains/notes/a.ts"}, files, map[string][]Instance{"p": instances})
	if elapsed := testtree.Spent() - start; err != nil || len(paired) != 0 || elapsed > 300*time.Millisecond {
		t.Errorf("pairing against 20,000 instance folders kept %d files in %v, %v, as if each file were tested against every folder", len(paired), elapsed, err)
	}
}
