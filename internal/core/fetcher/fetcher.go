package fetcher

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

const (
	maxExtractBytes = 100 << 20 // 100 MiB safety cap
	maxExtractFiles = 5000
	maxScanEntries  = 250000 // header cap when filtering a monorepo tarball to a subpath
)

// SourceKind classifies the parsed input location.
type SourceKind string

const (
	SourceKindLocal  SourceKind = "local"
	SourceKindGitHub SourceKind = "github"
	SourceKindGit    SourceKind = "git"
)

// SourceSpec is the normalized representation of a remote or local skill source.
type SourceSpec struct {
	Raw        string     `json:"raw"`
	Kind       SourceKind `json:"kind"`
	Owner      string     `json:"owner,omitempty"`
	Repo       string     `json:"repo,omitempty"`
	Ref        string     `json:"ref,omitempty"`
	Subpath    string     `json:"subpath,omitempty"`
	CloneURL   string     `json:"clone_url,omitempty"`
	LocalPath  string     `json:"local_path,omitempty"`
	DisplayURL string     `json:"display_url,omitempty"`
}

// CandidateSkill represents one discovered skill inside a fetched source.
type CandidateSkill struct {
	ID               string                   `json:"id"`
	Name             string                   `json:"name"`
	Description      string                   `json:"description,omitempty"`
	RelPath          string                   `json:"rel_path"`
	SourceDir        string                   `json:"-"`
	AlreadyInstalled bool                     `json:"already_installed"`
	Issues           []parser.ValidationIssue `json:"issues"`
}

// FetchPreview holds the staged source and discovered candidate skills before installation.
type FetchPreview struct {
	Spec       SourceSpec       `json:"spec"`
	Candidates []CandidateSkill `json:"candidates"`
	Method     string           `json:"method"` // "local" | "http-tarball" | "git-cli"
	tempDir    string
}

// Cleanup removes any temporary extraction directory associated with the preview.
func (p *FetchPreview) Cleanup() {
	if p != nil && p.tempDir != "" {
		_ = os.RemoveAll(p.tempDir)
		p.tempDir = ""
	}
}

// Options allows configuring HTTP client, codeload endpoint (for tests), and git binary.
type Options struct {
	HTTPClient      *http.Client
	CodeloadBaseURL string // defaults to "https://codeload.github.com"
	GitBinary       string // defaults to "git"
	Timeout         time.Duration
}

// Fetcher resolves and fetches skills from GitHub, arbitrary Git repos, or local directories.
// Pure Go with zero CGO: uses HTTP tarballs for public GitHub repos and shells out to `git` for private repos.
type Fetcher struct {
	httpClient      *http.Client
	codeloadBaseURL string
	gitBinary       string
	timeout         time.Duration
}

// New creates a Fetcher with sensible defaults.
func New(opts Options) *Fetcher {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	base := strings.TrimRight(opts.CodeloadBaseURL, "/")
	if base == "" {
		base = "https://codeload.github.com"
	}
	gitBin := opts.GitBinary
	if gitBin == "" {
		gitBin = "git"
	}
	return &Fetcher{
		httpClient:      client,
		codeloadBaseURL: base,
		gitBinary:       gitBin,
		timeout:         timeout,
	}
}

var shorthandRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/.*)?$`)

// ParseSource parses a GitHub URL, subdirectory tree URL, git URL, shorthand owner/repo, or local path.
func ParseSource(raw string) (SourceSpec, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return SourceSpec{}, errors.New("source cannot be empty")
	}

	// 1. Check explicit local paths or existing local filesystem entries first.
	expanded := expandTilde(trimmed)
	if isExplicitLocalPath(trimmed) {
		abs, err := filepath.Abs(expanded)
		if err != nil {
			return SourceSpec{}, fmt.Errorf("resolve local path %s: %w", trimmed, err)
		}
		return SourceSpec{
			Raw:        trimmed,
			Kind:       SourceKindLocal,
			LocalPath:  abs,
			DisplayURL: abs,
		}, nil
	}
	if _, err := os.Stat(expanded); err == nil {
		abs, err := filepath.Abs(expanded)
		if err != nil {
			return SourceSpec{}, fmt.Errorf("resolve local path %s: %w", trimmed, err)
		}
		return SourceSpec{
			Raw:        trimmed,
			Kind:       SourceKindLocal,
			LocalPath:  abs,
			DisplayURL: abs,
		}, nil
	}

	// 2. SSH git URL (git@host:owner/repo.git)
	if strings.HasPrefix(trimmed, "git@") || strings.HasPrefix(trimmed, "ssh://") {
		return SourceSpec{
			Raw:        trimmed,
			Kind:       SourceKindGit,
			CloneURL:   trimmed,
			DisplayURL: trimmed,
		}, nil
	}

	// 3. GitHub URL (with or without scheme)
	candidateURL := trimmed
	if strings.HasPrefix(trimmed, "github.com/") {
		candidateURL = "https://" + trimmed
	}
	if strings.HasPrefix(candidateURL, "http://") || strings.HasPrefix(candidateURL, "https://") {
		u, err := url.Parse(candidateURL)
		if err != nil {
			return SourceSpec{}, fmt.Errorf("invalid URL %q: %w", trimmed, err)
		}
		host := strings.ToLower(u.Hostname())
		if host == "github.com" || host == "www.github.com" {
			return parseGitHubURL(trimmed, u)
		}
		return SourceSpec{
			Raw:        trimmed,
			Kind:       SourceKindGit,
			CloneURL:   trimmed,
			DisplayURL: trimmed,
		}, nil
	}

	// 4. Shorthand owner/repo or owner/repo/subpath
	if shorthandRe.MatchString(trimmed) {
		parts := strings.Split(trimmed, "/")
		owner := parts[0]
		repo := strings.TrimSuffix(parts[1], ".git")
		subpath := ""
		if len(parts) > 2 {
			subpath = strings.Join(parts[2:], "/")
		}
		return SourceSpec{
			Raw:        trimmed,
			Kind:       SourceKindGitHub,
			Owner:      owner,
			Repo:       repo,
			Subpath:    strings.Trim(subpath, "/"),
			CloneURL:   fmt.Sprintf("https://github.com/%s/%s.git", owner, repo),
			DisplayURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
		}, nil
	}

	return SourceSpec{}, fmt.Errorf("unrecognized source %q (expected local folder, GitHub URL, owner/repo, or git URL)", trimmed)
}

func parseGitHubURL(raw string, u *url.URL) (SourceSpec, error) {
	cleanPath := strings.Trim(u.Path, "/")
	parts := strings.Split(cleanPath, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return SourceSpec{}, fmt.Errorf("invalid GitHub URL %q: expected github.com/<owner>/<repo>", raw)
	}
	owner := parts[0]
	repo := strings.TrimSuffix(parts[1], ".git")
	spec := SourceSpec{
		Raw:        raw,
		Kind:       SourceKindGitHub,
		Owner:      owner,
		Repo:       repo,
		CloneURL:   fmt.Sprintf("https://github.com/%s/%s.git", owner, repo),
		DisplayURL: fmt.Sprintf("https://github.com/%s/%s", owner, repo),
	}

	if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
		spec.Ref = parts[3]
		if len(parts) > 4 {
			sub := strings.Join(parts[4:], "/")
			if parts[2] == "blob" && strings.EqualFold(filepath.Base(sub), parser.SkillFileName) {
				sub = filepath.ToSlash(filepath.Dir(sub))
				if sub == "." {
					sub = ""
				}
			}
			spec.Subpath = strings.Trim(sub, "/")
		}
	}
	return spec, nil
}

// Inspect fetches (if remote) and scans the source for all candidate skills.
// Caller MUST call preview.Cleanup() when done.
func (f *Fetcher) Inspect(ctx context.Context, raw string, manifest *store.Manifest) (*FetchPreview, error) {
	spec, err := ParseSource(raw)
	if err != nil {
		return nil, err
	}

	preview := &FetchPreview{Spec: spec}

	var scanRoot string
	switch spec.Kind {
	case SourceKindLocal:
		info, err := os.Stat(spec.LocalPath)
		if err != nil {
			return nil, fmt.Errorf("access local path %s: %w", spec.LocalPath, err)
		}
		if !info.IsDir() {
			if strings.EqualFold(filepath.Base(spec.LocalPath), parser.SkillFileName) {
				scanRoot = filepath.Dir(spec.LocalPath)
			} else {
				return nil, fmt.Errorf("local path %s is not a skill directory or SKILL.md file", spec.LocalPath)
			}
		} else {
			scanRoot = spec.LocalPath
		}
		preview.Method = "local"

	case SourceKindGitHub:
		tmpDir, err := os.MkdirTemp("", "skilldeck-fetch-*")
		if err != nil {
			return nil, fmt.Errorf("create temp fetch dir: %w", err)
		}
		preview.tempDir = tmpDir

		resolvedRef, err := f.fetchGitHubTarball(ctx, spec, tmpDir)
		if err == nil {
			preview.Method = "http-tarball"
			if resolvedRef != "" && preview.Spec.Ref == "" {
				preview.Spec.Ref = resolvedRef
			}
		} else {
			// Fall back to system `git` binary (handles private repos, SSH keys, credential helpers).
			_ = os.RemoveAll(tmpDir)
			if err := os.MkdirAll(tmpDir, 0o755); err != nil {
				preview.Cleanup()
				return nil, fmt.Errorf("reset temp dir for git fallback: %w", err)
			}
			if gitErr := f.cloneWithGitSubpath(ctx, spec.CloneURL, spec.Ref, spec.Subpath, tmpDir); gitErr != nil {
				preview.Cleanup()
				return nil, fmt.Errorf("fetch GitHub repository %s/%s failed (http: %v; git fallback: %v)", spec.Owner, spec.Repo, err, gitErr)
			}
			preview.Method = "git-cli"
		}
		scanRoot = tmpDir
		if spec.Subpath != "" {
			scanRoot = filepath.Join(tmpDir, filepath.FromSlash(spec.Subpath))
		}

	case SourceKindGit:
		tmpDir, err := os.MkdirTemp("", "skilldeck-git-*")
		if err != nil {
			return nil, fmt.Errorf("create temp git dir: %w", err)
		}
		preview.tempDir = tmpDir
		if err := f.cloneWithGitSubpath(ctx, spec.CloneURL, spec.Ref, spec.Subpath, tmpDir); err != nil {
			preview.Cleanup()
			return nil, err
		}
		preview.Method = "git-cli"
		scanRoot = tmpDir
		if spec.Subpath != "" {
			scanRoot = filepath.Join(tmpDir, filepath.FromSlash(spec.Subpath))
		}
	}

	if _, err := os.Stat(scanRoot); err != nil {
		preview.Cleanup()
		return nil, fmt.Errorf("target path %s not found in source: %w", scanRoot, err)
	}

	candidates := discoverCandidates(scanRoot, manifest)
	if len(candidates) == 0 {
		preview.Cleanup()
		return nil, fmt.Errorf("no %s found in %s", parser.SkillFileName, raw)
	}
	preview.Candidates = candidates
	return preview, nil
}

// InstallFromPreview copies selected candidates (or all if selectedIDs is empty) into the canonical store.
func InstallFromPreview(st *store.Store, preview *FetchPreview, selectedIDs []string, overwrite bool) ([]store.SkillRecord, error) {
	if preview == nil || len(preview.Candidates) == 0 {
		return nil, errors.New("preview contains no candidate skills")
	}
	if err := st.EnsureLayout(); err != nil {
		return nil, err
	}

	wantSet := make(map[string]struct{}, len(selectedIDs))
	for _, id := range selectedIDs {
		wantSet[strings.TrimSpace(id)] = struct{}{}
	}

	var chosen []CandidateSkill
	for _, c := range preview.Candidates {
		if len(wantSet) == 0 {
			chosen = append(chosen, c)
			continue
		}
		if _, ok := wantSet[c.ID]; ok {
			chosen = append(chosen, c)
		} else if _, ok := wantSet[c.RelPath]; ok {
			chosen = append(chosen, c)
		} else if _, ok := wantSet[c.Name]; ok && c.ID == parser.Slugify(c.Name) {
			chosen = append(chosen, c)
		}
	}
	if len(chosen) == 0 {
		return nil, fmt.Errorf("none of the requested skills %v matched discovered candidates", selectedIDs)
	}

	manifest, err := st.Load()
	if err != nil {
		return nil, err
	}

	var installed []store.SkillRecord
	now := time.Now().UTC()

	for _, c := range chosen {
		dst := st.CanonicalSkillDir(c.ID)
		existing, idx := manifest.FindSkill(c.ID)

		if idx != -1 && !overwrite {
			return installed, &linker.ConflictError{
				Path:         dst,
				ExistingKind: "dir",
				Reason:       fmt.Sprintf("skill %q is already installed (pass overwrite/update to replace)", c.ID),
			}
		}

		if idx != -1 && overwrite {
			if err := linker.ReplaceCopyDir(c.SourceDir, dst); err != nil {
				return installed, fmt.Errorf("replace skill %s: %w", c.ID, err)
			}
		} else {
			if err := linker.CopyDir(c.SourceDir, dst); err != nil {
				return installed, fmt.Errorf("install skill %s into store: %w", c.ID, err)
			}
		}

		hash, err := linker.HashDir(dst)
		if err != nil {
			return installed, fmt.Errorf("hash installed skill %s: %w", c.ID, err)
		}

		srcType := store.SourceGit
		srcURL := preview.Spec.DisplayURL
		origPath := ""
		subpath := preview.Spec.Subpath
		if c.RelPath != "." && c.RelPath != "" {
			if subpath != "" {
				subpath = subpath + "/" + c.RelPath
			} else {
				subpath = c.RelPath
			}
		}
		if preview.Spec.Kind == SourceKindLocal {
			srcType = store.SourceLocalAdopted
			srcURL = ""
			origPath = c.SourceDir
			subpath = ""
		}

		rec := store.SkillRecord{
			ID:            c.ID,
			Name:          c.Name,
			Description:   c.Description,
			SourceType:    srcType,
			SourceURL:     srcURL,
			SourceSubpath: subpath,
			SourceRef:     preview.Spec.Ref,
			OriginalPath:  origPath,
			ContentHash:   hash,
			InstalledAt:   now,
			UpdatedAt:     now,
			Projections:   []store.Projection{},
		}
		if existing != nil {
			rec.InstalledAt = existing.InstalledAt
			rec.Projections = existing.Projections
		}

		if _, err := st.Update(func(m *store.Manifest) error {
			m.UpsertSkill(rec)
			return nil
		}); err != nil {
			return installed, fmt.Errorf("update manifest for %s: %w", c.ID, err)
		}

		installed = append(installed, rec)
	}

	return installed, nil
}

func (f *Fetcher) fetchGitHubTarball(ctx context.Context, spec SourceSpec, dstDir string) (string, error) {
	refs := []string{spec.Ref}
	if spec.Ref == "" {
		refs = []string{"HEAD", "main", "master"}
	}

	var lastErr error
	for _, ref := range refs {
		tarURL := fmt.Sprintf("%s/%s/%s/tar.gz/%s", f.codeloadBaseURL, url.PathEscape(spec.Owner), url.PathEscape(spec.Repo), url.PathEscape(ref))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, tarURL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", "SkillDeck/1.0")

		resp, err := f.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("GET %s: %w", tarURL, err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("GET %s returned HTTP %d", tarURL, resp.StatusCode)
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
				// Private repo or rate limited — let git fallback handle auth immediately.
				return "", lastErr
			}
			continue
		}

		extractErr := extractTarGzSubpath(resp.Body, dstDir, spec.Subpath)
		_ = resp.Body.Close()
		if extractErr != nil {
			return "", fmt.Errorf("extract tarball %s: %w", tarURL, extractErr)
		}
		if ref == "HEAD" {
			return "", nil
		}
		return ref, nil
	}

	if lastErr == nil {
		lastErr = errors.New("failed to download GitHub tarball")
	}
	return "", lastErr
}

func (f *Fetcher) cloneWithGitSubpath(ctx context.Context, cloneURL, ref, subpath, dstDir string) error {
	cleanSub := strings.Trim(filepath.ToSlash(strings.TrimSpace(subpath)), "/")
	if cleanSub != "" {
		if err := f.cloneSparseWithGit(ctx, cloneURL, ref, cleanSub, dstDir); err == nil {
			return nil
		}
		_ = os.RemoveAll(dstDir)
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return err
		}
	}
	return f.cloneWithGit(ctx, cloneURL, ref, dstDir)
}

func (f *Fetcher) cloneSparseWithGit(ctx context.Context, cloneURL, ref, subpath, dstDir string) error {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	runGit := func(dir string, args ...string) error {
		cmd := exec.CommandContext(ctx, f.gitBinary, args...)
		if dir != "" {
			cmd.Dir = dir
		}
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = strings.TrimSpace(stdout.String())
			}
			if msg != "" {
				return fmt.Errorf("git %s failed: %s (%w)", args[0], msg, err)
			}
			return fmt.Errorf("git %s failed: %w", args[0], err)
		}
		return nil
	}

	cloneArgs := []string{"clone", "--depth", "1", "--single-branch", "--filter=blob:none", "--no-checkout"}
	if ref != "" {
		cloneArgs = append(cloneArgs, "--branch", ref)
	}
	cloneArgs = append(cloneArgs, cloneURL, dstDir)
	if err := runGit("", cloneArgs...); err != nil {
		return err
	}
	if err := runGit(dstDir, "sparse-checkout", "set", "--cone", subpath); err != nil {
		return err
	}
	return runGit(dstDir, "checkout")
}

func (f *Fetcher) cloneWithGit(ctx context.Context, cloneURL, ref, dstDir string) error {
	ctx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	args := []string{"clone", "--depth", "1", "--single-branch"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, cloneURL, dstDir)

	cmd := exec.CommandContext(ctx, f.gitBinary, args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg != "" {
			return fmt.Errorf("git clone failed: %s (%w)", msg, err)
		}
		return fmt.Errorf("git clone failed: %w", err)
	}
	return nil
}

func extractTarGzSafe(r io.Reader, dstDir string) error {
	return extractTarGzSubpath(r, dstDir, "")
}

func extractTarGzSubpath(r io.Reader, dstDir, subpath string) error {
	gzr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	absDst, err := filepath.Abs(dstDir)
	if err != nil {
		return err
	}

	cleanSub := strings.Trim(filepath.ToSlash(strings.TrimSpace(subpath)), "/")
	var totalBytes int64
	scannedCount := 0
	fileCount := 0

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}

		scannedCount++
		if scannedCount > maxScanEntries {
			return fmt.Errorf("archive exceeds max scan entry limit (%d)", maxScanEntries)
		}

		// Guardrail: reject absolute paths and any `..` traversal BEFORE cleaning/stripping top-level dir.
		rawSlash := strings.ReplaceAll(hdr.Name, `\`, `/`)
		if strings.HasPrefix(rawSlash, "/") {
			return fmt.Errorf("unsafe archive entry path %q", hdr.Name)
		}
		for _, seg := range strings.Split(rawSlash, "/") {
			if seg == ".." {
				return fmt.Errorf("unsafe archive entry path %q", hdr.Name)
			}
		}

		// Strip top-level GitHub tarball directory (<repo>-<ref>/...).
		cleanName := filepath.ToSlash(filepath.Clean(rawSlash))
		cleanName = strings.TrimPrefix(cleanName, "./")
		idx := strings.IndexByte(cleanName, '/')
		if idx == -1 {
			continue
		}
		rel := cleanName[idx+1:]
		if rel == "" || rel == "." {
			continue
		}
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
			return fmt.Errorf("unsafe archive entry path %q", hdr.Name)
		}

		if cleanSub != "" && rel != cleanSub && !strings.HasPrefix(rel, cleanSub+"/") {
			continue
		}

		fileCount++
		if fileCount > maxExtractFiles {
			return fmt.Errorf("archive exceeds max file limit (%d)", maxExtractFiles)
		}

		target := filepath.Join(absDst, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, absDst+string(filepath.Separator)) && target != absDst {
			return fmt.Errorf("archive entry escapes target directory: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			perm := fs.FileMode(hdr.Mode) & 0o777
			if perm == 0 {
				perm = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return err
			}
			limited := io.LimitReader(tr, maxExtractBytes-totalBytes+1)
			written, err := io.Copy(out, limited)
			closeErr := out.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			totalBytes += written
			if totalBytes > maxExtractBytes {
				return fmt.Errorf("archive exceeds max size limit (%d bytes)", maxExtractBytes)
			}
		case tar.TypeSymlink:
			// Guardrail: reject absolute or escaping symlinks in untrusted archives.
			if filepath.IsAbs(hdr.Linkname) {
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(target), hdr.Linkname))
			if !strings.HasPrefix(resolved, absDst+string(filepath.Separator)) && resolved != absDst {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Symlink(hdr.Linkname, target)
		}
	}
	return nil
}

func discoverCandidates(root string, manifest *store.Manifest) []CandidateSkill {
	cleanRoot := filepath.Clean(root)
	var dirs []string

	// Direct skill directory?
	if _, err := os.Stat(filepath.Join(cleanRoot, parser.SkillFileName)); err == nil {
		dirs = append(dirs, cleanRoot)
	} else {
		_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || !d.IsDir() {
				return nil
			}
			if path != cleanRoot {
				if _, ignored := discovery.IgnoredDirs[d.Name()]; ignored {
					return filepath.SkipDir
				}
			}
			if _, err := os.Stat(filepath.Join(path, parser.SkillFileName)); err == nil {
				dirs = append(dirs, path)
				return filepath.SkipDir
			}
			return nil
		})
	}

	sort.Strings(dirs)
	seenIDs := make(map[string]int)
	candidates := make([]CandidateSkill, 0, len(dirs))

	for _, dir := range dirs {
		parsed, err := parser.ParseDir(dir)
		if err != nil && parsed == nil {
			continue
		}
		name := parsed.Frontmatter.Name
		if name == "" {
			name = filepath.Base(dir)
		}
		id := parser.Slugify(name)
		if id == "" {
			id = parser.Slugify(filepath.Base(dir))
		}
		if id == "" {
			id = "skill"
		}
		if count, exists := seenIDs[id]; exists {
			seenIDs[id] = count + 1
			id = fmt.Sprintf("%s-%d", id, count+1)
		} else {
			seenIDs[id] = 1
		}

		rel, err := filepath.Rel(cleanRoot, dir)
		if err != nil {
			rel = "."
		}
		rel = filepath.ToSlash(rel)

		alreadyInstalled := false
		if manifest != nil {
			if _, idx := manifest.FindSkill(id); idx != -1 {
				alreadyInstalled = true
			}
		}

		candidates = append(candidates, CandidateSkill{
			ID:               id,
			Name:             name,
			Description:      parsed.Frontmatter.Description,
			RelPath:          rel,
			SourceDir:        dir,
			AlreadyInstalled: alreadyInstalled,
			Issues:           parsed.Issues,
		})
	}

	return candidates
}

func isExplicitLocalPath(s string) bool {
	if strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") {
		return true
	}
	if len(s) >= 3 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
		return true
	}
	return false
}

func expandTilde(p string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}
