//go:build unix

package answers

import (
	"os"
	"path/filepath"
	"strings"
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

func TestWriteAnswersRefusesACopyPathOnTheWayToTheAnswers(t *testing.T) {
	cases := map[string]struct {
		links map[string]string
		file  string
	}{
		"a link named like the copy":                     {map[string]string{"x.answers.toml": ".x.answers.toml.tmp", ".x.answers.toml.tmp": "shared.toml"}, "shared.toml"},
		"a link at the copy's path beside plain answers": {map[string]string{".x.answers.toml.tmp": "elsewhere"}, "x.answers.toml"},
		"the answers named like the copy":                {map[string]string{"x.answers.toml": ".x.answers.toml.tmp"}, ".x.answers.toml.tmp"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := withFolder(t)
			dir := filepath.Join(root, config.Folder)
			if err := os.WriteFile(filepath.Join(dir, c.file), []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			for link, to := range c.links {
				if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
					t.Fatal(err)
				}
			}
			if err := WriteAnswers(root, "x", EmptyAnswers()); err == nil || !strings.Contains(err.Error(), ".x.answers.toml.tmp") {
				t.Fatalf("the write gave %v, want a refusal naming the copy's path", err)
			}
			for link, to := range c.links {
				if got, err := os.Readlink(filepath.Join(dir, link)); err != nil || got != to {
					t.Fatalf("%s links to %q, %v, want %q", link, got, err, to)
				}
			}
			if data, err := os.ReadFile(filepath.Join(dir, c.file)); err != nil || string(data) != "old" {
				t.Fatalf("%s holds %q, %v, want the old answers", c.file, data, err)
			}
		})
	}
}
