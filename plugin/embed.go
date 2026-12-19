// Package plugin embeds the Claude Code plugin assets and materializes them by content hash.
package plugin

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

//go:embed all:.claude-plugin all:agents all:skills
var files embed.FS

// Embedded returns the embedded plugin filesystem.
func Embedded() embed.FS {
	return files
}

// Materialize writes the embedded plugin to root/<skill_version> and returns that
// directory. An existing directory whose content hashes to the same version is
// left untouched; anything else at that path is replaced.
func Materialize(root string) (dir string, err error) {
	version, err := digest(files)
	if err != nil {
		return "", fmt.Errorf("hash embedded plugin: %w", err)
	}
	dir = filepath.Join(root, version)
	if intact(dir, version) {
		return dir, nil
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", fmt.Errorf("create plugin root: %w", err)
	}
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return "", fmt.Errorf("create temporary plugin dir: %w", err)
	}
	if err := writeTree(tmp); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	// RemoveAll unlinks a symlink at dir without following it.
	if err := os.RemoveAll(dir); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("remove stale plugin dir %s: %w", dir, err)
	}
	if err := os.Rename(tmp, dir); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("install plugin dir %s: %w", dir, err)
	}
	return dir, nil
}

// digest returns the first 12 hex characters of a SHA-256 over every regular file
// in fsys, visited in lexical order. Each file contributes its slash-separated path,
// a NUL, its length in decimal followed by a NUL, and its bytes. Non-regular entries
// make the digest fail, so a symlink on disk never hashes like a regular file.
func digest(fsys fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file", p)
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write([]byte(strconv.Itoa(len(data))))
		h.Write([]byte{0})
		h.Write(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

// intact reports whether dir is a real directory whose content hashes to version.
// A symlink, a file, a missing path or any read error counts as not intact.
func intact(dir, version string) bool {
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() {
		return false
	}
	got, err := digest(os.DirFS(dir))
	return err == nil && got == version
}

// writeTree copies every embedded file into dst, which must already exist. Modes
// are set explicitly so the umask cannot narrow them: directories 0755, files 0644.
func writeTree(dst string) error {
	if err := os.Chmod(dst, 0755); err != nil {
		return fmt.Errorf("chmod plugin dir: %w", err)
	}
	return fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			if err := os.Mkdir(target, 0755); err != nil {
				return fmt.Errorf("create plugin dir %s: %w", p, err)
			}
			if err := os.Chmod(target, 0755); err != nil {
				return fmt.Errorf("chmod plugin dir %s: %w", p, err)
			}
			return nil
		}
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", p, err)
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return fmt.Errorf("write plugin file %s: %w", p, err)
		}
		if err := os.Chmod(target, 0644); err != nil {
			return fmt.Errorf("chmod plugin file %s: %w", p, err)
		}
		return nil
	})
}
