package answers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
)

type Verdict string

const (
	VerdictProject   Verdict = "project"
	VerdictReference Verdict = "reference"
	VerdictAlign     Verdict = "align"
)

type Answer struct {
	Why       string            `json:"why" toml:"why"`
	Verdict   Verdict           `json:"verdict" toml:"verdict"`
	Behavior  string            `json:"behavior,omitempty" toml:"behavior,omitempty"`
	Instances []string          `json:"instances,omitempty" toml:"instances,omitempty"`
	Lacking   map[string]string `json:"lacking,omitempty" toml:"lacking,omitempty"`
	Notes     string            `json:"notes,omitempty" toml:"notes,omitempty"`
}

// Answers for literal files, keyed by project path or a folder glob, and for patterns, keyed by pattern and template file, each then by id.
// An answer with no id, a folder glob's or a whole template file's, sits under the empty id.
type Answers struct {
	Files    map[string]map[string][]Answer            `json:"files" toml:"files,omitempty"`
	Patterns map[string]map[string]map[string][]Answer `json:"patterns" toml:"patterns,omitempty"`
}

const answersFile = "parity.answers.toml"

// The copy a write fills before it replaces the answers, under one name so the next write clears one a killed command left.
const answersCopy = ".parity.answers.toml.tmp"

const (
	whyLimit   = 160
	notesLimit = 2048
)

// Says whether a key answered with no id covers a file only one side holds: the file named exactly, or one a glob matches.
func Covers(key, projectPath string) bool {
	return key == projectPath || files.IsGlob(key) && files.Matches(key, projectPath)
}

var Verdicts = map[Verdict]bool{VerdictProject: true, VerdictReference: true, VerdictAlign: true}

func ValidAnswer(answer Answer, isPattern bool) error {
	why := strings.TrimSpace(answer.Why)
	switch {
	case why == "":
		return errors.New("an answer needs a reason")
	case utf8.RuneCountInString(answer.Why) > whyLimit:
		return fmt.Errorf("a reason runs past %d characters, so move the detail into notes", whyLimit)
	case strings.Contains(answer.Why, "\n"):
		return errors.New("a reason must be one line, so move the detail into notes")
	case !Verdicts[answer.Verdict]:
		return fmt.Errorf("the verdict %q is not project, reference or align", answer.Verdict)
	case answer.Verdict == VerdictProject && strings.TrimSpace(answer.Behavior) == "":
		return errors.New("a project verdict needs a behavior naming the product behavior aligning would change")
	case answer.Verdict != VerdictProject && answer.Behavior != "":
		return errors.New("only a project verdict holds a behavior")
	case utf8.RuneCountInString(answer.Behavior) > whyLimit:
		return fmt.Errorf("a behavior runs past %d characters, so move the detail into notes", whyLimit)
	case strings.Contains(answer.Behavior, "\n"):
		return errors.New("a behavior must be one line, so move the detail into notes")
	case utf8.RuneCountInString(answer.Notes) > notesLimit:
		return fmt.Errorf("notes run past %d characters", notesLimit)
	case !isPattern && (len(answer.Instances) > 0 || len(answer.Lacking) > 0):
		return errors.New("a literal file's answer names no instances")
	}
	return nil
}

func ValidAnswerList(answers []Answer, isPattern bool) error {
	general := 0
	named := map[string]bool{}
	for _, answer := range answers {
		if err := ValidAnswer(answer, isPattern); err != nil {
			return err
		}
		if len(answer.Instances) == 0 {
			general++
		}
		for _, instance := range answer.Instances {
			if named[instance] {
				return fmt.Errorf("two answers name %s, so exactly one could apply", instance)
			}
			named[instance] = true
		}
	}
	if general > 1 {
		return errors.New("two answers name no instance, so exactly one could apply")
	}
	return nil
}

func EmptyAnswers() Answers {
	return Answers{Files: map[string]map[string][]Answer{}, Patterns: map[string]map[string]map[string][]Answer{}}
}

func parseAnswers(data []byte) (Answers, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	answers := EmptyAnswers()
	if err := decoder.Decode(&answers); err != nil {
		return Answers{}, config.Mistake(answersFile, err)
	}
	if answers.Files == nil {
		answers.Files = map[string]map[string][]Answer{}
	}
	if answers.Patterns == nil {
		answers.Patterns = map[string]map[string]map[string][]Answer{}
	}

	for key, byID := range answers.Files {
		for _, list := range byID {
			if err := ValidAnswerList(list, false); err != nil {
				return Answers{}, fmt.Errorf("%s: %s: %w", answersFile, key, err)
			}
		}
	}
	for pattern, byFile := range answers.Patterns {
		for templatePath, byID := range byFile {
			for id, list := range byID {
				wholeFile := id == WholeFileID
				for _, answer := range list {
					if wholeFile == (len(answer.Lacking) > 0) {
						return Answers{}, fmt.Errorf("%s: %s:%s: a block answer records what each instance lacked, and a whole-file answer records nothing", answersFile, pattern, templatePath)
					}
				}
				if err := ValidAnswerList(list, true); err != nil {
					return Answers{}, fmt.Errorf("%s: %s:%s: %w", answersFile, pattern, templatePath, err)
				}
			}
		}
	}

	return answers, nil
}

// Reads the answers file's comparisons, each comparison's answers kept raw until its own parse.
func ReadComparisons(projectRoot string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(projectRoot, answersFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}

	comparisons, err := config.ComparisonTables(answersFile, data)
	if err != nil {
		return nil, err
	}
	// Every comparison parses on read, so a file in another shape is refused rather than read as holding nothing.
	for _, name := range slices.Sorted(maps.Keys(comparisons)) {
		if _, err := parseAnswers(comparisons[name]); err != nil {
			return nil, fmt.Errorf("the answers of %s: %w", name, err)
		}
	}
	return comparisons, nil
}

// Removes a comparison's answers from the file whole, for a comparison the config no longer names.
func RemoveComparison(projectRoot, comparison string) error {
	comparisons, err := ReadComparisons(projectRoot)
	if err != nil {
		return err
	}
	delete(comparisons, comparison)

	return writeComparisons(projectRoot, comparisons)
}

// Writes every comparison's answers under version and comparison through the encoder, which sorts keys, so the same answers write the same bytes.
func writeComparisons(projectRoot string, comparisons map[string]json.RawMessage) error {
	file := struct {
		Version    int                `toml:"version"`
		Comparison map[string]Answers `toml:"comparison,omitempty"`
	}{Version: config.Version, Comparison: map[string]Answers{}}
	for name, raw := range comparisons {
		var recorded Answers
		if err := json.Unmarshal(raw, &recorded); err != nil {
			return err
		}
		file.Comparison[name] = recorded
	}

	var data bytes.Buffer
	encoder := toml.NewEncoder(&data)
	encoder.Indent = ""
	if err := encoder.Encode(file); err != nil {
		return err
	}
	return replaceAnswers(filepath.Join(projectRoot, answersFile), data.Bytes())
}

// Replaces the answers file whole, so a command reading it beside this one never finds half of it.
func replaceAnswers(target string, data []byte) error {
	// A symlink stays one, and the file it points to is replaced.
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	mode := os.FileMode(0o644)
	info, statErr := os.Stat(target)
	if statErr == nil {
		mode = info.Mode().Perm()
	}

	partial := filepath.Join(filepath.Dir(target), answersCopy)
	if err := os.Remove(partial); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err := os.WriteFile(partial, data, mode)
	if err == nil && statErr == nil {
		// Creating a file masks its mode, so an existing file's is set again.
		err = os.Chmod(partial, mode)
	}
	if err == nil {
		err = replaceFile(partial, target)
	}
	if err != nil {
		os.Remove(partial)
	}
	return err
}

func ReadAnswers(projectRoot, comparison string) (Answers, error) {
	comparisons, err := ReadComparisons(projectRoot)
	if err != nil {
		return Answers{}, err
	}
	raw, found := comparisons[comparison]
	if !found {
		return EmptyAnswers(), nil
	}

	return parseAnswers(raw)
}

// Writes one comparison's answers, keeping every other comparison's as they stand.
func WriteAnswers(projectRoot, comparison string, answers Answers) error {
	comparisons, err := ReadComparisons(projectRoot)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	comparisons[comparison] = encoded

	return writeComparisons(projectRoot, comparisons)
}

func HunkAnswer(answers Answers, projectPath, id string) (Answer, bool) {
	list := answers.Files[projectPath][id]
	if len(list) == 0 {
		return Answer{}, false
	}
	return list[0], true
}

func FolderAnswer(answers Answers, projectPath string) (Answer, bool) {
	// An answer naming the file itself outranks a glob covering it.
	if list := answers.Files[projectPath][WholeFileID]; len(list) > 0 {
		return list[0], true
	}

	// Among globs, the first in sorted order answers, so the choice never depends on map order.
	for _, key := range slices.Sorted(maps.Keys(answers.Files)) {
		list := answers.Files[key][WholeFileID]
		if files.IsGlob(key) && len(list) > 0 && files.Matches(key, projectPath) {
			return list[0], true
		}
	}
	return Answer{}, false
}

// The answer in a list that applies to an instance: one naming it, or else the one naming none.
func answerForInstance(list []Answer, instance string) (Answer, bool) {
	for _, answer := range list {
		if slices.Contains(answer.Instances, instance) {
			return answer, true
		}
	}
	for _, answer := range list {
		if len(answer.Instances) == 0 {
			return answer, true
		}
	}
	return Answer{}, false
}

const WholeFileID = "file"

func FileAnswer(answers Answers, pattern, templatePath, instance string) (Answer, bool) {
	return answerForInstance(answers.Patterns[pattern][templatePath][WholeFileID], instance)
}

func BlockAnswer(answers Answers, lacking diff.Lacking, pattern, templatePath string) (Answer, bool) {
	answer, found := answerForInstance(answers.Patterns[pattern][templatePath][lacking.Block.ID], lacking.Instance)
	if !found || answer.Lacking[lacking.Instance] != lacking.Hash {
		return Answer{}, false
	}
	return answer, true
}
