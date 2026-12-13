// Package updater checks GitHub Releases for a newer SkillDeck desktop build, installs it over the
// running executable (or macOS .app bundle) after verifying its SHA-256, and relaunches.
//
// Release contract (produced by .github/workflows/release.yml):
//
//	skilldeck-desktop_<version>_<os>_<arch>.tar.gz   (zip on windows), containing the binary
//	skilldeck-desktop_<version>_<os>_<arch>.tar.gz.sha256
//	SkillDeck_<version>_darwin_<arch>.app.tar.gz     (macOS .app bundle for in-app updates)
//	SkillDeck_<version>_darwin_<arch>.app.tar.gz.sha256
package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Repo is the GitHub repository releases are published to.
const Repo = "amemiya02/SkillDeck"

// BinaryName is the desktop executable inside a release archive (".exe" added on Windows).
const BinaryName = "skilldeck-desktop"

const (
	maxArchiveBytes = 256 << 20
	maxBundleFiles  = 4096
)

// Info describes the latest release relative to the running build.
type Info struct {
	Current     string    `json:"current"`
	Latest      string    `json:"latest"`
	Available   bool      `json:"available"`
	Notes       string    `json:"notes,omitempty"`
	URL         string    `json:"url,omitempty"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	// CanInstall is false when no asset exists for this OS/arch or the running build is a dev build.
	CanInstall  bool `json:"can_install"`
	assetURL    string
	sumURL      string
	assetName   string
	isAppBundle bool
}

// Updater talks to GitHub; fields are overridable for tests.
type Updater struct {
	Current string
	APIBase string // default https://api.github.com
	Client  *http.Client

	// Internal test hooks; zero values use the host OS, running executable, and OS shell refresh.
	goos          string
	goarch        string
	exePath       func() (string, error)
	refreshBundle func(string)
	refreshExe    func(string)
}

// New returns an Updater for the running version.
func New(current string) *Updater {
	return &Updater{Current: current, APIBase: "https://api.github.com", Client: &http.Client{Timeout: 60 * time.Second}}
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// IsDevBuild reports whether v is a local development build (never auto-replaced).
func IsDevBuild(v string) bool {
	return strings.HasSuffix(v, "-dev") || v == "" || v == "dev"
}

// Check fetches the latest published release.
func (u *Updater) Check(ctx context.Context) (*Info, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.APIBase+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("check for updates: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return &Info{Current: u.Current, Latest: u.Current}, nil // no published release yet
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("check for updates: GitHub returned %s", resp.Status)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}

	latest := strings.TrimPrefix(rel.TagName, "v")
	info := &Info{Current: u.Current, Latest: latest, Notes: rel.Body, URL: rel.HTMLURL, PublishedAt: rel.PublishedAt}
	info.Available = Newer(latest, u.Current)

	goos, goarch := u.targetOS(), u.targetArch()
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	wantBin := fmt.Sprintf("%s_%s_%s_%s%s", BinaryName, latest, goos, goarch, ext)
	var wantApp string
	if goos == "darwin" {
		if exe, err := u.resolveExe(); err == nil && appBundlePath(exe) != "" {
			wantApp = fmt.Sprintf("SkillDeck_%s_darwin_%s.app.tar.gz", latest, goarch)
		}
	}

	var binURL, binSumURL, appURL, appSumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case wantBin:
			binURL = a.URL
		case wantBin + ".sha256":
			binSumURL = a.URL
		}
		if wantApp != "" {
			switch a.Name {
			case wantApp:
				appURL = a.URL
			case wantApp + ".sha256":
				appSumURL = a.URL
			}
		}
	}
	if wantApp != "" && appURL != "" && appSumURL != "" {
		info.assetURL, info.sumURL, info.assetName, info.isAppBundle = appURL, appSumURL, wantApp, true
	} else {
		info.assetURL, info.sumURL, info.assetName = binURL, binSumURL, wantBin
	}
	info.CanInstall = info.Available && !IsDevBuild(u.Current) && info.assetURL != "" && info.sumURL != ""
	return info, nil
}

// Install downloads the release for this platform, verifies its checksum and replaces the running
// executable (or enclosing macOS .app bundle). The new build takes effect after Restart.
func (u *Updater) Install(ctx context.Context, info *Info) error {
	if info == nil || !info.CanInstall {
		return errors.New("no installable update for this platform")
	}
	archive, err := u.get(ctx, info.assetURL, maxArchiveBytes)
	if err != nil {
		return err
	}
	sumFile, err := u.get(ctx, info.sumURL, 4096)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(sumFile))
	if len(fields) == 0 {
		return errors.New("empty checksum file")
	}
	got := sha256.Sum256(archive)
	if !strings.EqualFold(fields[0], hex.EncodeToString(got[:])) {
		return fmt.Errorf("checksum mismatch for %s; update aborted", info.assetName)
	}

	exe, err := u.resolveExe()
	if err != nil {
		return err
	}
	if info.isAppBundle {
		bundleDir := appBundlePath(exe)
		if bundleDir == "" {
			return fmt.Errorf("app bundle update selected for non-bundle executable %s", exe)
		}
		if err := replaceAppBundle(bundleDir, archive); err != nil {
			return err
		}
		if u.refreshBundle != nil {
			u.refreshBundle(bundleDir)
		} else {
			refreshMacAppBundle(bundleDir)
		}
		return nil
	}

	bin, err := extractBinary(archive, strings.HasSuffix(info.assetName, ".zip"))
	if err != nil {
		return err
	}
	if err := replaceExecutable(exe, bin); err != nil {
		return err
	}
	if u.refreshExe != nil {
		u.refreshExe(exe)
	} else if u.exePath == nil {
		refreshWindowsShellIcon(exe)
	}
	return nil
}

// Restart launches the (updated) executable or macOS .app bundle with the current arguments; the
// caller then quits.
func Restart() error {
	exe, err := executablePath()
	if err != nil {
		return err
	}
	cmd := restartCommand(runtime.GOOS, exe, os.Args[1:])
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Start()
}

func restartCommand(goos, exe string, args []string) *exec.Cmd {
	if goos == "darwin" {
		if bundle := appBundlePath(exe); bundle != "" {
			openArgs := []string{"-n", bundle}
			if extra := filteredRestartArgs(args); len(extra) > 0 {
				openArgs = append(openArgs, "--args")
				openArgs = append(openArgs, extra...)
			}
			return exec.Command("/usr/bin/open", openArgs...)
		}
	}
	return exec.Command(exe, args...)
}

func filteredRestartArgs(args []string) []string {
	var out []string
	for _, a := range args {
		// LaunchServices passes a process serial number (-psn_0_...) when launching an .app bundle.
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (u *Updater) targetOS() string {
	if u.goos != "" {
		return u.goos
	}
	return runtime.GOOS
}

func (u *Updater) targetArch() string {
	if u.goarch != "" {
		return u.goarch
	}
	return runtime.GOARCH
}

func (u *Updater) resolveExe() (string, error) {
	if u.exePath != nil {
		return u.exePath()
	}
	return executablePath()
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download %s exceeds %d bytes", url, limit)
	}
	return data, nil
}

func binaryFileName() string {
	if runtime.GOOS == "windows" {
		return BinaryName + ".exe"
	}
	return BinaryName
}

func extractBinary(archive []byte, isZip bool) ([]byte, error) {
	name := binaryFileName()
	if isZip {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("open zip: %w", err)
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == name && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, maxArchiveBytes))
			}
		}
		return nil, fmt.Errorf("%s not found in archive", name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("open gzip: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in archive", name)
		}
		if err != nil {
			return nil, fmt.Errorf("read tar: %w", err)
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == name {
			return io.ReadAll(io.LimitReader(tr, maxArchiveBytes))
		}
	}
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate running executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// replaceExecutable writes bin next to exe and renames it into place. A running binary can be
// renamed but not overwritten on Windows, so the old one is moved aside to <exe>.old first.
func replaceExecutable(exe string, bin []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".skilldeck-update-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s (is it writable?): %w", exe, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(bin); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return err
	}
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("move current executable aside: %w", err)
	}
	if err := os.Rename(tmpName, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("install new executable (rolled back): %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Remove(old)
	}
	return nil
}

// appBundlePath returns the enclosing *.app directory if exe lives inside a standard macOS bundle
// (<Name>.app/Contents/MacOS/<executable>), or "" otherwise.
func appBundlePath(exe string) string {
	if exe == "" {
		return ""
	}
	macosDir := filepath.Dir(exe)
	if filepath.Base(macosDir) != "MacOS" {
		return ""
	}
	contentsDir := filepath.Dir(macosDir)
	if filepath.Base(contentsDir) != "Contents" {
		return ""
	}
	bundleDir := filepath.Dir(contentsDir)
	base := filepath.Base(bundleDir)
	if !strings.HasSuffix(base, ".app") || base == ".app" {
		return ""
	}
	return bundleDir
}

// replaceAppBundle extracts a .app bundle from archive next to bundleDir and atomically swaps it in.
func replaceAppBundle(bundleDir string, archive []byte) error {
	parent := filepath.Dir(bundleDir)
	stageDir, err := os.MkdirTemp(parent, ".skilldeck-update-*")
	if err != nil {
		return fmt.Errorf("cannot write in %s (is it writable?): %w", parent, err)
	}
	defer os.RemoveAll(stageDir)

	newBundle, err := extractAppBundle(archive, stageDir)
	if err != nil {
		return err
	}

	oldBundle := filepath.Join(parent, "."+filepath.Base(bundleDir)+".old")
	_ = os.RemoveAll(oldBundle)
	if err := os.Rename(bundleDir, oldBundle); err != nil {
		return fmt.Errorf("move current app bundle aside: %w", err)
	}
	if err := os.Rename(newBundle, bundleDir); err != nil {
		_ = os.Rename(oldBundle, bundleDir)
		return fmt.Errorf("install new app bundle (rolled back): %w", err)
	}
	_ = os.RemoveAll(oldBundle)

	now := time.Now()
	_ = os.Chtimes(bundleDir, now, now)
	_ = os.Chtimes(filepath.Join(bundleDir, "Contents", "Info.plist"), now, now)
	return nil
}

// extractAppBundle safely unpacks a single top-level *.app directory from a .tar.gz archive into
// destDir, enforcing path-containment, symlink-escape, file-count, and byte limits.
func extractAppBundle(archive []byte, destDir string) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", fmt.Errorf("open gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var (
		bundleName     string
		bundleRoot     string
		evalBundleRoot string
		fileCount      int
		totalBytes     int64
		sawExec        bool
		execMode       os.FileMode
	)
	ensureWithinBundle := func(dir string) (string, error) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		evalDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", err
		}
		if evalDir != evalBundleRoot && !strings.HasPrefix(evalDir, evalBundleRoot+string(os.PathSeparator)) {
			return "", fmt.Errorf("path escapes app bundle via symlink: %s", dir)
		}
		return evalDir, nil
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read tar: %w", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeXHeader {
			continue
		}

		raw := strings.ReplaceAll(h.Name, "\\", "/")
		for _, seg := range strings.Split(raw, "/") {
			if seg == ".." {
				return "", fmt.Errorf("invalid path in app bundle archive: %s", h.Name)
			}
		}
		clean := path.Clean(strings.TrimPrefix(raw, "./"))
		if clean == "." || clean == "" {
			continue
		}
		if strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") {
			return "", fmt.Errorf("invalid path in app bundle archive: %s", h.Name)
		}

		top := strings.SplitN(clean, "/", 2)[0]
		if !strings.HasSuffix(top, ".app") || top == ".app" {
			return "", fmt.Errorf("unexpected top-level entry %q in app bundle archive", top)
		}
		if bundleName == "" {
			bundleName = top
			bundleRoot = filepath.Join(destDir, bundleName)
			if err := os.MkdirAll(bundleRoot, 0o755); err != nil {
				return "", fmt.Errorf("create bundle root %s: %w", bundleName, err)
			}
			evalBundleRoot, err = filepath.EvalSymlinks(bundleRoot)
			if err != nil {
				return "", fmt.Errorf("resolve bundle root %s: %w", bundleName, err)
			}
		} else if top != bundleName {
			return "", fmt.Errorf("multiple top-level entries in app bundle archive: %q and %q", bundleName, top)
		}

		fileCount++
		if fileCount > maxBundleFiles {
			return "", fmt.Errorf("app bundle archive exceeds %d entries", maxBundleFiles)
		}

		target := filepath.Join(destDir, filepath.FromSlash(clean))
		if target != bundleRoot && !strings.HasPrefix(target, bundleRoot+string(os.PathSeparator)) {
			return "", fmt.Errorf("entry escapes app bundle: %s", h.Name)
		}

		switch h.Typeflag {
		case tar.TypeDir:
			if target != bundleRoot {
				if _, err := ensureWithinBundle(filepath.Dir(target)); err != nil {
					return "", fmt.Errorf("create directory %s: %w", clean, err)
				}
			}
			mode := os.FileMode(h.Mode) & 0o777
			if mode == 0 {
				mode = 0o755
			}
			if err := os.MkdirAll(target, mode|0o700); err != nil {
				return "", fmt.Errorf("create directory %s: %w", clean, err)
			}
		case tar.TypeReg, tar.TypeRegA:
			if h.Size < 0 {
				return "", fmt.Errorf("negative file size for %s", clean)
			}
			if _, err := ensureWithinBundle(filepath.Dir(target)); err != nil {
				return "", fmt.Errorf("create parent directory for %s: %w", clean, err)
			}
			if fi, err := os.Lstat(target); err == nil && fi.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("refusing to overwrite symlink %s", clean)
			}
			remaining := maxArchiveBytes - totalBytes
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return "", fmt.Errorf("create file %s: %w", clean, err)
			}
			n, copyErr := io.Copy(f, io.LimitReader(tr, remaining+1))
			closeErr := f.Close()
			if copyErr != nil {
				return "", fmt.Errorf("extract file %s: %w", clean, copyErr)
			}
			if closeErr != nil {
				return "", fmt.Errorf("close file %s: %w", clean, closeErr)
			}
			if n > remaining {
				return "", fmt.Errorf("app bundle archive exceeds %d bytes", maxArchiveBytes)
			}
			totalBytes += n

			mode := os.FileMode(h.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			if err := os.Chmod(target, mode); err != nil {
				return "", fmt.Errorf("chmod %s: %w", clean, err)
			}
			if clean == bundleName+"/Contents/MacOS/"+BinaryName {
				sawExec = true
				execMode = mode
			}
		case tar.TypeSymlink:
			if h.Linkname == "" || strings.HasPrefix(h.Linkname, "/") || filepath.IsAbs(h.Linkname) {
				return "", fmt.Errorf("app bundle symlink has invalid target: %s -> %s", h.Name, h.Linkname)
			}
			evalParent, err := ensureWithinBundle(filepath.Dir(target))
			if err != nil {
				return "", fmt.Errorf("create parent directory for symlink %s: %w", clean, err)
			}
			resolved := filepath.Clean(filepath.Join(evalParent, filepath.FromSlash(h.Linkname)))
			if resolved != evalBundleRoot && !strings.HasPrefix(resolved, evalBundleRoot+string(os.PathSeparator)) {
				return "", fmt.Errorf("app bundle symlink escapes bundle: %s -> %s", h.Name, h.Linkname)
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return "", fmt.Errorf("create symlink %s: %w", clean, err)
			}
		default:
			return "", fmt.Errorf("unsupported entry type %d for %s in app bundle archive", h.Typeflag, clean)
		}
	}

	if bundleRoot == "" {
		return "", errors.New("no .app bundle found in archive")
	}
	plistInfo, err := os.Lstat(filepath.Join(bundleRoot, "Contents", "Info.plist"))
	if err != nil || !plistInfo.Mode().IsRegular() {
		return "", errors.New("app bundle archive is missing Contents/Info.plist")
	}
	execInfo, err := os.Lstat(filepath.Join(bundleRoot, "Contents", "MacOS", BinaryName))
	if err != nil || !execInfo.Mode().IsRegular() || !sawExec || execMode&0o100 == 0 {
		return "", fmt.Errorf("app bundle archive is missing executable Contents/MacOS/%s", BinaryName)
	}
	return bundleRoot, nil
}

// refreshMacAppBundle nudges Finder/Spotlight/LaunchServices to reload the updated bundle's
// icon.icns and Info.plist metadata. Errors are ignored because the update itself has already succeeded.
func refreshMacAppBundle(bundleDir string) {
	now := time.Now()
	_ = os.Chtimes(bundleDir, now, now)
	_ = os.Chtimes(filepath.Join(bundleDir, "Contents", "Info.plist"), now, now)
	if runtime.GOOS != "darwin" {
		return
	}
	const lsregister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
	if _, err := os.Stat(lsregister); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, lsregister, "-f", bundleDir).Run()
}

// Newer reports whether version a is newer than b (semver, optional "v", pre-release < release).
// Unparseable versions are never newer.
func Newer(a, b string) bool {
	pa, okA := parse(a)
	pb, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa.nums[i] != pb.nums[i] {
			return pa.nums[i] > pb.nums[i]
		}
	}
	switch {
	case pa.pre == pb.pre:
		return false
	case pa.pre == "":
		return true
	case pb.pre == "":
		return false
	default:
		return pa.pre > pb.pre // ponytail: lexical pre-release order; full semver rules if we ship rc.10+
	}
}

type version struct {
	nums [3]int
	pre  string
}

func parse(s string) (version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var v version
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s, v.pre = s[:i], s[i+1:]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.nums[i] = n
	}
	return v, true
}
