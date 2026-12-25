package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// opath is O_PATH, which opens a file but lets nothing be done with it, as a file system without locks refuses one.
const opath = 0x200000

func TestALockTheSystemRefusesNamesItsPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock, err := Lock(path, opath)
	var named *os.PathError
	if unlock != nil || !errors.Is(err, syscall.EBADF) || !errors.As(err, &named) || named.Path != path {
		t.Errorf("gave %v", err)
	}
}
