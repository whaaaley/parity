package check

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/testtree"
)

func TestCheck(t *testing.T) {
	kept := diff.Hunk{ID: "aaaaaaaaaaaa", Template: []string{"a"}, Project: []string{"b"}}
	aligned := diff.Hunk{ID: "bbbbbbbbbbbb", Template: []string{"c"}, Project: []string{"d"}}
	open := diff.Hunk{ID: "cccccccccccc", Template: []string{"e"}, Project: []string{"f"}}
	block := diff.Block{ID: "dddddddddddd"}
	other := diff.Block{ID: "eeeeeeeeeeee"}

	differences := Differences{
		Hunks: map[string][]diff.Hunk{"vite.config.ts": {kept, aligned, open}},
		Lacking: map[string]map[string][]diff.Lacking{"domain": {"note.router.ts": {
			{Block: block, Instance: "tag", Hash: "h1"},
			{Block: block, Instance: "feed", Hash: "h1"},
			{Block: other, Instance: "tag", Hash: "h2"},
		}}},
		OneSided: []pairs.LiteralPair{
			{ProjectPath: "copier.yml", ReferencePath: "copier.yml", Side: pairs.ReferenceOnly},
			{ProjectPath: "deno.json", Side: pairs.ProjectOnly},
			{ProjectPath: "domains/billing/billing.db.ts", Side: pairs.ProjectOnly},
		},
		LackingFiles: map[string]map[string][]pairs.Instance{"domain": {"edges/notes.db.ts": {{Name: "feed"}, {Name: "tag"}}}},
		Instances:    map[string][]pairs.Instance{"domain": {{Name: "feed"}, {Name: "tag"}}},
		Empty:        []string{"feature"},
	}
	recorded := answers.Answers{
		Files: map[string]map[string][]answers.Answer{
			"vite.config.ts":     {kept.ID: {{Why: "kept", Verdict: answers.VerdictProject, Behavior: "x"}}, aligned.ID: {{Why: "take it", Verdict: answers.VerdictAlign}}, "ffffffffffff": {{Why: "gone", Verdict: answers.VerdictProject, Behavior: "x"}}},
			"domains/billing/**": {answers.WholeFileID: {{Why: "billing is Starkeep's", Verdict: answers.VerdictProject, Behavior: "x"}}},
			"domains/gone/**":    {answers.WholeFileID: {{Why: "matches nothing", Verdict: answers.VerdictProject, Behavior: "x"}}},
		},
		Patterns: map[string]map[string]map[string][]answers.Answer{"domain": {"note.router.ts": {
			block.ID: {{Why: "by design", Verdict: answers.VerdictProject, Behavior: "x", Lacking: map[string]string{"tag": "h1", "feed": "h1"}}, {Why: "old one", Verdict: answers.VerdictProject, Behavior: "x", Instances: []string{"old"}, Lacking: map[string]string{"old": "h9"}}},
		}}},
	}

	report := Check(differences, recorded)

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
		if len(report.Unexplained) != 2 || report.Unexplained[0].ID != open.ID || report.Unexplained[1].ID != other.ID || report.Unexplained[1].Pattern != "domain" {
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
		want := []string{"domain:note.router.ts#" + block.ID, "domains/gone/**#" + answers.WholeFileID, "vite.config.ts#ffffffffffff"}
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
	block := diff.Block{ID: "bbbbbbbbbbbb", Lines: []string{"a"}}
	lacking := diff.Lacking{Block: block, Instance: "tag", Missing: []int{0}, Hash: "h"}
	answer := answers.Answer{Why: "own", Verdict: answers.VerdictProject, Behavior: "x", Lacking: map[string]string{"tag": "h", "gone": "h"}}
	differences := Differences{Lacking: map[string]map[string][]diff.Lacking{"domain": {"r.ts": {lacking}}}, Instances: map[string][]pairs.Instance{"domain": {{Name: "tag"}}}}
	recorded := answers.Answers{Patterns: map[string]map[string]map[string][]answers.Answer{"domain": {"r.ts": {"bbbbbbbbbbbb": {answer}}}}}

	if report := Check(differences, recorded); len(report.Stale) != 0 || len(report.Explained) != 1 {
		t.Fatalf("an answer naming no instance stays current, got %+v", report)
	}
}

func TestAnswersMatchOneSidedFilesWithoutTestingEveryPair(t *testing.T) {
	recorded := answers.EmptyAnswers()
	var oneSided []pairs.LiteralPair
	for i := range 20000 {
		name := fmt.Sprintf("lib/f%05d.ts", i)
		oneSided = append(oneSided, pairs.LiteralPair{ProjectPath: name, Side: pairs.ProjectOnly})
		recorded.Files[name] = map[string][]answers.Answer{answers.WholeFileID: {{Why: "kept", Verdict: answers.VerdictProject, Behavior: "x"}}}
	}
	elsewhere := map[string][]answers.Answer{answers.WholeFileID: {{Why: "elsewhere", Verdict: answers.VerdictProject, Behavior: "x"}}}
	wide := answers.EmptyAnswers()
	for key, byID := range recorded.Files {
		wide.Files[key] = byID
	}
	for i := range 20000 {
		wide.Files[fmt.Sprintf("other/f%05d.ts", i)] = elsewhere
	}
	start := testtree.Spent()
	narrowed := NarrowAnswers(wide, Differences{OneSided: oneSided}, []string{"lib"})
	if elapsed := testtree.Spent() - start; len(narrowed.Files) != 20000 || narrowed.Files["other/f00000.ts"] != nil || elapsed > 500*time.Millisecond {
		t.Errorf("narrowing 40,000 answers to lib kept %d, other/f00000.ts kept %v, in %v, as if each key were tested against every file", len(narrowed.Files), narrowed.Files["other/f00000.ts"] != nil, elapsed)
	}

	half := answers.EmptyAnswers()
	for i := 0; i < 20000; i += 2 {
		half.Files[fmt.Sprintf("lib/f%05d.ts", i)] = recorded.Files[fmt.Sprintf("lib/f%05d.ts", i)]
	}
	half.Files["gone/x.ts"] = elsewhere
	start = testtree.Spent()
	report := Check(Differences{OneSided: oneSided}, half)
	elapsed := testtree.Spent() - start
	if len(report.Explained) != 10000 || len(report.Extra) != 10000 || len(report.Stale) != 1 || report.Stale[0].Key != "gone/x.ts" {
		t.Fatalf("got %d explained, %d extra and stale %+v", len(report.Explained), len(report.Extra), report.Stale)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("checking 20,000 one-sided files, half answered, took %v, as if each answer or file were tested against every other", elapsed)
	}
}

func TestStaleAnswersOfOneKeyComeInIDOrder(t *testing.T) {
	recorded := answers.EmptyAnswers()
	recorded.Files["a:b.ts"] = map[string][]answers.Answer{"bbb": {{Why: "a literal file"}}}
	recorded.Patterns["a"] = map[string]map[string][]answers.Answer{"b.ts": {"aaa": {{Why: "a pattern's file"}}}}

	stale := Check(Differences{}, recorded).Stale

	if len(stale) != 2 || stale[0].Key != stale[1].Key || stale[0].ID != "aaa" || stale[1].ID != "bbb" {
		t.Fatalf("a literal path spelled like a pattern's key is ordered with it by ID, got %+v", stale)
	}
}

func TestStaleAnswersJudgeIDsAgainstSets(t *testing.T) {
	recorded := answers.EmptyAnswers()
	byID := map[string][]answers.Answer{}
	var lacking []diff.Lacking
	for i := range 40000 {
		id := fmt.Sprintf("b%05d", i)
		lacking = append(lacking, diff.Lacking{Block: diff.Block{ID: id, Lines: []string{"x"}}, Instance: "tag", Hash: "h"})
		byID[id] = []answers.Answer{{Why: "on purpose", Verdict: answers.VerdictReference, Lacking: map[string]string{"tag": "h"}}}
	}
	byID["gone"] = []answers.Answer{{Why: "old", Verdict: answers.VerdictReference, Lacking: map[string]string{"tag": "h"}}}
	recorded.Patterns["p"] = map[string]map[string][]answers.Answer{"x.ts": byID}
	hunks := map[string][]answers.Answer{}
	var fileHunks []diff.Hunk
	for i := range 40000 {
		id := fmt.Sprintf("h%05d", i)
		fileHunks = append(fileHunks, diff.Hunk{ID: id})
		hunks[id] = []answers.Answer{{Why: "on purpose", Verdict: answers.VerdictProject, Behavior: "x"}}
	}
	hunks["h-gone"] = []answers.Answer{{Why: "old", Verdict: answers.VerdictProject, Behavior: "x"}}
	recorded.Files["lib/a.ts"] = hunks
	differences := Differences{Hunks: map[string][]diff.Hunk{"lib/a.ts": fileHunks}, Lacking: map[string]map[string][]diff.Lacking{"p": {"x.ts": lacking}}, Instances: map[string][]pairs.Instance{"p": {{Name: "tag"}}}}
	start := testtree.Spent()
	stale := staleAnswers(differences, recorded)
	elapsed := testtree.Spent() - start
	if len(stale) != 2 || stale[0].ID != "h-gone" || stale[1].ID != "gone" {
		t.Fatalf("got stale %+v", stale)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("judging 40,000 hunk answers and 40,000 block answers took %v, as if each answer scanned every hunk or lacking entry", elapsed)
	}
}
