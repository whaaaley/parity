package check

import (
	"cmp"
	"slices"

	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
)

// Why a project file has no counterpart, in the order the report lists them.
var UncoveredReasons = []string{"not included", "excluded", "project only", "instance's own"}

// How many project files have a counterpart in some comparison, and the rest by why they have none.
type Coverage struct {
	Shares    []FileShare
	Covered   int
	Total     int
	Uncovered map[string][]string
}

// How much one file shares in one comparison, which is named only when there are several.
type FileShare struct {
	Path       string
	Comparison string
	Percent    int
}

// Adds the project files a comparison pairs with a template file, literally or as an instance's counterpart, to paired.
func comparedPaths(work Workspace, paired map[string]bool) error {
	literal, err := pairs.PairLiteral(work.Config, work.Reference.Files, work.Project.Files, work.Differences.Instances)
	if err != nil {
		return err
	}
	for _, pair := range literal {
		if pair.Side == pairs.BothSides {
			paired[pair.ProjectPath] = true
		}
	}
	patterns, err := pairs.PairPatterns(work.Config, work.Reference.Files, work.Project.Files, work.Differences.Instances)
	if err != nil {
		return err
	}
	for _, pair := range patterns {
		if pair.Present {
			paired[pair.ProjectPath] = true
		}
	}
	return nil
}

// Counts a project file covered when any comparison pairs it with a template file, literally or as an instance's counterpart.
func CoverageOf(works []Workspace) (Coverage, error) {
	paired := map[string]bool{}
	for _, work := range works {
		if err := comparedPaths(work, paired); err != nil {
			return Coverage{}, err
		}
	}
	// Each comparison's instance folders are gathered on the first uncovered file that needs them, so an uncovered file asks a set rather than every instance.
	instanceFolders := make([]pairs.Folders, len(works))

	// Only a file every comparison reads counts, since each walk leaves out its own secrets and a secret is never counted or named; each walk's list is sorted, so a search finds it.
	coverage := Coverage{Uncovered: map[string][]string{}}
	for _, name := range works[0].Project.Files {
		readByAll := !slices.ContainsFunc(works[1:], func(work Workspace) bool {
			_, found := slices.BinarySearch(work.Project.Files, name)
			return !found
		})
		if !readByAll {
			continue
		}
		coverage.Total++
		for _, work := range works {
			percent, measured := work.Differences.Shares[name]
			if !measured {
				continue
			}
			share := FileShare{Path: name, Percent: percent}
			if len(works) > 1 {
				share.Comparison = work.Comparison
			}
			coverage.Shares = append(coverage.Shares, share)
		}
		if paired[name] {
			coverage.Covered++
			continue
		}
		reason := reasonAcross(works, instanceFolders, name)
		coverage.Uncovered[reason] = append(coverage.Uncovered[reason], name)
	}
	// The files come sorted by path, so equal shares keep that order.
	slices.SortStableFunc(coverage.Shares, func(a, b FileShare) int { return cmp.Compare(a.Percent, b.Percent) })
	return coverage, nil
}

// The reason from the first comparison whose include holds the file, so a file some comparison does compare is never sent to widen an include.
func reasonAcross(works []Workspace, instanceFolders []pairs.Folders, name string) string {
	for index, work := range works {
		if !files.MatchesAny(work.Config.Include, name) {
			continue
		}
		if files.MatchesAny(work.Config.Exclude, name) {
			return "excluded"
		}
		if instanceFolders[index] == nil {
			instanceFolders[index] = pairs.Folders{}
			for _, instances := range work.Differences.Instances {
				for _, instance := range instances {
					instanceFolders[index][instance.Folder] = true
				}
			}
		}
		return uncoveredReason(work, instanceFolders[index], name)
	}
	return "not included"
}

// The reason a file the comparison includes and does not exclude has no counterpart: an instance's own, under a pattern's exclude, or held by the project alone.
func uncoveredReason(work Workspace, instanceFolders pairs.Folders, name string) string {
	if instanceFolders.Hold(name) {
		return "instance's own"
	}
	for _, pattern := range work.Config.Patterns {
		parent := pairs.ParentOf(pattern)
		if child := pairs.ChildOf(parent, name); child != "" && files.MatchesAny(pattern.Exclude, parent+"/"+child) {
			return "excluded"
		}
	}
	return "project only"
}
