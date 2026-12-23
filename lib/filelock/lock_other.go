//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package filelock

func Lock(string, int) (func(), error) { return nil, ErrNone }

func held(error) bool { return false }
