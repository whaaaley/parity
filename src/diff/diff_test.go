package diff

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/names"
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
			if got := LinesOf([]byte(c.content)); !reflect.DeepEqual(got, c.want) {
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
		if hunks := LiteralHunks([]byte("name = blueprint\n"), []byte("name = starkeep\n"), swaps); len(hunks) != 0 {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("finds a hunk left after the swap", func(t *testing.T) {
		hunks := LiteralHunks([]byte("x = 1\n"), []byte("x = 2\n"), swaps)

		if len(hunks) != 1 || hunks[0].ID != hunkID([]string{"x = 1"}, []string{"x = 2"}) {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("compares a binary pair whole, never swapping it", func(t *testing.T) {
		hunks := LiteralHunks([]byte("blueprint\x00"), []byte("starkeep\x00"), swaps)

		if len(hunks) != 1 {
			t.Fatalf("got %+v", hunks)
		}
	})

	t.Run("finds no hunk in an identical binary pair", func(t *testing.T) {
		if hunks := LiteralHunks([]byte("a\x00"), []byte("a\x00"), swaps); len(hunks) != 0 {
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

func TestPatienceLimits(t *testing.T) {
	t.Run("treats a region past 2,000 lines a side with no unique line as one hunk", func(t *testing.T) {
		template := make([]string, 2001)
		project := make([]string, 2001)
		for index := range template {
			template[index] = "x"
			project[index] = "y"
		}
		template[1000], project[1000] = "z", "z"
		template[1001], project[1001] = "z", "z"

		if hunks := hunksOf(patience(template, project), template, project); len(hunks) != 1 {
			t.Fatalf("got %d hunks", len(hunks))
		}
	})

	t.Run("still diffs a region of exactly 2,000 lines a side", func(t *testing.T) {
		template := make([]string, 2000)
		project := make([]string, 2000)
		for index := range template {
			template[index] = "x"
			project[index] = "y"
		}
		template[1000], project[1000] = "z", "z"
		template[1001], project[1001] = "z", "z"

		if hunks := hunksOf(patience(template, project), template, project); len(hunks) != 2 {
			t.Fatalf("got %d hunks", len(hunks))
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
	start := time.Now()

	hunks := hunksOf(patience(template, project), template, project)

	if len(hunks) != 1 || time.Since(start) > 2*time.Second {
		t.Fatalf("got %d hunks in %v", len(hunks), time.Since(start))
	}
}

func TestLinesOfNeverConfusesContentWithTheMarker(t *testing.T) {
	if reflect.DeepEqual(LinesOf([]byte("hello")), LinesOf([]byte("hello\n\\ No newline at end of file\n"))) {
		t.Fatal("a file holding the marker's text differs from one lacking its final newline")
	}
}
