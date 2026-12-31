package check

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/pairs"
)

// Windows keeps no executable bit, so every file there would read as lacking it.
const comparesModes = runtime.GOOS != "windows"

// One tree's files, walked and read relative to its root.
type Tree struct {
	Root    string
	Files   []string
	Folders []string
}

func (s Tree) Read(name string) (string, error) {
	entry, err := s.entry(name)
	return entry.Data, err
}

func (s Tree) entry(name string) (files.Entry, error) {
	return files.ReadEntry(filepath.Join(s.Root, filepath.FromSlash(name)))
}

// Everything a command needs about one project, loaded once: its config, both sides' files, their differences and the recorded answers.
type Workspace struct {
	Comparison  string
	Config      config.Config
	Reference   Tree
	Project     Tree
	Differences Differences
	Answers     answers.Answers
}

// Picks the comparison a command names with --against, or the only one when the config holds a single comparison.
func PickComparison(configs map[string]config.Config, against string) (string, error) {
	if against != "" {
		if _, found := configs[against]; !found {
			return "", fmt.Errorf("no comparison is named %s; the config names %s", against, strings.Join(slices.Sorted(maps.Keys(configs)), ", "))
		}
		return against, nil
	}
	if len(configs) == 1 {
		return slices.Sorted(maps.Keys(configs))[0], nil
	}
	return "", fmt.Errorf("the config names several comparisons, so pass --against with one of %s", strings.Join(slices.Sorted(maps.Keys(configs)), ", "))
}

// Loads a comparison and its differences, noting whether target, when one is given, is a file literal pairing compares on both sides.
func LoadWorkspace(projectRoot, comparison string, comparisonConfig config.Config, target string) (Workspace, error) {
	reference, project, err := sidesIn(projectRoot, comparison, comparisonConfig)
	if err != nil {
		return Workspace{}, err
	}
	comparisonConfig = withFolderInstances(comparisonConfig, reference, project)
	differences, err := differencesBetween(comparisonConfig, reference, project, target)
	if err != nil {
		return Workspace{}, fmt.Errorf("%s: %w", config.ComparisonFile(comparison), err)
	}
	recorded, err := answers.ReadAnswers(projectRoot, comparison)
	if err != nil {
		return Workspace{}, err
	}

	return Workspace{Comparison: comparison, Config: comparisonConfig, Reference: reference, Project: project, Differences: differences, Answers: recorded}, nil
}

func sidesIn(projectRoot, comparison string, comparisonConfig config.Config) (Tree, Tree, error) {
	referenceRoot := config.ReferenceRootOf(projectRoot, comparisonConfig)
	info, err := os.Stat(referenceRoot)
	if err != nil {
		return Tree{}, Tree{}, fmt.Errorf("%s: the reference %s: %w", config.ComparisonFile(comparison), comparisonConfig.Reference, err)
	}
	if !info.IsDir() {
		return Tree{}, Tree{}, fmt.Errorf("%s: the reference %s is a file, so name the template's folder", config.ComparisonFile(comparison), comparisonConfig.Reference)
	}

	referenceFiles, referenceFolders, err := files.WalkFiles(referenceRoot, comparisonConfig.Secrets)
	if err != nil {
		return Tree{}, Tree{}, err
	}
	projectFiles, projectFolders, err := files.WalkFiles(projectRoot, comparisonConfig.Secrets)
	if err != nil {
		return Tree{}, Tree{}, err
	}
	return Tree{referenceRoot, referenceFiles, referenceFolders}, Tree{projectRoot, projectFiles, projectFolders}, nil
}

// Lists every project folder directly under a pattern's parent among its instances, so an empty one, which no file path shows, is still checked.
func withFolderInstances(comparisonConfig config.Config, reference, project Tree) config.Config {
	patterns := make([]config.Pattern, len(comparisonConfig.Patterns))
	for index, pattern := range comparisonConfig.Patterns {
		parent := pairs.ParentOf(pattern)
		instances := slices.Clone(pattern.Instances)
		// Each folder is visited once, so only the listed instances can already name it; they are tested as a set built on the first folder under the parent, and the walk's sorted lists are searched rather than scanned.
		var listed map[string]bool
		for _, folder := range project.Folders {
			child, nested := strings.CutPrefix(folder, parent+"/")
			if !nested || strings.Contains(child, "/") {
				continue
			}
			if listed == nil && len(pattern.Instances) > 0 {
				listed = make(map[string]bool, len(pattern.Instances))
				for _, name := range pattern.Instances {
					listed[name] = true
				}
			}
			if listed[child] {
				continue
			}
			// A folder the template also holds pairs by path, and one the pattern excludes is out of the check.
			if _, templated := slices.BinarySearch(reference.Folders, folder); templated || files.MatchesAny(pattern.Exclude, folder) {
				continue
			}
			// A folder whose every file is ignored is a leftover git never tracks, so only one holding a kept file, or nothing at all, counts.
			first, _ := slices.BinarySearch(project.Files, folder+"/")
			if first == len(project.Files) || !strings.HasPrefix(project.Files[first], folder+"/") {
				entries, err := os.ReadDir(filepath.Join(project.Root, filepath.FromSlash(folder)))
				if err != nil || len(entries) > 0 {
					continue
				}
			}
			instances = append(instances, child)
		}
		pattern.Instances = instances
		patterns[index] = pattern
	}
	comparisonConfig.Patterns = patterns
	return comparisonConfig
}

func differencesBetween(comparisonConfig config.Config, reference, project Tree, target string) (Differences, error) {
	differences := Differences{
		Hunks:        map[string][]diff.Hunk{},
		Lacking:      map[string]map[string][]diff.Lacking{},
		LackingFiles: map[string]map[string][]pairs.Instance{},
		Instances:    map[string][]pairs.Instance{},
	}

	// Each pattern's instances are found once here, and both pairings read them.
	for _, pattern := range comparisonConfig.Patterns {
		instances, err := pairs.InstancesOf(pattern, reference.Files, project.Files)
		if err != nil {
			return Differences{}, err
		}
		differences.Instances[pattern.Name] = instances
	}

	literal, err := pairs.PairLiteral(comparisonConfig, reference.Files, project.Files, differences.Instances)
	if err != nil {
		return Differences{}, err
	}
	shares := newShares(comparisonConfig)
	for _, pair := range literal {
		if pair.Side != pairs.BothSides {
			differences.OneSided = append(differences.OneSided, pair)
			continue
		}
		differences.Compared = differences.Compared || pair.ProjectPath == target
		template, err := reference.entry(pair.ReferencePath)
		if err != nil {
			return Differences{}, err
		}
		content, err := project.entry(pair.ProjectPath)
		if err != nil {
			return Differences{}, err
		}
		hunks := diff.LiteralHunks(template.Data, content.Data, comparisonConfig.Swaps)
		if comparesModes && !template.Symlink && !content.Symlink && template.Executable != content.Executable {
			hunks = append(hunks, diff.ModeHunk(template.Executable))
		}
		if len(hunks) > 0 {
			differences.Hunks[pair.ProjectPath] = hunks
		}
		if comparisonConfig.MeasuresShares() {
			shares.add(pair.ProjectPath, content.Data, hunks)
		}
	}
	if differences.Shares, differences.Drifted, err = shares.measured(); err != nil {
		return Differences{}, err
	}

	for _, pattern := range comparisonConfig.Patterns {
		hasExample := slices.ContainsFunc(reference.Files, func(name string) bool { return strings.HasPrefix(name, pattern.From+"/") })
		if !hasExample {
			return Differences{}, fmt.Errorf("the pattern %s's from folder %s holds no template file, so it would compare nothing", pattern.Name, pattern.From)
		}
		if len(differences.Instances[pattern.Name]) == 0 {
			differences.Empty = append(differences.Empty, pattern.Name)
		}
	}

	paired, err := pairs.PairPatterns(comparisonConfig, reference.Files, project.Files, differences.Instances)
	if err != nil {
		return Differences{}, err
	}

	// include and exclude match each pair's project path, so a pattern whose instances keep no pair after them compares nothing.
	for _, pattern := range comparisonConfig.Patterns {
		paired := slices.ContainsFunc(paired, func(pair pairs.PatternPair) bool { return pair.Pattern == pattern.Name })
		if len(differences.Instances[pattern.Name]) > 0 && !paired {
			return Differences{}, fmt.Errorf("the config's include and exclude leave the pattern %s no file to compare", pattern.Name)
		}
	}
	for _, pair := range paired {
		if err := addPatternPair(&differences, comparisonConfig, reference, project, pair); err != nil {
			return Differences{}, err
		}
	}

	return differences, nil
}

// Adds what one instance lacks of one template file: the whole file when the instance has none, else the blocks it does not hold.
func addPatternPair(differences *Differences, comparisonConfig config.Config, reference, project Tree, pair pairs.PatternPair) error {
	if !pair.Present {
		if differences.LackingFiles[pair.Pattern] == nil {
			differences.LackingFiles[pair.Pattern] = map[string][]pairs.Instance{}
		}
		differences.LackingFiles[pair.Pattern][pair.TemplatePath] = append(differences.LackingFiles[pair.Pattern][pair.TemplatePath], pair.Instance)
		return nil
	}

	from := ""
	for _, pattern := range comparisonConfig.Patterns {
		if pattern.Name == pair.Pattern {
			from = pattern.From
		}
	}
	template, err := reference.Read(from + "/" + pair.TemplatePath)
	if err != nil {
		return err
	}
	content, err := project.Read(pair.ProjectPath)
	if err != nil {
		return err
	}

	var lacking []diff.Lacking
	if files.IsBinary(template) || files.IsBinary(content) {
		// A binary template file is one block, compared whole.
		lines := []string{template}
		block := diff.Block{ID: diff.BlockID(lines), Start: 0, Lines: lines, Copy: 1}
		if template != content {
			lacking = []diff.Lacking{{Block: block, Instance: pair.Instance.Name, Missing: []int{0}, Hash: diff.LackingHash([]int{0}), Whole: true}}
		}
	} else {
		templateLines := diff.LinesOf(template)
		lacking = diff.LackingIn(diff.CutBlocks(templateLines), templateLines, pair.Instance.Swaps, diff.LinesOf(content), pair.Instance.Name)
	}
	if len(lacking) == 0 {
		return nil
	}

	if differences.Lacking[pair.Pattern] == nil {
		differences.Lacking[pair.Pattern] = map[string][]diff.Lacking{}
	}
	differences.Lacking[pair.Pattern][pair.TemplatePath] = append(differences.Lacking[pair.Pattern][pair.TemplatePath], lacking...)
	return nil
}
