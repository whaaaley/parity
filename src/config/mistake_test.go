package config

import (
	"strings"
	"testing"
)

func TestAConfigMistakeIsNamedInTheFilesOwnTerms(t *testing.T) {
	const pattern = "reference = \"../t\"\ninclude = [\"**\"]\nsecrets = []\n[[comparison.x.patterns]]\n"
	for text, want := range map[string]string{
		`include = "x"`:              "parity.toml: include should be a list, not text",
		`include = [1]`:              "parity.toml: each entry of include should be text, not a number",
		`reference = 5`:              "parity.toml: reference should be text, not a number",
		`reference = true`:           "parity.toml: reference should be text, not true or false",
		`secret = []`:                `parity.toml holds the key "secret", which parity does not know`,
		`swaps = ["a"]`:              "parity.toml: each entry of swaps should be a table, not text",
		pattern + `name = 3`:         "parity.toml: patterns.name should be text, not a number",
		pattern + `too = "d/{name}"`: `parity.toml holds the key "too", which parity does not know`,
		pattern + `plurals = []`:     "parity.toml: patterns.plurals should be a table, not a list",
	} {
		_, err := parseConfigs([]byte("version = 1\n[comparison.x]\n" + text + "\n"))
		if err == nil {
			t.Errorf("%q is accepted", text)
			continue
		}
		if !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "json") || strings.Contains(err.Error(), "unmarshal") {
			t.Errorf("%q is refused with %q, want %q", text, err, want)
		}
	}
}
