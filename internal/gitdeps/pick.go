package gitdeps

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var gitErrorLine = regexp.MustCompile(`(?m)^(error|fatal):.*`)

type PickFailure struct {
	Message string `json:"error"`
	Output  string `json:"git_output"`
}

func (f *PickFailure) Error() string {
	return f.Message
}

func CherryPick(repoRoot, head string, oldestFirst []string) error {
	inEnglish := gitCommand{limit: SlowLimit, env: []string{"LANGUAGE=en"}}
	output, err := inEnglish.run(repoRoot, "cherry-pick", append([]string{"-x", "--allow-empty"}, oldestFirst...)...)
	if err == nil {
		return nil
	}
	lines := slices.DeleteFunc(strings.Split(err.Error()+"\n"+output, "\n"), func(line string) bool { return strings.HasPrefix(line, "hint:") })
	reason := strings.TrimSpace(strings.TrimPrefix(strings.Join(lines, "\n"), "git said: "))
	cause := pickFailureCause(repoRoot, err, reason)

	undo := "--abort"
	_, notPicking := ResolveCommit(repoRoot, "CHERRY_PICK_HEAD")
	if now, err := HeadCommit(repoRoot); notPicking != nil && err == nil && now == head {
		undo = "--quit"
	}
	_, undoErr := slow.run(repoRoot, "cherry-pick", undo)
	if now, err := HeadCommit(repoRoot); err != nil || now != head {
		return &PickFailure{fmt.Sprintf("%s is not back at its old commit: finish or abort what `git status` shows there, then run `git reset --keep %s`. The cause: %s.", repoRoot, head, cause), reason}
	}
	if undoErr != nil {
		return &PickFailure{fmt.Sprintf("Undoing a failed Apply failed too: run `git cherry-pick %s` in %s yourself. The cause: %s.", undo, repoRoot, cause), reason}
	}
	return &PickFailure{fmt.Sprintf("Nothing was changed: %s.", cause), reason}
}

func pickFailureCause(repoRoot string, failure error, output string) string {
	if errors.Is(failure, errTooSlow) {
		return failure.Error() + ", perhaps while a hook or a signing prompt was waiting"
	}
	commit, noPick := ReadCommit(repoRoot, "CHERRY_PICK_HEAD")
	unmerged, _ := quick.run(repoRoot, "diff", "--name-only", "--diff-filter=U", "-z")
	if files := splitNUL(unmerged); len(files) > 0 || strings.Contains(output, "CONFLICT (") {
		cause := "there is a conflict with your branch"
		if noPick == nil {
			cause = fmt.Sprintf("commit %q conflicts with your branch", commit.Subject)
		}
		if len(files) > 0 {
			cause += " in " + files[0]
		}
		if len(files) > 1 {
			cause += fmt.Sprintf(" and %d more", len(files)-1)
		}
		return cause
	}
	if noPick != nil {
		if line := gitErrorLine.FindString(output); line != "" {
			return "git said “" + strings.TrimRight(line, ".:") + "”"
		}
		return "git could not start copying the commits"
	}
	switch {
	case strings.Contains(output, "Please tell me who you are"):
		return "git does not know who you are: set user.name and user.email with `git config`, then apply again"
	case strings.Contains(output, "failed to write commit object"):
		return fmt.Sprintf("git could not sign commit %q: check your signing key, then apply again", commit.Subject)
	case strings.Contains(output, "hook failed"):
		return fmt.Sprintf("a git hook refused commit %q", commit.Subject)
	}
	if staged, err := HasStagedChanges(repoRoot); err == nil && !staged {
		return fmt.Sprintf("commit %q is already on your branch", commit.Subject)
	}
	return fmt.Sprintf("git stopped at commit %q", commit.Subject)
}
