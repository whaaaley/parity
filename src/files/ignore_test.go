package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMatchIgnoreReadsPatternsAsGitDoes(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"logs/**", "logs", false},
		{"logs/**", "logs/a", true},
		{"logs/**", "logs/a/b", true},
		{"**/gen/**", "src/gen", false},
		{"**/gen/**", "src/gen/a", true},
		{"**/gen", "gen", true},
		{"**/gen", "src/gen", true},
		{"src/**/a", "src/a", true},
		{"src/**/a", "src/b/c/a", true},
		{"src/*/a", "src/b/c/a", false},
		{"src/*", "src/a/b", false},
		{"a**/b", "ax/b", true},
		{"a**/b", "a/x/b", true},
		{"[!a].txt", "a.txt", false},
		{"[!a].txt", "b.txt", true},
		{"[^a].txt", "a.txt", false},
		{"[^a].txt", "b.txt", true},
		{"[a!]", "!", true},
		{"[[:digit:]]x", "1x", true},
		{"[[:digit:]]x", "ax", false},
		{"[![:digit:]]x", "ax", true},
		{"[[:digit", "1", false},
		{"a\\", "ab", false},
		{"[![:digit:]]x", "1x", false},
		{"[_[:upper:]]", "A", true},
		{"[_[:upper:]]", "a", false},
		{"[[:nope:]]", "n", false},
		{"[]]", "]", true},
		{"[!]]", "]", false},
		{`[\]]`, "]", true},
		{"[a-c]", "b", true},
		{"[a-]", "-", true},
		{"[-a]", "-", true},
		{"[-a]", "B", false},
		{"[a[:digit:]-z]", "-", true},
		{"[a[:digit:]-z]", "q", false},
		{"[a-c-e]", "-", true},
		{"[a-c-e]", "d", false},
		{"[[:alnum:]]", "7", true},
		{"[[:alpha:]]", "q", true},
		{"[[:lower:]]", "z", true},
		{"[[:upper:]]", "Z", true},
		{"[[:blank:]]", "\t", true},
		{"[[:cntrl:]]", "\x7f", true},
		{"[[:graph:]]", " ", false},
		{"[[:print:]]", " ", true},
		{"[[:punct:]]", "5", false},
		{"[[:space:]]", "\r", true},
		{"[[:xdigit:]]", "F", true},
		{"a[b/c]", "ac", true},
		{"a[b/c]d", "a/d", false},
		{"a?b", "a/b", false},
		{`\*`, "*", true},
		{`\*`, "a", false},
		{`\!a`, "!a", true},
		{"*.env", "a.env", true},
		{"*a*b", "xaxab", true},
		{"[a", "[a", false},
		{`a\`, "a", false},
	} {
		if got := matchIgnore(c.pattern, c.name); got != c.want {
			t.Errorf("matchIgnore(%q, %q) is %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestWalkFilesReadsGitsPatternsInIgnoreFilesAndSecrets(t *testing.T) {
	names := []string{"1.key", "a.key", "b.key", "logs/a", "logs/keep"}
	for _, c := range []struct {
		patterns []string
		want     []string
	}{
		{[]string{"logs/**", "!logs/keep"}, []string{"1.key", "a.key", "b.key", "logs/keep"}},
		{[]string{"[!a].key"}, []string{"a.key", "logs/a", "logs/keep"}},
		{[]string{"[[:digit:]].key"}, []string{"a.key", "b.key", "logs/a", "logs/keep"}},
		{[]string{"[![:digit:]].key"}, []string{"1.key", "logs/a", "logs/keep"}},
	} {
		for _, asSecrets := range []bool{false, true} {
			root := t.TempDir()
			for _, name := range names {
				writeIgnoreFixture(t, root, name, "x\n")
			}
			var secrets []string
			if asSecrets {
				secrets = c.patterns
			} else {
				var text string
				for _, pattern := range append([]string{".gitignore"}, c.patterns...) {
					text += pattern + "\n"
				}
				writeIgnoreFixture(t, root, ".gitignore", text)
			}

			got, _, err := WalkFiles(root, secrets)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%q, as secrets %v, keeps %q, want %q", c.patterns, asSecrets, got, c.want)
			}
		}
	}
}

func TestParseGitignoreTrimsOnlyUnescapedTrailingSpaces(t *testing.T) {
	for _, c := range []struct{ line, matches, misses string }{
		{"private\\ ", "private ", "private"},
		{"private\\\\ ", "private\\", "private\\ "},
		{"private\\\\  ", "private\\", "private\\ "},
	} {
		rules := parseGitignore("", []byte(c.line+"\n"))
		if !matchedByRules(rules, c.matches, false) || matchedByRules(rules, c.misses, false) {
			t.Errorf("%q should match %q and not %q, got %+v", c.line, c.matches, c.misses, rules)
		}
	}
}

func TestParseGitignoreEndsARuleAtANulByte(t *testing.T) {
	for _, c := range []struct{ text, matches, misses string }{
		{"ab\x00cd\nnext.txt", "ab", "abcd"},
		{"ab\x00cd\nnext.txt", "next.txt", "cd"},
		{"a*\x00zz", "ax", "zz"},
		{"ab\r\x00cd", "ab\r", "ab"},
		{"ab \x00cd", "ab", "ab "},
		{"ab\x00cd\r", "ab", "ab\x00cd"},
	} {
		rules := parseGitignore("", []byte(c.text+"\n"))
		if !matchedByRules(rules, c.matches, false) || matchedByRules(rules, c.misses, false) {
			t.Errorf("%q should match %q and not %q, got %+v", c.text, c.matches, c.misses, rules)
		}
	}
}

func TestWalkFilesSkipsAByteOrderMarkOnlyAtAnIgnoreFilesStart(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"first", "second", "marked", "sub/inner", "sub/shown"} {
		writeIgnoreFixture(t, root, name, "x\n")
	}
	writeIgnoreFixture(t, root, ".gitignore", "\ufeff.gitignore\nfirst\nsecond\n\ufeffmarked\n")
	writeIgnoreFixture(t, root, "sub/.gitignore", "\ufeff/inner\n")

	got, _, err := WalkFiles(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"marked", "sub/shown"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestValidIgnoreRefusesWhatNoPathCanMatch(t *testing.T) {
	for _, pattern := range []string{"[a", "[[:nope:]]", "[[:digit:]", `a\`, `[\`, "x/[!", "!a\x00b", "a\x00", `private\/ `, "#private[", `#private\/`, "/", "!", "//", "!/", "/ ", "private//", "a//b", "//a"} {
		if ValidIgnore(pattern) == nil {
			t.Errorf("%q matches nothing, so it is refused", pattern)
		}
	}
	for _, pattern := range []string{".env", "[!a].key", "[[:digit:]]", "[]]", `\[a`, "logs/**", "a]", `private\ `, "!.env", "logs/", "#notes", "   ", "a[//b]c", "a**//b"} {
		if err := ValidIgnore(pattern); err != nil {
			t.Errorf("%q is well formed, got %v", pattern, err)
		}
	}
}

func writeIgnoreFixture(t *testing.T, root, name, text string) {
	t.Helper()
	full := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
