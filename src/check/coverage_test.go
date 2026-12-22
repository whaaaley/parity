package check

import (
	"fmt"
	"testing"
	"time"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/pairs"
	"github.com/whaaaley/parity/src/testtree"
)

func TestCoverageSearchesEachSortedFileList(t *testing.T) {
	var files []string
	for i := range 30000 {
		files = append(files, fmt.Sprintf("src/file%05d.go", i))
	}
	work := Workspace{Config: config.Config{Include: []string{"**"}}, Reference: Tree{Files: files}, Project: Tree{Files: files}}
	other := work
	other.Project.Files = append(append([]string{}, files[:100]...), files[101:]...)
	start := testtree.Spent()
	coverage, err := CoverageOf([]Workspace{work, other})
	elapsed := testtree.Spent() - start
	if err != nil || coverage.Total != 29999 || coverage.Covered != 29999 {
		t.Fatalf("got %+v, %v", coverage, err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("coverage of two comparisons of 30,000 files took %v, as if each file were searched for linearly", elapsed)
	}
}

func TestCoverageTestsInstanceFoldersAsASet(t *testing.T) {
	var files []string
	var instances []pairs.Instance
	for i := range 20000 {
		folder := fmt.Sprintf("domains/f%05d", i)
		files = append(files, folder+"/a.ts", folder+"/own.ts")
		instances = append(instances, pairs.Instance{Name: fmt.Sprintf("f%05d", i), Folder: folder})
	}
	work := Workspace{
		Config:      config.Config{Include: []string{"**"}, Patterns: []config.Pattern{{Name: "p", From: "domains/notes", To: "domains/{name}"}}},
		Reference:   Tree{Files: []string{"domains/notes/a.ts"}},
		Project:     Tree{Files: files},
		Differences: Differences{Instances: map[string][]pairs.Instance{"p": instances}},
	}
	start := testtree.Spent()
	coverage, err := CoverageOf([]Workspace{work})
	elapsed := testtree.Spent() - start
	if err != nil || coverage.Covered != 20000 || len(coverage.Uncovered["instance's own"]) != 20000 {
		t.Fatalf("got %d covered and %d of the instances' own, %v", coverage.Covered, len(coverage.Uncovered["instance's own"]), err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("naming 20,000 instances' own files took %v, as if each file were tested against every instance", elapsed)
	}
}
