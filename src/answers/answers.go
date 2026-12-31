package answers

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/parity/lib/filelock"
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

const (
	whyLimit   = config.WhyLimit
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

func parseAnswers(file string, data []byte) (Answers, error) {
	answers := EmptyAnswers()
	if err := config.Decode(file, data, &answers); err != nil {
		return Answers{}, err
	}

	for key, byID := range answers.Files {
		for _, list := range byID {
			if err := ValidAnswerList(list, false); err != nil {
				return Answers{}, fmt.Errorf("%s: %s: %w", file, key, err)
			}
		}
	}
	for pattern, byFile := range answers.Patterns {
		for templatePath, byID := range byFile {
			for id, list := range byID {
				wholeFile := id == WholeFileID
				for _, answer := range list {
					if wholeFile == (len(answer.Lacking) > 0) {
						return Answers{}, fmt.Errorf("%s: %s:%s: a block answer records what each instance lacked, and a whole-file answer records nothing", file, pattern, templatePath)
					}
				}
				if err := ValidAnswerList(list, true); err != nil {
					return Answers{}, fmt.Errorf("%s: %s:%s: %w", file, pattern, templatePath, err)
				}
			}
		}
	}

	return answers, nil
}

// Reads one comparison's answers from its own file, or none when it has no file yet.
func ReadAnswers(projectRoot, comparison string) (Answers, error) {
	file := config.AnswersFile(comparison)
	var data []byte
	err := filelock.WhenFree(func() (err error) {
		data, err = config.ReadFile(projectRoot, file)
		return err
	})
	if errors.Is(err, os.ErrNotExist) {
		return EmptyAnswers(), nil
	}
	if err != nil {
		return Answers{}, err
	}
	return parseAnswers(file, data)
}

// Writes one comparison's answers through the encoder, which sorts keys, so the same answers write the same bytes.
func WriteAnswers(projectRoot, comparison string, answers Answers) error {
	var data bytes.Buffer
	encoder := toml.NewEncoder(&data)
	encoder.Indent = ""
	if err := encoder.Encode(answers); err != nil {
		return err
	}
	file := config.AnswersFile(comparison)
	// The encoder passes other bytes through, and TOML could not be read back with them.
	if !utf8.Valid(data.Bytes()) {
		return fmt.Errorf("%s: a path or a text given is not UTF-8, which the file cannot hold", file)
	}
	return unwritten(file, replaceAnswers(filepath.Join(projectRoot, file), data.Bytes()))
}

// Removes a comparison's answers file, for a comparison the config no longer names.
func RemoveAnswers(projectRoot, comparison string) error {
	file := config.AnswersFile(comparison)
	return unwritten(file, os.Remove(filepath.Join(projectRoot, file)))
}

// Opens a failed write with the answers file's own name, since the system names the copy beside it, by its full path.
func unwritten(file string, err error) error {
	if err == nil {
		return nil
	}
	var onPath *os.PathError
	var onRename *os.LinkError
	switch {
	case errors.As(err, &onPath):
		err = onPath.Err
	case errors.As(err, &onRename):
		err = onRename.Err
	}
	return fmt.Errorf("%s: cannot be changed: %w", file, err)
}

// Replaces the answers file whole, so a command reading it beside this one never finds half of it.
func replaceAnswers(target string, data []byte) error {
	// The copy a write fills first is named after the comparison, so the next write clears one a killed command left.
	copyName := "." + filepath.Base(target) + ".tmp"
	// A symlink stays one, and the file it points to is replaced.
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	mode := os.FileMode(0o644)
	info, statErr := os.Stat(target)
	if statErr == nil {
		mode = info.Mode().Perm()
	}

	partial := filepath.Join(filepath.Dir(target), copyName)
	file, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, os.ErrExist) {
		// A copy a killed command left is cleared, but a link there may be one the answers file is reached through, and a file there may be the answers themselves.
		held, lookErr := os.Lstat(partial)
		if lookErr == nil && (held.Mode()&os.ModeSymlink != 0 || statErr == nil && os.SameFile(held, info)) {
			return fmt.Errorf("%s is a symlink or the answers file itself, so it cannot hold the partial copy", partial)
		}
		if lookErr == nil {
			lookErr = os.Remove(partial)
		}
		if lookErr != nil {
			return lookErr
		}
		file, err = os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	}
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && statErr == nil {
		// Creating a file masks its mode, so an existing file's is set again.
		err = os.Chmod(partial, mode)
	}
	if err == nil {
		err = filelock.Rename(partial, target)
	}
	if err != nil {
		os.Remove(partial)
	}
	return err
}

func HunkAnswer(answers Answers, projectPath, id string) (Answer, bool) {
	list := answers.Files[projectPath][id]
	if len(list) == 0 {
		return Answer{}, false
	}
	return list[0], true
}

// The glob keys holding a whole-file answer, in sorted order, for FolderAnswer to try.
func wholeFileGlobs(answers Answers) []string {
	globs := []string{}
	for key, byID := range answers.Files {
		if files.IsGlob(key) && len(byID[WholeFileID]) > 0 {
			globs = append(globs, key)
		}
	}
	slices.Sort(globs)
	return globs
}

// The whole-file answer for a file; globs keeps the sorted glob keys between calls, found on the first file no answer names, so a caller asking about many files sorts them once.
func FolderAnswer(answers Answers, globs *[]string, projectPath string) (Answer, bool) {
	// An answer naming the file itself outranks a glob covering it.
	if list := answers.Files[projectPath][WholeFileID]; len(list) > 0 {
		return list[0], true
	}
	if *globs == nil {
		*globs = wholeFileGlobs(answers)
	}

	// Among globs, the first in sorted order answers, so the choice never depends on map order.
	for _, key := range *globs {
		if files.Matches(key, projectPath) {
			return answers.Files[key][WholeFileID][0], true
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

// Finds each instance's answer in a list: the first lookup scans it, and a second indexes it once, so one lookup builds nothing and many never rescan.
func byInstance(list []Answer) func(instance string) (Answer, bool) {
	var named map[string]int
	general, lookups := -1, 0
	return func(instance string) (Answer, bool) {
		if lookups++; lookups == 1 || len(list) == 0 {
			return answerForInstance(list, instance)
		}
		if named == nil {
			named = map[string]int{}
			for index := len(list) - 1; index >= 0; index-- {
				for _, name := range list[index].Instances {
					named[name] = index
				}
				if len(list[index].Instances) == 0 {
					general = index
				}
			}
		}
		if index, found := named[instance]; found {
			return list[index], true
		}
		if general < 0 {
			return Answer{}, false
		}
		return list[general], true
	}
}

const WholeFileID = "file"

func FileAnswers(answers Answers, pattern, templatePath string) func(instance string) (Answer, bool) {
	return byInstance(answers.Patterns[pattern][templatePath][WholeFileID])
}

// A block answer holds only while its instance's lacking lines keep the hash it recorded.
func BlockAnswers(answers Answers, pattern, templatePath, id string) func(lacking diff.Lacking) (Answer, bool) {
	answerFor := byInstance(answers.Patterns[pattern][templatePath][id])
	return func(lacking diff.Lacking) (Answer, bool) {
		answer, found := answerFor(lacking.Instance)
		if !found || answer.Lacking[lacking.Instance] != lacking.Hash {
			return Answer{}, false
		}
		return answer, true
	}
}
