package parity

import (
	"slices"
	"sort"
	"strings"
)

type Kind int

const (
	kindHunk Kind = iota
	kindBlock
	kindFile
)

// One difference the report lists: a literal hunk, a pattern block grouped across instances, or a one-sided file.
type Finding struct {
	Kind      Kind
	Path      string
	Pattern   string
	ID        string
	Instances []string
	Answer    Answer
}

type StaleAnswer struct {
	Key    string
	ID     string
	Answer Answer
}

type Report struct {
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
	Hunks        map[string][]Hunk
	Lacking      map[string]map[string][]Lacking
	OneSided     []LiteralPair
	LackingFiles map[string]map[string][]Instance
	Instances    map[string][]Instance
	Empty        []string
}

// Files an answered finding under its verdict, or an unanswered one under the list its kind falls to.
func (report *Report) file(finding Finding, answered bool, unanswered *[]Finding) {
	switch {
	case !answered:
		*unanswered = append(*unanswered, finding)
	case finding.Answer.Verdict == verdictAlign:
		report.ToAlign = append(report.ToAlign, finding)
	case finding.Answer.Verdict == verdictReference:
		report.ToAdopt = append(report.ToAdopt, finding)
	default:
		report.Explained = append(report.Explained, finding)
	}
}

func sortedKeys[Value any](items map[string]Value) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// A literal finding waiting to be filed, so every literal finding is filed in one order, by path and then id.
type literalFinding struct {
	finding    Finding
	answered   bool
	unanswered *[]Finding
}

func check(differences Differences, answers Answers) Report {
	var report Report

	var literal []literalFinding
	for _, path := range sortedKeys(differences.Hunks) {
		for _, hunk := range differences.Hunks[path] {
			answer, answered := hunkAnswer(answers, path, hunk.ID)
			literal = append(literal, literalFinding{Finding{Kind: kindHunk, Path: path, ID: hunk.ID, Answer: answer}, answered, &report.Unexplained})
		}
	}
	for _, pair := range differences.OneSided {
		answer, answered := folderAnswer(answers, pair.ProjectPath)
		target := &report.Extra
		if pair.Side == referenceOnly {
			target = &report.Missing
		}
		literal = append(literal, literalFinding{Finding{Kind: kindFile, Path: pair.ProjectPath, Answer: answer}, answered, target})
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

	for _, pattern := range sortedKeys(differences.Lacking) {
		for _, templatePath := range sortedKeys(differences.Lacking[pattern]) {
			for _, group := range blockGroups(differences.Lacking[pattern][templatePath]) {
				groupBlock(&report, answers, pattern, templatePath, group)
			}
		}
	}
	for _, pattern := range sortedKeys(differences.LackingFiles) {
		for _, templatePath := range sortedKeys(differences.LackingFiles[pattern]) {
			groupFile(&report, answers, pattern, templatePath, differences.LackingFiles[pattern][templatePath])
		}
	}

	report.Stale = staleAnswers(differences, answers)
	report.Empty = differences.Empty
	return report
}

// The lacking entries of one template file gathered by block, in the order the blocks stand in the template.
func blockGroups(lacking []Lacking) [][]Lacking {
	byID := map[string][]Lacking{}
	var order []string
	for _, entry := range lacking {
		if _, seen := byID[entry.Block.ID]; !seen {
			order = append(order, entry.Block.ID)
		}
		byID[entry.Block.ID] = append(byID[entry.Block.ID], entry)
	}
	sort.SliceStable(order, func(i, j int) bool { return byID[order[i]][0].Block.Start < byID[order[j]][0].Block.Start })

	groups := make([][]Lacking, 0, len(order))
	for _, id := range order {
		groups = append(groups, byID[id])
	}
	return groups
}

// The instances of one question gathered by the answer covering them, and those no answer covers.
type coverage struct {
	unanswered []string
	covered    map[string][]string
	answers    map[string]Answer
	order      []string
}

func (cover *coverage) add(instance string, answer Answer, answered bool) {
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
	return &coverage{covered: map[string][]string{}, answers: map[string]Answer{}}
}

func groupBlock(report *Report, answers Answers, pattern, templatePath string, group []Lacking) {
	cover := newCoverage()
	for _, entry := range group {
		answer, answered := blockAnswer(answers, entry, pattern, templatePath)
		cover.add(entry.Instance, answer, answered)
	}
	cover.file(report, Finding{Kind: kindBlock, Pattern: pattern, Path: templatePath, ID: group[0].Block.ID}, &report.Unexplained)
}

func groupFile(report *Report, answers Answers, pattern, templatePath string, instances []Instance) {
	cover := newCoverage()
	for _, instance := range instances {
		answer, answered := fileAnswer(answers, pattern, templatePath, instance.Name)
		cover.add(instance.Name, answer, answered)
	}
	cover.file(report, Finding{Kind: kindFile, Pattern: pattern, Path: templatePath}, &report.Missing)
}

func patternKey(pattern, templatePath string) string {
	return pattern + ":" + templatePath
}

func staleAnswers(differences Differences, answers Answers) []StaleAnswer {
	var stale []StaleAnswer

	for _, key := range sortedKeys(answers.Files) {
		for _, id := range sortedKeys(answers.Files[key]) {
			list := answers.Files[key][id]
			current := false
			if id == wholeFileID {
				for _, pair := range differences.OneSided {
					current = current || covers(key, pair.ProjectPath)
				}
			} else {
				for _, hunk := range differences.Hunks[key] {
					current = current || hunk.ID == id
				}
			}
			if !current && len(list) > 0 {
				stale = append(stale, StaleAnswer{Key: key, ID: id, Answer: list[0]})
			}
		}
	}

	for _, pattern := range sortedKeys(answers.Patterns) {
		known := map[string]bool{}
		for _, instance := range differences.Instances[pattern] {
			known[instance.Name] = true
		}
		for _, templatePath := range sortedKeys(answers.Patterns[pattern]) {
			for _, id := range sortedKeys(answers.Patterns[pattern][templatePath]) {
				for _, answer := range answers.Patterns[pattern][templatePath][id] {
					if !answerCurrent(differences, pattern, templatePath, id, answer, known) {
						stale = append(stale, StaleAnswer{Key: patternKey(pattern, templatePath), ID: id, Answer: answer})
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

// A pattern's answer is current while its block or file is still lacking somewhere and every instance it names still exists.
func answerCurrent(differences Differences, pattern, templatePath, id string, answer Answer, known map[string]bool) bool {
	for _, name := range answer.Instances {
		if !known[name] {
			return false
		}
	}

	if id == wholeFileID {
		return len(differences.LackingFiles[pattern][templatePath]) > 0
	}
	return slices.ContainsFunc(differences.Lacking[pattern][templatePath], func(entry Lacking) bool {
		return entry.Block.ID == id
	})
}

func instanceList(instances []string) string {
	return strings.Join(instances, ", ")
}
