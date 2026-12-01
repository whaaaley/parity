package parity

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Why a project file has no counterpart, in the order the report lists them.
var uncoveredReasons = []string{"not included", "excluded", "project only", "instance's own"}

// How many project files have a counterpart in some comparison, and the rest by why they have none.
type Coverage struct {
	Covered   int
	Total     int
	Uncovered map[string][]string
}

// Counts a project file covered when any comparison pairs it with a template file, literally or as an instance's counterpart.
func coverageOf(works []workspace) (Coverage, error) {
	paired := map[string]bool{}
	for _, work := range works {
		literal, err := pairLiteral(work.config, work.reference.files, work.project.files)
		if err != nil {
			return Coverage{}, err
		}
		for _, pair := range literal {
			if pair.Side == bothSides {
				paired[pair.ProjectPath] = true
			}
		}
		patterns, err := pairPatterns(work.config, work.reference.files, work.project.files)
		if err != nil {
			return Coverage{}, err
		}
		for _, pair := range patterns {
			if pair.Present {
				paired[pair.ProjectPath] = true
			}
		}
	}

	// Only a file every comparison reads counts, since each walk leaves out its own secrets and a secret is never counted or named.
	coverage := Coverage{Uncovered: map[string][]string{}}
	for _, name := range works[0].project.files {
		readByAll := !slices.ContainsFunc(works[1:], func(work workspace) bool { return !slices.Contains(work.project.files, name) })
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
func reasonAcross(works []workspace, name string) string {
	for _, work := range works {
		if matchesAny(work.config.Include, name) {
			return uncoveredReason(work, name)
		}
	}
	return "not included"
}

// The first comparison's reason a file has no counterpart: outside its include, under an exclude, held by the project alone, or an instance's own.
func uncoveredReason(work workspace, name string) string {
	if !matchesAny(work.config.Include, name) {
		return "not included"
	}
	if matchesAny(work.config.Exclude, name) {
		return "excluded"
	}
	for _, instances := range work.differences.Instances {
		if slices.ContainsFunc(instances, func(instance Instance) bool { return strings.HasPrefix(name, instance.Folder+"/") }) {
			return "instance's own"
		}
	}
	for _, pattern := range work.config.Patterns {
		parent := parentOf(pattern)
		if child := childOf(parent, name); child != "" && matchesAny(pattern.Exclude, parent+"/"+child) {
			return "excluded"
		}
	}
	return "project only"
}

func coverageLine(coverage Coverage) string {
	percent := 0
	if coverage.Total > 0 {
		percent = coverage.Covered * 100 / coverage.Total
	}
	return fmt.Sprintf("coverage: %d of %d project files have a counterpart (%d%%)\n", coverage.Covered, coverage.Total, percent)
}

func renderCoverage(coverage Coverage) string {
	var text strings.Builder
	for _, reason := range uncoveredReasons {
		files := coverage.Uncovered[reason]
		if len(files) == 0 {
			continue
		}
		fmt.Fprintf(&text, "%s (%d)\n", reason, len(files))
		for _, name := range files {
			text.WriteString("  " + name + "\n")
		}
	}
	text.WriteString(coverageLine(coverage))
	return text.String()
}

// Lists every project file with no counterpart, by why it has none, so a maintainer can choose the froms and tos that would cover it.
func runCoverage(projectRoot string, args []string, out io.Writer) (int, error) {
	works, err := workspacesFor(projectRoot, args)
	if err != nil {
		return 2, err
	}
	coverage, err := coverageOf(works)
	if err != nil {
		return 2, err
	}
	fmt.Fprint(out, renderCoverage(coverage))
	return 0, nil
}
