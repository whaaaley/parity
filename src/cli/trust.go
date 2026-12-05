package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/trust"
)

const stateEntry = "state"

// Matches the window's nonce: hex digits only, so nothing else reaches the signed record.
var noncePattern = regexp.MustCompile(`^[0-9a-f]+$`)

// A refusal for a pinned entry changed outside parity, carrying the step its guidance names.
type pinError struct {
	message string
	next    string
}

func (err pinError) Error() string {
	return err.message
}

// A pinned entry whose current value differs from its pin.
type change struct {
	entry   string
	kind    string
	message string
	value   string
	detail  string
}

func canonical(raw json.RawMessage) (string, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

// Every pinned entry's current value: each comparison's config section and each answer list, by entry.
func currentValues(root string) (map[string]string, error) {
	values := map[string]string{}

	data, err := os.ReadFile(filepath.Join(root, "tools.config.json"))
	if err != nil {
		return nil, err
	}
	// The parity key is read exactly, as config reads it, since a struct tag would also match "Parity" and pin a section config never loads.
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(data, &sections); err != nil {
		return nil, fmt.Errorf("tools.config.json is not JSON: %w", err)
	}
	// A config with no parity section pins no comparison, so the command itself refuses it with config's own message.
	var configured map[string]json.RawMessage
	if section, found := sections["parity"]; !found {
		configured = map[string]json.RawMessage{}
	} else if err := json.Unmarshal(section, &configured); err != nil {
		return nil, fmt.Errorf("tools.config.json's parity section is not an object: %w", err)
	}
	for name, section := range configured {
		value, err := canonical(section)
		if err != nil {
			return nil, err
		}
		values["comparison "+name] = value
	}

	comparisons, err := answers.ReadComparisons(root)
	if err != nil {
		return nil, err
	}
	for comparison, raw := range comparisons {
		var recorded struct {
			Files    map[string]map[string]json.RawMessage            `json:"files"`
			Patterns map[string]map[string]map[string]json.RawMessage `json:"patterns"`
		}
		if err := json.Unmarshal(raw, &recorded); err != nil {
			return nil, err
		}
		lists := map[string]json.RawMessage{}
		for key, ids := range recorded.Files {
			for id, list := range ids {
				lists[answerEntry(comparison, "files", key, id)] = list
			}
		}
		for pattern, templates := range recorded.Patterns {
			for templatePath, ids := range templates {
				for id, list := range ids {
					lists[answerEntry(comparison, "patterns", check.PatternKey(pattern, templatePath), id)] = list
				}
			}
		}
		for entry, list := range lists {
			value, err := canonical(list)
			if err != nil {
				return nil, err
			}
			values[entry] = value
		}
	}
	return values, nil
}

func wholeValue(current map[string]string) string {
	encoded, _ := json.Marshal(current)
	return string(encoded)
}

func valueOf(entry string, current map[string]string) string {
	if entry == stateEntry {
		return wholeValue(current)
	}
	return current[entry]
}

// An answer list's entry, its fields joined by a byte no key or id holds, so a literal and a pattern answer, or a hunk and a whole file, never share one.
func answerEntry(comparison, section, key, id string) string {
	return strings.Join([]string{"answer", comparison, section, key, id}, "\x00")
}

// How an entry reads in a refusal or a decision, an answer named by its key and id without its comparison.
func display(entry string) string {
	fields := strings.Split(entry, "\x00")
	if len(fields) == 5 {
		return "answer " + printable(strings.TrimSpace(fields[3]+" "+fields[4]))
	}
	return printable(entry)
}

// A name holding any character that does not print, a line separator or bidi override included, is quoted, so a hand-edited key cannot add or reorder lines the window shows.
func printable(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(name)
	}
	return name
}

// Orders changes by comparison, each comparison's config before its answers, so a refusal names the same entry every run.
func order(entry string) string {
	if name, found := strings.CutPrefix(entry, "comparison "); found {
		return name + "\x000"
	}
	fields := strings.Split(entry, "\x00")
	return fields[1] + "\x001" + strings.Join(fields[2:], "\x00")
}

// The project files a comparison checks under a section, paired or held by the project alone, empty when the section does not load.
func comparedUnder(root, name, section string) map[string]bool {
	comparisonConfig, err := config.ParseComparison([]byte(section))
	if err != nil {
		return map[string]bool{}
	}
	work, err := check.LoadWorkspace(root, name, comparisonConfig)
	if err != nil {
		return map[string]bool{}
	}
	compared, err := check.Compared(work)
	if err != nil {
		return map[string]bool{}
	}
	for _, pair := range work.Differences.OneSided {
		if pair.Side == pairs.ProjectOnly {
			compared[pair.ProjectPath] = true
		}
	}
	return compared
}

// The project files a pinned comparison compares and its current section does not, so the user sees what a config change hides.
func stoppedComparing(root, name, pinned, current string) string {
	after := comparedUnder(root, name, current)
	var stopped []string
	for _, file := range slices.Sorted(maps.Keys(comparedUnder(root, name, pinned))) {
		if !after[file] {
			stopped = append(stopped, printable(file))
		}
	}
	return strings.Join(stopped, ", ")
}

func changesOf(root string, state trust.State, current map[string]string) []change {
	if state.Unpinned {
		lines := []string{"accepting pins the config and answers as they stand:"}
		for _, entry := range slices.SortedFunc(maps.Keys(current), func(a, b string) int { return strings.Compare(order(a), order(b)) }) {
			lines = append(lines, display(entry)+": "+current[entry])
		}
		return []change{{entry: stateEntry, kind: "unpinned", message: "parity state for " + root + " is not pinned yet", value: wholeValue(current), detail: strings.Join(lines, "\n")}}
	}

	entries := slices.Collect(maps.Keys(state.Pins))
	for entry := range current {
		if _, pinned := state.Pins[entry]; !pinned {
			entries = append(entries, entry)
		}
	}
	slices.SortFunc(entries, func(a, b string) int { return strings.Compare(order(a), order(b)) })

	var found []change
	for _, entry := range entries {
		pinned, wasPinned := state.Pins[entry]
		value, isCurrent := current[entry]
		if wasPinned && isCurrent && pinned == value {
			continue
		}
		verb := "changed"
		switch {
		case !wasPinned:
			verb = "added"
		case !isCurrent:
			verb = "removed"
		}
		next := change{entry: entry, value: value, detail: "pinned: " + pinned + "\ncurrent: " + value}
		if name, isConfig := strings.CutPrefix(entry, "comparison "); isConfig {
			next.kind = "config-changed"
			next.message = "tools.config.json: comparison " + printable(name) + " changed outside parity"
			if stopped := stoppedComparing(root, name, pinned, value); stopped != "" {
				next.detail += "\nstops comparing: " + stopped
			}
		} else {
			next.kind = "answer-changed"
			next.message = "parity.answers.json: " + display(entry) + " " + verb + " outside parity answer"
		}
		found = append(found, next)
	}
	return found
}

// Acts on one decision: an accept pins the entry's current value while its binding still matches, a reject records its binding.
func apply(store *trust.Store, decision trust.Decision, current map[string]string) {
	if !decision.Accepted {
		store.State.Rejected[decision.Binding] = true
		return
	}
	value := valueOf(decision.Entry, current)
	if trust.Binding(decision.Kind, decision.Entry, value) != decision.Binding {
		return
	}
	if decision.Entry == stateEntry {
		store.State.Pins = maps.Clone(current)
		store.State.Unpinned = false
		return
	}
	if _, isCurrent := current[decision.Entry]; isCurrent {
		store.State.Pins[decision.Entry] = value
	} else {
		delete(store.State.Pins, decision.Entry)
	}
}

// Finishes decisions cut off after their record, repairs requests, and refuses any entry changed outside parity's commands, raising a request for it.
func checkPins(at place, store *trust.Store) error {
	current, err := currentValues(at.Root)
	if err != nil {
		return err
	}

	unfinished, err := store.Unfinished()
	if err != nil {
		return err
	}
	for _, decision := range unfinished {
		apply(store, decision, current)
		store.State.Done[decision.ID] = true
		if err := store.Withdraw(decision.ID); err != nil {
			return err
		}
	}

	if store.Unpinned {
		store.State.Unpinned = true
	}

	if err := store.Repair(); err != nil {
		return err
	}
	changes := changesOf(at.Root, store.State, current)
	bindings := map[string]string{}
	for _, next := range changes {
		bindings[next.entry] = trust.Binding(next.kind, next.entry, next.value)
	}
	raised := map[string]string{}
	for id, request := range store.State.Requests {
		if bindings[request.Entry] != request.Binding {
			if err := store.Withdraw(id); err != nil {
				return err
			}
			continue
		}
		raised[request.Entry] = id
	}
	for _, next := range changes {
		binding := bindings[next.entry]
		if _, held := raised[next.entry]; held || store.State.Rejected[binding] {
			continue
		}
		id, err := store.Publish(next.entry, next.kind, next.message, next.detail, binding)
		if err != nil {
			return err
		}
		raised[next.entry] = id
	}
	if err := store.Save(); err != nil {
		return err
	}

	if len(changes) == 0 {
		return nil
	}
	first := changes[0]
	if id, held := raised[first.entry]; held {
		return pinError{message: first.message, next: "wait for the user's decision on request " + id}
	}
	return pinError{message: first.message, next: "put " + display(first.entry) + " back as pinned"}
}

// The answer entries one answer or forget wrote: one key and id of one comparison, or a whole comparison forgotten.
type written struct {
	comparison string
	section    string
	key        string
	id         string
	whole      bool
}

func (wrote written) holds(entry string) bool {
	fields := strings.Split(entry, "\x00")
	if len(fields) != 5 || fields[0] != "answer" || fields[1] != wrote.comparison {
		return false
	}
	return wrote.whole || fields[2] == wrote.section && fields[3] == wrote.key && fields[4] == wrote.id
}

// Re-pins only the entries answer or forget wrote, so any other entry changed while the command ran, config or answer, still refuses.
func repin(at place, store *trust.Store, wrote written) error {
	current, err := currentValues(at.Root)
	if err != nil {
		return err
	}
	for entry := range store.State.Pins {
		if wrote.holds(entry) {
			delete(store.State.Pins, entry)
		}
	}
	for entry, value := range current {
		if wrote.holds(entry) {
			store.State.Pins[entry] = value
		}
	}
	return store.Save()
}

// Answers a request as the saga window's buttons run it: parity decide <id> accept|reject --key <k>.
func runDecide(at place, args []string, out io.Writer) (int, error) {
	if len(args) != 4 || args[2] != "--key" || (args[1] != "accept" && args[1] != "reject") {
		return 2, fmt.Errorf("decide takes a request id, accept or reject, and --key <key>\n%s", usage)
	}
	id, accepted, key := args[0], args[1] == "accept", args[3]

	store, err := trust.Open(at.Root, at.StateHome)
	if err != nil {
		return 2, err
	}
	defer store.Close()

	if !store.KeyMatches(id, key) {
		return 2, fmt.Errorf("that key is not request %s's", id)
	}
	current, err := currentValues(at.Root)
	if err != nil {
		return 2, err
	}
	request := store.State.Requests[id]
	if trust.Binding(request.Kind, request.Entry, valueOf(request.Entry, current)) != request.Binding {
		return 2, fmt.Errorf("request %s is stale: the window shows the current one", id)
	}

	window := ""
	if at.Stdin != nil {
		line, _ := bufio.NewReader(io.LimitReader(at.Stdin, 128)).ReadString('\n')
		window = strings.TrimSpace(line)
	}
	if window != "" && !noncePattern.MatchString(window) {
		return 2, errors.New("the window's nonce on standard input must be hex digits")
	}
	decision := trust.Decision{ID: id, Entry: request.Entry, Kind: request.Kind, Binding: request.Binding, Accepted: accepted, Window: window}
	if err := store.Record(decision); err != nil {
		return 2, err
	}
	apply(store, decision, current)
	store.State.Done[id] = true
	if err := store.Withdraw(id); err != nil {
		return 2, err
	}
	if err := store.Save(); err != nil {
		return 2, err
	}

	verb := "rejected"
	if accepted {
		verb = "accepted"
	}
	fmt.Fprintf(out, "%s %s\n", verb, display(request.Entry))
	return 0, nil
}
