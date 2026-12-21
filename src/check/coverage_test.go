package check

import (
	"fmt"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/config"
)

func TestCoverageSearchesEachSortedFileList(t *testing.T) {
	var files []string
	for i := range 30000 {
		files = append(files, fmt.Sprintf("src/file%05d.go", i))
	}
	work := Workspace{Config: config.Config{Include: []string{"**"}}, Reference: Tree{Files: files}, Project: Tree{Files: files}}
	other := work
	other.Project.Files = append(append([]string{}, files[:100]...), files[101:]...)
	start := time.Now()
	coverage, err := CoverageOf([]Workspace{work, other})
	elapsed := time.Since(start)
	if err != nil || coverage.Total != 29999 || coverage.Covered != 29999 {
		t.Fatalf("got %+v, %v", coverage, err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("coverage of two comparisons of 30,000 files took %v, as if each file were searched for linearly", elapsed)
	}
}
