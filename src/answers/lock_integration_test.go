package answers

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/whaaaley/parity/src/config"
)

func TestLockKeepsEveryConcurrentAnswer(t *testing.T) {
	root := withFolder(t)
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
	root := withFolder(t)
	if err := os.WriteFile(filepath.Join(root, config.Folder, ".x.answers.toml.tmp"), []byte("[files"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteAnswers(root, "x", EmptyAnswers()); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Join(root, config.Folder))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "x.answers.toml" {
		t.Fatalf("only x.answers.toml should stand, got %v", entries)
	}
}

func TestWriteAnswersKeepsASymlinkAndTheFilesMode(t *testing.T) {
	root, elsewhere := withFolder(t), t.TempDir()
	target := filepath.Join(elsewhere, "shared.toml")
	if err := os.WriteFile(target, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, config.AnswersFile("x"))
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	// Windows gives a file it can write to the mode 0666, whatever mode it was made with.
	made, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	recorded := EmptyAnswers()
	recorded.Files["a.ts"] = map[string][]Answer{WholeFileID: {{Why: "r", Verdict: VerdictAlign}}}
	if err := WriteAnswers(root, "x", recorded); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlink should stand, got %v, %v", info, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode() != made.Mode() || info.Size() == 0 {
		t.Fatalf("the file it points to should hold the answers under its own mode, got %v, %v", info, err)
	}
}
