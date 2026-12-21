package diff

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"

	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/names"
)

type editOp int

const (
	opEqual editOp = iota
	opDelete
	opInsert
)

// One step of a line diff: a template line kept, deleted, or a project line inserted.
type lineEdit struct {
	Op       editOp
	Template int
	Project  int
}

// A run of changed lines between unchanged ones, in a literal pair.
type Hunk struct {
	ID       string
	Template []string
	Project  []string
	Binary   bool
	Mode     bool
}

// Ends a file lacking its final newline, so the missing newline shows as a difference.
// It begins with a NUL byte, which no compared text line can hold, so a file whose last line reads like the marker never compares equal to one lacking its newline.
const NoNewlineMarker = "\x00\\ No newline at end of file"

// The sides of a hunk for a file only one side may run, beginning with a NUL byte so no text hunk shares its id.
const (
	ExecutableMarker    = "\x00\\ Executable"
	NotExecutableMarker = "\x00\\ Not executable"
)

// The hunk for a pair whose executable bits differ, apart from any hunk of their text.
func ModeHunk(templateExecutable bool) Hunk {
	template, project := []string{ExecutableMarker}, []string{NotExecutableMarker}
	if !templateExecutable {
		template, project = project, template
	}
	return Hunk{ID: hunkID(template, project), Template: template, Project: project, Mode: true}
}

// A region with no unique line past this many lines a side is one hunk, since its longest common subsequence would cost too much.
const lcsLimit = 2000

// Anchoring in one diff may hash this many times the two sides' lines in all, so lines repeated to leave one unique line per level cannot make each level rebuild its anchors over a region one line shorter.
const anchorBudget = 16

func LinesOf(content []byte) []string {
	return linesOfText(string(content))
}

// Splits text into lines as LinesOf does, for text already held as a string.
func linesOfText(text string) []string {
	if len(text) == 0 {
		return nil
	}

	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return append(lines, NoNewlineMarker)
}

func patience(template, project []string) []lineEdit {
	// Each line of either side takes at most one edit, so room for them all is made once and never grown.
	edits := make([]lineEdit, 0, len(template)+len(project))
	budget := anchorBudget * (len(template) + len(project))
	diffRange(template, project, 0, len(template), 0, len(project), &budget, &edits)
	return edits
}

func diffRange(template, project []string, templateLow, templateHigh, projectLow, projectHigh int, budget *int, edits *[]lineEdit) {
	for templateLow < templateHigh && projectLow < projectHigh && template[templateLow] == project[projectLow] {
		*edits = append(*edits, lineEdit{Op: opEqual, Template: templateLow, Project: projectLow})
		templateLow++
		projectLow++
	}

	// The shared tail is only measured here, and its equal edits are written forward after the middle.
	templateEnd := templateHigh
	for templateLow < templateHigh && projectLow < projectHigh && template[templateHigh-1] == project[projectHigh-1] {
		templateHigh--
		projectHigh--
	}

	switch {
	case templateLow == templateHigh:
		for index := projectLow; index < projectHigh; index++ {
			*edits = append(*edits, lineEdit{Op: opInsert, Template: templateLow, Project: index})
		}
	case projectLow == projectHigh:
		for index := templateLow; index < templateHigh; index++ {
			*edits = append(*edits, lineEdit{Op: opDelete, Template: index, Project: projectLow})
		}
	default:
		// A region met once the budget is spent is diffed as though it had no unique line.
		var anchors [][2]int
		if size := templateHigh - templateLow + projectHigh - projectLow; size <= *budget {
			*budget -= size
			anchors = uniqueAnchors(template, project, templateLow, templateHigh, projectLow, projectHigh)
		}
		if len(anchors) == 0 {
			fallback(template, project, templateLow, templateHigh, projectLow, projectHigh, edits)
			break
		}

		lastTemplate, lastProject := templateLow, projectLow
		for _, anchor := range anchors {
			diffRange(template, project, lastTemplate, anchor[0], lastProject, anchor[1], budget, edits)
			*edits = append(*edits, lineEdit{Op: opEqual, Template: anchor[0], Project: anchor[1]})
			lastTemplate, lastProject = anchor[0]+1, anchor[1]+1
		}
		diffRange(template, project, lastTemplate, templateHigh, lastProject, projectHigh, budget, edits)
	}

	for offset := range templateEnd - templateHigh {
		*edits = append(*edits, lineEdit{Op: opEqual, Template: templateHigh + offset, Project: projectHigh + offset})
	}
}

// Pairs the lines that occur once on each side of a region, keeping the longest run of pairs in order on both sides.
func uniqueAnchors(template, project []string, templateLow, templateHigh, projectLow, projectHigh int) [][2]int {
	// Each template line is looked up once, and inserted on its first sighting, its seen entry holding its count on each side, so a region of long lines is not hashed again to read the counts.
	type seen struct{ template, project, position int }
	lines := make([]seen, 0, templateHigh-templateLow)
	places := make(map[string]int, templateHigh-templateLow)
	entries := make([]int, 0, templateHigh-templateLow)
	for _, line := range template[templateLow:templateHigh] {
		entry, found := places[line]
		if !found {
			entry = len(lines)
			places[line] = entry
			lines = append(lines, seen{})
		}
		lines[entry].template++
		entries = append(entries, entry)
	}
	for index := projectLow; index < projectHigh; index++ {
		// A line only the project holds anchors nothing, so it is left out.
		if entry, found := places[project[index]]; found {
			lines[entry].project++
			lines[entry].position = index
		}
	}

	var pairs [][2]int
	for offset, entry := range entries {
		if line := lines[entry]; line.template == 1 && line.project == 1 {
			pairs = append(pairs, [2]int{templateLow + offset, line.position})
		}
	}

	return longestIncreasing(pairs)
}

// The longest run of pairs whose project positions rise as their template positions do, by patience sorting.
func longestIncreasing(pairs [][2]int) [][2]int {
	var piles []int
	previous := make([]int, len(pairs))
	for index, pair := range pairs {
		low, high := 0, len(piles)
		for low < high {
			middle := (low + high) / 2
			if pairs[piles[middle]][1] < pair[1] {
				low = middle + 1
			} else {
				high = middle
			}
		}
		previous[index] = -1
		if low > 0 {
			previous[index] = piles[low-1]
		}
		if low == len(piles) {
			piles = append(piles, index)
		} else {
			piles[low] = index
		}
	}

	if len(piles) == 0 {
		return nil
	}
	run := make([][2]int, len(piles))
	for index, at := len(piles)-1, piles[len(piles)-1]; index >= 0; index, at = index-1, previous[at] {
		run[index] = pairs[at]
	}
	return run
}

// Diffs a region with no unique line by its longest common subsequence, preferring deletions so ties fall toward the earliest line.
func fallback(template, project []string, templateLow, templateHigh, projectLow, projectHigh int, edits *[]lineEdit) {
	rows, columns := templateHigh-templateLow, projectHigh-projectLow
	if rows > lcsLimit || columns > lcsLimit {
		for index := templateLow; index < templateHigh; index++ {
			*edits = append(*edits, lineEdit{Op: opDelete, Template: index, Project: projectLow})
		}
		for index := projectLow; index < projectHigh; index++ {
			*edits = append(*edits, lineEdit{Op: opInsert, Template: templateHigh, Project: index})
		}
		return
	}

	cells := make([]int32, (rows+1)*(columns+1))
	lengths := make([][]int32, rows+1)
	for row := range lengths {
		lengths[row] = cells[row*(columns+1) : (row+1)*(columns+1)]
	}
	for row := rows - 1; row >= 0; row-- {
		for column := columns - 1; column >= 0; column-- {
			if template[templateLow+row] == project[projectLow+column] {
				lengths[row][column] = lengths[row+1][column+1] + 1
			} else {
				lengths[row][column] = max(lengths[row+1][column], lengths[row][column+1])
			}
		}
	}

	row, column := 0, 0
	for row < rows || column < columns {
		switch {
		case row < rows && column < columns && template[templateLow+row] == project[projectLow+column]:
			*edits = append(*edits, lineEdit{Op: opEqual, Template: templateLow + row, Project: projectLow + column})
			row++
			column++
		case row < rows && (column == columns || lengths[row+1][column] >= lengths[row][column+1]):
			*edits = append(*edits, lineEdit{Op: opDelete, Template: templateLow + row, Project: projectLow + column})
			row++
		default:
			*edits = append(*edits, lineEdit{Op: opInsert, Template: templateLow + row, Project: projectLow + column})
			column++
		}
	}
}

func hunksOf(edits []lineEdit, template, project []string) []Hunk {
	var hunks []Hunk
	var current *Hunk
	for _, edit := range edits {
		if edit.Op == opEqual {
			current = nil
			continue
		}
		if current == nil {
			hunks = append(hunks, Hunk{})
			current = &hunks[len(hunks)-1]
		}
		if edit.Op == opDelete {
			current.Template = append(current.Template, template[edit.Template])
		} else {
			current.Project = append(current.Project, project[edit.Project])
		}
	}

	for index := range hunks {
		hunks[index].ID = hunkID(hunks[index].Template, hunks[index].Project)
	}
	return hunks
}

// Hashes each line with its length behind a side marker, so neither a line's end nor its side can be confused, and shortens it to an id. The bytes are gathered in a buffer on the stack, written each time it fills, rather than converted line by line.
func hashLines(sides ...[]string) string {
	sum := sha256.New()
	var space [1024]byte
	buffer := space[:0]
	write := func(data string) {
		for len(buffer)+len(data) > cap(buffer) {
			room := cap(buffer) - len(buffer)
			sum.Write(append(buffer, data[:room]...))
			buffer, data = buffer[:0], data[room:]
		}
		buffer = append(buffer, data...)
	}
	for side, lines := range sides {
		// One byte, as it always was: the 64th side's marker is the first past ASCII, and the 192nd wraps to zero.
		marker := [1]byte{byte('A' + side)}
		write(string(marker[:]))
		for _, line := range lines {
			var length [8]byte
			binary.BigEndian.PutUint64(length[:], uint64(len(line)))
			write(string(length[:]))
			write(line)
		}
	}
	sum.Write(buffer)
	// The id keeps six bytes of the digest, so only those are encoded.
	return hex.EncodeToString(sum.Sum(nil)[:6])
}

func hunkID(template, project []string) string {
	return hashLines(template, project)
}

// Swaps the template's names in unless either side is binary, then diffs the pair; a binary pair that differs is one hunk.
func LiteralHunks(template, project []byte, swaps []names.Swap) []Hunk {
	if files.IsBinary(template) || files.IsBinary(project) {
		if bytes.Equal(template, project) {
			return nil
		}
		templateLines, projectLines := []string{string(template)}, []string{string(project)}
		return []Hunk{{ID: hunkID(templateLines, projectLines), Template: templateLines, Project: projectLines, Binary: true}}
	}

	// A pair that matches once names are swapped has no hunks, so it is neither split nor diffed.
	text := string(template)
	swapped := names.SwapNames(text, swaps)
	if swapped == string(project) {
		return nil
	}
	templateLines := linesOfText(swapped)
	projectLines := LinesOf(project)
	hunks := hunksOf(patience(templateLines, projectLines), templateLines, projectLines)
	// Text a swap rewrote sits in a buffer that can outgrow it, so the hunks' template lines are copied into one string they share rather than holding that buffer.
	if swapped != text {
		size := 0
		for _, hunk := range hunks {
			for _, line := range hunk.Template {
				size += len(line)
			}
		}
		var kept strings.Builder
		kept.Grow(size)
		for _, hunk := range hunks {
			for _, line := range hunk.Template {
				kept.WriteString(line)
			}
		}
		shared, at := kept.String(), 0
		for _, hunk := range hunks {
			for index, line := range hunk.Template {
				hunk.Template[index], at = shared[at:at+len(line)], at+len(line)
			}
		}
	}
	return hunks
}
