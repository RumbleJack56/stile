package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"stile/internal/gitdeps"
)

const (
	removedDirName = "removed"
	removeText     = "Remove takes it off the list and keeps its files in Stile's removed folder. No branch, worktree or pinned review is deleted."
)

type Damage struct {
	Damaged  string `json:"damaged,omitempty"`
	Repair   string `json:"repair,omitempty"`
	Remove   string `json:"remove,omitempty"`
	tip      string
	noFolder bool
}

func (d Damage) Refusal() error {
	if d.Remove == "" {
		return nil
	}
	return &requestError{http.StatusConflict, fmt.Sprintf("this session is damaged, so ask the human to open it in Stile and repair or remove it (%s)", strings.TrimSuffix(d.Damaged, "."))}
}

func unusable(sentence string) Damage {
	return Damage{Damaged: sentence, Remove: removeText}
}

func (s *projectStore) inspect(project Project, session Session, refs map[string]string) Damage {
	if session.BaseCommit == "" {
		return unusable("session.json cannot be read.")
	}
	if session.Archived == nil {
		if found := s.inspectWorktree(project, session, refs); found != (Damage{}) {
			return found
		}
	} else if refs != nil && refs[session.ref()] == "" {
		return unusable("The commits it kept when it was archived are gone.")
	}
	if err := s.readRecords(project.ID, session.ID); err != nil {
		name := "One of its files"
		var file *unreadableFile
		if errors.As(err, &file) {
			dir, _ := s.sessionDir(project.ID, session.ID)
			relative, _ := filepath.Rel(dir, file.path)
			name = "Its file " + relative
		}
		return unusable(name + " cannot be read.")
	}
	if _, damaged, _ := s.readAccepted(project.ID, session.ID); damaged != "" {
		if ahead, _ := gitdeps.CommitsAhead(project.Path, session.BaseCommit, session.ref()); ahead > 0 {
			return Damage{Damaged: "Its accepted changes cannot be read, so nothing counts as accepted."}
		}
	}
	return Damage{}
}

func (s *projectStore) inspectWorktree(project Project, session Session, refs map[string]string) Damage {
	_, err := os.Stat(session.Worktree)
	noFolder := errors.Is(err, fs.ErrNotExist)
	if _, err := os.Stat(filepath.Join(session.Worktree, ".git")); !noFolder && errors.Is(err, fs.ErrNotExist) {
		return unusable("Its worktree folder has no .git file, so git does not see it.")
	}
	noBranch := refs != nil && refs[session.ref()] == ""
	if noFolder || noBranch {
		sentence := "Its worktree folder is missing."
		switch {
		case noFolder && noBranch:
			sentence = "Its branch and worktree folder are missing."
		case noBranch:
			sentence = "Its branch is missing."
		}
		found := unusable(sentence)
		if noFolder {
			if why := worktreeBlocker(project, session); why != "" {
				found.Damaged = why
				return found
			}
		}
		if refs != nil {
			found.Repair, found.tip = s.repairPlan(project, session, noBranch, noFolder)
			found.noFolder = noFolder
		}
		return found
	}
	return Damage{}
}

func asGitListsIt(path string) string {
	if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(parent, filepath.Base(path))
	}
	return path
}

func worktreeBlocker(project Project, session Session) string {
	here := asGitListsIt(session.Worktree)
	worktrees, _ := gitdeps.Worktrees(project.Path)
	for _, worktree := range worktrees {
		switch {
		case worktree.Path == here && worktree.Locked:
			return "Its worktree folder is missing and git has the worktree locked."
		case worktree.Path != here && worktree.Branch == session.Branch:
			return fmt.Sprintf("Its branch is checked out at %s: move that worktree back.", worktree.Path)
		}
	}
	return ""
}

func (s *projectStore) readRecords(projectID, sessionID string) error {
	if _, _, err := s.readReviewState(projectID, sessionID); err != nil {
		return err
	}
	if _, err := s.readApplied(projectID, sessionID); err != nil {
		return err
	}
	if _, err := s.readSync(projectID, sessionID); err != nil {
		return err
	}
	dir, _ := s.sessionDir(projectID, sessionID)
	explained, _ := fs.Glob(os.DirFS(dir), annotationsDirName+"/*.json")
	for _, file := range explained {
		if _, err := s.readAnnotations(projectID, sessionID, strings.TrimSuffix(path.Base(file), ".json")); err != nil {
			return err
		}
	}
	return nil
}

func (s *projectStore) lostTip(project Project, session Session) (commit, origin string) {
	tip, detached := gitdeps.WorktreeHead(project.Path, session.ID, session.Branch)
	if detached {
		return "", ""
	}
	if commit, err := gitdeps.ResolveCommit(project.Path, tip); err == nil {
		return commit, "the last commit its worktree had"
	}
	reviews, err := s.readReviews(project.ID, session.ID)
	if err != nil || len(reviews) == 0 {
		return "", ""
	}
	last := reviews[len(reviews)-1]
	synced, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return "", ""
	}
	commit, err = gitdeps.ResolveCommit(project.Path, synced.tipNow(last.Tip))
	if err != nil {
		return "", ""
	}
	return commit, fmt.Sprintf("the code of review %d (commits made after that review are not on it)", last.Number)
}

func (s *projectStore) repairPlan(project Project, session Session, noBranch, noFolder bool) (plan, tip string) {
	const lostWork = "Work that was not committed cannot be brought back. If you moved the folder, move it back instead."
	if !noBranch {
		return fmt.Sprintf("Repair puts the folder back from the branch %s. %s", session.Branch, lostWork), ""
	}
	tip, origin := s.lostTip(project, session)
	if tip == "" {
		return "", ""
	}
	plan = fmt.Sprintf("Repair recreates the branch %s at %.7s, %s.", session.Branch, tip, origin)
	if noFolder {
		plan += " It also puts the worktree folder back. " + lostWork
	}
	return plan, tip
}

func (s *projectStore) repair(project Project, session Session, found Damage) error {
	if found.Repair == "" {
		return &requestError{http.StatusConflict, "there is nothing Stile can safely repair here: reload the page"}
	}
	if found.tip != "" {
		if err := gitdeps.UpdateRef(project.Path, "refs/heads/"+session.Branch, found.tip); err != nil {
			return err
		}
	}
	if found.noFolder {
		return gitdeps.RestoreWorktree(project.Path, session.Worktree, session.Branch)
	}
	return nil
}

func (s *projectStore) remove(project Project, session Session, found Damage) error {
	if found.Remove == "" {
		return &requestError{http.StatusConflict, "this session works, so it stays: reload the page"}
	}
	from, _ := s.sessionDir(project.ID, session.ID)
	to := filepath.Join(s.dir, project.ID, removedDirName, session.ID)
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	return os.Rename(from, to)
}

func (s *projectStore) onDamaged(action func(Project, Session, Damage) error, doing string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		project, ok := s.projectFor(w, req)
		if !ok {
			return
		}
		var request struct{}
		if !readJSON(w, req, &request) {
			return
		}
		defer s.lockSession(project.ID, req.PathValue("session"))()
		session, ok := s.sessionFor(w, req, project)
		if !ok {
			return
		}
		refs, _ := gitdeps.SessionRefs(project.Path)
		found := s.inspect(project, session, refs)
		if session.Archived != nil && found.Damaged == "" {
			writeFailure(w, errArchived, doing)
			return
		}
		if err := action(project, session, found); err != nil {
			writeFailure(w, err, doing)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
