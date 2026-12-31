package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

// Adds lines to the top of a config file, above any table it opens.
func configure(t *testing.T, root, file, lines string) {
	t.Helper()
	name := filepath.Join(root, ".parity", file)
	writeFile(t, name, lines+"\n"+readFile(t, name))
}

// A project whose a.ts shares 2 of 5 lines with its template's, b.ts 4 of 5 and c.ts all of them.
func driftedProject(t *testing.T) string {
	t.Helper()
	return testtree.Projects(t,
		map[string]string{"a.ts": "1\n2\n3\n4\n5\n", "b.ts": "1\n2\n3\n4\n5\n", "c.ts": "1\n"},
		map[string]string{"a.ts": "1\n2\nx\ny\nz\n", "b.ts": "1\n2\n3\n4\nx\n", "c.ts": "1\n"},
	)
}

// Runs one command and returns its exit code and all it prints, a refusal last.
func everything(root string, args ...string) (int, string) {
	var text bytes.Buffer
	code, err := run(root, args, &text)
	if err != nil {
		writeRefusal(&text, err)
	}
	return code, text.String()
}

func answerAll(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if code, text := everything(root, "answer", path, "--every-hunk", "--verdict", "project", "--why", "ours", "--behavior", "it counts its own way"); code != 0 {
			t.Fatalf("answering %s got %d:\n%s", path, code, text)
		}
	}
}

func TestCheckFailsAFileThatSharesTooLittle(t *testing.T) {
	const listed = "shares too little (1)\n  a.ts: 40% of both sides' lines, and least_shared is 50%\n"

	for _, file := range []string{"_shared.toml", "blueprint.toml"} {
		t.Run("though every difference is answered, with the setting in "+file, func(t *testing.T) {
			root := driftedProject(t)
			answerAll(t, root, "a.ts", "b.ts")
			configure(t, root, file, "least_shared = 50")

			code, text := everything(root, "check")

			if code != 1 || !strings.Contains(text, listed) || strings.Contains(text, "every difference is explained") || strings.Contains(text, "  b.ts") {
				t.Fatalf("got %d:\n%s", code, text)
			}
		})
	}

	t.Run("and passes at the limit itself", func(t *testing.T) {
		root := driftedProject(t)
		answerAll(t, root, "a.ts", "b.ts")
		configure(t, root, "_shared.toml", "least_shared = 40")

		if code, text := everything(root, "check"); code != 0 || strings.Contains(text, "shares too little") {
			t.Fatalf("got %d:\n%s", code, text)
		}
	})

	t.Run("and a comparison's own number replaces the shared one", func(t *testing.T) {
		root := driftedProject(t)
		answerAll(t, root, "a.ts", "b.ts")
		configure(t, root, "_shared.toml", "least_shared = 90")
		configure(t, root, "blueprint.toml", "least_shared = 0")

		if code, text := everything(root, "check"); code != 0 {
			t.Fatalf("got %d:\n%s", code, text)
		}
	})

	t.Run("and a check of some paths lists only those", func(t *testing.T) {
		root := driftedProject(t)
		answerAll(t, root, "a.ts", "b.ts")
		configure(t, root, "_shared.toml", "least_shared = 50")

		if code, text := everything(root, "check", "b.ts"); code != 0 {
			t.Fatalf("b.ts got %d:\n%s", code, text)
		}
		if code, text := everything(root, "check", "a.ts"); code != 1 || !strings.Contains(text, listed) {
			t.Fatalf("a.ts got %d:\n%s", code, text)
		}
	})

	t.Run("and the step to take comes before any other finding's", func(t *testing.T) {
		root := driftedProject(t)
		configure(t, root, "_shared.toml", "least_shared = 50")

		code, text := everything(root, "check")

		if code != 1 || !strings.HasPrefix(text, listed) {
			t.Fatalf("got %d:\n%s", code, text)
		}
		endsWithBlock(t, text, "hint: an answer doesn't change how much a file shares", skillLine, "next: run parity diff a.ts, then bring the file closer to its template, or ask the maintainer whether to compare it at all")
	})
}

func TestAFileHasALimitOfItsOwn(t *testing.T) {
	for _, c := range []struct {
		name, lines, want string
		code              int
	}{
		{"lower than the shared one", `least_shared = 50
limits = [{ path = "a.ts", least_shared = 30, why = "Counts in its own way" }]`, "", 0},
		{"that fails it too", `least_shared = 0
limits = [{ path = "a.ts", least_shared = 41, why = "Counts in its own way" }]`, "  a.ts: 40% of both sides' lines, and its own limit is 41%: Counts in its own way\n", 1},
		{"with no number for the rest", `limits = [{ path = "a.ts", least_shared = 41, why = "Counts in its own way" }]`, "shares too little (1)\n", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := driftedProject(t)
			answerAll(t, root, "a.ts", "b.ts")
			configure(t, root, "blueprint.toml", c.lines)

			code, text := everything(root, "check")

			if code != c.code || !strings.Contains(text, c.want) || c.code == 0 && strings.Contains(text, "shares too little") {
				t.Fatalf("got %d:\n%s", code, text)
			}
		})
	}
}

func TestOneChangedLineNeverSharesTooLittle(t *testing.T) {
	root := testtree.Projects(t,
		map[string]string{"one.txt": "22\n", "logo.png": "a\x00b", "two.txt": "1\n2\n", "bare.txt": "1"},
		map[string]string{"one.txt": "24\n", "logo.png": "a\x00c", "two.txt": "3\n4\n", "bare.txt": "2"},
	)
	answerAll(t, root, "one.txt", "logo.png", "two.txt", "bare.txt")
	configure(t, root, "_shared.toml", "least_shared = 100")

	code, text := everything(root, "check")

	if code != 1 || !strings.Contains(text, "shares too little (1)\n  two.txt: 0% of both sides' lines, and least_shared is 100%\n") {
		t.Fatalf("got %d:\n%s", code, text)
	}
}

func TestCoverageListsEachShareLowestFirst(t *testing.T) {
	const listed = "shares (3)\n  40% a.ts\n  80% b.ts\n  100% c.ts\n"

	for _, lines := range []string{"least_shared = 50", "least_shared = 0"} {
		t.Run("with "+lines, func(t *testing.T) {
			root := driftedProject(t)
			configure(t, root, "_shared.toml", lines)

			code, text := everything(root, "coverage")

			if code != 0 || !strings.HasPrefix(text, listed) {
				t.Fatalf("got %d:\n%s", code, text)
			}
		})
	}

	t.Run("with limits alone", func(t *testing.T) {
		root := driftedProject(t)
		configure(t, root, "blueprint.toml", `limits = [{ path = "a.ts", least_shared = 30, why = "Counts in its own way" }]`)

		if code, text := everything(root, "coverage"); code != 0 || !strings.HasPrefix(text, listed) {
			t.Fatalf("got %d:\n%s", code, text)
		}
	})

	t.Run("and names the comparison when there are several", func(t *testing.T) {
		root := twoComparisons(t, "2\n", "x\n")
		configure(t, root, "_shared.toml", "least_shared = 0")

		code, text := everything(root, "coverage")

		if code != 0 || !strings.Contains(text, "  0% a.ts against blueprint\n") || !strings.Contains(text, "  100% ci.yaml against crush\n") {
			t.Fatalf("got %d:\n%s", code, text)
		}
	})

	t.Run("and never names a file another comparison keeps secret", func(t *testing.T) {
		root := twoComparisons(t, "2\n", "x\n")
		configure(t, root, "_shared.toml", "least_shared = 0")
		configure(t, root, "crush.toml", `secrets = ["a.ts"]`)

		if code, text := everything(root, "coverage"); code != 0 || strings.Contains(text, "a.ts") {
			t.Fatalf("got %d:\n%s", code, text)
		}
	})
}

func TestWithoutALeastShareNothingChanges(t *testing.T) {
	root := driftedProject(t)
	answerAll(t, root, "a.ts", "b.ts")

	code, text := everything(root, "check")
	if code != 0 || !strings.HasPrefix(text, "every difference is explained\ncoverage: ") {
		t.Errorf("check got %d:\n%s", code, text)
	}
	if code, text := everything(root, "coverage"); code != 0 || strings.Contains(text, "shares") || strings.Contains(text, "a.ts") {
		t.Errorf("coverage got %d:\n%s", code, text)
	}
}

func TestALeastShareIsRefused(t *testing.T) {
	const why = `, why = "Counts in its own way" }`
	for _, c := range []struct{ name, file, lines, want string }{
		{"above 100", "_shared.toml", "least_shared = 101", ".parity/_shared.toml: least_shared is 101, and needs a whole number from 0 to 100"},
		{"below 0", "blueprint.toml", "least_shared = -1", ".parity/blueprint.toml: least_shared is -1, and needs a whole number from 0 to 100"},
		{"with limits in the shared file", "_shared.toml", "limits = []", `the key "limits", which parity does not know`},
		{"with a limit that names no file", "blueprint.toml", "limits = [{ least_shared = 10" + why + "]", "a limits entry has no path"},
		{"with a limit for a glob", "blueprint.toml", `limits = [{ path = "*.ts", least_shared = 10` + why + "]", `the limits entry "*.ts" needs one file's path`},
		{"with a limit without its number", "blueprint.toml", `limits = [{ path = "a.ts"` + why + "]", "the limits entry a.ts has no least_shared"},
		{"with a limit above 100", "blueprint.toml", `limits = [{ path = "a.ts", least_shared = 101` + why + "]", "the limits entry a.ts: least_shared is 101"},
		{"with a limit without a reason", "blueprint.toml", `limits = [{ path = "a.ts", least_shared = 10 }]`, "the limits entry a.ts needs a why"},
		{"with a reason that is too long", "blueprint.toml", `limits = [{ path = "a.ts", least_shared = 10, why = "` + strings.Repeat("a", 161) + `" }]`, "the limits entry a.ts needs a why"},
		{"with two limits for one file", "blueprint.toml", `limits = [{ path = "a.ts", least_shared = 10` + why + `, { path = "a.ts", least_shared = 20` + why + "]", "two limits entries name a.ts"},
		{"with a limit for a file only one side has", "blueprint.toml", `limits = [{ path = "gone.ts", least_shared = 10` + why + "]", ".parity/blueprint.toml: the limits entry gone.ts names no file that is compared line by line"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := driftedProject(t)
			configure(t, root, c.file, c.lines)

			if code, text := everything(root, "check"); code != 2 || !strings.Contains(text, c.want) {
				t.Fatalf("got %d:\n%s", code, text)
			}
		})
	}
}

func TestADriftedSymlinkIsOneLine(t *testing.T) {
	root := driftedProject(t)
	for _, link := range [][2]string{{filepath.Join(root, "link"), "c.ts"}, {filepath.Join(root, "..", "blueprint", "link"), "b.ts"}} {
		if err := os.Symlink(link[1], link[0]); err != nil {
			t.Skip("this system makes no symlinks here")
		}
	}
	answerAll(t, root, "a.ts", "b.ts", "link")
	configure(t, root, "_shared.toml", "least_shared = 40")

	if code, text := everything(root, "check"); code != 0 {
		t.Fatalf("got %d:\n%s", code, text)
	}
}
