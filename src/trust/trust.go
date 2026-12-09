package trust

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// What parity pins and asks about, signed as one record.
type State struct {
	Pins     map[string]string  `json:"pins"`
	Requests map[string]Request `json:"requests"`
	// Keyed by entry, so a re-pin forgets them.
	Rejected map[string][]string `json:"rejections"`
	Done     map[string]bool     `json:"done"`
	Unpinned bool                `json:"unpinned"`
}

// A published request: the entry it asks about, its kind, the binding it was raised for and its key's SHA-256.
type Request struct {
	Entry   string `json:"entry"`
	Kind    string `json:"kind"`
	Binding string `json:"binding"`
	KeyHash string `json:"keyHash"`
}

// A decision on a request, as its signed record holds it.
type Decision struct {
	ID       string `json:"id"`
	Entry    string `json:"entry"`
	Kind     string `json:"kind"`
	Binding  string `json:"binding"`
	Accepted bool   `json:"accepted"`
	// Omitted when empty, so a record signed before the code existed still verifies.
	Window string `json:"window,omitempty"`
}

type signed struct {
	Body      json.RawMessage `json:"body"`
	Signature string          `json:"signature"`
}

// One project's state folder, held under its lock until Close.
type Store struct {
	State State
	// Unpinned marks a folder with no secret or no state.json, which pins nothing until the user accepts.
	Unpinned bool
	root     string
	folder   string
	requests string
	secret   []byte
	lock     *os.File
}

const secretFile = "secret"

const stateFile = "state.json"

// Opens the project's state folder under the state home, making its secret on first use, and takes its lock.
func Open(root, stateHome string) (*Store, error) {
	if stateHome == "" {
		return nil, errors.New("XDG_STATE_HOME and HOME are both unset, so parity has no state folder")
	}
	project := strings.TrimPrefix(root, "/")
	// Requests go to saga's unlock folder, where its window reads any tool's requests; the rest stays in parity's own folder.
	store := &Store{root: root, folder: filepath.Join(stateHome, "parity", project), requests: filepath.Join(stateHome, "saga", "unlock", project, "parity")}
	for _, folder := range []string{filepath.Join(store.folder, "decided"), store.requests} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, fmt.Errorf("parity cannot write its state folder %s: %w", store.folder, err)
		}
	}

	lock, err := os.OpenFile(filepath.Join(store.folder, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("parity cannot write its state folder %s: %w", store.folder, err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	store.lock = lock

	if err := store.load(); err != nil {
		store.Close()
		return nil, err
	}
	// An older parity kept requests in its own folder, where no window reads them and no record names them now; they go only under the lock and once the state verifies.
	if err := removeOldRequests(filepath.Join(store.folder, "requests")); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

// Matches the name of a request file an older parity wrote: a 16-digit hex id with .key or .toml.
var oldRequestPattern = regexp.MustCompile(`^[0-9a-f]{16}\.(key|toml)$`)

// Removes only the request files in an older parity's requests folder, then the folder once empty, since the same path is
// the state folder of a project nested at <project>/requests, whose files must stay.
func removeOldRequests(folder string) error {
	info, err := os.Lstat(folder)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && oldRequestPattern.MatchString(entry.Name()) {
			if err := os.Remove(filepath.Join(folder, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(folder); err != nil && !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) {
		return err
	}
	return nil
}

func (store *Store) load() error {
	encoded, err := os.ReadFile(filepath.Join(store.folder, secretFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		store.Unpinned = true
		fresh := make([]byte, 32)
		if _, err := rand.Read(fresh); err != nil {
			return err
		}
		if err := writeAtomic(filepath.Join(store.folder, secretFile), []byte(hex.EncodeToString(fresh)+"\n"), 0o600); err != nil {
			return fmt.Errorf("parity cannot write its state folder %s: %w", store.folder, err)
		}
		store.secret = fresh
		store.State = filled(State{})
		return nil
	case err != nil:
		return err
	}
	secret, err := hex.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		return fmt.Errorf("parity's secret in %s is not hex", store.folder)
	}
	store.secret = secret

	data, err := os.ReadFile(filepath.Join(store.folder, stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		store.Unpinned = true
		store.State = filled(State{})
		return nil
	}
	if err != nil {
		return err
	}
	var record signed
	if json.Unmarshal(data, &record) != nil || !store.verify(record.Body, record.Signature) || json.Unmarshal(record.Body, &store.State) != nil {
		return fmt.Errorf("parity state for %s was changed outside parity", store.root)
	}
	store.State = filled(store.State)
	return nil
}

// A state read back from JSON holds nil for an empty map, so each is made before it is written to.
func filled(state State) State {
	if state.Pins == nil {
		state.Pins = map[string]string{}
	}
	if state.Requests == nil {
		state.Requests = map[string]Request{}
	}
	if state.Rejected == nil {
		state.Rejected = map[string][]string{}
	}
	if state.Done == nil {
		state.Done = map[string]bool{}
	}
	return state
}

func (store *Store) sign(body []byte) string {
	mac := hmac.New(sha256.New, store.secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func (store *Store) verify(body []byte, signature string) bool {
	return hmac.Equal([]byte(store.sign(body)), []byte(signature))
}

func (store *Store) signedJSON(value any) ([]byte, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(signed{Body: body, Signature: store.sign(body)})
}

// Writes the state signed, so a hand edit to it reads as broken.
func (store *Store) Save() error {
	data, err := store.signedJSON(store.State)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(store.folder, stateFile), append(data, '\n'), 0o600)
}

// Releases the state folder's lock.
func (store *Store) Close() {
	store.lock.Close()
}

// The SHA-256 of a request's kind, entry and value, which a decision must still match to act.
func Binding(kind, entry, value string) string {
	return hashOf(strings.Join([]string{kind, entry, value}, "\x00"))
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func randomHex(size int) (string, error) {
	random := make([]byte, size)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return hex.EncodeToString(random), nil
}

// Writes a file under a temporary name and renames it into place, so no reader sees half of it.
func writeAtomic(name string, data []byte, mode os.FileMode) error {
	temporary := name + ".tmp"
	if err := os.WriteFile(temporary, data, mode); err != nil {
		return err
	}
	return os.Rename(temporary, name)
}

// A TOML basic string, escaping what TOML requires.
func tomlString(text string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, r := range text {
		switch {
		case r == '"':
			quoted.WriteString(`\"`)
		case r == '\\':
			quoted.WriteString(`\\`)
		case r == '\n':
			quoted.WriteString(`\n`)
		case r == '\t':
			quoted.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&quoted, `\u%04X`, r)
		default:
			quoted.WriteRune(r)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}

// Publishes a request, its key first and its request second, and records it in the state.
func (store *Store) Publish(entry, kind, title, detail, binding string) (string, error) {
	id, err := randomHex(8)
	if err != nil {
		return "", err
	}
	key, err := randomHex(16)
	if err != nil {
		return "", err
	}
	if err := writeAtomic(filepath.Join(store.requests, id+".key"), []byte(key+"\n"), 0o600); err != nil {
		return "", err
	}
	lines := []string{
		"tool = " + tomlString("parity"),
		"project = " + tomlString(store.root),
		"kind = " + tomlString(kind),
		"title = " + tomlString(title),
		"detail = " + tomlString(detail),
		"binding = " + tomlString(binding),
	}
	if err := writeAtomic(filepath.Join(store.requests, id+".toml"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return "", err
	}
	store.State.Requests[id] = Request{Entry: entry, Kind: kind, Binding: binding, KeyHash: hashOf(key)}
	return id, nil
}

// Removes a request's files and its record.
func (store *Store) Withdraw(id string) error {
	delete(store.State.Requests, id)
	for _, name := range []string{id + ".toml", id + ".key"} {
		if err := os.Remove(filepath.Join(store.requests, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Withdraws every request whose files or key no longer match its record, so the caller raises it again, and removes files no record holds.
func (store *Store) Repair() error {
	for _, id := range slices.Sorted(maps.Keys(store.State.Requests)) {
		key, keyErr := os.ReadFile(filepath.Join(store.requests, id+".key"))
		_, requestErr := os.Stat(filepath.Join(store.requests, id+".toml"))
		if keyErr != nil || requestErr != nil || hashOf(strings.TrimSpace(string(key))) != store.State.Requests[id].KeyHash {
			if err := store.Withdraw(id); err != nil {
				return err
			}
		}
	}

	entries, err := os.ReadDir(store.requests)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		id := strings.TrimSuffix(strings.TrimSuffix(entry.Name(), ".key"), ".toml")
		if _, held := store.State.Requests[id]; held {
			continue
		}
		if err := os.Remove(filepath.Join(store.requests, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Checks a pressed key against the request's record.
func (store *Store) KeyMatches(id, key string) bool {
	request, found := store.State.Requests[id]
	return found && hashOf(strings.TrimSpace(key)) == request.KeyHash
}

// Writes a decision as a signed record in the decided ledger, before anything acts on it.
func (store *Store) Record(decision Decision) error {
	body, err := json.Marshal(decision)
	if err != nil {
		return err
	}
	lines := []string{
		"id = " + tomlString(decision.ID),
		"entry = " + tomlString(decision.Entry),
		"kind = " + tomlString(decision.Kind),
		"binding = " + tomlString(decision.Binding),
		"accepted = " + strconv.FormatBool(decision.Accepted),
		"window = " + tomlString(decision.Window),
		"signature = " + tomlString(store.sign(body)),
	}
	return writeAtomic(filepath.Join(store.folder, "decided", decision.ID+".toml"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

// Reads a decided record's fields, each a quoted string or a boolean on its own line.
func readRecord(data []byte) (Decision, string, error) {
	fields := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		name, value, found := strings.Cut(line, " = ")
		if !found {
			return Decision{}, "", errors.New("a line holds no field")
		}
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		fields[name] = value
	}
	decision := Decision{ID: fields["id"], Entry: fields["entry"], Kind: fields["kind"], Binding: fields["binding"], Accepted: fields["accepted"] == "true", Window: fields["window"]}
	return decision, fields["signature"], nil
}

// The decisions the ledger holds whose effect the state has not yet marked done, a record failing its signature refusing.
func (store *Store) Unfinished() ([]Decision, error) {
	names, err := filepath.Glob(filepath.Join(store.folder, "decided", "*.toml"))
	if err != nil {
		return nil, err
	}
	var unfinished []Decision
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		decision, signature, err := readRecord(data)
		body, marshalErr := json.Marshal(decision)
		if err != nil || marshalErr != nil || !store.verify(body, signature) {
			return nil, fmt.Errorf("parity's decided record %s was changed outside parity", filepath.Base(name))
		}
		if !store.State.Done[decision.ID] {
			unfinished = append(unfinished, decision)
		}
	}
	return unfinished, nil
}
