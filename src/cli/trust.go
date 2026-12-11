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
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/trust"
)

const stateEntry = "state"

// Matches a front end's code: hex digits only, so nothing else reaches the signed record.
var codePattern = regexp.MustCompile(`^[0-9a-f]+$`)

// The longest code a front end may pass; reading two bytes past it catches a longer one.
const maxCode = 128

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
func currentValues(root string, skipped map[string]bool) (map[string]string, error) {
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

	// Each comparison's walked files are pinned too, so a .gitignore line hiding one is seen; a config parity cannot load pins none, since the command refuses it first.
	configs, err := config.LoadConfigs(root)
	if err == nil {
		for name, comparisonConfig := range configs {
			if skipped[name] {
				continue
			}
			value, err := walkedFiles(root, comparisonConfig)
			if err != nil {
				return nil, err
			}
			values[filesEntry(name)] = value
		}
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

type walked struct {
	Project   []string `json:"project"`
	Reference []string `json:"reference"`
}

func filesEntry(comparison string) string {
	return "files " + comparison
}

// The files a comparison's walk reads on each side, after .gitignore files and secrets, as sorted JSON.
func walkedFiles(root string, comparisonConfig config.Config) (string, error) {
	project, _, err := files.WalkFiles(root, comparisonConfig.Secrets)
	if err != nil {
		return "", err
	}
	reference, _, err := files.WalkFiles(config.ReferenceRootOf(root, comparisonConfig), comparisonConfig.Secrets)
	if err != nil {
		return "", err
	}
	slices.Sort(project)
	slices.Sort(reference)
	encoded, err := json.Marshal(walked{Project: project, Reference: reference})
	return string(encoded), err
}

// The pinned paths a comparison's walk no longer reads while their files still exist, as a .gitignore line hiding them leaves them.
func hiddenFiles(root string, comparisonConfig config.Config, pinned, current string) []string {
	var before, after walked
	if json.Unmarshal([]byte(pinned), &before) != nil || json.Unmarshal([]byte(current), &after) != nil {
		return nil
	}
	sides := []struct {
		folder        string
		label         string
		before, after []string
	}{
		{root, "", before.Project, after.Project},
		{config.ReferenceRootOf(root, comparisonConfig), "reference ", before.Reference, after.Reference},
	}
	var hidden []string
	for _, side := range sides {
		for _, name := range side.before {
			if slices.Contains(side.after, name) {
				continue
			}
			if _, err := os.Lstat(filepath.Join(side.folder, name)); err == nil {
				hidden = append(hidden, side.label+printable(name))
			}
		}
	}
	return hidden
}

func wholeValue(current map[string]string) string {
	encoded, _ := json.Marshal(current)
	return string(encoded)
}

func valueOf(entry string, current map[string]string) string {
	if entry == stateEntry {
		return wholeValue(current)
	}
	// A config change binds the comparison's files too, since its Accept re-pins them, so a file hidden meanwhile makes the request stale.
	if name, isConfig := strings.CutPrefix(entry, "comparison "); isConfig {
		return current[entry] + "\x00" + current[filesEntry(name)]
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
		return "answer " + printable(answerName(fields[3], fields[4]))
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
	if name, found := strings.CutPrefix(entry, "files "); found {
		return name + "\x002"
	}
	fields := strings.Split(entry, "\x00")
	return fields[1] + "\x001" + strings.Join(fields[2:], "\x00")
}

func byOrder(a, b string) int {
	return strings.Compare(order(a), order(b))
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
		for _, entry := range slices.SortedFunc(maps.Keys(current), byOrder) {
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
	slices.SortFunc(entries, byOrder)

	configs, _ := config.LoadConfigs(root)
	var found []change
	for _, entry := range entries {
		pinned, wasPinned := state.Pins[entry]
		value, isCurrent := current[entry]
		if wasPinned && isCurrent && pinned == value {
			continue
		}
		// A files entry asks only when a file still on disk was hidden under an unchanged config, since a deletion or addition shows as a finding and a config change asks for itself.
		if name, isFiles := strings.CutPrefix(entry, "files "); isFiles {
			configEntry := "comparison " + name
			if !wasPinned || !isCurrent || state.Pins[configEntry] != current[configEntry] {
				continue
			}
			hidden := hiddenFiles(root, configs[name], pinned, value)
			if len(hidden) > 0 {
				found = append(found, change{entry: entry, kind: "files-hidden", value: value, message: printable(name) + ": " + strconv.Itoa(len(hidden)) + " files stopped being compared outside parity", detail: "hidden: " + strings.Join(hidden, ", ")})
			}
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
			next.value = valueOf(entry, current)
			next.message = "tools.config.json: comparison " + printable(name) + " changed outside parity"
			if stopped := stoppedComparing(root, name, pinned, value); stopped != "" {
				next.detail += "\nstops comparing: " + stopped
			}
			files := filesEntry(name)
			if hidden := hiddenFiles(root, configs[name], state.Pins[files], current[files]); len(hidden) > 0 {
				next.detail += "\nno longer walked: " + strings.Join(hidden, ", ")
			}
		} else {
			next.kind = "answer-changed"
			next.message = "parity.answers.json: " + display(entry) + " " + verb + " outside parity answer"
		}
		found = append(found, next)
	}
	return found
}

// Pins an entry's current value, or drops its pin when the entry is gone, forgetting its rejection so a rejected value can be asked about again.
func pinCurrent(store *trust.Store, entry string, current map[string]string) {
	delete(store.State.Rejected, entry)
	if value, isCurrent := current[entry]; isCurrent {
		store.State.Pins[entry] = value
		return
	}
	delete(store.State.Pins, entry)
}

// Re-pins each comparison's files when only deletions or additions moved them, its config unchanged, so a rename never asks.
func repinFiles(store *trust.Store, changes []change, current map[string]string) {
	asked := map[string]bool{}
	for _, next := range changes {
		asked[next.entry] = true
	}
	for entry := range current {
		name, isFiles := strings.CutPrefix(entry, "files ")
		configEntry := "comparison " + name
		if !isFiles || asked[entry] || store.State.Pins[configEntry] != current[configEntry] {
			continue
		}
		if store.State.Pins[entry] != current[entry] {
			delete(store.State.Rejected, entry)
		}
		store.State.Pins[entry] = current[entry]
	}
}

// Acts on one decision: an accept pins the entry's current value while its binding still matches, a reject records its binding.
func apply(store *trust.Store, decision trust.Decision, current map[string]string) {
	if !decision.Accepted {
		if !slices.Contains(store.State.Rejected[decision.Entry], decision.Binding) {
			store.State.Rejected[decision.Entry] = append(store.State.Rejected[decision.Entry], decision.Binding)
		}
		return
	}
	value := valueOf(decision.Entry, current)
	if trust.Binding(decision.Kind, decision.Entry, value) != decision.Binding {
		return
	}
	if decision.Entry == stateEntry {
		store.State.Pins = maps.Clone(current)
		clear(store.State.Rejected)
		store.State.Unpinned = false
		return
	}
	pinCurrent(store, decision.Entry, current)
	if name, isConfig := strings.CutPrefix(decision.Entry, "comparison "); isConfig {
		pinCurrent(store, filesEntry(name), current)
	}
}

// Finishes decisions cut off after their record, repairs requests, and refuses any entry changed outside parity's commands, raising a request for it.
// Every pinned entry's current value, a skipped comparison's file list standing at its pin, since its template cannot be walked.
func valuesWithSkipped(at place, store *trust.Store, skipped map[string]bool) (map[string]string, error) {
	current, err := currentValues(at.Root, skipped)
	if err != nil {
		return nil, err
	}
	for name := range skipped {
		if pinned, found := store.State.Pins[filesEntry(name)]; found {
			current[filesEntry(name)] = pinned
		}
	}
	return current, nil
}

func checkPins(at place, store *trust.Store, skipped map[string]bool) error {
	current, err := valuesWithSkipped(at, store, skipped)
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
	if !store.State.Unpinned {
		repinFiles(store, changes, current)
	}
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
		if _, held := raised[next.entry]; held || slices.Contains(store.State.Rejected[next.entry], binding) {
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

// The answer entries one answer or forget wrote: ids under one key of one comparison, or a whole comparison forgotten.
type written struct {
	comparison string
	section    string
	key        string
	ids        []string
	whole      bool
}

func (wrote written) holds(entry string) bool {
	fields := strings.Split(entry, "\x00")
	if len(fields) != 5 || fields[0] != "answer" || fields[1] != wrote.comparison {
		return false
	}
	return wrote.whole || fields[2] == wrote.section && fields[3] == wrote.key && slices.Contains(wrote.ids, fields[4])
}

// Re-pins only the entries answer or forget wrote, so any other entry changed while the command ran, config or answer, still refuses.
func repin(at place, store *trust.Store, wrote written) error {
	current, err := currentValues(at.Root, nil)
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
			delete(store.State.Rejected, entry)
		}
	}
	return store.Save()
}

// Answers a request, run by the user or a front end: parity decide <id> accept|reject --key <k>.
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
	// A template this machine lacks cannot be walked, so a request raised while it was skipped is still decided.
	configs, _ := config.LoadConfigs(at.Root)
	skipped := missingReferences(at.Root, configs)
	current, err := valuesWithSkipped(at, store, skipped)
	if err != nil {
		return 2, err
	}
	request := store.State.Requests[id]
	if trust.Binding(request.Kind, request.Entry, valueOf(request.Entry, current)) != request.Binding {
		stale := pinError{message: fmt.Sprintf("request %s is stale: a newer request replaces it", id), next: "run parity check"}
		var repaired pinError
		switch err := checkPins(at, store, skipped); {
		case errors.As(err, &repaired):
			stale.next = repaired.next
		case err != nil:
			return 2, err
		}
		return 2, stale
	}

	window := ""
	if at.Stdin != nil {
		line, _ := bufio.NewReader(io.LimitReader(at.Stdin, maxCode+2)).ReadString('\n')
		window = strings.TrimSuffix(line, "\n")
	}
	if len(window) > maxCode || window != "" && !codePattern.MatchString(window) {
		return 2, errors.New("the code on standard input must be hex digits, at most 128")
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
