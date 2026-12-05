package parity

import (
	"fmt"
	"slices"
	"strings"
)

func within(paths []string, name string) bool {
	for _, given := range paths {
		given = strings.TrimSuffix(given, "/")
		if name == given || strings.HasPrefix(name, given+"/") || matches(given, name) {
			return true
		}
	}
	return false
}

// Refuses a path neither side holds and no listed instance lies under or holds, since the check would cover nothing.
func heldPaths(work workspace, paths []string) error {
	for _, given := range paths {
		// A file counts only where this comparison includes it, so a path another comparison covers never reads as held here.
		inProject := slices.ContainsFunc(work.project.files, func(name string) bool {
			return included(work.config, name) && within([]string{given}, name)
		})
		// A pattern's template file is compared through its instances' paths, so it counts even where the include names only those instances.
		inReference := slices.ContainsFunc(work.reference.files, func(name string) bool {
			projectPath := swapNames(name, work.config.Swaps)
			inPattern := slices.ContainsFunc(work.config.Patterns, func(pattern Pattern) bool { return strings.HasPrefix(name, pattern.From+"/") })
			return (inPattern || included(work.config, projectPath)) && within([]string{given}, projectPath)
		})
		listed := slices.ContainsFunc(work.config.Patterns, func(pattern Pattern) bool {
			return slices.ContainsFunc(pattern.Instances, func(name string) bool {
				folder := strings.Replace(pattern.To, nameSegment, name, 1)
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
func narrow(differences Differences, config Config, paths, projectFiles []string) Differences {
	if len(paths) == 0 {
		return differences
	}

	narrowed := Differences{Hunks: map[string][]Hunk{}, Lacking: map[string]map[string][]Lacking{}, LackingFiles: map[string]map[string][]Instance{}, Instances: map[string][]Instance{}}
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

	for _, pattern := range config.Patterns {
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
func touches(differences Differences, pattern Pattern, paths, projectFiles []string) bool {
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
			if within(paths, instancePath(pattern, instance, templatePath)) {
				return true
			}
		}
	}
	return false
}

// Keeps the answers a narrowed check can judge, so an answer outside the given paths never reads as stale.
func narrowAnswers(answers Answers, differences Differences, paths []string) Answers {
	if len(paths) == 0 {
		return answers
	}

	narrowed := emptyAnswers()
	// A key is kept when it lies under a given path or answers a finding the narrowed check still holds, so a glob wider than the path still covers it.
	for key, byID := range answers.Files {
		_, holdsHunks := differences.Hunks[key]
		coversOneSided := slices.ContainsFunc(differences.OneSided, func(pair LiteralPair) bool { return covers(key, pair.ProjectPath) })
		if within(paths, key) || holdsHunks || coversOneSided {
			narrowed.Files[key] = byID
		}
	}
	for pattern, byFile := range answers.Patterns {
		if _, kept := differences.Instances[pattern]; kept {
			narrowed.Patterns[pattern] = byFile
		}
	}
	return narrowed
}
