package answers

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLockKeepsEveryConcurrentAnswer(t *testing.T) {
	root := t.TempDir()
	if err := WriteAnswers(root, "x", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}

	const writers = 20
	var group sync.WaitGroup
	for writer := range writers {
		group.Go(func() {
			unlock, err := Lock(root)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			recorded, err := ReadAnswers(root, "x")
			if err != nil {
				t.Error(err)
				return
			}
			recorded.Files[fmt.Sprintf("f%d", writer)] = map[string][]Answer{WholeFileID: {{Why: "r", Verdict: VerdictAlign}}}
			if err := WriteAnswers(root, "x", recorded); err != nil {
				t.Error(err)
			}
		})
		// A reader takes no lock, so it must always find a whole file.
		group.Go(func() {
			if _, err := ReadAnswers(root, "x"); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	recorded, err := ReadAnswers(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(recorded.Files) != writers {
		t.Fatalf("%d of %d answers were kept", len(recorded.Files), writers)
	}
}

func TestWriteAnswersClearsACopyAKilledWriterLeft(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, answersCopy), []byte("version = "), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteAnswers(root, "x", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != answersFile {
		t.Fatalf("only %s should stand, got %v", answersFile, entries)
	}
}

func TestWriteAnswersKeepsASymlinkAndTheFilesMode(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	target := filepath.Join(elsewhere, "shared.toml")
	if err := os.WriteFile(target, []byte("version = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, answersFile)
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := WriteAnswers(root, "x", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlink should stand, got %v, %v", info, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o600 || info.Size() <= int64(len("version = 1\n")) {
		t.Fatalf("the file it points to should hold the answers under its own mode, got %v, %v", info, err)
	}
}
