// Package updater checks GitHub Releases for a newer SkillDeck desktop build, installs it over the
// running executable after verifying its SHA-256, and relaunches.
//
// Release contract (produced by .github/workflows/release.yml):
//
//	skilldeck-desktop_<version>_<os>_<arch>.tar.gz   (zip on windows), containing the binary
//	skilldeck-desktop_<version>_<os>_<arch>.tar.gz.sha256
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

const maxArchiveBytes = 256 << 20

// Info describes the latest release relative to the running build.
type Info struct {
	Current     string    `json:"current"`
	Latest      string    `json:"latest"`
	Available   bool      `json:"available"`
	Notes       string    `json:"notes,omitempty"`
	URL         string    `json:"url,omitempty"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	// CanInstall is false when no asset exists for this OS/arch or the running build is a dev build.
	CanInstall bool `json:"can_install"`
	assetURL   string
	sumURL     string
	assetName  string
}

// Updater talks to GitHub; fields are overridable for tests.
type Updater struct {
	Current string
	APIBase string // default https://api.github.com
	Client  *http.Client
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

	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	want := fmt.Sprintf("%s_%s_%s_%s%s", BinaryName, latest, runtime.GOOS, runtime.GOARCH, ext)
	for _, a := range rel.Assets {
		switch a.Name {
		case want:
			info.assetURL, info.assetName = a.URL, a.Name
		case want + ".sha256":
			info.sumURL = a.URL
		}
	}
	info.CanInstall = info.Available && !IsDevBuild(u.Current) && info.assetURL != "" && info.sumURL != ""
	return info, nil
}

// Install downloads the release for this platform, verifies its checksum and replaces the running
// executable. The new build takes effect after Restart.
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

	bin, err := extractBinary(archive, strings.HasSuffix(info.assetName, ".zip"))
	if err != nil {
		return err
	}
	exe, err := executablePath()
	if err != nil {
		return err
	}
	return replaceExecutable(exe, bin)
}

// Restart launches the (updated) executable with the current arguments; the caller then quits.
func Restart() error {
	exe, err := executablePath()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Start()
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
