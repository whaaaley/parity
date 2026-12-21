package files

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

func TestMatches(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"*.json", "package.json", true},
		{"*.json", "services/api/package.json", false},
		{"services/**", "services/api/src/env.ts", true},
		{"services/**/*.ts", "services/env.ts", true},
		{"services/**/*.ts", "services/api/src/env.ts", true},
		{"services/**/*.ts", "services/api/src/env.json", false},
		{"**/node_modules/**", "services/app/node_modules/vue/index.js", true},
		{"**/node_modules/**", "node_modules/vue/index.js", true},
		{"**", "README.md", true},
		{"services/*/src", "services/api/src", true},
		{"services/*/src", "services/api/v1/src", false},
		{"services/**", "servicesx/api", false},
		{"services/**", "services", true},
		{"**/dist/**", "dist", true},
		{"a/**", "a", true},
		{"a/**/**", "a", true},
		{"a/**/b", "a", false},
		{"**/a/b", "a/a/b", true},
		{"a/[b", "a/[b", false},
		{"a/\\*", "a/*", true},
	}
	for _, c := range cases {
		t.Run(c.pattern+" against "+c.path, func(t *testing.T) {
			if got := Matches(c.pattern, c.path); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestReadEntry(t *testing.T) {
	t.Run("reads a file's bytes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "a.txt")
		if err := os.WriteFile(path, []byte("text"), 0o644); err != nil {
			t.Fatal(err)
		}

		entry, err := ReadEntry(path)

		if err != nil || entry.Data != "text" {
			t.Fatalf("got %q, %v", entry.Data, err)
		}
	})

	t.Run("reads a symlink as its target, never the file it points to", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("readme"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("README.md", filepath.Join(root, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}

		entry, err := ReadEntry(filepath.Join(root, "AGENTS.md"))

		if err != nil || entry.Data != "link:README.md" {
			t.Fatalf("got %q, %v", entry.Data, err)
		}
	})
}

func TestReadSizedHoldsNoSpareRoom(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file read at its listed size holds no more than its bytes, where os.ReadFile keeps at least 512 for any file.
	if data, err := readSized(path, 5); err != nil || string(data) != "text\n" || cap(data) != 5 {
		t.Fatalf("got %q with room for %d, %v", data, cap(data), err)
	}
	// A file that grew or shrank since it was listed, or lists no size at all, is still read whole, into no more room than an allocation of its own size takes.
	content := bytes.Repeat([]byte("line\n"), 200)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{0, 900, 100000} {
		if data, err := readSized(path, size); err != nil || !bytes.Equal(data, content) || cap(data) > len(data)+len(data)/8 {
			t.Errorf("listed at %d bytes, got %d bytes with room for %d, %v", size, len(data), cap(data), err)
		}
	}
	if _, err := readSized(filepath.Join(t.TempDir(), "missing"), 1); !os.IsNotExist(err) {
		t.Errorf("a missing file gave %v", err)
	}
	// A read that fails, here of a folder, is an error whether it fails on the listed bytes or on the probe past them.
	for _, size := range []int64{0, 5} {
		if data, err := readSized(t.TempDir(), size); err == nil {
			t.Errorf("reading a folder listed at %d bytes gave %q and no error", size, data)
		}
	}
}

func TestIsBinary(t *testing.T) {
	if !IsBinary("a\x00b") || IsBinary("plain text\n") {
		t.Fatal("a NUL byte marks binary, and text without one is not")
	}
}

func TestParseGitignore(t *testing.T) {
	rules := parseGitignore("sub", []byte("# a comment\n\ndist/\n!keep.log\n/build\n*.log\n"))

	want := []ignoreRule{
		{Folder: "sub", Pattern: "dist", DirOnly: true},
		{Folder: "sub", Pattern: "keep.log", Negated: true},
		{Folder: "sub", Pattern: "build", Anchored: true},
		{Folder: "sub", Pattern: "*.log"},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Fatalf("got %+v", rules)
	}
}

func TestIgnored(t *testing.T) {
	rules := append(parseGitignore("", []byte("*.log\n!keep.log\n/build\ndist/\n")), parseGitignore("sub", []byte("cache\n"))...)
	cases := []struct {
		name  string
		path  string
		isDir bool
		want  bool
	}{
		{"ignores a name matching an unanchored pattern at any depth", "a/b/run.log", false, true},
		{"un-ignores a later negated match", "keep.log", false, false},
		{"ignores an anchored path at its folder", "build", true, true},
		{"leaves an anchored pattern's name alone deeper down", "a/build", true, false},
		{"ignores a folder-only pattern for a folder", "x/dist", true, true},
		{"leaves a folder-only pattern's name alone for a file", "x/dist", false, false},
		{"applies a nested file's rule below its own folder", "sub/cache", true, true},
		{"leaves a nested file's rule out of other folders", "other/cache", true, false},
		{"leaves a path no rule matches", "src/main.ts", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := matchedByRules(rules, c.path, c.isDir); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestWalkFiles(t *testing.T) {
	t.Run("lists the files the ignore files keep, sorted, skipping nested repositories", func(t *testing.T) {
		root := testtree.With(t, map[string]string{
			".gitignore":                "dist/\n",
			"src/a.ts":                  "a",
			"src/.gitignore":            "*.tmp\n",
			"src/b.tmp":                 "b",
			"dist/out.js":               "x",
			"packages/common/.git/HEAD": "ref",
			"packages/common/common.ts": "c",
			".git/HEAD":                 "ref",
		})

		files, _, err := WalkFiles(root, nil)

		want := []string{".gitignore", "src/.gitignore", "src/a.ts"}
		if err != nil || !reflect.DeepEqual(files, want) {
			t.Fatalf("got %v, %v", files, err)
		}
	})

	t.Run("lists a symlink as a file, never following it", func(t *testing.T) {
		root := testtree.With(t, map[string]string{"README.md": "readme"})
		if err := os.Symlink("README.md", filepath.Join(root, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}

		files, _, err := WalkFiles(root, nil)

		if err != nil || !reflect.DeepEqual(files, []string{"AGENTS.md", "README.md"}) {
			t.Fatalf("got %v, %v", files, err)
		}
	})

	t.Run("lists nothing for an empty folder", func(t *testing.T) {
		files, _, err := WalkFiles(t.TempDir(), nil)

		if err != nil || len(files) != 0 {
			t.Fatalf("got %v, %v", files, err)
		}
	})
}

func TestWalkFilesNeverReincludesBelowAnIgnoredFolder(t *testing.T) {
	root := testtree.With(t, map[string]string{".gitignore": "logs/\n!logs/keep.txt\n", "logs/keep.txt": "k", "logs/deep/keep.txt": "k", "private/open.txt": "o", "a.ts": "a"})

	files, folders, err := WalkFiles(root, []string{"private/", "!private/open.txt"})

	if err != nil || !reflect.DeepEqual(files, []string{".gitignore", "a.ts"}) || len(folders) != 0 {
		t.Fatalf("neither an ignored nor a secret folder is entered, got %v, %v, %v", files, folders, err)
	}
}

func TestWalkFilesSkipsSubmodules(t *testing.T) {
	root := testtree.With(t, map[string]string{"a.ts": "a", "packages/common/.git": "gitdir: ../../.git/modules/common\n", "packages/common/common.ts": "c"})

	files, _, err := WalkFiles(root, nil)

	if err != nil || !reflect.DeepEqual(files, []string{"a.ts"}) {
		t.Fatalf("a folder holding a .git file is another repository, got %v, %v", files, err)
	}
}

func TestIgnoredFollowsGit(t *testing.T) {
	rules := parseGitignore("", []byte("docs/build\nsrc/**/gen\nlogs/\n!logs/keep.txt\n"))
	cases := []struct {
		name  string
		path  string
		isDir bool
		want  bool
	}{
		{"anchors a pattern holding a slash in its middle", "docs/build", true, true},
		{"leaves that pattern's name alone deeper down", "a/docs/build", true, false},
		{"matches a ** inside a pattern", "src/a/b/gen", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := matchedByRules(rules, c.path, c.isDir); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

var envSecrets = []string{".env", ".env.*", ".dev.vars", ".dev.vars.*", "!*.example"}

func TestWalkFilesLeavesOutSecrets(t *testing.T) {
	root := testtree.With(t, map[string]string{
		".env":                           "SECRET=1",
		".env.local":                     "SECRET=1",
		"services/api/.dev.vars":         "SECRET=1",
		".env.example":                   "SECRET=",
		"services/api/.dev.vars.example": "SECRET=",
		".envrc":                         "use flake",
	})

	files, _, err := WalkFiles(root, envSecrets)

	want := []string{".env.example", ".envrc", "services/api/.dev.vars.example"}
	if err != nil || !reflect.DeepEqual(files, want) {
		t.Fatalf("the secrets list leaves out what it names and keeps what it negates, got %v, %v", files, err)
	}
}

func TestWalkFilesKeepsASecretNoListNames(t *testing.T) {
	root := testtree.With(t, map[string]string{".env": "SECRET=1"})

	files, _, err := WalkFiles(root, nil)

	if err != nil || !reflect.DeepEqual(files, []string{".env"}) {
		t.Fatalf("a file is a secret only by the config, got %v, %v", files, err)
	}
}

func TestParseGitignoreReadsEscapes(t *testing.T) {
	rules := parseGitignore("", []byte("\\#notes\n\\!bang\n"))

	if !matchedByRules(rules, "#notes", false) || !matchedByRules(rules, "!bang", false) {
		t.Fatalf("a leading backslash makes # and ! literal, got %+v", rules)
	}
}

func TestWalkFilesNeverFollowsAGitignoreSymlink(t *testing.T) {
	outside := testtree.With(t, map[string]string{"rules": "a.ts\n"})
	root := testtree.With(t, map[string]string{"a.ts": "a"})
	if err := os.Symlink(filepath.Join(outside, "rules"), filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}

	files, _, err := WalkFiles(root, nil)

	if err != nil || !slices.Contains(files, "a.ts") {
		t.Fatalf("a .gitignore that is a symlink is never read, got %v, %v", files, err)
	}
}

func TestWalkFilesNeverReadsASecretGitignore(t *testing.T) {
	root := testtree.With(t, map[string]string{".gitignore": "a.ts\n", "a.ts": "a"})

	files, _, err := WalkFiles(root, []string{".gitignore"})

	if err != nil || !slices.Contains(files, "a.ts") {
		t.Fatalf("a .gitignore the secrets name is never read, got %v, %v", files, err)
	}
}

func TestWalkFilesSkipsAGitFile(t *testing.T) {
	root := testtree.With(t, map[string]string{".git": "gitdir: ../../.git/modules/components\n", "a.ts": "a"})

	files, _, err := WalkFiles(root, nil)

	if err != nil || !reflect.DeepEqual(files, []string{"a.ts"}) {
		t.Fatalf("a submodule's .git file is git's own, never compared, got %v, %v", files, err)
	}
}

func TestReadEntryTellsWhetherTheOwnerMayRunAFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps no executable bit")
	}
	name := filepath.Join(t.TempDir(), "run")
	if err := os.WriteFile(name, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for mode, want := range map[os.FileMode]bool{0o755: true, 0o744: true, 0o644: false, 0o655: false} {
		if err := os.Chmod(name, mode); err != nil {
			t.Fatal(err)
		}
		if entry, err := ReadEntry(name); err != nil || entry.Executable != want {
			t.Errorf("mode %o reads as executable %v, %v, want %v", mode, entry.Executable, err, want)
		}
	}
}

func TestWalkFilesFollowsASymlinkedRootAlone(t *testing.T) {
	root := t.TempDir()
	writeIgnoreFixture(t, root, "template/src/a.ts", "x\n")
	writeIgnoreFixture(t, root, "elsewhere/b.ts", "x\n")
	if err := os.Symlink("template", filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink("../elsewhere", filepath.Join(root, "template", "inner")); err != nil {
		t.Fatal(err)
	}

	got, _, err := WalkFiles(filepath.Join(root, "link"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"inner", "src/a.ts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
