package parity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Swap struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Pattern struct {
	Name      string            `json:"name"`
	From      string            `json:"from"`
	To        string            `json:"to"`
	Swaps     []Swap            `json:"swaps"`
	Paths     []Swap            `json:"paths"`
	Plurals   map[string]string `json:"plurals"`
	Instances []string          `json:"instances"`
	Exclude   []string          `json:"exclude"`
	Files     map[string]string `json:"files"`
}

type Config struct {
	Reference string    `json:"reference"`
	Swaps     []Swap    `json:"swaps"`
	Include   []string  `json:"include"`
	Exclude   []string  `json:"exclude"`
	Secrets   []string  `json:"secrets"`
	Patterns  []Pattern `json:"patterns"`
}

const configFile = "tools.config.json"

const nameSegment = "{name}"

func validSwaps(swaps []Swap) error {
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
		if segment == nameSegment {
			segmentsNamed++
		}
	}
	if segmentsNamed != 1 || segments[0] == nameSegment {
		return fmt.Errorf("the pattern %s needs exactly one %s segment in to, below a folder", pattern.Name, nameSegment)
	}

	if err := validSwaps(pattern.Swaps); err != nil {
		return err
	}
	if err := validSwaps(pattern.Paths); err != nil {
		return err
	}
	if len(wordsOf(path.Base(pattern.From))) == 0 {
		return fmt.Errorf("the pattern %s's from folder has no letter or digit to name it by", pattern.Name)
	}
	for instance, plural := range pattern.Plurals {
		if len(wordsOf(plural)) == 0 {
			return fmt.Errorf("the pattern %s's plural for %s has no letter or digit", pattern.Name, instance)
		}
	}

	example := formsOf(path.Base(pattern.From), pattern.Plurals)
	named := map[string]string{}
	for key := range pattern.Files {
		templatePath := resolved(key, example)
		if other, taken := named[templatePath]; taken {
			return fmt.Errorf("the pattern %s's files keys %s and %s both name %s", pattern.Name, min(other, key), max(other, key), templatePath)
		}
		named[templatePath] = key
	}

	return validGlobs(pattern.Exclude)
}

func parseConfig(data []byte) (Config, error) {
	var file map[string]json.RawMessage
	if err := json.Unmarshal(data, &file); err != nil {
		return Config{}, fmt.Errorf("%s is not JSON: %w", configFile, err)
	}

	section, found := file["parity"]
	if !found {
		return Config{}, fmt.Errorf("%s has no parity section", configFile)
	}

	decoder := json.NewDecoder(bytes.NewReader(section))
	decoder.DisallowUnknownFields()
	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("the parity section: %w", err)
	}

	if config.Reference == "" {
		return Config{}, errors.New("the parity section names no reference")
	}
	if len(config.Include) == 0 {
		return Config{}, errors.New("the parity section includes no paths")
	}
	if config.Secrets == nil {
		return Config{}, errors.New("the parity section names no secrets, so list the files never to read, or [] for none")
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

func loadConfig(projectRoot string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(projectRoot, configFile))
	if err != nil {
		return Config{}, err
	}

	return parseConfig(data)
}

func referenceRootOf(projectRoot string, config Config) string {
	if filepath.IsAbs(config.Reference) {
		return config.Reference
	}

	return filepath.Join(projectRoot, config.Reference)
}
