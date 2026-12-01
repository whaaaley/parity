package parity

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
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
		// Trailing spaces are dropped unless the last is escaped with a backslash, as git reads them.
		line := strings.TrimSuffix(raw, "\r")
		for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "\\ ") {
			line = strings.TrimSuffix(line, " ")
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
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
		rules = append(rules, rule)
	}

	return rules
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
		if matches(rule.Pattern, target) {
			excluded = !rule.Negated
		}
	}

	return excluded
}

func ignored(rules []ignoreRule, name string, isDir bool) bool {
	// A file under an excluded folder stays excluded, since git never re-includes below an ignored folder.
	segments := strings.Split(name, "/")
	for index := 1; index < len(segments); index++ {
		if matchedByRules(rules, strings.Join(segments[:index], "/"), true) {
			return true
		}
	}

	return matchedByRules(rules, name, isDir)
}

// Names a folder that is another repository's, git's own or one holding its own .git, which the project's files never include.
func otherRepository(name string, holdsGit bool) bool {
	return path.Base(name) == ".git" || holdsGit
}

// Walks a side's files and the folders it keeps, leaving out what its .gitignore files ignore and what the config's secrets name, which are never read or printed.
func walkFiles(root string, secrets []string) ([]string, []string, error) {
	secretRules := parseGitignore("", []byte(strings.Join(secrets, "\n")))
	var files, folders []string
	var rules []ignoreRule
	err := filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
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
				if otherRepository(name, gitErr == nil) || ignored(secretRules, name, true) || ignored(rules, name, true) {
					return filepath.SkipDir
				}
				folders = append(folders, name)
			}
			// A .gitignore the secrets name, or one that is a symlink, is never read, since parity never reads a secret or follows a symlink out of the tree.
			ignoreFile := filepath.Join(full, ".gitignore")
			ignoreName := path.Join(name, ".gitignore")
			if ignored(secretRules, ignoreName, false) {
				return nil
			}
			info, statErr := os.Lstat(ignoreFile)
			if statErr != nil || info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			data, readErr := os.ReadFile(ignoreFile)
			if readErr == nil {
				rules = append(rules, parseGitignore(name, data)...)
			}
			return nil
		}

		// A submodule's .git is a file pointing at its repository, git's own as much as a .git folder.
		if path.Base(name) == ".git" || ignored(secretRules, name, false) || ignored(rules, name, false) {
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

func readEntry(name string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(name)
		if err != nil {
			return nil, err
		}
		return []byte("link:" + target), nil
	}

	return os.ReadFile(name)
}

func isBinary(content []byte) bool {
	return bytes.IndexByte(content, 0) >= 0
}

func matchSegments(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}

	if pattern[0] == "**" {
		for skipped := 0; skipped <= len(name); skipped++ {
			if matchSegments(pattern[1:], name[skipped:]) {
				return true
			}
		}
		return false
	}

	if len(name) == 0 {
		return false
	}
	matched, err := path.Match(pattern[0], name[0])
	return err == nil && matched && matchSegments(pattern[1:], name[1:])
}

func matches(pattern, name string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchesAny(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if matches(pattern, name) {
			return true
		}
	}
	return false
}
