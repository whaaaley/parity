package check

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/names"
	"github.com/whaaaley/parity/src/pairs"
)

func within(paths []string, name string) bool {
	for _, given := range paths {
		given = strings.TrimSuffix(given, "/")
		if name == given || strings.HasPrefix(name, given+"/") || files.IsGlob(given) && files.Matches(given, name) {
			return true
		}
	}
	return false
}

// Refuses a path neither side holds and no listed instance lies under or holds, since the check would cover nothing.
func HeldPaths(work Workspace, paths []string) error {
	// Only a template file the swaps rename needs the pattern folders, so they are found once and only then.
	patternFolders := sync.OnceValues(func() ([][]string, error) {
		templateFolders, instanceFolders, err := pairs.PatternFolders(work.Config, work.Reference.Files, work.Project.Files)
		return [][]string{templateFolders, instanceFolders}, err
	})
	var err error
	for _, given := range paths {
		// A file counts only where this comparison includes it, so a path another comparison covers never reads as held here.
		inProject := slices.ContainsFunc(work.Project.Files, func(name string) bool {
			return pairs.Included(work.Config, name) && within([]string{given}, name)
		})
		// A pattern's template file counts by its own path, as Narrow reads the pattern's from, and by its swapped path only where literal pairing takes it too.
		inReference := slices.ContainsFunc(work.Reference.Files, func(name string) bool {
			projectPath := names.SwapNames(name, work.Config.Swaps)
			inPattern := slices.ContainsFunc(work.Config.Patterns, func(pattern config.Pattern) bool { return strings.HasPrefix(name, pattern.From+"/") })
			if inPattern && within([]string{given}, name) {
				return true
			}
			if inPattern && projectPath == name || !pairs.Included(work.Config, projectPath) || !within([]string{given}, projectPath) {
				return false
			}
			if !inPattern {
				return true
			}
			var folders [][]string
			folders, err = patternFolders()
			return err == nil && !pairs.UnderAny(folders[0], name) && !pairs.UnderAny(folders[1], projectPath)
		})
		if err != nil {
			return err
		}
		listed := slices.ContainsFunc(work.Config.Patterns, func(pattern config.Pattern) bool {
			return slices.ContainsFunc(pattern.Instances, func(name string) bool {
				folder := strings.Replace(pattern.To, config.NameSegment, name, 1)
				return within([]string{given}, folder+"/") || within([]string{folder}, given)
			})
		})
		if !inProject && !inReference && !listed {
			return fmt.Errorf("neither side holds %s, so the check would cover nothing", given)
		}
	}
	return nil
}

// Keeps the literal files under the given paths, and whole every pattern a path touches.
func Narrow(differences Differences, comparisonConfig config.Config, paths, projectFiles []string) Differences {
	if len(paths) == 0 {
		return differences
	}

	narrowed := Differences{Hunks: map[string][]diff.Hunk{}, Lacking: map[string]map[string][]diff.Lacking{}, LackingFiles: map[string]map[string][]pairs.Instance{}, Instances: map[string][]pairs.Instance{}}
	for path, hunks := range differences.Hunks {
		if within(paths, path) {
			narrowed.Hunks[path] = hunks
		}
	}
	for _, pair := range differences.OneSided {
		if within(paths, pair.ProjectPath) {
			narrowed.OneSided = append(narrowed.OneSided, pair)
		}
	}

	for _, pattern := range comparisonConfig.Patterns {
		if !touches(differences, pattern, paths, projectFiles) {
			continue
		}
		if lacking, found := differences.Lacking[pattern.Name]; found {
			narrowed.Lacking[pattern.Name] = lacking
		}
		if files, found := differences.LackingFiles[pattern.Name]; found {
			narrowed.LackingFiles[pattern.Name] = files
		}
		if instances, found := differences.Instances[pattern.Name]; found {
			narrowed.Instances[pattern.Name] = instances
		}
		if slices.Contains(differences.Empty, pattern.Name) {
			narrowed.Empty = append(narrowed.Empty, pattern.Name)
		}
	}
	return narrowed
}

// A path touches a pattern when it holds, lies inside, or as a glob matches the example, an instance's folder or a file in it, a template file a finding names, or a file an instance lacks, so an instance with no finding left still has its stale answers judged.
func touches(differences Differences, pattern config.Pattern, paths, projectFiles []string) bool {
	near := func(folder string) bool {
		return within(paths, folder) || slices.ContainsFunc(paths, func(given string) bool { return within([]string{folder}, given) })
	}
	if near(pattern.From) {
		return true
	}

	for _, instance := range differences.Instances[pattern.Name] {
		holdsMatch := slices.ContainsFunc(projectFiles, func(name string) bool {
			return strings.HasPrefix(name, instance.Folder+"/") && within(paths, name)
		})
		if near(instance.Folder) || holdsMatch {
			return true
		}
	}
	for templatePath := range differences.Lacking[pattern.Name] {
		if within(paths, pattern.From+"/"+templatePath) {
			return true
		}
	}
	for templatePath, instances := range differences.LackingFiles[pattern.Name] {
		if within(paths, pattern.From+"/"+templatePath) {
			return true
		}
		for _, instance := range instances {
			if within(paths, pairs.InstancePath(pattern, instance, templatePath)) {
				return true
			}
		}
	}
	return false
}

// Keeps the answers a narrowed check can judge, so an answer outside the given paths never reads as stale.
func NarrowAnswers(recorded answers.Answers, differences Differences, paths []string) answers.Answers {
	if len(paths) == 0 {
		return recorded
	}

	narrowed := answers.EmptyAnswers()
	// A key is kept when it lies under a given path or answers a finding the narrowed check still holds, so a glob wider than the path still covers it.
	for key, byID := range recorded.Files {
		_, holdsHunks := differences.Hunks[key]
		coversOneSided := slices.ContainsFunc(differences.OneSided, func(pair pairs.LiteralPair) bool { return answers.Covers(key, pair.ProjectPath) })
		if within(paths, key) || holdsHunks || coversOneSided {
			narrowed.Files[key] = byID
		}
	}
	for pattern, byFile := range recorded.Patterns {
		if _, kept := differences.Instances[pattern]; kept {
			narrowed.Patterns[pattern] = byFile
		}
	}
	return narrowed
}
