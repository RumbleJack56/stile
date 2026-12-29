package daemon

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"stile/internal/ledger"
)

type Comment struct {
	ID        string    `json:"id"`
	Context   string    `json:"context"`
	File      string    `json:"file"`
	Hunk      string    `json:"hunk"`
	Line      int       `json:"line"`
	Side      string    `json:"side"`
	Quote     string    `json:"quote"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	Reply     *Reply    `json:"reply,omitempty"`
}

type Reply struct {
	Status string    `json:"status"`
	Text   string    `json:"text"`
	Commit string    `json:"commit,omitempty"`
	At     time.Time `json:"at"`
}

type replyRequest struct {
	Status string `json:"status"`
	Text   string `json:"text"`
	Commit string `json:"commit"`
}

type commentRequest struct {
	Commit string `json:"commit"`
	Hunk   string `json:"hunk"`
	Line   int    `json:"line"`
	Side   string `json:"side"`
	Text   string `json:"text"`
}

func nextCommentID(draft Draft, reviews []Review) string {
	highest := 0
	note := func(comments []Comment) {
		for _, comment := range comments {
			if number, err := strconv.Atoi(strings.TrimPrefix(comment.ID, "c")); err == nil && number > highest {
				highest = number
			}
		}
	}
	note(draft.Comments)
	for _, review := range reviews {
		note(review.Comments)
	}
	return "c" + strconv.Itoa(highest+1)
}

func quoteOf(line ledger.Line) string {
	marker := " "
	switch line.Kind {
	case ledger.LineAdd:
		marker = "+"
	case ledger.LineRemove:
		marker = "-"
	}
	return truncateRunes(marker+" "+line.Text, maxQuoteRunes)
}

func hunkQuote(hunk ledger.Hunk) string {
	for _, line := range hunk.Lines {
		if line.Kind != ledger.LineContext {
			return quoteOf(line)
		}
	}
	return ""
}

func lineQuote(hunk ledger.Hunk, number int, side string) (string, bool) {
	for _, line := range hunk.Lines {
		switch {
		case side == sideNew && line.Kind != ledger.LineRemove && line.New == number:
			return quoteOf(line), true
		case side == sideOld && line.Kind != ledger.LineAdd && line.Old == number:
			return quoteOf(line), true
		}
	}
	return "", false
}

func missingComment(id string, reviews []Review) error {
	for _, review := range reviews {
		if slices.ContainsFunc(review.Comments, func(comment Comment) bool { return comment.ID == id }) {
			return &requestError{http.StatusConflict, fmt.Sprintf("comment %s belongs to review %d, which is already submitted and cannot be changed", id, review.Number)}
		}
	}
	return &requestError{http.StatusNotFound, fmt.Sprintf("there is no comment %s", id)}
}

func (s *projectStore) addComment(project Project, session Session, request commentRequest) (Draft, error) {
	defer s.lockSession(project.ID, session.ID)()
	if s.waiting(project, session) != nil {
		return Draft{}, errMidSync
	}

	text, err := cleanText(request.Text, "a comment")
	if err != nil {
		return Draft{}, err
	}
	selection := strings.TrimSpace(request.Commit)
	if selection == "" {
		return Draft{}, &requestError{http.StatusBadRequest, "say which commit the comment is about: a commit sha, or uncommitted"}
	}
	context := uncommittedSelection
	if selection != uncommittedSelection {
		commit, err := s.branchCommit(project, session, selection)
		if err != nil {
			return Draft{}, err
		}
		selection = commit.ID
		context = commitContext + commit.ID
	}
	hunks, err := s.viewHunks(project, session, selection)
	if err != nil {
		return Draft{}, err
	}
	index := slices.IndexFunc(hunks, func(candidate reviewHunk) bool { return candidate.ID == request.Hunk })
	if index == -1 {
		return Draft{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %q is not in %s: %s", request.Hunk, context, describeHunkIDs(hunks))}
	}
	hunk := hunks[index]

	side, quote := "", hunkQuote(hunk.Hunk)
	switch {
	case request.Line < 0:
		return Draft{}, &requestError{http.StatusBadRequest, "line must be a positive number, or 0 for the whole hunk"}
	case request.Line > 0:
		var found bool
		side = request.Side
		if quote, found = lineQuote(hunk.Hunk, request.Line, side); !found {
			return Draft{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %s has no line %d on the %q side (the side is %q or %q)", hunk.ID, request.Line, side, sideNew, sideOld)}
		}
	}

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return Draft{}, err
	}
	draft.Comments = append(draft.Comments, Comment{
		ID: nextCommentID(draft, reviews), Context: context, File: hunk.File, Hunk: hunk.ID,
		Line: request.Line, Side: side, Quote: quote, Text: text, CreatedAt: time.Now().UTC(),
	})
	return draft, s.writeDraft(project.ID, session.ID, draft)
}

func (s *projectStore) editComment(project Project, session Session, id, text string) (Draft, error) {
	defer s.lockSession(project.ID, session.ID)()

	text, err := cleanText(text, "a comment")
	if err != nil {
		return Draft{}, err
	}
	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return Draft{}, err
	}
	index := slices.IndexFunc(draft.Comments, func(comment Comment) bool { return comment.ID == id })
	if index == -1 {
		return Draft{}, missingComment(id, reviews)
	}
	draft.Comments[index].Text = text
	return draft, s.writeDraft(project.ID, session.ID, draft)
}

func (s *projectStore) deleteComment(project Project, session Session, id string) (Draft, error) {
	defer s.lockSession(project.ID, session.ID)()

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return Draft{}, err
	}
	index := slices.IndexFunc(draft.Comments, func(comment Comment) bool { return comment.ID == id })
	if index == -1 {
		return Draft{}, missingComment(id, reviews)
	}
	draft.Comments = slices.Delete(draft.Comments, index, index+1)
	return draft, s.writeDraft(project.ID, session.ID, draft)
}

func (s *projectStore) replyToComment(project Project, session Session, id string, request replyRequest) (Comment, error) {
	defer s.lockSession(project.ID, session.ID)()

	if request.Status != replyAddressed && request.Status != replyWontDo {
		return Comment{}, &requestError{http.StatusBadRequest, fmt.Sprintf("status must be %q or %q", replyAddressed, replyWontDo)}
	}
	text, err := cleanText(request.Text, "a reply")
	if err != nil {
		return Comment{}, err
	}
	ref := strings.TrimSpace(request.Commit)
	if ref == "" && request.Status == replyAddressed {
		ref = defaultCommitRef
	}
	commit := ""
	if ref != "" {
		found, err := s.branchCommit(project, session, ref)
		if err != nil {
			return Comment{}, err
		}
		commit = found.ID
	}

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return Comment{}, err
	}
	for reviewIndex := range reviews {
		review := &reviews[reviewIndex]
		for commentIndex := range review.Comments {
			if review.Comments[commentIndex].ID != id {
				continue
			}
			if review.Done != nil {
				return Comment{}, &requestError{http.StatusConflict, fmt.Sprintf("review %d is already closed: answer its comments before you run stile review done", review.Number)}
			}
			review.Comments[commentIndex].Reply = &Reply{Status: request.Status, Text: text, Commit: commit, At: time.Now().UTC()}
			if err := s.writeReview(project.ID, session.ID, *review); err != nil {
				return Comment{}, err
			}
			return review.Comments[commentIndex], nil
		}
	}
	if slices.ContainsFunc(draft.Comments, func(comment Comment) bool { return comment.ID == id }) {
		return Comment{}, &requestError{http.StatusConflict, fmt.Sprintf("comment %s is a draft the human has not sent yet", id)}
	}
	return Comment{}, &requestError{http.StatusNotFound, fmt.Sprintf("there is no comment %s: the ids are in stile review", id)}
}
