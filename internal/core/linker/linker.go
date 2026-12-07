package linker

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Mode describes how a skill directory is projected to a target path.
type Mode string

const (
	ModeAuto     Mode = "auto"
	ModeSymlink  Mode = "symlink"
	ModeJunction Mode = "junction"
	ModeCopy     Mode = "copy"
)

// Status describes the verified on-disk health of a projection link.
type Status string

const (
	StatusOK          Status = "ok"
	StatusMissing     Status = "missing"
	StatusBroken      Status = "broken"
	StatusConflict    Status = "conflict"
	StatusDrift       Status = "drift"
	StatusWrongTarget Status = "wrong_target"
)

// LinkOptions configures link creation behavior.
type LinkOptions struct {
	PreferCopy bool
}

// LinkInfo describes the on-disk state of a projection path.
type LinkInfo struct {
	Path           string `json:"path"`
	ExpectedTarget string `json:"expected_target"`
	ResolvedTarget string `json:"resolved_target,omitempty"`
	Mode           Mode   `json:"mode"`
	Status         Status `json:"status"`
	Exists         bool   `json:"exists"`
	IsLink         bool   `json:"is_link"`
	IsDir          bool   `json:"is_dir"`
	CurrentHash    string `json:"current_hash,omitempty"`
	ExpectedHash   string `json:"expected_hash,omitempty"`
	Message        string `json:"message,omitempty"`
}

// ConflictError is returned whenever a destructive guardrail prevents overwriting
// or deleting an unmanaged file, directory, or foreign link.
type ConflictError struct {
	Path           string `json:"path"`
	ExistingKind   string `json:"existing_kind"` // "dir" | "file" | "link"
	ExistingTarget string `json:"existing_target,omitempty"`
	Reason         string `json:"reason"`
}

func (e *ConflictError) Error() string {
	if e.ExistingTarget != "" {
		return fmt.Sprintf("path conflict at %s (%s -> %s): %s", e.Path, e.ExistingKind, e.ExistingTarget, e.Reason)
	}
	return fmt.Sprintf("path conflict at %s (%s): %s", e.Path, e.ExistingKind, e.Reason)
}

// IsConflict reports whether err is or wraps a *ConflictError.
func IsConflict(err error) bool {
	var ce *ConflictError
	return errors.As(err, &ce)
}

// HashDir calculates a deterministic SHA-256 hash over a skill directory tree.
// Metadata noise like .git and .DS_Store are excluded so hashes stay stable across platforms.
func HashDir(dir string) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("abs dir %s: %w", dir, err)
	}

	type entry struct {
		rel  string
		full string
		mode fs.FileMode
	}

	var entries []entry
	err = filepath.WalkDir(absDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == absDir {
			return nil
		}
		name := d.Name()
		if name == ".git" || name == ".DS_Store" || name == "Thumbs.db" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(absDir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entries = append(entries, entry{
			rel:  filepath.ToSlash(rel),
			full: path,
			mode: info.Mode(),
		})
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk %s: %w", absDir, err)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].rel < entries[j].rel
	})

	h := sha256.New()
	for _, e := range entries {
		switch {
		case e.mode.IsDir():
			fmt.Fprintf(h, "D:%s\n", e.rel)
		case e.mode&os.ModeSymlink != 0:
			target, err := os.Readlink(e.full)
			if err != nil {
				return "", fmt.Errorf("readlink %s: %w", e.full, err)
			}
			fmt.Fprintf(h, "L:%s:%s\n", e.rel, filepath.ToSlash(target))
		case e.mode.IsRegular():
			execBit := 0
			if e.mode&0o111 != 0 {
				execBit = 1
			}
			f, err := os.Open(e.full)
			if err != nil {
				return "", fmt.Errorf("open %s: %w", e.full, err)
			}
			info, err := f.Stat()
			if err != nil {
				_ = f.Close()
				return "", fmt.Errorf("stat %s: %w", e.full, err)
			}
			fmt.Fprintf(h, "F:%s:%d:%d\n", e.rel, execBit, info.Size())
			if _, err := io.Copy(h, f); err != nil {
				_ = f.Close()
				return "", fmt.Errorf("hash %s: %w", e.full, err)
			}
			_ = f.Close()
			_, _ = h.Write([]byte{'\n'})
		}
	}

	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// CopyDir recursively copies a directory tree from src to dst via an atomic staging sibling.
// Refuses to overwrite an existing dst.
func CopyDir(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("resolve src %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve dst %s: %w", dst, err)
	}

	if _, err := os.Lstat(absDst); err == nil {
		return &ConflictError{
			Path:         absDst,
			ExistingKind: classifyPath(absDst),
			Reason:       "destination already exists",
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat dst %s: %w", absDst, err)
	}

	parent := filepath.Dir(absDst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create parent %s: %w", parent, err)
	}

	staging, err := os.MkdirTemp(parent, ".skilldeck-copy-*")
	if err != nil {
		return fmt.Errorf("create staging dir: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()

	if err := copyDirContents(absSrc, staging); err != nil {
		return err
	}

	if err := os.Rename(staging, absDst); err != nil {
		return fmt.Errorf("finalize copy %s -> %s: %w", staging, absDst, err)
	}
	cleanup = false
	return nil
}

// ReplaceCopyDir atomically refreshes an already copy-managed destination directory from src.
// Guardrail: refuses if dst is a symlink/junction rather than a real directory.
func ReplaceCopyDir(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("resolve src %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve dst %s: %w", dst, err)
	}

	if isLink, target := isManagedLink(absDst); isLink {
		return &ConflictError{
			Path:           absDst,
			ExistingKind:   "link",
			ExistingTarget: target,
			Reason:         "expected a copy-managed directory, found a link",
		}
	}

	parent := filepath.Dir(absDst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create parent %s: %w", parent, err)
	}

	staging, err := os.MkdirTemp(parent, ".skilldeck-sync-*")
	if err != nil {
		return fmt.Errorf("create staging dir: %w", err)
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(staging)
		}
	}()

	if err := copyDirContents(absSrc, staging); err != nil {
		return err
	}

	backup := absDst + ".skilldeck-bak"
	_ = os.RemoveAll(backup)
	hadOld := false
	if _, err := os.Lstat(absDst); err == nil {
		if err := os.Rename(absDst, backup); err != nil {
			return fmt.Errorf("stage existing copy %s: %w", absDst, err)
		}
		hadOld = true
	}

	if err := os.Rename(staging, absDst); err != nil {
		if hadOld {
			_ = os.Rename(backup, absDst)
		}
		return fmt.Errorf("swap copy dir %s: %w", absDst, err)
	}
	cleanupStaging = false
	if hadOld {
		_ = os.RemoveAll(backup)
	}
	return nil
}

// SafeMoveDir atomically moves src to dst, falling back to verified copy + delete across volumes.
// Guardrail: never overwrites an existing dst.
func SafeMoveDir(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("resolve src %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve dst %s: %w", dst, err)
	}

	if samePath(absSrc, absDst) {
		return nil
	}

	if _, err := os.Lstat(absDst); err == nil {
		return &ConflictError{
			Path:         absDst,
			ExistingKind: classifyPath(absDst),
			Reason:       "target store directory already exists",
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat dst %s: %w", absDst, err)
	}

	if err := os.MkdirAll(filepath.Dir(absDst), 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	if err := os.Rename(absSrc, absDst); err == nil {
		return nil
	}

	// Cross-device fallback: copy, verify content hash matches, then remove src.
	srcHash, err := HashDir(absSrc)
	if err != nil {
		return fmt.Errorf("hash src before cross-device move: %w", err)
	}
	if err := CopyDir(absSrc, absDst); err != nil {
		return fmt.Errorf("cross-device copy %s -> %s: %w", absSrc, absDst, err)
	}
	dstHash, err := HashDir(absDst)
	if err != nil || dstHash != srcHash {
		_ = os.RemoveAll(absDst)
		return fmt.Errorf("cross-device move integrity mismatch (src=%s dst=%s err=%v)", srcHash, dstHash, err)
	}
	if err := os.RemoveAll(absSrc); err != nil {
		return fmt.Errorf("cleanup src after cross-device move %s: %w", absSrc, err)
	}
	return nil
}

func copyDirContents(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == src {
			return nil
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()

		switch {
		case mode.IsDir():
			return os.MkdirAll(target, mode.Perm()|0o700)
		case mode&os.ModeSymlink != 0:
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			// Guardrail: resolve symlinks inside skill dir only if they stay inside src,
			// otherwise materialize regular file or preserve relative symlink cleanly.
			if filepath.IsAbs(linkTarget) {
				if resolved, err := filepath.EvalSymlinks(path); err == nil {
					if fi, err := os.Stat(resolved); err == nil && fi.Mode().IsRegular() {
						return copyFile(resolved, target, fi.Mode().Perm())
					}
				}
			}
			return os.Symlink(linkTarget, target)
		case mode.IsRegular():
			return copyFile(path, target, mode.Perm())
		default:
			return nil
		}
	})
}

func copyFile(src, dst string, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func classifyPath(p string) string {
	if isLink, _ := isManagedLink(p); isLink {
		return "link"
	}
	info, err := os.Lstat(p)
	if err != nil {
		return "unknown"
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "link"
	}
	if info.IsDir() {
		return "dir"
	}
	return "file"
}

func normalizeComparePath(p string) string {
	clean := filepath.Clean(p)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	if eval, err := filepath.EvalSymlinks(clean); err == nil {
		clean = eval
	}
	return clean
}

func samePath(a, b string) bool {
	na := normalizeComparePath(a)
	nb := normalizeComparePath(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(na, nb)
	}
	return na == nb
}
