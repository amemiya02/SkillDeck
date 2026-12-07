//go:build windows

package linker

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const (
	fsctlSetReparsePoint         = 0x000900A4
	fsctlGetReparsePoint         = 0x000900A8
	ioReparseTagMountPoint       = 0xA0000003
	ioReparseTagSymlink          = 0xA000000C
	maximumReparseDataBufferSize = 16 * 1024
)

// DefaultMode returns the preferred unprivileged link mode on Windows (NTFS Directory Junction).
func DefaultMode() Mode {
	return ModeJunction
}

// CreateLink projects src to dst using an unprivileged NTFS Directory Junction on Windows.
// Falls back cleanly to copy mode if src is not a directory, opts.PreferCopy is set,
// or junction creation fails on non-NTFS / unsupported volumes.
// Guardrail: never silently overwrites an unmanaged file, directory, or foreign link.
func CreateLink(src, dst string, opts LinkOptions) (Mode, error) {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return "", fmt.Errorf("resolve source %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return "", fmt.Errorf("resolve destination %s: %w", dst, err)
	}

	srcInfo, err := os.Stat(absSrc)
	if err != nil {
		return "", fmt.Errorf("source path %s unavailable: %w", absSrc, err)
	}

	// Inspect destination state before touching anything.
	if isLink, existingTarget := isManagedLink(absDst); isLink {
		if existingTarget != "" && samePath(existingTarget, absSrc) && !opts.PreferCopy {
			return detectLinkMode(absDst), nil
		}
		return "", &ConflictError{
			Path:           absDst,
			ExistingKind:   "link",
			ExistingTarget: existingTarget,
			Reason:         "destination link points to a different target",
		}
	}

	if info, err := os.Lstat(absDst); err == nil {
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

	// Junctions only support directories. Fall back to copy if requested or non-directory.
	if opts.PreferCopy || !srcInfo.IsDir() {
		if err := CopyDir(absSrc, absDst); err != nil {
			return "", err
		}
		return ModeCopy, nil
	}

	if err := createJunction(absSrc, absDst); err == nil {
		return ModeJunction, nil
	}

	// Fallback to copy mode on volumes that reject NTFS reparse points (FAT32, exFAT, some network mounts).
	if err := CopyDir(absSrc, absDst); err != nil {
		return "", fmt.Errorf("junction failed and copy fallback failed: %w", err)
	}
	return ModeCopy, nil
}

// RemoveLink safely removes a managed junction, symlink, or copy projection on Windows.
// Guardrail: uses RemoveDirectoryW on junctions so target contents are never touched,
// and refuses to delete unmanaged real directories when a junction/symlink was expected.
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

	isLink, existingTarget := isManagedLink(absDst)

	if mode == ModeCopy {
		if isLink {
			return &ConflictError{
				Path:           absDst,
				ExistingKind:   "link",
				ExistingTarget: existingTarget,
				Reason:         "expected copy-managed directory, found junction or symlink",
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

	if !isLink {
		kind := "file"
		if info.IsDir() {
			kind = "dir"
		}
		return &ConflictError{
			Path:         absDst,
			ExistingKind: kind,
			Reason:       "refusing to delete unmanaged non-link path",
		}
	}

	if expectedSrc != "" && existingTarget != "" && !samePath(existingTarget, expectedSrc) {
		return &ConflictError{
			Path:           absDst,
			ExistingKind:   "link",
			ExistingTarget: existingTarget,
			Reason:         "junction/symlink points to a different target than expected",
		}
	}

	// RemoveDirectory deletes only the reparse directory entry itself, never recursing into the target.
	pathPtr, err := windows.UTF16PtrFromString(absDst)
	if err != nil {
		return fmt.Errorf("encode path %s: %w", absDst, err)
	}
	if err := windows.RemoveDirectory(pathPtr); err != nil {
		if remErr := os.Remove(absDst); remErr != nil {
			return fmt.Errorf("remove junction/link %s: %w", absDst, err)
		}
	}
	return nil
}

// InspectLink checks the health of a projection at dst on Windows.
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
	isLink, target := isManagedLink(absDst)
	res.IsLink = isLink

	if expectedMode == ModeCopy {
		if isLink {
			res.ResolvedTarget = target
			res.Status = StatusConflict
			res.Message = "expected copy directory, found link"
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

	if !isLink {
		res.Status = StatusConflict
		res.Message = "unmanaged file or directory exists at link path"
		return res, nil
	}

	res.ResolvedTarget = target
	res.Mode = detectLinkMode(absDst)

	if target == "" {
		res.Status = StatusBroken
		res.Message = "unable to read reparse point target"
		return res, nil
	}
	if _, statErr := os.Stat(absDst); statErr != nil {
		res.Status = StatusBroken
		res.Message = "junction/symlink target does not exist"
		return res, nil
	}
	if expectedSrc != "" && !samePath(target, expectedSrc) {
		res.Status = StatusWrongTarget
		res.Message = fmt.Sprintf("link points to %s instead of %s", target, expectedSrc)
		return res, nil
	}

	res.Status = StatusOK
	return res, nil
}

// ReadLinkTarget returns whether path is a junction/symlink and its resolved target path.
func ReadLinkTarget(path string) (bool, string) {
	return isManagedLink(path)
}

// createJunction creates an unprivileged NTFS Directory Junction at dst pointing to target.
func createJunction(target, dst string) error {
	cleanTarget := strings.TrimPrefix(filepath.Clean(target), `\\?\`)
	substituteName := `\??\` + cleanTarget
	printName := cleanTarget

	subUTF16 := utf16.Encode([]rune(substituteName))
	printUTF16 := utf16.Encode([]rune(printName))

	subByteLen := len(subUTF16) * 2
	printByteLen := len(printUTF16) * 2
	pathBufLen := subByteLen + 2 + printByteLen + 2
	reparseDataLen := 8 + pathBufLen // 4 uint16 fields + PathBuffer

	if 8+reparseDataLen > maximumReparseDataBufferSize {
		return fmt.Errorf("junction target path too long: %s", target)
	}

	buf := make([]byte, 8+reparseDataLen)
	// REPARSE_DATA_BUFFER header
	binary.LittleEndian.PutUint32(buf[0:4], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:6], uint16(reparseDataLen))
	binary.LittleEndian.PutUint16(buf[6:8], 0)

	// MountPointReparseBuffer header
	binary.LittleEndian.PutUint16(buf[8:10], 0)                    // SubstituteNameOffset
	binary.LittleEndian.PutUint16(buf[10:12], uint16(subByteLen))  // SubstituteNameLength
	binary.LittleEndian.PutUint16(buf[12:14], uint16(subByteLen+2)) // PrintNameOffset
	binary.LittleEndian.PutUint16(buf[14:16], uint16(printByteLen)) // PrintNameLength

	// PathBuffer: SubstituteName + NUL + PrintName + NUL
	off := 16
	for _, u := range subUTF16 {
		binary.LittleEndian.PutUint16(buf[off:off+2], u)
		off += 2
	}
	off += 2 // NUL terminator (zero-initialized)
	for _, u := range printUTF16 {
		binary.LittleEndian.PutUint16(buf[off:off+2], u)
		off += 2
	}

	if err := os.Mkdir(dst, 0o755); err != nil {
		return fmt.Errorf("mkdir for junction %s: %w", dst, err)
	}

	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("encode junction path %s: %w", dst, err)
	}

	handle, err := windows.CreateFile(
		dstPtr,
		windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("open junction dir %s: %w", dst, err)
	}

	var bytesReturned uint32
	ioctlErr := windows.DeviceIoControl(
		handle,
		fsctlSetReparsePoint,
		&buf[0],
		uint32(len(buf)),
		nil,
		0,
		&bytesReturned,
		nil,
	)
	_ = windows.CloseHandle(handle)

	if ioctlErr != nil {
		_ = windows.RemoveDirectory(dstPtr)
		return fmt.Errorf("FSCTL_SET_REPARSE_POINT on %s: %w", dst, ioctlErr)
	}
	return nil
}

func isManagedLink(path string) (bool, string) {
	tag, target, err := readReparsePoint(path)
	if err == nil && (tag == ioReparseTagMountPoint || tag == ioReparseTagSymlink) {
		return true, target
	}
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		raw, _ := os.Readlink(path)
		return true, raw
	}
	return false, ""
}

func detectLinkMode(path string) Mode {
	tag, _, err := readReparsePoint(path)
	if err == nil && tag == ioReparseTagMountPoint {
		return ModeJunction
	}
	return ModeSymlink
}

func readReparsePoint(path string) (uint32, string, error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, "", err
	}

	attrs, err := windows.GetFileAttributes(pathPtr)
	if err != nil {
		return 0, "", err
	}
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return 0, "", errors.New("not a reparse point")
	}

	handle, err := windows.CreateFile(
		pathPtr,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return 0, "", err
	}
	defer windows.CloseHandle(handle)

	out := make([]byte, maximumReparseDataBufferSize)
	var bytesReturned uint32
	if err := windows.DeviceIoControl(
		handle,
		fsctlGetReparsePoint,
		nil,
		0,
		&out[0],
		uint32(len(out)),
		&bytesReturned,
		nil,
	); err != nil {
		return 0, "", err
	}
	if bytesReturned < 16 {
		return 0, "", errors.New("truncated reparse buffer")
	}

	tag := binary.LittleEndian.Uint32(out[0:4])
	subOff := int(binary.LittleEndian.Uint16(out[8:10]))
	subLen := int(binary.LittleEndian.Uint16(out[10:12]))
	printOff := int(binary.LittleEndian.Uint16(out[12:14]))
	printLen := int(binary.LittleEndian.Uint16(out[14:16]))

	var pathBufBase int
	switch tag {
	case ioReparseTagMountPoint:
		pathBufBase = 16
	case ioReparseTagSymlink:
		pathBufBase = 20
	default:
		return tag, "", fmt.Errorf("unsupported reparse tag 0x%x", tag)
	}

	decode := func(off, length int) string {
		start := pathBufBase + off
		end := start + length
		if length <= 0 || start < pathBufBase || end > int(bytesReturned) || length%2 != 0 {
			return ""
		}
		u16 := make([]uint16, length/2)
		for i := range u16 {
			u16[i] = binary.LittleEndian.Uint16(out[start+i*2 : start+i*2+2])
		}
		return string(utf16.Decode(u16))
	}

	target := decode(printOff, printLen)
	if target == "" {
		target = decode(subOff, subLen)
	}
	target = strings.TrimPrefix(target, `\??\`)
	target = strings.TrimPrefix(target, `\\?\`)
	if target != "" && !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return tag, filepath.Clean(target), nil
}
