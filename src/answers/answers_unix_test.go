//go:build unix

package answers

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/whaaaley/parity/src/config"
)

func TestWriteAnswersKeepsAModeTheUmaskWouldMask(t *testing.T) {
	root := withFolder(t)
	file := filepath.Join(root, config.AnswersFile("x"))
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o666); err != nil {
		t.Fatal(err)
	}
	defer syscall.Umask(syscall.Umask(0o022))
	if err := WriteAnswers(root, "x", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o666 {
		t.Fatalf("the rewritten file should keep 0666, got %v, %v", info, err)
	}
}
