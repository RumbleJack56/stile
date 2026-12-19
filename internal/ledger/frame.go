package ledger

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"stile/internal/core"
)

// frame is one JSONL line: the PRD event envelope plus the batch fields.
type frame struct {
	Fmt          int             `json:"fmt"`
	Batch        string          `json:"batch"`
	BI           int             `json:"bi"`
	BN           int             `json:"bn"`
	ID           string          `json:"id"`
	Seq          int64           `json:"seq"`
	TS           time.Time       `json:"ts"`
	Project      core.ProjectID  `json:"project"`
	Session      core.SessionID  `json:"session"`
	Actor        core.Actor      `json:"actor"`
	Type         core.EventType  `json:"type"`
	Payload      json.RawMessage `json:"payload"`
	SkillVersion string          `json:"skill_version"`
}

// scanResult is what scanLog found. Events holds only complete batches.
type scanResult struct {
	Events       []core.Event
	CommittedOff int64
	LastSeq      int64
	Torn         bool
	FileSize     int64
}

// encodeLine renders one frame as a single JSON line ending in a newline.
func encodeLine(f frame) ([]byte, error) {
	b, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// scanLog reads the log from byte offset from, whose last sequence number is lastSeq.
// It never writes. A torn tail or an incomplete final batch is reported through
// Torn and CommittedOff, and its events are left out of Events.
func scanLog(path string, from, lastSeq int64) (scanResult, error) {
	res := scanResult{CommittedOff: from, LastSeq: lastSeq}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return res, nil
		}
		return res, core.Wrap(err, core.ErrInternal, "open event log "+path)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return res, core.Wrap(err, core.ErrInternal, "stat event log "+path)
	}
	res.FileSize = st.Size()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return res, core.Wrap(err, core.ErrInternal, "seek event log "+path)
	}

	r := bufio.NewReaderSize(f, 64<<10)
	off := from
	committed := from
	committedSeq := lastSeq
	var pend []core.Event
	var pendBatch string
	pendN := 0
	for {
		start := off
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			break // no newline: torn tail (or clean end of file when empty)
		}
		if err != nil {
			return res, core.Wrap(err, core.ErrInternal, "read event log "+path)
		}
		var fr frame
		if uerr := json.Unmarshal(line, &fr); uerr != nil {
			if _, perr := r.Peek(1); perr == nil {
				return res, corruptLog(path, start)
			}
			break // the last bytes of the file: torn
		}
		if !validFrame(fr) {
			return res, corruptLog(path, start)
		}
		if fr.BI == 0 {
			if len(pend) > 0 {
				return res, corruptLog(path, start)
			}
			pendBatch = fr.Batch
			pendN = fr.BN
		} else if fr.Batch != pendBatch || fr.BI != len(pend) || fr.BN != pendN {
			return res, corruptLog(path, start)
		}
		if want := committedSeq + int64(len(pend)) + 1; fr.Seq != want {
			return res, core.E(core.ErrInternal,
				fmt.Sprintf("event log sequence gap at byte %d (want %d, got %d)", start, want, fr.Seq),
				corruptHint(path))
		}
		pend = append(pend, core.Event{
			ID: fr.ID, Seq: fr.Seq, TS: fr.TS, Session: fr.Session, Project: fr.Project,
			Actor: fr.Actor, Type: fr.Type, Payload: fr.Payload, SkillVersion: fr.SkillVersion,
		})
		off += int64(len(line))
		if len(pend) == pendN {
			committedSeq = pend[len(pend)-1].Seq
			res.Events = append(res.Events, pend...)
			committed = off
			pend = nil
		}
	}
	res.CommittedOff = committed
	res.LastSeq = committedSeq
	res.Torn = committed < res.FileSize
	return res, nil
}

// validFrame checks the envelope rules that a log written by this version always satisfies.
func validFrame(f frame) bool {
	if f.Fmt != 1 || f.BN < 1 || f.BI < 0 || f.BI >= f.BN || f.Project == "" {
		return false
	}
	if f.Type.Known() && f.Type.ProjectScoped() != (f.Session == "") {
		return false
	}
	return true
}

func corruptLog(path string, off int64) error {
	return core.E(core.ErrInternal, fmt.Sprintf("event log corrupt at byte %d", off), corruptHint(path))
}

func corruptHint(path string) string {
	return fmt.Sprintf("back up %s, then restore it from a backup or delete the session it belongs to", path)
}

// tailHash returns the SHA-256 of up to the last 4096 bytes before end.
func tailHash(path string, end int64) ([]byte, error) {
	start := end - 4096
	if start < 0 {
		start = 0
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, start, end-start)); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}
