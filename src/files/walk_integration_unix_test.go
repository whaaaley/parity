//go:build unix

package files

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestWalkFilesPassesOverPipesAndSockets(t *testing.T) {
	root := t.TempDir()
	writeIgnoreFixture(t, root, "kept", "x\n")
	if err := os.Symlink("kept", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pipe", ".gitignore"} {
		if err := syscall.Mkfifo(filepath.Join(root, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A socket's path has a short limit, so it is made from inside the folder.
	t.Chdir(root)
	socket, err := net.Listen("unix", "socket")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()

	got, _, err := WalkFiles(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"kept", "link"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWalkFilesRefusesAnIgnoreFileItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	writeIgnoreFixture(t, root, "sub/.gitignore", "hidden\n")
	if err := os.Chmod(filepath.Join(root, "sub", ".gitignore"), 0); err != nil {
		t.Fatal(err)
	}

	if _, _, err := WalkFiles(root, nil); err == nil || !strings.Contains(err.Error(), filepath.Join("sub", ".gitignore")) {
		t.Fatalf("the refusal should name the file, got %v", err)
	}
	if _, _, err := WalkFiles(root, []string{".gitignore"}); err != nil {
		t.Fatalf("an ignore file the secrets name is never read, so it is not refused, got %v", err)
	}
}

func TestAFileOrFolderParityCannotReadIsRefused(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	writeIgnoreFixture(t, root, "sub/a.ts", "x\n")
	writeIgnoreFixture(t, root, "b.ts", "y\n")
	for _, name := range []string{"sub", "b.ts"} {
		if err := os.Chmod(filepath.Join(root, name), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(root, name), 0o755) })
	}

	if _, _, err := WalkFiles(root, nil); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a folder the walk cannot read gave %v", err)
	}
	if _, _, err := WalkFiles(filepath.Join(root, "sub", "inner"), nil); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a root below a folder parity cannot search gave %v", err)
	}
	if _, err := ReadEntry(filepath.Join(root, "b.ts")); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a file parity cannot read gave %v", err)
	}
	if _, err := ReadEntry(filepath.Join(root, "absent.ts")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file gave %v", err)
	}
}
