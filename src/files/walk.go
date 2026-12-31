package files

import (
	"bytes"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// What a walk has kept so far, and the rules by which it leaves things out.
// It enters only folders it keeps, and a rule applies only below its own folder, so each entry is matched by its own path and never again by its folders'.
type walk struct {
	secrets, rules []ignoreRule
	files, folders []string
}

func newWalk(secrets []string) *walk {
	return &walk{secrets: parseGitignore("", []byte(strings.Join(secrets, "\n")))}
}

// Keeps a folder, or says that the walk passes over it. The root, named ., is always entered and never listed.
func (w *walk) addFolder(name string, holdsGit bool) bool {
	if name == "." {
		return true
	}
	if otherRepository(name, holdsGit) || matchedByRules(w.secrets, name, true) || matchedByRules(w.rules, name, true) {
		return false
	}
	w.folders = append(w.folders, name)
	return true
}

// Says whether a folder's .gitignore may be read, since parity never reads one the secrets name.
func (w *walk) mayReadIgnore(folder string) bool {
	return !matchedByRules(w.secrets, path.Join(folder, ".gitignore"), false)
}

func (w *walk) addIgnore(folder string, data []byte) {
	if folder == "." {
		folder = ""
	}
	// Git skips a UTF-8 byte order mark at the start of the file, and only there.
	w.rules = append(w.rules, parseGitignore(folder, bytes.TrimPrefix(data, []byte("\ufeff")))...)
}

func (w *walk) addFile(name string, kind fs.FileMode) {
	// Git keeps no pipe, socket or device, and reading one could wait forever.
	if !kind.IsRegular() && kind&fs.ModeSymlink == 0 {
		return
	}
	// A submodule's .git is a file pointing at its repository, git's own as much as a .git folder.
	if path.Base(name) == ".git" || matchedByRules(w.secrets, name, false) || matchedByRules(w.rules, name, false) {
		return
	}
	w.files = append(w.files, name)
}

func (w *walk) sorted() (files, folders []string) {
	sort.Strings(w.files)
	sort.Strings(w.folders)
	return w.files, w.folders
}
