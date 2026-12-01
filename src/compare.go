package parity

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// One side's files, walked and read relative to its root.
type side struct {
	root    string
	files   []string
	folders []string
}

func (s side) read(name string) ([]byte, error) {
	return readEntry(filepath.Join(s.root, filepath.FromSlash(name)))
}

// Everything a command needs about one project, loaded once: its config, both sides' files, their differences and the recorded answers.
type workspace struct {
	root        string
	comparison  string
	config      Config
	reference   side
	project     side
	differences Differences
	answers     Answers
}

// Picks the comparison a command names with --against, or the only one when the config holds a single comparison.
func pickComparison(configs map[string]Config, against string) (string, error) {
	if against != "" {
		if _, found := configs[against]; !found {
			return "", fmt.Errorf("no comparison is named %s; the config names %s", against, strings.Join(sortedKeys(configs), ", "))
		}
		return against, nil
	}
	if len(configs) == 1 {
		return sortedKeys(configs)[0], nil
	}
	return "", fmt.Errorf("the config names several comparisons, so pass --against with one of %s", strings.Join(sortedKeys(configs), ", "))
}

func loadWorkspace(projectRoot, comparison string, config Config) (workspace, error) {
	reference, project, err := sidesIn(projectRoot, config)
	if err != nil {
		return workspace{}, err
	}
	config = withFolderInstances(config, reference, project)
	differences, err := differencesBetween(config, reference, project)
	if err != nil {
		return workspace{}, err
	}
	answers, err := readAnswers(projectRoot, comparison)
	if err != nil {
		return workspace{}, err
	}

	return workspace{root: projectRoot, comparison: comparison, config: config, reference: reference, project: project, differences: differences, answers: answers}, nil
}

func sidesIn(projectRoot string, config Config) (side, side, error) {
	referenceRoot := referenceRootOf(projectRoot, config)
	info, err := os.Stat(referenceRoot)
	if err != nil {
		return side{}, side{}, fmt.Errorf("the reference %s: %w", config.Reference, err)
	}
	if !info.IsDir() {
		return side{}, side{}, fmt.Errorf("the reference %s is a file, so name the template's folder", config.Reference)
	}

	referenceFiles, referenceFolders, err := walkFiles(referenceRoot, config.Secrets)
	if err != nil {
		return side{}, side{}, err
	}
	projectFiles, projectFolders, err := walkFiles(projectRoot, config.Secrets)
	if err != nil {
		return side{}, side{}, err
	}
	return side{referenceRoot, referenceFiles, referenceFolders}, side{projectRoot, projectFiles, projectFolders}, nil
}

// Lists every project folder directly under a pattern's parent among its instances, so an empty one, which no file path shows, is still checked.
func withFolderInstances(config Config, reference, project side) Config {
	patterns := make([]Pattern, len(config.Patterns))
	for index, pattern := range config.Patterns {
		parent := parentOf(pattern)
		instances := slices.Clone(pattern.Instances)
		for _, folder := range project.folders {
			child, nested := strings.CutPrefix(folder, parent+"/")
			if !nested || strings.Contains(child, "/") || slices.Contains(instances, child) {
				continue
			}
			// A folder the template also holds pairs by path, and one the pattern excludes is out of the check.
			if slices.Contains(reference.folders, folder) || matchesAny(pattern.Exclude, folder) {
				continue
			}
			// A folder whose every file is ignored is a leftover git never tracks, so only one holding a kept file, or nothing at all, counts.
			holdsFile := slices.ContainsFunc(project.files, func(name string) bool { return strings.HasPrefix(name, folder+"/") })
			if !holdsFile {
				entries, err := os.ReadDir(filepath.Join(project.root, filepath.FromSlash(folder)))
				if err != nil || len(entries) > 0 {
					continue
				}
			}
			instances = append(instances, child)
		}
		pattern.Instances = instances
		patterns[index] = pattern
	}
	config.Patterns = patterns
	return config
}

func differencesBetween(config Config, reference, project side) (Differences, error) {
	differences := Differences{
		Hunks:        map[string][]Hunk{},
		Lacking:      map[string]map[string][]Lacking{},
		LackingFiles: map[string]map[string][]Instance{},
		Instances:    map[string][]Instance{},
	}

	literal, err := pairLiteral(config, reference.files, project.files)
	if err != nil {
		return Differences{}, err
	}
	for _, pair := range literal {
		if pair.Side != bothSides {
			differences.OneSided = append(differences.OneSided, pair)
			continue
		}
		template, err := reference.read(pair.ReferencePath)
		if err != nil {
			return Differences{}, err
		}
		content, err := project.read(pair.ProjectPath)
		if err != nil {
			return Differences{}, err
		}
		if hunks := literalHunks(template, content, config.Swaps); len(hunks) > 0 {
			differences.Hunks[pair.ProjectPath] = hunks
		}
	}

	for _, pattern := range config.Patterns {
		hasExample := slices.ContainsFunc(reference.files, func(name string) bool { return strings.HasPrefix(name, pattern.From+"/") })
		if !hasExample {
			return Differences{}, fmt.Errorf("the pattern %s's from folder %s holds no template file, so it would compare nothing", pattern.Name, pattern.From)
		}
		instances, err := instancesOf(pattern, reference.files, project.files)
		if err != nil {
			return Differences{}, err
		}
		differences.Instances[pattern.Name] = instances
		if len(instances) == 0 {
			differences.Empty = append(differences.Empty, pattern.Name)
		}
	}

	pairs, err := pairPatterns(config, reference.files, project.files)
	if err != nil {
		return Differences{}, err
	}

	// include and exclude match each pair's project path, so a pattern whose instances keep no pair after them compares nothing.
	for _, pattern := range config.Patterns {
		paired := slices.ContainsFunc(pairs, func(pair PatternPair) bool { return pair.Pattern == pattern.Name })
		if len(differences.Instances[pattern.Name]) > 0 && !paired {
			return Differences{}, fmt.Errorf("the config's include and exclude leave the pattern %s no file to compare", pattern.Name)
		}
	}
	for _, pair := range pairs {
		if err := addPatternPair(&differences, config, reference, project, pair); err != nil {
			return Differences{}, err
		}
	}

	return differences, nil
}

// Adds what one instance lacks of one template file: the whole file when the instance has none, else the blocks it does not hold.
func addPatternPair(differences *Differences, config Config, reference, project side, pair PatternPair) error {
	if !pair.Present {
		if differences.LackingFiles[pair.Pattern] == nil {
			differences.LackingFiles[pair.Pattern] = map[string][]Instance{}
		}
		differences.LackingFiles[pair.Pattern][pair.TemplatePath] = append(differences.LackingFiles[pair.Pattern][pair.TemplatePath], pair.Instance)
		return nil
	}

	from := ""
	for _, pattern := range config.Patterns {
		if pattern.Name == pair.Pattern {
			from = pattern.From
		}
	}
	template, err := reference.read(from + "/" + pair.TemplatePath)
	if err != nil {
		return err
	}
	content, err := project.read(pair.ProjectPath)
	if err != nil {
		return err
	}

	var lacking []Lacking
	if isBinary(template) || isBinary(content) {
		// A binary template file is one block, compared whole.
		lines := []string{string(template)}
		block := Block{ID: blockID(lines), Start: 0, Lines: lines, Copy: 1}
		if !bytes.Equal(template, content) {
			lacking = []Lacking{{Block: block, Instance: pair.Instance.Name, Missing: []int{0}, Hash: lackingHash([]int{0}), Whole: true}}
		}
	} else {
		templateLines := linesOf(template)
		lacking = lackingIn(cutBlocks(templateLines), templateLines, pair.Instance.Swaps, linesOf(content), pair.Instance.Name)
	}
	if len(lacking) == 0 {
		return nil
	}

	if differences.Lacking[pair.Pattern] == nil {
		differences.Lacking[pair.Pattern] = map[string][]Lacking{}
	}
	differences.Lacking[pair.Pattern][pair.TemplatePath] = append(differences.Lacking[pair.Pattern][pair.TemplatePath], lacking...)
	return nil
}
