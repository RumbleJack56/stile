package ledger

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	smallSection    = 8
	gitHeadingBytes = 80
)

var SectionStart = regexp.MustCompile("^[^] \t\r)}{].*")

func (l Line) blank() bool {
	return strings.TrimSpace(l.Text) == ""
}

func (l Line) indented() bool {
	return strings.HasPrefix(l.Text, " ") || strings.HasPrefix(l.Text, "\t")
}

type span struct {
	start int
	end   int
}

func split(file, groupHeading string, lines []Line) []Hunk {
	var parts []span
	for _, block := range changeBlocks(lines) {
		for _, piece := range cutAtBlankLines(lines, block) {
			last := len(parts) - 1
			if last >= 0 && piece.end-parts[last].start <= MaxHunkLines && !startsSection(lines, parts[last], piece) {
				parts[last].end = piece.end
			} else {
				parts = append(parts, piece)
			}
		}
	}

	hunks := make([]Hunk, 0, len(parts))
	for _, part := range parts {
		hunks = append(hunks, newHunk(file, groupHeading, lines, part))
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

func cutAtBlankLines(lines []Line, block span) []span {
	if block.end-block.start <= MaxHunkLines {
		return []span{block}
	}
	var pieces []span
	start := block.start
	for index := firstNonBlank(lines, block) + 1; index < block.end; index++ {
		afterBlank := lines[index-1].blank() && !lines[index].blank()
		replacement := lines[index-1].Kind != lines[index].Kind && index-start >= smallSection
		if afterBlank || replacement {
			pieces = append(pieces, span{start, index})
			start = index
		}
	}
	return append(pieces, span{start, block.end})
}

func firstNonBlank(lines []Line, part span) int {
	index := part.start
	for index < part.end-1 && lines[index].blank() {
		index++
	}
	return index
}

func startsSection(lines []Line, before, after span) bool {
	if before.end == after.start {
		if before.end-before.start < smallSection {
			return false
		}
		if lines[before.end-1].Kind != lines[after.start].Kind {
			return true
		}
	}
	for index := before.end; index <= firstNonBlank(lines, after); index++ {
		if lines[index-1].blank() && SectionStart.MatchString(lines[index].Text) && hasBody(lines[index+1:]) {
			return true
		}
	}
	return false
}

func hasBody(following []Line) bool {
	index := slices.IndexFunc(following, func(line Line) bool { return line.blank() || line.indented() })
	return index >= 0 && !following[index].blank()
}

func newHunk(file, groupHeading string, lines []Line, body span) Hunk {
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
	shown := body
	for shown.start > max(0, body.start-ContextLines) && lines[shown.start-1].Kind == LineContext {
		shown.start--
	}
	for shown.end < min(len(lines), body.end+ContextLines) && lines[shown.end].Kind == LineContext {
		shown.end++
	}
	hunk.Lines = lines[shown.start:shown.end]
	if heading := hunk.headingIn(lines, body, groupHeading); strings.ContainsFunc(heading, unicode.IsLetter) {
		hunk.Heading = heading
	}
	return hunk
}

func (h Hunk) headingIn(lines []Line, part span, groupHeading string) string {
	side := LineAdd
	if h.Added == 0 {
		side = LineRemove
	}
	first := part.start
	for first < part.end && (lines[first].Kind != side || lines[first].blank()) {
		first++
	}
	if first == part.end || SectionStart.MatchString(lines[first].Text) {
		return ""
	}
	for index := first - 1; index >= 0; index-- {
		line := lines[index]
		if (line.Kind == side || line.Kind == LineContext) && SectionStart.MatchString(line.Text) {
			return strings.TrimSpace(line.Text)
		}
	}
	return groupHeading
}

type linesAbove struct {
	kept         map[string]bool
	sectionAdded bool
}

func headingKey(text string) string {
	text = strings.TrimSpace(text)
	return strings.TrimSpace(strings.ToValidUTF8(text[:min(len(text), gitHeadingBytes)], ""))
}

func (a *linesAbove) stillHas(gitHeading string) bool {
	if kept, found := a.kept[gitHeading]; found {
		return kept
	}
	return !a.sectionAdded
}

func (a *linesAbove) add(group []Line) {
	for index, line := range group {
		if line.Kind != LineAdd {
			a.kept[headingKey(line.Text)] = line.Kind == LineContext
		} else if SectionStart.MatchString(line.Text) && hasBody(group[index+1:]) {
			a.kept, a.sectionAdded = map[string]bool{}, true
		}
	}
}
