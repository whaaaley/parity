package parity

import (
	"reflect"
	"testing"
)

var domainPattern = Pattern{
	Name:  "domain",
	From:  "domains/notes",
	To:    "domains/{name}",
	Swaps: []Swap{{From: "notes", To: "{names}"}, {From: "note", To: "{name}"}},
}

func TestInstancesOf(t *testing.T) {
	reference := []string{"domains/notes/note.router.ts", "domains/account/account.router.ts"}

	t.Run("finds each project folder under the pattern's parent, sorted, each with its swaps", func(t *testing.T) {
		project := []string{"domains/tag/tag.router.ts", "domains/bookmark/bookmark.router.ts"}

		instances, err := instancesOf(domainPattern, reference, project)

		if err != nil || len(instances) != 2 || instances[0].Name != "bookmark" || instances[1].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
		if instances[0].Folder != "domains/bookmark" || instances[0].Swaps[1] != (Swap{From: "note", To: "bookmark"}) {
			t.Fatalf("got %+v", instances[0])
		}
	})

	t.Run("leaves out a folder the template also has by name, which pairs by path", func(t *testing.T) {
		project := []string{"domains/account/account.router.ts", "domains/tag/tag.router.ts"}

		instances, err := instancesOf(domainPattern, reference, project)

		if err != nil || len(instances) != 1 || instances[0].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})

	t.Run("leaves out a folder the pattern's exclude names", func(t *testing.T) {
		pattern := domainPattern
		pattern.Exclude = []string{"domains/legacy"}

		instances, err := instancesOf(pattern, reference, []string{"domains/legacy/a.ts", "domains/tag/tag.router.ts"})

		if err != nil || len(instances) != 1 || instances[0].Name != "tag" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})

	t.Run("adds a listed instance the project has no folder for yet", func(t *testing.T) {
		pattern := domainPattern
		pattern.Instances = []string{"billing"}

		instances, err := instancesOf(pattern, reference, nil)

		if err != nil || len(instances) != 1 || instances[0].Name != "billing" || instances[0].Folder != "domains/billing" {
			t.Fatalf("got %+v, %v", instances, err)
		}
	})
}

func TestPairLiteral(t *testing.T) {
	config := Config{Include: []string{"**"}, Swaps: []Swap{{From: "blueprint", To: "starkeep"}}, Patterns: []Pattern{domainPattern}}

	t.Run("pairs files outside every pattern by swapped path, sorted, one-sided ones included", func(t *testing.T) {
		reference := []string{"vite.config.ts", "blueprint.ts", "copier.yml", "domains/notes/note.router.ts"}
		project := []string{"vite.config.ts", "starkeep.ts", "deno.json", "domains/tag/tag.router.ts", "domains/tag/extra.ts"}

		pairs, err := pairLiteral(config, reference, project)

		want := []LiteralPair{
			{ProjectPath: "copier.yml", ReferencePath: "copier.yml", Side: referenceOnly},
			{ProjectPath: "deno.json", Side: projectOnly},
			{ProjectPath: "starkeep.ts", ReferencePath: "blueprint.ts", Side: bothSides},
			{ProjectPath: "vite.config.ts", ReferencePath: "vite.config.ts", Side: bothSides},
		}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("pairs a folder the template also has under a pattern's parent by path", func(t *testing.T) {
		reference := []string{"domains/notes/note.router.ts", "domains/account/account.router.ts"}
		project := []string{"domains/account/account.router.ts"}

		pairs, err := pairLiteral(config, reference, project)

		want := []LiteralPair{{ProjectPath: "domains/account/account.router.ts", ReferencePath: "domains/account/account.router.ts", Side: bothSides}}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("leaves out what exclude names and paths include does not name", func(t *testing.T) {
		narrow := Config{Include: []string{"src/**"}, Exclude: []string{"**/pnpm-lock.yaml"}}

		pairs, err := pairLiteral(narrow, []string{"src/a.ts", "README.md", "src/pnpm-lock.yaml"}, []string{"src/a.ts"})

		want := []LiteralPair{{ProjectPath: "src/a.ts", ReferencePath: "src/a.ts", Side: bothSides}}
		if err != nil || !reflect.DeepEqual(pairs, want) {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("refuses two reference files swapped onto one project path", func(t *testing.T) {
		merging := Config{Include: []string{"**"}, Swaps: []Swap{{From: "old", To: "name"}, {From: "older", To: "name"}}}

		if _, err := pairLiteral(merging, []string{"old.ts", "older.ts"}, nil); err == nil {
			t.Fatal("paired, want an error")
		}
	})
}

func TestPairPatterns(t *testing.T) {
	config := Config{Include: []string{"**"}, Patterns: []Pattern{domainPattern}}

	t.Run("pairs each template file with its counterpart in every instance, marking the ones an instance lacks", func(t *testing.T) {
		reference := []string{"domains/notes/note.router.ts", "domains/notes/note.schema.ts"}
		project := []string{"domains/tag/tag.router.ts"}

		pairs, err := pairPatterns(config, reference, project)

		want := []PatternPair{
			{Pattern: "domain", TemplatePath: "note.router.ts", Instance: pairs[0].Instance, ProjectPath: "domains/tag/tag.router.ts", Present: true},
			{Pattern: "domain", TemplatePath: "note.schema.ts", Instance: pairs[0].Instance, ProjectPath: "domains/tag/tag.schema.ts", Present: false},
		}
		if err != nil || !reflect.DeepEqual(pairs, want) || pairs[0].Instance.Name != "tag" {
			t.Fatalf("got %+v, %v", pairs, err)
		}
	})

	t.Run("refuses two patterns whose to can match one folder", func(t *testing.T) {
		overlapping := Config{Include: []string{"**"}, Patterns: []Pattern{domainPattern, {Name: "other", From: "domains/tags", To: "domains/{name}"}}}

		if _, err := pairPatterns(overlapping, []string{"domains/notes/a.ts", "domains/tags/a.ts"}, nil); err == nil {
			t.Fatal("paired, want an error")
		}
	})

	t.Run("refuses two template files landing on one instance path", func(t *testing.T) {
		pattern := domainPattern
		pattern.Paths = []Swap{{From: "notes", To: "{name}"}}
		pattern.Files = map[string]string{"edges/{name}.db.ts": "{name}.db.ts"}
		colliding := Config{Include: []string{"**"}, Patterns: []Pattern{pattern}}

		if _, err := pairPatterns(colliding, []string{"domains/notes/edges/notes.db.ts", "domains/notes/notes.db.ts"}, []string{"domains/tag/tag.db.ts"}); err == nil {
			t.Fatal("paired, want an error")
		}
	})
}

func TestInstancesOfListsEachOnce(t *testing.T) {
	pattern := domainPattern
	pattern.Instances = []string{"tag"}

	instances, err := instancesOf(pattern, nil, []string{"domains/tag/tag.router.ts"})

	if err != nil || len(instances) != 1 {
		t.Fatalf("an instance both listed and present appears once, got %+v, %v", instances, err)
	}
}

func TestPairPatternsSwapsOrder(t *testing.T) {
	pattern := domainPattern
	pattern.Paths = []Swap{{From: "notes", To: "{name}"}}
	config := Config{Include: []string{"**"}, Swaps: []Swap{{From: "blueprint", To: "starkeep"}}, Patterns: []Pattern{pattern}}

	pairs, err := pairPatterns(config, []string{"domains/notes/notes.router.ts"}, []string{"domains/tag/tag.router.ts"})

	if err != nil || len(pairs) != 1 || !pairs[0].Present {
		t.Fatalf("got %+v, %v", pairs, err)
	}
	swaps := pairs[0].Instance.Swaps
	if swaps[0] != (Swap{From: "notes", To: "tags"}) || swaps[len(swaps)-1] != (Swap{From: "blueprint", To: "starkeep"}) {
		t.Fatalf("the pattern's swaps come before the global ones, got %+v", swaps)
	}
}

func TestPairPatternsRefusesNestedParents(t *testing.T) {
	outer := Pattern{Name: "outer", From: "a/example", To: "a/{name}"}
	inner := Pattern{Name: "inner", From: "a/x/example", To: "a/x/{name}"}

	if _, err := pairPatterns(Config{Include: []string{"**"}, Patterns: []Pattern{outer, inner}}, nil, nil); err == nil {
		t.Fatal("a/{name} and a/x/{name} can both match a/x/y, so the pair is refused")
	}
}

func TestPairLiteralPairsAFolderNamedLikeTheExample(t *testing.T) {
	files := []string{"domains/notes/note.router.ts"}
	config := Config{Include: []string{"**"}, Patterns: []Pattern{domainPattern}}

	pairs, err := pairLiteral(config, files, files)

	if err != nil || len(pairs) != 1 || pairs[0].Side != bothSides {
		t.Fatalf("a project folder the template also has pairs by path, got %+v, %v", pairs, err)
	}
}

func TestInstancesOfRefusesANameWithNoLetters(t *testing.T) {
	if _, err := instancesOf(domainPattern, nil, []string{"domains/_/x.ts"}); err == nil {
		t.Fatal("a folder named _ gives no name forms, so it is refused")
	}
}

func TestPairPatternsExcludesBySwappedPath(t *testing.T) {
	config := Config{Include: []string{"**"}, Exclude: []string{"**/tag.router.ts"}, Patterns: []Pattern{domainPattern}}

	pairs, err := pairPatterns(config, []string{"domains/notes/note.router.ts"}, []string{"domains/tag/x.ts"})

	if err != nil || len(pairs) != 0 {
		t.Fatalf("exclude matches the project's path in a pattern as for a literal file, got %+v, %v", pairs, err)
	}
}

func TestPairLiteralLeavesOutAPatternsExcludedFolder(t *testing.T) {
	pattern := domainPattern
	pattern.Exclude = []string{"domains/shared"}
	config := Config{Include: []string{"**"}, Patterns: []Pattern{pattern}}

	pairs, err := pairLiteral(config, []string{"domains/notes/note.router.ts"}, []string{"domains/shared/a.ts", "domains/tag/tag.router.ts"})

	if err != nil || len(pairs) != 0 {
		t.Fatalf("a folder the pattern excludes is out of the check, got %+v, %v", pairs, err)
	}
}
