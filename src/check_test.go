package parity

import (
	"reflect"
	"testing"
)

func TestCheck(t *testing.T) {
	kept := Hunk{ID: "aaaaaaaaaaaa", Template: []string{"a"}, Project: []string{"b"}}
	aligned := Hunk{ID: "bbbbbbbbbbbb", Template: []string{"c"}, Project: []string{"d"}}
	open := Hunk{ID: "cccccccccccc", Template: []string{"e"}, Project: []string{"f"}}
	block := Block{ID: "dddddddddddd"}
	other := Block{ID: "eeeeeeeeeeee"}

	differences := Differences{
		Hunks: map[string][]Hunk{"vite.config.ts": {kept, aligned, open}},
		Lacking: map[string]map[string][]Lacking{"domain": {"note.router.ts": {
			{Block: block, Instance: "tag", Hash: "h1"},
			{Block: block, Instance: "feed", Hash: "h1"},
			{Block: other, Instance: "tag", Hash: "h2"},
		}}},
		OneSided: []LiteralPair{
			{ProjectPath: "copier.yml", ReferencePath: "copier.yml", Side: referenceOnly},
			{ProjectPath: "deno.json", Side: projectOnly},
			{ProjectPath: "domains/billing/billing.db.ts", Side: projectOnly},
		},
		LackingFiles: map[string]map[string][]Instance{"domain": {"edges/notes.db.ts": {{Name: "feed"}, {Name: "tag"}}}},
		Instances:    map[string][]Instance{"domain": {{Name: "feed"}, {Name: "tag"}}},
		Empty:        []string{"feature"},
	}
	answers := Answers{
		Files: map[string]map[string][]Answer{
			"vite.config.ts":     {kept.ID: {{Why: "kept", Verdict: verdictProject}}, aligned.ID: {{Why: "take it", Verdict: verdictAlign}}, "ffffffffffff": {{Why: "gone", Verdict: verdictProject}}},
			"domains/billing/**": {"": {{Why: "billing is Starkeep's", Verdict: verdictProject}}},
			"domains/gone/**":    {"": {{Why: "matches nothing", Verdict: verdictProject}}},
		},
		Patterns: map[string]map[string]map[string][]Answer{"domain": {"note.router.ts": {
			block.ID: {{Why: "by design", Verdict: verdictProject, Lacking: map[string]string{"tag": "h1", "feed": "h1"}}, {Why: "old one", Verdict: verdictProject, Instances: []string{"old"}, Lacking: map[string]string{"old": "h9"}}},
		}}},
	}

	report := check(differences, answers)

	t.Run("explains answered hunks and blocks, grouping a block's instances", func(t *testing.T) {
		var whys []string
		for _, finding := range report.Explained {
			whys = append(whys, finding.Answer.Why)
		}
		if !reflect.DeepEqual(whys, []string{"billing is Starkeep's", "kept", "by design"}) {
			t.Fatalf("got %+v", report.Explained)
		}
	})

	t.Run("lists an align verdict as the project's work", func(t *testing.T) {
		if len(report.ToAlign) != 1 || report.ToAlign[0].ID != aligned.ID {
			t.Fatalf("got %+v", report.ToAlign)
		}
	})

	t.Run("leaves an unanswered hunk and an unanswered block unexplained", func(t *testing.T) {
		if len(report.Unexplained) != 2 || report.Unexplained[0].ID != open.ID || report.Unexplained[1].ID != other.ID || report.Unexplained[1].Kind != kindBlock {
			t.Fatalf("got %+v", report.Unexplained)
		}
	})

	t.Run("lists a reference-only file, and a template file instances lack, as missing", func(t *testing.T) {
		if len(report.Missing) != 2 || report.Missing[0].Path != "copier.yml" || !reflect.DeepEqual(report.Missing[1].Instances, []string{"feed", "tag"}) {
			t.Fatalf("got %+v", report.Missing)
		}
	})

	t.Run("lists an unanswered project-only file as extra", func(t *testing.T) {
		if len(report.Extra) != 1 || report.Extra[0].Path != "deno.json" {
			t.Fatalf("got %+v", report.Extra)
		}
	})

	t.Run("lists answers that match nothing, and ones naming a vanished instance, as stale", func(t *testing.T) {
		var keys []string
		for _, stale := range report.Stale {
			keys = append(keys, stale.Key+"#"+stale.ID)
		}
		want := []string{"domain:note.router.ts#" + block.ID, "domains/gone/**#", "vite.config.ts#ffffffffffff"}
		if !reflect.DeepEqual(keys, want) {
			t.Fatalf("got %v", keys)
		}
	})

	t.Run("lists a pattern with no instance", func(t *testing.T) {
		if !reflect.DeepEqual(report.Empty, []string{"feature"}) {
			t.Fatalf("got %v", report.Empty)
		}
	})
}

func TestCheckKeepsAGeneralAnswerWhenAnInstanceGoes(t *testing.T) {
	block := Block{ID: "bbbbbbbbbbbb", Lines: []string{"a"}}
	lacking := Lacking{Block: block, Instance: "tag", Missing: []int{0}, Hash: "h"}
	answer := Answer{Why: "own", Verdict: verdictProject, Lacking: map[string]string{"tag": "h", "gone": "h"}}
	differences := Differences{Lacking: map[string]map[string][]Lacking{"domain": {"r.ts": {lacking}}}, Instances: map[string][]Instance{"domain": {{Name: "tag"}}}}
	answers := Answers{Patterns: map[string]map[string]map[string][]Answer{"domain": {"r.ts": {"bbbbbbbbbbbb": {answer}}}}}

	if report := check(differences, answers); len(report.Stale) != 0 || len(report.Explained) != 1 {
		t.Fatalf("an answer naming no instance stays current, got %+v", report)
	}
}
