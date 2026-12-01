package parity

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

type Side int

const (
	bothSides Side = iota
	referenceOnly
	projectOnly
)

// A file outside every pattern, paired by its own path through the global swaps.
type LiteralPair struct {
	ProjectPath   string
	ReferencePath string
	Side          Side
}

// One project folder repeating a pattern, with the swaps its name gives.
type Instance struct {
	Name      string
	Folder    string
	Swaps     []Swap
	PathSwaps []Swap
}

// A template file of a pattern paired with its counterpart in one instance, which the instance may lack.
type PatternPair struct {
	Pattern      string
	TemplatePath string
	Instance     Instance
	ProjectPath  string
	Present      bool
}

func included(config Config, name string) bool {
	return matchesAny(config.Include, name) && !matchesAny(config.Exclude, name)
}

// The folder holding a pattern's instances, as the segments of to before its {name}.
func parentOf(pattern Pattern) string {
	before, _, _ := strings.Cut(pattern.To, nameSegment)
	return strings.TrimSuffix(before, "/")
}

// The folder name right under a parent that a path lies in, or nothing for a path outside it.
func childOf(parent, name string) string {
	rest, found := strings.CutPrefix(name, parent+"/")
	if !found {
		return ""
	}
	child, _, nested := strings.Cut(rest, "/")
	if !nested {
		return ""
	}
	return child
}

func instancesOf(pattern Pattern, referenceFiles, projectFiles []string) ([]Instance, error) {
	parent := parentOf(pattern)
	templateNames := map[string]bool{}
	for _, name := range referenceFiles {
		if child := childOf(parent, name); child != "" {
			templateNames[child] = true
		}
	}

	names := map[string]bool{}
	for _, name := range projectFiles {
		child := childOf(parent, name)
		if child == "" || templateNames[child] || matchesAny(pattern.Exclude, parent+"/"+child) {
			continue
		}
		names[child] = true
	}
	for _, name := range pattern.Instances {
		names[name] = true
	}

	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)

	instances := make([]Instance, 0, len(sorted))
	for _, name := range sorted {
		if len(wordsOf(name)) == 0 {
			return nil, fmt.Errorf("the folder %s/%s has no letters or digits to name an instance by, so exclude it", parent, name)
		}
		forms := formsOf(name, pattern.Plurals)
		swaps := resolvedSwaps(pattern.Swaps, forms)
		pathSwaps := swaps
		if len(pattern.Paths) > 0 {
			pathSwaps = append(resolvedSwaps(pattern.Paths, forms), swaps...)
		}
		instances = append(instances, Instance{Name: name, Folder: strings.Replace(pattern.To, nameSegment, name, 1), Swaps: swaps, PathSwaps: pathSwaps})
	}
	return instances, nil
}

func underAny(folders []string, name string) bool {
	for _, folder := range folders {
		if strings.HasPrefix(name, folder+"/") {
			return true
		}
	}
	return false
}

func pairLiteral(config Config, referenceFiles, projectFiles []string) ([]LiteralPair, error) {
	var templateFolders, instanceFolders []string
	for _, pattern := range config.Patterns {
		// The project keeping a folder of the example's own name pairs it by path, so only an example the project lacks stays out.
		if !slices.ContainsFunc(projectFiles, func(name string) bool { return strings.HasPrefix(name, pattern.From+"/") }) {
			templateFolders = append(templateFolders, pattern.From)
		}
		instances, err := instancesOf(pattern, referenceFiles, projectFiles)
		if err != nil {
			return nil, err
		}
		for _, instance := range instances {
			instanceFolders = append(instanceFolders, instance.Folder)
		}

		// A folder the pattern's exclude names is out of the check entirely, as the config's own exclude would leave it.
		parent := parentOf(pattern)
		for _, name := range append(append([]string{}, referenceFiles...), projectFiles...) {
			child := childOf(parent, name)
			if child != "" && matchesAny(pattern.Exclude, parent+"/"+child) {
				instanceFolders = append(instanceFolders, parent+"/"+child)
			}
		}
	}

	fromReference := map[string]string{}
	for _, referencePath := range referenceFiles {
		projectPath := swapNames(referencePath, config.Swaps)
		if underAny(templateFolders, referencePath) || underAny(instanceFolders, projectPath) || !included(config, projectPath) {
			continue
		}
		if other, taken := fromReference[projectPath]; taken {
			return nil, fmt.Errorf("%s and %s both become %s, so swap one of them elsewhere", min(other, referencePath), max(other, referencePath), projectPath)
		}
		fromReference[projectPath] = referencePath
	}

	var pairs []LiteralPair
	for _, projectPath := range projectFiles {
		if underAny(instanceFolders, projectPath) || !included(config, projectPath) {
			continue
		}
		referencePath, found := fromReference[projectPath]
		if !found {
			pairs = append(pairs, LiteralPair{ProjectPath: projectPath, Side: projectOnly})
			continue
		}
		pairs = append(pairs, LiteralPair{ProjectPath: projectPath, ReferencePath: referencePath, Side: bothSides})
		delete(fromReference, projectPath)
	}
	for projectPath, referencePath := range fromReference {
		pairs = append(pairs, LiteralPair{ProjectPath: projectPath, ReferencePath: referencePath, Side: referenceOnly})
	}

	sort.Slice(pairs, func(i, j int) bool { return pairs[i].ProjectPath < pairs[j].ProjectPath })
	return pairs, nil
}

func pairPatterns(config Config, referenceFiles, projectFiles []string) ([]PatternPair, error) {
	for index, pattern := range config.Patterns {
		for _, other := range config.Patterns[:index] {
			parent, otherParent := parentOf(pattern), parentOf(other)
			if parent == otherParent || strings.HasPrefix(parent+"/", otherParent+"/") || strings.HasPrefix(otherParent+"/", parent+"/") {
				return nil, fmt.Errorf("the patterns %s and %s can both match a folder under %s", other.Name, pattern.Name, min(parent, otherParent))
			}
		}
	}

	present := map[string]bool{}
	for _, name := range projectFiles {
		present[name] = true
	}

	var pairs []PatternPair
	for _, pattern := range config.Patterns {
		instances, err := instancesOf(pattern, referenceFiles, projectFiles)
		if err != nil {
			return nil, err
		}

		var templatePaths []string
		for _, name := range referenceFiles {
			if relative, found := strings.CutPrefix(name, pattern.From+"/"); found {
				templatePaths = append(templatePaths, relative)
			}
		}
		sort.Strings(templatePaths)

		for _, instance := range instances {
			instance.Swaps = append(append([]Swap{}, instance.Swaps...), config.Swaps...)
			instance.PathSwaps = append(append([]Swap{}, instance.PathSwaps...), config.Swaps...)
			claimed := map[string]string{}
			for _, templatePath := range templatePaths {
				projectPath := instancePath(pattern, instance, templatePath)
				if !included(config, projectPath) {
					continue
				}
				if other, taken := claimed[projectPath]; taken {
					return nil, fmt.Errorf("%s and %s both become %s in %s", min(other, templatePath), max(other, templatePath), projectPath, instance.Name)
				}
				claimed[projectPath] = templatePath
				pairs = append(pairs, PatternPair{Pattern: pattern.Name, TemplatePath: templatePath, Instance: instance, ProjectPath: projectPath, Present: present[projectPath]})
			}
		}
	}

	return pairs, nil
}
