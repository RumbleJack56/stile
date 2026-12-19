package diff

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"stile/internal/core"
)

// Fingerprint returns a stable identity for a hunk: the first 16 bytes of SHA-256 over the path and
// the normalised changed lines, hex-encoded. It does not depend on line numbers.
func Fingerprint(path string, removed, added []string) string {
	h := sha256.New()
	h.Write([]byte(path))
	h.Write([]byte{0})
	fmt.Fprintf(h, "r%d", len(removed))
	h.Write([]byte{0})
	for _, l := range removed {
		h.Write([]byte(normaliseLine(l)))
		h.Write([]byte{'\n'})
	}
	fmt.Fprintf(h, "a%d", len(added))
	h.Write([]byte{0})
	for _, l := range added {
		h.Write([]byte(normaliseLine(l)))
		h.Write([]byte{'\n'})
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:16])
}

// normaliseLine drops trailing spaces, tabs and carriage returns. Leading and interior whitespace is kept.
func normaliseLine(s string) string {
	return strings.TrimRight(s, " \t\r")
}

// nonTextLines describes a file-level hunk (no blocks) for fingerprinting, from its raw entry.
func nonTextLines(e core.RawEntry, kind core.HunkKind) (removed, added []string) {
	switch kind {
	case core.HunkKindBinary:
		return []string{"oid:" + string(e.OldOID)}, []string{"oid:" + string(e.NewOID)}
	case core.HunkKindSubmodule:
		return []string{"mode:" + e.OldMode, "oid:" + string(e.OldOID)},
			[]string{"mode:" + e.NewMode, "oid:" + string(e.NewOID)}
	case core.HunkKindRename:
		return []string{"from:" + e.OldPath, "oid:" + string(e.OldOID)},
			[]string{"to:" + e.Path, "oid:" + string(e.NewOID)}
	case core.HunkKindMode:
		return []string{"mode:" + e.OldMode}, []string{"mode:" + e.NewMode}
	}
	switch e.Status {
	case "D":
		return []string{"deleted-empty"}, nil
	case "A":
		return nil, []string{"created-empty"}
	}
	return nil, nil
}
