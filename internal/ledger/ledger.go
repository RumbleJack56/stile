package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	groupDistance = 8
	ContextLines  = groupDistance / 2
	MaxHunkLines  = 40

	RecommendedCommitLines = 250
	fingerprintLength      = 8

	LineContext = "context"
	LineAdd     = "add"
	LineRemove  = "remove"
)

var gitHunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

var modeReasons = map[[2]string]string{
	{"100644", "100755"}: "made executable (100644 to 100755)",
	{"100755", "100644"}: "no longer executable (100755 to 100644)",
	{"", "100755"}:       "added as an executable",
	{"", "120000"}:       "added as a symlink",
	{"", "160000"}:       "added as a submodule",
}

type Line struct {
	Kind string `json:"kind"`
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
	Text string `json:"text"`
}

type Hunk struct {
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
	Lines     []Line `json:"lines"`
}

type FileChange struct {
	ID       string `json:"id"`
	File     string `json:"file"`
	Reason   string `json:"reason"`
	Accepted bool   `json:"accepted"`
}

type Result struct {
	Hunks       []Hunk
	FileChanges []FileChange
}

type fileHeader struct {
	file    string
	oldMode string
	newMode string
	oldBlob string
	newBlob string
	binary  bool
}

type span struct {
	start int
	end   int
}

type parser struct {
	lines []string
	pos   int
}

func IsLargeCommit(added, removed int) bool {
	return added+removed > RecommendedCommitLines
}

func Derive(patch string) (Result, error) {
	p := &parser{lines: strings.Split(patch, "\n")}
	result := Result{Hunks: []Hunk{}, FileChanges: []FileChange{}}
	for p.pos < len(p.lines) {
		line := p.lines[p.pos]
		p.pos++
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		if err := p.parseFile(pathOf(line), &result); err != nil {
			return Result{}, err
		}
	}
	assignIDs(result.Hunks)
	return result, nil
}

func assignIDs(hunks []Hunk) {
	seen := map[string]int{}
	for index := range hunks {
		id := fingerprint(hunks[index])
		seen[id]++
		if seen[id] > 1 {
			id = fmt.Sprintf("%s-%d", id, seen[id])
		}
		hunks[index].ID = id
	}
}

func fingerprint(hunk Hunk) string {
	digest := sha256.New()
	digest.Write([]byte(hunk.File))
	for _, line := range hunk.Lines {
		switch line.Kind {
		case LineAdd:
			fmt.Fprintf(digest, "\x00+%s", strings.TrimRight(line.Text, " \t\r"))
		case LineRemove:
			fmt.Fprintf(digest, "\x00-%s", strings.TrimRight(line.Text, " \t\r"))
		}
	}
	return hex.EncodeToString(digest.Sum(nil))[:fingerprintLength]
}

func (p *parser) parseFileHeader(file string) fileHeader {
	header := fileHeader{file: file}
	for p.pos < len(p.lines) {
		line := p.lines[p.pos]
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "@@ ") {
			break
		}
		lastWord := line[strings.LastIndex(line, " ")+1:]
		switch {
		case strings.HasPrefix(line, "old mode "), strings.HasPrefix(line, "deleted file mode "):
			header.oldMode = lastWord
		case strings.HasPrefix(line, "new mode "), strings.HasPrefix(line, "new file mode "):
			header.newMode = lastWord
		case strings.HasPrefix(line, "index "):
			header.oldBlob, header.newBlob, _ = strings.Cut(strings.Fields(line)[1], "..")
		case strings.HasPrefix(line, "Binary files "):
			header.binary = true
		}
		p.pos++
	}
	return header
}

func (h fileHeader) changeID() string {
	digest := sha256.Sum256([]byte(strings.Join([]string{h.file, h.oldMode, h.newMode, h.oldBlob, h.newBlob}, "\x00")))
	return hex.EncodeToString(digest[:])[:fingerprintLength]
}

func (h fileHeader) changeReason(hasHunks bool) string {
	action := "changed"
	switch {
	case h.oldMode == "" && h.newMode != "":
		action = "added"
	case h.oldMode != "" && h.newMode == "":
		action = "deleted"
	}
	var reasons []string
	switch {
	case h.binary:
		reasons = append(reasons, action+", but git shows no lines: a binary file, or one marked -diff")
	case !hasHunks && action != "changed":
		reasons = append(reasons, "empty file "+action)
	}
	if reason, found := modeReasons[[2]string{h.oldMode, h.newMode}]; found {
		reasons = append(reasons, reason)
	}
	if len(reasons) == 0 && !hasHunks {
		return "changed, but git shows no lines"
	}
	return strings.Join(reasons, "; ")
}

func (p *parser) parseFile(file string, result *Result) error {
	header := p.parseFileHeader(file)
	hasHunks := false
	for p.pos < len(p.lines) && strings.HasPrefix(p.lines[p.pos], "@@ ") {
		group, err := p.parseGitHunk()
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		result.Hunks = append(result.Hunks, split(file, group)...)
		hasHunks = true
	}

	if reason := header.changeReason(hasHunks); reason != "" {
		result.FileChanges = append(result.FileChanges, FileChange{ID: header.changeID(), File: file, Reason: reason})
	}
	return nil
}

func (p *parser) parseGitHunk() ([]Line, error) {
	header := gitHunkHeader.FindStringSubmatch(p.lines[p.pos])
	if header == nil {
		return nil, fmt.Errorf("cannot read the hunk header %q", p.lines[p.pos])
	}
	p.pos++

	oldNumber, oldLeft := number(header[1], 1), number(header[2], 1)
	newNumber, newLeft := number(header[3], 1), number(header[4], 1)
	var lines []Line
	for (oldLeft > 0 || newLeft > 0) && p.pos < len(p.lines) {
		text := p.lines[p.pos]
		p.pos++
		switch {
		case strings.HasPrefix(text, "\\"):
		case strings.HasPrefix(text, "+"):
			lines = append(lines, Line{Kind: LineAdd, New: newNumber, Text: text[1:]})
			newNumber++
			newLeft--
		case strings.HasPrefix(text, "-"):
			lines = append(lines, Line{Kind: LineRemove, Old: oldNumber, Text: text[1:]})
			oldNumber++
			oldLeft--
		default:
			lines = append(lines, Line{Kind: LineContext, Old: oldNumber, New: newNumber, Text: strings.TrimPrefix(text, " ")})
			oldNumber++
			newNumber++
			oldLeft--
			newLeft--
		}
	}
	if oldLeft > 0 || newLeft > 0 {
		return nil, fmt.Errorf("a hunk ends before its line counts are reached")
	}
	for p.pos < len(p.lines) && strings.HasPrefix(p.lines[p.pos], "\\") {
		p.pos++
	}
	return lines, nil
}

func number(digits string, whenMissing int) int {
	if digits == "" {
		return whenMissing
	}
	value, _ := strconv.Atoi(digits)
	return value
}

func pathOf(diffLine string) string {
	rest := strings.TrimPrefix(diffLine, "diff --git ")
	if quoted, err := strconv.QuotedPrefix(rest); err == nil {
		if path, err := strconv.Unquote(quoted); err == nil {
			return strings.TrimPrefix(path, "a/")
		}
	}
	pathLength := (len(rest) - len("a/ b/")) / 2
	if pathLength <= 0 {
		return rest
	}
	return rest[len("a/") : len("a/")+pathLength]
}

func split(file string, lines []Line) []Hunk {
	var parts []span
	for _, block := range changeBlocks(lines) {
		last := len(parts) - 1
		if last >= 0 && block.end-parts[last].start <= MaxHunkLines {
			parts[last].end = block.end
		} else {
			parts = append(parts, block)
		}
	}

	hunks := make([]Hunk, 0, len(parts))
	for _, part := range parts {
		hunks = append(hunks, newHunk(file, lines, part))
	}
	return hunks
}

func changeBlocks(lines []Line) []span {
	var blocks []span
	for index, line := range lines {
		if line.Kind == LineContext {
			continue
		}
		last := len(blocks) - 1
		if last >= 0 && blocks[last].end == index {
			blocks[last].end++
		} else {
			blocks = append(blocks, span{index, index + 1})
		}
	}
	return blocks
}

func newHunk(file string, lines []Line, body span) Hunk {
	hunk := Hunk{File: file, Size: body.end - body.start}
	hunk.Oversized = hunk.Size > MaxHunkLines
	for _, line := range lines[body.start:body.end] {
		switch line.Kind {
		case LineAdd:
			hunk.Added++
		case LineRemove:
			hunk.Removed++
		}
		if line.Old > 0 {
			if hunk.OldCount == 0 {
				hunk.OldStart = line.Old
			}
			hunk.OldCount++
		}
		if line.New > 0 {
			if hunk.NewCount == 0 {
				hunk.NewStart = line.New
			}
			hunk.NewCount++
		}
	}
	hunk.Lines = lines[max(0, body.start-ContextLines):min(len(lines), body.end+ContextLines)]
	return hunk
}
