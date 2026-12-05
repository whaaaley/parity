package check

import (
	"reflect"
	"testing"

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
		narrowed := Narrow(differences, comparisonConfig, []string{"services"}, nil)

		if len(narrowed.Hunks) != 1 || len(narrowed.Hunks["services/api/env.ts"]) != 1 || len(narrowed.OneSided) != 1 || len(narrowed.Lacking) != 0 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps a pattern whose instances lie under a path", func(t *testing.T) {
		narrowed := Narrow(differences, comparisonConfig, []string{"domains/tag"}, nil)

		if len(narrowed.Hunks) != 0 || len(narrowed.Lacking["domain"]) != 1 {
			t.Fatalf("got %+v", narrowed)
		}
	})

	t.Run("keeps everything with no path", func(t *testing.T) {
		if narrowed := Narrow(differences, comparisonConfig, nil, nil); !reflect.DeepEqual(narrowed, differences) {
			t.Fatalf("got %+v", narrowed)
		}
	})
}

func TestNarrowToTemplateExample(t *testing.T) {
	comparisonConfig := config.Config{Patterns: []config.Pattern{config.Pattern{Name: "domain", From: "domains/notes", To: "domains/{name}", Swaps: []names.Swap{{From: "notes", To: "{names}"}, {From: "note", To: "{name}"}}}}}
	differences := Differences{Lacking: map[string]map[string][]diff.Lacking{"domain": {"note.router.ts": {{Instance: "tag"}}}}}

	if narrowed := Narrow(differences, comparisonConfig, []string{"domains/notes"}, nil); len(narrowed.Lacking["domain"]) != 1 {
		t.Fatalf("a path naming the template example keeps its pattern, got %+v", narrowed)
	}
}
