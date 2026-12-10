package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/testtree"
	"github.com/whaaaley/parity/src/trust"
)

// A project with one differing file and one answer recorded for it, so its state pins one answer.
func answeredProject(t *testing.T) (place, string) {
	t.Helper()
	root := testtree.Projects(t, map[string]string{"a.ts": "1\n", "b.ts": "1\n"}, map[string]string{"a.ts": "2\n", "b.ts": "2\n"})
	where := at(t, root)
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

	t.Run("removes the requests folder an older parity kept in its own state folder", func(t *testing.T) {
		// Arrange
		where, _ := answeredProject(t)
		old := filepath.Join(stateFolder(where), "requests")
		if err := os.MkdirAll(old, 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(old, "0123456789abcdef.toml"), "tool = \"parity\"\n")
		writeFile(t, filepath.Join(old, "0123456789abcdef.key"), "00\n")

		// Act
		code, text := attempt(where, "check")

		// Assert
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("want the old requests folder gone, got %v after %d, %s", err, code, text)
		}
	})

	t.Run("keeps the state of a project nested at the old requests folder's path", func(t *testing.T) {
		// Arrange
		where, _ := answeredProject(t)
		nested := place{Root: filepath.Join(where.Root, "requests"), StateHome: where.StateHome}
		if err := os.MkdirAll(nested.Root, 0o755); err != nil {
			t.Fatal(err)
		}
		secret := filepath.Join(stateFolder(nested), "secret")
		if err := os.MkdirAll(filepath.Dir(secret), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, secret, "kept\n")

		// Act
		code, text := attempt(where, "check")

		// Assert
		if got, err := os.ReadFile(secret); err != nil || string(got) != "kept\n" {
			t.Fatalf("want the nested project's secret kept, got %q, %v after %d, %s", got, err, code, text)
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

	t.Run("pins nothing on first use, raising one unpinned request listing every entry", func(t *testing.T) {
		where := unpinned(testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"}))

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity state for "+where.Root+" is not pinned yet") {
			t.Fatalf("got %d, %s", code, text)
		}
		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !strings.Contains(request, `kind = "unpinned"`) || !strings.Contains(request, "comparison blueprint") {
			t.Fatalf("want an unpinned request naming the comparison, got:\n%s", request)
		}
	})

	t.Run("lists existing answers in the first-use request, and an edit before Accept makes it stale", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "2\n"})
		id := hunkID(t, root, "a.ts")
		writeFile(t, filepath.Join(root, "parity.answers.json"), `{"blueprint": {"files": {"a.ts": {"`+id+`": [{"why": "copy it", "verdict": "align"}]}}, "patterns": {}}}`)
		where := unpinned(root)
		attempt(where, "check")
		request := onlyRequest(t, where)
		if detail := readFile(t, filepath.Join(requestFolder(where), request+".toml")); !strings.Contains(detail, "copy it") {
			t.Fatalf("want the answer in the request, got:\n%s", detail)
		}
		key := keyOf(t, where, request)
		editAnswerByHand(t, where, "copy it", "copy that")

		code, text := attempt(where, "decide", request, "accept", "--key", key)

		if code != 2 || !strings.HasPrefix(text, "request "+request+" is stale") {
			t.Fatalf("got %d, %s", code, text)
		}
		if code, _ := attempt(where, "check"); code != 2 {
			t.Fatal("the edited answer must stay unpinned")
		}
	})

	t.Run("refuses state removed beside its secret and raises a request", func(t *testing.T) {
		where, _ := answeredProject(t)
		if err := os.Remove(filepath.Join(stateFolder(where), "state.json")); err != nil {
			t.Fatal(err)
		}

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "parity state for "+where.Root+" is not pinned yet") {
			t.Fatalf("got %d, %s", code, text)
		}
		id := onlyRequest(t, where)
		if !strings.Contains(readFile(t, filepath.Join(requestFolder(where), id+".toml")), `kind = "unpinned"`) {
			t.Fatal("want an unpinned request")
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

	t.Run("re-pins only the entry an answer wrote, so an answer edited by hand meanwhile still refuses", func(t *testing.T) {
		where, id := answeredProject(t)
		bID := hunkID(t, where.Root, "b.ts")
		if code, text := attempt(where, "answer", "b.ts", bID, "--verdict", "align", "--why", "copy b"); code != 0 {
			t.Fatalf("answer: %d, %s", code, text)
		}
		editAnswerByHand(t, where, "copy it", "copy that")
		store, err := trust.Open(where.Root, where.StateHome)
		if err != nil {
			t.Fatal(err)
		}

		repinErr := repin(where, store, written{comparison: "blueprint", section: "files", key: "b.ts", ids: []string{bID}})
		store.Close()
		code, text := attempt(where, "check")

		if repinErr != nil || code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer a.ts "+id+" changed outside parity answer") {
			t.Fatalf("got %v, %d, %s", repinErr, code, text)
		}
	})

	t.Run("pins every answer --every-hunk wrote, so the next command runs", func(t *testing.T) {
		// Arrange
		where := at(t, testtree.Projects(t, map[string]string{"a.md": "1\nx\n2\nx\n3\n"}, map[string]string{"a.md": "one\nx\ntwo\nx\nthree\n"}))
		if code, text := attempt(where, "answer", "a.md", "--every-hunk", "--verdict", "align", "--why", "copy it"); code != 0 {
			t.Fatalf("answer: %d, %s", code, text)
		}

		// Act
		code, text := attempt(where, "check")

		// Assert
		if code != 0 {
			t.Fatalf("want the check to run past the pins, got %d, %s", code, text)
		}
	})

	t.Run("re-pins only the ids --every-hunk wrote, so another hunk's answer edited by hand under the same path still refuses", func(t *testing.T) {
		// Arrange
		root := testtree.Projects(t, map[string]string{"a.md": "1\nx\n2\n"}, map[string]string{"a.md": "one\nx\ntwo\n"})
		where := at(t, root)
		differences, err := differencesOf(root, mustConfig(t, root))
		if err != nil {
			t.Fatal(err)
		}
		hunks := differences.Hunks["a.md"]
		if code, text := attempt(where, "answer", "a.md", hunks[0].ID, "--verdict", "align", "--why", "copy it"); code != 0 {
			t.Fatalf("answer: %d, %s", code, text)
		}
		editAnswerByHand(t, where, "copy it", "copy that")

		// Act
		store, err := trust.Open(where.Root, where.StateHome)
		if err != nil {
			t.Fatal(err)
		}
		repinErr := repin(where, store, written{comparison: "blueprint", section: "files", key: "a.md", ids: []string{hunks[1].ID}})
		store.Close()
		code, text := attempt(where, "check")

		// Assert
		if repinErr != nil || code != 2 || !strings.HasPrefix(text, "parity.answers.json: answer a.md "+hunks[0].ID+" changed outside parity answer") {
			t.Fatalf("got %v, %d, %s", repinErr, code, text)
		}
	})

	t.Run("refuses a config with no parity section by config's own message", func(t *testing.T) {
		where := unpinned(testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"}))
		writeFile(t, filepath.Join(where.Root, "tools.config.json"), "{}\n")

		_, text := attempt(where, "check")

		if !strings.HasPrefix(text, "tools.config.json has no parity section") {
			t.Fatalf("got %s", text)
		}
	})

	t.Run("quotes an entry name holding a control character, so it adds no line", func(t *testing.T) {
		root := testtree.Projects(t, map[string]string{"a.ts": "1\n"}, map[string]string{"a.ts": "1\n"})
		writeFile(t, filepath.Join(root, "parity.answers.json"), `{"blueprint": {"files": {"x.ts\naccepting pins nothing": {"file": [{"why": "w", "verdict": "align"}]}}, "patterns": {}}}`)
		where := unpinned(root)

		attempt(where, "check")

		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !strings.Contains(request, `answer \"x.ts\\naccepting pins nothing\"`) {
			t.Fatalf("want the key quoted, got:\n%s", request)
		}
	})

	t.Run("quotes a file name holding a newline in what a config change stops comparing", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, "x\ny.ts"), "x\n")
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"parity.answers.json"]`, `"parity.answers.json", "x*"]`, 1))

		attempt(where, "check")

		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !strings.Contains(request, `\"x\\ny.ts\"`) {
			t.Fatalf("want the file name quoted, got:\n%s", request)
		}
	})

	t.Run("quotes an entry name holding a line separator or bidi override", func(t *testing.T) {
		for _, hidden := range []string{"\u2028", "\u202e"} {
			name := "x.ts" + hidden + "y"
			if got := display(answerEntry("blueprint", "files", name, answers.WholeFileID)); got != "answer "+strconv.Quote(name) {
				t.Fatalf("got %s", got)
			}
		}
	})

	t.Run("refuses a project file a .gitignore line hides while it still exists, raising one request", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "blueprint: 1 files stopped being compared outside parity") {
			t.Fatalf("got %d, %s", code, text)
		}
		request := readFile(t, filepath.Join(requestFolder(where), onlyRequest(t, where)+".toml"))
		if !strings.Contains(request, `kind = "files-hidden"`) || !strings.Contains(request, "b.ts") {
			t.Fatalf("got:\n%s", request)
		}
	})

	t.Run("refuses a reference file a .gitignore line hides", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(filepath.Dir(where.Root), "blueprint", ".gitignore"), "b.ts\n")

		code, text := attempt(where, "check")

		if code != 2 || !strings.HasPrefix(text, "blueprint: 1 files stopped being compared outside parity") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("raises nothing for a renamed file, re-pinning the set", func(t *testing.T) {
		where, _ := answeredProject(t)
		if err := os.Rename(filepath.Join(where.Root, "b.ts"), filepath.Join(where.Root, "c.ts")); err != nil {
			t.Fatal(err)
		}

		code, text := attempt(where, "check")
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "c.ts\n")
		_, hidden := attempt(where, "check")

		if code == 2 || !strings.HasPrefix(hidden, "blueprint: 1 files stopped being compared outside parity") {
			t.Fatalf("the rename raises nothing and pins c.ts, got %d, %s, then %s", code, text, hidden)
		}
	})

	t.Run("accepting a secrets change re-pins the files it hides, asking once", func(t *testing.T) {
		where, _ := answeredProject(t)
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"secrets": [`, `"secrets": ["b.ts", `, 1))
		attempt(where, "check")
		request := onlyRequest(t, where)
		attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		code, text := attempt(where, "check")

		if code == 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("a config change lists files a .gitignore hid with it, and hiding one after it makes the request stale", func(t *testing.T) {
		where, _ := answeredProject(t)
		config := filepath.Join(where.Root, "tools.config.json")
		writeFile(t, config, strings.Replace(readFile(t, config), `"parity.answers.json"]`, `"parity.answers.json", "zz"]`, 1))
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")
		attempt(where, "check")
		request := onlyRequest(t, where)
		if detail := readFile(t, filepath.Join(requestFolder(where), request+".toml")); !strings.Contains(detail, "no longer walked: b.ts") {
			t.Fatalf("want the hidden file listed, got:\n%s", detail)
		}
		key := keyOf(t, where, request)
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\na.ts\n")

		code, text := attempt(where, "decide", request, "accept", "--key", key)

		if code != 2 || !strings.HasPrefix(text, "request "+request+" is stale") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("asks again about a rejected file list once an added file re-pins the list", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")
		attempt(where, "check")
		rejected := onlyRequest(t, where)
		attempt(where, "decide", rejected, "reject", "--key", keyOf(t, where, rejected))
		if err := os.Remove(filepath.Join(where.Root, ".gitignore")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(where.Root, "c.ts"), "c\n")
		attempt(where, "check")

		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\nc.ts\n")
		code, text := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 1 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("keeps a rejected file list rejected when the list returns to its pin", func(t *testing.T) {
		where, _ := answeredProject(t)
		attempt(where, "check")
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")
		attempt(where, "check")
		rejected := onlyRequest(t, where)
		attempt(where, "decide", rejected, "reject", "--key", keyOf(t, where, rejected))
		if err := os.Remove(filepath.Join(where.Root, ".gitignore")); err != nil {
			t.Fatal(err)
		}
		attempt(where, "check")

		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")
		code, text := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("accepting hidden files pins the set as it stands", func(t *testing.T) {
		where, _ := answeredProject(t)
		writeFile(t, filepath.Join(where.Root, ".gitignore"), "b.ts\n")
		attempt(where, "check")
		request := onlyRequest(t, where)
		attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		code, text := attempt(where, "check")

		if code == 2 {
			t.Fatalf("got %s", text)
		}
	})

	t.Run("pins a hunk answer and a whole-file answer under one path apart", func(t *testing.T) {
		where, id := answeredProject(t)
		editAnswerByHand(t, where, `"files": {`, `"files": {"a.ts `+id+`": {"file": [{"why": "keep", "verdict": "align"}]},`)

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

	t.Run("asks again about a rejected value once the entry is pinned to another", func(t *testing.T) {
		where, _, rejected := changed(t)
		if code, text := attempt(where, "decide", rejected, "reject", "--key", keyOf(t, where, rejected)); code != 0 {
			t.Fatalf("reject: %d, %s", code, text)
		}
		editAnswerByHand(t, where, "copy that", "copy this")
		attempt(where, "check")
		accepted := onlyRequest(t, where)
		if code, text := attempt(where, "decide", accepted, "accept", "--key", keyOf(t, where, accepted)); code != 0 {
			t.Fatalf("accept: %d, %s", code, text)
		}

		editAnswerByHand(t, where, "copy this", "copy that")
		code, text := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 1 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("keeps every rejected value of an entry until it is pinned to another", func(t *testing.T) {
		where, _, first := changed(t)
		if code, text := attempt(where, "decide", first, "reject", "--key", keyOf(t, where, first)); code != 0 {
			t.Fatalf("reject: %d, %s", code, text)
		}
		editAnswerByHand(t, where, "copy that", "copy this")
		attempt(where, "check")
		second := onlyRequest(t, where)
		if code, text := attempt(where, "decide", second, "reject", "--key", keyOf(t, where, second)); code != 0 {
			t.Fatalf("reject: %d, %s", code, text)
		}

		editAnswerByHand(t, where, "copy this", "copy that")
		code, text := attempt(where, "check")

		if code != 2 || len(requestIDs(t, where)) != 0 {
			t.Fatalf("got %d, %s, requests %v", code, text, requestIDs(t, where))
		}
	})

	t.Run("records the window's code from standard input in the decided record", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader("f00d\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}
		if record := readFile(t, filepath.Join(stateFolder(where), "decided", request+".toml")); !strings.Contains(record, `window = "f00d"`) {
			t.Fatalf("got:\n%s", record)
		}
	})

	t.Run("refuses a code in uppercase hex, deciding nothing", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader("ABCDEF\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 2 || !strings.HasPrefix(text, "the code on standard input must be hex digits, at most 128") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("refuses a code that is not hex, deciding nothing", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader("not hex\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 2 || !strings.HasPrefix(text, "the code on standard input must be hex digits, at most 128") {
			t.Fatalf("got %d, %s", code, text)
		}
		if _, err := os.Stat(filepath.Join(stateFolder(where), "decided", request+".toml")); err == nil {
			t.Fatal("a refused decide writes no record")
		}
	})

	t.Run("refuses a code longer than 128 hex digits, deciding nothing", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader(strings.Repeat("a", 129) + "\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 2 || !strings.HasPrefix(text, "the code on standard input must be hex digits, at most 128") {
			t.Fatalf("got %d, %s", code, text)
		}
		if _, err := os.Stat(filepath.Join(stateFolder(where), "decided", request+".toml")); err == nil {
			t.Fatal("a refused decide writes no record")
		}
	})

	t.Run("refuses a code padded past 128 bytes with spaces", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader(strings.Repeat("a", 128) + "  a\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 2 || !strings.HasPrefix(text, "the code on standard input must be hex digits, at most 128") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("accepts a code of exactly 128 hex digits", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader(strings.Repeat("a", 128) + "\n")

		code, text := attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))

		if code != 0 {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("records an empty window when no code is given", func(t *testing.T) {
		where, _, request := changed(t)

		code, text := attempt(where, "decide", request, "reject", "--key", keyOf(t, where, request))

		if code != 0 {
			t.Fatalf("decide: %d, %s", code, text)
		}
		if record := readFile(t, filepath.Join(stateFolder(where), "decided", request+".toml")); !strings.Contains(record, `window = ""`) {
			t.Fatalf("got:\n%s", record)
		}
	})

	t.Run("refuses a decided record whose window was changed by hand", func(t *testing.T) {
		where, _, request := changed(t)
		where.Stdin = strings.NewReader("f00d\n")
		attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))
		record := filepath.Join(stateFolder(where), "decided", request+".toml")
		writeFile(t, record, strings.Replace(readFile(t, record), `"f00d"`, `"beef"`, 1))

		code, text := attempt(where, "check")

		if code != 2 || !strings.Contains(text, "decided record "+request+".toml was changed outside parity") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("still verifies a decided record signed before the window field existed", func(t *testing.T) {
		where, _, request := changed(t)
		attempt(where, "decide", request, "accept", "--key", keyOf(t, where, request))
		record := filepath.Join(stateFolder(where), "decided", request+".toml")
		writeFile(t, record, strings.Replace(readFile(t, record), "window = \"\"\n", "", 1))

		if code, text := attempt(where, "check"); code == 2 {
			t.Fatalf("a record with no window line is authentic, got %s", text)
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

		if code != 2 || !strings.HasPrefix(text, "request "+request+" is stale: a newer request replaces it\n") {
			t.Fatalf("got %d, %s", code, text)
		}
	})

	t.Run("replaces a stale request with one for the current value", func(t *testing.T) {
		where, _, request := changed(t)
		key := keyOf(t, where, request)
		editAnswerByHand(t, where, "copy that", "copy this")

		_, text := attempt(where, "decide", request, "accept", "--key", key)
		ids := requestIDs(t, where)

		if len(ids) != 1 || ids[0] == request || !strings.Contains(text, "next: wait for the user's decision on request "+ids[0]+"\n") {
			t.Fatalf("got %s, requests %v", text, ids)
		}
		if code, text := attempt(where, "decide", ids[0], "accept", "--key", keyOf(t, where, ids[0])); code != 0 {
			t.Fatalf("the replacement is not acceptable: %d, %s", code, text)
		}
	})

	t.Run("raises no replacement for an entry put back as pinned", func(t *testing.T) {
		where, _, request := changed(t)
		key := keyOf(t, where, request)
		editAnswerByHand(t, where, "copy that", "copy it")

		_, text := attempt(where, "decide", request, "accept", "--key", key)

		if len(requestIDs(t, where)) != 0 || !strings.Contains(text, "is stale") || !strings.Contains(text, "next: run parity check\n") {
			t.Fatalf("got %s, requests %v", text, requestIDs(t, where))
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
