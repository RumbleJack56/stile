package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const (
	reviewsDirName  = "reviews"
	draftFileName   = "draft.json"
	maxCommentRunes = 4000
	maxQuoteRunes   = 200
	sideNew         = "new"
	sideOld         = "old"
	commitContext   = "commit:"
	replyAddressed  = "addressed"
	replyWontDo     = "wont_do"
)

var (
	commentIDPattern  = regexp.MustCompile(`^c[0-9]+$`)
	reviewFilePattern = regexp.MustCompile(`^[0-9]+\.json$`)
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

type Draft struct {
	Overall  string    `json:"overall"`
	Comments []Comment `json:"comments"`
}

type ReviewDone struct {
	At      time.Time `json:"at"`
	Summary string    `json:"summary"`
}

type Review struct {
	Number      int         `json:"number"`
	SubmittedAt time.Time   `json:"submitted_at"`
	Tip         string      `json:"tip"`
	Stage       string      `json:"stage"`
	Overall     string      `json:"overall"`
	Comments    []Comment   `json:"comments"`
	Done        *ReviewDone `json:"done"`
}

type commentRequest struct {
	Commit string `json:"commit"`
	Hunk   string `json:"hunk"`
	Line   int    `json:"line"`
	Side   string `json:"side"`
	Text   string `json:"text"`
}

func (s *projectStore) reviewsDir(projectID, sessionID string) (string, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, reviewsDirName), nil
}

func (s *projectStore) readDraft(projectID, sessionID string) (Draft, error) {
	dir, err := s.reviewsDir(projectID, sessionID)
	if err != nil {
		return Draft{}, err
	}
	var draft Draft
	if _, err := readJSONFile(filepath.Join(dir, draftFileName), &draft); err != nil {
		return Draft{}, err
	}
	if draft.Comments == nil {
		draft.Comments = []Comment{}
	}
	return draft, nil
}

func (s *projectStore) writeDraft(projectID, sessionID string, draft Draft) error {
	session, err := s.getSession(projectID, sessionID)
	if err != nil {
		return err
	}
	if session.Archived != nil {
		return errArchived
	}
	dir, err := s.reviewsDir(projectID, sessionID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, draftFileName), draft)
}

func (s *projectStore) readReviews(projectID, sessionID string) ([]Review, error) {
	dir, err := s.reviewsDir(projectID, sessionID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []Review{}, nil
	}
	if err != nil {
		return nil, err
	}
	reviews := []Review{}
	for _, entry := range entries {
		if !reviewFilePattern.MatchString(entry.Name()) {
			continue
		}
		var review Review
		if _, err := readJSONFile(filepath.Join(dir, entry.Name()), &review); err != nil {
			return nil, err
		}
		if review.Comments == nil {
			review.Comments = []Comment{}
		}
		reviews = append(reviews, review)
	}
	slices.SortFunc(reviews, func(first, second Review) int { return first.Number - second.Number })
	return reviews, nil
}

func (s *projectStore) writeReview(projectID, sessionID string, review Review) error {
	dir, err := s.reviewsDir(projectID, sessionID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, strconv.Itoa(review.Number)+".json"), review)
}

func (s *projectStore) readReviewState(projectID, sessionID string) (Draft, []Review, error) {
	draft, err := s.readDraft(projectID, sessionID)
	if err != nil {
		return Draft{}, nil, err
	}
	reviews, err := s.readReviews(projectID, sessionID)
	return draft, reviews, err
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

func cleanText(text, what string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", &requestError{http.StatusBadRequest, what + " cannot be empty"}
	}
	if utf8.RuneCountInString(text) > maxCommentRunes {
		return "", &requestError{http.StatusBadRequest, fmt.Sprintf("%s is limited to %d characters", what, maxCommentRunes)}
	}
	return text, nil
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

func (s *projectStore) saveOverall(project Project, session Session, text string) (Draft, error) {
	defer s.lockSession(project.ID, session.ID)()
	if s.waiting(project, session) != nil {
		return Draft{}, errMidSync
	}

	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxCommentRunes {
		return Draft{}, &requestError{http.StatusBadRequest, fmt.Sprintf("the overall note is limited to %d characters", maxCommentRunes)}
	}
	draft, err := s.readDraft(project.ID, session.ID)
	if err != nil {
		return Draft{}, err
	}
	draft.Overall = text
	return draft, s.writeDraft(project.ID, session.ID, draft)
}

func (s *projectStore) submitReview(project Project, session Session) (Review, error) {
	defer s.lockSession(project.ID, session.ID)()
	if s.waiting(project, session) != nil {
		return Review{}, errMidSync
	}

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return Review{}, err
	}
	if len(draft.Comments) == 0 && draft.Overall == "" {
		return Review{}, &requestError{http.StatusConflict, "nothing to submit: add a comment or an overall note first"}
	}
	number := 1
	if len(reviews) > 0 {
		number = reviews[len(reviews)-1].Number + 1
	}

	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return Review{}, err
	}
	snapshot, _, err := gitdeps.SnapshotWorktree(session.Worktree)
	if err != nil {
		return Review{}, &requestError{http.StatusConflict, "cannot save the code you reviewed: " + err.Error()}
	}
	stage, err := pinTree(project.Path, sessionRef(session.ID, fmt.Sprintf("review-%d", number)), tip, snapshot, fmt.Sprintf("Stile review %d: uncommitted changes", number))
	if err != nil {
		return Review{}, err
	}

	review := Review{Number: number, SubmittedAt: time.Now().UTC(), Tip: tip, Stage: stage, Overall: draft.Overall, Comments: draft.Comments}
	if err := s.writeReview(project.ID, session.ID, review); err != nil {
		return Review{}, err
	}
	dir, err := s.reviewsDir(project.ID, session.ID)
	if err != nil {
		return Review{}, err
	}
	if err := os.Remove(filepath.Join(dir, draftFileName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Review{}, err
	}
	return review, nil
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

func (s *projectStore) handleReply(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	id, ok := commentIDFrom(w, req)
	if !ok {
		return
	}
	var request replyRequest
	if !readJSON(w, req, &request) {
		return
	}
	comment, err := s.replyToComment(project, session, id, request)
	if err != nil {
		writeFailure(w, err, "save the reply")
		return
	}
	writeJSON(w, comment)
}

func (s *projectStore) closeReview(project Project, session Session, number int, summary string) (Review, error) {
	defer s.lockSession(project.ID, session.ID)()

	summary, err := cleanText(summary, "the summary")
	if err != nil {
		return Review{}, err
	}
	reviews, err := s.readReviews(project.ID, session.ID)
	if err != nil {
		return Review{}, err
	}
	index := slices.IndexFunc(reviews, func(review Review) bool { return review.Number == number })
	if index == -1 {
		return Review{}, &requestError{http.StatusNotFound, fmt.Sprintf("this session has no review %d", number)}
	}
	if reviews[index].Done != nil {
		return Review{}, &requestError{http.StatusConflict, fmt.Sprintf("review %d is already closed", number)}
	}
	reviews[index].Done = &ReviewDone{At: time.Now().UTC(), Summary: summary}
	return reviews[index], s.writeReview(project.ID, session.ID, reviews[index])
}

func commentIDFrom(w http.ResponseWriter, req *http.Request) (string, bool) {
	id := req.PathValue("comment")
	if !commentIDPattern.MatchString(id) {
		http.NotFound(w, req)
		return "", false
	}
	return id, true
}

func (s *projectStore) handleAddComment(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request commentRequest
	if !readJSON(w, req, &request) {
		return
	}
	draft, err := s.addComment(project, session, request)
	if err != nil {
		writeFailure(w, err, "save the comment")
		return
	}
	writeJSON(w, draft)
}

func (s *projectStore) handleEditComment(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	id, ok := commentIDFrom(w, req)
	if !ok {
		return
	}
	var request struct {
		Text string `json:"text"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	draft, err := s.editComment(project, session, id, request.Text)
	if err != nil {
		writeFailure(w, err, "save the comment")
		return
	}
	writeJSON(w, draft)
}

func (s *projectStore) handleDeleteComment(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	id, ok := commentIDFrom(w, req)
	if !ok {
		return
	}
	draft, err := s.deleteComment(project, session, id)
	if err != nil {
		writeFailure(w, err, "delete the comment")
		return
	}
	writeJSON(w, draft)
}

func (s *projectStore) handleOverall(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Text string `json:"text"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	draft, err := s.saveOverall(project, session, request.Text)
	if err != nil {
		writeFailure(w, err, "save the overall note")
		return
	}
	writeJSON(w, draft)
}

func (s *projectStore) handleSubmitReview(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct{}
	if !readJSON(w, req, &request) {
		return
	}
	review, err := s.submitReview(project, session)
	if err != nil {
		writeFailure(w, err, "submit the review")
		return
	}
	writeJSON(w, review)
}

func (s *projectStore) handleReviews(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	reviews, err := s.readReviews(project.ID, session.ID)
	if err != nil {
		writeFailure(w, err, "read the reviews")
		return
	}
	synced, err := s.readSync(project.ID, session.ID)
	if err != nil {
		writeFailure(w, err, "read the reviews")
		return
	}
	synced.translate(reviews)
	writeJSON(w, reviews)
}

func (s *projectStore) handleCloseReview(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	number, err := strconv.Atoi(req.PathValue("number"))
	if err != nil || number < 1 {
		http.NotFound(w, req)
		return
	}
	var request struct {
		Summary string `json:"summary"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	review, err := s.closeReview(project, session, number, request.Summary)
	if err != nil {
		writeFailure(w, err, "close the review")
		return
	}
	writeJSON(w, review)
}
