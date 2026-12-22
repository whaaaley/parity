package diff

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/testtree"
)

func TestLinesOf(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"splits lines, dropping the final newline", "a\nb\n", []string{"a", "b"}},
		{"ends a file lacking its final newline with the marker", "a\nb", []string{"a", "b", NoNewlineMarker}},
		{"keeps a carriage return as part of its line", "a\r\nb\r\n", []string{"a\r", "b\r"}},
		{"gives no lines for an empty file", "", nil},
		{"gives one empty line for a lone newline", "\n", []string{""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LinesOf(c.content); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

// Rebuilds both sides from a diff's edits, so a test checks the edits account for every line of each side in order.
func sidesOf(edits []lineEdit, template, project []string) ([]string, []string) {
	var kept, made []string
	for _, edit := range edits {
		if edit.Op != opInsert {
			kept = append(kept, template[edit.Template])
		}
		if edit.Op != opDelete {
			made = append(made, project[edit.Project])
		}
	}
	return kept, made
}

func TestPatience(t *testing.T) {
	t.Run("keeps every line of identical sides", func(t *testing.T) {
		lines := []string{"a", "b", "c"}

		edits := patience(lines, lines)

		for _, edit := range edits {
			if edit.Op != opEqual {
				t.Fatalf("got %+v", edits)
			}
		}
	})

	t.Run("accounts for every line of both sides in order", func(t *testing.T) {
		template := []string{"import a", "func one() {", "}", "func two() {", "}"}
		project := []string{"import a", "import b", "func one() {", "}", "func three() {", "}"}

		kept, made := sidesOf(patience(template, project), template, project)

		if !reflect.DeepEqual(kept, template) || !reflect.DeepEqual(made, project) {
			t.Fatalf("got %q and %q", kept, made)
		}
	})

	t.Run("anchors repeated lines on unique ones, so an edit far away leaves a hunk alone", func(t *testing.T) {
		template := []string{"func one() {", "  x()", "}", "func two() {", "  y()", "}"}
		near := []string{"func one() {", "  x()", "}", "func two() {", "  z()", "}"}
		far := []string{"// header", "func one() {", "  x()", "}", "func two() {", "  z()", "}"}

		nearHunks := hunksOf(patience(template, near), template, near)
		farHunks := hunksOf(patience(template, far), template, far)

		if len(farHunks) != 2 || nearHunks[0].ID != farHunks[1].ID {
			t.Fatalf("near %+v, far %+v", nearHunks, farHunks)
		}
	})
}

func TestHunksOf(t *testing.T) {
	t.Run("cuts changed runs into hunks, one unchanged line keeping two apart", func(t *testing.T) {
		template := []string{"a", "b", "c", "d"}
		project := []string{"a", "B", "c", "D"}

		hunks := hunksOf(patience(template, project), template, project)

		if len(hunks) != 2 || !reflect.DeepEqual(hunks[0].Template, []string{"b"}) || !reflect.DeepEqual(hunks[1].Project, []string{"D"}) {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("gives no hunks for identical sides", func(t *testing.T) {
		lines := []string{"a"}

		if hunks := hunksOf(patience(lines, lines), lines, lines); len(hunks) != 0 {
			t.Fatalf("got %+v", hunks)
		}
	})
}

func TestHunkID(t *testing.T) {
	t.Run("is twelve hex characters, the same for the same lines", func(t *testing.T) {
		id := hunkID([]string{"a"}, []string{"b"})

		if len(id) != 12 || strings.Trim(id, "0123456789abcdef") != "" || id != hunkID([]string{"a"}, []string{"b"}) {
			t.Fatalf("got %q", id)
		}
	})

	distinct := []struct {
		name  string
		left  string
		right string
	}{
		{"tells a deletion from an insertion", hunkID([]string{"a"}, nil), hunkID(nil, []string{"a"})},
		{"tells where one line ends", hunkID([]string{"ab"}, nil), hunkID([]string{"a", "b"}, nil)},
		{"tells which side holds which line", hunkID([]string{"a"}, []string{"b"}), hunkID([]string{"b"}, []string{"a"})},
	}
	for _, c := range distinct {
		t.Run(c.name, func(t *testing.T) {
			if c.left == c.right {
				t.Fatal("ids match")
			}
		})
	}
}

func TestLiteralHunks(t *testing.T) {
	swaps := []names.Swap{{From: "blueprint", To: "starkeep"}}

	t.Run("finds no hunk once the template's names are swapped in", func(t *testing.T) {
		if hunks := LiteralHunks("name = blueprint\n", "name = starkeep\n", swaps); len(hunks) != 0 {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("finds a hunk left after the swap", func(t *testing.T) {
		hunks := LiteralHunks("x = 1\n", "x = 2\n", swaps)

		if len(hunks) != 1 || hunks[0].ID != hunkID([]string{"x = 1"}, []string{"x = 2"}) {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("compares a binary pair whole, never swapping it", func(t *testing.T) {
		hunks := LiteralHunks("blueprint\x00", "starkeep\x00", swaps)

		if len(hunks) != 1 {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("finds no hunk in an identical binary pair", func(t *testing.T) {
		if hunks := LiteralHunks("a\x00", "a\x00", swaps); len(hunks) != 0 {
			t.Fatalf("got %+v", hunks)
		}
	})
}

func TestPatienceAnchorsOnUniqueLines(t *testing.T) {
	template := []string{"func one() {", "  a()", "}", "func two() {", "  b()", "}", "func three() {", "  c()", "}"}
	project := []string{"func one() {", "  a()", "}", "func three() {", "  c()", "}"}

	hunks := hunksOf(patience(template, project), template, project)

	if len(hunks) != 1 || !reflect.DeepEqual(hunks[0].Template, []string{"func two() {", "  b()", "}"}) {
		t.Fatalf("the hunk must hold the removed function whole, got %+v", hunks)
	}
}

func TestPatienceAnchorsOnlyOnALineHeldOnceOnEachSide(t *testing.T) {
	twice, once := []string{"p", "x", "y", "y", "x"}, []string{"q", "x", "y", "y"}
	sides := func(hunks []Hunk) (got [][2][]string) {
		for _, hunk := range hunks {
			got = append(got, [2][]string{hunk.Template, hunk.Project})
		}
		return got
	}
	template := sides(hunksOf(patience(twice, once), twice, once))
	project := sides(hunksOf(patience(once, twice), once, twice))

	if !reflect.DeepEqual(template, [][2][]string{{{"p"}, {"q"}}, {{"x"}, nil}}) || !reflect.DeepEqual(project, [][2][]string{{{"q"}, {"p"}}, {nil, {"x"}}}) {
		t.Fatalf("x held twice on one side must not anchor, got %q and %q", template, project)
	}
}

func TestPatienceKeepsLinesThatMoved(t *testing.T) {
	template, project := []string{"a", "b", "c"}, []string{"c", "b", "a"}

	if kept, made := sidesOf(patience(template, project), template, project); !reflect.DeepEqual(kept, template) || !reflect.DeepEqual(made, project) {
		t.Fatalf("got %q and %q", kept, made)
	}
}

func TestPatienceLimits(t *testing.T) {
	for _, c := range []struct {
		name        string
		size, hunks int
	}{
		{"treats a region past 2,000 lines a side with no unique line as one hunk", 2001, 1},
		{"still diffs a region of exactly 2,000 lines a side", 2000, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			template := make([]string, c.size)
			project := make([]string, c.size)
			for index := range template {
				template[index] = "x"
				project[index] = "y"
			}
			template[1000], project[1000] = "z", "z"
			template[1001], project[1001] = "z", "z"

			if hunks := hunksOf(patience(template, project), template, project); len(hunks) != c.hunks {
				t.Fatalf("got %d hunks, want %d", len(hunks), c.hunks)
			}
		})
	}

	t.Run("treats a region past 2,000 lines on either side alone with no unique line as one hunk", func(t *testing.T) {
		long := make([]string, 2001)
		for index := range long {
			long[index] = "x"
		}
		long[1000], long[1001] = "z", "z"
		short := []string{"y", "z", "z"}

		if hunks := hunksOf(patience(long, short), long, short); len(hunks) != 1 {
			t.Fatalf("a long template gave %d hunks", len(hunks))
		}
		if hunks := hunksOf(patience(short, long), short, long); len(hunks) != 1 {
			t.Fatalf("a long project gave %d hunks", len(hunks))
		}
	})

	t.Run("diffs against an empty side", func(t *testing.T) {
		lines := []string{"a", "b"}

		if hunks := hunksOf(patience(lines, nil), lines, nil); len(hunks) != 1 || len(hunks[0].Template) != 2 {
			t.Fatalf("got %+v", hunks)
		}
		if hunks := hunksOf(patience(nil, lines), nil, lines); len(hunks) != 1 || len(hunks[0].Project) != 2 {
			t.Fatalf("got %+v", hunks)
		}
	})
}

func TestPatienceMatchesALongSuffixQuickly(t *testing.T) {
	template := make([]string, 60000)
	for index := range template {
		template[index] = "line " + strconv.Itoa(index)
	}
	project := append([]string{"changed"}, template[1:]...)
	start := testtree.Spent()

	hunks := hunksOf(patience(template, project), template, project)

	if len(hunks) != 1 || testtree.Spent()-start > 2*time.Second {
		t.Fatalf("got %d hunks in %v", len(hunks), testtree.Spent()-start)
	}
}

func TestLinesOfNeverConfusesContentWithTheMarker(t *testing.T) {
	if reflect.DeepEqual(LinesOf("hello"), LinesOf("hello\n\\ No newline at end of file\n")) {
		t.Fatal("a file holding the marker's text differs from one lacking its final newline")
	}
}

func TestPatienceBoundsItsAnchorWork(t *testing.T) {
	var template, project []string
	for i := range 20000 {
		template = append(template, fmt.Sprintf("x%d", i))
		project = append(project, fmt.Sprintf("x%d", i))
		if i > 0 {
			project = append(project, fmt.Sprintf("x%d", i-1))
		}
	}
	start := testtree.Spent()
	edits := patience(template, project)
	elapsed := testtree.Spent() - start

	// The edits must still rebuild each side, every equal edit must pair the same line, and the one line unique to both sides, the first anchor found, must stay equal.
	anchored := false
	for _, edit := range edits {
		if edit.Op == opEqual && template[edit.Template] != project[edit.Project] {
			t.Fatalf("an equal edit pairs %q with %q", template[edit.Template], project[edit.Project])
		}
		anchored = anchored || edit.Op == opEqual && edit.Template == len(template)-1 && edit.Project == len(project)-2
	}
	if kept, made := sidesOf(edits, template, project); !slices.Equal(kept, template) || !slices.Equal(made, project) || !anchored {
		t.Fatalf("the edits do not rebuild both sides around the unique last line, anchored: %v", anchored)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("diffing 20,000 lines that leave one unique line per level took %v, as if each level rebuilt its anchors over the whole region", elapsed)
	}
}

func TestPatienceBudgetLeavesOrdinaryDiffsAlone(t *testing.T) {
	// Lines held twice anchor only inside the halves the middle line splits them into, each past lcsLimit, so this diff needs anchoring two levels deep.
	var half []string
	for i := range 3000 {
		half = append(half, fmt.Sprintf("a%d", i))
	}
	edited := slices.Concat([]string{"new"}, half[1:2999], []string{"newer"})
	template := slices.Concat(half, []string{"middle"}, half)
	project := slices.Concat(edited, []string{"middle"}, edited)

	// Each half swaps its first and last lines and keeps the rest, around the middle line.
	var want []lineEdit
	for _, at := range []int{0, 3001} {
		want = append(want, lineEdit{opDelete, at, at}, lineEdit{opInsert, at + 1, at})
		for line := at + 1; line < at+2999; line++ {
			want = append(want, lineEdit{opEqual, line, line})
		}
		want = append(want, lineEdit{opDelete, at + 2999, at + 2999}, lineEdit{opInsert, at + 3000, at + 2999})
		if at == 0 {
			want = append(want, lineEdit{opEqual, 3000, 3000})
		}
	}
	if got := patience(template, project); !reflect.DeepEqual(got, want) {
		t.Fatal("a diff needing anchors two levels deep lost them to the anchor budget")
	}
}

func TestPatienceWritesTheSharedTailForward(t *testing.T) {
	var shared []string
	for i := range 10000 {
		shared = append(shared, fmt.Sprintf("s%d", i))
	}
	atHead := func(line string) []string { return append([]string{line}, shared...) }
	atEnd := func(line string) []string { return append(append([]string{}, shared...), line) }
	headTemplate, headProject := atHead("a"), atHead("b")
	endTemplate, endProject := atEnd("a"), atEnd("b")
	// Many runs, so an allocation the runtime makes for itself during a collection in one of them averages away.
	head := testing.AllocsPerRun(100, func() { patience(headTemplate, headProject) })
	end := testing.AllocsPerRun(100, func() { patience(endTemplate, endProject) })
	if head > end {
		t.Errorf("a change at the head of 10,000 shared lines took %v allocations and one at the end %v, as if the shared tail were gathered apart", head, end)
	}
}

func TestHashLinesGathersLinesInOneBuffer(t *testing.T) {
	var lines, short []string
	for i := range 1000 {
		lines = append(lines, fmt.Sprintf("a fairly ordinary line of code number %d", i))
		short = append(short, fmt.Sprintf("s%d", i))
	}
	long := []string{strings.Repeat("x", 1<<20)}
	// The ids that hashing each line on its own gave, so gathering them moves none, for 64 sides too, whose last marker is the first past ASCII.
	for want, sides := range map[string][][]string{"1fce9b0ffdff": {lines}, "642c5bce5926": {short[:3], lines[:2]}, "d8bcf4824ec9": {long}, "559aead08264": {nil}, "0de36b38f492": make([][]string, 64)} {
		if got := hashLines(sides...); got != want {
			t.Fatalf("got id %s, want %s", got, want)
		}
	}
	// Only the digest and the id are allocated, however many lines, short or long, a hash reads.
	for _, sides := range [][]string{lines[:5], lines[:300], lines, short[:5], short[:300], short, long} {
		allocs, bytes := ^uint64(0), ^uint64(0)
		// The counters are the whole process's, so the least of five rounds leaves out what Go's own background work allocates.
		for range 5 {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			for range 20 {
				hashLines(sides)
			}
			runtime.ReadMemStats(&after)
			allocs, bytes = min(allocs, (after.Mallocs-before.Mallocs)/20), min(bytes, (after.TotalAlloc-before.TotalAlloc)/20)
		}
		if allocs > 2 || bytes > 48 {
			t.Errorf("hashing %d lines of %d bytes took %d allocations of %d bytes, as if each line were converted on its own", len(sides), len(sides[0]), allocs, bytes)
		}
	}
}

// LiteralHunks' text path as it was before it compared the swapped template first, kept to show the hunks stay the same and what a pair cost: it took bytes, so each clone stands for a copy it made to have strings.
func literalHunksSplittingAll(template, project string, swaps []names.Swap) []Hunk {
	templateLines := LinesOf(strings.Clone(names.SwapNames(strings.Clone(template), swaps)))
	projectLines := LinesOf(strings.Clone(project))
	return hunksOf(patience(templateLines, projectLines), templateLines, projectLines)
}

func bytesPerRun(run func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 5 {
		run()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / 5
}

func TestLiteralHunksReturnsAtOnceForAMatchingPair(t *testing.T) {
	var text strings.Builder
	for i := range 40000 {
		fmt.Fprintf(&text, "func f%d() int { item := %d; return item }\n", i, i)
	}
	template := text.String()
	swaps := []names.Swap{{From: "item", To: "entry"}}
	// The project matches the template once its names are swapped, and a differing one changes a single line.
	matching := names.SwapNames(template, swaps)
	if matching == template {
		t.Fatal("the swap changed nothing, so the fixture tests no swapping")
	}
	swapped := strings.Replace(matching, "entry := 1;", "entry := -1;", 1)
	size := uint64(len(template))

	for _, project := range []string{matching, swapped} {
		if got, want := LiteralHunks(template, project, swaps), literalHunksSplittingAll(template, project, swaps); !reflect.DeepEqual(got, want) {
			t.Fatalf("the hunks changed: got %d, want %d", len(got), len(want))
		}
	}
	// Swapping the template's names is the floor a matching pair can cost.
	swap := bytesPerRun(func() { names.SwapNames(template, swaps) })
	if spent := bytesPerRun(func() { LiteralHunks(template, matching, swaps) }); spent > swap+size/4 {
		t.Errorf("a matching pair of %d bytes allocated %d bytes against the %d its swap needs, as if it were split and diffed", size, spent, swap)
	}
	if differing, before := bytesPerRun(func() { LiteralHunks(template, swapped, swaps) }), bytesPerRun(func() { literalHunksSplittingAll(template, swapped, swaps) }); differing+size/2 > before {
		t.Errorf("a differing pair of %d bytes allocated %d bytes against %d before, as if the swapped template were still copied again to split it", size, differing, before)
	}
	// Keeping only the first line deletes the rest in one hunk, and keeping every other line deletes one line in each of many; either way the deleted template lines are copied together once, back to back, holding nothing of the swapped buffer.
	var alternate strings.Builder
	for index, line := range strings.SplitAfter(matching, "\n") {
		if index%2 == 0 {
			alternate.WriteString(line)
		}
	}
	for _, project := range []string{matching[:strings.IndexByte(matching, '\n')+1], alternate.String()} {
		got := LiteralHunks(template, project, swaps)
		if want := literalHunksSplittingAll(template, project, swaps); !reflect.DeepEqual(got, want) {
			t.Fatal("the hunks of a deletion changed")
		}
		var next uintptr
		for _, hunk := range got {
			for _, line := range hunk.Template {
				if start := uintptr(unsafe.Pointer(unsafe.StringData(line))); next != 0 && start != next {
					t.Fatal("a deleted template line is not stored after the one before it")
				}
				next = uintptr(unsafe.Pointer(unsafe.StringData(line))) + uintptr(len(line))
			}
		}
		if allocs, before := testing.AllocsPerRun(5, func() { LiteralHunks(template, project, swaps) }), testing.AllocsPerRun(5, func() { literalHunksSplittingAll(template, project, swaps) }); allocs > before+1 {
			t.Errorf("a deletion over %d hunks took %v allocations against %v before", len(got), allocs, before)
		}
		// Copying the deleted lines together costs about the copy splitting no longer makes, so the two stay within a percent.
		if spent, before := bytesPerRun(func() { LiteralHunks(template, project, swaps) }), bytesPerRun(func() { literalHunksSplittingAll(template, project, swaps) }); spent > before+before/100 {
			t.Errorf("a deletion over %d hunks allocated %d bytes against %d before", len(got), spent, before)
		}
	}
}
