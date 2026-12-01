package parity

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

const usage = `usage:
  parity check [--all] [<path>...]
  parity diff <path>
  parity answer <key> [<id>] [--instance <name>...] --verdict project|reference|align --why <reason> [--notes <text>]
  parity forget <key> [<id>] [--instance <name>...]`

func runCheck(projectRoot string, args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	all := flags.Bool("all", false, "")
	if err := flags.Parse(args); err != nil {
		return 2, err
	}
	paths := flags.Args()
	for _, given := range paths {
		if strings.HasPrefix(given, "-") {
			return 2, fmt.Errorf("%s comes after a path, so put flags first\n%s", given, usage)
		}
	}

	work, err := loadWorkspace(projectRoot)
	if err != nil {
		return 2, err
	}
	if err := heldPaths(work, paths); err != nil {
		return 2, err
	}

	narrowed := narrow(work.differences, work.config, paths, work.project.files)
	report := check(narrowed, narrowAnswers(work.answers, narrowed, paths))
	fmt.Fprint(out, render(report, *all))
	return exitCode(report), nil
}

func runDiff(projectRoot string, args []string, out io.Writer) (int, error) {
	if len(args) != 1 {
		return 2, fmt.Errorf("diff takes one path\n%s", usage)
	}
	target := args[0]

	work, err := loadWorkspace(projectRoot)
	if err != nil {
		return 2, err
	}
	differences, answers := work.differences, work.answers

	if hunks, found := differences.Hunks[target]; found {
		fmt.Fprint(out, renderHunks(target, hunks, answers))
		return 0, nil
	}

	for _, pair := range differences.OneSided {
		if pair.ProjectPath != target {
			continue
		}
		where, read, name := "the project", work.project.read, pair.ProjectPath
		if pair.Side == referenceOnly {
			where, read, name = "the template", work.reference.read, pair.ReferencePath
		}
		content, err := read(name)
		if err != nil {
			return 2, err
		}
		var text strings.Builder
		if isBinary(content) {
			fmt.Fprintf(&text, "%s, only in %s, binary, %d bytes\n", target, where, len(content))
		} else {
			fmt.Fprintf(&text, "%s, only in %s\n", target, where)
		}
		if answer, found := folderAnswer(answers, target); found {
			writeAnswer(&text, "", answer)
		}
		if !isBinary(content) {
			text.Write(content)
		}
		fmt.Fprint(out, text.String())
		return 0, nil
	}

	pairs, err := pairPatterns(work.config, work.reference.files, work.project.files)
	if err != nil {
		return 2, err
	}
	for _, pair := range pairs {
		if pair.ProjectPath != target || !pair.Present {
			continue
		}
		var own []Lacking
		for _, entry := range differences.Lacking[pair.Pattern][pair.TemplatePath] {
			if entry.Instance == pair.Instance.Name {
				own = append(own, entry)
			}
		}
		if len(own) == 0 {
			fmt.Fprintf(out, "%s holds every block of %s\n", target, patternKey(pair.Pattern, pair.TemplatePath))
			return 0, nil
		}
		fmt.Fprint(out, renderBlocks(pair.Pattern, pair.TemplatePath, own, answers))
		return 0, nil
	}

	for _, pattern := range work.config.Patterns {
		templatePath, found := strings.CutPrefix(target, pattern.From+"/")
		if !found || !slices.Contains(work.reference.files, target) {
			continue
		}
		var text strings.Builder
		text.WriteString(renderBlocks(pattern.Name, templatePath, differences.Lacking[pattern.Name][templatePath], answers))
		for _, instance := range differences.LackingFiles[pattern.Name][templatePath] {
			fmt.Fprintf(&text, "%s: %s lacks the whole file\n", patternKey(pattern.Name, templatePath), instance.Name)
			if answer, found := fileAnswer(answers, pattern.Name, templatePath, instance.Name); found {
				writeAnswer(&text, "  ", answer)
			}
		}
		if text.Len() == 0 {
			text.WriteString(target + " is held by every instance\n")
		}
		fmt.Fprint(out, text.String())
		return 0, nil
	}

	for _, instances := range differences.Instances {
		for _, instance := range instances {
			if strings.HasPrefix(target, instance.Folder+"/") && slices.Contains(work.project.files, target) {
				fmt.Fprintf(out, "%s is %s's own, which no template file pairs with, so it is never compared\n", target, instance.Name)
				return 0, nil
			}
		}
	}

	held := slices.Contains(work.project.files, target) || slices.Contains(work.reference.files, target)
	if included(work.config, target) && held {
		fmt.Fprintf(out, "%s does not differ\n", target)
		return 0, nil
	}
	return 2, fmt.Errorf("%s is not compared: the config has it excluded, or neither side holds it", target)
}

func runAnswer(projectRoot string, args []string, out io.Writer) (int, error) {
	request, err := parseAnswerArgs(args)
	if err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}

	work, err := loadWorkspace(projectRoot)
	if err != nil {
		return 2, err
	}

	// Answering needs the pattern configured, since only a configured pattern has blocks to answer.
	pattern, templatePath, isPattern := patternKeyOf(request.Key, work.config, emptyAnswers())
	if isPattern {
		err = answerPattern(&work.answers, work.differences, pattern, templatePath, request)
	} else {
		err = answerLiteral(&work.answers, work.differences, request)
	}
	if err != nil {
		return 2, err
	}

	if err := writeAnswers(projectRoot, work.answers); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "answered %s: %s\n", strings.TrimSpace(request.Key+" "+request.ID), request.Answer.Verdict)
	return 0, nil
}

// Removes the answers under a key and id, or only the named instances from them, so a stale answer can be cleared without editing the file.
func runForget(projectRoot string, args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("forget", flag.ContinueOnError)
	var instances instanceFlags
	key, id, err := parseKeyArgs("forget", args, flags, &instances)
	if err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}

	config, err := loadConfig(projectRoot)
	if err != nil {
		return 2, err
	}
	answers, err := readAnswers(projectRoot)
	if err != nil {
		return 2, err
	}

	if err := forget(&answers, config, key, id, instances); err != nil {
		return 2, err
	}
	if err := writeAnswers(projectRoot, answers); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "forgot %s\n", strings.TrimSpace(key+" "+id))
	return 0, nil
}

func run(projectRoot string, args []string, out io.Writer) (int, error) {
	if len(args) == 0 {
		return 2, fmt.Errorf("%s", usage)
	}

	switch args[0] {
	case "check":
		return runCheck(projectRoot, args[1:], out)
	case "diff":
		return runDiff(projectRoot, args[1:], out)
	case "answer":
		return runAnswer(projectRoot, args[1:], out)
	case "forget":
		return runForget(projectRoot, args[1:], out)
	default:
		return 2, fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

// Runs one parity command against the project at the working directory, returning the process's exit code.
func Run(args []string, out, stderr io.Writer) int {
	projectRoot, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	code, err := run(projectRoot, args, out)
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	return code
}
