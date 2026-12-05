package parity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type Verdict string

const (
	verdictProject   Verdict = "project"
	verdictReference Verdict = "reference"
	verdictAlign     Verdict = "align"
)

type Answer struct {
	Why       string            `json:"why"`
	Verdict   Verdict           `json:"verdict"`
	Instances []string          `json:"instances,omitempty"`
	Lacking   map[string]string `json:"lacking,omitempty"`
	Notes     string            `json:"notes,omitempty"`
}

// Answers for literal files, keyed by project path or a folder glob, and for patterns, keyed by pattern and template file, each then by id.
// An answer with no id, a folder glob's or a whole template file's, sits under the empty id.
type Answers struct {
	Files    map[string]map[string][]Answer            `json:"files"`
	Patterns map[string]map[string]map[string][]Answer `json:"patterns"`
}

const answersFile = "parity.answers.json"

const (
	whyLimit   = 160
	notesLimit = 2048
)

// Says whether a key answered with no id covers a file only one side holds: the file named exactly, or one a glob matches.
func covers(key, projectPath string) bool {
	return key == projectPath || isGlob(key) && matches(key, projectPath)
}

func isGlob(key string) bool {
	return strings.ContainsAny(key, "*?[")
}

var verdicts = map[Verdict]bool{verdictProject: true, verdictReference: true, verdictAlign: true}

func validAnswer(answer Answer, isPattern bool) error {
	why := strings.TrimSpace(answer.Why)
	switch {
	case why == "":
		return errors.New("an answer needs a reason")
	case utf8.RuneCountInString(answer.Why) > whyLimit:
		return fmt.Errorf("a reason runs past %d characters, so move the detail into notes", whyLimit)
	case strings.Contains(answer.Why, "\n"):
		return errors.New("a reason must be one line, so move the detail into notes")
	case !verdicts[answer.Verdict]:
		return fmt.Errorf("the verdict %q is not project, reference or align", answer.Verdict)
	case utf8.RuneCountInString(answer.Notes) > notesLimit:
		return fmt.Errorf("notes run past %d characters", notesLimit)
	case !isPattern && (len(answer.Instances) > 0 || len(answer.Lacking) > 0):
		return errors.New("a literal file's answer names no instances")
	}
	return nil
}

func validAnswerList(answers []Answer, isPattern bool) error {
	general := 0
	named := map[string]bool{}
	for _, answer := range answers {
		if err := validAnswer(answer, isPattern); err != nil {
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

func emptyAnswers() Answers {
	return Answers{Files: map[string]map[string][]Answer{}, Patterns: map[string]map[string]map[string][]Answer{}}
}

func parseAnswers(data []byte) (Answers, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	answers := emptyAnswers()
	if err := decoder.Decode(&answers); err != nil {
		return Answers{}, fmt.Errorf("%s: %w", answersFile, err)
	}
	if answers.Files == nil {
		answers.Files = map[string]map[string][]Answer{}
	}
	if answers.Patterns == nil {
		answers.Patterns = map[string]map[string]map[string][]Answer{}
	}

	for key, byID := range answers.Files {
		for _, list := range byID {
			if err := validAnswerList(list, false); err != nil {
				return Answers{}, fmt.Errorf("%s: %s: %w", answersFile, key, err)
			}
		}
	}
	for pattern, byFile := range answers.Patterns {
		for templatePath, byID := range byFile {
			for id, list := range byID {
				for _, answer := range list {
					if (id == wholeFileID) == (len(answer.Lacking) > 0) {
						return Answers{}, fmt.Errorf("%s: %s:%s: a block answer records what each instance lacked, and a whole-file answer records nothing", answersFile, pattern, templatePath)
					}
				}
				if err := validAnswerList(list, true); err != nil {
					return Answers{}, fmt.Errorf("%s: %s:%s: %w", answersFile, pattern, templatePath, err)
				}
			}
		}
	}

	return answers, nil
}

// Reads the answers file's comparisons, each comparison's answers kept raw until its own parse.
func readComparisons(projectRoot string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(projectRoot, answersFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}

	var comparisons map[string]json.RawMessage
	if err := json.Unmarshal(data, &comparisons); err != nil || comparisons == nil {
		return nil, fmt.Errorf("%s must hold an object of answers keyed by comparison", answersFile)
	}
	// Every comparison parses on read, so a file in another shape is refused rather than read as holding nothing.
	for _, name := range sortedKeys(comparisons) {
		if _, err := parseAnswers(comparisons[name]); err != nil {
			return nil, fmt.Errorf("%s must hold answers keyed by comparison, and %q is not one: %w", answersFile, name, err)
		}
	}
	return comparisons, nil
}

// Removes a comparison's answers from the file whole, for a comparison the config no longer names.
func removeComparison(projectRoot, comparison string) error {
	comparisons, err := readComparisons(projectRoot)
	if err != nil {
		return err
	}
	delete(comparisons, comparison)

	data, err := json.MarshalIndent(comparisons, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(projectRoot, answersFile), append(data, '\n'), 0o644)
}

func readAnswers(projectRoot, comparison string) (Answers, error) {
	comparisons, err := readComparisons(projectRoot)
	if err != nil {
		return Answers{}, err
	}
	raw, found := comparisons[comparison]
	if !found {
		return emptyAnswers(), nil
	}

	return parseAnswers(raw)
}

// Writes one comparison's answers, keeping every other comparison's as they stand.
func writeAnswers(projectRoot, comparison string, answers Answers) error {
	comparisons, err := readComparisons(projectRoot)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	comparisons[comparison] = encoded

	data, err := json.MarshalIndent(comparisons, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(projectRoot, answersFile), append(data, '\n'), 0o644)
}

func hunkAnswer(answers Answers, projectPath, id string) (Answer, bool) {
	list := answers.Files[projectPath][id]
	if len(list) == 0 {
		return Answer{}, false
	}
	return list[0], true
}

func folderAnswer(answers Answers, projectPath string) (Answer, bool) {
	// An answer naming the file itself outranks a glob covering it.
	if list := answers.Files[projectPath][wholeFileID]; len(list) > 0 {
		return list[0], true
	}

	// Among globs, the first in sorted order answers, so the choice never depends on map order.
	for _, key := range sortedKeys(answers.Files) {
		list := answers.Files[key][wholeFileID]
		if isGlob(key) && len(list) > 0 && matches(key, projectPath) {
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

const wholeFileID = ""

func fileAnswer(answers Answers, pattern, templatePath, instance string) (Answer, bool) {
	return answerForInstance(answers.Patterns[pattern][templatePath][wholeFileID], instance)
}

func blockAnswer(answers Answers, lacking Lacking, pattern, templatePath string) (Answer, bool) {
	answer, found := answerForInstance(answers.Patterns[pattern][templatePath][lacking.Block.ID], lacking.Instance)
	if !found || answer.Lacking[lacking.Instance] != lacking.Hash {
		return Answer{}, false
	}
	return answer, true
}
