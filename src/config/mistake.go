package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// What each kind of value is called in a refusal, by the name encoding/json gives it.
var valueWords = map[string]string{"string": "text", "number": "a number", "bool": "true or false", "array": "a list", "object": "a table"}

var (
	firstPatternIndex = regexp.MustCompile(`^patterns\.\d+\b`)
	lastIndex         = regexp.MustCompile(`\.\d+(\.[a-z]+)$`)
	entryIndex        = regexp.MustCompile(`\.\d+$`)
)

// Says a decoding mistake in the terms of the TOML file a person wrote, since the tables pass through JSON only inside parity.
func Mistake(file string, err error) error {
	if quoted, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); unknown {
		return fmt.Errorf("%s holds the key %s, which parity does not know", file, quoted)
	}
	var wrong *json.UnmarshalTypeError
	if !errors.As(err, &wrong) {
		return fmt.Errorf("%s: %w", file, err)
	}

	found, _, _ := strings.Cut(wrong.Value, " ")
	found = valueWords[found]
	if found == "" {
		found = "another kind of value"
	}
	// A list's entries are numbered on the way through JSON, and TOML's keys are not.
	key := firstPatternIndex.ReplaceAllString(wrong.Field, "patterns")
	key = lastIndex.ReplaceAllString(key, "$1")
	if entryIndex.MatchString(key) {
		return fmt.Errorf("%s: each entry of %s should be %s, not %s", file, entryIndex.ReplaceAllString(key, ""), wordFor(wrong.Type), found)
	}
	if key == "" {
		return fmt.Errorf("%s: the comparison should be %s, not %s", file, wordFor(wrong.Type), found)
	}
	return fmt.Errorf("%s: %s should be %s, not %s", file, key, wordFor(wrong.Type), found)
}

func wordFor(wanted reflect.Type) string {
	switch wanted.Kind() {
	case reflect.String:
		return "text"
	case reflect.Slice:
		return "a list"
	default:
		return "a table"
	}
}
