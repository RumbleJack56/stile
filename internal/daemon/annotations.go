package daemon

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const (
	annotationsDirName    = "annotations"
	maxAnnotationRunes    = 4000
	previewRunes          = 60
	defaultCommitRef      = "HEAD"
	hunkListLimitInErrors = 8
)

type Annotation struct {
	Why         string `json:"why"`
	AltRejected string `json:"alt_rejected"`
	Order       int    `json:"order"`
}

type AnnotationInput struct {
	Hunk string `json:"hunk"`
	Annotation
}

type annotateRequest struct {
	Commit      string            `json:"commit"`
	Annotations []AnnotationInput `json:"annotations"`
}

type CommitRef struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
}

type HunkInfo struct {
	ID        string `json:"id"`
	File      string `json:"file"`
	OldStart  int    `json:"old_start"`
	OldCount  int    `json:"old_count"`
	NewStart  int    `json:"new_start"`
	NewCount  int    `json:"new_count"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Size      int    `json:"size"`
	Oversized bool   `json:"oversized"`
	Preview   string `json:"preview"`
	Annotation
}

type HunkReport struct {
	Commit  CommitRef  `json:"commit"`
	Updated []string   `json:"updated,omitempty"`
	Hunks   []HunkInfo `json:"hunks"`
}

type reviewHunk struct {
	ledger.Hunk
	Annotation
}

func (s *projectStore) annotationsPath(projectID, sessionID, commitID string) (string, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, annotationsDirName, commitID+".json"), nil
}

func (s *projectStore) readAnnotations(projectID, sessionID, commitID string) (map[string]Annotation, error) {
	path, err := s.annotationsPath(projectID, sessionID, commitID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Annotation{}, nil
	}
	if err != nil {
		return nil, err
	}
	var annotations map[string]Annotation
	if err := json.Unmarshal(data, &annotations); err != nil {
		return nil, fmt.Errorf("the saved explanations of commit %s are corrupt: %w", commitID, err)
	}
	return annotations, nil
}

func (s *projectStore) writeAnnotations(projectID, sessionID, commitID string, annotations map[string]Annotation) error {
	path, err := s.annotationsPath(projectID, sessionID, commitID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(annotations, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func withAnnotations(hunks []ledger.Hunk, annotations map[string]Annotation) []reviewHunk {
	reviewed := make([]reviewHunk, len(hunks))
	for index, hunk := range hunks {
		reviewed[index] = reviewHunk{Hunk: hunk, Annotation: annotations[hunk.ID]}
	}
	slices.SortStableFunc(reviewed, func(first, second reviewHunk) int {
		return cmp.Compare(orderKey(first.Order), orderKey(second.Order))
	})
	return reviewed
}

func orderKey(order int) int {
	if order > 0 {
		return order
	}
	return math.MaxInt
}

func (s *projectStore) commitHunks(project Project, session Session, commitID string) ([]reviewHunk, []ledger.Unshown, error) {
	patch, err := gitdeps.DiffPatch(project.Path, commitID+"^1", commitID, ledger.ContextLines)
	if err != nil {
		return nil, nil, err
	}
	derived, err := ledger.Derive(patch)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the diff of %s: %w", commitID, err)
	}
	annotations, err := s.readAnnotations(project.ID, session.ID, commitID)
	if err != nil {
		return nil, nil, err
	}
	return withAnnotations(derived.Hunks, annotations), derived.Unshown, nil
}

func (s *projectStore) branchCommit(project Project, session Session, ref string) (gitdeps.BranchCommit, error) {
	if ref == "" {
		ref = defaultCommitRef
	}
	if strings.HasPrefix(ref, "-") {
		return gitdeps.BranchCommit{}, &requestError{http.StatusBadRequest, "invalid commit: it must not start with '-'"}
	}
	id, err := gitdeps.ResolveCommit(session.Worktree, ref)
	if err != nil {
		return gitdeps.BranchCommit{}, &requestError{http.StatusBadRequest, err.Error()}
	}
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, "refs/heads/"+session.Branch)
	if err != nil {
		return gitdeps.BranchCommit{}, err
	}
	index := slices.IndexFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == id })
	if index == -1 {
		return gitdeps.BranchCommit{}, &requestError{http.StatusBadRequest, fmt.Sprintf("commit %s is not a commit of this session's branch since its base: commit your work with git in the worktree first, then run it again", id)}
	}
	return commits[index], nil
}

func preview(hunk ledger.Hunk) string {
	var text string
	for _, kind := range []string{ledger.LineAdd, ledger.LineRemove} {
		for _, line := range hunk.Lines {
			if line.Kind == kind && strings.TrimSpace(line.Text) != "" {
				text = strings.TrimSpace(line.Text)
				break
			}
		}
		if text != "" {
			break
		}
	}
	if utf8.RuneCountInString(text) > previewRunes {
		text = string([]rune(text)[:previewRunes]) + "…"
	}
	return text
}

func (s *projectStore) hunkReport(project Project, session Session, commit gitdeps.BranchCommit, updated []string) (HunkReport, error) {
	hunks, _, err := s.commitHunks(project, session, commit.ID)
	if err != nil {
		return HunkReport{}, err
	}
	report := HunkReport{Commit: CommitRef{ID: commit.ID, Subject: commit.Subject}, Updated: updated, Hunks: make([]HunkInfo, len(hunks))}
	for index, hunk := range hunks {
		report.Hunks[index] = HunkInfo{
			ID: hunk.ID, File: hunk.File, OldStart: hunk.OldStart, OldCount: hunk.OldCount, NewStart: hunk.NewStart, NewCount: hunk.NewCount,
			Added: hunk.Added, Removed: hunk.Removed, Size: hunk.Size, Oversized: hunk.Oversized, Preview: preview(hunk.Hunk), Annotation: hunk.Annotation,
		}
	}
	return report, nil
}

func (s *projectStore) annotate(project Project, session Session, request annotateRequest) (HunkReport, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	if len(request.Annotations) == 0 {
		return HunkReport{}, &requestError{http.StatusBadRequest, "no annotations: give at least one hunk with its why"}
	}
	commit, err := s.branchCommit(project, session, strings.TrimSpace(request.Commit))
	if err != nil {
		return HunkReport{}, err
	}
	hunks, _, err := s.commitHunks(project, session, commit.ID)
	if err != nil {
		return HunkReport{}, err
	}
	saved, err := s.readAnnotations(project.ID, session.ID, commit.ID)
	if err != nil {
		return HunkReport{}, err
	}

	updated := []string{}
	for _, input := range request.Annotations {
		hunk := strings.TrimSpace(input.Hunk)
		why := strings.TrimSpace(input.Why)
		alt := strings.TrimSpace(input.AltRejected)
		switch {
		case hunk == "":
			return HunkReport{}, &requestError{http.StatusBadRequest, "every annotation needs a hunk id: list them with `stile hunks`"}
		case slices.Contains(updated, hunk):
			return HunkReport{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %s is listed twice", hunk)}
		case !slices.ContainsFunc(hunks, func(candidate reviewHunk) bool { return candidate.ID == hunk }):
			return HunkReport{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %q is not in commit %s: %s", hunk, commit.ID[:7], describeHunkIDs(hunks))}
		case why == "":
			return HunkReport{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %s needs a why: the reason for the change, not a description of the code", hunk)}
		case utf8.RuneCountInString(why) > maxAnnotationRunes || utf8.RuneCountInString(alt) > maxAnnotationRunes:
			return HunkReport{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %s: why and alt_rejected are each limited to %d characters", hunk, maxAnnotationRunes)}
		case input.Order < 0:
			return HunkReport{}, &requestError{http.StatusBadRequest, fmt.Sprintf("hunk %s: order must be a positive number, or left out", hunk)}
		}
		saved[hunk] = Annotation{Why: why, AltRejected: alt, Order: input.Order}
		updated = append(updated, hunk)
	}

	if err := s.writeAnnotations(project.ID, session.ID, commit.ID, saved); err != nil {
		return HunkReport{}, err
	}
	return s.hunkReport(project, session, commit, updated)
}

func describeHunkIDs(hunks []reviewHunk) string {
	if len(hunks) == 0 {
		return "it has no hunks"
	}
	listed := []string{}
	for index, hunk := range hunks {
		if index == hunkListLimitInErrors {
			listed = append(listed, fmt.Sprintf("and %d more", len(hunks)-index))
			break
		}
		listed = append(listed, fmt.Sprintf("%s (%s)", hunk.ID, hunk.File))
	}
	return "its hunks are " + strings.Join(listed, ", ") + "; list them with `stile hunks`"
}

func writeFailure(w http.ResponseWriter, err error, doing string) {
	var refusal *requestError
	if errors.As(err, &refusal) {
		http.Error(w, refusal.message, refusal.status)
		return
	}
	log.Printf("%s: %v", doing, err)
	http.Error(w, "cannot "+doing+": "+err.Error(), http.StatusInternalServerError)
}

func (s *projectStore) handleHunks(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}
	session, ok := s.sessionFor(w, req, project)
	if !ok {
		return
	}

	commit, err := s.branchCommit(project, session, strings.TrimSpace(req.URL.Query().Get("commit")))
	if err != nil {
		writeFailure(w, err, "read the hunks")
		return
	}
	report, err := s.hunkReport(project, session, commit, nil)
	if err != nil {
		writeFailure(w, err, "read the hunks")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}

func (s *projectStore) handleAnnotate(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}
	session, ok := s.sessionFor(w, req, project)
	if !ok {
		return
	}

	var request annotateRequest
	if !readJSON(w, req, &request) {
		return
	}
	report, err := s.annotate(project, session, request)
	if err != nil {
		writeFailure(w, err, "save the annotations")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}
