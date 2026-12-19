package core

import (
	"encoding/json"
	"testing"
	"time"
)

var allTransitions = []Transition{
	TxBegin, TxBeginRevision, TxReady, TxFirstReviewed, TxApprove, TxRequestChanges,
	TxCommentOnly, TxHumanRevision, TxRestacked, TxApplied, TxDrop, TxHardDelete,
}

func TestNextTable(t *testing.T) {
	type row struct {
		name string
		from SubtaskStatus
		tx   Transition
		to   SubtaskStatus
		ok   bool
	}
	rows := []row{
		{"planned/TxBegin", SubtaskStatusPlanned, TxBegin, SubtaskStatusDesigning, true},
		{"designing/TxBegin", SubtaskStatusDesigning, TxBegin, SubtaskStatusDesigning, true},
		{"designing/TxBeginRevision", SubtaskStatusDesigning, TxBeginRevision, SubtaskStatusDesigning, true},
		{"designing/TxHumanRevision", SubtaskStatusDesigning, TxHumanRevision, SubtaskStatusInReview, true},
		{"planned/TxHardDelete", SubtaskStatusPlanned, TxHardDelete, "", true},
		{"designing/TxReady", SubtaskStatusDesigning, TxReady, SubtaskStatusReadyForReview, true},
		{"ready_for_review/TxFirstReviewed", SubtaskStatusReadyForReview, TxFirstReviewed, SubtaskStatusInReview, true},
		{"ready_for_review/TxApprove", SubtaskStatusReadyForReview, TxApprove, SubtaskStatusApproved, true},
		{"in_review/TxApprove", SubtaskStatusInReview, TxApprove, SubtaskStatusApproved, true},
		{"changes_requested/TxApprove", SubtaskStatusChangesRequested, TxApprove, SubtaskStatusApproved, true},
		{"approved/TxApprove", SubtaskStatusApproved, TxApprove, SubtaskStatusApproved, true},
		{"ready_for_review/TxRequestChanges", SubtaskStatusReadyForReview, TxRequestChanges, SubtaskStatusChangesRequested, true},
		{"in_review/TxRequestChanges", SubtaskStatusInReview, TxRequestChanges, SubtaskStatusChangesRequested, true},
		{"changes_requested/TxRequestChanges", SubtaskStatusChangesRequested, TxRequestChanges, SubtaskStatusChangesRequested, true},
		{"approved/TxRequestChanges", SubtaskStatusApproved, TxRequestChanges, SubtaskStatusChangesRequested, true},
		{"ready_for_review/TxCommentOnly", SubtaskStatusReadyForReview, TxCommentOnly, SubtaskStatusInReview, true},
		{"in_review/TxCommentOnly", SubtaskStatusInReview, TxCommentOnly, SubtaskStatusInReview, true},
		{"changes_requested/TxCommentOnly", SubtaskStatusChangesRequested, TxCommentOnly, SubtaskStatusInReview, true},
		{"approved/TxCommentOnly", SubtaskStatusApproved, TxCommentOnly, SubtaskStatusInReview, true},
		{"changes_requested/TxBeginRevision", SubtaskStatusChangesRequested, TxBeginRevision, SubtaskStatusDesigning, true},
		{"ready_for_review/TxBeginRevision", SubtaskStatusReadyForReview, TxBeginRevision, SubtaskStatusDesigning, true},
		{"in_review/TxBeginRevision", SubtaskStatusInReview, TxBeginRevision, SubtaskStatusDesigning, true},
		{"approved/TxBeginRevision", SubtaskStatusApproved, TxBeginRevision, SubtaskStatusDesigning, true},
		{"ready_for_review/TxHumanRevision", SubtaskStatusReadyForReview, TxHumanRevision, SubtaskStatusInReview, true},
		{"in_review/TxHumanRevision", SubtaskStatusInReview, TxHumanRevision, SubtaskStatusInReview, true},
		{"changes_requested/TxHumanRevision", SubtaskStatusChangesRequested, TxHumanRevision, SubtaskStatusInReview, true},
		{"approved/TxHumanRevision", SubtaskStatusApproved, TxHumanRevision, SubtaskStatusInReview, true},
		{"approved/TxRestacked", SubtaskStatusApproved, TxRestacked, SubtaskStatusReadyForReview, true},
		{"approved/TxApplied", SubtaskStatusApproved, TxApplied, SubtaskStatusApplied, true},
		{"planned/TxDrop", SubtaskStatusPlanned, TxDrop, SubtaskStatusDropped, true},
		{"designing/TxDrop", SubtaskStatusDesigning, TxDrop, SubtaskStatusDropped, true},
		{"ready_for_review/TxDrop", SubtaskStatusReadyForReview, TxDrop, SubtaskStatusDropped, true},
		{"in_review/TxDrop", SubtaskStatusInReview, TxDrop, SubtaskStatusDropped, true},
		{"changes_requested/TxDrop", SubtaskStatusChangesRequested, TxDrop, SubtaskStatusDropped, true},
		{"approved/TxDrop", SubtaskStatusApproved, TxDrop, SubtaskStatusDropped, true},

		// Illegal examples named by the spec.
		{"planned/TxReady illegal", SubtaskStatusPlanned, TxReady, "", false},
		{"planned/TxApprove illegal", SubtaskStatusPlanned, TxApprove, "", false},
		{"planned/TxRequestChanges illegal", SubtaskStatusPlanned, TxRequestChanges, "", false},
		{"planned/TxCommentOnly illegal", SubtaskStatusPlanned, TxCommentOnly, "", false},
		{"designing/TxApprove illegal", SubtaskStatusDesigning, TxApprove, "", false},
		{"designing/TxRequestChanges illegal", SubtaskStatusDesigning, TxRequestChanges, "", false},
		{"designing/TxCommentOnly illegal", SubtaskStatusDesigning, TxCommentOnly, "", false},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			to, ok := NextStatus(r.from, r.tx)
			if ok != r.ok || to != r.to {
				t.Fatalf("NextStatus(%s, %s) = (%q, %v), want (%q, %v)", r.from, r.tx, to, ok, r.to, r.ok)
			}
		})
	}

	// Anything from applied or dropped is illegal.
	for _, from := range []SubtaskStatus{SubtaskStatusApplied, SubtaskStatusDropped} {
		for _, tx := range allTransitions {
			t.Run(string(from)+"/"+string(tx)+" illegal", func(t *testing.T) {
				if to, ok := NextStatus(from, tx); ok {
					t.Fatalf("NextStatus(%s, %s) = (%q, true), want illegal", from, tx, to)
				}
			})
		}
	}
}

// TestNextTableComplete checks every (status, transition) pair. The legal pairs are copied
// from the spec table (Stile-Design-Spec.md, lines 4715-4731); every other pair must be illegal.
func TestNextTableComplete(t *testing.T) {
	type pair struct {
		from SubtaskStatus
		tx   Transition
	}
	type result struct {
		to SubtaskStatus
		ok bool
	}
	legal := map[pair]result{}
	for _, row := range []struct {
		from SubtaskStatus
		tx   Transition
		to   SubtaskStatus
	}{
		{SubtaskStatusPlanned, TxBegin, SubtaskStatusDesigning},
		{SubtaskStatusDesigning, TxBegin, SubtaskStatusDesigning},
		{SubtaskStatusDesigning, TxBeginRevision, SubtaskStatusDesigning},
		{SubtaskStatusReadyForReview, TxBeginRevision, SubtaskStatusDesigning},
		{SubtaskStatusInReview, TxBeginRevision, SubtaskStatusDesigning},
		{SubtaskStatusChangesRequested, TxBeginRevision, SubtaskStatusDesigning},
		{SubtaskStatusApproved, TxBeginRevision, SubtaskStatusDesigning},
		{SubtaskStatusDesigning, TxHumanRevision, SubtaskStatusInReview},
		{SubtaskStatusReadyForReview, TxHumanRevision, SubtaskStatusInReview},
		{SubtaskStatusInReview, TxHumanRevision, SubtaskStatusInReview},
		{SubtaskStatusChangesRequested, TxHumanRevision, SubtaskStatusInReview},
		{SubtaskStatusApproved, TxHumanRevision, SubtaskStatusInReview},
		{SubtaskStatusPlanned, TxHardDelete, ""},
		{SubtaskStatusDesigning, TxReady, SubtaskStatusReadyForReview},
		{SubtaskStatusReadyForReview, TxFirstReviewed, SubtaskStatusInReview},
		{SubtaskStatusReadyForReview, TxApprove, SubtaskStatusApproved},
		{SubtaskStatusInReview, TxApprove, SubtaskStatusApproved},
		{SubtaskStatusChangesRequested, TxApprove, SubtaskStatusApproved},
		{SubtaskStatusApproved, TxApprove, SubtaskStatusApproved},
		{SubtaskStatusReadyForReview, TxRequestChanges, SubtaskStatusChangesRequested},
		{SubtaskStatusInReview, TxRequestChanges, SubtaskStatusChangesRequested},
		{SubtaskStatusChangesRequested, TxRequestChanges, SubtaskStatusChangesRequested},
		{SubtaskStatusApproved, TxRequestChanges, SubtaskStatusChangesRequested},
		{SubtaskStatusReadyForReview, TxCommentOnly, SubtaskStatusInReview},
		{SubtaskStatusInReview, TxCommentOnly, SubtaskStatusInReview},
		{SubtaskStatusChangesRequested, TxCommentOnly, SubtaskStatusInReview},
		{SubtaskStatusApproved, TxCommentOnly, SubtaskStatusInReview},
		{SubtaskStatusApproved, TxRestacked, SubtaskStatusReadyForReview},
		{SubtaskStatusApproved, TxApplied, SubtaskStatusApplied},
		{SubtaskStatusPlanned, TxDrop, SubtaskStatusDropped},
		{SubtaskStatusDesigning, TxDrop, SubtaskStatusDropped},
		{SubtaskStatusReadyForReview, TxDrop, SubtaskStatusDropped},
		{SubtaskStatusInReview, TxDrop, SubtaskStatusDropped},
		{SubtaskStatusChangesRequested, TxDrop, SubtaskStatusDropped},
		{SubtaskStatusApproved, TxDrop, SubtaskStatusDropped},
	} {
		legal[pair{row.from, row.tx}] = result{row.to, true}
	}
	if len(legal) != 35 {
		t.Fatalf("expected legal set has %d distinct pairs, want 35", len(legal))
	}

	statuses := []SubtaskStatus{
		SubtaskStatusPlanned, SubtaskStatusDesigning, SubtaskStatusReadyForReview,
		SubtaskStatusInReview, SubtaskStatusChangesRequested, SubtaskStatusApproved,
		SubtaskStatusApplied, SubtaskStatusStale, SubtaskStatusDropped,
	}
	if len(statuses)*len(allTransitions) != 108 {
		t.Fatalf("matrix has %d pairs, want 108", len(statuses)*len(allTransitions))
	}
	for _, from := range statuses {
		for _, tx := range allTransitions {
			want, ok := legal[pair{from, tx}]
			if !ok {
				want = result{"", false}
			}
			t.Run(string(from)+"/"+string(tx), func(t *testing.T) {
				to, gotOK := NextStatus(from, tx)
				if to != want.to || gotOK != want.ok {
					t.Fatalf("NextStatus(%s, %s) = (%q, %v), want (%q, %v)", from, tx, to, gotOK, want.to, want.ok)
				}
			})
		}
	}
}

func TestTurnRequestJSONRoundTrip(t *testing.T) {
	in := TurnRequest{
		HarnessSession: "h1",
		Prompt:         "p",
		Turn:           3,
		TurnTimeout:    30 * time.Minute,
		BudgetUSD:      10,
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"turn_timeout", "budget_usd"} {
		if _, ok := fields[k]; !ok {
			t.Fatalf("TurnRequest JSON lacks key %q: %s", k, b)
		}
	}
	var out TurnRequest
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.TurnTimeout != in.TurnTimeout || out.BudgetUSD != in.BudgetUSD || out.Turn != in.Turn {
		t.Fatalf("round trip changed fields: got %+v want %+v", out, in)
	}
}
