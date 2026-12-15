package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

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
}

const configFile = "parity.toml"

const NameSegment = "{name}"

func validSwaps(swaps []names.Swap) error {
	for _, swap := range swaps {
		if swap.From == "" || swap.To == "" {
			return fmt.Errorf("the swap from %q to %q has an empty side", swap.From, swap.To)
		}
	}
	return nil
}

func validGlobs(globs []string) error {
	for _, glob := range globs {
		if _, err := path.Match(glob, ""); err != nil {
			return fmt.Errorf("the glob %q is malformed", glob)
		}
	}
	return nil
}

func validPattern(pattern Pattern) error {
	if pattern.Name == "" {
		return errors.New("a pattern has no name")
	}
	if pattern.From == "" {
		return fmt.Errorf("the pattern %s has no from", pattern.Name)
	}

	segments := strings.Split(pattern.To, "/")
	segmentsNamed := 0
	for _, segment := range segments {
		if segment == NameSegment {
			segmentsNamed++
		}
	}
	if segmentsNamed != 1 || segments[0] == NameSegment {
		return fmt.Errorf("the pattern %s needs exactly one %s segment in to, below a folder", pattern.Name, NameSegment)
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
		if !names.HasLetterOrDigit(plural) {
			return fmt.Errorf("the pattern %s's plural for %s has no letter or digit", pattern.Name, instance)
		}
	}

	example := names.FormsOf(path.Base(pattern.From), pattern.Plurals)
	named := map[string]string{}
	for key := range pattern.Files {
		templatePath := names.Resolved(key, example)
		if other, taken := named[templatePath]; taken {
			return fmt.Errorf("the pattern %s's files keys %s and %s both name %s", pattern.Name, min(other, key), max(other, key), templatePath)
		}
		named[templatePath] = key
	}

	return validGlobs(pattern.Exclude)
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

// The one version of parity's TOML files this parity reads.
const Version = 1

// Reads a parity TOML file's comparison tables, each as JSON, after refusing a file whose version is not Version or whose top level holds another key.
func ComparisonTables(name string, data []byte) (map[string]json.RawMessage, error) {
	var file struct {
		Version    int            `toml:"version"`
		Comparison map[string]any `toml:"comparison"`
	}
	meta, err := toml.Decode(string(data), &file)
	if err != nil {
		return nil, fmt.Errorf("%s is not TOML: %w", name, err)
	}
	if !meta.IsDefined("version") || file.Version != Version {
		return nil, fmt.Errorf("%s needs version = %d", name, Version)
	}
	for _, key := range meta.Keys() {
		if key[0] != "version" && key[0] != "comparison" {
			return nil, fmt.Errorf("%s holds %s, which is neither version nor comparison", name, key[0])
		}
	}

	tables := map[string]json.RawMessage{}
	for comparison, table := range file.Comparison {
		encoded, err := json.Marshal(table)
		if err != nil {
			return nil, err
		}
		tables[comparison] = encoded
	}
	return tables, nil
}

// Reads parity.toml's comparison tables, each as JSON, for the trust pins and the config's own parse.
func ConfigTables(projectRoot string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(projectRoot, configFile))
	if err != nil {
		return nil, err
	}
	return ComparisonTables(configFile, data)
}

// Reads parity.toml's comparisons, each named by its table, so a project can be compared with several templates.
func parseConfigs(data []byte) (map[string]Config, error) {
	comparisons, err := ComparisonTables(configFile, data)
	if err != nil {
		return nil, err
	}
	if len(comparisons) == 0 {
		return nil, fmt.Errorf("%s names no comparison", configFile)
	}

	configs := map[string]Config{}
	for name, raw := range comparisons {
		if !validName(name) {
			return nil, fmt.Errorf("the comparison %q needs a name of lowercase letters, digits and dashes", name)
		}
		config, err := ParseComparison(raw)
		if err != nil {
			return nil, fmt.Errorf("the comparison %s: %w", name, err)
		}
		configs[name] = config
	}
	return configs, nil
}

func ParseComparison(section []byte) (Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(section))
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, err
	}

	if config.Reference == "" {
		return Config{}, errors.New("it names no reference")
	}
	if len(config.Include) == 0 {
		return Config{}, errors.New("it includes no paths")
	}
	if config.Secrets == nil {
		return Config{}, errors.New("it names no secrets, so list the files never to read, or [] for none")
	}
	for _, secret := range config.Secrets {
		if err := validGlobs([]string{strings.TrimSuffix(strings.TrimPrefix(secret, "!"), "/")}); err != nil {
			return Config{}, err
		}
	}
	if err := validSwaps(config.Swaps); err != nil {
		return Config{}, err
	}
	if err := validGlobs(append(append([]string{}, config.Include...), config.Exclude...)); err != nil {
		return Config{}, err
	}

	names := map[string]bool{}
	for _, pattern := range config.Patterns {
		if err := validPattern(pattern); err != nil {
			return Config{}, err
		}
		if names[pattern.Name] {
			return Config{}, fmt.Errorf("two patterns are named %s", pattern.Name)
		}
		names[pattern.Name] = true
	}

	return config, nil
}

func LoadConfigs(projectRoot string) (map[string]Config, error) {
	data, err := os.ReadFile(filepath.Join(projectRoot, configFile))
	if err != nil {
		return nil, err
	}

	return parseConfigs(data)
}

func ReferenceRootOf(projectRoot string, config Config) string {
	if filepath.IsAbs(config.Reference) {
		return config.Reference
	}

	return filepath.Join(projectRoot, config.Reference)
}
