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
