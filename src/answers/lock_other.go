//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package answers

import "os"

// Go's standard library holds no file lock for these systems, so commands here must run one at a time.
func Lock(projectRoot string) (func(), error) {
	return func() {}, nil
}

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}
