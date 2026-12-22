//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package answers

// Go's standard library holds no file lock for these systems, so commands here must run one at a time.
func Lock(projectRoot string) (func(), error) {
	return func() {}, nil
}

func whenFree(act func() error) error {
	return act()
}
