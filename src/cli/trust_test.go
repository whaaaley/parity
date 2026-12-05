package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/testtree"
)

// A project with one differing file and one answer recorded for it, so its state pins one answer.
func answeredProject(t *testing.T) (place, string) {
	t.Helper()
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "b.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "2\n"})
	where := at(root)
	id := hunkID(t, root, "a.ts")
	if code, err := run(where, []string{"answer", "a.ts", id, "--verdict", "align", "--why", "copy it"}, &bytes.Buffer{}); err != nil || code != 0 {
		t.Fatalf("answer: got %d, %v", code, err)
	}
	return where, id
}

func stateFolder(where place) string {
	return filepath.Join(where.StateHome, "parity", strings.TrimPrefix(where.Root, "/"))
}

func requestFolder(where place) string {
	return filepath.Join(where.StateHome, "saga", "unlock", strings.TrimPrefix(where.Root, "/"), "parity")
}

func requestIDs(t *testing.T, where place) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(requestFolder(where), "*.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, name := range names {
		ids = append(ids, strings.TrimSuffix(filepath.Base(name), ".toml"))
	}
	return ids
}

func onlyRequest(t *testing.T, where place) string {
	t.Helper()
	ids := requestIDs(t, where)
	if len(ids) != 1 {
		t.Fatalf("want one request, got %v", ids)
	}
	return ids[0]
}

func keyOf(t *testing.T, where place, id string) string {
	t.Helper()
	key, err := os.ReadFile(filepath.Join(requestFolder(where), id+".key"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(key))
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Runs one command and returns its exit code and what it prints on standard error.
func attempt(where place, args ...string) (int, string) {
	var stderr bytes.Buffer
	code, err := run(where, args, &bytes.Buffer{})
	if err != nil {
		writeRefusal(&stderr, err)
	}
	return code, stderr.String()
}

// Rewrites the recorded answer for a.ts by hand, as an agent editing parity.answers.json would.
func editAnswerByHand(t *testing.T, where place, from, to string) {
	t.Helper()
	name := filepath.Join(where.Root, "parity.answers.json")
	content := readFile(t, name)
	if !strings.Contains(content, from) {
		t.Fatalf("%s holds no %q:\n%s", name, from, content)
	}
	writeFile(t, name, strings.Replace(content, from, to, 1))
}

var hexKeyPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestSign(t *testing.T) {
	t.Run("keeps a secret and signed state in the project's state folder", func(t *testing.T) {
		where, _ := answeredProject(t)

		info, err := os.Stat(filepath.Join(stateFolder(where), "secret"))

		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("want a secret only the user reads, got %v, %v", info, err)
		}
		if _, err := os.Stat(filepath.Join(stateFolder(where), "state.json")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("refuses with no state folder in the environment", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})

		code, text := attempt(place{Root: root}, "check")

		if code != 2 || !strings.Contains(text, "XDG_STATE_HOME") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses a state folder it cannot write, naming it", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
		blocked := filepath.Join(t.TempDir(), "blocked")
		writeFile(t, blocked, "a file, not a folder\n")

		code, text := attempt(place{Root: root, StateHome: blocked}, "check")

		if code != 2 || !strings.Contains(text, blocked) {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses state edited by hand", func(t *testing.T) {
		where, _ := answeredProject(t)
		state := filepath.Join(stateFolder(where), "state.json")
		writeFile(t, state, strings.Replace(readFile(t, state), "copy it", "copy that", 1)+" ")

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity state for "+where.Root+" was changed outside parity\n") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses state removed beside its secret and raises a request", func(t *testing.T) {
		where, _ := answeredProject(t)
		if err := os.Remove(filepath.Join(stateFolder(where), "state.json")); err != nil {
			t.Fatal(err)
		}

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity state for "+where.Root+" was removed outside parity") {
			t.Fatalf("got %d, %s", code, text)
		}
		id := onlyRequest(t, where)
		if !strings.Contains(readFile(t, filepath.Join(requestFolder(where), id+".toml")), `kind = "state-removed"`) {
			t.Fatal("want a state-removed request")
		}
	})
}

func TestPin(t *testing.T) {
	t.Run("lets parity's own commands change what they pinned", func(t *testing.T) {
		where, id := answeredProject(t)

		if code, text := attempt(where, "forget", "a.ts", id); code != 0 {
			t.Fatalf("forget: got %d, %s", code, text)
		}
		if code, text := attempt(where, "check"); code == 2 {
			t.Fatalf("check after forget: %s", text)
		}
	})

	t.Run("refuses an answer changed by hand, naming the file and entry", func(t *testing.T) {
		where, id := answeredProject(t)
		editAnswerByHand(t, where, `"verdict": "align"`, `"verdict": "project", "behavior": "x"`)

		code, text := attempt(where, "check")

		want := "parity.answers.json: answer a.ts " + id + " changed outside parity answer"
		if code != 2 || !strings.HasPrefix(text, want) {
			t.Fatalf("got %d, %s", code, text)
		}
		if !strings.Contains(text, "next: wait for the user's decision on request "+onlyRequest(t, where)) {
			t.Fatalf("want the request named, got %s", text)
		}
	})

	t.Run("refuses an answer added by hand", func(t *testing.T) {
		where, _ := answeredProject(t)
		other := hunkID(t, where.Root, "b.ts")
		editAnswerByHand(t, where, `"files": {`, `"files": {"b.ts":{"`+other+`":[{"why":"keep","verdict":"align"}]},`)

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer b.ts "+other+" added outside parity answer") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses an answer removed by hand", func(t *testing.T) {
		where, id := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, "parity.answers.json"), `{"blueprint":{"files":{},"patterns":{}}}`)

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer a.ts "+id+" removed outside parity answer") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses a comparison's config changed by hand, listing what it stops comparing", func(t *testing.T) {
		where, _ := answeredProject(t)
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"include": ["**"]`, `"include": ["a.ts", "domains/**"]`, 1))

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "tools.config.json: comparison blueprint changed outside parity") {
			t.Fatalf("got %d, %s", code, text)
		}
		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !strings.Contains(request, `kind = "config-changed"`) || !regexp.MustCompile(`stops comparing: [^"]*b\.ts`).MatchString(request) {
			t.Fatalf("want a config-changed request naming b.ts, got:\n%s", request)
		}
	})

	t.Run("refuses a hand edit in every command, writing nothing", func(t *testing.T) {
		where, id := answeredProject(t)
		answers := filepath.Join(where.Root, "parity.answers.json")
		pinned := readFile(t, answers)
		editAnswerByHand(t, where, "copy it", "copy that")
		edited := readFile(t, answers)
		commands := [][]string{
			{"diff", "a.ts"},
			{"coverage"},
			{"answer", "b.ts", hunkID(t, where.Root, "b.ts"), "--verdict", "align", "--why", "copy it"},
			{"forget", "a.ts", id},
		}

		for _, command := range commands {
			code, text := attempt(where, command...)

			if code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer a.ts "+id+" changed outside parity answer") {
				t.Fatalf("%s: got %d, %s", command[0], code, text)
			}
			if readFile(t, answers) != edited {
				t.Fatalf("%s wrote answers while refusing", command[0])
			}
		}

		writeFile(t, answers, pinned)
		if code, text := attempt(where, "check"); code == 2 {
			t.Fatalf("the pins still hold the answer as it was, got %s", text)
		}
	})

	t.Run("lists an instance a pattern's exclude stops comparing", func(t *testing.T) {
		where, _ := answeredProject(t)
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"to": "domains/{name}",`, `"to": "domains/{name}", "exclude": ["domains/tag"],`, 1))

		attempt(where, "check")

		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !regexp.MustCompile(`stops comparing: [^"]*domains/tag/tag\.router\.ts`).MatchString(request) {
			t.Fatalf("want the excluded instance's file named, got:\n%s", request)
		}
	})

	t.Run("lists a project-only file an exclude stops checking", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, "extra.ts"), "x\n")
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"parity.answers.json"]`, `"parity.answers.json", "extra.ts"]`, 1))

		attempt(where, "check")

		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !regexp.MustCompile(`stops comparing: [^"]*extra\.ts`).MatchString(request) {
			t.Fatalf("want extra.ts named, got:\n%s", request)
		}
	})

	t.Run("pins the parity section by its exact key, as the config reads it", func(t *testing.T) {
		where, _ := answeredProject(t)
		config := filepath.Join(where.Root, "tools.config.json")
		content := strings.TrimSpace(readFile(t, config))
		writeFile(t, config, strings.TrimSuffix(content, "}")+`, "Parity": {} }`)

		if code, text := attempt(where, "check"); code == 2 {
			t.Fatalf("a key only matching parity case-blind changes nothing parity reads, got %s", text)
		}
	})

	t.Run("pins a hunk answer and a whole-file answer under one path apart", func(t *testing.T) {
		where, id := answeredProject(t)
		editAnswerByHand(t, where, `"files": {`, `"files": {"a.ts `+id+`": {"": [{"why": "keep", "verdict": "align"}]},`)

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer a.ts "+id+" added outside parity answer") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("clears the refusal and its request once the entry is put back", func(t *testing.T) {
		where, _ := answeredProject(t)
		answers := filepath.Join(where.Root, "parity.answers.json")
		pinned := readFile(t, answers)
		editAnswerByHand(t, where, "copy it", "copy that")
		attempt(where, "check")

		writeFile(t, answers, pinned)
		code, text := attempt(where, "check")

		if code == 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})
}

func TestRequest(t *testing.T) {
	t.Run("publishes a key and a request holding the contract's fields", func(t *testing.T) {
		where, id := answeredProject(t)
		editAnswerByHand(t, where, "copy it", "copy that")
		attempt(where, "check")

		request := onlyRequest(t, where)
		text := readFile(t, filepath.Join(requestFolder(where), request+".toml"))

		if !hexKeyPattern.MatchString(keyOf(t, where, request)) {
			t.Fatalf("want a key of 32 hex digits, got %q", keyOf(t, where, request))
		}
		for _, want := range []string{`tool = "parity"`, `project = "` + where.Root + `"`, `kind = "answer-changed"`, "title = ", "detail = ", "binding = ", "a.ts " + id, "copy it", "copy that"} {
			if !strings.Contains(text, want) {
				t.Fatalf("want %q in the request:\n%s", want, text)
			}
		}
	})

	t.Run("replaces a request whose entry changes again", func(t *testing.T) {
		where, _ := answeredProject(t)
		editAnswerByHand(t, where, "copy it", "copy that")
		attempt(where, "check")
		first := onlyRequest(t, where)

		editAnswerByHand(t, where, "copy that", "copy this")
		attempt(where, "check")

		if second := onlyRequest(t, where); second == first {
			t.Fatalf("want a new request, got %s again", second)
		}
	})

	t.Run("reissues a request whose key is gone and removes a key with no request", func(t *testing.T) {
		where, _ := answeredProject(t)
		editAnswerByHand(t, where, "copy it", "copy that")
		attempt(where, "check")
		first := onlyRequest(t, where)
		if err := os.Remove(filepath.Join(requestFolder(where), first+".key")); err != nil {
			t.Fatal(err)
		}
		stray := filepath.Join(requestFolder(where), "0123456789abcdef.key")
		writeFile(t, stray, strings.Repeat("a", 32)+"\n")

		attempt(where, "check")

		second := onlyRequest(t, where)
		if second == first || !hexKeyPattern.MatchString(keyOf(t, where, second)) {
			t.Fatalf("want a reissued request with its key, got %s", second)
		}
		if _, err := os.Stat(stray); err == nil {
			t.Fatal("a key with no request is removed")
		}
	})
}

func TestDecide(t *testing.T) {
	changed := func(t *testing.T) (place, string, string) {
		t.Helper()
		where, id := answeredProject(t)
		editAnswerByHand(t, where, "copy it", "copy that")
		attempt(where, "check")
		return where, id, onlyRequest(t, where)
	}

	t.Run("accept pins the current value and clears the request", func(t *testing.T) {
		where, id, request := changed(t)
		var out bytes.Buffer

		code, err := run(where, []string{"decide", request, "accept", "--key", keyOf(t, where, request)}, &out)

		if err != nil || code != 0 || !strings.HasPrefix(out.String(), "accepted answer a.ts "+id) {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
		if code, text := attempt(where, "check"); code == 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("check after accept: %d, %s", code, text)
		}
		if _, err := os.Stat(filepath.Join(stateFolder(where), "decided", request+".toml")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("reject keeps refusing until the entry is put back, raising no new request", func(t *testing.T) {
		where, id, request := changed(t)
		var out bytes.Buffer

		code, err := run(where, []string{"decide", request, "reject", "--key", keyOf(t, where, request)}, &out)

		if err != nil || code != 0 || !strings.HasPrefix(out.String(), "rejected answer a.ts "+id) {
			t.Fatalf("got %d, %v:\n%s", code, err, out.String())
		}
		code, text := attempt(where, "check")
		if code != 2 || !strings.Contains(text, "next: put answer a.ts "+id+" back as pinned") || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("refuses a key that is not the request's", func(t *testing.T) {
		where, _, request := changed(t)

		code, text := attempt(where, "decide", request, "accept", "--key", strings.Repeat("0", 32))

		if code != 2 || !strings.HasPrefix(text, "that key is not request "+request+"'s\n") || len(requestIDs(t, where)) != 1 {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses a request whose entry changed since it was raised", func(t *testing.T) {
		where, _, request := changed(t)
		key := keyOf(t, where, request)
		editAnswerByHand(t, where, "copy that", "copy this")

		code, text := attempt(where, "decide", request, "accept", "--key", key)

		if code != 2 || !strings.HasPrefix(text, "request "+request+" is stale: the window shows the current one\n") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("finishes an accept cut off after its record, acting once", func(t *testing.T) {
		where, _, request := changed(t)
		state := filepath.Join(stateFolder(where), "state.json")
		before := readFile(t, state)
		if code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request)); code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}

		writeFile(t, state, before)
		code, text := attempt(where, "check")

		if code == 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("finishes a reject cut off after its record, raising no new request", func(t *testing.T) {
		where, _, request := changed(t)
		state := filepath.Join(stateFolder(where), "state.json")
		before := readFile(t, state)
		if code, text := attempt(where, "decide", request, "reject", "--key", keyOf(t, where, request)); code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}

		writeFile(t, state, before)
		code, _ := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, requests %v", code, requestIDs(t, where))
		}
	})

	t.Run("leaves a value changed again after an accept's record unpinned", func(t *testing.T) {
		where, _, request := changed(t)
		state := filepath.Join(stateFolder(where), "state.json")
		before := readFile(t, state)
		if code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request)); code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}

		writeFile(t, state, before)
		editAnswerByHand(t, where, "copy that", "copy this")
		code, _ := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 1 {
			t.Fatalf("the value the user never saw stays refused with its own request, got %d, requests %v", code, requestIDs(t, where))
		}
	})

	t.Run("accepting a removed state pins the project as it stands", func(t *testing.T) {
		where, _ := answeredProject(t)
		if err := os.Remove(filepath.Join(stateFolder(where), "state.json")); err != nil {
			t.Fatal(err)
		}
		attempt(where, "check")
		request := onlyRequest(t, where)

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}
		if code, text := attempt(where, "check"); code == 2 || slices.Contains(requestIDs(t, where), request) {
			t.Fatalf("check after accept: %d, %s", code, text)
		}
	})
}
