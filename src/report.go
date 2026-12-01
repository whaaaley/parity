package parity

import (
	"fmt"
	"sort"
	"strings"
)

func findingLine(finding Finding) string {
	key := finding.Path
	if finding.Pattern != "" {
		key = patternKey(finding.Pattern, finding.Path)
	}

	line := "  " + key
	if finding.ID != "" {
		line += " " + finding.ID
	}
	if len(finding.Instances) > 0 {
		line += " (" + instanceList(finding.Instances) + ")"
	}
	if finding.Answer.Why != "" {
		line += ": " + finding.Answer.Why
	}
	return line
}

func writeFindings(text *strings.Builder, heading string, findings []Finding) {
	if len(findings) == 0 {
		return
	}

	fmt.Fprintf(text, "%s (%d)\n", heading, len(findings))
	for _, finding := range findings {
		text.WriteString(findingLine(finding) + "\n")
	}
}

func render(report Report, all bool) string {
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

func writeAnswer(text *strings.Builder, indent string, answer Answer) {
	fmt.Fprintf(text, "%sanswered %s: %s\n", indent, answer.Verdict, answer.Why)
	if answer.Notes != "" {
		fmt.Fprintf(text, "%snotes: %s\n", indent, answer.Notes)
	}
}

// Writes a hunk's side, a binary one as its size, so raw bytes never reach the terminal.
func writeLines(text *strings.Builder, sign string, lines []string) {
	for _, line := range lines {
		if line == noNewlineMarker {
			text.WriteString(sign + line[1:] + "\n")
			continue
		}
		if isBinary([]byte(line)) {
			fmt.Fprintf(text, "%sbinary, %d bytes\n", sign, len(line))
			continue
		}
		text.WriteString(sign + line + "\n")
	}
}

func renderHunks(projectPath string, hunks []Hunk, answers Answers) string {
	var text strings.Builder
	for index, hunk := range hunks {
		if index > 0 {
			text.WriteString("\n")
		}
		fmt.Fprintf(&text, "%s %s\n", projectPath, hunk.ID)
		if answer, found := hunkAnswer(answers, projectPath, hunk.ID); found {
			writeAnswer(&text, "", answer)
		}
		writeLines(&text, "-", hunk.Template)
		writeLines(&text, "+", hunk.Project)
	}
	return text.String()
}

// Names the template lines an instance lacks by their line numbers in the template file.
func lackedLines(entry Lacking) string {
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

func renderBlocks(pattern, templatePath string, lacking []Lacking, answers Answers) string {
	var text strings.Builder
	for index, group := range blockGroups(lacking) {
		if index > 0 {
			text.WriteString("\n")
		}
		block := group[0].Block
		fmt.Fprintf(&text, "%s %s, lines %d to %d\n", patternKey(pattern, templatePath), block.ID, block.Start+1, block.Start+len(block.Lines))
		writeLines(&text, "  ", block.Lines)

		sorted := append([]Lacking{}, group...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Instance < sorted[j].Instance })
		for _, entry := range sorted {
			fmt.Fprintf(&text, "  %s: %s\n", entry.Instance, lackedLines(entry))
			if answer, found := blockAnswer(answers, entry, pattern, templatePath); found {
				writeAnswer(&text, "    ", answer)
			}
		}
	}
	return text.String()
}

func exitCode(report Report) int {
	if len(report.Unexplained)+len(report.Missing)+len(report.Extra)+len(report.Stale)+len(report.Empty) > 0 {
		return 1
	}
	return 0
}
