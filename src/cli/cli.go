package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/check"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/report"
	"github.com/whaaaley/parity/src/trust"
)

const usage = `usage:
  parity check [--all] [--skip-missing] [<path>...]
  parity diff [--against <comparison>] <path>
  parity answer <key> [<id>] [--against <comparison>] [--instance <name>...] --verdict project|reference|align --why <reason> [--behavior <text>] [--notes <text>]
  parity unlock <id> accept|reject --key <key>
  parity forget <key> [<id>] [--against <comparison>] [--instance <name>...]
  parity coverage [--against <comparison>]`

// Loads the named comparisons' workspaces in the order given.
func loadWorkspaces(root string, configs map[string]config.Config, names []string) ([]check.Workspace, error) {
	var works []check.Workspace
	for _, name := range names {
		work, err := check.LoadWorkspace(root, name, configs[name])
		if err != nil {
			return nil, fmt.Errorf("the comparison %s: %w", name, err)
		}
		works = append(works, work)
	}
	return works, nil
}

// Loads the one comparison a command names with --against, or the config's only comparison.
func workspaceFor(at place, against string) (check.Workspace, error) {
	configs, err := config.LoadConfigs(at.Root)
	if err != nil {
		return check.Workspace{}, err
	}
	comparison, err := check.PickComparison(configs, against)
	if err != nil {
		return check.Workspace{}, err
	}
	return check.LoadWorkspace(at.Root, comparison, configs[comparison])
}

type checkOptions struct {
	all         bool
	skipMissing bool
	paths       []string
}

func checkFlags(args []string) (checkOptions, error) {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	all := flags.Bool("all", false, "")
	skipMissing := flags.Bool("skip-missing", false, "")
	if err := flags.Parse(args); err != nil {
		return checkOptions{}, err
	}
	return checkOptions{all: *all, skipMissing: *skipMissing, paths: flags.Args()}, nil
}

func runCheck(at place, args []string, out io.Writer) (int, error) {
	options, err := checkFlags(args)
	if err != nil {
		return 2, err
	}
	paths := options.paths
	for _, given := range paths {
		if strings.HasPrefix(given, "-") {
			return 2, fmt.Errorf("%s comes after a path, so put flags first\n%s", given, usage)
		}
	}

	configs, err := config.LoadConfigs(at.Root)
	if err != nil {
		return 2, err
	}
	compared := maps.Clone(configs)
	if options.skipMissing {
		missing := missingReferences(at.Root, configs)
		for _, name := range slices.Sorted(maps.Keys(missing)) {
			fmt.Fprintf(out, "skipped %s: %s not found\n", name, configs[name].Reference)
			delete(compared, name)
		}
		if len(compared) == 0 {
			return 0, nil
		}
	}
	works, err := loadWorkspaces(at.Root, compared, slices.Sorted(maps.Keys(compared)))
	if err != nil {
		return 2, err
	}

	// A path is refused only when no comparison holds it, since each comparison covers its own files.
	for _, given := range paths {
		held := slices.ContainsFunc(works, func(work check.Workspace) bool { return check.HeldPaths(work, []string{given}) == nil })
		if !held {
			return 2, fmt.Errorf("no comparison holds %s, so the check would cover nothing: %w", given, errNotCompared)
		}
	}

	// Coverage counts every comparison, so it is taken before a narrowed check drops the ones its paths miss.
	coverage, err := check.CoverageOf(works)
	if err != nil {
		return 2, err
	}

	// A narrowed check reports only the comparisons a path touches, so one the path misses adds no empty section.
	if len(paths) > 0 {
		works = slices.DeleteFunc(works, func(work check.Workspace) bool {
			return !slices.ContainsFunc(paths, func(given string) bool { return check.HeldPaths(work, []string{given}) == nil })
		})
	}

	code := 0
	var results []checked
	// Answers under a comparison the config no longer names are stale whole, so the check fails until forget clears them.
	answered, err := answers.ReadComparisons(at.Root)
	if err != nil {
		return 2, err
	}
	var dropped []string
	for _, name := range slices.Sorted(maps.Keys(answered)) {
		if _, configured := configs[name]; !configured {
			dropped = append(dropped, name)
		}
	}
	if len(dropped) > 0 {
		fmt.Fprintf(out, "stale comparisons (%d)\n", len(dropped))
		for _, name := range dropped {
			fmt.Fprintf(out, "  %s: no longer in the config, so clear it with parity forget --against %s\n", name, name)
		}
		code = 1
	}

	for _, work := range works {
		narrowed := check.Narrow(work.Differences, work.Config, paths, work.Project.Files)
		result := check.Check(narrowed, check.NarrowAnswers(work.Answers, narrowed, paths))
		if len(works) > 1 {
			fmt.Fprintf(out, "%s\n", work.Comparison)
		}
		fmt.Fprint(out, report.Render(result, options.all))
		code = max(code, report.ExitCode(result))
		results = append(results, checked{work: work, result: result})
	}
	// Coverage describes the whole project, so a check narrowed to some paths leaves it out.
	if len(paths) == 0 {
		fmt.Fprint(out, report.CoverageLine(coverage))
	}
	if block, found := checkGuidance(dropped, results, len(configs) > 1); found {
		writeGuidance(out, block)
	}
	return code, nil
}

// The comparisons whose reference folder does not exist, which check --skip-missing leaves out.
func missingReferences(root string, configs map[string]config.Config) map[string]bool {
	missing := map[string]bool{}
	for name, comparisonConfig := range configs {
		if _, err := os.Stat(config.ReferenceRootOf(root, comparisonConfig)); errors.Is(err, fs.ErrNotExist) {
			missing[name] = true
		}
	}
	return missing
}

func runDiff(at place, args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("diff", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	against := flags.String("against", "", "")
	if err := flags.Parse(args); err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}
	if flags.NArg() != 1 {
		return 2, fmt.Errorf("diff takes one path\n%s", usage)
	}
	target := flags.Arg(0)

	work, err := workspaceFor(at, *against)
	if err != nil {
		return 2, err
	}
	differences, recorded := work.Differences, work.Answers

	if hunks, found := differences.Hunks[target]; found {
		content, err := work.Project.Read(target)
		if err != nil {
			return 2, err
		}
		fmt.Fprint(out, report.MatchShare(target, len(diff.LinesOf(content)), hunks))
		fmt.Fprint(out, report.RenderHunks(target, hunks, recorded))
		return 0, nil
	}

	for _, pair := range differences.OneSided {
		if pair.ProjectPath != target {
			continue
		}
		where, read, name := "the project", work.Project.Read, pair.ProjectPath
		if pair.Side == pairs.ReferenceOnly {
			where, read, name = "the template", work.Reference.Read, pair.ReferencePath
		}
		content, err := read(name)
		if err != nil {
			return 2, err
		}
		var text strings.Builder
		if files.IsBinary(content) {
			fmt.Fprintf(&text, "%s, only in %s, binary, %d bytes\n", target, where, len(content))
		} else {
			fmt.Fprintf(&text, "%s, only in %s\n", target, where)
		}
		if answer, found := answers.FolderAnswer(recorded, target); found {
			report.WriteAnswer(&text, "", answer)
		}
		// A file with no final newline still ends its line, so the guidance block after it starts on a line of its own.
		if !files.IsBinary(content) {
			text.Write(content)
			if !bytes.HasSuffix(content, []byte("\n")) {
				text.WriteString("\n")
			}
		}
		fmt.Fprint(out, text.String())
		return 0, nil
	}

	paired, err := pairs.PairPatterns(work.Config, work.Reference.Files, work.Project.Files)
	if err != nil {
		return 2, err
	}
	for _, pair := range paired {
		if pair.ProjectPath != target || !pair.Present {
			continue
		}
		var own []diff.Lacking
		for _, entry := range differences.Lacking[pair.Pattern][pair.TemplatePath] {
			if entry.Instance == pair.Instance.Name {
				own = append(own, entry)
			}
		}
		if len(own) == 0 {
			fmt.Fprintf(out, "%s holds every block of %s\n", target, check.PatternKey(pair.Pattern, pair.TemplatePath))
			return 0, nil
		}
		fmt.Fprint(out, report.RenderBlocks(pair.Pattern, pair.TemplatePath, own, recorded))
		return 0, nil
	}

	for _, pattern := range work.Config.Patterns {
		templatePath, found := strings.CutPrefix(target, pattern.From+"/")
		if !found || !slices.Contains(work.Reference.Files, target) {
			continue
		}
		var text strings.Builder
		text.WriteString(report.RenderBlocks(pattern.Name, templatePath, differences.Lacking[pattern.Name][templatePath], recorded))
		for _, instance := range differences.LackingFiles[pattern.Name][templatePath] {
			fmt.Fprintf(&text, "%s: %s lacks the whole file\n", check.PatternKey(pattern.Name, templatePath), instance.Name)
			if answer, found := answers.FileAnswer(recorded, pattern.Name, templatePath, instance.Name); found {
				report.WriteAnswer(&text, "  ", answer)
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
			if strings.HasPrefix(target, instance.Folder+"/") && slices.Contains(work.Project.Files, target) {
				fmt.Fprintf(out, "%s is %s's own, which no template file pairs with, so it is never compared\n", target, instance.Name)
				return 0, nil
			}
		}
	}

	held := slices.Contains(work.Project.Files, target) || slices.Contains(work.Reference.Files, target)
	if pairs.Included(work.Config, target) && held {
		fmt.Fprintf(out, "%s does not differ\n", target)
		return 0, nil
	}
	return 2, fmt.Errorf("%s is not compared: the config has it excluded, or neither side holds it: %w", target, errNotCompared)
}

func runAnswer(at place, args []string, out io.Writer, wrote *written) (int, error) {
	request, err := parseAnswerArgs(args)
	if err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}

	work, err := workspaceFor(at, request.Against)
	if err != nil {
		return 2, err
	}

	// Answering needs the pattern configured, since only a configured pattern has blocks to answer.
	pattern, templatePath, isPattern := patternKeyOf(request.Key, work.Config, answers.EmptyAnswers())
	ids := []string{request.ID}
	switch {
	case isPattern && request.EveryHunk:
		err = errors.New("--every-hunk answers a literal file's hunks, never a pattern's blocks")
	case isPattern:
		err = answerPattern(&work.Answers, work.Differences, pattern, templatePath, request)
	case request.EveryHunk:
		ids, err = answerEveryHunk(&work.Answers, work.Differences, request)
	default:
		err = answerLiteral(&work.Answers, work.Differences, request)
	}
	if err != nil {
		return 2, err
	}

	section := "files"
	if isPattern {
		section = "patterns"
	}
	*wrote = written{comparison: work.Comparison, section: section, key: request.Key, ids: ids}
	if err := answers.WriteAnswers(at.Root, work.Comparison, work.Answers); err != nil {
		return 2, err
	}
	for _, id := range ids {
		fmt.Fprintf(out, "answered %s: %s\n", answerName(request.Key, id), request.Answer.Verdict)
	}
	return 0, nil
}

// Removes the answers under a key and id, or only the named instances from them, so a stale answer can be cleared without editing the file.
func runForget(at place, args []string, out io.Writer, wrote *written) (int, error) {
	configs, err := config.LoadConfigs(at.Root)
	if err != nil {
		return 2, err
	}

	// With no key, forget clears a whole comparison's answers, which it does only for a comparison the config no longer names.
	if len(args) == 2 && args[0] == "--against" {
		name := args[1]
		if _, configured := configs[name]; configured {
			return 2, fmt.Errorf("%s is still in the config, so forget its answers by key\n%s", name, usage)
		}
		answered, err := answers.ReadComparisons(at.Root)
		if err != nil {
			return 2, err
		}
		if _, found := answered[name]; !found {
			return 2, fmt.Errorf("no answers are recorded for %s", name)
		}
		*wrote = written{comparison: name, whole: true}
		if err := answers.RemoveComparison(at.Root, name); err != nil {
			return 2, err
		}
		fmt.Fprintf(out, "forgot %s\n", name)
		return 0, nil
	}

	flags := flag.NewFlagSet("forget", flag.ContinueOnError)
	against := flags.String("against", "", "")
	var instances instanceFlags
	key, id, err := parseKeyArgs("forget", args, flags, &instances)
	if err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}

	comparison, err := check.PickComparison(configs, *against)
	if err != nil {
		return 2, err
	}
	recorded, err := answers.ReadAnswers(at.Root, comparison)
	if err != nil {
		return 2, err
	}

	section, err := forget(&recorded, configs[comparison], key, id, instances)
	if err != nil {
		return 2, err
	}
	*wrote = written{comparison: comparison, section: section, key: key, ids: []string{id}}
	if err := answers.WriteAnswers(at.Root, comparison, recorded); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "forgot %s\n", answerName(key, id))
	return 0, nil
}

func run(at place, args []string, out io.Writer) (int, error) {
	if len(args) == 0 {
		return 2, fmt.Errorf("%s", usage)
	}

	// saga's window runs <tool> decide for every tool's request, so decide stays an alias of unlock until it moves.
	if args[0] == "unlock" || args[0] == "decide" {
		return runUnlock(at, args[1:], out)
	}

	// An invalid config refuses by its own message first, since pinning or asking about one the command cannot read helps no one.
	configs, err := config.LoadConfigs(at.Root)
	if err != nil {
		return 2, err
	}
	var skipped map[string]bool
	// The trust check skips what check will skip, so it reads the flag through check's own parser.
	if args[0] == "check" {
		if flags, err := checkFlags(args[1:]); err == nil && flags.skipMissing {
			skipped = missingReferences(at.Root, configs)
		}
	}

	store, err := trust.Open(at.Root, at.StateHome)
	if err != nil {
		return 2, err
	}
	defer store.Close()
	if err := checkPins(at, store, skipped); err != nil {
		return 2, err
	}

	var wrote written
	code, err := runCommand(at, args, out, &wrote)
	if err != nil {
		return code, err
	}
	if wrote.comparison != "" {
		if err := repin(at, store, wrote); err != nil {
			return 2, err
		}
	}
	if block, found := commandGuidance[args[0]]; found {
		writeGuidance(out, block)
	}
	return code, nil
}

func runCommand(at place, args []string, out io.Writer, wrote *written) (int, error) {
	switch args[0] {
	case "check":
		return runCheck(at, args[1:], out)
	case "diff":
		return runDiff(at, args[1:], out)
	case "answer":
		return runAnswer(at, args[1:], out, wrote)
	case "forget":
		return runForget(at, args[1:], out, wrote)
	case "coverage":
		return runCoverage(at, args[1:], out)
	default:
		return 2, fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

// Runs one parity command against the project at the working directory, returning the process's exit code.
func Run(args []string, out, stderr io.Writer) int {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	// A terminal gives no code, so unlock reads standard input only when a front end pipes one in.
	var stdin io.Reader
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice == 0 {
		stdin = os.Stdin
	}
	code, err := run(place{Root: root, StateHome: stateHome(), Stdin: stdin}, args, out)
	if err != nil {
		writeRefusal(stderr, err)
	}
	return code
}

// Prints a refusal's reason, then the guidance block for it.
func writeRefusal(stderr io.Writer, err error) {
	fmt.Fprintln(stderr, err)
	writeGuidance(stderr, refusalGuidance(err))
}

// Lists every project file with no counterpart, by why it has none, so a maintainer can choose the froms and tos that would cover it.
func runCoverage(at place, args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("coverage", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	against := flags.String("against", "", "")
	if err := flags.Parse(args); err != nil {
		return 2, fmt.Errorf("%w\n%s", err, usage)
	}
	if flags.NArg() > 0 {
		return 2, fmt.Errorf("unexpected arguments %v\n%s", flags.Args(), usage)
	}
	configs, err := config.LoadConfigs(at.Root)
	if err != nil {
		return 2, err
	}
	names := slices.Sorted(maps.Keys(configs))
	if *against != "" {
		if _, err := check.PickComparison(configs, *against); err != nil {
			return 2, err
		}
		names = []string{*against}
	}

	works, err := loadWorkspaces(at.Root, configs, names)
	if err != nil {
		return 2, err
	}
	coverage, err := check.CoverageOf(works)
	if err != nil {
		return 2, err
	}
	fmt.Fprint(out, report.RenderCoverage(coverage))
	return 0, nil
}

// Where a command works: the project's root, and the state folder, empty when the environment names none.
type place struct {
	Root      string
	StateHome string
	Stdin     io.Reader
}

func stateHome() string {
	if home := os.Getenv("XDG_STATE_HOME"); home != "" {
		return home
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state")
	}
	return ""
}
