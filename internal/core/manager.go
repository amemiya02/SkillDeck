package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/doctor"
	"github.com/skillx/skilldeck/internal/core/fetcher"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// ManagerOptions configures a Manager instance.
type ManagerOptions struct {
	HomeDir         string
	UserHome        string
	FetcherOpts     fetcher.Options
	LookupPath      adapters.LookupPathFunc
	DisablePathScan bool // When true, DetectInstalled only inspects directories (ideal for isolated tests).
}

// Manager is the unified pure-Go engine shared by CLI (`sd`), MCP (`sd mcp`), and Desktop GUI.
type Manager struct {
	store           *store.Store
	userHome        string
	fetcher         *fetcher.Fetcher
	lookupPath      adapters.LookupPathFunc
	disablePathScan bool
}

// NewManager initializes a Manager backed by ~/.skilldeck (or SKILLDECK_HOME / opts.HomeDir).
func NewManager(opts ManagerOptions) (*Manager, error) {
	st, err := store.New(opts.HomeDir)
	if err != nil {
		return nil, err
	}
	userHome := opts.UserHome
	if userHome == "" {
		if h, err := os.UserHomeDir(); err == nil {
			userHome = h
		}
	}
	return &Manager{
		store:           st,
		userHome:        userHome,
		fetcher:         fetcher.New(opts.FetcherOpts),
		lookupPath:      opts.LookupPath,
		disablePathScan: opts.DisablePathScan,
	}, nil
}

// Store returns the underlying canonical Store.
func (m *Manager) Store() *store.Store {
	return m.store
}

// Registry returns an up-to-date AgentAdapter Registry including custom agents from manifest.toml.
func (m *Manager) Registry() (*adapters.Registry, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	return m.registryFromManifest(manifest), nil
}

func (m *Manager) registryFromManifest(manifest *store.Manifest) *adapters.Registry {
	var opts []adapters.RegistryOption
	if m.disablePathScan {
		opts = append(opts, adapters.WithLookupPath(nil))
	} else if m.lookupPath != nil {
		opts = append(opts, adapters.WithLookupPath(m.lookupPath))
	}
	return adapters.NewRegistry(m.userHome, manifest.CustomAgents, opts...)
}

// ProjectionView enriches a manifest Projection with live link health from disk.
type ProjectionView struct {
	TargetType     store.TargetType `json:"target_type"`
	TargetID       string           `json:"target_id"`
	AgentID        string           `json:"agent_id,omitempty"`
	Mode           linker.Mode      `json:"mode"`
	TargetPath     string           `json:"target_path"`
	Status         linker.Status    `json:"status"`
	StatusMessage  string           `json:"status_message,omitempty"`
	ResolvedTarget string           `json:"resolved_target,omitempty"`
	LinkedAt       time.Time        `json:"linked_at"`
}

// SkillView is a summary view of a managed skill with live status.
type SkillView struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	SourceType    store.SourceType `json:"source_type"`
	SourceURL     string           `json:"source_url,omitempty"`
	SourceSubpath string           `json:"source_subpath,omitempty"`
	SourceRef     string           `json:"source_ref,omitempty"`
	OriginalPath  string           `json:"original_path,omitempty"`
	SkillDir      string           `json:"skill_dir"`
	ContentHash   string           `json:"content_hash"`
	InstalledAt   time.Time        `json:"installed_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Tags          []string         `json:"tags,omitempty"`
	License       string           `json:"license,omitempty"`
	Version       string           `json:"version,omitempty"`
	Author        string           `json:"author,omitempty"`
	Projections   []ProjectionView `json:"projections"`
	ErrorCount    int              `json:"error_count"`
	WarningCount  int              `json:"warning_count"`
	Healthy       bool             `json:"healthy"`
}

// FileNode represents a file or directory inside a skill folder.
type FileNode struct {
	Name     string     `json:"name"`
	RelPath  string     `json:"rel_path"`
	IsDir    bool       `json:"is_dir"`
	Size     int64      `json:"size,omitempty"`
	Children []FileNode `json:"children,omitempty"`
}

// SkillFileContent holds a read-only preview of a bundled file.
type SkillFileContent struct {
	RelPath   string `json:"rel_path"`
	Size      int64  `json:"size"`
	IsBinary  bool   `json:"is_binary"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

// SkillDetail provides complete metadata, markdown body, validation findings, and bundled file tree.
type SkillDetail struct {
	SkillView
	Frontmatter parser.Frontmatter       `json:"frontmatter"`
	Body        string                   `json:"body"`
	RawContent  string                   `json:"raw_content"`
	Issues      []parser.ValidationIssue `json:"issues"`
	Files       []FileNode               `json:"files"`
}

// AgentView combines adapter metadata with active managed skill count.
type AgentView struct {
	adapters.AgentSummary
	ActiveSkillCount int      `json:"active_skill_count"`
	ActiveSkillIDs   []string `json:"active_skill_ids"`
}

// WorkspaceView combines workspace metadata with active projected skill count.
type WorkspaceView struct {
	store.WorkspaceRecord
	Exists           bool     `json:"exists"`
	ActiveSkillCount int      `json:"active_skill_count"`
	ActiveSkillIDs   []string `json:"active_skill_ids"`
}

// ListFilter filters ListSkills results.
type ListFilter struct {
	AgentID    string
	Workspace  string
	SourceType store.SourceType
	Query      string
}

// ListSkills returns managed skills filtered by optional criteria.
func (m *Manager) ListSkills(filter ListFilter) ([]SkillView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}

	reg := m.registryFromManifest(manifest)
	agentFilter := strings.TrimSpace(filter.AgentID)
	if agentFilter != "" {
		if a, ok := reg.Get(agentFilter); ok {
			agentFilter = a.ID()
		}
	}
	wsFilter := strings.TrimSpace(filter.Workspace)
	if wsFilter != "" {
		if abs, err := filepath.Abs(wsFilter); err == nil {
			wsFilter = filepath.Clean(abs)
		}
	}

	views := make([]SkillView, 0, len(manifest.Skills))
	for _, rec := range manifest.Skills {
		if filter.SourceType != "" && rec.SourceType != filter.SourceType {
			continue
		}
		if agentFilter != "" && !hasAgentProjection(rec, agentFilter) {
			continue
		}
		if wsFilter != "" && !hasWorkspaceProjection(rec, wsFilter) {
			continue
		}
		sv := m.buildSkillView(rec)
		if filter.Query != "" && matchScore(sv, "", filter.Query) <= 0 {
			continue
		}
		views = append(views, sv)
	}
	return views, nil
}

// SearchSkills ranks managed skills matching query across ID, name, description, tags, and SKILL.md body.
func (m *Manager) SearchSkills(query string) ([]SkillView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return m.ListSkills(ListFilter{})
	}

	type scored struct {
		view  SkillView
		score int
	}
	var results []scored
	for _, rec := range manifest.Skills {
		sv := m.buildSkillView(rec)
		body := ""
		if parsed, err := parser.ParseDir(sv.SkillDir); err == nil && parsed != nil {
			body = parsed.Body
		}
		sc := matchScore(sv, body, q)
		if sc > 0 {
			results = append(results, scored{view: sv, score: sc})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		return results[i].view.ID < results[j].view.ID
	})

	out := make([]SkillView, 0, len(results))
	for _, r := range results {
		out = append(out, r.view)
	}
	return out, nil
}

// InspectSkill returns the complete detail view for a single managed skill.
func (m *Manager) InspectSkill(id string) (*SkillDetail, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	rec, idx := manifest.FindSkill(id)
	if idx == -1 {
		return nil, fmt.Errorf("%w: %s", store.ErrSkillNotFound, id)
	}

	sv := m.buildSkillView(*rec)
	detail := &SkillDetail{
		SkillView: sv,
		Issues:    []parser.ValidationIssue{},
		Files:     []FileNode{},
	}

	if parsed, err := parser.ParseDir(sv.SkillDir); parsed != nil {
		detail.Frontmatter = parsed.Frontmatter
		detail.Body = parsed.Body
		detail.RawContent = parsed.RawContent
		detail.Issues = parsed.Issues
	} else if err != nil {
		detail.Issues = []parser.ValidationIssue{{
			Severity: parser.SeverityError,
			Code:     "read_error",
			Message:  err.Error(),
		}}
	}

	if tree, err := buildFileTree(sv.SkillDir, 4); err == nil {
		detail.Files = tree
	}
	return detail, nil
}

// ReadSkillFile reads a single file inside a managed skill directory for read-only preview.
func (m *Manager) ReadSkillFile(id, relPath string) (*SkillFileContent, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	rec, idx := manifest.FindSkill(id)
	if idx == -1 {
		return nil, fmt.Errorf("%w: %s", store.ErrSkillNotFound, id)
	}

	root := m.store.ResolveSkillDir(*rec)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	cleanRel := filepath.Clean(filepath.FromSlash(relPath))
	if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return nil, fmt.Errorf("invalid relative file path %q", relPath)
	}
	target := filepath.Join(absRoot, cleanRel)
	if !strings.HasPrefix(target, absRoot+string(filepath.Separator)) && target != absRoot {
		return nil, fmt.Errorf("file path escapes skill directory: %q", relPath)
	}

	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", relPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", relPath)
	}

	const maxPreviewBytes = 512 * 1024 // 512 KiB
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relPath, err)
	}
	truncated := false
	if len(data) > maxPreviewBytes {
		data = data[:maxPreviewBytes]
		truncated = true
	}

	isBinary := !utf8.Valid(data) || strings.IndexByte(string(data), 0) != -1
	content := ""
	if !isBinary {
		content = string(data)
	}

	return &SkillFileContent{
		RelPath:   filepath.ToSlash(cleanRel),
		Size:      info.Size(),
		IsBinary:  isBinary,
		Truncated: truncated,
		Content:   content,
	}, nil
}

// ListAgents returns all built-in + custom adapters with active skill counts.
func (m *Manager) ListAgents() ([]AgentView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	reg := m.registryFromManifest(manifest)
	summaries := reg.Summaries()

	activeByAgent := make(map[string][]string)
	for _, sk := range manifest.Skills {
		seen := make(map[string]struct{})
		for _, p := range sk.Projections {
			if p.TargetType == store.TargetTypeAgent {
				if _, ok := seen[p.TargetID]; !ok {
					seen[p.TargetID] = struct{}{}
					activeByAgent[p.TargetID] = append(activeByAgent[p.TargetID], sk.ID)
				}
			}
		}
	}

	views := make([]AgentView, 0, len(summaries))
	for _, s := range summaries {
		ids := activeByAgent[s.ID]
		if ids == nil {
			ids = []string{}
		}
		sort.Strings(ids)
		views = append(views, AgentView{
			AgentSummary:     s,
			ActiveSkillCount: len(ids),
			ActiveSkillIDs:   ids,
		})
	}
	return views, nil
}

// ListWorkspaces returns all registered workspaces and their active projected skills.
func (m *Manager) ListWorkspaces() ([]WorkspaceView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}

	activeByWS := make(map[string][]string)
	for _, sk := range manifest.Skills {
		seen := make(map[string]struct{})
		for _, p := range sk.Projections {
			if p.TargetType == store.TargetTypeWorkspace {
				cleanWS := filepath.Clean(p.TargetID)
				if _, ok := seen[cleanWS]; !ok {
					seen[cleanWS] = struct{}{}
					activeByWS[cleanWS] = append(activeByWS[cleanWS], sk.ID)
				}
			}
		}
	}

	out := make([]WorkspaceView, 0, len(manifest.Workspaces))
	for _, ws := range manifest.Workspaces {
		cleanWS := filepath.Clean(ws.Path)
		ids := activeByWS[cleanWS]
		if ids == nil {
			ids = []string{}
		}
		sort.Strings(ids)
		info, statErr := os.Stat(cleanWS)
		out = append(out, WorkspaceView{
			WorkspaceRecord:  ws,
			Exists:           statErr == nil && info.IsDir(),
			ActiveSkillCount: len(ids),
			ActiveSkillIDs:   ids,
		})
	}
	return out, nil
}

// AddWorkspace registers a workspace root in manifest.toml.
func (m *Manager) AddWorkspace(path, name string) (store.WorkspaceRecord, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return store.WorkspaceRecord{}, fmt.Errorf("resolve workspace path %s: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return store.WorkspaceRecord{}, fmt.Errorf("workspace path %s unavailable: %w", abs, err)
	}
	if !info.IsDir() {
		return store.WorkspaceRecord{}, fmt.Errorf("workspace path %s is not a directory", abs)
	}

	var rec store.WorkspaceRecord
	_, err = m.store.Update(func(mf *store.Manifest) error {
		var addErr error
		rec, addErr = mf.AddWorkspace(abs, name)
		return addErr
	})
	return rec, err
}

// RemoveWorkspace unregisters a workspace root from manifest.toml.
func (m *Manager) RemoveWorkspace(path string) error {
	_, err := m.store.Update(func(mf *store.Manifest) error {
		mf.RemoveWorkspace(path)
		return nil
	})
	return err
}

// LinkRequest defines a projection operation onto an agent or workspace target.
type LinkRequest struct {
	SkillID    string
	Target     string // Agent ID (e.g. "claude-code") OR workspace directory path.
	AgentID    string // Optional agent adapter ID when Target is a workspace path (defaults to "claude-code").
	PreferCopy bool
}

// LinkSkill projects a managed skill into an agent's global skills dir or a workspace's project skills dir.
func (m *Manager) LinkSkill(req LinkRequest) (*ProjectionView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	rec, idx := manifest.FindSkill(req.SkillID)
	if idx == -1 {
		return nil, fmt.Errorf("%w: %s", store.ErrSkillNotFound, req.SkillID)
	}

	reg := m.registryFromManifest(manifest)
	targetType, targetID, agentID, targetDir, err := m.resolveProjectionTarget(reg, req.Target, req.AgentID)
	if err != nil {
		return nil, err
	}

	skillDir := m.store.ResolveSkillDir(*rec)
	if _, err := os.Stat(skillDir); err != nil {
		return nil, fmt.Errorf("skill %q backing directory %s missing: %w", rec.ID, skillDir, err)
	}

	targetPath := filepath.Join(targetDir, rec.ID)
	preferCopy := req.PreferCopy || manifest.Settings.DefaultLinkMode == linker.ModeCopy

	mode, err := linker.CreateLink(skillDir, targetPath, linker.LinkOptions{PreferCopy: preferCopy})
	if err != nil {
		return nil, err
	}

	hash := rec.ContentHash
	if h, hErr := linker.HashDir(skillDir); hErr == nil {
		hash = h
	}

	proj := store.Projection{
		TargetType:  targetType,
		TargetID:    targetID,
		AgentID:     agentID,
		Mode:        mode,
		TargetPath:  targetPath,
		ContentHash: hash,
		LinkedAt:    time.Now().UTC(),
	}

	_, err = m.store.Update(func(mf *store.Manifest) error {
		sk, i := mf.FindSkill(req.SkillID)
		if i == -1 {
			return fmt.Errorf("%w: %s", store.ErrSkillNotFound, req.SkillID)
		}
		sk.ContentHash = hash
		sk.UpdatedAt = time.Now().UTC()
		sk.UpsertProjection(proj)
		if targetType == store.TargetTypeWorkspace {
			_, _ = mf.AddWorkspace(targetID, "")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	info, _ := linker.InspectLink(targetPath, skillDir, mode, hash)
	return &ProjectionView{
		TargetType:     proj.TargetType,
		TargetID:       proj.TargetID,
		AgentID:        proj.AgentID,
		Mode:           proj.Mode,
		TargetPath:     proj.TargetPath,
		Status:         info.Status,
		StatusMessage:  info.Message,
		ResolvedTarget: info.ResolvedTarget,
		LinkedAt:       proj.LinkedAt,
	}, nil
}

// UnlinkRequest specifies which projection to remove.
type UnlinkRequest struct {
	SkillID    string
	Target     string // Agent ID or workspace path (or empty if TargetPath is given).
	AgentID    string // Optional agent ID for workspace targets.
	TargetPath string
}

// UnlinkSkill safely removes a skill's projection from an agent or workspace target.
func (m *Manager) UnlinkSkill(req UnlinkRequest) error {
	manifest, err := m.store.Load()
	if err != nil {
		return err
	}
	rec, idx := manifest.FindSkill(req.SkillID)
	if idx == -1 {
		return fmt.Errorf("%w: %s", store.ErrSkillNotFound, req.SkillID)
	}
	reg := m.registryFromManifest(manifest)
	skillDir := m.store.ResolveSkillDir(*rec)

	var matching []store.Projection
	if req.TargetPath != "" {
		clean := filepath.Clean(req.TargetPath)
		for _, p := range rec.Projections {
			if filepath.Clean(p.TargetPath) == clean {
				matching = append(matching, p)
			}
		}
	} else {
		targetType, targetID, agentID, targetDir, err := m.resolveProjectionTarget(reg, req.Target, req.AgentID)
		if err != nil {
			return err
		}
		expectedPath := filepath.Join(targetDir, rec.ID)
		for _, p := range rec.Projections {
			if filepath.Clean(p.TargetPath) == filepath.Clean(expectedPath) ||
				(p.TargetType == targetType && p.TargetID == targetID && (req.AgentID == "" || p.AgentID == agentID)) {
				matching = append(matching, p)
			}
		}
	}

	if len(matching) == 0 {
		return nil // Idempotent unlink.
	}

	for _, p := range matching {
		if err := linker.RemoveLink(p.TargetPath, p.Mode, skillDir); err != nil {
			return err
		}
	}

	_, err = m.store.Update(func(mf *store.Manifest) error {
		sk, i := mf.FindSkill(req.SkillID)
		if i == -1 {
			return nil
		}
		for _, p := range matching {
			sk.RemoveProjectionByPath(p.TargetPath)
		}
		sk.UpdatedAt = time.Now().UTC()
		return nil
	})
	return err
}

// PreviewAdd fetches and inspects a source without mutating the store. Caller must call Cleanup().
func (m *Manager) PreviewAdd(ctx context.Context, source string) (*fetcher.FetchPreview, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	return m.fetcher.Inspect(ctx, source, manifest)
}

// AddRequest configures installing skills from a URL or local path.
type AddRequest struct {
	Source      string
	SelectedIDs []string
	Targets     []string // Agent IDs or workspace paths to link immediately after install.
	Overwrite   bool
	PreferCopy  bool
}

// AddResult reports installed skills and any projections created during Add.
type AddResult struct {
	Spec      fetcher.SourceSpec `json:"spec"`
	Method    string             `json:"method"`
	Installed []SkillView        `json:"installed"`
}

// Add fetches a remote or local source, installs selected skills into the canonical store,
// and optionally links them to requested agent/workspace targets.
func (m *Manager) Add(ctx context.Context, req AddRequest) (*AddResult, error) {
	preview, err := m.PreviewAdd(ctx, req.Source)
	if err != nil {
		return nil, err
	}
	defer preview.Cleanup()

	records, err := fetcher.InstallFromPreview(m.store, preview, req.SelectedIDs, req.Overwrite)
	if err != nil {
		return nil, err
	}

	for _, rec := range records {
		for _, target := range req.Targets {
			if strings.TrimSpace(target) == "" {
				continue
			}
			if _, linkErr := m.LinkSkill(LinkRequest{
				SkillID:    rec.ID,
				Target:     target,
				PreferCopy: req.PreferCopy,
			}); linkErr != nil {
				return nil, fmt.Errorf("installed %q but failed to link to %q: %w", rec.ID, target, linkErr)
			}
		}
	}

	views := make([]SkillView, 0, len(records))
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	for _, rec := range records {
		if latest, idx := manifest.FindSkill(rec.ID); idx != -1 {
			views = append(views, m.buildSkillView(*latest))
		}
	}

	return &AddResult{
		Spec:      preview.Spec,
		Method:    preview.Method,
		Installed: views,
	}, nil
}

// UpdateSkill re-fetches a git-sourced skill, atomically refreshes canonical store files,
// and updates any copy-mode projections.
func (m *Manager) UpdateSkill(ctx context.Context, id string) (*SkillView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	rec, idx := manifest.FindSkill(id)
	if idx == -1 {
		return nil, fmt.Errorf("%w: %s", store.ErrSkillNotFound, id)
	}
	if rec.SourceType != store.SourceGit || rec.SourceURL == "" {
		return nil, fmt.Errorf("skill %q (source_type=%s) cannot be updated from a remote git URL", id, rec.SourceType)
	}

	source := rec.SourceURL
	if rec.SourceRef != "" || rec.SourceSubpath != "" {
		ref := rec.SourceRef
		if ref == "" {
			ref = "HEAD"
		}
		if rec.SourceSubpath != "" && strings.Contains(source, "github.com/") {
			source = fmt.Sprintf("%s/tree/%s/%s", strings.TrimRight(source, "/"), ref, strings.TrimLeft(rec.SourceSubpath, "/"))
		}
	}

	preview, err := m.fetcher.Inspect(ctx, source, manifest)
	if err != nil {
		return nil, err
	}
	defer preview.Cleanup()

	selected := []string{rec.ID}
	if len(preview.Candidates) == 1 {
		selected = []string{preview.Candidates[0].ID}
		// Preserve existing skill ID if renamed upstream.
		preview.Candidates[0].ID = rec.ID
	}

	if _, err := fetcher.InstallFromPreview(m.store, preview, selected, true); err != nil {
		return nil, err
	}

	// Re-sync any copy-mode projections.
	updatedManifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	updatedRec, idx := updatedManifest.FindSkill(id)
	if idx == -1 {
		return nil, fmt.Errorf("%w: %s", store.ErrSkillNotFound, id)
	}
	skillDir := m.store.ResolveSkillDir(*updatedRec)
	for i := range updatedRec.Projections {
		if updatedRec.Projections[i].Mode == linker.ModeCopy {
			if err := linker.ReplaceCopyDir(skillDir, updatedRec.Projections[i].TargetPath); err != nil {
				return nil, fmt.Errorf("re-sync copy projection %s: %w", updatedRec.Projections[i].TargetPath, err)
			}
			updatedRec.Projections[i].ContentHash = updatedRec.ContentHash
			updatedRec.Projections[i].LinkedAt = time.Now().UTC()
		}
	}
	if err := m.store.Save(updatedManifest); err != nil {
		return nil, err
	}

	sv := m.buildSkillView(*updatedRec)
	return &sv, nil
}

// RemoveSkill unlinks all projections, removes the skill from manifest.toml,
// and removes the canonical store directory (tracked-in-place files are NEVER deleted).
func (m *Manager) RemoveSkill(id string) error {
	manifest, err := m.store.Load()
	if err != nil {
		return err
	}
	rec, idx := manifest.FindSkill(id)
	if idx == -1 {
		return fmt.Errorf("%w: %s", store.ErrSkillNotFound, id)
	}

	skillDir := m.store.ResolveSkillDir(*rec)
	for _, p := range rec.Projections {
		if err := linker.RemoveLink(p.TargetPath, p.Mode, skillDir); err != nil {
			return fmt.Errorf("remove projection %s before uninstall: %w", p.TargetPath, err)
		}
	}

	// Guardrail: never delete files belonging to local-tracked skills.
	if rec.SourceType != store.SourceLocalTracked {
		canonical := m.store.CanonicalSkillDir(rec.ID)
		if filepath.Clean(skillDir) == filepath.Clean(canonical) {
			if err := os.RemoveAll(canonical); err != nil {
				return fmt.Errorf("delete canonical store dir %s: %w", canonical, err)
			}
		}
	}

	_, err = m.store.Update(func(mf *store.Manifest) error {
		mf.DeleteSkill(id)
		return nil
	})
	return err
}

// Scan finds all unmanaged scattered skills across global agent dirs, workspaces, and custom paths.
func (m *Manager) Scan() (*discovery.ScanResult, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	reg := m.registryFromManifest(manifest)
	return discovery.Scan(m.store, reg, manifest)
}

// Adopt moves an unmanaged skill into the canonical store and leaves a safe link in place.
func (m *Manager) Adopt(path string, opts discovery.AdoptOptions) (*SkillView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	reg := m.registryFromManifest(manifest)
	rec, err := discovery.Adopt(m.store, reg, path, opts)
	if err != nil {
		return nil, err
	}
	sv := m.buildSkillView(rec)
	return &sv, nil
}

// MergeResult reports a duplicate copy replaced by a link to its managed skill.
type MergeResult struct {
	Skill      SkillView `json:"skill"`
	Path       string    `json:"path"`
	BackupPath string    `json:"backup_path"`
}

// Merge replaces an unmanaged duplicate of a managed skill with a link to it, moving the copy to
// <home>/backups. Copies whose contents differ are refused unless force is set.
func (m *Manager) Merge(path string, force bool) (*MergeResult, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	reg := m.registryFromManifest(manifest)
	res, err := discovery.Merge(m.store, reg, path, discovery.MergeOptions{Force: force})
	if err != nil {
		return nil, err
	}
	return &MergeResult{Skill: m.buildSkillView(res.Skill), Path: path, BackupPath: res.BackupPath}, nil
}

// AdoptAllResult aggregates outcomes from batch adoption.
type AdoptAllResult struct {
	Adopted []SkillView   `json:"adopted"`
	Merged  []MergeResult `json:"merged"`
	Skipped []AdoptSkip   `json:"skipped"`
}

// AdoptSkip describes a skill skipped during AdoptAll (for example due to conflict or symlink).
type AdoptSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// AdoptAll scans and adopts all eligible unmanaged skills without overwriting conflicts;
// identical duplicates of managed skills are merged (replaced with links) instead.
func (m *Manager) AdoptAll(opts discovery.AdoptOptions) (*AdoptAllResult, error) {
	scanRes, err := m.Scan()
	if err != nil {
		return nil, err
	}
	res := &AdoptAllResult{
		Adopted: make([]SkillView, 0),
		Merged:  make([]MergeResult, 0),
		Skipped: make([]AdoptSkip, 0),
	}
	for _, u := range scanRes.Unmanaged {
		if u.Duplicate {
			mr, err := m.Merge(u.Path, false)
			if err != nil {
				res.Skipped = append(res.Skipped, AdoptSkip{Path: u.Path, Reason: err.Error()})
				continue
			}
			res.Merged = append(res.Merged, *mr)
			continue
		}
		if u.IsLink {
			res.Skipped = append(res.Skipped, AdoptSkip{
				Path:   u.Path,
				Reason: fmt.Sprintf("is a link to %s (adopt source or track in place instead)", u.LinkTarget),
			})
			continue
		}
		sv, err := m.Adopt(u.Path, opts)
		if err != nil {
			res.Skipped = append(res.Skipped, AdoptSkip{
				Path:   u.Path,
				Reason: err.Error(),
			})
			continue
		}
		res.Adopted = append(res.Adopted, *sv)
	}
	return res, nil
}

// Track indexes an unmanaged skill directory in place without moving its files.
func (m *Manager) Track(path string, opts discovery.TrackOptions) (*SkillView, error) {
	rec, err := discovery.TrackInPlace(m.store, path, opts)
	if err != nil {
		return nil, err
	}
	sv := m.buildSkillView(rec)
	return &sv, nil
}

// ScaffoldRequest configures creation of a new skill template.
type ScaffoldRequest struct {
	Name        string
	Description string
	License     string
	Author      string
	Tags        []string
	Targets     []string
	OutputDir   string // Optional: if set, scaffolds at OutputDir/<slug> and tracks in-place instead of canonical store.
}

// ScaffoldSkill creates a clean, validated SKILL.md skill directory and registers it.
func (m *Manager) ScaffoldSkill(req ScaffoldRequest) (*SkillView, error) {
	slug := parser.Slugify(req.Name)
	if slug == "" {
		return nil, errors.New("skill name must contain at least one alphanumeric character")
	}
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = fmt.Sprintf("Reusable agent skill for %s workflows.", slug)
	}

	fm := parser.Frontmatter{
		Name:        slug,
		Description: desc,
		License:     strings.TrimSpace(req.License),
		Author:      strings.TrimSpace(req.Author),
		Tags:        req.Tags,
		Version:     "0.1.0",
	}

	body := fmt.Sprintf(`# %s

## When to Use
Describe the exact tasks, triggers, and constraints where an agent should load this skill.

## Workflow
1. Inspect the relevant workspace files before making changes.
2. Execute the focused procedure and verify outputs with tests or checks.
3. Report concise, evidence-backed results.

## Guardrails
- Keep changes scoped to the request.
- Do not fabricate commands, paths, or tool outputs.
`, slug)

	content, err := parser.RenderSkillMD(fm, body)
	if err != nil {
		return nil, err
	}

	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	if _, idx := manifest.FindSkill(slug); idx != -1 {
		return nil, &linker.ConflictError{
			Path:         m.store.CanonicalSkillDir(slug),
			ExistingKind: "dir",
			Reason:       fmt.Sprintf("skill %q already exists in manifest", slug),
		}
	}

	var targetDir string
	sourceType := store.SourceScaffolded
	originalPath := ""
	storePath := ""

	if strings.TrimSpace(req.OutputDir) != "" {
		absOut, err := filepath.Abs(req.OutputDir)
		if err != nil {
			return nil, fmt.Errorf("resolve output dir: %w", err)
		}
		targetDir = filepath.Join(absOut, slug)
		sourceType = store.SourceLocalTracked
		originalPath = targetDir
		storePath = targetDir
	} else {
		if err := m.store.EnsureLayout(); err != nil {
			return nil, err
		}
		targetDir = m.store.CanonicalSkillDir(slug)
	}

	if _, err := os.Lstat(targetDir); err == nil {
		return nil, &linker.ConflictError{
			Path:         targetDir,
			ExistingKind: "dir",
			Reason:       "target scaffold directory already exists",
		}
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, fmt.Errorf("create scaffold dir %s: %w", targetDir, err)
	}
	skillFile := filepath.Join(targetDir, parser.SkillFileName)
	if err := os.WriteFile(skillFile, []byte(content), 0o644); err != nil {
		_ = os.RemoveAll(targetDir)
		return nil, fmt.Errorf("write %s: %w", skillFile, err)
	}

	hash, err := linker.HashDir(targetDir)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	rec := store.SkillRecord{
		ID:           slug,
		Name:         slug,
		Description:  desc,
		SourceType:   sourceType,
		OriginalPath: originalPath,
		StorePath:    storePath,
		ContentHash:  hash,
		InstalledAt:  now,
		UpdatedAt:    now,
		Projections:  []store.Projection{},
	}

	if _, err := m.store.Update(func(mf *store.Manifest) error {
		mf.UpsertSkill(rec)
		return nil
	}); err != nil {
		return nil, err
	}

	for _, t := range req.Targets {
		if strings.TrimSpace(t) == "" {
			continue
		}
		if _, err := m.LinkSkill(LinkRequest{SkillID: slug, Target: t}); err != nil {
			return nil, fmt.Errorf("scaffolded %q but failed to link to %q: %w", slug, t, err)
		}
	}

	updatedManifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	finalRec, _ := updatedManifest.FindSkill(slug)
	sv := m.buildSkillView(*finalRec)
	return &sv, nil
}

// ValidateSkill validates either a managed skill ID or an arbitrary filesystem path.
func (m *Manager) ValidateSkill(idOrPath string) (*parser.ParsedSkill, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	if rec, idx := manifest.FindSkill(idOrPath); idx != -1 {
		return parser.ParseDir(m.store.ResolveSkillDir(*rec))
	}
	info, statErr := os.Stat(idOrPath)
	if statErr == nil {
		if info.IsDir() {
			return parser.ParseDir(idOrPath)
		}
		if strings.EqualFold(filepath.Base(idOrPath), parser.SkillFileName) {
			return parser.ParseDir(filepath.Dir(idOrPath))
		}
	}
	return nil, fmt.Errorf("neither managed skill ID nor valid directory: %s", idOrPath)
}

// DoctorCheck runs all health checks without modifying disk state.
func (m *Manager) DoctorCheck() (*doctor.Report, error) {
	reg, err := m.Registry()
	if err != nil {
		return nil, err
	}
	return doctor.Check(m.store, reg)
}

// DoctorFix repairs safe auto-fixable issues (or one specific issueID when non-empty).
func (m *Manager) DoctorFix(issueID string) (*doctor.Report, error) {
	reg, err := m.Registry()
	if err != nil {
		return nil, err
	}
	return doctor.Fix(m.store, reg, issueID)
}

// SettingsView combines manifest settings, custom agents, and resolved home/store paths.
type SettingsView struct {
	HomeDir      string                    `json:"home_dir"`
	StoreDir     string                    `json:"store_dir"`
	ManifestPath string                    `json:"manifest_path"`
	DefaultMode  linker.Mode               `json:"platform_default_mode"`
	Settings     store.Settings            `json:"settings"`
	CustomAgents []store.CustomAgentConfig `json:"custom_agents"`
}

// GetSettings returns current configuration and store path metadata.
func (m *Manager) GetSettings() (*SettingsView, error) {
	manifest, err := m.store.Load()
	if err != nil {
		return nil, err
	}
	return &SettingsView{
		HomeDir:      m.store.HomeDir(),
		StoreDir:     m.store.StoreDir(),
		ManifestPath: m.store.ManifestPath(),
		DefaultMode:  linker.DefaultMode(),
		Settings:     manifest.Settings,
		CustomAgents: manifest.CustomAgents,
	}, nil
}

// UpdateSettings updates global settings and custom agent definitions in manifest.toml.
func (m *Manager) UpdateSettings(settings store.Settings, customAgents []store.CustomAgentConfig) (*SettingsView, error) {
	if settings.DefaultLinkMode == "" {
		settings.DefaultLinkMode = linker.ModeAuto
	}
	if _, err := m.store.Update(func(mf *store.Manifest) error {
		mf.Settings = settings
		if customAgents != nil {
			mf.CustomAgents = customAgents
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return m.GetSettings()
}

func (m *Manager) resolveProjectionTarget(reg *adapters.Registry, target, agentID string) (store.TargetType, string, string, string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return "", "", "", "", errors.New("target cannot be empty (specify an agent ID or workspace path)")
	}

	// 1. Check if target matches an agent adapter ID.
	if adapter, ok := reg.Get(t); ok {
		gdir := adapter.PrimaryGlobalDir()
		if gdir == "" {
			return "", "", "", "", fmt.Errorf("agent %q has no configured global skill directory", adapter.ID())
		}
		return store.TargetTypeAgent, adapter.ID(), adapter.ID(), gdir, nil
	}

	// 2. Otherwise treat target as a workspace path.
	absWS, err := filepath.Abs(t)
	if err != nil {
		return "", "", "", "", fmt.Errorf("resolve workspace target %q: %w", t, err)
	}
	info, err := os.Stat(absWS)
	if err != nil || !info.IsDir() {
		return "", "", "", "", fmt.Errorf("unknown agent %q and workspace directory does not exist at %s", target, absWS)
	}

	aid := strings.TrimSpace(agentID)
	if aid == "" {
		aid = "claude-code"
	}
	adapter, ok := reg.Get(aid)
	if !ok {
		return "", "", "", "", fmt.Errorf("unknown workspace agent adapter %q", aid)
	}
	rel := adapter.PrimaryProjectRelDir()
	if rel == "" {
		rel = filepath.Join(".agents", "skills")
	}
	return store.TargetTypeWorkspace, filepath.Clean(absWS), adapter.ID(), filepath.Join(absWS, rel), nil
}

func (m *Manager) buildSkillView(rec store.SkillRecord) SkillView {
	skillDir := m.store.ResolveSkillDir(rec)
	sv := SkillView{
		ID:            rec.ID,
		Name:          rec.Name,
		Description:   rec.Description,
		SourceType:    rec.SourceType,
		SourceURL:     rec.SourceURL,
		SourceSubpath: rec.SourceSubpath,
		SourceRef:     rec.SourceRef,
		OriginalPath:  rec.OriginalPath,
		SkillDir:      skillDir,
		ContentHash:   rec.ContentHash,
		InstalledAt:   rec.InstalledAt,
		UpdatedAt:     rec.UpdatedAt,
		Projections:   make([]ProjectionView, 0, len(rec.Projections)),
		Healthy:       true,
	}

	if parsed, err := parser.ParseDir(skillDir); parsed != nil {
		if parsed.Frontmatter.Name != "" {
			sv.Name = parsed.Frontmatter.Name
		}
		if parsed.Frontmatter.Description != "" {
			sv.Description = parsed.Frontmatter.Description
		}
		sv.Tags = parsed.Frontmatter.Tags
		sv.License = parsed.Frontmatter.License
		sv.Version = parsed.Frontmatter.Version
		sv.Author = parsed.Frontmatter.Author
		for _, iss := range parsed.Issues {
			if iss.Severity == parser.SeverityError {
				sv.ErrorCount++
			} else {
				sv.WarningCount++
			}
		}
	} else if err != nil {
		sv.ErrorCount++
	}

	expectedHash := rec.ContentHash
	if curHash, err := linker.HashDir(skillDir); err == nil {
		expectedHash = curHash
	}

	for _, p := range rec.Projections {
		info, _ := linker.InspectLink(p.TargetPath, skillDir, p.Mode, expectedHash)
		status := info.Status
		if status == "" {
			status = linker.StatusBroken
		}
		if status != linker.StatusOK {
			if status == linker.StatusDrift {
				sv.WarningCount++
			} else {
				sv.ErrorCount++
			}
		}
		sv.Projections = append(sv.Projections, ProjectionView{
			TargetType:     p.TargetType,
			TargetID:       p.TargetID,
			AgentID:        p.AgentID,
			Mode:           p.Mode,
			TargetPath:     p.TargetPath,
			Status:         status,
			StatusMessage:  info.Message,
			ResolvedTarget: info.ResolvedTarget,
			LinkedAt:       p.LinkedAt,
		})
	}

	sv.Healthy = sv.ErrorCount == 0 && sv.WarningCount == 0
	return sv
}

func hasAgentProjection(rec store.SkillRecord, agentID string) bool {
	for _, p := range rec.Projections {
		if p.TargetType == store.TargetTypeAgent && p.TargetID == agentID {
			return true
		}
	}
	return false
}

func hasWorkspaceProjection(rec store.SkillRecord, wsPath string) bool {
	for _, p := range rec.Projections {
		if p.TargetType == store.TargetTypeWorkspace && filepath.Clean(p.TargetID) == wsPath {
			return true
		}
	}
	return false
}

func matchScore(sv SkillView, body, query string) int {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 1
	}
	score := 0
	idLower := strings.ToLower(sv.ID)
	nameLower := strings.ToLower(sv.Name)
	descLower := strings.ToLower(sv.Description)

	if idLower == q || nameLower == q {
		score += 100
	}
	if strings.HasPrefix(idLower, q) || strings.HasPrefix(nameLower, q) {
		score += 60
	}
	if strings.Contains(idLower, q) || strings.Contains(nameLower, q) {
		score += 40
	}
	if strings.Contains(descLower, q) {
		score += 20
	}
	for _, tag := range sv.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			score += 25
		}
	}
	if body != "" && strings.Contains(strings.ToLower(body), q) {
		score += 10
	}

	// Tokenized multi-word fallback.
	if score == 0 {
		tokens := strings.Fields(q)
		if len(tokens) > 1 {
			haystack := idLower + " " + nameLower + " " + descLower + " " + strings.ToLower(strings.Join(sv.Tags, " ")) + " " + strings.ToLower(body)
			allMatch := true
			for _, tok := range tokens {
				if !strings.Contains(haystack, tok) {
					allMatch = false
					break
				}
			}
			if allMatch {
				score = 15
			}
		}
	}
	return score
}

func buildFileTree(root string, maxDepth int) ([]FileNode, error) {
	return readDirTree(root, root, 0, maxDepth)
}

func readDirTree(root, current string, depth, maxDepth int) ([]FileNode, error) {
	if depth > maxDepth {
		return nil, nil
	}
	entries, err := os.ReadDir(current)
	if err != nil {
		return nil, err
	}

	nodes := make([]FileNode, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if name == ".git" || name == ".DS_Store" || name == "Thumbs.db" {
			continue
		}
		full := filepath.Join(current, name)
		rel, err := filepath.Rel(root, full)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		node := FileNode{
			Name:    name,
			RelPath: filepath.ToSlash(rel),
			IsDir:   e.IsDir(),
		}
		if e.IsDir() {
			children, _ := readDirTree(root, full, depth+1, maxDepth)
			node.Children = children
		} else {
			node.Size = info.Size()
		}
		nodes = append(nodes, node)
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].IsDir != nodes[j].IsDir {
			return nodes[i].IsDir
		}
		if nodes[i].Name == parser.SkillFileName {
			return true
		}
		if nodes[j].Name == parser.SkillFileName {
			return false
		}
		return nodes[i].Name < nodes[j].Name
	})

	return nodes, nil
}

// Ignore unused import safeguard for fs.
var _ fs.FileMode
