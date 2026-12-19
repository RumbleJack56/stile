package gitdeps

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	projectIDConfigKey = "stile.projectId"
	projectIDBytes     = 8
)

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

type Version struct {
	Text  string
	Major int
	Minor int
}

func (v Version) AtLeast(major, minor int) bool {
	return v.Major > major || (v.Major == major && v.Minor >= minor)
}

func DetectVersion() (Version, error) {
	output, err := exec.Command("git", "--version").Output()
	if err != nil {
		return Version{}, err
	}

	text := strings.TrimSpace(string(output))
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return Version{}, fmt.Errorf("cannot read a version from %q", text)
	}

	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	return Version{Text: text, Major: major, Minor: minor}, nil
}

func FindRepoRoot() (string, error) {
	output, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func CurrentBranch(repoRoot string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "symbolic-ref", "--short", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func ReadProjectID(repoRoot string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "config", "--local", "--get", projectIDConfigKey).Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return "", nil
	}
	return "", fmt.Errorf("reading %s from git config: %w", projectIDConfigKey, err)
}

func LoadOrCreateProjectID(repoRoot string) (string, error) {
	projectID, err := ReadProjectID(repoRoot)
	if err != nil || projectID != "" {
		return projectID, err
	}

	randomBytes := make([]byte, projectIDBytes)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	projectID = hex.EncodeToString(randomBytes)
	if err := exec.Command("git", "-C", repoRoot, "config", "--local", projectIDConfigKey, projectID).Run(); err != nil {
		return "", fmt.Errorf("saving %s to git config: %w", projectIDConfigKey, err)
	}
	return projectID, nil
}
