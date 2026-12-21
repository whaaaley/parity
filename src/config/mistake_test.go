package config

import (
	"strings"
	"testing"
)

func TestAConfigMistakeIsNamedInTheFilesOwnTerms(t *testing.T) {
	const pattern = "reference = \"../t\"\ninclude = [\"**\"]\nsecrets = []\n[[patterns]]\n"
	for text, want := range map[string]string{
		`include = "x"`:              ".parity/x.toml: include should be a list, not text",
		`include = [1]`:              ".parity/x.toml: each entry of include should be text, not a number",
		`reference = 5`:              ".parity/x.toml: reference should be text, not a number",
		`exclude = [inf]`:            ".parity/x.toml: no key takes the number inf",
		`exclude = [-inf]`:           ".parity/x.toml: no key takes the number -inf",
		`reference = nan`:            ".parity/x.toml: no key takes the number nan",
		`reference = true`:           ".parity/x.toml: reference should be text, not true or false",
		`reference = { a = 1 }`:      ".parity/x.toml: reference should be text, not a table",
		`secret = []`:                `.parity/x.toml holds the key "secret", which parity does not know`,
		`swaps = ["a"]`:              ".parity/x.toml: each entry of swaps should be a table, not text",
		pattern + `name = 3`:         ".parity/x.toml: patterns.name should be text, not a number",
		pattern + `too = "d/{name}"`: `.parity/x.toml holds the key "too", which parity does not know`,
		pattern + `plurals = []`:     ".parity/x.toml: patterns.plurals should be a table, not a list",
	} {
		_, err := parseComparison("x", []byte(text+"\n"), shared{})
		if err == nil {
			t.Errorf("%q is accepted", text)
			continue
		}
		if err.Error() != want || strings.Contains(err.Error(), "json") || strings.Contains(err.Error(), "unmarshal") {
			t.Errorf("%q is refused with %q, want %q", text, err, want)
		}
	}
}
