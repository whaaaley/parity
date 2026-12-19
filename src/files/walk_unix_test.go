//go:build unix

package files

import (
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
