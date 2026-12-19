package webui

import (
	"os/exec"
	"testing"
)

func TestEmbedCompilesWithPlaceholder(t *testing.T) {
	if _, err := Dist.ReadFile("dist/.gitkeep"); err != nil {
		t.Fatalf("expected dist/.gitkeep in embedded FS: %v", err)
	}
}

func TestGitignoreKeepsGitkeep(t *testing.T) {
	cmd := exec.Command("git", "check-ignore", "-q", "dist/.gitkeep")
	err := cmd.Run()
	if err == nil {
		t.Fatal("git check-ignore succeeded on web/dist/.gitkeep; .gitignore must keep it")
	}
	if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("unexpected git check-ignore error: %v", err)
	}
}
