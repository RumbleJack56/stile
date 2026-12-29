package gitdeps

import (
	"fmt"
	"strconv"
	"strings"
)

type Commit struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type BranchCommit struct {
	ID      string      `json:"id"`
	Subject string      `json:"subject"`
	Merge   bool        `json:"merge"`
	Body    string      `json:"-"`
	Files   []FileLines `json:"-"`
}

func (c BranchCommit) Commit() Commit {
	return Commit{ID: c.ID, Subject: c.Subject, Body: c.Body}
}

type FileLines struct {
	Path    string
	Added   int
	Removed int
	NoLines bool
}

func BranchCommits(repoRoot, base, ref string) ([]BranchCommit, error) {
	output, err := quick.run(repoRoot, "log", "--first-parent", "-m", "--numstat", "-z", "-M", "--ignore-submodules=none", "--no-show-signature",
		"--format=%x00%x01%H%x00%P%x00%s%x00 %b", base+".."+ref, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the commits of %s since %s: %w", ref, base, err)
	}

	commits := []BranchCommit{}
	for _, record := range logRecords(output) {
		fields := strings.SplitN(record, "\x00", 5)
		if len(fields) < 4 {
			return nil, fmt.Errorf("cannot read the commit record %q", record)
		}
		commits = append(commits, BranchCommit{ID: fields[0], Subject: fields[2], Merge: strings.Contains(fields[1], " "), Body: strings.TrimSpace(fields[3]), Files: parseNumstat(strings.TrimPrefix(strings.Join(fields[4:], ""), "\n"))})
	}
	return commits, nil
}

func logRecords(output string) []string {
	return strings.Split("\x00"+output, "\x00\x00\x01")[1:]
}

func parseNumstat(numstat string) []FileLines {
	var files []FileLines
	records := strings.Split(numstat, "\x00")
	for index := 0; index < len(records); index++ {
		columns := strings.SplitN(records[index], "\t", 3)
		if len(columns) < 3 {
			continue
		}
		added, _ := strconv.Atoi(columns[0])
		removed, _ := strconv.Atoi(columns[1])
		path := columns[2]
		if path == "" {
			index += 2
			path = records[index]
		}
		files = append(files, FileLines{Path: path, Added: added, Removed: removed, NoLines: columns[0] == "-"})
	}
	return files
}

type SourceCommit struct {
	Commit
	Message     string
	AuthorName  string
	AuthorEmail string
	AuthorDate  string
}

func SourceCommits(repoRoot, base, tip string) ([]SourceCommit, error) {
	output, err := quick.run(repoRoot, "log", "--reverse", "--no-show-signature", "-z", "--format=%x00%x01%H%x00%s%x00%an%x00%ae%x00%aI%x00%B", base+".."+tip, "--")
	if err != nil {
		return nil, fmt.Errorf("reading the commits since %s: %w", base, err)
	}
	commits := []SourceCommit{}
	for _, record := range logRecords(output) {
		fields := strings.Split(record, "\x00")
		commits = append(commits, SourceCommit{Commit: Commit{ID: fields[0], Subject: fields[1]}, AuthorName: fields[2], AuthorEmail: fields[3], AuthorDate: fields[4], Message: fields[5]})
	}
	return commits, nil
}
