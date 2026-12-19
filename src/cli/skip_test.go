package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Lays out a project comparing a.ts with blueprint and ci.yaml with crush.
func withBoth(t *testing.T, projectA string) string {
	t.Helper()
	parent := t.TempDir()
	files := map[string]string{
		"blueprint/a.ts":                  "1\n",
		"crush/ci.yaml":                   "x\n",
		"starkeep/a.ts":                   projectA,
		"starkeep/ci.yaml":                "x\n",
		"starkeep/.parity/_shared.toml":   "version = 1\nsecrets = []\n",
		"starkeep/.parity/blueprint.toml": "reference = \"../blueprint\"\ninclude = [\"a.ts\"]\n",
		"starkeep/.parity/crush.toml":     "reference = \"../crush\"\ninclude = [\"ci.yaml\"]\n",
	}
	for name, content := range files {
		full := filepath.Join(parent, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(parent, "starkeep")
}

// The same project with crush's folder then removed, as a machine without that checkout holds it.
func withoutCrush(t *testing.T, projectA string) string {
	t.Helper()
	root := withBoth(t, projectA)
	if err := os.RemoveAll(filepath.Join(filepath.Dir(root), "crush")); err != nil {
		t.Fatal(err)
	}
	return root
}

func checkOutput(root string, args ...string) (int, string, error) {
	var out bytes.Buffer
	code, err := run(root, append([]string{"check"}, args...), &out)
	return code, out.String(), err
}

func TestCheckSkipMissing(t *testing.T) {
	t.Run("a missing reference is skipped under the flag", func(t *testing.T) {
		root := withoutCrush(t, "1\n")

		code, out, err := checkOutput(root, "--skip-missing")

		if err != nil || code != 0 || !strings.Contains(out, "skipped crush: ../crush not found") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("a missing reference still refuses without the flag", func(t *testing.T) {
		root := withoutCrush(t, "1\n")

		code, _, err := checkOutput(root)

		if err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("a reference that is a file still refuses under the flag", func(t *testing.T) {
		root := withoutCrush(t, "1\n")
		if err := os.WriteFile(filepath.Join(filepath.Dir(root), "crush"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		code, _, err := checkOutput(root, "--skip-missing")

		if err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("a present comparison beside a skipped one is still checked", func(t *testing.T) {
		root := withoutCrush(t, "2\n")

		code, out, err := checkOutput(root, "--skip-missing")

		if err != nil || code != 1 || !strings.Contains(out, "skipped crush") || !strings.Contains(out, "a.ts") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("every comparison skipped passes with no coverage line", func(t *testing.T) {
		root := withoutCrush(t, "1\n")
		if err := os.RemoveAll(filepath.Join(filepath.Dir(root), "blueprint")); err != nil {
			t.Fatal(err)
		}

		code, out, err := checkOutput(root, "--skip-missing")

		if err != nil || code != 0 || strings.Contains(out, "coverage:") || !strings.Contains(out, "skipped blueprint") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("diff still refuses a missing reference", func(t *testing.T) {
		root := withoutCrush(t, "1\n")

		code, _ := attempt(root, "diff", "--against", "crush", "ci.yaml")

		if code != 2 {
			t.Fatalf("got %d", code)
		}
	})

	t.Run("only check takes the flag", func(t *testing.T) {
		root := withBoth(t, "1\n")

		code, stderr := attempt(root, "diff", "--skip-missing", "--against", "blueprint", "a.ts")

		if code != 2 || !strings.Contains(stderr, "skip-missing") {
			t.Fatalf("got %d:\n%s", code, stderr)
		}
	})
}

func TestSkipMissingForms(t *testing.T) {
	t.Run("the flag's assigned form skips like the bare one", func(t *testing.T) {
		root := withoutCrush(t, "1\n")

		code, out, err := checkOutput(root, "--skip-missing=true")

		if err != nil || code != 0 || !strings.Contains(out, "skipped crush") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})
}
