package files

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// One line of a .gitignore, applying below the folder that holds it.
type ignoreRule struct {
	Folder   string
	Pattern  string
	Negated  bool
	Anchored bool
	DirOnly  bool
}

func parseGitignore(folder string, data []byte) []ignoreRule {
	var rules []ignoreRule
	for _, raw := range strings.Split(string(data), "\n") {
		if rule, ok := parseIgnoreLine(folder, raw); ok {
			rules = append(rules, rule)
		}
	}

	return rules
}

// Reads one .gitignore line as a rule, or says it is blank or a comment.
func parseIgnoreLine(folder, raw string) (ignoreRule, bool) {
	// Trailing spaces are dropped unless the last is escaped by a backslash that is not itself escaped, as git reads them.
	// A rule ends at a NUL byte, after the line loses its carriage return and before its trailing spaces go, as git reads it.
	line, _, _ := strings.Cut(strings.TrimSuffix(raw, "\r"), "\x00")
	for strings.HasSuffix(line, " ") {
		body := line[:len(line)-1]
		if (len(body)-len(strings.TrimRight(body, "\\")))%2 == 1 {
			break
		}
		line = body
	}
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}

	rule := ignoreRule{Folder: folder}
	if strings.HasPrefix(line, "!") {
		rule.Negated = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.DirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	// A leading slash, or one in the middle, anchors the pattern to its folder, as git reads it.
	if strings.Contains(line, "/") {
		rule.Anchored = true
		line = strings.TrimPrefix(line, "/")
	}
	rule.Pattern = line
	return rule, true
}

// Says whether a path itself, apart from its folders, is left out by the last rule that matches it.
func matchedByRules(rules []ignoreRule, name string, isDir bool) bool {
	excluded := false
	for _, rule := range rules {
		relative := name
		if rule.Folder != "" {
			if !strings.HasPrefix(name, rule.Folder+"/") {
				continue
			}
			relative = strings.TrimPrefix(name, rule.Folder+"/")
		}
		if rule.DirOnly && !isDir {
			continue
		}

		target := relative
		if !rule.Anchored {
			target = path.Base(relative)
		}
		if matchIgnore(rule.Pattern, target) {
			excluded = !rule.Negated
		}
	}

	return excluded
}

// Names a folder that is another repository's, git's own or one holding its own .git, which the project's files never include.
func otherRepository(name string, holdsGit bool) bool {
	return path.Base(name) == ".git" || holdsGit
}

// Says what keeps a name from being printed on one line and kept in an answers file, or nothing.
func NameFault(name string) string {
	if !utf8.ValidString(name) {
		return "text that is not UTF-8"
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "a control character"
	}
	return ""
}

// Walks a side's files and the folders it keeps, leaving out what its .gitignore files ignore and what the config's secrets name, which are never read or printed.
func WalkFiles(root string, secrets []string) ([]string, []string, error) {
	// A walk never enters a symlink, even as its root, so a template reached through one would read as empty.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	secretRules := parseGitignore("", []byte(strings.Join(secrets, "\n")))
	var files, folders []string
	// The walk enters only folders it keeps, and a rule applies only below its own folder, so each entry is matched by its own path and never again by its folders'.
	var rules []ignoreRule
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)

		if entry.IsDir() {
			if name == "." {
				name = ""
			}
			if name != "" {
				_, gitErr := os.Lstat(filepath.Join(full, ".git"))
				if otherRepository(name, gitErr == nil) || matchedByRules(secretRules, name, true) || matchedByRules(rules, name, true) {
					return filepath.SkipDir
				}
				folders = append(folders, name)
			}
			// A .gitignore the secrets name, or one that is a symlink, is never read, since parity never reads a secret or follows a symlink out of the tree.
			ignoreFile := filepath.Join(full, ".gitignore")
			ignoreName := path.Join(name, ".gitignore")
			if matchedByRules(secretRules, ignoreName, false) {
				return nil
			}
			info, statErr := os.Lstat(ignoreFile)
			if statErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			// Passing over rules it cannot read would compare and print files the project hides.
			data, readErr := os.ReadFile(ignoreFile)
			if readErr != nil {
				return readErr
			}
			// Git skips a UTF-8 byte order mark at the start of the file, and only there.
			data = bytes.TrimPrefix(data, []byte("\ufeff"))
			rules = append(rules, parseGitignore(name, data)...)
			return nil
		}

		// Git keeps no pipe, socket or device, and reading one could wait forever.
		if kind := entry.Type(); !kind.IsRegular() && kind&fs.ModeSymlink == 0 {
			return nil
		}

		// A submodule's .git is a file pointing at its repository, git's own as much as a .git folder.
		if path.Base(name) == ".git" || matchedByRules(secretRules, name, false) || matchedByRules(rules, name, false) {
			return nil
		}
		files = append(files, name)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	sort.Strings(files)
	sort.Strings(folders)
	return files, folders, nil
}

// What parity compares of a file: its content, and whether its owner may run it.
type Entry struct {
	Data       string
	Executable bool
	Symlink    bool
}

// Reads a file, or a symlink as the path it points to, never following it.
func ReadEntry(name string) (Entry, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return Entry{}, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(name)
		if err != nil {
			return Entry{}, err
		}
		// Windows gives a target with backslashes, and a relative one then reads as it does elsewhere.
		return Entry{Data: "link:" + filepath.ToSlash(target), Symlink: true}, nil
	}

	data, err := readSized(name, info.Size())
	if err != nil {
		return Entry{}, err
	}
	// Git reads the owner's bit alone, so a difference in the others never shows. Nothing else holds the buffer read, or writes to it again, so it becomes the string without a copy.
	return Entry{Data: unsafe.String(unsafe.SliceData(data), len(data)), Executable: info.Mode()&0o100 != 0}, nil
}

// Reads a file into a buffer of the size it was listed at, so its content holds no spare room; one that changed size since is read to its end all the same, into a buffer of the size it turned out to be.
func readSized(name string, size int64) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data := make([]byte, size)
	read, err := io.ReadFull(file, data)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return bytes.Clone(data[:read]), nil
	}
	if err != nil {
		return nil, err
	}
	var probe [1]byte
	if count, err := file.Read(probe[:]); err != nil && err != io.EOF {
		return nil, err
	} else if count == 0 {
		return data, nil
	}
	rest, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	return slices.Concat(data, probe[:], rest), nil
}

func IsBinary(content string) bool {
	return strings.IndexByte(content, 0) >= 0
}

// Matches one path segment, comparing a pattern with no special character directly, as path.Match would.
func matchSegment(pattern, segment string) bool {
	if !strings.ContainsAny(pattern, `*?[\`) {
		return pattern == segment
	}
	matched, err := path.Match(pattern, segment)
	return err == nil && matched
}

// Matches a glob against a path, ** standing for any number of segments, walking both in place rather than splitting them.
func Matches(pattern, name string) bool {
	for {
		segment, patternRest, patternMore := strings.Cut(pattern, "/")
		if segment == "**" {
			if !patternMore {
				return true
			}
			for {
				if Matches(patternRest, name) {
					return true
				}
				_, rest, more := strings.Cut(name, "/")
				if !more {
					return onlyDoubleStars(patternRest)
				}
				name = rest
			}
		}

		first, nameRest, nameMore := strings.Cut(name, "/")
		if !matchSegment(segment, first) {
			return false
		}
		if !nameMore {
			return !patternMore || onlyDoubleStars(patternRest)
		}
		if !patternMore {
			return false
		}
		pattern, name = patternRest, nameRest
	}
}

// Reports whether a pattern matches no segments at all, as only ** can.
func onlyDoubleStars(pattern string) bool {
	for more := true; more; {
		var segment string
		segment, pattern, more = strings.Cut(pattern, "/")
		if segment != "**" {
			return false
		}
	}
	return true
}

// Says whether a path typed on the command line or kept as an answer's key stands for every path it matches.
// Brackets alone do not make one, since web projects name route files such as [id].ts.
func IsGlob(key string) bool {
	return strings.ContainsAny(key, "*?")
}

func MatchesAny(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if Matches(pattern, name) {
			return true
		}
	}
	return false
}
