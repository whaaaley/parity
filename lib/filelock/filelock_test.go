package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

// Each writer adds one to a count it reads, so a turn that is not kept loses some, while readers that take no turn always find a whole number.
func TestWritersTakeTurnsBesideReaders(t *testing.T) {
	folder := t.TempDir()
	path, lock := filepath.Join(folder, "count"), filepath.Join(folder, "lock")
	unlock, err := Lock(lock, os.O_CREATE|os.O_RDWR)
	if errors.Is(err, ErrNone) {
		t.Skip(err)
	}
	if err = errors.Join(err, os.WriteFile(path, []byte("0"), 0o600)); err != nil {
		t.Fatal(err)
	}
	unlock()
	read := func() (count int) {
		err := WhenFree(func() error {
			data, err := os.ReadFile(path)
			if err == nil {
				count, err = strconv.Atoi(string(data))
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
		return count
	}
	const writers = 20
	var group sync.WaitGroup
	for range writers {
		group.Go(func() {
			unlock, err := Lock(lock, os.O_CREATE|os.O_RDWR)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			next := path + ".next"
			if err := errors.Join(os.WriteFile(next, []byte(strconv.Itoa(read()+1)), 0o600), Rename(next, path)); err != nil {
				t.Error(err)
			}
		})
		group.Go(func() { read() })
	}
	group.Wait()
	if got := read(); got != writers {
		t.Errorf("%d of %d turns were kept", got, writers)
	}
}

func TestWhenFreeKeepsAnErrorOfItsOwn(t *testing.T) {
	runs, own := 0, errors.New("own")
	if err := WhenFree(func() error { runs++; return own }); err != own || runs != 1 {
		t.Errorf("ran %d times and gave %v", runs, err)
	}
}

func TestALockThatCannotBeOpenedNamesItsPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "lock")
	unlock, err := Lock(path, os.O_CREATE|os.O_RDWR)
	if errors.Is(err, ErrNone) {
		t.Skip(err)
	}
	var named *os.PathError
	if unlock != nil || !errors.As(err, &named) || named.Path != path {
		t.Errorf("gave %v", err)
	}
}
