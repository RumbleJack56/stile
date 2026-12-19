package core

// HasCommit reports whether s has a commit currently on the shadow branch.
func HasCommit(s Subtask) bool {
	switch s.Status {
	case SubtaskStatusReadyForReview, SubtaskStatusInReview, SubtaskStatusChangesRequested, SubtaskStatusApproved:
		return true
	case SubtaskStatusDesigning:
		return s.Revision > 0
	default:
		return false
	}
}

// IsBlocking reports whether thread t blocks approval of its subtask.
func IsBlocking(t Thread) bool {
	if t.Scope != ScopeHunk && t.Scope != ScopeSubtask {
		return false
	}
	if t.Outdated {
		return false
	}
	switch t.Status {
	case ThreadStatusOpen, ThreadStatusReopened, ThreadStatusNeedsInput, ThreadStatusWontDo:
	default:
		return false
	}
	if len(t.Items) > 0 && t.Items[0].Tag != nil && *t.Items[0].Tag == TagNit {
		return false
	}
	return true
}

type hunkPairKey struct {
	file        string
	fingerprint string
}

// CarryHunks returns a copy of next with annotations, waivers, and review status carried
// from matching hunks in prev (paired by (File, Fingerprint) in list order).
func CarryHunks(prev, next []Hunk) []Hunk {
	out := make([]Hunk, len(next))
	copy(out, next)

	buckets := make(map[hunkPairKey][]Hunk, len(prev))
	for _, h := range prev {
		k := hunkPairKey{file: h.File, fingerprint: h.Fingerprint}
		buckets[k] = append(buckets[k], h)
	}
	used := make(map[hunkPairKey]int, len(buckets))
	for i := range out {
		k := hunkPairKey{file: out[i].File, fingerprint: out[i].Fingerprint}
		idx := used[k]
		list := buckets[k]
		if idx < len(list) {
			p := list[idx]
			used[k] = idx + 1
			out[i].Why = p.Why
			out[i].AltRejected = p.AltRejected
			out[i].BreaksIf = p.BreaksIf
			out[i].WaivedReason = p.WaivedReason
			if p.Status == HunkStatusApproved || p.Status == HunkStatusChangesRequested {
				out[i].Status = p.Status
			} else {
				out[i].Status = HunkStatusProposed
			}
		}
	}
	return out
}

// ReviewOutcome computes the new stored status of subtask st after review rv.
func ReviewOutcome(rv Review, st SubtaskID, cur SubtaskStatus, hunks []Hunk) SubtaskStatus {
	switch cur {
	case SubtaskStatusPlanned, SubtaskStatusDesigning, SubtaskStatusApplied, SubtaskStatusDropped:
		return cur
	}
	if rv.Verdict == VerdictApprove {
		return SubtaskStatusApproved
	}

	hunkSet := make(map[HunkID]bool, len(hunks))
	for _, h := range hunks {
		hunkSet[h.ID] = true
	}

	hasReqChanges := false
	for _, d := range rv.Decisions {
		if d.Verdict == HunkVerdictRequestChanges && hunkSet[d.Hunk] {
			hasReqChanges = true
			break
		}
	}
	if hasReqChanges {
		return SubtaskStatusChangesRequested
	}

	if rv.Verdict == VerdictComment {
		if cur == SubtaskStatusReadyForReview {
			return SubtaskStatusInReview
		}
		return cur
	}

	// VerdictRequestChanges:
	hasFeedback := false
	for _, it := range rv.Items {
		target := it.Subtask
		if it.Anchor != nil && it.Anchor.Subtask != "" {
			target = it.Anchor.Subtask
		}
		if target != st {
			continue
		}
		if it.Scope == ScopeFuture {
			continue
		}
		if it.Tag != nil && *it.Tag == TagNit {
			continue
		}
		if it.Kind == ItemKindComment || (it.Kind == ItemKindSuggestion && it.Reason != "") {
			hasFeedback = true
			break
		}
	}

	noActionableFeedbackAnywhere := len(rv.Decisions) == 0
	if noActionableFeedbackAnywhere {
		for _, it := range rv.Items {
			if it.Scope != ScopeFuture && (it.Tag == nil || *it.Tag != TagNit) &&
				(it.Kind == ItemKindComment || (it.Kind == ItemKindSuggestion && it.Reason != "")) {
				noActionableFeedbackAnywhere = false
				break
			}
		}
	}

	if hasFeedback || noActionableFeedbackAnywhere {
		return SubtaskStatusChangesRequested
	}

	if len(hunks) > 0 {
		decided := make(map[HunkID]HunkVerdict, len(rv.Decisions))
		for _, d := range rv.Decisions {
			decided[d.Hunk] = d.Verdict
		}
		allApproved := true
		for _, h := range hunks {
			v, ok := decided[h.ID]
			if ok {
				if v != HunkVerdictApprove {
					allApproved = false
					break
				}
			} else if h.Status != HunkStatusApproved {
				allApproved = false
				break
			}
		}
		if allApproved {
			return SubtaskStatusApproved
		}
	}

	if cur == SubtaskStatusReadyForReview {
		return SubtaskStatusInReview
	}
	return cur
}
