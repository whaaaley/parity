package check

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
)

// One difference the report lists: a literal hunk, a pattern block grouped across instances, or a one-sided file.
type Finding struct {
	Path      string
	Pattern   string
	ID        string
	Instances []string
	Answer    answers.Answer
}

type StaleAnswer struct {
	Key    string
	ID     string
	Answer answers.Answer
}

// A file that shares less with its template than its limit asks for, and the reason when that limit is its own.
type Drifted struct {
	Path  string
	Share int
	Least int
	Why   string
}

type Report struct {
	Drifted     []Drifted
	Explained   []Finding
	Unexplained []Finding
	Missing     []Finding
	Extra       []Finding
	ToAlign     []Finding
	ToAdopt     []Finding
	Stale       []StaleAnswer
	Empty       []string
}

// Every difference a check found, before answers sort it.
type Differences struct {
	Hunks    map[string][]diff.Hunk
	Lacking  map[string]map[string][]diff.Lacking
	OneSided []pairs.LiteralPair
	// Whether the target a load was given is a file literal pairing compares on both sides.
	Compared     bool
	LackingFiles map[string]map[string][]pairs.Instance
	Instances    map[string][]pairs.Instance
	Empty        []string
	// How much each literal pair shares, in percent, kept only when the comparison asks for it.
	Shares  map[string]int
	Drifted []Drifted
}

// Files an answered finding under its verdict, or an unanswered one under the list its kind falls to.
func (report *Report) file(finding Finding, answered bool, unanswered *[]Finding) {
	switch {
	case !answered:
		*unanswered = append(*unanswered, finding)
	case finding.Answer.Verdict == answers.VerdictAlign:
		report.ToAlign = append(report.ToAlign, finding)
	case finding.Answer.Verdict == answers.VerdictReference:
		report.ToAdopt = append(report.ToAdopt, finding)
	default:
		report.Explained = append(report.Explained, finding)
	}
}

// A literal finding waiting to be filed, so every literal finding is filed in one order, by path and then id.
type literalFinding struct {
	finding    Finding
	answered   bool
	unanswered *[]Finding
}

func Check(differences Differences, recorded answers.Answers) Report {
	var report Report

	var literal []literalFinding
	for _, path := range slices.Sorted(maps.Keys(differences.Hunks)) {
		for _, hunk := range differences.Hunks[path] {
			answer, answered := answers.HunkAnswer(recorded, path, hunk.ID)
			literal = append(literal, literalFinding{Finding{Path: path, ID: hunk.ID, Answer: answer}, answered, &report.Unexplained})
		}
	}
	var globs []string
	for _, pair := range differences.OneSided {
		answer, answered := answers.FolderAnswer(recorded, &globs, pair.ProjectPath)
		target := &report.Extra
		if pair.Side == pairs.ReferenceOnly {
			target = &report.Missing
		}
		literal = append(literal, literalFinding{Finding{Path: pair.ProjectPath, Answer: answer}, answered, target})
	}
	sort.SliceStable(literal, func(i, j int) bool {
		if literal[i].finding.Path != literal[j].finding.Path {
			return literal[i].finding.Path < literal[j].finding.Path
		}
		return literal[i].finding.ID < literal[j].finding.ID
	})
	for _, item := range literal {
		report.file(item.finding, item.answered, item.unanswered)
	}

	for _, pattern := range slices.Sorted(maps.Keys(differences.Lacking)) {
		for _, templatePath := range slices.Sorted(maps.Keys(differences.Lacking[pattern])) {
			for _, group := range BlockGroups(differences.Lacking[pattern][templatePath]) {
				groupBlock(&report, recorded, pattern, templatePath, group)
			}
		}
	}
	for _, pattern := range slices.Sorted(maps.Keys(differences.LackingFiles)) {
		for _, templatePath := range slices.Sorted(maps.Keys(differences.LackingFiles[pattern])) {
			groupFile(&report, recorded, pattern, templatePath, differences.LackingFiles[pattern][templatePath])
		}
	}

	report.Stale = staleAnswers(differences, recorded)
	report.Empty = differences.Empty
	report.Drifted = differences.Drifted
	return report
}

// The lacking entries of one template file gathered by block, in the order the blocks stand in the template.
func BlockGroups(lacking []diff.Lacking) [][]diff.Lacking {
	byID := map[string][]diff.Lacking{}
	var order []string
	for _, entry := range lacking {
		if _, seen := byID[entry.Block.ID]; !seen {
			order = append(order, entry.Block.ID)
		}
		byID[entry.Block.ID] = append(byID[entry.Block.ID], entry)
	}
	sort.SliceStable(order, func(i, j int) bool { return byID[order[i]][0].Block.Start < byID[order[j]][0].Block.Start })

	groups := make([][]diff.Lacking, 0, len(order))
	for _, id := range order {
		groups = append(groups, byID[id])
	}
	return groups
}

// The instances of one question gathered by the answer covering them, and those no answer covers.
type coverage struct {
	unanswered []string
	covered    map[string][]string
	answers    map[string]answers.Answer
	order      []string
}

func (cover *coverage) add(instance string, answer answers.Answer, answered bool) {
	if !answered {
		cover.unanswered = append(cover.unanswered, instance)
		return
	}
	key := string(answer.Verdict) + "\x00" + answer.Why
	if _, seen := cover.covered[key]; !seen {
		cover.order = append(cover.order, key)
		cover.answers[key] = answer
	}
	cover.covered[key] = append(cover.covered[key], instance)
}

// Files one question once for each answer covering some of its instances, and once for the instances no answer covers.
func (cover *coverage) file(report *Report, finding Finding, unanswered *[]Finding) {
	for _, key := range cover.order {
		answered := finding
		answered.Instances = cover.covered[key]
		sort.Strings(answered.Instances)
		answered.Answer = cover.answers[key]
		report.file(answered, true, unanswered)
	}
	if len(cover.unanswered) > 0 {
		open := finding
		open.Instances = cover.unanswered
		sort.Strings(open.Instances)
		*unanswered = append(*unanswered, open)
	}
}

func newCoverage() *coverage {
	return &coverage{covered: map[string][]string{}, answers: map[string]answers.Answer{}}
}

func groupBlock(report *Report, recorded answers.Answers, pattern, templatePath string, group []diff.Lacking) {
	cover := newCoverage()
	answerFor := answers.BlockAnswers(recorded, pattern, templatePath, group[0].Block.ID)
	for _, entry := range group {
		answer, answered := answerFor(entry)
		cover.add(entry.Instance, answer, answered)
	}
	cover.file(report, Finding{Pattern: pattern, Path: templatePath, ID: group[0].Block.ID}, &report.Unexplained)
}

func groupFile(report *Report, recorded answers.Answers, pattern, templatePath string, instances []pairs.Instance) {
	cover := newCoverage()
	answerFor := answers.FileAnswers(recorded, pattern, templatePath)
	for _, instance := range instances {
		answer, answered := answerFor(instance.Name)
		cover.add(instance.Name, answer, answered)
	}
	cover.file(report, Finding{Pattern: pattern, Path: templatePath}, &report.Missing)
}

func PatternKey(pattern, templatePath string) string {
	return pattern + ":" + templatePath
}

func staleAnswers(differences Differences, recorded answers.Answers) []StaleAnswer {
	var stale []StaleAnswer
	// The one-sided paths are gathered on the first literal whole-file answer, the only kind that looks them up.
	var oneSided map[string]bool

	for _, key := range slices.Sorted(maps.Keys(recorded.Files)) {
		// A file's hunk ids, and a template path's lacking block ids below, are gathered once, on the first answer that looks them up.
		var hunkIDs map[string]bool
		for _, id := range slices.Sorted(maps.Keys(recorded.Files[key])) {
			list := recorded.Files[key][id]
			current := false
			if id == answers.WholeFileID {
				// A literal key covers a file only by naming it, so only a glob is tried against every one-sided file.
				if files.IsGlob(key) {
					current = slices.ContainsFunc(differences.OneSided, func(pair pairs.LiteralPair) bool { return answers.Covers(key, pair.ProjectPath) })
				} else {
					if oneSided == nil {
						oneSided = make(map[string]bool, len(differences.OneSided))
						for _, pair := range differences.OneSided {
							oneSided[pair.ProjectPath] = true
						}
					}
					current = oneSided[key]
				}
			} else {
				if hunkIDs == nil {
					hunkIDs = map[string]bool{}
					for _, hunk := range differences.Hunks[key] {
						hunkIDs[hunk.ID] = true
					}
				}
				current = hunkIDs[id]
			}
			if !current && len(list) > 0 {
				stale = append(stale, StaleAnswer{Key: key, ID: id, Answer: list[0]})
			}
		}
	}

	for _, pattern := range slices.Sorted(maps.Keys(recorded.Patterns)) {
		known := map[string]bool{}
		for _, instance := range differences.Instances[pattern] {
			known[instance.Name] = true
		}
		for _, templatePath := range slices.Sorted(maps.Keys(recorded.Patterns[pattern])) {
			var blockIDs map[string]bool
			stillLacking := func(id string) bool {
				if id == answers.WholeFileID {
					return len(differences.LackingFiles[pattern][templatePath]) > 0
				}
				if blockIDs == nil {
					blockIDs = map[string]bool{}
					for _, entry := range differences.Lacking[pattern][templatePath] {
						blockIDs[entry.Block.ID] = true
					}
				}
				return blockIDs[id]
			}
			for _, id := range slices.Sorted(maps.Keys(recorded.Patterns[pattern][templatePath])) {
				// Whether the block or file is still lacking holds for every answer to it alike, so only the first asks.
				for index, answer := range recorded.Patterns[pattern][templatePath][id] {
					if !namesKnown(answer, known) || index == 0 && !stillLacking(id) {
						stale = append(stale, StaleAnswer{Key: PatternKey(pattern, templatePath), ID: id, Answer: answer})
						break
					}
				}
			}
		}
	}

	sort.SliceStable(stale, func(i, j int) bool {
		if stale[i].Key != stale[j].Key {
			return stale[i].Key < stale[j].Key
		}
		return stale[i].ID < stale[j].ID
	})
	return stale
}

// A pattern's answer stays current only while every instance it names still exists.
func namesKnown(answer answers.Answer, known map[string]bool) bool {
	for _, name := range answer.Instances {
		if !known[name] {
			return false
		}
	}
	return true
}

func InstanceList(instances []string) string {
	return strings.Join(instances, ", ")
}
