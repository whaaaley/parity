package diff

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/testtree"
)

func linesFrom(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func blockLines(blocks []Block) [][]string {
	var all [][]string
	for _, block := range blocks {
		all = append(all, block.Lines)
	}
	return all
}

func TestCutBlocks(t *testing.T) {
	t.Run("cuts at blank lines, each block keeping where it starts", func(t *testing.T) {
		lines := linesFrom("import a\nimport b\nimport c\n\nfunc one() {\n  x := 1\n  return x\n}\n")

		blocks := CutBlocks(lines)

		want := [][]string{{"import a", "import b", "import c"}, {"func one() {", "  x := 1", "  return x", "}"}}
		if !reflect.DeepEqual(blockLines(blocks), want) || blocks[1].Start != 4 {
			t.Fatalf("got %+v", blocks)
		}
	})

	t.Run("joins a block of under three content lines to the block after it", func(t *testing.T) {
		lines := linesFrom("import a\n\nfunc one() {\n  x := 1\n  return x\n}\n")

		blocks := CutBlocks(lines)

		if len(blocks) != 1 || blocks[0].Lines[0] != "import a" {
			t.Fatalf("got %+v", blockLines(blocks))
		}
	})

	t.Run("joins a short last block to the block before it", func(t *testing.T) {
		lines := linesFrom("func one() {\n  x := 1\n  return x\n}\n\n})\n")

		blocks := CutBlocks(lines)

		if len(blocks) != 1 || blocks[0].Lines[len(blocks[0].Lines)-1] != "})" {
			t.Fatalf("got %+v", blockLines(blocks))
		}
	})

	t.Run("joins blocks into one when all of them together are short", func(t *testing.T) {
		blocks := CutBlocks(linesFrom("import a\n\nimport b\n"))

		if want := [][]string{{"import a", "", "import b"}}; !reflect.DeepEqual(blockLines(blocks), want) {
			t.Fatalf("got %+v", blockLines(blocks))
		}
	})

	t.Run("cuts a run past twenty lines at each statement one level deeper than its first line", func(t *testing.T) {
		var lines []string
		lines = append(lines, "export const router = t.router({")
		for _, name := range []string{"create", "read", "update", "list", "remove"} {
			lines = append(lines, "  "+name+": procedure", "    .input(schema)", "    .query(handler),", "    // done")
		}
		lines = append(lines, "})")

		blocks := CutBlocks(lines)

		if len(blocks) < 5 || blocks[1].Lines[0] != "  read: procedure" {
			t.Fatalf("got %+v", blockLines(blocks))
		}
	})

	t.Run("keys each copy of an identical block by its occurrence, the first keeping its plain id", func(t *testing.T) {
		lines := linesFrom("a()\nb()\nc()\n\na()\nb()\nc()\n")

		blocks := CutBlocks(lines)

		if len(blocks) != 2 || blocks[0].ID == blocks[1].ID || blocks[0].ID != BlockID(blocks[0].Lines) {
			t.Fatalf("got %+v", blocks)
		}
	})

	t.Run("keeps a copy's id when a block between the copies is added", func(t *testing.T) {
		near := CutBlocks(linesFrom("a()\nb()\nc()\n\na()\nb()\nc()\n"))
		far := CutBlocks(linesFrom("a()\nb()\nc()\n\nx()\ny()\nz()\n\na()\nb()\nc()\n"))

		if near[1].ID != far[2].ID {
			t.Fatalf("an occurrence key counts copies, not lines, got %s and %s", near[1].ID, far[2].ID)
		}
	})
}

func TestBlockID(t *testing.T) {
	if BlockID([]string{"a", "b"}) == BlockID([]string{"ab"}) || len(BlockID([]string{"a"})) != 12 {
		t.Fatal("an id is twelve hex characters and tells where a line ends")
	}
}

func TestCountRuns(t *testing.T) {
	lines := []string{"a", "b", "a", "b", "c", "c", "c", "d"}
	at := map[string][]int{}
	for index, line := range lines {
		at[line] = append(at[line], index)
	}
	cases := []struct {
		name  string
		run   []string
		limit int
		want  int
	}{
		{"counts each separate run", []string{"a", "b"}, 9, 2},
		{"stops at the count asked for", []string{"a", "b"}, 1, 1},
		{"counts runs that would overlap once", []string{"c", "c"}, 9, 1},
		{"finds a run through its rarest line, past its first", []string{"c", "d"}, 9, 1},
		{"counts none for lines present but not together", []string{"a", "c"}, 9, 0},
		{"counts none for a line not present", []string{"e"}, 9, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// With no index every place is tried, and with one only those its rarest line stands at; both count alike.
			for _, index := range []map[string][]int{nil, at} {
				if got := countRuns(c.run, lines, index, c.limit); got != c.want {
					t.Fatalf("got %d, want %d", got, c.want)
				}
			}
		})
	}
}

func TestLackingIn(t *testing.T) {
	template := linesFrom("import note\nimport b\nimport c\n\nfunc listNotes() {\n  items := all()\n  return items\n}\n")
	blocks := CutBlocks(template)
	swaps := []names.Swap{{From: "Notes", To: "Tags"}, {From: "note", To: "tag"}}

	t.Run("finds a block the instance holds whole, even moved, as present", func(t *testing.T) {
		instance := linesFrom("func listTags() {\n  items := all()\n  return items\n}\n\nimport tag\nimport b\nimport c\n")

		if lacking := LackingIn(blocks, template, swaps, instance, "tag"); len(lacking) != 0 {
			t.Fatalf("got %+v", lacking)
		}
	})

	t.Run("reports a block the instance lacks entirely, every line missing", func(t *testing.T) {
		instance := linesFrom("import tag\nimport b\nimport c\n")

		lacking := LackingIn(blocks, template, swaps, instance, "tag")

		if len(lacking) != 1 || lacking[0].Block.ID != blocks[1].ID || !reflect.DeepEqual(lacking[0].Missing, []int{0, 1, 2, 3}) || lacking[0].Instance != "tag" {
			t.Fatalf("got %+v", lacking)
		}
	})

	t.Run("reports a block the instance holds partly, with the lines the diff does not match", func(t *testing.T) {
		instance := linesFrom("import tag\nimport b\nimport c\n\nfunc listTags() {\n  items := filtered()\n  return items\n}\n")

		lacking := LackingIn(blocks, template, swaps, instance, "tag")

		if len(lacking) != 1 || !reflect.DeepEqual(lacking[0].Missing, []int{1}) || lacking[0].Hash != LackingHash([]int{1}) {
			t.Fatalf("got %+v", lacking)
		}
	})
}

func TestLackingHash(t *testing.T) {
	if one, again := LackingHash([]int{1}), LackingHash([]int{1}); one == LackingHash([]int{1, 2}) || LackingHash([]int{12}) == LackingHash([]int{1, 2}) || one != again {
		t.Fatal("the hash tells sets of missing lines apart and repeats for the same set")
	}
}

func TestCutBlocksKeepsTwentyLines(t *testing.T) {
	lines := []string{"export const router = t.router({"}
	for index := 0; index < 18; index++ {
		lines = append(lines, "  item"+string(rune('a'+index))+": procedure,")
	}
	lines = append(lines, "})")

	if blocks := CutBlocks(lines); len(blocks) != 1 || len(blocks[0].Lines) != 20 {
		t.Fatalf("a run of twenty lines stays whole, got %d blocks", len(blocks))
	}
}

func TestLackingInIgnoresBlankLines(t *testing.T) {
	template := linesFrom("import a\nimport b\n\nfunc f() {\n  x()\n}\n")
	instance := linesFrom("import a\nimport b\nfunc f() {\n  x()\n}\n")

	if lacking := LackingIn(CutBlocks(template), template, nil, instance, "tag"); len(lacking) != 0 {
		t.Fatalf("a missing blank line is not a lacking line, got %+v", lacking)
	}
}

func TestCutBlocksNeverStartsAtAClosingLine(t *testing.T) {
	for _, indent := range []string{"  ", "\t"} {
		for _, closer := range []string{"}", ")", "]"} {
			lines := []string{"export const router = t.router({"}
			for _, name := range []string{"create", "read", "update", "list", "remove"} {
				lines = append(lines, indent+name+": {", indent+indent+"input: schema,", indent+indent+"handler: run,", indent+closer+",")
			}
			lines = append(lines, "})")

			blocks := CutBlocks(lines)
			for _, block := range blocks {
				if strings.HasPrefix(strings.TrimSpace(block.Lines[0]), closer) {
					t.Fatalf("a block opened on a closing line: %q", blockLines(blocks))
				}
			}
			if len(blocks) != 5 {
				t.Fatalf("%q indents and %s closers gave %d blocks, want one a statement", indent, closer, len(blocks))
			}
		}
	}
}

func TestCutBlocksCutsAtTheShallowestDeeperIndent(t *testing.T) {
	lines := []string{"func f() {"}
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		lines = append(lines, "        "+name+" one", "        "+name+" two", "        "+name+" three", "    "+name+" four")
	}

	blocks := CutBlocks(lines)
	if len(blocks) != 6 {
		t.Fatalf("got %d blocks, want six: %q", len(blocks), blockLines(blocks))
	}
	for _, block := range blocks[1:] {
		if indentOf(block.Lines[0]) != 4 {
			t.Fatalf("a block opened past the shallowest deeper indent: %q", blockLines(blocks))
		}
	}
}

func TestCutBlocksCountsADigitAsContent(t *testing.T) {
	if blocks := CutBlocks(linesFrom("sizes = [\n1\n2\n\nb one\nb two\nb three\n")); len(blocks) != 2 {
		t.Fatalf("three lines holding letters or digits stand alone, got %q", blockLines(blocks))
	}
}

func TestLackingInPassesOverABlockWhoseLinesAllStandApart(t *testing.T) {
	template := []string{"a one", "a two", "a three"}

	if lacking := LackingIn(CutBlocks(template), template, nil, []string{"a one", "x", "a two", "x", "a three"}, "tag"); len(lacking) != 0 {
		t.Fatalf("every line stands, so nothing is lacking, got %+v", lacking)
	}
}

func TestLackingInNeverCountsASpacesOnlyLine(t *testing.T) {
	template := []string{"a one", "  ", "b one", "b two", "b three"}

	if lacking := LackingIn(CutBlocks(template), template, nil, []string{"zzz"}, "tag"); len(lacking) != 1 || !reflect.DeepEqual(lacking[0].Missing, []int{0, 2, 3, 4}) || !lacking[0].Whole {
		t.Fatalf("a line of spaces is layout, got %+v", lacking)
	}
}

func TestLackingInIgnoresTheNoNewlineMarker(t *testing.T) {
	template := LinesOf("import a\nimport b\nimport c")
	instance := LinesOf("import a\nimport b\nimport c\n")

	if lacking := LackingIn(CutBlocks(template), template, nil, instance, "tag"); len(lacking) != 0 {
		t.Fatalf("a final newline is layout, got %+v", lacking)
	}
}

func TestLackingInAsksEachCopyApart(t *testing.T) {
	template := linesFrom("a()\nb()\nc()\n\nx()\ny()\nz()\n\na()\nb()\nc()\n")
	instance := linesFrom("x()\ny()\nz()\n")

	lacking := LackingIn(CutBlocks(template), template, nil, instance, "tag")

	if len(lacking) != 2 || lacking[0].Block.ID == lacking[1].Block.ID {
		t.Fatalf("each copy is its own question, got %+v", lacking)
	}
}

func TestLackingInAsksALaterCopyTheInstanceHoldsOnce(t *testing.T) {
	template := linesFrom("a()\nb()\nc()\n\nx()\ny()\nz()\n\na()\nb()\nc()\n")
	instance := linesFrom("x()\ny()\nz()\n\na()\nb()\nc()\n")
	blocks := CutBlocks(template)

	lacking := LackingIn(blocks, template, nil, instance, "tag")

	if len(lacking) != 1 || lacking[0].Block.ID != blocks[2].ID || !lacking[0].Whole {
		t.Fatalf("holding one copy leaves the second lacking, got %+v", lacking)
	}
}

func TestLackingInCountsALaterCopyOnlyWhole(t *testing.T) {
	template := linesFrom("a()\nb()\nc()\nd()\n\nx()\ny()\nz()\n\na()\nb()\nc()\nd()\n")
	blocks := CutBlocks(template)

	lacking := LackingIn(blocks, template, nil, linesFrom("a()\nb()\n\nx()\ny()\nz()\n\na()\nb()\nc()\nd()\n"), "tag")

	if len(lacking) != 1 || lacking[0].Block.ID != blocks[2].ID || !lacking[0].Whole {
		t.Fatalf("an instance holding one whole copy and a partial one lacks the second copy wholly, got %+v", lacking)
	}
}

func TestLackingInNeverCountsAScatteredCopyTwice(t *testing.T) {
	template := linesFrom("a()\nb()\nc()\n\nx()\ny()\nz()\n\na()\nb()\nc()\n")
	blocks := CutBlocks(template)

	lacking := LackingIn(blocks, template, nil, linesFrom("a()\nq()\nb()\nc()\n\nx()\ny()\nz()\n"), "tag")

	if len(lacking) == 0 || lacking[len(lacking)-1].Block.ID != blocks[2].ID {
		t.Fatalf("one scattered occurrence leaves the second copy lacking, got %+v", lacking)
	}
}

func TestCutBlocksJoinsPiecesInOnePass(t *testing.T) {
	var lines []string
	for i := range 40000 {
		lines = append(lines, fmt.Sprintf("a%d", i), "")
	}
	start := testtree.Spent()
	blocks := CutBlocks(lines)
	elapsed := testtree.Spent() - start
	if len(blocks) != 13333 {
		t.Fatalf("got %d blocks, want 13333", len(blocks))
	}
	last := blocks[len(blocks)-1]
	if blocks[1].Start != 6 || contentLines(blocks[0].Lines) != 3 || contentLines(last.Lines) != 4 || last.Start+len(last.Lines) != len(lines)-1 {
		t.Fatalf("the second block starts at %d, and the last holds %d lines", blocks[1].Start, len(last.Lines))
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("cutting 40,000 one-line pieces took %v, as if each join rescanned the pieces before it", elapsed)
	}
}

func TestLackingInFindsRunsThroughAnIndex(t *testing.T) {
	// 40,000 distinct content lines in blocks of three, 53,333 lines with the blanks between them.
	var lines []string
	for i := range 40000 {
		lines = append(lines, fmt.Sprintf("line %d", i))
		if i%3 == 2 {
			lines = append(lines, "")
		}
	}
	blocks := CutBlocks(lines)
	// The same file with a line added at its head and its last five lines dropped, which leaves only the last block short.
	edited := append([]string{"new"}, lines[:len(lines)-5]...)

	start := testtree.Spent()
	whole := LackingIn(blocks, lines, nil, lines, "x")
	lacking := LackingIn(blocks, lines, nil, edited, "x")
	elapsed := testtree.Spent() - start
	if len(blocks) != 13333 || len(whole) != 0 || len(lacking) != 1 || lacking[0].Block.Start != blocks[len(blocks)-1].Start {
		t.Fatalf("got %d blocks, %d lacking from the file itself and %d from the edited one", len(blocks), len(whole), len(lacking))
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("judging 13,333 distinct blocks against the file and an edited copy took %v, as if each block scanned the whole instance", elapsed)
	}

	// 13,333 distinct blocks that all open, and all close, with the same line.
	var shared []string
	for i := range 13333 {
		shared = append(shared, "if err != nil {", fmt.Sprintf("x%d", i), "return err", "")
	}
	sharedBlocks := CutBlocks(shared)
	start = testtree.Spent()
	whole = LackingIn(sharedBlocks, shared, nil, shared, "x")
	elapsed = testtree.Spent() - start
	if len(sharedBlocks) != 13333 || len(whole) != 0 {
		t.Fatalf("got %d blocks opening alike and %d lacking", len(sharedBlocks), len(whole))
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("judging 13,333 blocks that open alike against their own file took %v, as if each block tried every place its opening line stands", elapsed)
	}
}
