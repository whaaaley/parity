package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/parity/src/files"
	"github.com/whaaaley/parity/src/names"
)

type Pattern struct {
	Name      string            `json:"name"`
	From      string            `json:"from"`
	To        string            `json:"to"`
	Swaps     []names.Swap      `json:"swaps"`
	Paths     []names.Swap      `json:"paths"`
	Plurals   map[string]string `json:"plurals"`
	Instances []string          `json:"instances"`
	Exclude   []string          `json:"exclude"`
	Files     map[string]string `json:"files"`
}

type Config struct {
	Reference string       `json:"reference"`
	Swaps     []names.Swap `json:"swaps"`
	Include   []string     `json:"include"`
	Exclude   []string     `json:"exclude"`
	Secrets   []string     `json:"secrets"`
	Patterns  []Pattern    `json:"patterns"`
	// How much of each file must match, in percent, or nil when nothing says so.
	LeastShared *int    `json:"least_shared"`
	Limits      []Limit `json:"limits"`
}

// One file's own least share, in place of the comparison's.
type Limit struct {
	Path        string `json:"path"`
	LeastShared *int   `json:"least_shared"`
	Why         string `json:"why"`
}

// The most characters a reason holds, a limit's or an answer's.
const WhyLimit = 160

// Says whether anything asks how much each file shares.
func (config Config) MeasuresShares() bool {
	return config.LeastShared != nil || len(config.Limits) > 0
}

// The folder at a project's root that holds its comparisons and their answers, one file each.
const Folder = ".parity"

const (
	sharedFile    = "_shared.toml"
	answersSuffix = ".answers.toml"
)

// Names a file of the parity folder as a refusal prints it.
func inFolder(name string) string {
	return Folder + "/" + name
}

// Names a comparison's own file, relative to the project root.
func ComparisonFile(comparison string) string {
	return inFolder(comparison + ".toml")
}

// Names a comparison's answers file, relative to the project root.
func AnswersFile(comparison string) string {
	return inFolder(comparison + answersSuffix)
}

const NameSegment = "{name}"

func validSwaps(swaps []names.Swap) error {
	for i, swap := range swaps {
		if swap.From == "" || swap.To == "" {
			return fmt.Errorf("the swap from %q to %q has an empty side", swap.From, swap.To)
		}
		for _, earlier := range swaps[:i] {
			if earlier.From == swap.From {
				return fmt.Errorf("the swaps from %q to %q and to %q share a from, and only the first ever applies, so keep one", swap.From, earlier.To, swap.To)
			}
			if names.Shadows(earlier.From, swap.From) {
				return fmt.Errorf("the swap from %q to %q never applies, since the swap from %q to %q listed before it always wins there, so list the longer spelling first", swap.From, swap.To, earlier.From, earlier.To)
			}
		}
	}
	return nil
}

// Refuses a glob no path could ever match, which would compare or exclude nothing without a word.
// A well-formed glob that matches nothing today is left alone, since a shared include may name files this project lacks.
func validGlobs(key string, globs []string) error {
	for _, glob := range globs {
		if !CouldBeAPath(glob) {
			return fmt.Errorf("the %s entry %q can match nothing, since paths are written as a/b from the project's root", key, glob)
		}
		// Matches reads a glob one segment at a time, so each segment must be well formed on its own.
		for segment := range strings.SplitSeq(glob, "/") {
			if _, err := path.Match(segment, ""); err != nil {
				return fmt.Errorf("the glob %q is malformed", glob)
			}
		}
	}
	return nil
}

// Every path parity compares is clean and relative, so none has an empty, . or .. segment.
func CouldBeAPath(entry string) bool {
	for segment := range strings.SplitSeq(entry, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func validPattern(pattern Pattern) error {
	if pattern.Name == "" {
		return errors.New("a pattern has no name")
	}
	if pattern.From == "" {
		return fmt.Errorf("the pattern %s has no from", pattern.Name)
	}
	if !CouldBeAPath(pattern.From) {
		return fmt.Errorf("the pattern %s's from %q can match nothing, since paths are written as a/b from the template's root", pattern.Name, pattern.From)
	}

	segments := strings.Split(pattern.To, "/")
	segmentsNamed := 0
	for _, segment := range segments {
		if segment == NameSegment {
			segmentsNamed++
		}
	}
	// ParentOf and each instance's folder read the first {name} in to, so that one must be the named segment.
	before, after, _ := strings.Cut(pattern.To, NameSegment)
	if segmentsNamed != 1 || !strings.HasSuffix(before, "/") || after != "" && !strings.HasPrefix(after, "/") {
		return fmt.Errorf("the pattern %s needs exactly one %s segment in to, below a folder and before any other %s", pattern.Name, NameSegment, NameSegment)
	}
	if !CouldBeAPath(pattern.To) {
		return fmt.Errorf("the pattern %s's to %q can match nothing, since paths are written as a/b from the project's root", pattern.Name, pattern.To)
	}
	for _, instance := range pattern.Instances {
		if strings.Contains(instance, "/") || !CouldBeAPath(instance) {
			return fmt.Errorf("the pattern %s's instances entry %q is not the name of one folder", pattern.Name, instance)
		}
		if !names.HasLetterOrDigit(instance) {
			return fmt.Errorf("the pattern %s's instances entry %q has no ASCII letter or digit to name it by", pattern.Name, instance)
		}
	}

	if err := validSwaps(pattern.Swaps); err != nil {
		return err
	}
	if err := validSwaps(pattern.Paths); err != nil {
		return err
	}
	if !names.HasLetterOrDigit(path.Base(pattern.From)) {
		return fmt.Errorf("the pattern %s's from folder has no letter or digit to name it by", pattern.Name)
	}
	for instance, plural := range pattern.Plurals {
		if strings.Contains(instance, "/") || !CouldBeAPath(instance) {
			return fmt.Errorf("the pattern %s's plurals key %q is not the name of one folder", pattern.Name, instance)
		}
		if !names.HasLetterOrDigit(instance) {
			return fmt.Errorf("the pattern %s's plurals key %q has no ASCII letter or digit to name it by", pattern.Name, instance)
		}
		if !names.HasLetterOrDigit(plural) {
			return fmt.Errorf("the pattern %s's plural for %s has no letter or digit", pattern.Name, instance)
		}
	}

	// InstancePath fills a key with the from folder's forms and a value with its instance's, so each is checked as filled, for every instance listed.
	example := names.FormsOf(path.Base(pattern.From), pattern.Plurals)
	named := map[string]string{}
	for key, value := range pattern.Files {
		templatePath := names.Resolved(key, example)
		if !CouldBeAPath(templatePath) {
			return fmt.Errorf("the pattern %s's files entry %q = %q names the template file %q, which no clean path can be", pattern.Name, key, value, templatePath)
		}
		if !CouldBeAPath(value) {
			return fmt.Errorf("the pattern %s's files entry %q = %q can match nothing, since paths are written as a/b below the pattern's folders", pattern.Name, key, value)
		}
		// Only a plural given with a slash can fill a value with a segment no path has, since every other form is one folder's words.
		if strings.Contains(value, "{names}") || strings.Contains(value, "{Names}") {
			for _, instance := range pattern.Instances {
				if !strings.Contains(pattern.Plurals[instance], "/") {
					continue
				}
				if filled := names.Resolved(value, names.FormsOf(instance, pattern.Plurals)); !CouldBeAPath(filled) {
					return fmt.Errorf("the pattern %s's files entry %q = %q names %q in the instance %s, which no clean path can be", pattern.Name, key, value, filled, instance)
				}
			}
		}
		if other, taken := named[templatePath]; taken {
			return fmt.Errorf("the pattern %s's files keys %s and %s both name %s", pattern.Name, min(other, key), max(other, key), templatePath)
		}
		named[templatePath] = key
	}

	return validGlobs(fmt.Sprintf("pattern %s's exclude", pattern.Name), pattern.Exclude)
}

// A comparison's name keys its settings and its answers, so it is a plain word a flag can carry.
func validName(name string) bool {
	for i, c := range []byte(name) {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' && i > 0) {
			return false
		}
	}
	return name != ""
}

// The one version of parity's config this parity reads, which _shared.toml states for the whole folder.
const Version = 1

// What every comparison starts from: the include and least share one may replace, and the secrets one may only add to.
type shared struct {
	Version     int      `json:"version"`
	Include     []string `json:"include"`
	Secrets     []string `json:"secrets"`
	LeastShared *int     `json:"least_shared"`
}

func validLeastShared(least *int) error {
	if least != nil && (*least < 0 || *least > 100) {
		return fmt.Errorf("least_shared is %d, and needs a whole number from 0 to 100", *least)
	}
	return nil
}

func validLimits(limits []Limit) error {
	named := map[string]bool{}
	for _, limit := range limits {
		if limit.Path == "" {
			return errors.New("a limits entry has no path")
		}
		if files.IsGlob(limit.Path) || !CouldBeAPath(limit.Path) {
			return fmt.Errorf("the limits entry %q needs one file's path, written as a/b from the project's root", limit.Path)
		}
		if named[limit.Path] {
			return fmt.Errorf("two limits entries name %s", limit.Path)
		}
		named[limit.Path] = true
		if limit.LeastShared == nil {
			return fmt.Errorf("the limits entry %s has no least_shared", limit.Path)
		}
		if err := validLeastShared(limit.LeastShared); err != nil {
			return fmt.Errorf("the limits entry %s: %w", limit.Path, err)
		}
		if strings.TrimSpace(limit.Why) == "" || strings.ContainsAny(limit.Why, "\r\n") || utf8.RuneCountInString(limit.Why) > WhyLimit {
			return fmt.Errorf("the limits entry %s needs a why, on one line of at most %d characters", limit.Path, WhyLimit)
		}
	}
	return nil
}

// Reads a TOML file into a value, refusing any key the value does not define and naming the file in every mistake.
func Decode(file string, data []byte, into any) error {
	var table map[string]any
	if _, err := toml.Decode(string(data), &table); err != nil {
		return fmt.Errorf("%s is not TOML: %w", file, err)
	}
	if key, found := unknownKey(table, reflect.TypeOf(into)); found {
		return fmt.Errorf("%s holds the key %q, which parity does not know", file, key)
	}
	encoded, err := json.Marshal(table)
	if err != nil {
		return mistake(file, err)
	}
	if err := json.Unmarshal(encoded, into); err != nil {
		return mistake(file, err)
	}
	return nil
}

// Reads a file of the project, opening any refusal with the file's own name rather than its full path.
// A pipe, socket or device is refused before it is opened, since opening one can wait forever.
func ReadFile(projectRoot, file string) ([]byte, error) {
	name := filepath.Join(projectRoot, file)
	if info, err := os.Stat(name); err == nil && !info.IsDir() && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: is a pipe, socket or device, not a file", file)
	}
	data, err := os.ReadFile(name)
	var failed *fs.PathError
	if errors.As(err, &failed) {
		return nil, fmt.Errorf("%s: %w", file, failed.Err)
	}
	return data, err
}

func validSecrets(secrets []string) error {
	for _, secret := range secrets {
		// The secrets are read as the lines of one ignore file, so an entry holding a line break could add a "!" line unseen.
		if strings.ContainsAny(secret, "\r\n") {
			return fmt.Errorf("the secrets entry %q holds a line break, so list each file as its own entry", secret)
		}
		if err := files.ValidIgnore(secret); err != nil {
			return err
		}
	}
	return nil
}

func parseShared(data []byte) (shared, error) {
	file := inFolder(sharedFile)
	var common shared
	if err := Decode(file, data, &common); err != nil {
		return shared{}, err
	}
	if common.Version != Version {
		return shared{}, fmt.Errorf("%s needs version = %d", file, Version)
	}
	if err := errors.Join(validGlobs("include", common.Include), validSecrets(common.Secrets), validLeastShared(common.LeastShared)); err != nil {
		return shared{}, fmt.Errorf("%s: %w", file, err)
	}
	return common, nil
}

// Reads one comparison's file over what the shared file gives.
func parseComparison(name string, data []byte, common shared) (Config, error) {
	file := ComparisonFile(name)
	var config Config
	if err := Decode(file, data, &config); err != nil {
		return Config{}, err
	}
	// A shared secret stays secret here, so this file cannot uncover what the project hides from every comparison.
	for _, secret := range config.Secrets {
		if strings.HasPrefix(secret, "!") {
			return Config{}, fmt.Errorf("%s: the secrets entry %q keeps a file, which only %s may do", file, secret, inFolder(sharedFile))
		}
	}

	if config.Include == nil {
		config.Include = common.Include
	}
	if config.LeastShared == nil {
		config.LeastShared = common.LeastShared
	}
	if config.Secrets != nil || common.Secrets != nil {
		config.Secrets = append(append([]string{}, common.Secrets...), config.Secrets...)
	}
	if err := validConfig(config); err != nil {
		return Config{}, fmt.Errorf("%s: %w", file, err)
	}
	return config, nil
}

func validConfig(config Config) error {
	if config.Reference == "" {
		return errors.New("it names no reference")
	}
	if len(config.Include) == 0 {
		return fmt.Errorf("it includes no paths, here or in %s", inFolder(sharedFile))
	}
	if config.Secrets == nil {
		return fmt.Errorf("it names no secrets, here or in %s, so list the files never to read, or [] for none", inFolder(sharedFile))
	}
	if err := validSecrets(config.Secrets); err != nil {
		return err
	}
	if err := validSwaps(config.Swaps); err != nil {
		return err
	}
	if err := errors.Join(validGlobs("include", config.Include), validGlobs("exclude", config.Exclude), validLeastShared(config.LeastShared), validLimits(config.Limits)); err != nil {
		return err
	}

	named := map[string]bool{}
	for _, pattern := range config.Patterns {
		if err := validPattern(pattern); err != nil {
			return err
		}
		if named[pattern.Name] {
			return fmt.Errorf("two patterns are named %s", pattern.Name)
		}
		named[pattern.Name] = true
	}
	return nil
}

// Lists the comparisons the folder configures and those it holds answers for, refusing a TOML file whose name is neither's.
func namesIn(projectRoot string) (configured, answered []string, err error) {
	entries, err := os.ReadDir(filepath.Join(projectRoot, Folder))
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range entries {
		file := entry.Name()
		if file == sharedFile || !strings.HasSuffix(file, ".toml") {
			continue
		}
		name, isAnswers := strings.CutSuffix(file, answersSuffix)
		if !isAnswers {
			name = strings.TrimSuffix(file, ".toml")
		}
		if !validName(name) {
			return nil, nil, fmt.Errorf("%s: a comparison needs a name of lowercase letters, digits and dashes, not %q", inFolder(file), name)
		}
		if isAnswers {
			answered = append(answered, name)
		} else {
			configured = append(configured, name)
		}
	}
	return configured, answered, nil
}

// Names every comparison with an answers file, in sorted order, whether or not it is still configured.
func Answered(projectRoot string) ([]string, error) {
	_, answered, err := namesIn(projectRoot)
	slices.Sort(answered)
	return answered, err
}

// Reads the folder's comparisons, each named by its file, so a project can be compared with several templates.
func LoadConfigs(projectRoot string) (map[string]Config, error) {
	data, err := ReadFile(projectRoot, inFolder(sharedFile))
	if err != nil {
		return nil, err
	}
	common, err := parseShared(data)
	if err != nil {
		return nil, err
	}
	configured, _, err := namesIn(projectRoot)
	if err != nil {
		return nil, err
	}
	if len(configured) == 0 {
		return nil, fmt.Errorf("%s names no comparison, so add one as %s", Folder, inFolder("<name>.toml"))
	}

	configs := map[string]Config{}
	for _, name := range configured {
		data, err := ReadFile(projectRoot, ComparisonFile(name))
		if err != nil {
			return nil, err
		}
		configs[name], err = parseComparison(name, data, common)
		if err != nil {
			return nil, err
		}
	}
	return configs, nil
}

func ReferenceRootOf(projectRoot string, config Config) string {
	if filepath.IsAbs(config.Reference) {
		return config.Reference
	}

	return filepath.Join(projectRoot, config.Reference)
}
