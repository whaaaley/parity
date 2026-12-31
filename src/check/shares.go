package check

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/whaaaley/parity/src/config"
	"github.com/whaaaley/parity/src/diff"
)

// How much each literal pair shares, held against the least its comparison asks for.
type shares struct {
	least   *int
	own     map[string]config.Limit
	percent map[string]int
	drifted []Drifted
}

func newShares(comparisonConfig config.Config) *shares {
	own := map[string]config.Limit{}
	for _, limit := range comparisonConfig.Limits {
		own[limit.Path] = limit
	}
	return &shares{least: comparisonConfig.LeastShared, own: own, percent: map[string]int{}}
}

func (s *shares) add(path, project string, hunks []diff.Hunk) {
	share := diff.Share{Percent: 100}
	if len(hunks) > 0 {
		share = diff.ShareOf(diff.LinesOf(project), hunks)
	}
	s.percent[path] = share.Percent

	drifted := Drifted{Path: path, Share: share.Percent}
	limit, own := s.own[path]
	switch {
	case own:
		drifted.Least, drifted.Why = *limit.LeastShared, limit.Why
	case s.least != nil:
		drifted.Least = *s.least
	}
	// One changed line is most of a very short file, so it alone never fails one.
	if share.Percent < drifted.Least && share.Changed > 1 {
		s.drifted = append(s.drifted, drifted)
	}
}

// Refuses a limit for a file no literal pair holds, since it would limit nothing without a word.
func (s *shares) measured() (map[string]int, []Drifted, error) {
	for _, path := range slices.Sorted(maps.Keys(s.own)) {
		if _, compared := s.percent[path]; !compared {
			return nil, nil, fmt.Errorf("the limits entry %s names no file that is compared line by line on both sides", path)
		}
	}
	slices.SortFunc(s.drifted, func(a, b Drifted) int { return cmp.Compare(a.Path, b.Path) })
	return s.percent, s.drifted, nil
}
