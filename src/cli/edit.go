package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/pairs"
)

// What a parity answer command asks to record.
type answerRequest struct {
	Key       string
	ID        string
	Instances []string
	Answer    answers.Answer
	Against   string
	EveryHunk bool
}

// Collects each --instance flag, since an answer may name several instances.
type instanceFlags []string

func (flags *instanceFlags) String() string {
	return strings.Join(*flags, ",")
}

func (flags *instanceFlags) Set(value string) error {
	*flags = append(*flags, value)
	return nil
}

// Reads the key, an optional id and any --instance flags that answer and forget share, leaving the flag set ready for the command's own flags.
func parseKeyArgs(command string, args []string, flags *flag.FlagSet, instances *instanceFlags) (string, string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", "", fmt.Errorf("%s needs a key first", command)
	}
	key, rest := args[0], args[1:]
	id := answers.WholeFileID
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		id, rest = rest[0], rest[1:]
	}

	flags.SetOutput(io.Discard)
	flags.Var(instances, "instance", "")
	if err := flags.Parse(rest); err != nil {
		return "", "", err
	}
	if flags.NArg() > 0 {
		return "", "", fmt.Errorf("unexpected arguments %v", flags.Args())
	}
	return key, id, nil
}

func parseAnswerArgs(args []string) (answerRequest, error) {
	flags := flag.NewFlagSet("answer", flag.ContinueOnError)
	verdict := flags.String("verdict", "", "")
	why := flags.String("why", "", "")
	behavior := flags.String("behavior", "", "")
	notes := flags.String("notes", "", "")
	against := flags.String("against", "", "")
	everyHunk := flags.Bool("every-hunk", false, "")
	var instances instanceFlags
	key, id, err := parseKeyArgs("answer", args, flags, &instances)
	if err != nil {
		return answerRequest{}, err
	}
	if *everyHunk && id != answers.WholeFileID {
		return answerRequest{}, errors.New("--every-hunk answers every unanswered hunk, so it takes no id")
	}

	request := answerRequest{Key: key, ID: id, Instances: instances, Against: *against, EveryHunk: *everyHunk}
	request.Answer = answers.Answer{Why: strings.TrimSpace(*why), Verdict: answers.Verdict(*verdict), Behavior: strings.TrimSpace(*behavior), Notes: strings.TrimSpace(*notes)}
	if !answers.Verdicts[request.Answer.Verdict] {
		return answerRequest{}, fmt.Errorf("the verdict %q is not project, reference or align", *verdict)
	}
	if request.Answer.Why == "" {
		return answerRequest{}, errors.New("an answer needs a reason in --why")
	}
	if request.Answer.Verdict == answers.VerdictProject && request.Answer.Behavior == "" {
		return answerRequest{}, errNeedsBehavior
	}
	return request, nil
}

// Names an answer list as its key and id, leaving off the id of a whole-file answer, so the name works as forget's arguments.
func answerName(key, id string) string {
	if id == answers.WholeFileID {
		return key
	}
	return key + " " + id
}

// Splits a key into a pattern and its template file when the part before its colon names a pattern the config or the answers hold, so a path holding a colon stays a path and a removed pattern's answers stay reachable.
func patternKeyOf(key string, comparisonConfig config.Config, recorded answers.Answers) (string, string, bool) {
	pattern, templatePath, hasColon := strings.Cut(key, ":")
	if !hasColon {
		return "", "", false
	}
	_, answered := recorded.Patterns[pattern]
	configured := slices.ContainsFunc(comparisonConfig.Patterns, func(candidate config.Pattern) bool { return candidate.Name == pattern })
	return pattern, templatePath, answered || configured
}

// Keeps the lacking hashes of the given instances, so an answer never holds a hash for an instance it no longer names.
func lackingOf(lacking map[string]string, instances []string) map[string]string {
	if lacking == nil {
		return nil
	}
	kept := map[string]string{}
	for _, instance := range instances {
		if hash, found := lacking[instance]; found {
			kept[instance] = hash
		}
	}
	return kept
}

// Puts an answer into a list: a general one replaces the general one, and one naming instances takes them out of every other answer naming them, dropping an answer left naming none.
func merged(list []answers.Answer, answer answers.Answer, taken map[string]bool) []answers.Answer {
	result := make([]answers.Answer, 0, len(list)+1)
	for _, existing := range list {
		if len(existing.Instances) == 0 {
			if len(answer.Instances) > 0 {
				result = append(result, existing)
			}
			continue
		}

		kept := slices.DeleteFunc(slices.Clone(existing.Instances), func(name string) bool { return taken[name] })
		if len(kept) == 0 {
			continue
		}
		existing.Instances = kept
		existing.Lacking = lackingOf(existing.Lacking, kept)
		result = append(result, existing)
	}
	return append(result, answer)
}

func answerLiteral(recorded *answers.Answers, differences check.Differences, request answerRequest) error {
	if err := validLiteral(request); err != nil {
		return err
	}

	if request.ID == answers.WholeFileID {
		covered := slices.ContainsFunc(differences.OneSided, func(pair pairs.LiteralPair) bool { return answers.Covers(request.Key, pair.ProjectPath) })
		if !covered {
			return fmt.Errorf("%s names no file only one side has, and a hunk's answer takes its id", request.Key)
		}
	} else {
		found := slices.ContainsFunc(differences.Hunks[request.Key], func(hunk diff.Hunk) bool { return hunk.ID == request.ID })
		if !found {
			return fmt.Errorf("%s has no hunk %q", request.Key, request.ID)
		}
	}
	if recorded.Files[request.Key] == nil {
		recorded.Files[request.Key] = map[string][]answers.Answer{}
	}
	recorded.Files[request.Key][request.ID] = merged(recorded.Files[request.Key][request.ID], request.Answer, nil)
	return answers.ValidAnswerList(recorded.Files[request.Key][request.ID], false)
}

func validLiteral(request answerRequest) error {
	if len(request.Instances) > 0 {
		return errors.New("a literal file's answer names no instances")
	}
	return answers.ValidAnswer(request.Answer, false)
}

// Records one answer on each hunk of a literal file that holds none yet, in one walk of its hunks, so a repeated id finds itself answered, returning the ids it wrote.
func answerEveryHunk(recorded *answers.Answers, differences check.Differences, request answerRequest) ([]string, error) {
	var ids []string
	for _, hunk := range differences.Hunks[request.Key] {
		if len(recorded.Files[request.Key][hunk.ID]) > 0 {
			continue
		}
		// The answer is judged on the first hunk it would go on, so a file with none unanswered says so first, and each hunk holding none takes it as its only answer.
		if len(ids) == 0 {
			if err := validLiteral(request); err != nil {
				return nil, err
			}
			if recorded.Files[request.Key] == nil {
				recorded.Files[request.Key] = map[string][]answers.Answer{}
			}
		}
		recorded.Files[request.Key][hunk.ID] = []answers.Answer{request.Answer}
		ids = append(ids, hunk.ID)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s has no unanswered hunk", request.Key)
	}
	return ids, nil
}

func answerPattern(recorded *answers.Answers, differences check.Differences, pattern, templatePath string, request answerRequest) error {
	answer := request.Answer
	answer.Instances = request.Instances
	// Each named instance is marked as the pattern's instances show it, so the walk stops once all are found and every name is marked by the time merged reads the set.
	requested := make(map[string]bool, len(request.Instances))
	for _, name := range request.Instances {
		requested[name] = false
	}
	found := 0
	for _, instance := range differences.Instances[pattern] {
		if found == len(requested) {
			break
		}
		if marked, named := requested[instance.Name]; named && !marked {
			requested[instance.Name] = true
			found++
		}
	}
	named := func(name string) bool { return len(request.Instances) == 0 || requested[name] }
	for _, name := range request.Instances {
		if !requested[name] {
			return fmt.Errorf("%s is not an instance of %s", name, pattern)
		}
	}

	if request.ID == answers.WholeFileID {
		lacking := slices.ContainsFunc(differences.LackingFiles[pattern][templatePath], func(instance pairs.Instance) bool { return named(instance.Name) })
		if !lacking {
			return fmt.Errorf("no instance lacks %s", check.PatternKey(pattern, templatePath))
		}
	} else {
		answer.Lacking = map[string]string{}
		for _, entry := range differences.Lacking[pattern][templatePath] {
			if entry.Block.ID == request.ID && named(entry.Instance) {
				answer.Lacking[entry.Instance] = entry.Hash
			}
		}
		if len(answer.Lacking) == 0 {
			return fmt.Errorf("%s has no block %q lacking in those instances", check.PatternKey(pattern, templatePath), request.ID)
		}
	}
	if err := answers.ValidAnswer(answer, true); err != nil {
		return err
	}

	if recorded.Patterns[pattern] == nil {
		recorded.Patterns[pattern] = map[string]map[string][]answers.Answer{}
	}
	if recorded.Patterns[pattern][templatePath] == nil {
		recorded.Patterns[pattern][templatePath] = map[string][]answers.Answer{}
	}
	list := merged(recorded.Patterns[pattern][templatePath][request.ID], answer, requested)
	recorded.Patterns[pattern][templatePath][request.ID] = list
	return answers.ValidAnswerList(list, true)
}

// Removes the answers under a key and id, or only the named instances from them, deleting maps left empty.
func forget(recorded *answers.Answers, comparisonConfig config.Config, key, id string, instances []string) error {
	pattern, templatePath, isPattern := patternKeyOf(key, comparisonConfig, *recorded)
	var list []answers.Answer
	if isPattern {
		list = recorded.Patterns[pattern][templatePath][id]
	}
	// A literal key holding a colon is looked up as a path when no pattern answer matches it.
	if len(list) == 0 {
		isPattern = false
		list = recorded.Files[key][id]
	}
	if len(list) == 0 {
		return fmt.Errorf("no answer is recorded for %s", answerName(key, id))
	}

	// With no instance named every answer goes, and with some only those instances leave the answers naming them.
	var kept []answers.Answer
	if len(instances) > 0 {
		removed := false
		leaving := make(map[string]bool, len(instances))
		for _, name := range instances {
			leaving[name] = true
		}
		for _, answer := range list {
			remaining := slices.DeleteFunc(slices.Clone(answer.Instances), func(name string) bool { return leaving[name] })
			removed = removed || len(remaining) < len(answer.Instances)
			if len(answer.Instances) == 0 || len(remaining) > 0 {
				if len(answer.Instances) > 0 {
					answer.Instances = remaining
					answer.Lacking = lackingOf(answer.Lacking, remaining)
				}
				kept = append(kept, answer)
			}
		}
		if !removed {
			return fmt.Errorf("no answer for %s names those instances", answerName(key, id))
		}
	}

	if !isPattern {
		recorded.Files[key][id] = kept
		if len(kept) == 0 {
			delete(recorded.Files[key], id)
		}
		if len(recorded.Files[key]) == 0 {
			delete(recorded.Files, key)
		}
		return nil
	}

	recorded.Patterns[pattern][templatePath][id] = kept
	if len(kept) == 0 {
		delete(recorded.Patterns[pattern][templatePath], id)
	}
	if len(recorded.Patterns[pattern][templatePath]) == 0 {
		delete(recorded.Patterns[pattern], templatePath)
	}
	if len(recorded.Patterns[pattern]) == 0 {
		delete(recorded.Patterns, pattern)
	}
	return nil
}
