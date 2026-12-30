//go:build unix

package cli

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/testtree"
)

func TestNoCommandWaitsOnAPipeInTheFolder(t *testing.T) {
	commands := map[string]func(root string) error{
		"check":    func(root string) error { _, err := runCheck(root, nil, io.Discard); return err },
		"diff":     func(root string) error { _, err := runDiff(root, []string{"a.ts"}, io.Discard); return err },
		"coverage": func(root string) error { _, err := runCoverage(root, nil, io.Discard); return err },
		"answer": func(root string) error {
			_, err := runAnswer(root, []string{"a.ts", "abc", "--verdict", "align", "--why", "r"}, io.Discard)
			return err
		},
		"forget": func(root string) error { _, err := runForget(root, []string{"a.ts"}, io.Discard); return err },
	}
	replace := func(t *testing.T, file string, linked bool) string {
		root := testtree.With(t, map[string]string{
			"template/a.ts":        "1\n",
			"a.ts":                 "2\n",
			".parity/_shared.toml": "version = 1\ninclude = [\"**\"]\nsecrets = []\n",
			".parity/x.toml":       "reference = \"template\"\n",
		})
		target := filepath.Join(root, file)
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		pipe := target
		if linked {
			pipe = filepath.Join(t.TempDir(), "pipe")
			if err := os.Symlink(pipe, target); err != nil {
				t.Fatal(err)
			}
		}
		if err := syscall.Mkfifo(pipe, 0o644); err != nil {
			t.Skipf("no named pipe here: %v", err)
		}
		return root
	}

	for _, file := range []string{".parity", ".parity/_shared.toml", ".parity/x.toml", ".parity/x.answers.toml"} {
		for _, linked := range []bool{false, true} {
			for name, run := range commands {
				want := file + ": is a pipe, socket or device"
				if file == ".parity" {
					want = ".parity/_shared.toml: "
				}
				root := replace(t, file, linked)
				done := make(chan error, 1)
				go func() { done <- run(root) }()

				select {
				case err := <-done:
					if err == nil || !strings.HasPrefix(err.Error(), want) {
						t.Errorf("%s on %s, linked %v, gives %v, want %q", name, file, linked, err, want)
					}
				case <-time.After(10 * time.Second):
					t.Fatalf("%s waits on %s, linked %v", name, file, linked)
				}
			}
		}
	}
}

func TestAConfigLinkedToAFileStillReads(t *testing.T) {
	root := testtree.With(t, map[string]string{
		"template/a.ts":  "1\n",
		"a.ts":           "1\n",
		"shared.toml":    "version = 1\ninclude = [\"a.ts\"]\nsecrets = []\n",
		".parity/x.toml": "reference = \"template\"\n",
	})
	if err := os.Symlink("../shared.toml", filepath.Join(root, ".parity/_shared.toml")); err != nil {
		t.Fatal(err)
	}

	code, err := runCheck(root, nil, io.Discard)

	if code != 0 || err != nil {
		t.Fatalf("got %d, %v", code, err)
	}
}

func TestDiffRefusesAOneSidedFileItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "c.ts": "only\n"})
	if err := os.Chmod(filepath.Join(root, "c.ts"), 0); err != nil {
		t.Fatal(err)
	}

	if code, err := runDiff(root, []string{"c.ts"}, io.Discard); code != 2 || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("got %d, %v; want 2 and the read error", code, err)
	}
}

func TestAnswerAndForgetRefuseAFolderTheyCannotWrite(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes every folder")
	}
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n", "b.ts": "x\n", "c.ts": "y\n", ".parity/old.answers.toml": ""})
	if code, err := runAnswer(root, []string{"b.ts", "--verdict", "align", "--why", "w"}, io.Discard); code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	folder := filepath.Join(root, ".parity")
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o755) })

	for _, args := range [][]string{{"answer", "c.ts", "--verdict", "align", "--why", "w"}, {"forget", "b.ts"}, {"forget", "--against", "old"}} {
		if code, err := run(root, args, io.Discard); code != 2 || !errors.Is(err, fs.ErrPermission) {
			t.Errorf("parity %q gave %d, %v; want 2 and the write error", args, code, err)
		}
	}
}
