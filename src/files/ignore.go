package files

import (
	"fmt"
	"strings"
)

// The POSIX classes a bracket in an ignore pattern can name, over ASCII bytes as git tests them.
var posixClasses = map[string]func(byte) bool{
	"alnum":  func(b byte) bool { return isLetter(b) || isDigit(b) },
	"alpha":  isLetter,
	"blank":  func(b byte) bool { return b == ' ' || b == '\t' },
	"cntrl":  func(b byte) bool { return b < ' ' || b == 0x7f },
	"digit":  isDigit,
	"graph":  isGraph,
	"lower":  func(b byte) bool { return 'a' <= b && b <= 'z' },
	"print":  func(b byte) bool { return b == ' ' || isGraph(b) },
	"punct":  func(b byte) bool { return isGraph(b) && !isLetter(b) && !isDigit(b) },
	"space":  func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' },
	"upper":  func(b byte) bool { return 'A' <= b && b <= 'Z' },
	"xdigit": func(b byte) bool { return isDigit(b) || 'a' <= b && b <= 'f' || 'A' <= b && b <= 'F' },
}

func isLetter(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

func isGraph(b byte) bool {
	return ' ' < b && b < 0x7f
}

// Tests a byte against a bracket, given the pattern after its [, and returns the pattern after its closing ].
// A bracket that never closes, or names no known class, is malformed.
func matchBracket(pattern string, b byte) (matched bool, rest string, wellFormed bool) {
	negated := pattern != "" && (pattern[0] == '!' || pattern[0] == '^')
	if negated {
		pattern = pattern[1:]
	}

	// A ] standing first is a member, and a - between two members is a range.
	var low byte
	for first := true; ; first = false {
		if pattern == "" {
			return false, "", false
		}
		member := pattern[0]
		if member == ']' && !first {
			return matched != negated, pattern[1:], true
		}

		if member == '[' && strings.HasPrefix(pattern, "[:") {
			if name, after, closed := strings.Cut(pattern[2:], "]"); !closed {
				return false, "", false
			} else if class, isClass := strings.CutSuffix(name, ":"); isClass {
				test, known := posixClasses[class]
				if !known {
					return false, "", false
				}
				matched = matched || test(b)
				pattern, low = after, 0
				continue
			}
		}

		isRange := member == '-' && low != 0 && len(pattern) > 1 && pattern[1] != ']'
		if isRange {
			pattern = pattern[1:]
			member = pattern[0]
		}
		if member == '\\' {
			pattern = pattern[1:]
			if pattern == "" {
				return false, "", false
			}
			member = pattern[0]
		}
		pattern = pattern[1:]

		if isRange {
			matched = matched || low <= b && b <= member
			low = 0
			continue
		}
		matched = matched || b == member
		low = member
	}
}

// How a walk over an ignore pattern ended. The last two say which earlier * need not try again.
type ignoreResult int

const (
	ignoreMatch ignoreResult = iota
	ignoreMismatch
	// The path ran out, so no * can help by taking more of it.
	ignoreAbort
	// A * reached a slash, so only a ** can help.
	ignoreAbortToFolders
)

// Matches an ignore pattern against a path as git does, byte by byte, so ? stands for one byte and only ** crosses a slash.
// A leading or middle ** stands for any number of folders, and a trailing one for everything inside, never the folder itself.
func matchIgnore(pattern, name string) bool {
	literal := strings.IndexAny(pattern, `*?[\`)
	if literal < 0 {
		return pattern == name
	}

	// Git compares the text before the first special character on its own, so the ** in a**/b starts a segment too.
	if !strings.HasPrefix(name, pattern[:literal]) {
		return false
	}
	return walkIgnore(pattern[literal:], name[literal:]) == ignoreMatch
}

func walkIgnore(pattern, name string) ignoreResult {
	segmentStart := true
	for pattern != "" {
		if pattern[0] == '*' {
			rest := strings.TrimLeft(pattern, "*")
			folders := segmentStart && len(pattern)-len(rest) > 1 && (rest == "" || rest[0] == '/' || strings.HasPrefix(rest, `\/`))
			return walkStar(rest, name, folders)
		}
		if name == "" {
			return ignoreAbort
		}

		matched, rest := false, pattern[1:]
		switch pattern[0] {
		case '?':
			matched = name[0] != '/'
		case '[':
			inBracket, after, wellFormed := matchBracket(rest, name[0])
			if !wellFormed {
				return ignoreAbort
			}
			matched, rest = inBracket && name[0] != '/', after
		case '\\':
			if rest == "" {
				return ignoreAbort
			}
			matched, rest = rest[0] == name[0], rest[1:]
		default:
			matched = pattern[0] == name[0]
		}
		if !matched {
			return ignoreMismatch
		}
		segmentStart = name[0] == '/'
		pattern, name = rest, name[1:]
	}

	if name != "" {
		return ignoreMismatch
	}
	return ignoreMatch
}

// Matches what follows a run of *, which takes any of the name up to a slash, or any folders when it is a ** segment.
func walkStar(rest, name string, folders bool) ignoreResult {
	if rest == "" {
		if !folders && strings.Contains(name, "/") {
			return ignoreAbortToFolders
		}
		return ignoreMatch
	}
	if folders && rest[0] == '/' && walkIgnore(rest[1:], name) == ignoreMatch {
		return ignoreMatch
	}

	for ; name != ""; name = name[1:] {
		result := walkIgnore(rest, name)
		if result == ignoreMatch || result == ignoreAbort || result == ignoreAbortToFolders && !folders {
			return result
		}
		if !folders && name[0] == '/' {
			return ignoreAbortToFolders
		}
	}
	return ignoreAbort
}

// Refuses an ignore line no path could match: one holding a NUL byte, or one whose pattern, read as a .gitignore line, is empty, holds an empty name with no wildcard, has a bracket that never closes or ends in a lone backslash.
func ValidIgnore(line string) error {
	if strings.ContainsRune(line, 0) {
		return fmt.Errorf("the ignore pattern %q holds a NUL byte, which git reads as its end", line)
	}
	rule, ok := parseIgnoreLine("", line)
	if !ok {
		rule.Pattern = strings.TrimSuffix(strings.TrimPrefix(line, "!"), "/")
	}
	// No path has an empty folder name, and only a wildcard can match across one.
	if ok && (rule.Pattern == "" || !strings.ContainsAny(rule.Pattern, `*?[\`) && (strings.HasPrefix(rule.Pattern, "/") || strings.HasSuffix(rule.Pattern, "/") || strings.Contains(rule.Pattern, "//"))) {
		return fmt.Errorf("the ignore pattern %q names no file, since no file or folder name is empty", line)
	}
	for rest := rule.Pattern; rest != ""; {
		switch rest[0] {
		case '\\':
			if len(rest) == 1 {
				return fmt.Errorf("the ignore pattern %q ends in a lone backslash", line)
			}
			rest = rest[2:]
		case '[':
			_, after, wellFormed := matchBracket(rest[1:], 0)
			if !wellFormed {
				return fmt.Errorf("the ignore pattern %q holds a malformed bracket", line)
			}
			rest = after
		default:
			rest = rest[1:]
		}
	}
	return nil
}
