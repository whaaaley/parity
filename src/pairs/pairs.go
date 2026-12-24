package pairs

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/names"
)

type Side int

const (
	BothSides Side = iota
	ReferenceOnly
	ProjectOnly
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
	Swaps     []names.Swap
	PathSwaps []names.Swap
}

// A template file of a pattern paired with its counterpart in one instance, which the instance may lack.
type PatternPair struct {
	Pattern      string
	TemplatePath string
	Instance     Instance
	ProjectPath  string
	Present      bool
}

func Included(comparisonConfig config.Config, name string) bool {
	return files.MatchesAny(comparisonConfig.Include, name) && !files.MatchesAny(comparisonConfig.Exclude, name)
}

// Refuses a compared path that could forge a line of output, or that no answer could be kept under.
func refuseFaulty(side, name string) error {
	if fault := files.NameFault(name); fault != "" {
		return fmt.Errorf("the %s's path %q holds %s, so rename it or leave it out with exclude", side, name, fault)
	}
	return nil
}

// The folder holding a pattern's instances, as the segments of to before its {name}.
func ParentOf(pattern config.Pattern) string {
	before, _, _ := strings.Cut(pattern.To, config.NameSegment)
	return strings.TrimSuffix(before, "/")
}

// The folder name right under a parent that a path lies in, or nothing for a path outside it.
func ChildOf(parent, name string) string {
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

func InstancesOf(pattern config.Pattern, referenceFiles, projectFiles []string) ([]Instance, error) {
	parent := ParentOf(pattern)
	templateNames := map[string]bool{}
	for _, name := range referenceFiles {
		if child := ChildOf(parent, name); child != "" {
			templateNames[child] = true
		}
	}

	instanceNames := map[string]bool{}
	for _, name := range projectFiles {
		child := ChildOf(parent, name)
		if child == "" || templateNames[child] || files.MatchesAny(pattern.Exclude, parent+"/"+child) {
			continue
		}
		instanceNames[child] = true
	}
	for _, name := range pattern.Instances {
		instanceNames[name] = true
	}

	sorted := make([]string, 0, len(instanceNames))
	for name := range instanceNames {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)

	instances := make([]Instance, 0, len(sorted))
	for _, name := range sorted {
		if !names.HasLetterOrDigit(name) {
			if err := refuseFaulty("project", parent+"/"+name); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("the folder %s/%s has no letters or digits to name an instance by, so exclude it", parent, name)
		}
		forms := names.FormsOf(name, pattern.Plurals)
		swaps := names.ResolvedSwaps(pattern.Swaps, forms)
		pathSwaps := swaps
		if len(pattern.Paths) > 0 {
			pathSwaps = append(names.ResolvedSwaps(pattern.Paths, forms), swaps...)
		}
		instances = append(instances, Instance{Name: name, Folder: strings.Replace(pattern.To, config.NameSegment, name, 1), Swaps: swaps, PathSwaps: pathSwaps})
	}
	return instances, nil
}

// A pattern's instances from found where it holds them, or found here otherwise, so a comparison finds them once.
func InstancesFrom(found map[string][]Instance, pattern config.Pattern, referenceFiles, projectFiles []string) ([]Instance, error) {
	if instances, ok := found[pattern.Name]; ok {
		return instances, nil
	}
	return InstancesOf(pattern, referenceFiles, projectFiles)
}

// A set of folders, so whether a name lies under any of them costs its depth rather than their count.
type Folders map[string]bool

// Whether name lies under any folder in the set.
func (folders Folders) Hold(name string) bool {
	if len(folders) == 0 {
		return false
	}
	for end := strings.LastIndexByte(name, '/'); end > 0; end = strings.LastIndexByte(name[:end], '/') {
		if folders[name[:end]] {
			return true
		}
	}
	return false
}

// Pairs files by path, reading each pattern's instances from found where it holds them and finding them otherwise.
func PairLiteral(comparisonConfig config.Config, referenceFiles, projectFiles []string, found map[string][]Instance) ([]LiteralPair, error) {
	templateFolders, instanceFolders := Folders{}, Folders{}
	for _, pattern := range comparisonConfig.Patterns {
		// The project keeping a folder of the example's own name pairs it by path, so only an example the project lacks stays out.
		if !slices.ContainsFunc(projectFiles, func(name string) bool { return strings.HasPrefix(name, pattern.From+"/") }) {
			templateFolders[pattern.From] = true
		}
		instances, err := InstancesFrom(found, pattern, referenceFiles, projectFiles)
		if err != nil {
			return nil, err
		}
		for _, instance := range instances {
			instanceFolders[instance.Folder] = true
		}

		// A folder the pattern's exclude names is out of the check entirely, as the config's own exclude would leave it.
		if len(pattern.Exclude) == 0 {
			continue
		}
		parent := ParentOf(pattern)
		for _, list := range [][]string{referenceFiles, projectFiles} {
			for _, name := range list {
				child := ChildOf(parent, name)
				if child != "" && files.MatchesAny(pattern.Exclude, parent+"/"+child) {
					instanceFolders[parent+"/"+child] = true
				}
			}
		}
	}

	fromReference := map[string]string{}
	for _, referencePath := range referenceFiles {
		projectPath := names.SwapNames(referencePath, comparisonConfig.Swaps)
		if templateFolders.Hold(referencePath) || instanceFolders.Hold(projectPath) || !Included(comparisonConfig, projectPath) {
			continue
		}
		if err := refuseFaulty("reference", referencePath); err != nil {
			return nil, err
		}
		if projectPath != referencePath && !config.CouldBeAPath(projectPath) {
			return nil, fmt.Errorf("the swaps make %s into %s, which no file can be, so swap it elsewhere", referencePath, projectPath)
		}
		if other, taken := fromReference[projectPath]; taken {
			return nil, fmt.Errorf("%s and %s both become %s, so swap one of them elsewhere", min(other, referencePath), max(other, referencePath), projectPath)
		}
		fromReference[projectPath] = referencePath
	}

	var pairs []LiteralPair
	for _, projectPath := range projectFiles {
		if instanceFolders.Hold(projectPath) || !Included(comparisonConfig, projectPath) {
			continue
		}
		if err := refuseFaulty("project", projectPath); err != nil {
			return nil, err
		}
		referencePath, found := fromReference[projectPath]
		if !found {
			pairs = append(pairs, LiteralPair{ProjectPath: projectPath, Side: ProjectOnly})
			continue
		}
		pairs = append(pairs, LiteralPair{ProjectPath: projectPath, ReferencePath: referencePath, Side: BothSides})
		delete(fromReference, projectPath)
	}
	for projectPath, referencePath := range fromReference {
		pairs = append(pairs, LiteralPair{ProjectPath: projectPath, ReferencePath: referencePath, Side: ReferenceOnly})
	}

	sort.Slice(pairs, func(i, j int) bool { return pairs[i].ProjectPath < pairs[j].ProjectPath })
	return pairs, nil
}

// Pairs each template file with each instance's counterpart, reading the instances from found where it holds them and finding them otherwise.
func PairPatterns(comparisonConfig config.Config, referenceFiles, projectFiles []string, found map[string][]Instance) ([]PatternPair, error) {
	for index, pattern := range comparisonConfig.Patterns {
		for _, other := range comparisonConfig.Patterns[:index] {
			parent, otherParent := ParentOf(pattern), ParentOf(other)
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
	for _, pattern := range comparisonConfig.Patterns {
		instances, err := InstancesFrom(found, pattern, referenceFiles, projectFiles)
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
			instance.Swaps = append(append([]names.Swap{}, instance.Swaps...), comparisonConfig.Swaps...)
			instance.PathSwaps = append(append([]names.Swap{}, instance.PathSwaps...), comparisonConfig.Swaps...)
			claimed := map[string]string{}
			for _, templatePath := range templatePaths {
				projectPath := InstancePath(pattern, instance, templatePath)
				if !Included(comparisonConfig, projectPath) {
					continue
				}
				if err := cmp.Or(refuseFaulty("reference", pattern.From+"/"+templatePath), refuseFaulty("project", projectPath)); err != nil {
					return nil, err
				}
				if !config.CouldBeAPath(projectPath) {
					return nil, fmt.Errorf("the pattern %s makes %s into %s in %s, which no file can be", pattern.Name, templatePath, projectPath, instance.Name)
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

// The project path of a pattern's template file in one instance, through the pattern's files map first and then the instance's swaps.
func InstancePath(pattern config.Pattern, instance Instance, templatePath string) string {
	example := names.FormsOf(path.Base(pattern.From), pattern.Plurals)
	for templateKey, projectValue := range pattern.Files {
		if names.Resolved(templateKey, example) == templatePath {
			return instance.Folder + "/" + names.Resolved(projectValue, names.FormsOf(instance.Name, pattern.Plurals))
		}
	}

	return instance.Folder + "/" + names.SwapNames(templatePath, instance.PathSwaps)
}
