package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"stile/internal/gitdeps"
)

const writeAndSearch = 0o3

type Archive struct {
	At  time.Time `json:"at"`
	Tip string    `json:"tip"`
}

var errArchived = &requestError{http.StatusConflict, "this session is archived: start a new session to go on"}

func archivedRef(sessionID string) string {
	return sessionRef(sessionID, "archived")
}

func (s Session) ref() string {
	if s.Archived != nil {
		return archivedRef(s.ID)
	}
	return "refs/heads/" + s.Branch
}

func undeletableFolder(root string) (folder string) {
	filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		switch {
		case err != nil:
			folder = path
		case path != root && syscall.Access(filepath.Dir(path), writeAndSearch) != nil:
			folder = filepath.Dir(path)
		default:
			return nil
		}
		return fs.SkipAll
	})
	return folder
}

func (s *projectStore) archivableTip(project Project, session Session, shown string) (string, error) {
	refuse := func(format string, values ...any) (string, error) {
		return "", &requestError{http.StatusConflict, "Not archived: " + fmt.Sprintf(format, values...)}
	}

	if s.waiting(project, session) != nil {
		return refuse("%s", errMidSync.message)
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return "", err
	}
	if len(applied) == 0 {
		return refuse("this session is not applied: apply it first, then archive")
	}
	if s.readActivity(project.ID, session.ID).current().State == StateWorking {
		return refuse("an agent is still working in this session: stop it, then archive. If none is running, run `stile work done` in %s first", session.Worktree)
	}
	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return "", err
	}
	if len(draft.Comments) > 0 || draft.Overall != "" {
		return refuse("you have comments that are not sent: submit or delete them, then archive")
	}
	if open := slices.IndexFunc(reviews, func(review Review) bool { return review.Done == nil }); open >= 0 {
		return refuse("review %d is still open: have the agent answer it and run `stile review done`, then archive", reviews[open].Number)
	}

	tip, err := gitdeps.ResolveCommit(project.Path, session.ref())
	if err != nil {
		return "", err
	}
	state := applied.state(project.Path, session, tip, "HEAD")
	if state.lacks != "" {
		return refuse("%s does not have all the commits Stile applied: apply them again, then archive", state.lacks)
	}
	if state.from != tip {
		return refuse("%s is not at the commit that was applied: apply the new commits, or keep them on another branch and run `git reset --keep %.7s` in %s, then archive", session.Branch, applied[len(applied)-1].Tip, session.Worktree)
	}
	if tip != shown {
		return refuse("%s changed since you looked: reload the page, then archive", session.Branch)
	}

	here := asGitListsIt(session.Worktree)
	worktrees, err := gitdeps.Worktrees(project.Path)
	if err != nil {
		return "", err
	}
	for _, worktree := range worktrees {
		switch {
		case worktree.Path == here && worktree.Locked:
			return refuse("git has the worktree locked: run `git worktree unlock '%s'` if nothing needs the lock, then archive", session.Worktree)
		case worktree.Path != here && worktree.Branch == session.Branch:
			return refuse("%s is also checked out at %s: switch that folder to another branch, then archive", session.Branch, worktree.Path)
		case strings.HasPrefix(worktree.Path, here+string(filepath.Separator)):
			return refuse("another worktree sits inside this one at %s: move or remove it, then archive", worktree.Path)
		}
	}

	operation, err := gitdeps.OperationOrBisect(session.Worktree)
	if err != nil {
		return "", err
	}
	if operation != "" {
		return refuse("the worktree is in the middle of %s: finish or abort it, then archive", operation)
	}
	if branch, err := gitdeps.CurrentBranch(session.Worktree); err != nil || branch != session.Branch {
		return refuse("the worktree is not on %s: run `git switch %s` in %s, then archive", session.Branch, session.Branch, session.Worktree)
	}
	hidden, flag, err := gitdeps.HiddenFromStatus(session.Worktree)
	if err != nil {
		return "", err
	}
	if hidden != "" {
		return refuse("git is told not to look for changes in %s: run `git update-index %s '%s'` in the worktree, then archive", hidden, flag, hidden)
	}
	submodule, err := gitdeps.FilledSubmodule(session.Worktree)
	if err != nil {
		return "", err
	}
	if submodule != "" {
		return refuse("the submodule folder %s is not empty, and a worktree with a checked-out submodule cannot be archived. If you only put files there yourself, move them out, then archive", submodule)
	}
	changed, _, err := gitdeps.WorktreeChanges(session.Worktree)
	if err != nil {
		return "", err
	}
	if len(changed) > 0 {
		return refuse("the worktree has uncommitted or untracked files, such as %s: move or delete them, then archive", changed[0])
	}
	if folder := undeletableFolder(session.Worktree); folder != "" {
		return refuse("Stile may not delete what is in %s: make it writable (`chmod -R u+w '%s'`) or delete it yourself, then archive", folder, session.Worktree)
	}
	return tip, nil
}

func (s *projectStore) archive(project Project, sessionID, shown string) error {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()
	if s.serving.Err() != nil {
		return &requestError{http.StatusConflict, "Not archived: Stile is stopping. Run `stile open`, then archive again"}
	}

	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return err
	}
	if session.Archived != nil {
		return errArchived
	}
	refs, _ := gitdeps.SessionRefs(project.Path)
	if found := s.inspect(project, session, refs); found.Damaged != "" {
		return &requestError{http.StatusConflict, fmt.Sprintf("Not archived: this session is damaged (%s). Fix that first, then archive", strings.TrimSuffix(found.Damaged, "."))}
	}
	tip, err := s.archivableTip(project, session, shown)
	if err != nil {
		return err
	}

	if err := gitdeps.UpdateRef(project.Path, archivedRef(session.ID), tip); err != nil {
		return err
	}
	if err := gitdeps.RemoveWorktree(project.Path, session.Worktree); err != nil {
		worktrees, listErr := gitdeps.Worktrees(project.Path)
		here := asGitListsIt(session.Worktree)
		if errors.Is(err, gitdeps.ErrTooSlow) || listErr == nil && !slices.ContainsFunc(worktrees, func(worktree gitdeps.Worktree) bool { return worktree.Path == here }) {
			os.Remove(filepath.Join(session.Worktree, ".git"))
			return &gitFailure{Message: fmt.Sprintf("git removed only part of the worktree: delete what is left of %s yourself, then press Repair on this page", session.Worktree), Output: strings.TrimPrefix(err.Error(), "git said: ")}
		}
		return nothingChanged("git would not remove the worktree folder, so clear what it names, then archive again", err)
	}
	dir, err := s.sessionDir(project.ID, session.ID)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, activityFileName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	session.Archived = &Archive{At: time.Now().UTC(), Tip: tip}
	if err := s.saveSession(project.ID, session); err != nil {
		return err
	}
	if err := gitdeps.DeleteRef(project.Path, "refs/heads/"+session.Branch, tip); err != nil {
		log.Printf("keeping the branch of archived session %q: %v", session.ID, err)
	}
	return nil
}

func (s *projectStore) handleArchive(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Tip string `json:"tip"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	if err := s.archive(project, session.ID, request.Tip); err != nil {
		writeFailure(w, err, "archive the session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
