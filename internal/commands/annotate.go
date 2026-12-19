package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"stile/internal/daemon"
)

const (
	AnnotateUsage = "annotate (--hunk <id> --why <text> | --stdin)"
	maxStdinBytes = 64 << 10
)

func readAnnotationsFromStdin() ([]daemon.AnnotationInput, error) {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice != 0 {
		return nil, errors.New("--stdin needs the JSON piped in, for example with a heredoc: stdin is a terminal or empty")
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, maxStdinBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxStdinBytes {
		return nil, fmt.Errorf("stdin is longer than %d KB: send fewer hunks per call", maxStdinBytes>>10)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var annotations []daemon.AnnotationInput
	if err := decoder.Decode(&annotations); err != nil {
		return nil, fmt.Errorf(`stdin must be a JSON array of {"hunk","why","alt_rejected","order"}: %v`, err)
	}
	return annotations, nil
}

func Annotate(args []string) int {
	flags := newFlags("annotate")
	asJSON := flags.Bool("json", false, "")
	ref := flags.String("commit", "", "")
	hunk := flags.String("hunk", "", "")
	why := flags.String("why", "", "")
	alt := flags.String("alt", "", "")
	order := flags.Int("order", 0, "")
	fromStdin := flags.Bool("stdin", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("annotate", AnnotateUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("annotate", AnnotateUsage, fmt.Sprintf("takes no arguments, got %q: the hunk id goes after --hunk", flags.Arg(0)))
	}

	var annotations []daemon.AnnotationInput
	switch {
	case *fromStdin && (*hunk != "" || *why != "" || *alt != "" || *order != 0):
		return usageError("annotate", AnnotateUsage, "--stdin cannot be combined with --hunk, --why, --alt or --order")
	case *fromStdin:
		var err error
		if annotations, err = readAnnotationsFromStdin(); err != nil {
			return usageError("annotate", AnnotateUsage, err.Error())
		}
	case strings.TrimSpace(*hunk) == "":
		return usageError("annotate", AnnotateUsage, "give --hunk <id> with --why, or --stdin for several hunks")
	case strings.TrimSpace(*why) == "":
		return usageError("annotate", AnnotateUsage, "missing --why: the reason for the change, not a description of the code")
	default:
		annotations = []daemon.AnnotationInput{{Hunk: *hunk, Annotation: daemon.Annotation{Why: *why, AltRejected: *alt, Order: *order}}}
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("annotate", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("annotate", err)
	}
	report, err := ws.info.Annotate(ws.project.ID, session.ID, *ref, annotations)
	if err != nil {
		return failure("annotate", err)
	}

	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			return failure("annotate", err)
		}
		return 0
	}
	fmt.Printf("commit:  %s %s\n", report.Commit.ID[:7], report.Commit.Subject)
	fmt.Printf("saved:   %s\n", strings.Join(report.Updated, ", "))
	var missing []daemon.HunkInfo
	for _, hunk := range report.Hunks {
		if hunk.Why == "" {
			missing = append(missing, hunk)
		}
	}
	if len(missing) == 0 {
		fmt.Printf("all %d hunks of this commit have a why\n", len(report.Hunks))
		return 0
	}
	fmt.Printf("missing: %d of %d hunks still have no why:\n", len(missing), len(report.Hunks))
	for _, hunk := range missing {
		fmt.Printf("  %s  %s\n", hunk.ID, hunkWhere(hunk))
	}
	return 0
}
