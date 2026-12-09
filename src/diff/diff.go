package diff

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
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
}

// Ends a file lacking its final newline, so the missing newline shows as a difference.
// It begins with a NUL byte, which no compared text line can hold, so a file whose last line reads like the marker never compares equal to one lacking its newline.
const NoNewlineMarker = "\x00\\ No newline at end of file"

// A region with no unique line past this many lines a side is one hunk, since its longest common subsequence would cost too much.
const lcsLimit = 2000

func LinesOf(content []byte) []string {
	if len(content) == 0 {
		return nil
	}

	lines := strings.Split(string(content), "\n")
	if lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return append(lines, NoNewlineMarker)
}

func patience(template, project []string) []lineEdit {
	var edits []lineEdit
	diffRange(template, project, 0, len(template), 0, len(project), &edits)
	return edits
}

func diffRange(template, project []string, templateLow, templateHigh, projectLow, projectHigh int, edits *[]lineEdit) {
	for templateLow < templateHigh && projectLow < projectHigh && template[templateLow] == project[projectLow] {
		*edits = append(*edits, lineEdit{Op: opEqual, Template: templateLow, Project: projectLow})
		templateLow++
		projectLow++
	}

	// The suffix is gathered from the end and reversed once, since prepending each line would cost the square of its length.
	var suffix []lineEdit
	for templateLow < templateHigh && projectLow < projectHigh && template[templateHigh-1] == project[projectHigh-1] {
		templateHigh--
		projectHigh--
		suffix = append(suffix, lineEdit{Op: opEqual, Template: templateHigh, Project: projectHigh})
	}
	slices.Reverse(suffix)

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
		anchors := uniqueAnchors(template, project, templateLow, templateHigh, projectLow, projectHigh)
		if len(anchors) == 0 {
			fallback(template, project, templateLow, templateHigh, projectLow, projectHigh, edits)
			break
		}

		lastTemplate, lastProject := templateLow, projectLow
		for _, anchor := range anchors {
			diffRange(template, project, lastTemplate, anchor[0], lastProject, anchor[1], edits)
			*edits = append(*edits, lineEdit{Op: opEqual, Template: anchor[0], Project: anchor[1]})
			lastTemplate, lastProject = anchor[0]+1, anchor[1]+1
		}
		diffRange(template, project, lastTemplate, templateHigh, lastProject, projectHigh, edits)
	}

	*edits = append(*edits, suffix...)
}

// Pairs the lines that occur once on each side of a region, keeping the longest run of pairs in order on both sides.
func uniqueAnchors(template, project []string, templateLow, templateHigh, projectLow, projectHigh int) [][2]int {
	counts := map[string][2]int{}
	positions := map[string]int{}
	for index := templateLow; index < templateHigh; index++ {
		count := counts[template[index]]
		count[0]++
		counts[template[index]] = count
	}
	for index := projectLow; index < projectHigh; index++ {
		count := counts[project[index]]
		count[1]++
		counts[project[index]] = count
		positions[project[index]] = index
	}

	var pairs [][2]int
	for index := templateLow; index < templateHigh; index++ {
		if counts[template[index]] == [2]int{1, 1} {
			pairs = append(pairs, [2]int{index, positions[template[index]]})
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

	lengths := make([][]int32, rows+1)
	for row := range lengths {
		lengths[row] = make([]int32, columns+1)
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

// Hashes each line with its length behind a side marker, so neither a line's end nor its side can be confused, and shortens it to an id.
func hashLines(sides ...[]string) string {
	sum := sha256.New()
	for side, lines := range sides {
		sum.Write([]byte{byte('A' + side)})
		for _, line := range lines {
			var length [8]byte
			binary.BigEndian.PutUint64(length[:], uint64(len(line)))
			sum.Write(length[:])
			sum.Write([]byte(line))
		}
	}
	return hex.EncodeToString(sum.Sum(nil))[:12]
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

	templateLines := LinesOf([]byte(names.SwapNames(string(template), swaps)))
	projectLines := LinesOf(project)
	return hunksOf(patience(templateLines, projectLines), templateLines, projectLines)
}
