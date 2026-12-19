package check

import (
	"maps"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
)

// Why a project file has no counterpart, in the order the report lists them.
var UncoveredReasons = []string{"not included", "excluded", "project only", "instance's own"}

// How many project files have a counterpart in some comparison, and the rest by why they have none.
type Coverage struct {
	Covered   int
	Total     int
	Uncovered map[string][]string
}

// The project files a comparison pairs with a template file, literally or as an instance's counterpart.
func comparedPaths(work Workspace) (map[string]bool, error) {
	paired := map[string]bool{}
	literal, err := pairs.PairLiteral(work.Config, work.Reference.Files, work.Project.Files)
	if err != nil {
		return nil, err
	}
	for _, pair := range literal {
		if pair.Side == pairs.BothSides {
			paired[pair.ProjectPath] = true
		}
	}
	patterns, err := pairs.PairPatterns(work.Config, work.Reference.Files, work.Project.Files)
	if err != nil {
		return nil, err
	}
	for _, pair := range patterns {
		if pair.Present {
			paired[pair.ProjectPath] = true
		}
	}
	return paired, nil
}

// Counts a project file covered when any comparison pairs it with a template file, literally or as an instance's counterpart.
func CoverageOf(works []Workspace) (Coverage, error) {
	paired := map[string]bool{}
	for _, work := range works {
		compared, err := comparedPaths(work)
		if err != nil {
			return Coverage{}, err
		}
		maps.Copy(paired, compared)
	}

	// Only a file every comparison reads counts, since each walk leaves out its own secrets and a secret is never counted or named.
	coverage := Coverage{Uncovered: map[string][]string{}}
	for _, name := range works[0].Project.Files {
		readByAll := !slices.ContainsFunc(works[1:], func(work Workspace) bool { return !slices.Contains(work.Project.Files, name) })
		if !readByAll {
			continue
		}
		coverage.Total++
		if paired[name] {
			coverage.Covered++
			continue
		}
		reason := reasonAcross(works, name)
		coverage.Uncovered[reason] = append(coverage.Uncovered[reason], name)
	}
	return coverage, nil
}

// The reason from the first comparison whose include holds the file, so a file some comparison does compare is never sent to widen an include.
func reasonAcross(works []Workspace, name string) string {
	for _, work := range works {
		if files.MatchesAny(work.Config.Include, name) {
			return uncoveredReason(work, name)
		}
	}
	return "not included"
}

// The first comparison's reason a file has no counterpart: outside its include, under an exclude, held by the project alone, or an instance's own.
func uncoveredReason(work Workspace, name string) string {
	if !files.MatchesAny(work.Config.Include, name) {
		return "not included"
	}
	if files.MatchesAny(work.Config.Exclude, name) {
		return "excluded"
	}
	for _, instances := range work.Differences.Instances {
		if slices.ContainsFunc(instances, func(instance pairs.Instance) bool { return strings.HasPrefix(name, instance.Folder+"/") }) {
			return "instance's own"
		}
	}
	for _, pattern := range work.Config.Patterns {
		parent := pairs.ParentOf(pattern)
		if child := pairs.ChildOf(parent, name); child != "" && files.MatchesAny(pattern.Exclude, parent+"/"+child) {
			return "excluded"
		}
	}
	return "project only"
}
