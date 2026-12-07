package discovery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// IgnoredDirs are never descended into during workspace or custom scans.
var IgnoredDirs = map[string]struct{}{
	".git":          {},
	"node_modules":  {},
	"vendor":        {},
	"dist":          {},
	"target":        {},
	"build":         {},
	".next":         {},
	".nuxt":         {},
	"__pycache__":   {},
	".venv":         {},
	"venv":          {},
	".cache":        {},
	"out":           {},
	".turbo":        {},
	".svelte-kit":   {},
	".parcel-cache": {},
	"coverage":      {},
}

// Scope identifies where a scattered skill was found.
type Scope string

const (
	ScopeGlobal    Scope = "global"
	ScopeWorkspace Scope = "workspace"
	ScopeCustom    Scope = "custom"
)

// DiscoveredSkill describes a skill directory found outside manifest management.
type DiscoveredSkill struct {
	Path              string `json:"path"`
	Name              string `json:"name"`
	Description       string `json:"description,omitempty"`
	SuggestedID       string `json:"suggested_id"`
	Scope             Scope  `json:"scope"`
	AgentID           string `json:"agent_id,omitempty"`
	WorkspacePath     string `json:"workspace_path,omitempty"`
	IsLink            bool   `json:"is_link"`
	LinkTarget        string `json:"link_target,omitempty"`
	HasConflict       bool   `json:"has_conflict"`
	ConflictWithSkill string `json:"conflict_with_skill,omitempty"`
	// Duplicate is true when the directory is byte-identical to the managed skill it conflicts with,
	// so Merge can replace it with a link without losing anything.
	Duplicate bool                     `json:"duplicate"`
	Issues    []parser.ValidationIssue `json:"issues"`
}

// ScanResult aggregates discovered unmanaged skills alongside scanned root metadata.
type ScanResult struct {
	ScannedRoots []string          `json:"scanned_roots"`
	Unmanaged    []DiscoveredSkill `json:"unmanaged"`
}

// AdoptOptions controls behavior when adopting an unmanaged skill into the canonical store.
type AdoptOptions struct {
	SkillID     string
	PreferCopy  bool
	AllowRename bool // If true, auto-suffixes ID on collision instead of returning ConflictError.
}

// TrackOptions controls behavior when tracking an unmanaged skill in-place.
type TrackOptions struct {
	SkillID     string
	AllowRename bool
}

// Scan inspects all registered global agent dirs, workspaces, and custom scan paths
// and returns every skill directory not currently managed in manifest.toml.
func Scan(st *store.Store, reg *adapters.Registry, manifest *store.Manifest) (*ScanResult, error) {
	if manifest == nil {
		var err error
		manifest, err = st.Load()
		if err != nil {
			return nil, err
		}
	}

	managedPaths := buildManagedPathIndex(st, manifest)
	seenPaths := make(map[string]struct{})
	var scannedRoots []string
	var unmanaged []DiscoveredSkill

	addRoot := func(r string) {
		clean := filepath.Clean(r)
		scannedRoots = append(scannedRoots, clean)
	}

	recordCandidate := func(skillDir string, scope Scope, agentID, workspacePath string) {
		absDir, err := filepath.Abs(skillDir)
		if err != nil {
			return
		}
		cleanDir := filepath.Clean(absDir)
		if _, dup := seenPaths[cleanDir]; dup {
			return
		}
		seenPaths[cleanDir] = struct{}{}

		// Skip if already managed as canonical store dir, tracked dir, or active projection.
		if isManagedPath(cleanDir, st.StoreDir(), managedPaths) {
			return
		}

		isLink, linkTarget := linker.ReadLinkTarget(cleanDir)
		if isLink && linkTarget != "" && isWithinDir(linkTarget, st.StoreDir()) {
			return
		}

		parsed, parseErr := parser.ParseDir(cleanDir)
		if parseErr != nil && parsed == nil {
			return
		}

		name := parsed.Frontmatter.Name
		if name == "" {
			name = filepath.Base(cleanDir)
		}
		suggested := parser.Slugify(name)
		if suggested == "" {
			suggested = parser.Slugify(filepath.Base(cleanDir))
		}
		if suggested == "" {
			suggested = "skill"
		}

		hasConflict := false
		conflictWith := ""
		duplicate := false
		if existing, idx := manifest.FindSkill(suggested); idx != -1 {
			hasConflict = true
			conflictWith = existing.ID
			if !isLink {
				a, errA := linker.HashDir(cleanDir)
				b, errB := linker.HashDir(st.ResolveSkillDir(*existing))
				duplicate = errA == nil && errB == nil && a == b
			}
		}

		unmanaged = append(unmanaged, DiscoveredSkill{
			Path:              cleanDir,
			Name:              name,
			Description:       parsed.Frontmatter.Description,
			SuggestedID:       suggested,
			Scope:             scope,
			AgentID:           agentID,
			WorkspacePath:     workspacePath,
			IsLink:            isLink,
			LinkTarget:        linkTarget,
			HasConflict:       hasConflict,
			ConflictWithSkill: conflictWith,
			Duplicate:         duplicate,
			Issues:            parsed.Issues,
		})
	}

	// 1. Scan global agent skill directories (immediate children containing SKILL.md).
	for _, adapter := range reg.All() {
		for _, gdir := range adapter.GlobalSkillDirs() {
			if !dirExists(gdir) {
				continue
			}
			addRoot(gdir)
			entries, err := os.ReadDir(gdir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				child := filepath.Join(gdir, e.Name())
				if hasSkillMD(child) {
					recordCandidate(child, ScopeGlobal, adapter.ID(), "")
				}
			}
		}
	}

	// 2. Scan registered workspaces.
	for _, ws := range manifest.Workspaces {
		if !dirExists(ws.Path) {
			continue
		}
		addRoot(ws.Path)
		// First check known agent project relative dirs inside workspace.
		for _, adapter := range reg.All() {
			for _, rel := range adapter.ProjectSkillRelDirs() {
				base := filepath.Join(ws.Path, rel)
				if !dirExists(base) {
					continue
				}
				entries, err := os.ReadDir(base)
				if err != nil {
					continue
				}
				for _, e := range entries {
					child := filepath.Join(base, e.Name())
					if hasSkillMD(child) {
						recordCandidate(child, ScopeWorkspace, adapter.ID(), ws.Path)
					}
				}
			}
		}
		// Bounded walk for any additional SKILL.md inside workspace, strictly skipping IgnoredDirs.
		walkForSkills(ws.Path, 5, func(skillDir string) {
			agentID, _ := reg.MatchAgentForDir(filepath.Dir(skillDir))
			recordCandidate(skillDir, ScopeWorkspace, agentID, ws.Path)
		})
	}

	// 3. Scan custom scan paths.
	for _, customRoot := range manifest.Settings.CustomScanPaths {
		if !dirExists(customRoot) {
			continue
		}
		addRoot(customRoot)
		walkForSkills(customRoot, 4, func(skillDir string) {
			agentID, _ := reg.MatchAgentForDir(filepath.Dir(skillDir))
			recordCandidate(skillDir, ScopeCustom, agentID, "")
		})
	}

	sort.Slice(unmanaged, func(i, j int) bool {
		if unmanaged[i].Scope != unmanaged[j].Scope {
			return unmanaged[i].Scope < unmanaged[j].Scope
		}
		return unmanaged[i].Path < unmanaged[j].Path
	})

	return &ScanResult{
		ScannedRoots: dedupeSorted(scannedRoots),
		Unmanaged:    unmanaged,
	}, nil
}

// Adopt atomically moves an unmanaged skill directory into the canonical store
// and replaces its original location with a safe link so the host agent keeps working seamlessly.
func Adopt(st *store.Store, reg *adapters.Registry, srcPath string, opts AdoptOptions) (store.SkillRecord, error) {
	absSrc, err := filepath.Abs(srcPath)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("resolve path %s: %w", srcPath, err)
	}
	cleanSrc := filepath.Clean(absSrc)

	info, err := os.Lstat(cleanSrc)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("inspect skill path %s: %w", cleanSrc, err)
	}

	if isLink, target := linker.ReadLinkTarget(cleanSrc); isLink {
		if target != "" && isWithinDir(target, st.StoreDir()) {
			return store.SkillRecord{}, fmt.Errorf("path %s is already linked to canonical store (%s)", cleanSrc, target)
		}
		return store.SkillRecord{}, &linker.ConflictError{
			Path:           cleanSrc,
			ExistingKind:   "link",
			ExistingTarget: target,
			Reason:         "refusing to adopt a symlink/junction directly; adopt the real target directory or track it in place",
		}
	}
	if !info.IsDir() {
		return store.SkillRecord{}, fmt.Errorf("path %s is not a directory", cleanSrc)
	}
	if !hasSkillMD(cleanSrc) {
		return store.SkillRecord{}, fmt.Errorf("directory %s does not contain %s", cleanSrc, parser.SkillFileName)
	}

	parsed, err := parser.ParseDir(cleanSrc)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("parse skill %s: %w", cleanSrc, err)
	}

	manifest, err := st.Load()
	if err != nil {
		return store.SkillRecord{}, err
	}

	name := parsed.Frontmatter.Name
	if name == "" {
		name = filepath.Base(cleanSrc)
	}

	skillID := parser.Slugify(opts.SkillID)
	if skillID == "" {
		skillID = parser.Slugify(name)
	}
	if skillID == "" {
		skillID = parser.Slugify(filepath.Base(cleanSrc))
	}
	if skillID == "" {
		skillID = "skill"
	}

	if _, idx := manifest.FindSkill(skillID); idx != -1 {
		if !opts.AllowRename {
			return store.SkillRecord{}, &linker.ConflictError{
				Path:         st.CanonicalSkillDir(skillID),
				ExistingKind: "dir",
				Reason:       fmt.Sprintf("skill ID %q already exists in manifest", skillID),
			}
		}
		skillID = manifest.UniqueID(skillID)
	}

	canonicalDst := st.CanonicalSkillDir(skillID)
	if _, err := os.Lstat(canonicalDst); err == nil {
		return store.SkillRecord{}, &linker.ConflictError{
			Path:         canonicalDst,
			ExistingKind: "dir",
			Reason:       "canonical store directory already exists on disk",
		}
	}

	if err := st.EnsureLayout(); err != nil {
		return store.SkillRecord{}, err
	}

	// Step 1: Atomically move skill directory into canonical store.
	if err := linker.SafeMoveDir(cleanSrc, canonicalDst); err != nil {
		return store.SkillRecord{}, fmt.Errorf("move skill into canonical store: %w", err)
	}

	// Step 2: Replace original path with safe link back to canonical store.
	preferCopy := opts.PreferCopy || manifest.Settings.DefaultLinkMode == linker.ModeCopy
	mode, linkErr := linker.CreateLink(canonicalDst, cleanSrc, linker.LinkOptions{PreferCopy: preferCopy})
	if linkErr != nil {
		// Roll back the move so user files are never left stranded.
		_ = linker.SafeMoveDir(canonicalDst, cleanSrc)
		return store.SkillRecord{}, fmt.Errorf("create replacement link at %s (rolled back): %w", cleanSrc, linkErr)
	}

	hash, err := linker.HashDir(canonicalDst)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("hash adopted skill: %w", err)
	}

	agentID, scope := reg.MatchAgentForDir(filepath.Dir(cleanSrc))
	targetType := store.TargetTypeAgent
	targetID := agentID
	if scope == "workspace" || targetID == "" {
		if ws := findContainingWorkspace(cleanSrc, manifest.Workspaces); ws != "" {
			targetType = store.TargetTypeWorkspace
			targetID = ws
		} else if targetID == "" {
			targetType = store.TargetTypeWorkspace
			targetID = filepath.Dir(cleanSrc)
		}
	}

	now := time.Now().UTC()
	rec := store.SkillRecord{
		ID:           skillID,
		Name:         name,
		Description:  parsed.Frontmatter.Description,
		SourceType:   store.SourceLocalAdopted,
		OriginalPath: cleanSrc,
		ContentHash:  hash,
		InstalledAt:  now,
		UpdatedAt:    now,
		Projections: []store.Projection{{
			TargetType:  targetType,
			TargetID:    targetID,
			AgentID:     agentID,
			Mode:        mode,
			TargetPath:  cleanSrc,
			ContentHash: hash,
			LinkedAt:    now,
		}},
	}

	if _, err := st.Update(func(m *store.Manifest) error {
		m.UpsertSkill(rec)
		return nil
	}); err != nil {
		return store.SkillRecord{}, fmt.Errorf("save manifest after adopt: %w", err)
	}

	return rec, nil
}

// TrackInPlace indexes a skill directory without moving its physical files.
// Ideal for project-private skills committed inside a Git repository.
func TrackInPlace(st *store.Store, srcPath string, opts TrackOptions) (store.SkillRecord, error) {
	absSrc, err := filepath.Abs(srcPath)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("resolve path %s: %w", srcPath, err)
	}
	cleanSrc := filepath.Clean(absSrc)

	info, err := os.Stat(cleanSrc)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("inspect skill path %s: %w", cleanSrc, err)
	}
	if !info.IsDir() {
		return store.SkillRecord{}, fmt.Errorf("path %s is not a directory", cleanSrc)
	}
	if !hasSkillMD(cleanSrc) {
		return store.SkillRecord{}, fmt.Errorf("directory %s does not contain %s", cleanSrc, parser.SkillFileName)
	}

	parsed, err := parser.ParseDir(cleanSrc)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("parse skill %s: %w", cleanSrc, err)
	}

	hash, err := linker.HashDir(cleanSrc)
	if err != nil {
		return store.SkillRecord{}, fmt.Errorf("hash tracked skill: %w", err)
	}

	var rec store.SkillRecord
	_, err = st.Update(func(m *store.Manifest) error {
		// Check if already tracked at this exact path.
		for _, existing := range m.Skills {
			if filepath.Clean(st.ResolveSkillDir(existing)) == cleanSrc {
				rec = existing
				return nil
			}
		}

		name := parsed.Frontmatter.Name
		if name == "" {
			name = filepath.Base(cleanSrc)
		}
		skillID := parser.Slugify(opts.SkillID)
		if skillID == "" {
			skillID = parser.Slugify(name)
		}
		if skillID == "" {
			skillID = parser.Slugify(filepath.Base(cleanSrc))
		}
		if skillID == "" {
			skillID = "skill"
		}

		if _, idx := m.FindSkill(skillID); idx != -1 {
			if !opts.AllowRename {
				return &linker.ConflictError{
					Path:         cleanSrc,
					ExistingKind: "dir",
					Reason:       fmt.Sprintf("skill ID %q already exists in manifest", skillID),
				}
			}
			skillID = m.UniqueID(skillID)
		}

		now := time.Now().UTC()
		rec = store.SkillRecord{
			ID:           skillID,
			Name:         name,
			Description:  parsed.Frontmatter.Description,
			SourceType:   store.SourceLocalTracked,
			OriginalPath: cleanSrc,
			StorePath:    cleanSrc,
			ContentHash:  hash,
			InstalledAt:  now,
			UpdatedAt:    now,
			Projections:  []store.Projection{},
		}
		m.UpsertSkill(rec)
		return nil
	})
	if err != nil {
		return store.SkillRecord{}, err
	}
	return rec, nil
}

func walkForSkills(root string, maxDepth int, onSkill func(dir string)) {
	cleanRoot := filepath.Clean(root)
	_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if path != cleanRoot {
			if _, ignored := IgnoredDirs[d.Name()]; ignored {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(cleanRoot, path)
			if err == nil {
				depth := strings.Count(filepath.ToSlash(rel), "/") + 1
				if depth > maxDepth {
					return filepath.SkipDir
				}
			}
			if hasSkillMD(path) {
				onSkill(path)
				return filepath.SkipDir
			}
		}
		return nil
	})
}

func buildManagedPathIndex(st *store.Store, m *store.Manifest) map[string]struct{} {
	idx := make(map[string]struct{})
	add := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		idx[clean] = struct{}{}
		if eval, err := filepath.EvalSymlinks(clean); err == nil {
			idx[filepath.Clean(eval)] = struct{}{}
		}
	}
	for _, sk := range m.Skills {
		add(st.ResolveSkillDir(sk))
		if sk.OriginalPath != "" && sk.SourceType == store.SourceLocalTracked {
			add(sk.OriginalPath)
		}
		for _, proj := range sk.Projections {
			add(proj.TargetPath)
		}
	}
	return idx
}

func isManagedPath(candidate, storeDir string, managed map[string]struct{}) bool {
	clean := filepath.Clean(candidate)
	if _, ok := managed[clean]; ok {
		return true
	}
	if isWithinDir(clean, storeDir) {
		return true
	}
	if eval, err := filepath.EvalSymlinks(clean); err == nil {
		evalClean := filepath.Clean(eval)
		if _, ok := managed[evalClean]; ok {
			return true
		}
		if isWithinDir(evalClean, storeDir) {
			return true
		}
	}
	return false
}

func isWithinDir(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	p := filepath.Clean(path)
	r := filepath.Clean(root)
	if evalP, err := filepath.EvalSymlinks(p); err == nil {
		p = evalP
	}
	if evalR, err := filepath.EvalSymlinks(r); err == nil {
		r = evalR
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

func hasSkillMD(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, parser.SkillFileName))
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func findContainingWorkspace(path string, workspaces []store.WorkspaceRecord) string {
	for _, ws := range workspaces {
		if isWithinDir(path, ws.Path) {
			return ws.Path
		}
	}
	return ""
}

func dedupeSorted(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

// ErrNothingFound is returned when a scan or lookup yields zero matches.
var ErrNothingFound = errors.New("no skills found")
