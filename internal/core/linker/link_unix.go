//go:build !windows

package linker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultMode returns the preferred native link mode on Unix platforms.
func DefaultMode() Mode {
	return ModeSymlink
}

// CreateLink projects src to dst using a symlink (or copy if opts.PreferCopy is set).
// Guardrail: never silently overwrites a real unmanaged file, directory, or foreign link.
func CreateLink(src, dst string, opts LinkOptions) (Mode, error) {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return "", fmt.Errorf("resolve source %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return "", fmt.Errorf("resolve destination %s: %w", dst, err)
	}

	if _, err := os.Stat(absSrc); err != nil {
		return "", fmt.Errorf("source path %s unavailable: %w", absSrc, err)
	}

	if info, err := os.Lstat(absDst); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			existingTarget, readErr := readResolvedLink(absDst)
			if readErr == nil && samePath(existingTarget, absSrc) && !opts.PreferCopy {
				return ModeSymlink, nil
			}
			return "", &ConflictError{
				Path:           absDst,
				ExistingKind:   "link",
				ExistingTarget: existingTarget,
				Reason:         "destination symlink points to a different target",
			}
		}
		kind := "file"
		if info.IsDir() {
			kind = "dir"
		}
		return "", &ConflictError{
			Path:         absDst,
			ExistingKind: kind,
			Reason:       "destination already exists as an unmanaged path; adopt or remove it explicitly first",
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect destination %s: %w", absDst, err)
	}

	if err := os.MkdirAll(filepath.Dir(absDst), 0o755); err != nil {
		return "", fmt.Errorf("create target parent %s: %w", filepath.Dir(absDst), err)
	}

	if opts.PreferCopy {
		if err := CopyDir(absSrc, absDst); err != nil {
			return "", err
		}
		return ModeCopy, nil
	}

	if err := os.Symlink(absSrc, absDst); err != nil {
		return "", fmt.Errorf("create symlink %s -> %s: %w", absDst, absSrc, err)
	}
	return ModeSymlink, nil
}

// RemoveLink safely removes a managed projection at dst.
// Guardrail: refuses to delete an unmanaged real directory when a symlink was expected,
// or a symlink pointing to a different skill.
func RemoveLink(dst string, mode Mode, expectedSrc string) error {
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve destination %s: %w", dst, err)
	}

	info, err := os.Lstat(absDst)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect destination %s: %w", absDst, err)
	}

	isSym := info.Mode()&os.ModeSymlink != 0

	if mode == ModeCopy {
		if isSym {
			target, _ := readResolvedLink(absDst)
			return &ConflictError{
				Path:           absDst,
				ExistingKind:   "link",
				ExistingTarget: target,
				Reason:         "expected copy-managed directory, found symlink",
			}
		}
		if !info.IsDir() {
			return &ConflictError{
				Path:         absDst,
				ExistingKind: "file",
				Reason:       "expected copy-managed directory, found regular file",
			}
		}
		return os.RemoveAll(absDst)
	}

	// Expected symlink mode.
	if !isSym {
		kind := "file"
		if info.IsDir() {
			kind = "dir"
		}
		return &ConflictError{
			Path:         absDst,
			ExistingKind: kind,
			Reason:       "refusing to delete unmanaged non-symlink path",
		}
	}

	if expectedSrc != "" {
		existingTarget, readErr := readResolvedLink(absDst)
		if readErr == nil && !samePath(existingTarget, expectedSrc) {
			return &ConflictError{
				Path:           absDst,
				ExistingKind:   "link",
				ExistingTarget: existingTarget,
				Reason:         "symlink points to a different target than expected",
			}
		}
	}

	if err := os.Remove(absDst); err != nil {
		return fmt.Errorf("remove symlink %s: %w", absDst, err)
	}
	return nil
}

// InspectLink checks the health of a projection at dst against expectedSrc, mode, and hash.
func InspectLink(dst, expectedSrc string, expectedMode Mode, expectedHash string) (LinkInfo, error) {
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return LinkInfo{}, fmt.Errorf("resolve destination %s: %w", dst, err)
	}

	res := LinkInfo{
		Path:           absDst,
		ExpectedTarget: expectedSrc,
		Mode:           expectedMode,
		ExpectedHash:   expectedHash,
	}

	info, err := os.Lstat(absDst)
	if errors.Is(err, os.ErrNotExist) {
		res.Status = StatusMissing
		res.Message = "projection path does not exist"
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("lstat %s: %w", absDst, err)
	}

	res.Exists = true
	res.IsDir = info.IsDir()
	res.IsLink = info.Mode()&os.ModeSymlink != 0

	if expectedMode == ModeCopy {
		if res.IsLink {
			target, _ := readResolvedLink(absDst)
			res.ResolvedTarget = target
			res.Status = StatusConflict
			res.Message = "expected copy directory, found symlink"
			return res, nil
		}
		if !res.IsDir {
			res.Status = StatusConflict
			res.Message = "expected copy directory, found regular file"
			return res, nil
		}
		currentHash, hashErr := HashDir(absDst)
		if hashErr != nil {
			res.Status = StatusBroken
			res.Message = fmt.Sprintf("unable to hash copy directory: %v", hashErr)
			return res, nil
		}
		res.CurrentHash = currentHash
		if expectedHash != "" && currentHash != expectedHash {
			res.Status = StatusDrift
			res.Message = "copied directory differs from canonical store"
			return res, nil
		}
		res.Status = StatusOK
		return res, nil
	}

	// Expected symlink.
	if !res.IsLink {
		res.Status = StatusConflict
		res.Message = "unmanaged file or directory exists at link path"
		return res, nil
	}

	target, err := readResolvedLink(absDst)
	if err != nil {
		res.Status = StatusBroken
		res.Message = fmt.Sprintf("unreadable symlink: %v", err)
		return res, nil
	}
	res.ResolvedTarget = target

	if _, statErr := os.Stat(absDst); statErr != nil {
		res.Status = StatusBroken
		res.Message = "symlink target does not exist"
		return res, nil
	}

	if expectedSrc != "" && !samePath(target, expectedSrc) {
		res.Status = StatusWrongTarget
		res.Message = fmt.Sprintf("symlink points to %s instead of %s", target, expectedSrc)
		return res, nil
	}

	res.Status = StatusOK
	return res, nil
}

// ReadLinkTarget returns whether path is a link and its resolved target path.
func ReadLinkTarget(path string) (bool, string) {
	return isManagedLink(path)
}

func isManagedLink(path string) (bool, string) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return false, ""
	}
	target, err := readResolvedLink(path)
	if err != nil {
		raw, _ := os.Readlink(path)
		return true, raw
	}
	return true, target
}

func readResolvedLink(linkPath string) (string, error) {
	raw, err := os.Readlink(linkPath)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(filepath.Dir(linkPath), raw)
	}
	return filepath.Clean(raw), nil
}
