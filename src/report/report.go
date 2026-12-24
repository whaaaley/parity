package report

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
)

func findingLine(finding check.Finding) string {
	key := finding.Path
	if finding.Pattern != "" {
		key = check.PatternKey(finding.Pattern, finding.Path)
	}

	line := "  " + key
	if finding.ID != "" {
		line += " " + finding.ID
	}
	if len(finding.Instances) > 0 {
		line += " (" + check.InstanceList(finding.Instances) + ")"
	}
	if finding.Answer.Why != "" {
		line += ": " + finding.Answer.Why
	}
	return line
}

func writeFindings(text *strings.Builder, heading string, findings []check.Finding) {
	if len(findings) == 0 {
		return
	}

	fmt.Fprintf(text, "%s (%d)\n", heading, len(findings))
	for _, finding := range findings {
		text.WriteString(findingLine(finding) + "\n")
	}
}

func Render(report check.Report, all bool) string {
	var text strings.Builder
	writeFindings(&text, "unexplained", report.Unexplained)
	writeFindings(&text, "missing", report.Missing)
	writeFindings(&text, "extra", report.Extra)
	writeFindings(&text, "to align", report.ToAlign)
	writeFindings(&text, "to adopt", report.ToAdopt)

	if len(report.Stale) > 0 {
		fmt.Fprintf(&text, "stale (%d)\n", len(report.Stale))
		for _, stale := range report.Stale {
			key := stale.Key
			if stale.ID != "" {
				key += " " + stale.ID
			}
			fmt.Fprintf(&text, "  %s: %s\n", key, stale.Answer.Why)
		}
	}

	if len(report.Empty) > 0 {
		fmt.Fprintf(&text, "no instance (%d)\n", len(report.Empty))
		for _, pattern := range report.Empty {
			fmt.Fprintf(&text, "  %s\n", pattern)
		}
	}

	if all {
		writeFindings(&text, "explained", report.Explained)
	}

	if text.Len() == 0 {
		return "every difference is explained\n"
	}
	return text.String()
}

func WriteAnswer(text *strings.Builder, indent string, answer answers.Answer) {
	fmt.Fprintf(text, "%sanswered %s: %s\n", indent, answer.Verdict, answer.Why)
	if answer.Behavior != "" {
		fmt.Fprintf(text, "%sbehavior: %s\n", indent, answer.Behavior)
	}
	if answer.Notes != "" {
		fmt.Fprintf(text, "%snotes: %s\n", indent, answer.Notes)
	}
}

// ShowReturns writes a carriage return that ends a line as ^M, as git and cat -A do, since one printed raw leaves two lines that differ only in it looking the same.
func ShowReturns(text string) string {
	if body, found := strings.CutSuffix(text, "\r"); found {
		text = body + "^M"
	}
	return strings.ReplaceAll(text, "\r\n", "^M\n")
}

// Writes a hunk's side, binary content as its size, so raw bytes never reach the terminal.
// A binary hunk holds whole files, which can spell a marker, so only another hunk's lines are read as one.
func writeLines(text *strings.Builder, sign string, lines []string, binary bool) {
	for _, line := range lines {
		if !binary && (line == diff.NoNewlineMarker || line == diff.ExecutableMarker || line == diff.NotExecutableMarker) {
			text.WriteString(sign + line[1:] + "\n")
			continue
		}
		if files.IsBinary(line) {
			fmt.Fprintf(text, "%sbinary, %d bytes\n", sign, len(line))
			continue
		}
		text.WriteString(sign + ShowReturns(line) + "\n")
	}
}

// The marker for a missing final newline, which only ever comes last, is no line of the file.
func ownLines(lines []string) int {
	if len(lines) > 0 && lines[len(lines)-1] == diff.NoNewlineMarker {
		return len(lines) - 1
	}
	return len(lines)
}

// Says how many lines a literal file shares with its template, as a share of both sides' lines together, so one side's length cannot hide how much differs.
func MatchShare(projectPath string, project []string, hunks []diff.Hunk) string {
	// A binary pair is one hunk holding each whole file, so it shares no line, whatever its bytes spell.
	if slices.ContainsFunc(hunks, func(hunk diff.Hunk) bool { return hunk.Binary }) {
		return projectPath + " matches the template on 0 lines, 0% of both sides' lines\n"
	}
	changedTemplate, changedProject := 0, 0
	for _, hunk := range hunks {
		// The executable bit is no line of the file.
		if hunk.Mode {
			continue
		}
		changedTemplate += ownLines(hunk.Template)
		changedProject += ownLines(hunk.Project)
	}
	matched := ownLines(project) - changedProject
	total := 2*matched + changedTemplate + changedProject
	// Two empty files that differ only in their executable bit hold no line to share.
	if total == 0 {
		return fmt.Sprintf("%s matches the template on 0 lines, 100%% of both sides' lines\n", projectPath)
	}
	return fmt.Sprintf("%s matches the template on %d lines, %d%% of both sides' lines\n", projectPath, matched, 200*matched/total)
}

func RenderHunks(projectPath string, hunks []diff.Hunk, recorded answers.Answers) string {
	var text strings.Builder
	for index, hunk := range hunks {
		if index > 0 {
			text.WriteString("\n")
		}
		fmt.Fprintf(&text, "%s %s\n", projectPath, hunk.ID)
		if answer, found := answers.HunkAnswer(recorded, projectPath, hunk.ID); found {
			WriteAnswer(&text, "", answer)
		}
		writeLines(&text, "-", hunk.Template, hunk.Binary)
		writeLines(&text, "+", hunk.Project, hunk.Binary)
	}
	return text.String()
}

// Names the template lines an instance lacks by their line numbers in the template file.
func lackedLines(entry diff.Lacking) string {
	if entry.Whole {
		return "lacks the whole block"
	}

	numbers := make([]string, len(entry.Missing))
	for index, offset := range entry.Missing {
		numbers[index] = fmt.Sprint(entry.Block.Start + offset + 1)
	}
	if len(numbers) == 1 {
		return "lacks line " + numbers[0]
	}
	return "lacks lines " + strings.Join(numbers, ", ")
}

func RenderBlocks(pattern, templatePath string, lacking []diff.Lacking, recorded answers.Answers) string {
	var text strings.Builder
	for index, group := range check.BlockGroups(lacking) {
		if index > 0 {
			text.WriteString("\n")
		}
		block := group[0].Block
		fmt.Fprintf(&text, "%s %s, lines %d to %d\n", check.PatternKey(pattern, templatePath), block.ID, block.Start+1, block.Start+len(block.Lines))
		writeLines(&text, "  ", block.Lines, false)

		sorted := append([]diff.Lacking{}, group...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Instance < sorted[j].Instance })
		answerFor := answers.BlockAnswers(recorded, pattern, templatePath, block.ID)
		for _, entry := range sorted {
			fmt.Fprintf(&text, "  %s: %s\n", entry.Instance, lackedLines(entry))
			if answer, found := answerFor(entry); found {
				WriteAnswer(&text, "    ", answer)
			}
		}
	}
	return text.String()
}

// Writes that each instance lacks a template file whole, with the answer given for it.
func RenderLackedFiles(pattern, templatePath string, instances []pairs.Instance, recorded answers.Answers) string {
	var text strings.Builder
	answerFor := answers.FileAnswers(recorded, pattern, templatePath)
	for _, instance := range instances {
		fmt.Fprintf(&text, "%s: %s lacks the whole file\n", check.PatternKey(pattern, templatePath), instance.Name)
		if answer, found := answerFor(instance.Name); found {
			WriteAnswer(&text, "  ", answer)
		}
	}
	return text.String()
}

func ExitCode(report check.Report) int {
	if len(report.Unexplained)+len(report.Missing)+len(report.Extra)+len(report.Stale)+len(report.Empty) > 0 {
		return 1
	}
	return 0
}

func CoverageLine(coverage check.Coverage) string {
	percent := 0
	if coverage.Total > 0 {
		percent = coverage.Covered * 100 / coverage.Total
	}
	return fmt.Sprintf("coverage: %d of %d project files have a counterpart (%d%%)\n", coverage.Covered, coverage.Total, percent)
}

func RenderCoverage(coverage check.Coverage) string {
	var text strings.Builder
	for _, reason := range check.UncoveredReasons {
		uncovered := coverage.Uncovered[reason]
		if len(uncovered) == 0 {
			continue
		}
		fmt.Fprintf(&text, "%s (%d)\n", reason, len(uncovered))
		for _, name := range uncovered {
			// A file no comparison holds needs no renaming, only a line of its own.
			if files.NameFault(name) != "" {
				name = strconv.Quote(name)
			}
			text.WriteString("  " + name + "\n")
		}
	}
	text.WriteString(CoverageLine(coverage))
	return text.String()
}
