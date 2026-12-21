package diff

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/whaaaley/parity/src/names"
)

// A fixed piece of a template file, cut once from the template alone.
// Copy counts a block repeated in one file, 1 for its first occurrence.
type Block struct {
	ID    string
	Start int
	Lines []string
	Copy  int
}

// A block one instance does not hold whole, with the indexes of its lines the instance lacks.
type Lacking struct {
	Block    Block
	Instance string
	Missing  []int
	Hash     string
	// Whole holds when every content line of the block is absent, a blank line never counting.
	Whole bool
}

// A run longer than this is cut again at the statements inside it, so a long declaration does not become one coarse block.
const longRun = 20

// A block with fewer content lines than this would be found in almost any file, so it joins a neighbour.
const minimumContent = 3

// A blank line, or the marker for a missing final newline, is layout, so it never starts, ends or goes lacking from a block.
func isBlank(line string) bool {
	return strings.TrimSpace(line) == "" || line == NoNewlineMarker
}

// A line closing a bracket ends the statement above it, so a long run is never cut there.
func isCloser(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && strings.ContainsRune("})]", rune(trimmed[0]))
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

func contentLines(lines []string) int {
	count := 0
	for _, line := range lines {
		if strings.IndexFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			count++
		}
	}
	return count
}

// The start of each statement inside a long run: a line indented one level deeper than the run's first line.
func statementStarts(lines []string, start, end int) []int {
	first := indentOf(lines[start])
	level := -1
	for index := start; index < end; index++ {
		indent := indentOf(lines[index])
		if indent > first && (level == -1 || indent < level) {
			level = indent
		}
	}

	starts := []int{start}
	for index := start + 1; index < end; index++ {
		if indentOf(lines[index]) == level && !isCloser(lines[index]) {
			starts = append(starts, index)
		}
	}
	return starts
}

func CutBlocks(lines []string) []Block {
	var cuts [][2]int
	for index := 0; index < len(lines); {
		if isBlank(lines[index]) {
			index++
			continue
		}
		end := index
		for end < len(lines) && !isBlank(lines[end]) {
			end++
		}

		if end-index <= longRun {
			cuts = append(cuts, [2]int{index, end})
		} else {
			starts := append(statementStarts(lines, index, end), end)
			for part := 0; part < len(starts)-1; part++ {
				cuts = append(cuts, [2]int{starts[part], starts[part+1]})
			}
		}
		index = end
	}

	// Each short piece joins the piece after it, or before it at the file's end, keeping the blank lines between them; blank lines hold no content, so a joined piece's count is its parts' sum. A lone piece stays as it is, uncounted.
	if len(cuts) > 1 {
		kept, pending, pendingContent := cuts[:0], -1, 0
		for _, cut := range cuts {
			content := pendingContent + contentLines(lines[cut[0]:cut[1]])
			if pending >= 0 {
				cut[0] = pending
			}
			if content < minimumContent {
				pending, pendingContent = cut[0], content
				continue
			}
			kept, pending, pendingContent = append(kept, cut), -1, 0
		}
		if pending >= 0 {
			if len(kept) > 0 {
				kept[len(kept)-1][1] = cuts[len(cuts)-1][1]
			} else {
				kept = append(kept, [2]int{pending, cuts[len(cuts)-1][1]})
			}
		}
		cuts = kept
	}

	// A block repeated in one file is keyed by its occurrence, the first keeping its plain id, so each copy is its own question and its id moves only when copies are added or removed before it.
	blocks := make([]Block, 0, len(cuts))
	seen := map[string]int{}
	for _, cut := range cuts {
		blockLines := lines[cut[0]:cut[1]]
		id := BlockID(blockLines)
		seen[id]++
		copies := seen[id]
		if copies > 1 {
			id = hashLines(blockLines, []string{"copy " + strconv.Itoa(copies)})
		}
		blocks = append(blocks, Block{ID: id, Start: cut[0], Lines: blockLines, Copy: copies})
	}
	return blocks
}

func BlockID(lines []string) string {
	return hashLines(lines)
}

func contentOnly(lines []string) []string {
	var kept []string
	for _, line := range lines {
		if !isBlank(line) {
			kept = append(kept, line)
		}
	}
	return kept
}

// Past this many blocks times instance lines, an index of the instance's lines costs less than scanning it whole for each block.
const indexFrom = 1 << 18

// Counts the separate runs of a block's lines in a file, up to want, each search starting past the last match, so copies of a block are counted one by one. With at, the index of the file's lines, only the places where the run's rarest line stands are tried.
func countRuns(run, lines []string, at map[string][]int, want int) int {
	count, next := 0, 0
	// Reports whether a run starting at start makes the count asked for; next never falls below 0, so a start before the file fails its first test.
	found := func(start int) bool {
		if start < next || start+len(run) > len(lines) || !slices.Equal(lines[start:start+len(run)], run) {
			return false
		}
		count, next = count+1, start+len(run)
		return count == want
	}
	if len(run) == 0 {
		return 0
	}
	if at == nil {
		for start := 0; start+len(run) <= len(lines) && !found(start); start++ {
		}
		return count
	}
	anchor, places := 0, at[run[0]]
	for offset, line := range run[1:] {
		if candidates := at[line]; len(candidates) < len(places) {
			anchor, places = offset+1, candidates
		}
	}
	for _, place := range places {
		if found(place - anchor) {
			break
		}
	}
	return count
}

func LackingIn(blocks []Block, template []string, swaps []names.Swap, instance []string, instanceName string) []Lacking {
	swapped := make([]string, len(template))
	for index, line := range template {
		swapped[index] = names.SwapNames(line, swaps)
	}

	// Blank lines are layout, so a block is held whole when its other lines stand together, and a blank line is never lacking.
	written := contentOnly(instance)
	var at map[string][]int
	// A lone block is sought once, so only two or more are worth an index, and dividing never overflows as multiplying could.
	if len(blocks) > 1 && len(written) > indexFrom/len(blocks) {
		at = make(map[string][]int, len(written))
		for index, line := range written {
			at[line] = append(at[line], index)
		}
	}
	var held map[int]bool
	var lacking []Lacking
	for _, block := range blocks {
		// Copy n stands whole only when the instance holds at least n separate runs of its lines.
		if countRuns(contentOnly(swapped[block.Start:block.Start+len(block.Lines)]), written, at, block.Copy) >= block.Copy {
			continue
		}

		// The diff runs once, and only for a file holding a block the instance does not keep whole.
		if held == nil {
			held = map[int]bool{}
			for _, edit := range patience(swapped, instance) {
				if edit.Op == opEqual {
					held[edit.Template] = true
				}
			}
		}

		// A later copy counts only as a whole copy, so one the instance does not hold that many times is wholly lacking, its question being whether the instance holds n copies.
		var missing []int
		if block.Copy > 1 {
			for offset, line := range block.Lines {
				if !isBlank(line) {
					missing = append(missing, offset)
				}
			}
		} else {
			for offset := range block.Lines {
				if !held[block.Start+offset] && !isBlank(block.Lines[offset]) {
					missing = append(missing, offset)
				}
			}
		}
		if len(missing) == 0 {
			continue
		}
		whole := len(missing) == len(contentOnly(block.Lines))
		lacking = append(lacking, Lacking{Block: block, Instance: instanceName, Missing: missing, Hash: LackingHash(missing), Whole: whole})
	}

	return lacking
}

func LackingHash(missing []int) string {
	parts := make([]string, len(missing))
	for index, line := range missing {
		parts[index] = strconv.Itoa(line)
	}
	return hashLines(parts)
}
