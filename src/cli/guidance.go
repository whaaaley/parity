package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
)

var errNeedsBehavior = errors.New("a project verdict needs --behavior naming the product behavior aligning would change")

var errNotCompared = errors.New("no comparison compares it")

type guidance struct {
	hint string
	next string
}

func writeGuidance(out io.Writer, block guidance) {
	lines := []string{""}
	if block.hint != "" {
		lines = append(lines, "hint: "+block.hint)
	}
	lines = append(lines, "skill: read the parity skill before acting on this output")
	if block.next != "" {
		lines = append(lines, "next: "+block.next)
	}
	fmt.Fprintln(out, strings.Join(lines, "\n"))
}

func refusalGuidance(err error) guidance {
	block := guidance{}
	switch {
	case errors.Is(err, errNeedsBehavior):
		block.next = "run parity answer again with --behavior naming the product behavior aligning would change, or align the two sides"
	case errors.Is(err, errNotCompared):
		block.next = "run parity coverage"
	}
	return block
}

var commandGuidance = map[string]guidance{
	"diff": {
		hint: "a difference the code can remove is removed, not answered; where the files cannot show which side is better, ask the maintainer",
		next: "align the two sides, or propose a verdict with its reason, or put the question to the maintainer with both sides",
	},
	"answer": {next: "run parity check"},
	"forget": {next: "run parity check"},
}

type checked struct {
	work   check.Workspace
	result check.Report
}

func findingKey(finding check.Finding) string {
	key := finding.Path
	if finding.Pattern != "" {
		key = check.PatternKey(finding.Pattern, finding.Path)
	}
	return strings.TrimSpace(key + " " + finding.ID)
}

// A pattern finding is diffed by its template file under the pattern's from folder, since diff takes a path, not a key, and its key follows after for.
func diffTarget(work check.Workspace, finding check.Finding) string {
	if finding.Pattern == "" {
		return finding.Path
	}
	index := slices.IndexFunc(work.Config.Patterns, func(pattern config.Pattern) bool { return pattern.Name == finding.Pattern })
	return work.Config.Patterns[index].From + "/" + finding.Path + " for " + check.PatternKey(finding.Pattern, finding.Path)
}

func checkGuidance(dropped []string, results []checked, several bool) (guidance, bool) {
	against := func(work check.Workspace) string {
		if !several {
			return ""
		}
		return " --against " + work.Comparison
	}

	if len(dropped) > 0 {
		return guidance{next: "run parity forget --against " + dropped[0]}, true
	}

	for _, entry := range results {
		if len(entry.result.Drifted) > 0 {
			return guidance{
				hint: "an answer doesn't change how much a file shares",
				next: "run parity diff" + against(entry.work) + " " + entry.result.Drifted[0].Path + ", then bring the file closer to its template, or ask the maintainer whether to compare it at all",
			}, true
		}
	}

	for _, entry := range results {
		found := append(append(append([]check.Finding{}, entry.result.Unexplained...), entry.result.Missing...), entry.result.Extra...)
		if len(found) == 0 {
			continue
		}
		first := found[0]
		target := diffTarget(entry.work, first)
		return guidance{
			hint: "each finding asks which side holds the better design; a project answer needs the product behavior aligning would change",
			next: "run parity diff" + against(entry.work) + " " + target + ", judge the better side, then align the code or propose a verdict; set aside a finding that waits on the maintainer and take the next",
		}, true
	}

	for _, entry := range results {
		if len(entry.result.Stale) == 0 {
			continue
		}
		stale := entry.result.Stale[0]
		return guidance{
			hint: "a stale answer names a difference that changed or is gone, so its reason may no longer hold",
			next: "run parity forget " + answerName(stale.Key, stale.ID) + against(entry.work),
		}, true
	}

	for _, entry := range results {
		if len(entry.result.Empty) > 0 {
			return guidance{next: "list the pattern's instances in " + config.Folder + "/" + entry.work.Comparison + ".toml, or fix its to or exclude"}, true
		}
	}

	for _, entry := range results {
		if len(entry.result.ToAlign) > 0 {
			return guidance{next: "align " + findingKey(entry.result.ToAlign[0]) + " to the better design"}, true
		}
	}

	for _, entry := range results {
		if len(entry.result.ToAdopt) > 0 {
			return guidance{
				hint: "to-adopt work is finished in the template, whose own loop takes the project's version, after which this answer goes stale and is forgotten",
				next: "check the template's to-do list holds " + findingKey(entry.result.ToAdopt[0]) + ", then stop",
			}, true
		}
	}
	return guidance{}, false
}
