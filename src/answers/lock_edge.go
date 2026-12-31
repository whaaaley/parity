package answers

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/whaaaley/parity/lib/filelock"
	"github.com/whaaaley/parity/src/config"
)

// Waits for this process's turn to change the project's answers, and returns what ends it.
// The lock is on the parity folder itself, one for every comparison's answers, so it adds no file.
// Windows locks no folder, so there it is on a file in the temporary folder, named after the parity folder.
// Where the system has no file lock, commands must run one at a time.
func Lock(projectRoot string) (func(), error) {
	path := filepath.Join(projectRoot, config.Folder)
	if runtime.GOOS == "windows" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
			absolute = resolved
		}
		path = filepath.Join(os.TempDir(), fmt.Sprintf("parity-%x.lock", sha256.Sum256([]byte(strings.ToLower(absolute)))))
	}
	unlock, err := filelock.Lock(path, os.O_RDONLY)
	if errors.Is(err, filelock.ErrNone) {
		return func() {}, nil
	}
	return unlock, err
}
