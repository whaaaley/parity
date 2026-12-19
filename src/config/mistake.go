package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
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
func mistake(file string, err error) error {
	// TOML has infinity and not-a-number, and JSON has neither.
	var unsupported *json.UnsupportedValueError
	if errors.As(err, &unsupported) {
		return fmt.Errorf("%s: no key takes the number %s", file, strings.ToLower(strings.TrimPrefix(unsupported.Str, "+")))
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
	return fmt.Errorf("%s: %s should be %s, not %s", file, key, wordFor(wrong.Type), found)
}

func wordFor(wanted reflect.Type) string {
	switch wanted.Kind() {
	case reflect.String:
		return "text"
	case reflect.Int:
		return "a whole number"
	case reflect.Slice:
		return "a list"
	default:
		return "a table"
	}
}

// Finds a key no field of the wanted type is spelled as, at any depth, since encoding/json would read it in any case and let a second spelling replace the first.
// A map's keys are names a person chose, so only what they hold is looked into, and a value of the wrong kind is left for the decoder to refuse.
func unknownKey(value any, wanted reflect.Type) (string, bool) {
	for wanted.Kind() == reflect.Pointer {
		wanted = wanted.Elem()
	}
	switch value := value.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(value)) {
			var inner reflect.Type
			switch wanted.Kind() {
			case reflect.Struct:
				field, known := fieldSpelled(wanted, key)
				if !known {
					return key, true
				}
				inner = field
			case reflect.Map:
				inner = wanted.Elem()
			default:
				return "", false
			}
			if found, unknown := unknownKey(value[key], inner); unknown {
				return found, true
			}
		}
	case []map[string]any:
		for _, entry := range value {
			if found, unknown := unknownKey(entry, elementOf(wanted)); unknown {
				return found, true
			}
		}
	case []any:
		for _, entry := range value {
			if found, unknown := unknownKey(entry, elementOf(wanted)); unknown {
				return found, true
			}
		}
	}
	return "", false
}

// The type a list's entries decode into, or the type itself when it is no list, which the decoder then refuses.
func elementOf(wanted reflect.Type) reflect.Type {
	if wanted.Kind() == reflect.Slice {
		return wanted.Elem()
	}
	return wanted
}

func fieldSpelled(wanted reflect.Type, key string) (reflect.Type, bool) {
	for index := range wanted.NumField() {
		field := wanted.Field(index)
		if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name == key {
			return field.Type, true
		}
	}
	return nil, false
}
