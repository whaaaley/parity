package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Lays out a project comparing a.ts with blueprint and ci.yaml with crush, pinned while both templates exist.
func withBoth(t *testing.T, projectA string) place {
	t.Helper()
	parent := t.TempDir()
	files := map[string]string{
		"blueprint/a.ts":             "1\n",
		"crush/ci.yaml":              "x\n",
		"starkeep/a.ts":              projectA,
		"starkeep/ci.yaml":           "x\n",
		"starkeep/tools.config.json": `{ "parity": { "blueprint": { "reference": "../blueprint", "include": ["a.ts"], "secrets": [] }, "crush": { "reference": "../crush", "include": ["ci.yaml"], "secrets": [] } } }`,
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
	return at(t, filepath.Join(parent, "starkeep"))
}

// The same project, pinned, with crush's folder then removed, as a machine without that checkout holds it.
func withoutCrush(t *testing.T, projectA string) place {
	t.Helper()
	where := withBoth(t, projectA)
	if err := os.RemoveAll(filepath.Join(filepath.Dir(where.Root), "crush")); err != nil {
		t.Fatal(err)
	}
	return where
}

func pinnedState(t *testing.T, where place) string {
	t.Helper()
	state, err := os.ReadFile(filepath.Join(stateFolder(where), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(state)
}

func checkOutput(where place, args ...string) (int, string, error) {
	var out bytes.Buffer
	code, err := run(where, append([]string{"check"}, args...), &out)
	return code, out.String(), err
}

func TestCheckSkipMissing(t *testing.T) {
	t.Run("a missing reference is skipped under the flag", func(t *testing.T) {
		where := withoutCrush(t, "1\n")

		code, out, err := checkOutput(where, "--skip-missing")

		if err != nil || code != 0 || !strings.Contains(out, "skipped crush: ../crush not found") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("a missing reference still refuses without the flag", func(t *testing.T) {
		where := withoutCrush(t, "1\n")

		code, _, err := checkOutput(where)

		if err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("a reference that is a file still refuses under the flag", func(t *testing.T) {
		where := withoutCrush(t, "1\n")
		if err := os.WriteFile(filepath.Join(filepath.Dir(where.Root), "crush"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		code, _, err := checkOutput(where, "--skip-missing")

		if err == nil || code != 2 {
			t.Fatalf("got %d, %v", code, err)
		}
	})

	t.Run("a skipped comparison raises no request and changes no pin", func(t *testing.T) {
		where := withoutCrush(t, "1\n")
		before := pinnedState(t, where)

		code, out, err := checkOutput(where, "--skip-missing")

		if ids := requestIDs(t, where); err != nil || code != 0 || len(ids) != 0 || pinnedState(t, where) != before {
			t.Fatalf("got %d, %v, requests %v:\n%s", code, err, ids, out)
		}
	})

	t.Run("a present comparison beside a skipped one is still checked", func(t *testing.T) {
		where := withoutCrush(t, "2\n")

		code, out, err := checkOutput(where, "--skip-missing")

		if err != nil || code != 1 || !strings.Contains(out, "skipped crush") || !strings.Contains(out, "a.ts") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("every comparison skipped passes with no coverage line", func(t *testing.T) {
		where := withoutCrush(t, "1\n")
		if err := os.RemoveAll(filepath.Join(filepath.Dir(where.Root), "blueprint")); err != nil {
			t.Fatal(err)
		}

		code, out, err := checkOutput(where, "--skip-missing")

		if err != nil || code != 0 || strings.Contains(out, "coverage:") || !strings.Contains(out, "skipped blueprint") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("diff still refuses a missing reference", func(t *testing.T) {
		where := withoutCrush(t, "1\n")

		code, _ := attempt(where, "diff", "--against", "crush", "ci.yaml")

		if code != 2 {
			t.Fatalf("got %d", code)
		}
	})

	t.Run("only check takes the flag", func(t *testing.T) {
		where := withBoth(t, "1\n")

		code, stderr := attempt(where, "diff", "--skip-missing", "--against", "blueprint", "a.ts")

		if code != 2 || !strings.Contains(stderr, "skip-missing") {
			t.Fatalf("got %d:\n%s", code, stderr)
		}
	})
}

func TestSkipMissingForms(t *testing.T) {
	t.Run("the flag's assigned form skips like the bare one", func(t *testing.T) {
		where := withoutCrush(t, "1\n")

		code, out, err := checkOutput(where, "--skip-missing=true")

		if err != nil || code != 0 || !strings.Contains(out, "skipped crush") {
			t.Fatalf("got %d, %v:\n%s", code, err, out)
		}
	})

	t.Run("a request raised while a template is missing can still be decided", func(t *testing.T) {
		where := withoutCrush(t, "1\n")
		name := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, name, strings.Replace(readFile(t, name), `"include": ["a.ts"]`, `"include": ["a.ts"], "exclude": []`, 1))
		checkOutput(where, "--skip-missing")
		ids := requestIDs(t, where)
		if len(ids) != 1 {
			t.Fatalf("got requests %v", ids)
		}

		code, stderr := attempt(where, "unlock", ids[0], "reject", "--key", keyOf(t, where, ids[0]))

		if code != 0 {
			t.Fatalf("got %d:\n%s", code, stderr)
		}
	})

	t.Run("a config change to the skipped comparison can still be decided", func(t *testing.T) {
		where := withoutCrush(t, "1\n")
		name := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, name, strings.Replace(readFile(t, name), `"include": ["ci.yaml"]`, `"include": ["ci.yaml"], "exclude": []`, 1))
		checkOutput(where, "--skip-missing")
		ids := requestIDs(t, where)
		if len(ids) != 1 {
			t.Fatalf("got requests %v", ids)
		}

		code, stderr := attempt(where, "unlock", ids[0], "accept", "--key", keyOf(t, where, ids[0]))

		if code != 0 {
			t.Fatalf("got %d:\n%s", code, stderr)
		}
	})
}
