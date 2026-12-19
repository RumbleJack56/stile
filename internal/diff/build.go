package diff

import (
	"fmt"

	"stile/internal/core"
)

// GroupOptions sets how blocks merge into steps and steps into hunks. DefaultOptions gives 2, 8, 40.
type GroupOptions struct{ StepGap, HunkGap, MaxLines int }

// IDSource returns fresh hunk IDs. The caller owns ID generation, so Build stays deterministic.
type IDSource func() core.HunkID

// DefaultOptions returns the spec's grouping constants.
func DefaultOptions() GroupOptions {
	return GroupOptions{StepGap: 2, HunkGap: 8, MaxLines: 40}
}

// stepSpan is a step under construction: the span it covers and the blocks it merges.
type stepSpan struct {
	Old, New core.LineRange
	Parts    []Block
}

// Build groups blocks into steps and hunks. Splits happen only between steps (D8). Hunks come out in
// derivation order, with steps numbered across all of them. Fingerprints are de-duplicated with -2, -3, ...
func Build(files []FileDiff, o GroupOptions, ids IDSource) ([]core.Hunk, []core.Step) {
	var hunks []core.Hunk
	var steps []core.Step
	for _, f := range files {
		if len(f.Blocks) == 0 {
			rem, add := nonTextLines(f.Entry, f.Kind)
			hunks = append(hunks, core.Hunk{
				ID: ids(), File: f.Path, OldPath: f.OldPath, Kind: f.Kind,
				Fingerprint: Fingerprint(f.Path, rem, add), Status: core.HunkStatusProposed,
			})
			continue
		}
		for _, group := range groupSteps(mergeBlocks(f.Blocks, o.StepGap), o.HunkGap) {
			for _, chunk := range chunkGroup(group, o.MaxLines) {
				h, ss := emitHunk(f, chunk, ids())
				h.Oversized = len(chunk) == 1 && spanSize(chunk[0]) > o.MaxLines
				for _, s := range ss {
					s.Index = len(steps)
					steps = append(steps, s)
				}
				hunks = append(hunks, h)
			}
		}
	}
	dedupeFingerprints(hunks)
	return hunks, steps
}

// mergeBlocks joins blocks whose unchanged old-side gap is at most gap lines into one step.
func mergeBlocks(blocks []Block, gap int) []stepSpan {
	if len(blocks) == 0 {
		return nil
	}
	var out []stepSpan
	cur := stepSpan{Old: blocks[0].Old, New: blocks[0].New, Parts: []Block{blocks[0]}}
	for _, b := range blocks[1:] {
		if b.Old.Start-(cur.Old.Start+cur.Old.Count) <= gap {
			cur.Parts = append(cur.Parts, b)
			cur.Old.Count = b.Old.Start + b.Old.Count - cur.Old.Start
			cur.New.Count = b.New.Start + b.New.Count - cur.New.Start
		} else {
			out = append(out, cur)
			cur = stepSpan{Old: b.Old, New: b.New, Parts: []Block{b}}
		}
	}
	return append(out, cur)
}

// groupSteps joins consecutive steps whose unchanged old-side gap is at most gap lines into one group.
func groupSteps(steps []stepSpan, gap int) [][]stepSpan {
	if len(steps) == 0 {
		return nil
	}
	var groups [][]stepSpan
	cur := []stepSpan{steps[0]}
	for _, s := range steps[1:] {
		prev := cur[len(cur)-1]
		if s.Old.Start-(prev.Old.Start+prev.Old.Count) <= gap {
			cur = append(cur, s)
		} else {
			groups = append(groups, cur)
			cur = []stepSpan{s}
		}
	}
	return append(groups, cur)
}

// chunkGroup returns the group as one chunk when it fits in max changed lines. Otherwise it splits
// greedily between steps, never inside one.
func chunkGroup(group []stepSpan, limit int) [][]stepSpan {
	total := 0
	for _, s := range group {
		total += spanSize(s)
	}
	if total <= limit {
		return [][]stepSpan{group}
	}
	var chunks [][]stepSpan
	var cur []stepSpan
	curSize := 0
	for _, s := range group {
		sz := spanSize(s)
		if len(cur) > 0 && curSize+sz > limit {
			chunks = append(chunks, cur)
			cur, curSize = nil, 0
		}
		cur = append(cur, s)
		curSize += sz
	}
	return append(chunks, cur)
}

// spanSize counts the changed lines of a step: removed plus added, over all its parts.
func spanSize(s stepSpan) int {
	n := 0
	for _, p := range s.Parts {
		n += len(p.Removed) + len(p.Added)
	}
	return n
}

// emitHunk turns one chunk of steps into a hunk (without the Oversized flag) and its steps.
// The steps' Index is left for the caller, who numbers them across the whole result.
func emitHunk(f FileDiff, chunk []stepSpan, id core.HunkID) (core.Hunk, []core.Step) {
	first, last := chunk[0], chunk[len(chunk)-1]
	h := core.Hunk{
		ID: id, File: f.Path, OldPath: f.OldPath, Kind: f.Kind, Status: core.HunkStatusProposed,
		Old: core.LineRange{Start: first.Old.Start, Count: last.Old.Start + last.Old.Count - first.Old.Start},
		New: core.LineRange{Start: first.New.Start, Count: last.New.Start + last.New.Count - first.New.Start},
	}
	var removed, added []string
	steps := make([]core.Step, 0, len(chunk))
	for _, s := range chunk {
		st := core.Step{Hunk: id, File: f.Path, Old: s.Old, New: s.New}
		for _, p := range s.Parts {
			st.Parts = append(st.Parts, core.StepPart{Old: p.Old, New: p.New, Removed: p.Removed, Added: p.Added})
			st.Removed = append(st.Removed, p.Removed...)
			st.Added = append(st.Added, p.Added...)
		}
		removed = append(removed, st.Removed...)
		added = append(added, st.Added...)
		steps = append(steps, st)
	}
	h.Fingerprint = Fingerprint(f.Path, removed, added)
	return h, steps
}

// dedupeFingerprints gives later duplicates of a fingerprint the suffixes -2, -3, ... in emitted order.
func dedupeFingerprints(hunks []core.Hunk) {
	seen := map[string]int{}
	for i := range hunks {
		fp := hunks[i].Fingerprint
		n := seen[fp]
		seen[fp] = n + 1
		if n > 0 {
			hunks[i].Fingerprint = fmt.Sprintf("%s-%d", fp, n+1)
		}
	}
}
