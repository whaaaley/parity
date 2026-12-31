package files

import (
	"io/fs"
	"slices"
	"testing"
)

func TestWalkKeepsWhatNoRuleLeavesOut(t *testing.T) {
	kept := newWalk([]string{".env", "private/"})
	for name, want := range map[string]bool{".": true, "src": true, "private": false, ".git": false} {
		if got := kept.addFolder(name, false); got != want {
			t.Errorf("%s: entered %v, want %v", name, got, want)
		}
	}
	if kept.addFolder("submodule", true) {
		t.Error("another repository was entered")
	}
	kept.addIgnore(".", []byte("\ufeff*.log\n"))
	kept.addIgnore("src", []byte("/gen.go\n"))
	for _, name := range []string{"src/main.go", "src/gen.go", "a.log", ".env", "gen.go", "sub/.git"} {
		kept.addFile(name, 0)
	}
	kept.addFile("link", fs.ModeSymlink)
	kept.addFile("pipe", fs.ModeNamedPipe)
	files, folders := kept.sorted()
	if want := []string{"gen.go", "link", "src/main.go"}; !slices.Equal(files, want) || !slices.Equal(folders, []string{"src"}) {
		t.Fatalf("got %q and %q, want %q", files, folders, want)
	}
}

func TestWalkNeverReadsAnIgnoreFileTheSecretsName(t *testing.T) {
	kept := newWalk([]string{"sub/.gitignore"})
	if !kept.mayReadIgnore(".") || kept.mayReadIgnore("sub") {
		t.Fatal("only sub's .gitignore is secret")
	}
}
