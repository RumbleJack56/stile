package daemon

import (
	"net/http"
	"strconv"
)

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
