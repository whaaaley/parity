package files

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Walks a side's files and the folders it keeps, leaving out what its .gitignore files ignore and what the config's secrets name, which are never read or printed.
func WalkFiles(root string, secrets []string) ([]string, []string, error) {
	// A walk never enters a symlink, even as its root, so a template reached through one would read as empty.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, nil, err
	}
	kept := newWalk(secrets)
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			kept.addFile(filepath.ToSlash(relative), entry.Type())
			return nil
		}
		return enterFolder(kept, filepath.ToSlash(relative), full)
	})
	if err != nil {
		return nil, nil, err
	}
	files, folders := kept.sorted()
	return files, folders, nil
}

func enterFolder(kept *walk, name, full string) error {
	_, gitErr := os.Lstat(filepath.Join(full, ".git"))
	if !kept.addFolder(name, gitErr == nil) {
		return filepath.SkipDir
	}
	if !kept.mayReadIgnore(name) {
		return nil
	}
	ignoreFile := filepath.Join(full, ".gitignore")
	info, err := os.Lstat(ignoreFile)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	// Passing over rules it cannot read would compare and print files the project hides.
	data, err := os.ReadFile(ignoreFile)
	if err != nil {
		return err
	}
	kept.addIgnore(name, data)
	return nil
}
