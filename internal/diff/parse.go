package diff

import (
	"regexp"
	"strconv"
	"strings"

	"stile/internal/core"
)

// Block is one contiguous change: removed old lines and added new lines.
type Block struct {
	Old, New       core.LineRange
	Removed, Added []string
}

// FileDiff is one file's parsed patch section, paired with its raw entry.
type FileDiff struct {
	Path, OldPath      string
	Kind               core.HunkKind
	Blocks             []Block
	Entry              core.RawEntry
	OldNoEOL, NewNoEOL bool
}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

const submoduleMode = "160000"

// Parse turns a -U0 patch and its raw listing into one FileDiff per raw entry, in raw order.
func Parse(patch []byte, raw []core.RawEntry) ([]FileDiff, error) {
	sections := splitSections(string(patch))
	out := make([]FileDiff, 0, len(raw))
	next := 0
	for _, e := range raw {
		need := 1
		if e.Status == "T" {
			need = 2
		}
		if next+need > len(sections) {
			return nil, disagree()
		}
		fd := FileDiff{Path: e.Path, OldPath: e.OldPath, Entry: e}
		switch {
		case e.OldMode == submoduleMode || e.NewMode == submoduleMode:
			fd.Kind = core.HunkKindSubmodule
		case e.Binary:
			fd.Kind = core.HunkKindBinary
		default:
			if err := parseText(&fd, sections[next:next+need]); err != nil {
				return nil, err
			}
		}
		next += need
		out = append(out, fd)
	}
	if next != len(sections) {
		return nil, disagree()
	}
	return out, nil
}

// parseText fills fd.Blocks and fd.Kind for a text (or mode, rename, empty) entry from its sections.
// A type change arrives as two sections: a deletion then an addition, combined into one block.
func parseText(fd *FileDiff, sections [][]string) error {
	var blocks []Block
	if len(sections) == 1 {
		p, err := parseBody(sections[0])
		if err != nil {
			return err
		}
		blocks = p.blocks
		fd.OldNoEOL, fd.NewNoEOL = p.oldNoEOL, p.newNoEOL
	} else {
		first, err := parseBody(sections[0])
		if err != nil {
			return err
		}
		second, err := parseBody(sections[1])
		if err != nil {
			return err
		}
		var removed, added []string
		for _, b := range first.blocks {
			removed = append(removed, b.Removed...)
		}
		for _, b := range second.blocks {
			added = append(added, b.Added...)
		}
		if len(removed)+len(added) > 0 {
			blocks = []Block{{Old: core.LineRange{Start: 1, Count: len(removed)}, New: core.LineRange{Start: 1, Count: len(added)}, Removed: removed, Added: added}}
		}
		fd.OldNoEOL = first.oldNoEOL || second.oldNoEOL
		fd.NewNoEOL = first.newNoEOL || second.newNoEOL
	}
	fd.Blocks = blocks
	switch fd.Entry.Status {
	case "R":
		if len(blocks) == 0 {
			fd.Kind = core.HunkKindRename
			return nil
		}
	case "M", "T":
		if len(blocks) == 0 {
			fd.Kind = core.HunkKindMode
			return nil
		}
	case "A", "D":
	default:
		return core.E(core.ErrInternal, "unsupported raw status "+fd.Entry.Status, "report this: the raw listing came from an unexpected git diff mode")
	}
	fd.Kind = core.HunkKindText
	return nil
}

// convert maps a header (start, count) to a LineRange. Git names the line BEFORE an insertion point
// when count is 0, so the insertion point is start+1.
func convert(start, count int) core.LineRange {
	if count == 0 {
		return core.LineRange{Start: start + 1, Count: 0}
	}
	return core.LineRange{Start: start, Count: count}
}

// splitSections splits the patch at each "diff --git " line. Lines are split on "\n" only, so a
// trailing "\r" stays on its line. Text before the first header is ignored.
func splitSections(patch string) [][]string {
	lines := strings.Split(patch, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	var sections [][]string
	for _, l := range lines {
		if strings.HasPrefix(l, "diff --git ") {
			sections = append(sections, []string{})
			continue
		}
		if len(sections) == 0 {
			continue
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], l)
	}
	return sections
}

type body struct {
	blocks             []Block
	oldNoEOL, newNoEOL bool
}

// parseBody reads the hunks of one section. Header lines before the first "@@ " are skipped.
// Each hunk consumes exactly the number of '-' and '+' lines its header names; anything else is malformed.
func parseBody(lines []string) (body, error) {
	var p body
	i := 0
	for i < len(lines) && !strings.HasPrefix(lines[i], "@@ ") {
		i++
	}
	for i < len(lines) {
		m := hunkHeader.FindStringSubmatch(lines[i])
		if m == nil {
			return body{}, malformed()
		}
		i++
		a, b, c, d, err := headerNumbers(m)
		if err != nil {
			return body{}, malformed()
		}
		blk := Block{Old: convert(a, b), New: convert(c, d)}
		if n := len(p.blocks); n > 0 {
			prev := p.blocks[n-1]
			if blk.Old.Start < prev.Old.Start+prev.Old.Count {
				return body{}, malformed()
			}
		}
		removed, added := b, d
		var prevSide byte
		for removed > 0 || added > 0 || (i < len(lines) && strings.HasPrefix(lines[i], `\`)) {
			if i >= len(lines) {
				return body{}, malformed()
			}
			line := lines[i]
			i++
			switch {
			case strings.HasPrefix(line, `\`):
				switch prevSide {
				case '-':
					p.oldNoEOL = true
				case '+':
					p.newNoEOL = true
				default:
					return body{}, malformed()
				}
			case removed > 0 && strings.HasPrefix(line, "-"):
				blk.Removed = append(blk.Removed, line[1:])
				removed--
				prevSide = '-'
			case added > 0 && strings.HasPrefix(line, "+"):
				blk.Added = append(blk.Added, line[1:])
				added--
				prevSide = '+'
			default:
				return body{}, malformed()
			}
		}
		p.blocks = append(p.blocks, blk)
	}
	return p, nil
}

// headerNumbers reads the four numbers of a hunk header. An omitted count means 1.
func headerNumbers(m []string) (a, b, c, d int, err error) {
	if a, err = strconv.Atoi(m[1]); err != nil {
		return
	}
	if b, err = headerCount(m[2]); err != nil {
		return
	}
	if c, err = strconv.Atoi(m[3]); err != nil {
		return
	}
	d, err = headerCount(m[4])
	return
}

func headerCount(s string) (int, error) {
	if s == "" {
		return 1, nil
	}
	return strconv.Atoi(s)
}

func malformed() error {
	return core.E(core.ErrInternal, "malformed hunk", "report this: the patch text does not match git's -U0 format")
}

func disagree() error {
	return core.E(core.ErrInternal, "patch and raw listing disagree", "report this: the patch and the raw listing came from different diff walks")
}
