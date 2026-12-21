//go:build unix

package check

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

func TestLoadWorkspaceRefusesWhatItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	files := map[string]string{"a.txt": "a\n", "lib/x.txt": "x\n"}
	root := testtree.Projects(t, files, files)
	comparisonConfig := mustConfig(t, root)
	for _, unreadable := range []string{"../blueprint/lib", "lib", "../blueprint/a.txt", "a.txt", "../blueprint/domains/notes/note.router.ts", "domains/tag/tag.router.ts"} {
		t.Run(unreadable, func(t *testing.T) {
			path := filepath.Join(root, unreadable)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(path, info.Mode().Perm())
			if _, err := LoadWorkspace(root, "blueprint", comparisonConfig, ""); !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("got %v, want a permission error", err)
			}
		})
	}
}
