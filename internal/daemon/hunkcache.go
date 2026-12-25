package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const commitsInMemory = 500

type hunkCache struct {
	dir    string
	mu     sync.Mutex
	recent map[string]ledger.Result
}

func openHunkCache(root, version string) *hunkCache {
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if entry.Name() != version {
			if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
				log.Printf("removing the hunks another build kept: %v", err)
			}
		}
	}
	return &hunkCache{dir: filepath.Join(root, version), recent: map[string]ledger.Result{}}
}

func (c *hunkCache) path(commit gitdeps.BranchCommit, generated map[string]bool) string {
	key := sha256.New()
	io.WriteString(key, commit.ID)
	for _, file := range commit.Files {
		if generated[file.Path] || file.NoLines {
			fmt.Fprintf(key, "\x00%s\x00%t\x00%t", file.Path, generated[file.Path], file.NoLines)
		}
	}
	return filepath.Join(c.dir, hex.EncodeToString(key.Sum(nil))+".json")
}

func (c *hunkCache) derive(repo string, commit gitdeps.BranchCommit, generated map[string]bool) (ledger.Result, error) {
	path := c.path(commit, generated)
	c.mu.Lock()
	derived, found := c.recent[path]
	c.mu.Unlock()
	if found {
		return derived, nil
	}
	if onDisk, err := readJSONFile(path, &derived); !onDisk || err != nil {
		patch, err := gitdeps.DiffPatch(repo, commit.ID+"^1", commit.ID, ledger.ContextLines, ledger.SectionStart.String())
		if err != nil {
			return ledger.Result{}, err
		}
		if derived, err = ledger.Derive(patch, generated); err != nil {
			return ledger.Result{}, fmt.Errorf("reading the diff of %s: %w", commit.ID, err)
		}
		withoutLines := map[string]bool{}
		for _, file := range commit.Files {
			withoutLines[file.Path] = file.NoLines
		}
		if derived.HidesLinesOutside(withoutLines) {
			return derived, nil
		}
		data, err := json.Marshal(derived)
		if err == nil {
			err = replaceFile(path, data, false)
		}
		if err != nil {
			log.Printf("keeping the hunks of %s: %v", commit.ID, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.recent) >= commitsInMemory {
		clear(c.recent)
	}
	c.recent[path] = derived
	return derived, nil
}
