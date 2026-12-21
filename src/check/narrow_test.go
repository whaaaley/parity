package check

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/pairs"
)

func TestNarrow(t *testing.T) {
	comparisonConfig := config.Config{Patterns: []config.Pattern{config.Pattern{Name: "domain", From: "domains/notes", To: "domains/{name}", Swaps: []names.Swap{{From: "notes", To: "{names}"}, {From: "note", To: "{name}"}}}}}
	differences := Differences{
		Hunks:     map[string][]diff.Hunk{"vite.config.ts": {{ID: "a"}}, "services/api/env.ts": {{ID: "b"}}},
		Lacking:   map[string]map[string][]diff.Lacking{"domain": {"note.router.ts": {{Instance: "tag"}}}},
		Instances: map[string][]pairs.Instance{"domain": {{Name: "tag", Folder: "domains/tag"}}},
		OneSided:  []pairs.LiteralPair{{ProjectPath: "services/api/extra.ts", Side: pairs.ProjectOnly}},
	}

	t.Run("keeps literal files under a path", func(t *testing.T) {
		narrowed := Narrow(differences, comparisonConfig, []string{"services"}, nil, nil)

		if len(narrowed.Hunks) != 1 || len(narrowed.Hunks["services/api/env.ts"]) != 1 || len(narrowed.OneSided) != 1 || len(narrowed.Lacking) != 0 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps a pattern whose instances lie under a path", func(t *testing.T) {
		narrowed := Narrow(differences, comparisonConfig, []string{"domains/tag"}, nil, nil)

		if len(narrowed.Hunks) != 0 || len(narrowed.Lacking["domain"]) != 1 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps everything with no path", func(t *testing.T) {
		if narrowed := Narrow(differences, comparisonConfig, nil, nil, nil); !reflect.DeepEqual(narrowed, differences) {
			t.Fatalf("got %+v", narrowed)
		}
	})
}

func TestNarrowToTemplateExample(t *testing.T) {
	comparisonConfig := config.Config{Patterns: []config.Pattern{config.Pattern{Name: "domain", From: "domains/notes", To: "domains/{name}", Swaps: []names.Swap{{From: "notes", To: "{names}"}, {From: "note", To: "{name}"}}}}}
	differences := Differences{Lacking: map[string]map[string][]diff.Lacking{"domain": {"note.router.ts": {{Instance: "tag"}}}}}

	if narrowed := Narrow(differences, comparisonConfig, []string{"domains/notes"}, nil, nil); len(narrowed.Lacking["domain"]) != 1 {
		t.Fatalf("a path naming the template example keeps its pattern, got %+v", narrowed)
	}
}

func TestWithinReadsBracketsAsAName(t *testing.T) {
	for _, c := range []struct {
		given, name string
		want        bool
	}{
		{"app/[id]/page.ts", "app/[id]/page.ts", true},
		{"app/[id]/page.ts", "app/i/page.ts", false},
		{"app/[id]", "app/[id]/page.ts", true},
		{"app/[id]/", "app/i/page.ts", false},
		{"app/*", "app/i", true},
	} {
		if got := within([]string{c.given}, c.name); got != c.want {
			t.Errorf("within(%q, %q) is %v, want %v", c.given, c.name, got, c.want)
		}
	}
}

func TestCheckCallsABracketedAnswerStaleOnceItsFileIsGone(t *testing.T) {
	recorded := answers.EmptyAnswers()
	recorded.Files["app/[id]/page.ts"] = map[string][]answers.Answer{answers.WholeFileID: {{Why: "r", Verdict: answers.VerdictAlign}}}
	report := Check(Differences{OneSided: []pairs.LiteralPair{{ProjectPath: "app/i/page.ts", Side: pairs.ProjectOnly}}}, recorded)
	if len(report.Stale) != 1 || len(report.Extra) != 1 {
		t.Fatalf("got %d stale and %d extra, want one of each", len(report.Stale), len(report.Extra))
	}
}

func TestHeldPathsReadsATemplateFileAsPairingDoes(t *testing.T) {
	work := Workspace{
		Config:    config.Config{Include: []string{"**"}, Swaps: []names.Swap{{From: "notes", To: "memo"}}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "src/{name}"}}},
		Reference: Tree{Files: []string{"domains/notes/x.ts"}},
		Project:   Tree{Files: []string{"src/tasks/x.ts"}},
	}
	held := func(given string) bool { return HeldPaths(work, []string{given}) == nil }
	if !held("domains/notes/x.ts") || held("domains/memo/x.ts") || held("nowhere/y.ts") {
		t.Error("a template file the project keeps no folder for should be held by its own path alone")
	}
	work.Project.Files = append(work.Project.Files, "domains/notes/other.ts")
	if !held("domains/memo/x.ts") {
		t.Error("a template folder the project keeps is paired by path, so its swapped path should be held")
	}
	work.Config.Exclude = []string{"domains/memo/x.ts"}
	if held("domains/memo/x.ts") {
		t.Error("an excluded swapped path should not be held")
	}
}

func TestHeldPathsHoldsWhatPairingMakes(t *testing.T) {
	excluded := Workspace{
		Config:    config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "domains/{name}", Exclude: []string{"domains/shared"}}}},
		Reference: Tree{Files: []string{"domains/notes/note.router.ts"}},
		Project:   Tree{Files: []string{"domains/shared/a.ts", "domains/tag/note.router.ts"}},
	}
	lacking := Workspace{
		Config:    config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "src/{name}"}}},
		Reference: Tree{Files: []string{"domains/notes/x.ts", "domains/notes/y.ts"}},
		Project:   Tree{Files: []string{"src/tasks/y.ts", "src/tasks/extra.ts"}},
	}
	alone := Workspace{Config: lacking.Config, Reference: Tree{Files: []string{"domains/notes/x.ts"}}}
	literal := Workspace{Config: config.Config{Include: []string{"**"}}, Reference: Tree{Files: []string{"lib/a.ts"}}}
	loaded := Workspace{Config: config.Config{Include: []string{"domains/**"}, Patterns: alone.Config.Patterns}, Reference: alone.Reference, Differences: Differences{Instances: map[string][]pairs.Instance{"p": {{Name: "stored", Folder: "src/stored"}}}}}
	listed := Workspace{Config: config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "src/{name}", Instances: []string{"billing"}}}}, Reference: Tree{Files: []string{"domains/notes/x.ts"}}}
	for _, test := range []struct {
		work  Workspace
		given string
		held  bool
	}{
		{excluded, "domains/shared/a.ts", false},
		{excluded, "domains/tag/note.router.ts", true},
		{lacking, "src/*/x.ts", true},
		{lacking, "src/*/extra.ts", true},
		{lacking, "domains/*/y.ts", true},
		{lacking, "src/*/z.ts", false},
		{alone, "domains/*/x.ts", true},
		{alone, "domains/notes/missing.ts", false},
		{literal, "lib/a.ts", true},
		{listed, "src/*", true},
		{listed, "src/billing/other.ts", true},
		{loaded, "src/stored", true},
	} {
		if held := HeldPaths(test.work, []string{test.given}) == nil; held != test.held {
			t.Errorf("%s: held %v, want %v", test.given, held, test.held)
		}
	}
}

func TestPerInstanceWorkSearchesSortedLists(t *testing.T) {
	var folders, files, referenceFolders []string
	var instances []pairs.Instance
	for i := range 20000 {
		folder := fmt.Sprintf("domains/f%05d", i)
		folders = append(folders, folder)
		files = append(files, folder+"/a.ts")
		referenceFolders = append(referenceFolders, fmt.Sprintf("lib/r%05d", i))
		instances = append(instances, pairs.Instance{Name: fmt.Sprintf("f%05d", i), Folder: folder})
	}
	referenceFolders = append([]string{"domains", "domains/notes"}, referenceFolders...)
	pattern := config.Pattern{Name: "p", From: "domains/notes", To: "domains/{name}"}
	comparisonConfig := config.Config{Include: []string{"**"}, Patterns: []config.Pattern{pattern}}

	start := time.Now()
	found := withFolderInstances(comparisonConfig, Tree{Files: []string{"domains/notes/a.ts"}, Folders: referenceFolders}, Tree{Files: files, Folders: folders})
	if elapsed := time.Since(start); len(found.Patterns[0].Instances) != 20000 || elapsed > 300*time.Millisecond {
		t.Errorf("found %d of 20,000 folder instances in %v, as if every list were scanned per folder", len(found.Patterns[0].Instances), elapsed)
	}

	start = time.Now()
	narrowed := Narrow(Differences{Instances: map[string][]pairs.Instance{"p": instances}}, comparisonConfig, []string{"README.md"}, nil, files)
	if elapsed := time.Since(start); len(narrowed.Instances) != 0 || elapsed > 300*time.Millisecond {
		t.Errorf("narrowing 20,000 instances to README.md kept %d patterns in %v, as if the project list were scanned per instance", len(narrowed.Instances), elapsed)
	}

	start = time.Now()
	narrowed = Narrow(Differences{Instances: map[string][]pairs.Instance{"p": instances}}, comparisonConfig, []string{"domains/*19999/*.ts"}, nil, files)
	if elapsed := time.Since(start); len(narrowed.Instances["p"]) != 20000 || elapsed > 300*time.Millisecond {
		t.Errorf("a glob matching only the last instance's file kept %d instances in %v, as if the project list were scanned per instance", len(narrowed.Instances["p"]), elapsed)
	}
}

func TestHoldsTestsFoldersAsASet(t *testing.T) {
	var files []string
	var instances []pairs.Instance
	for i := range 20000 {
		folder := fmt.Sprintf("domains/f%05d", i)
		files = append(files, folder+"/a.ts")
		instances = append(instances, pairs.Instance{Name: fmt.Sprintf("f%05d", i), Folder: folder})
	}
	work := Workspace{
		Config:      config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "domains/{name}"}}},
		Reference:   Tree{Files: []string{"domains/notes/b.ts"}},
		Project:     Tree{Files: files},
		Differences: Differences{Instances: map[string][]pairs.Instance{"p": instances}},
	}
	start := time.Now()
	err := HeldPaths(work, []string{"domains/f19999/a.ts"})
	if elapsed := time.Since(start); err != nil || elapsed > 500*time.Millisecond {
		t.Errorf("holding a file of the last of 20,000 instances took %v, %v, as if each file were tested against every folder", elapsed, err)
	}
}
