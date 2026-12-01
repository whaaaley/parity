package parity

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

// What a parity answer command asks to record.
type AnswerRequest struct {
	Key       string
	ID        string
	Instances []string
	Answer    Answer
	Against   string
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
	id := wholeFileID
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

func parseAnswerArgs(args []string) (AnswerRequest, error) {
	flags := flag.NewFlagSet("answer", flag.ContinueOnError)
	verdict := flags.String("verdict", "", "")
	why := flags.String("why", "", "")
	notes := flags.String("notes", "", "")
	against := flags.String("against", "", "")
	var instances instanceFlags
	key, id, err := parseKeyArgs("answer", args, flags, &instances)
	if err != nil {
		return AnswerRequest{}, err
	}

	request := AnswerRequest{Key: key, ID: id, Instances: instances, Against: *against}
	request.Answer = Answer{Why: strings.TrimSpace(*why), Verdict: Verdict(*verdict), Notes: strings.TrimSpace(*notes)}
	if !verdicts[request.Answer.Verdict] {
		return AnswerRequest{}, fmt.Errorf("the verdict %q is not project, reference or align", *verdict)
	}
	if request.Answer.Why == "" {
		return AnswerRequest{}, errors.New("an answer needs a reason in --why")
	}
	return request, nil
}

// Splits a key into a pattern and its template file when the part before its colon names a pattern the config or the answers hold, so a path holding a colon stays a path and a removed pattern's answers stay reachable.
func patternKeyOf(key string, config Config, answers Answers) (string, string, bool) {
	pattern, templatePath, hasColon := strings.Cut(key, ":")
	if !hasColon {
		return "", "", false
	}
	_, answered := answers.Patterns[pattern]
	configured := slices.ContainsFunc(config.Patterns, func(candidate Pattern) bool { return candidate.Name == pattern })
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
func merged(list []Answer, answer Answer) []Answer {
	result := make([]Answer, 0, len(list)+1)
	for _, existing := range list {
		if len(existing.Instances) == 0 {
			if len(answer.Instances) > 0 {
				result = append(result, existing)
			}
			continue
		}

		kept := slices.DeleteFunc(slices.Clone(existing.Instances), func(name string) bool { return slices.Contains(answer.Instances, name) })
		if len(kept) == 0 {
			continue
		}
		existing.Instances = kept
		existing.Lacking = lackingOf(existing.Lacking, kept)
		result = append(result, existing)
	}
	return append(result, answer)
}

func answerLiteral(answers *Answers, differences Differences, request AnswerRequest) error {
	if len(request.Instances) > 0 {
		return errors.New("a literal file's answer names no instances")
	}
	if err := validAnswer(request.Answer, false); err != nil {
		return err
	}

	if request.ID == wholeFileID {
		covered := slices.ContainsFunc(differences.OneSided, func(pair LiteralPair) bool { return covers(request.Key, pair.ProjectPath) })
		if !covered {
			return fmt.Errorf("%s names no file only one side has, and a hunk's answer takes its id", request.Key)
		}
	} else {
		found := slices.ContainsFunc(differences.Hunks[request.Key], func(hunk Hunk) bool { return hunk.ID == request.ID })
		if !found {
			return fmt.Errorf("%s has no hunk %q", request.Key, request.ID)
		}
	}

	if answers.Files[request.Key] == nil {
		answers.Files[request.Key] = map[string][]Answer{}
	}
	answers.Files[request.Key][request.ID] = merged(answers.Files[request.Key][request.ID], request.Answer)
	return validAnswerList(answers.Files[request.Key][request.ID], false)
}

func answerPattern(answers *Answers, differences Differences, pattern, templatePath string, request AnswerRequest) error {
	answer := request.Answer
	answer.Instances = request.Instances
	named := func(name string) bool { return len(request.Instances) == 0 || slices.Contains(request.Instances, name) }
	for _, name := range request.Instances {
		known := slices.ContainsFunc(differences.Instances[pattern], func(instance Instance) bool { return instance.Name == name })
		if !known {
			return fmt.Errorf("%s is not an instance of %s", name, pattern)
		}
	}

	if request.ID == wholeFileID {
		lacking := slices.ContainsFunc(differences.LackingFiles[pattern][templatePath], func(instance Instance) bool { return named(instance.Name) })
		if !lacking {
			return fmt.Errorf("no instance lacks %s", patternKey(pattern, templatePath))
		}
	} else {
		answer.Lacking = map[string]string{}
		for _, entry := range differences.Lacking[pattern][templatePath] {
			if entry.Block.ID == request.ID && named(entry.Instance) {
				answer.Lacking[entry.Instance] = entry.Hash
			}
		}
		if len(answer.Lacking) == 0 {
			return fmt.Errorf("%s has no block %q lacking in those instances", patternKey(pattern, templatePath), request.ID)
		}
	}
	if err := validAnswer(answer, true); err != nil {
		return err
	}

	if answers.Patterns[pattern] == nil {
		answers.Patterns[pattern] = map[string]map[string][]Answer{}
	}
	if answers.Patterns[pattern][templatePath] == nil {
		answers.Patterns[pattern][templatePath] = map[string][]Answer{}
	}
	list := merged(answers.Patterns[pattern][templatePath][request.ID], answer)
	answers.Patterns[pattern][templatePath][request.ID] = list
	return validAnswerList(list, true)
}

// Removes the answers under a key and id, or only the named instances from them, deleting maps left empty.
func forget(answers *Answers, config Config, key, id string, instances []string) error {
	pattern, templatePath, isPattern := patternKeyOf(key, config, *answers)
	var list []Answer
	if isPattern {
		list = answers.Patterns[pattern][templatePath][id]
	}
	// A literal key holding a colon is looked up as a path when no pattern answer matches it.
	if len(list) == 0 {
		isPattern = false
		list = answers.Files[key][id]
	}
	if len(list) == 0 {
		return fmt.Errorf("no answer is recorded for %s", strings.TrimSpace(key+" "+id))
	}

	// With no instance named every answer goes, and with some only those instances leave the answers naming them.
	var kept []Answer
	if len(instances) > 0 {
		removed := false
		for _, answer := range list {
			remaining := slices.DeleteFunc(slices.Clone(answer.Instances), func(name string) bool { return slices.Contains(instances, name) })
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
			return fmt.Errorf("no answer for %s names those instances", strings.TrimSpace(key+" "+id))
		}
	}

	if !isPattern {
		answers.Files[key][id] = kept
		if len(kept) == 0 {
			delete(answers.Files[key], id)
		}
		if len(answers.Files[key]) == 0 {
			delete(answers.Files, key)
		}
		return nil
	}

	answers.Patterns[pattern][templatePath][id] = kept
	if len(kept) == 0 {
		delete(answers.Patterns[pattern][templatePath], id)
	}
	if len(answers.Patterns[pattern][templatePath]) == 0 {
		delete(answers.Patterns[pattern], templatePath)
	}
	if len(answers.Patterns[pattern]) == 0 {
		delete(answers.Patterns, pattern)
	}
	return nil
}
