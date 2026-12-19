package diff

import (
	"sort"

	"stile/internal/core"

	"github.com/bmatcuk/doublestar/v4"
)

// Order returns a new slice of hunks sorted by the first matching review.order glob of each hunk's file.
// Unmatched files sort last. The sort is stable, so derivation order holds within a rank.
func Order(hunks []core.Hunk, globs []string) []core.Hunk {
	ranks := make([]int, len(hunks))
	idx := make([]int, len(hunks))
	for i, h := range hunks {
		ranks[i] = rank(h.File, globs)
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return ranks[idx[a]] < ranks[idx[b]] })
	out := make([]core.Hunk, len(hunks))
	for i, j := range idx {
		out[i] = hunks[j]
	}
	return out
}

// rank is the index of the first glob matching file, or len(globs) when none match.
// A malformed glob never matches here; config rejects it earlier.
func rank(file string, globs []string) int {
	for i, g := range globs {
		if ok, err := doublestar.Match(g, file); err == nil && ok {
			return i
		}
	}
	return len(globs)
}
