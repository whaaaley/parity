package names

import (
	"strings"
)

// The forms of an instance's name a pattern's swaps can use.
type NameForms struct {
	Camel        string
	Pascal       string
	Upper        string
	Plural       string
	PluralPascal string
}

func capitalized(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}

// Reports whether a name holds an ASCII letter or digit, the only bytes a name form can be built from.
func HasLetterOrDigit(name string) bool {
	return strings.IndexFunc(name, func(r rune) bool { return r < 128 && (isUpper(byte(r)) || isLower(byte(r)) || r >= '0' && r <= '9') }) >= 0
}

// Splits a folder name at dashes, underscores and a capital after a lowercase letter, so mcpGrants and mcp-grants give the same words.
func WordsOf(folder string) []string {
	var words []string
	start := 0
	for index := 0; index <= len(folder); index++ {
		atEnd := index == len(folder)
		separator := !atEnd && (folder[index] == '-' || folder[index] == '_')
		camelBreak := !atEnd && index > 0 && isUpper(folder[index]) && isLower(folder[index-1])
		if !atEnd && !separator && !camelBreak {
			continue
		}
		if index > start {
			words = append(words, folder[start:index])
		}
		start = index
		if separator {
			start = index + 1
		}
	}
	return words
}

func FormsOf(folder string, plurals map[string]string) NameForms {
	words := WordsOf(folder)
	pascal := ""
	for _, word := range words {
		pascal += capitalized(word)
	}
	// An all-caps first word is an acronym, lowered whole, so API gives api rather than aPI.
	first := words[0][:1]
	if strings.ToUpper(words[0]) == words[0] {
		first = words[0]
	}
	camel := strings.ToLower(first) + pascal[len(first):]
	upper := strings.ToUpper(strings.Join(words, "_"))

	plural, pluralPascal := camel+"s", pascal+"s"
	if named, found := plurals[folder]; found {
		pluralForms := FormsOf(named, nil)
		plural, pluralPascal = pluralForms.Camel, pluralForms.Pascal
	}

	return NameForms{Camel: camel, Pascal: pascal, Upper: upper, Plural: plural, PluralPascal: pluralPascal}
}

// Writes an instance's forms into a text's placeholders, the plural ones first since {names} begins with {name}.
func Resolved(text string, forms NameForms) string {
	return strings.NewReplacer("{names}", forms.Plural, "{Names}", forms.PluralPascal, "{name}", forms.Camel, "{Name}", forms.Pascal, "{NAME}", forms.Upper).Replace(text)
}

func ResolvedSwaps(swaps []Swap, forms NameForms) []Swap {
	result := make([]Swap, 0, len(swaps))
	for _, swap := range swaps {
		result = append(result, Swap{From: swap.From, To: Resolved(swap.To, forms)})
	}
	return result
}

func isWordByte(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || '0' <= b && b <= '9'
}

func isUpper(b byte) bool {
	return 'A' <= b && b <= 'Z'
}

func isLower(b byte) bool {
	return 'a' <= b && b <= 'z'
}

// A name starts a word after a non-word byte, or where a capital follows a lowercase letter, as in camelCase.
func startsWord(text string, at int, name string) bool {
	if at == 0 || !isWordByte(text[at-1]) {
		return true
	}

	return isLower(text[at-1]) && isUpper(name[0])
}

// A name ends a word before a non-word byte, or before a capital that follows its own lowercase last letter.
func endsWord(text string, at int, name string) bool {
	if at == len(text) || !isWordByte(text[at]) {
		return true
	}

	return isUpper(text[at]) && isLower(name[len(name)-1])
}

// Says whether a swap of earlier, listed first, always wins where a swap of later fits, since later begins with earlier and earlier ends a word there.
func Shadows(earlier, later string) bool {
	return strings.HasPrefix(later, earlier) && endsWord(later, len(earlier), earlier)
}

func SwapNames(text string, swaps []Swap) string {
	if len(swaps) == 0 {
		return text
	}

	// Most bytes start no name, so they are passed over before any swap is tried.
	var starts [256]bool
	for _, swap := range swaps {
		starts[swap.From[0]] = true
	}

	var swapped strings.Builder
	copied := 0
	for at := 0; at < len(text); {
		if !starts[text[at]] {
			at++
			continue
		}
		next := at + 1
		for _, swap := range swaps {
			end := at + len(swap.From)
			if strings.HasPrefix(text[at:], swap.From) && startsWord(text, at, swap.From) && endsWord(text, end, swap.From) {
				if copied == 0 {
					swapped.Grow(len(text))
				}
				swapped.WriteString(text[copied:at])
				swapped.WriteString(swap.To)
				copied, next = end, end
				break
			}
		}
		at = next
	}
	if copied == 0 {
		return text
	}
	swapped.WriteString(text[copied:])
	return swapped.String()
}

type Swap struct {
	From string `json:"from"`
	To   string `json:"to"`
}
