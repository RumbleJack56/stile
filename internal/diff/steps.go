package diff

import "stile/internal/core"

// ApplySteps returns base with the first n steps applied. n is clamped to [0, len(steps)].
func ApplySteps(base []string, steps []core.Step, n int) []string {
	out, _ := ApplyStepsMarked(base, steps, n)
	return out
}

// ApplyStepsMarked is ApplySteps that also returns the output range of the last applied step's
// added lines (Start 1-based; Count 0 for a pure deletion, placed where the deleted lines were).
func ApplyStepsMarked(base []string, steps []core.Step, n int) ([]string, core.LineRange) {
	n = min(max(n, 0), len(steps))
	out := make([]string, 0, len(base))
	cursor := 0
	var hl core.LineRange
	for k, s := range steps[:n] {
		last := k == n-1
		addFirst, addEnd := -1, -1
		for pi, p := range s.Parts {
			start := p.Old.Start - 1
			out = append(out, base[cursor:start]...)
			if last && pi == 0 {
				hl = core.LineRange{Start: len(out) + 1}
			}
			if len(p.Added) > 0 {
				if addFirst < 0 {
					addFirst = len(out)
				}
				out = append(out, p.Added...)
				addEnd = len(out)
			}
			cursor = start + p.Old.Count
		}
		if last && addFirst >= 0 {
			hl = core.LineRange{Start: addFirst + 1, Count: addEnd - addFirst}
		}
	}
	out = append(out, base[cursor:]...)
	return out, hl
}
