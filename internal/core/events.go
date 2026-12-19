package core

import (
	"encoding/json"
	"time"
)

type EventType string

const (
	EventSessionCreated         EventType = "session.created"
	EventSessionStatusChanged   EventType = "session.status_changed"
	EventSessionArchived        EventType = "session.archived"
	EventSessionBaseMoved       EventType = "session.base_moved"
	EventSessionPruned          EventType = "session.pruned"
	EventProjectRegistered      EventType = "project.registered"
	EventProjectPathUpdated     EventType = "project.path_updated"
	EventResearchSet            EventType = "research.set"
	EventTierSet                EventType = "tier.set"
	EventSubtaskUpserted        EventType = "subtask.upserted"
	EventSubtaskDeleted         EventType = "subtask.deleted"
	EventPlanReviewRequested    EventType = "plan.review_requested"
	EventPlanReviewPosted       EventType = "plan.review_posted"
	EventPlanSubmitted          EventType = "plan.submitted"
	EventSubtaskBegun           EventType = "subtask.begun"
	EventSubtaskRevisionCreated EventType = "subtask.revision_created"
	EventHunksDerived           EventType = "hunks.derived"
	EventHunksAnnotated         EventType = "hunks.annotated"
	EventHunkWaived             EventType = "hunk.waived"
	EventSubtaskReady           EventType = "subtask.ready"
	EventRestackCompleted       EventType = "restack.completed"
	EventRestackConflict        EventType = "restack.conflict"
	EventCheckStarted           EventType = "check.started"
	EventCheckFinished          EventType = "check.finished"
	EventReviewSubmitted        EventType = "review.submitted"
	EventHunkReviewed           EventType = "hunk.reviewed"
	EventThreadOpened           EventType = "thread.opened"
	EventThreadReplied          EventType = "thread.replied"
	EventThreadResolved         EventType = "thread.resolved"
	EventThreadReopened         EventType = "thread.reopened"
	EventThreadRemapped         EventType = "thread.remapped"
	EventSuggestionApplied      EventType = "suggestion.applied"
	EventSuggestionRejected     EventType = "suggestion.rejected"
	EventHumanEditRecorded      EventType = "human.edit_recorded"
	EventStaleMarked            EventType = "stale.marked"
	EventStaleCleared           EventType = "stale.cleared"
	EventStaleClearedByHuman    EventType = "stale.cleared_by_human"
	EventDirectiveAdded         EventType = "directive.added"
	EventDirectiveWithdrawn     EventType = "directive.withdrawn"
	EventRuleApplied            EventType = "rule.applied"
	EventRuleRejected           EventType = "rule.rejected"
	EventRuleReverted           EventType = "rule.reverted"
	EventRuleUnreportedChange   EventType = "rule.unreported_change"
	EventApplyStarted           EventType = "apply.started"
	EventApplyCompleted         EventType = "apply.completed"
	EventApplyAborted           EventType = "apply.aborted"
	EventAgentTurnStarted       EventType = "agent.turn_started"
	EventAgentTurnEnded         EventType = "agent.turn_ended"
	EventAgentErrored           EventType = "agent.errored"
	EventConfigProposed         EventType = "config.proposed"
	EventConfigApproved         EventType = "config.approved"
	EventConfigRejected         EventType = "config.rejected"
	EventSetupFinished          EventType = "setup.finished"
)

// Known reports whether t is one of the 53 registered event types.
func (t EventType) Known() bool {
	switch t {
	case EventSessionCreated,
		EventSessionStatusChanged,
		EventSessionArchived,
		EventSessionBaseMoved,
		EventSessionPruned,
		EventProjectRegistered,
		EventProjectPathUpdated,
		EventResearchSet,
		EventTierSet,
		EventSubtaskUpserted,
		EventSubtaskDeleted,
		EventPlanReviewRequested,
		EventPlanReviewPosted,
		EventPlanSubmitted,
		EventSubtaskBegun,
		EventSubtaskRevisionCreated,
		EventHunksDerived,
		EventHunksAnnotated,
		EventHunkWaived,
		EventSubtaskReady,
		EventRestackCompleted,
		EventRestackConflict,
		EventCheckStarted,
		EventCheckFinished,
		EventReviewSubmitted,
		EventHunkReviewed,
		EventThreadOpened,
		EventThreadReplied,
		EventThreadResolved,
		EventThreadReopened,
		EventThreadRemapped,
		EventSuggestionApplied,
		EventSuggestionRejected,
		EventHumanEditRecorded,
		EventStaleMarked,
		EventStaleCleared,
		EventStaleClearedByHuman,
		EventDirectiveAdded,
		EventDirectiveWithdrawn,
		EventRuleApplied,
		EventRuleRejected,
		EventRuleReverted,
		EventRuleUnreportedChange,
		EventApplyStarted,
		EventApplyCompleted,
		EventApplyAborted,
		EventAgentTurnStarted,
		EventAgentTurnEnded,
		EventAgentErrored,
		EventConfigProposed,
		EventConfigApproved,
		EventConfigRejected,
		EventSetupFinished:
		return true
	default:
		return false
	}
}

// ProjectScoped reports whether t belongs to the project-level event log (Session == "").
func (t EventType) ProjectScoped() bool {
	switch t {
	case EventProjectRegistered,
		EventProjectPathUpdated,
		EventSessionPruned,
		EventConfigProposed,
		EventConfigApproved,
		EventConfigRejected,
		EventRuleApplied,
		EventRuleRejected,
		EventRuleReverted,
		EventRuleUnreportedChange:
		return true
	default:
		return false
	}
}

type Event struct {
	ID           string          `json:"id"`
	Seq          int64           `json:"seq"`
	TS           time.Time       `json:"ts"`
	Session      SessionID       `json:"session"`
	Project      ProjectID       `json:"project"`
	Actor        Actor           `json:"actor"`
	Type         EventType       `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	SkillVersion string          `json:"skill_version"`
}

type EventFilter struct {
	Project    ProjectID   `json:"project"`
	Sessions   []SessionID `json:"sessions"`
	Types      []EventType `json:"types"`
	Tags       []Tag       `json:"tags"`
	Categories []Category  `json:"categories"`
	Since      time.Time   `json:"since"`
	AfterSeq   int64       `json:"after_seq"`
	AfterID    string      `json:"after_id"`
	Desc       bool        `json:"desc"`
	Limit      int         `json:"limit"`
}

type TagRef struct {
	Tag      Tag       `json:"tag"`
	Category *Category `json:"category,omitempty"`
}

// EventTags extracts human-attributed tags from an event payload.
// Only human-authored review.submitted (comment/suggestion items) and human.edit_recorded produce tags.
func EventTags(ev Event) []TagRef {
	if ev.Actor != ActorHuman {
		return nil
	}
	switch ev.Type {
	case EventReviewSubmitted:
		var p ReviewSubmitted
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return nil
		}
		var refs []TagRef
		for _, it := range p.Items {
			if it.Kind != ItemKindComment && it.Kind != ItemKindSuggestion {
				continue
			}
			if it.Tag == nil {
				continue
			}
			refs = append(refs, TagRef{Tag: *it.Tag, Category: it.Category})
		}
		return refs
	case EventHumanEditRecorded:
		var p HumanEditRecorded
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return nil
		}
		if p.Tag == nil {
			return nil
		}
		return []TagRef{{Tag: *p.Tag, Category: p.Category}}
	default:
		return nil
	}
}
