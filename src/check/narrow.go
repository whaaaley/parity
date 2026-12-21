package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/whaaaley/parity/src/answers"
	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
	"github.com/whaaaley/parity/src/files"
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

// Says whether a comparison holds a given path: whether it covers a file pairing makes, a reference file under a pattern's example, a project file in an instance, or covers the example or an instance folder or lies in a listed one, so the check covers exactly what Narrow can keep.
func Holds(work Workspace) (func(given string) bool, error) {
	literal, err := pairs.PairLiteral(work.Config, work.Reference.Files, work.Project.Files, work.Differences.Instances)
	if err != nil {
		return nil, err
	}
	paired, err := pairs.PairPatterns(work.Config, work.Reference.Files, work.Project.Files, work.Differences.Instances)
	if err != nil {
		return nil, err
	}
	var held, listed []string
	examples, folders := pairs.Folders{}, pairs.Folders{}
	for _, pair := range literal {
		held = append(held, pair.ProjectPath)
	}
	// A present pair's file is held below as a file in its instance.
	for _, pair := range paired {
		if !pair.Present {
			held = append(held, pair.ProjectPath)
		}
	}
	for _, pattern := range work.Config.Patterns {
		examples[pattern.From] = true
		instances, err := pairs.InstancesFrom(work.Differences.Instances, pattern, work.Reference.Files, work.Project.Files)
		if err != nil {
			return nil, err
		}
		for _, instance := range instances {
			folders[instance.Folder] = true
		}
		for _, name := range pattern.Instances {
			listed = append(listed, strings.Replace(pattern.To, config.NameSegment, name, 1))
		}
	}
	for _, name := range work.Reference.Files {
		if examples.Hold(name) {
			held = append(held, name)
		}
	}
	for _, name := range work.Project.Files {
		if folders.Hold(name) {
			held = append(held, name)
		}
	}
	for _, set := range []pairs.Folders{folders, examples} {
		for folder := range set {
			held = append(held, folder)
		}
	}
	return func(given string) bool {
		return slices.ContainsFunc(held, func(name string) bool { return within([]string{given}, name) }) || slices.ContainsFunc(listed, func(folder string) bool { return within([]string{folder}, given) })
	}, nil
}

// Refuses a path the comparison does not hold, since the check would cover nothing.
func HeldPaths(work Workspace, paths []string) error {
	holds, err := Holds(work)
	if err != nil {
		return err
	}
	for _, given := range paths {
		if !holds(given) {
			return fmt.Errorf("neither side holds %s, so the check would cover nothing", given)
		}
	}
	return nil
}

// Keeps the literal files under the given paths, and whole every pattern a path touches.
func Narrow(differences Differences, comparisonConfig config.Config, paths, referenceFiles, projectFiles []string) Differences {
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
		if !touches(differences, pattern, paths, referenceFiles, projectFiles) {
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

// A path touches a pattern when it holds, lies inside, or as a glob matches the example, an instance's folder or a file in it, any template file, or a file an instance lacks, so an instance with no finding left still has its stale answers judged.
func touches(differences Differences, pattern config.Pattern, paths, referenceFiles, projectFiles []string) bool {
	near := func(folder string) bool {
		return within(paths, folder) || slices.ContainsFunc(paths, func(given string) bool { return within([]string{folder}, given) })
	}
	if near(pattern.From) {
		return true
	}

	for _, instance := range differences.Instances[pattern.Name] {
		if near(instance.Folder) {
			return true
		}
		// The sorted project list holds the instance's files in one run, so the search starts there and stops at the first match.
		prefix := instance.Folder + "/"
		start, _ := slices.BinarySearch(projectFiles, prefix)
		for _, name := range projectFiles[start:] {
			if !strings.HasPrefix(name, prefix) {
				break
			}
			if within(paths, name) {
				return true
			}
		}
	}
	// Any template file counts, clean or not, so a path naming one still has the pattern's stale answers judged; near has already taken every literal path that could.
	if slices.ContainsFunc(paths, files.IsGlob) && slices.ContainsFunc(referenceFiles, func(name string) bool { return strings.HasPrefix(name, pattern.From+"/") && within(paths, name) }) {
		return true
	}
	for templatePath, instances := range differences.LackingFiles[pattern.Name] {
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
		// The differences are narrowed already, so a literal key naming a kept one-sided file lies within the paths, and only a glob is tried against them.
		coversOneSided := func(pair pairs.LiteralPair) bool { return answers.Covers(key, pair.ProjectPath) }
		if within(paths, key) || holdsHunks || files.IsGlob(key) && slices.ContainsFunc(differences.OneSided, coversOneSided) {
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
