package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/testtree"
)

func BenchmarkWorkspace(b *testing.B) {
	for _, count := range []int{10, 100} {
		b.Run(fmt.Sprintf("%d-files", count), func(b *testing.B) {
			reference, project := make(map[string]string, count), make(map[string]string, count)
			for i := range count {
				path := fmt.Sprintf("src/file%03d.go", i)
				header := "package example\n\n"
				if i%5 == 0 {
					header = "package blueprint\n\n"
				}
				var body strings.Builder
				for n := range 40 {
					fmt.Fprintf(&body, "func item%d() int { return %d }\n", n, n)
				}
				reference[path] = header + body.String()
				project[path] = reference[path]
				if i%5 == 0 {
					project[path] = strings.ReplaceAll(project[path], "blueprint", "starkeep")
					project[path] = strings.Replace(project[path], "return 20", "return 99", 1)
				}
			}
			root := testtree.Projects(b, reference, project)

			for b.Loop() {
				configs, err := config.LoadConfigs(root)
				if err != nil {
					b.Fatal(err)
				}
				work, err := LoadWorkspace(root, "blueprint", configs["blueprint"], "")
				if err != nil {
					b.Fatal(err)
				}
				Check(work.Differences, work.Answers)
				if _, err := CoverageOf([]Workspace{work}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
