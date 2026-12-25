package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"stile/internal/daemon"
)

const ReviewUsage = "review [--json] | review reply | review done"

const reviewRule = `how to address it:
  - Every comment is a condition on the whole diff, that is every hunk of every
    commit since the base, not only the place where it was written. Check each
    hunk against each comment.
  - Fix forward in new commits. Do not amend, squash or rebase.
  - Then run stile hunks and stile annotate for each new commit.
  - Answer every comment: stile review reply --comment <id> --status
    addressed|wont_do --text <what you did, or why not>. The human reads it
    under their comment.
  - If a comment is unclear, ask the human in this chat before you change code.`

func Review(args []string) int {
	if len(args) > 0 && args[0] == "done" {
		return closeReview(args[1:])
	}
	if len(args) > 0 && args[0] == "reply" {
		return replyReview(args[1:])
	}
	return showReviews(args)
}

func pendingNumbers(reviews []daemon.Review) []int {
	pending := []int{}
	for _, review := range reviews {
		if review.Done == nil {
			pending = append(pending, review.Number)
		}
	}
	return pending
}

func joinNumbers(numbers []int) string {
	texts := make([]string, len(numbers))
	for index, number := range numbers {
		texts[index] = strconv.Itoa(number)
	}
	return strings.Join(texts, ", ")
}

func indented(text string) string {
	return "  " + strings.ReplaceAll(text, "\n", "\n  ")
}

func commentWhere(comment daemon.Comment) string {
	switch {
	case comment.Line == 0:
		return comment.File + " (whole hunk)"
	case comment.Side == "old":
		return fmt.Sprintf("%s:%d (before the change)", comment.File, comment.Line)
	}
	return fmt.Sprintf("%s:%d", comment.File, comment.Line)
}

func commentContext(comment daemon.Comment) string {
	if sha, isCommit := strings.CutPrefix(comment.Context, "commit:"); isCommit && len(sha) >= 7 {
		return "commit " + sha[:7]
	}
	return comment.Context
}

func printReviews(reviews []daemon.Review) {
	if len(reviews) == 0 {
		fmt.Println("no review is pending")
		return
	}
	fmt.Println(reviewRule)
	for _, review := range reviews {
		fmt.Printf("\nreview %d  submitted %s  branch tip %s\n", review.Number, review.SubmittedAt.Format(time.RFC3339), review.Tip[:7])
		if review.Done != nil {
			fmt.Printf("closed %s: %s\n", review.Done.At.Format(time.RFC3339), review.Done.Summary)
		}
		if review.Overall != "" {
			fmt.Printf("\noverall:\n%s\n", indented(review.Overall))
		}
		for _, comment := range review.Comments {
			fmt.Printf("\n%s  %s  %s  hunk %s\n", comment.ID, commentWhere(comment), commentContext(comment), comment.Hunk)
			if comment.Quote != "" {
				fmt.Printf("    %s\n", comment.Quote)
			}
			fmt.Println(indented(comment.Text))
			if comment.Reply != nil {
				in := ""
				if comment.Reply.Commit != "" {
					in = " in " + comment.Reply.Commit[:7]
				}
				fmt.Printf("    your reply (%s%s): %s\n", comment.Reply.Status, in, comment.Reply.Text)
			}
		}
		if review.Done == nil {
			fmt.Printf("\nanswer each comment: stile review reply --comment <id> --status addressed|wont_do [--commit <sha of the fix>] --text \"<what you did, or why not>\"\n")
			fmt.Println("without --commit, addressed records HEAD: name the commit that fixed the comment")
			fmt.Printf("when you are done: stile review done --review %d --summary \"<what you changed and why>\"\n", review.Number)
		}
	}
}

func showReviews(args []string) int {
	flags := newFlags("review")
	asJSON := flags.Bool("json", false, "")
	number := flags.Int("review", 0, "")
	if err := flags.Parse(args); err != nil {
		return usageError("review", ReviewUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("review", ReviewUsage, fmt.Sprintf("takes no arguments, got %q: the subcommands are reply and done", flags.Arg(0)))
	}
	if *number < 0 {
		return usageError("review", ReviewUsage, "--review must be a positive number")
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("review", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("review", err)
	}
	reviews, err := ws.info.Reviews(ws.project.ID, session.ID)
	if err != nil {
		return failure("review", err)
	}

	selected := []daemon.Review{}
	for _, review := range reviews {
		if (*number == 0 && review.Done == nil) || review.Number == *number {
			selected = append(selected, review)
		}
	}
	if *number > 0 && len(selected) == 0 {
		return failure("review", fmt.Errorf("this session has no review %d", *number))
	}

	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(selected); err != nil {
			return failure("review", err)
		}
		return 0
	}
	printReviews(selected)
	return 0
}

func replyReview(args []string) int {
	flags := newFlags("review reply")
	asJSON := flags.Bool("json", false, "")
	id := flags.String("comment", "", "")
	status := flags.String("status", "", "")
	text := flags.String("text", "", "")
	commit := flags.String("commit", "", "")
	if err := flags.Parse(args); err != nil {
		return usageError("review", ReviewUsage, err.Error())
	}
	switch {
	case flags.NArg() != 0:
		return usageError("review", ReviewUsage, fmt.Sprintf("review reply takes no arguments, got %q", flags.Arg(0)))
	case *id == "":
		return usageError("review", ReviewUsage, "missing --comment: the comment id, like c3, from stile review")
	case *status != "addressed" && *status != "wont_do":
		return usageError("review", ReviewUsage, "--status must be addressed (you changed the code for it) or wont_do (you did not, and --text says why)")
	case strings.TrimSpace(*text) == "":
		return usageError("review", ReviewUsage, "missing --text: what you did about the comment, or why not")
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("review reply", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("review reply", err)
	}
	comment, err := ws.info.ReplyToComment(ws.project.ID, session.ID, *id, *status, *text, *commit)
	if err != nil {
		return failure("review reply", err)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(comment); err != nil {
			return failure("review reply", err)
		}
		return 0
	}
	fmt.Printf("comment: %s\nstatus:  %s\n", comment.ID, comment.Reply.Status)
	if comment.Reply.Commit != "" {
		fmt.Printf("commit:  %s\n", comment.Reply.Commit[:7])
	}
	return 0
}

func closeReview(args []string) int {
	flags := newFlags("review done")
	asJSON := flags.Bool("json", false, "")
	number := flags.Int("review", 0, "")
	summary := flags.String("summary", "", "")
	if err := flags.Parse(args); err != nil {
		return usageError("review", ReviewUsage, err.Error())
	}
	switch {
	case flags.NArg() != 0:
		return usageError("review", ReviewUsage, fmt.Sprintf("review done takes no arguments, got %q", flags.Arg(0)))
	case *number < 0:
		return usageError("review", ReviewUsage, "--review must be a positive number")
	case strings.TrimSpace(*summary) == "":
		return usageError("review", ReviewUsage, "missing --summary: say what you changed and why")
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("review done", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("review done", err)
	}
	if *number == 0 {
		reviews, err := ws.info.Reviews(ws.project.ID, session.ID)
		if err != nil {
			return failure("review done", err)
		}
		pending := pendingNumbers(reviews)
		switch len(pending) {
		case 0:
			return failure("review done", fmt.Errorf("no review is pending"))
		case 1:
			*number = pending[0]
		default:
			return failure("review done", fmt.Errorf("%d reviews are pending (%s): name the one you addressed with --review <n>", len(pending), joinNumbers(pending)))
		}
	}

	review, err := ws.info.CloseReview(ws.project.ID, session.ID, *number, *summary)
	if err != nil {
		return failure("review done", err)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(review); err != nil {
			return failure("review done", err)
		}
		return 0
	}
	fmt.Printf("review:  %d\nstatus:  closed\n", review.Number)
	return 0
}
