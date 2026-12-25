package commands

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"stile/internal/daemon"
)

const HandoverUsage = "handover [--json]"

var chatIDPattern = regexp.MustCompile(`^[A-Za-z0-9][\w-]*$`)

func stoppedChatLog(activity daemon.Activity) string {
	if activity.State != daemon.StateStopped {
		return ""
	}
	chat := activity.Agents[len(activity.Agents)-1].Chat
	if !chatIDPattern.MatchString(chat) {
		return ""
	}
	home, _ := os.UserHomeDir()
	projects := filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")), "projects")
	logs, _ := fs.Glob(os.DirFS(projects), "*/"+chat+".jsonl")
	if len(logs) != 1 {
		return ""
	}
	return filepath.Join(projects, logs[0])
}

func printChatLog(path string) {
	fmt.Printf("chat log: large, read only its end: tail -c 20000 '%s'\n", path)
}

func printSnapshot(ref string) {
	fmt.Printf("snapshot: git diff HEAD %s\n", ref)
}

func Handover(args []string) int {
	flags := newFlags("handover")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("handover", HandoverUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("handover", HandoverUsage, fmt.Sprintf("takes no arguments, got %q", flags.Arg(0)))
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("handover", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("handover", err)
	}
	handover, err := ws.info.Handover(ws.project.ID, session.ID)
	if err != nil {
		return failure("handover", err)
	}
	handover.ChatLog = stoppedChatLog(handover.Activity)
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(handover); err != nil {
			return failure("handover", err)
		}
		return 0
	}
	printHandover(handover)
	return 0
}

func printHandover(handover daemon.Handover) {
	fmt.Printf("title:    %s\n", handover.Session.Title)
	if handover.Session.Brief != "" {
		fmt.Printf("brief:    %s\n", handover.Session.Brief)
	}
	fmt.Printf("branch:   %s\n", handover.Session.Branch)
	fmt.Printf("worktree: %s\n", handover.Session.Worktree)
	fmt.Printf("base:     %s\n", handover.Session.BaseCommit)
	printAgentState(handover.Activity)
	if handover.Activity.Note != "" {
		fmt.Printf("note:     %s\n", handover.Activity.Note)
	}
	if handover.ChatLog != "" {
		printChatLog(handover.ChatLog)
	}
	if len(handover.Calls) > 0 {
		fmt.Println("\nlast stile calls:")
	}
	for _, call := range handover.Calls {
		fmt.Printf("  %s\n", call)
	}

	if len(handover.Commits) > 0 {
		fmt.Println("\ncommits, oldest first:")
	}
	for _, commit := range handover.Commits {
		fmt.Printf("  %s %s\n", commit.ID[:7], commit.Subject)
		if commit.Body != "" {
			fmt.Println(indented(indented(commit.Body)))
		}
		if len(commit.Unexplained) > 0 {
			fmt.Printf("    hunks without a why: %d\n", len(commit.Unexplained))
		}
		for _, hunk := range commit.Unexplained {
			fmt.Printf("      %s  %s\n", hunk.ID, hunkWhere(hunk))
		}
	}

	if len(handover.Reviews) > 0 {
		fmt.Println("\nopen reviews (run stile review):")
	}
	for _, review := range handover.Reviews {
		fmt.Printf("  review %d, comments without an answer: %d\n", review.Number, review.Unanswered)
	}

	if len(handover.Uncommitted) > 0 {
		fmt.Println("\nuncommitted files:")
	}
	for _, file := range handover.Uncommitted {
		fmt.Printf("  %s\n", file)
	}
	if handover.Snapshot != "" {
		printSnapshot(handover.Snapshot)
	}
	if handover.LeftOutCount > 0 {
		more := ""
		if rest := handover.LeftOutCount - len(handover.LeftOutPaths); rest > 0 {
			more = fmt.Sprintf(" and %d more", rest)
		}
		fmt.Printf("not in the snapshot, only in the worktree: %s%s\n", strings.Join(handover.LeftOutPaths, ", "), more)
	}

	if handover.Sync != nil {
		fmt.Println("\nan update is waiting halfway:")
		printSync(handover.Sync.Steps)
	}
	if handover.IndexLock != "" {
		fmt.Printf("\nleftover git lock: %s\n", handover.IndexLock)
	}
	if handover.Operation != "" {
		fmt.Printf("\nhalf done in git: %s\n", handover.Operation)
	}

	if len(handover.DoFirst) > 0 {
		fmt.Println("\ndo this first:")
	}
	for index, step := range handover.DoFirst {
		fmt.Printf("  %d. %s\n", index+1, step)
	}
}
