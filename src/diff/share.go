package diff

import "slices"

// How much of a literal pair is alike: the lines both sides hold, their percent of both sides' lines, and the most lines either side changed.
type Share struct {
	Matched int
	Percent int
	Changed int
}

// The marker for a missing final newline, which only ever comes last, is no line of the file.
func ownLines(lines []string) int {
	if len(lines) > 0 && lines[len(lines)-1] == NoNewlineMarker {
		return len(lines) - 1
	}
	return len(lines)
}

// Counts both sides' lines together, so one side's length cannot hide how much differs.
func ShareOf(project []string, hunks []Hunk) Share {
	// A binary pair is one hunk holding each whole file, so it shares no line, whatever its bytes spell.
	if slices.ContainsFunc(hunks, func(hunk Hunk) bool { return hunk.Binary }) {
		return Share{}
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
		return Share{Percent: 100}
	}
	return Share{Matched: matched, Percent: 200 * matched / total, Changed: max(changedTemplate, changedProject)}
}
