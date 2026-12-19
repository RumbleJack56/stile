package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"stile/internal/daemon"
)

const (
	minGitMajor = 2
	minGitMinor = 38
)

var gitVersionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

type command struct {
	name    string
	summary string
	run     func(args []string) int
}

var commands []command

func main() {
	commands = []command{
		{"init", "set up stile in the current git repo", runInit},
		{"open", "register the project and open the review UI", runOpen},
		{"serve", "run the daemon in the foreground", runServe},
		{"mcp", "run the MCP server for the agent (stdio)", runMCP},
		{"doctor", "check that your environment can run stile", runDoctor},
		{"help", "show this help", runHelp},
	}
	os.Exit(dispatch(os.Args[1:]))
}

func dispatch(args []string) int {
	name := "open"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if name == "-h" || name == "--help" {
		name = "help"
	}

	for _, cmd := range commands {
		if cmd.name == name {
			return cmd.run(args)
		}
	}
	fmt.Fprintf(os.Stderr, "stile: unknown command %q\n\n", name)
	printUsage(os.Stderr)
	return 2
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "stile: review gate between a coding agent and your repo")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "usage: stile [command]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	for _, cmd := range commands {
		fmt.Fprintf(w, "  %-8s %s\n", cmd.name, cmd.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "with no command, stile runs open.")
}

func runHelp(args []string) int {
	printUsage(os.Stdout)
	return 0
}

func runInit(args []string) int {
	if runDoctor(nil) != 0 {
		fmt.Fprintln(os.Stderr, "\nstile init: fix the problems above first, nothing was changed")
		return 1
	}
	fmt.Println()

	repoRoot, err := findRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stile init: not inside a git repo, run it from your project")
		return 1
	}

	info, started, err := daemon.EnsureRunning()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	if started {
		fmt.Printf("daemon:  started on %s (pid %d)\n", info.Addr(), info.PID)
	} else {
		fmt.Printf("daemon:  already running on %s (pid %d)\n", info.Addr(), info.PID)
	}

	if err := writeConfig(repoRoot); err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	notImplemented("skills")
	return 0
}

func runServe(args []string) int {
	if err := daemon.Serve(); err != nil {
		fmt.Fprintf(os.Stderr, "stile serve: %v\n", err)
		return 1
	}
	return 0
}

func writeConfig(repoRoot string) error {
	path := filepath.Join(repoRoot, "stile.toml")
	if _, err := os.Stat(path); err == nil {
		fmt.Println("config:  stile.toml already exists, left as is")
		return nil
	}

	baseBranch := "main"
	if output, err := exec.Command("git", "-C", repoRoot, "symbolic-ref", "--short", "HEAD").Output(); err == nil {
		baseBranch = strings.TrimSpace(string(output))
	}

	content := fmt.Sprintf("[project]\nname = %q\nbase_branch = %q\n", filepath.Base(repoRoot), baseBranch)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	fmt.Println("config:  wrote stile.toml")
	return nil
}

func runDoctor(args []string) int {
	installedGit, err := detectGitVersion()
	if err != nil {
		printCheck("FAIL", "git: %v", err)
		return 1
	}

	exitCode := 0
	gitRequirement := fmt.Sprintf("need %d.%d+ for merge-tree --write-tree", minGitMajor, minGitMinor)
	if installedGit.atLeast(minGitMajor, minGitMinor) {
		printCheck("ok", "%s (%s)", installedGit.text, gitRequirement)
	} else {
		printCheck("FAIL", "%s (%s)", installedGit.text, gitRequirement)
		exitCode = 1
	}

	if repoRoot, err := findRepoRoot(); err == nil {
		printCheck("ok", "inside git repo %s", repoRoot)
	} else {
		printCheck("info", "not inside a git repo (needed for stile init / open)")
	}

	return exitCode
}

func printCheck(level, format string, args ...any) {
	fmt.Printf("%-5s %s\n", level, fmt.Sprintf(format, args...))
}

type gitVersion struct {
	text  string
	major int
	minor int
}

func (v gitVersion) atLeast(major, minor int) bool {
	return v.major > major || (v.major == major && v.minor >= minor)
}

func detectGitVersion() (gitVersion, error) {
	output, err := exec.Command("git", "--version").Output()
	if err != nil {
		return gitVersion{}, err
	}

	text := strings.TrimSpace(string(output))
	match := gitVersionPattern.FindStringSubmatch(text)
	if match == nil {
		return gitVersion{}, fmt.Errorf("cannot read a version from %q", text)
	}

	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	return gitVersion{text: text, major: major, minor: minor}, nil
}

func findRepoRoot() (string, error) {
	output, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func runOpen(args []string) int {
	notImplemented("open")
	return 1
}

func runMCP(args []string) int {
	notImplemented("mcp")
	return 1
}

func notImplemented(what string) {
	fmt.Fprintf(os.Stderr, "stile: %s: not implemented yet\n", what)
}
