package discovery

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// BackupDirName holds agent copies that Merge replaced with links: <home>/backups/<stamp>/<agent>/<dir>.
const BackupDirName = "backups"

// MergeOptions controls Merge.
type MergeOptions struct {
	// Force replaces a copy whose contents differ from the managed skill (the copy is still backed up).
	Force bool
}

// MergeResult reports what Merge did.
type MergeResult struct {
	Skill      store.SkillRecord `json:"skill"`
	BackupPath string            `json:"backup_path"`
}

// Merge resolves a duplicate: an unmanaged skill directory whose name matches an existing managed skill.
// The directory is moved into <home>/backups (never deleted) and replaced with a projection of the
// managed skill, so the agent keeps the skill and the library holds one copy. Copies that differ from
// the managed skill are refused unless opts.Force is set.
func Merge(st *store.Store, reg *adapters.Registry, srcPath string, opts MergeOptions) (*MergeResult, error) {
	absSrc, err := filepath.Abs(srcPath)
	if err != nil {
		return nil, fmt.Errorf("resolve path %s: %w", srcPath, err)
	}
	cleanSrc := filepath.Clean(absSrc)

	info, err := os.Lstat(cleanSrc)
	if err != nil {
		return nil, fmt.Errorf("inspect skill path %s: %w", cleanSrc, err)
	}
	if isLink, target := linker.ReadLinkTarget(cleanSrc); isLink {
		return nil, &linker.ConflictError{Path: cleanSrc, ExistingKind: "link", ExistingTarget: target,
			Reason: "refusing to merge a symlink/junction; only real duplicate directories are merged"}
	}
	if !info.IsDir() || !hasSkillMD(cleanSrc) {
		return nil, fmt.Errorf("path %s is not a skill directory", cleanSrc)
	}

	manifest, err := st.Load()
	if err != nil {
		return nil, err
	}
	sk, idx := manifest.FindSkill(suggestedIDForDir(cleanSrc))
	if idx == -1 {
		return nil, fmt.Errorf("no managed skill matches %s; adopt it instead", cleanSrc)
	}
	skillDir := st.ResolveSkillDir(*sk)
	if isWithinDir(cleanSrc, skillDir) || isWithinDir(skillDir, cleanSrc) {
		return nil, fmt.Errorf("path %s is the managed skill's own directory", cleanSrc)
	}

	canonHash, err := linker.HashDir(skillDir)
	if err != nil {
		return nil, fmt.Errorf("hash managed skill %q: %w", sk.ID, err)
	}
	if !opts.Force {
		srcHash, err := linker.HashDir(cleanSrc)
		if err != nil {
			return nil, fmt.Errorf("hash %s: %w", cleanSrc, err)
		}
		if srcHash != canonHash {
			return nil, &linker.ConflictError{Path: cleanSrc, ExistingKind: "dir",
				Reason: fmt.Sprintf("contents differ from managed skill %q; merge with force to keep the library version (the copy is backed up)", sk.ID)}
		}
	}

	agentID, scope := reg.MatchAgentForDir(filepath.Dir(cleanSrc))
	group := agentID
	if group == "" {
		group = "other"
	}
	backup := uniquePath(filepath.Join(st.HomeDir(), BackupDirName, time.Now().UTC().Format("20060102-150405"), group, filepath.Base(cleanSrc)))
	if err := os.MkdirAll(filepath.Dir(backup), 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}
	if err := linker.SafeMoveDir(cleanSrc, backup); err != nil {
		return nil, fmt.Errorf("move duplicate to backup: %w", err)
	}

	preferCopy := manifest.Settings.DefaultLinkMode == linker.ModeCopy
	mode, linkErr := linker.CreateLink(skillDir, cleanSrc, linker.LinkOptions{PreferCopy: preferCopy})
	if linkErr != nil {
		_ = linker.SafeMoveDir(backup, cleanSrc)
		return nil, fmt.Errorf("link %s to managed skill (rolled back): %w", cleanSrc, linkErr)
	}

	targetType, targetID := projectionTarget(cleanSrc, agentID, scope, manifest.Workspaces)
	now := time.Now().UTC()
	proj := store.Projection{TargetType: targetType, TargetID: targetID, AgentID: agentID, Mode: mode,
		TargetPath: cleanSrc, ContentHash: canonHash, LinkedAt: now}

	var saved store.SkillRecord
	if _, err := st.Update(func(m *store.Manifest) error {
		rec, i := m.FindSkill(sk.ID)
		if i == -1 {
			return fmt.Errorf("skill %q disappeared from manifest", sk.ID)
		}
		rec.Projections = append(rec.Projections, proj)
		rec.UpdatedAt = now
		saved = *rec
		return nil
	}); err != nil {
		// The link is in place and the copy is in backup; doctor will surface the unrecorded link.
		return nil, fmt.Errorf("save manifest after merge (copy kept at %s): %w", backup, err)
	}
	return &MergeResult{Skill: saved, BackupPath: backup}, nil
}

// suggestedIDForDir mirrors Scan's ID derivation so Merge finds the same managed skill Scan reported.
func suggestedIDForDir(dir string) string {
	name := filepath.Base(dir)
	if parsed, _ := parser.ParseDir(dir); parsed != nil && parsed.Frontmatter.Name != "" {
		name = parsed.Frontmatter.Name
	}
	if id := parser.Slugify(name); id != "" {
		return id
	}
	if id := parser.Slugify(filepath.Base(dir)); id != "" {
		return id
	}
	return "skill"
}

// projectionTarget mirrors Adopt's choice of target type/ID for a path inside an agent or workspace dir.
func projectionTarget(path, agentID, scope string, workspaces []store.WorkspaceRecord) (store.TargetType, string) {
	if scope != "workspace" && agentID != "" {
		return store.TargetTypeAgent, agentID
	}
	if ws := findContainingWorkspace(path, workspaces); ws != "" {
		return store.TargetTypeWorkspace, ws
	}
	if agentID == "" {
		return store.TargetTypeWorkspace, filepath.Dir(path)
	}
	return store.TargetTypeAgent, agentID
}

func uniquePath(p string) string {
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return p
	}
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s-%d", p, i)
		if _, err := os.Lstat(c); os.IsNotExist(err) {
			return c
		}
	}
}
