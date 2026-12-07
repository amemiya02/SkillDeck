package metaskill

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// SkillID is the canonical identifier of the embedded bootstrapping meta-skill.
const SkillID = "skill-manager"

//go:embed SKILL.md
var skillMDBytes []byte

// Content returns the embedded skill-manager SKILL.md content.
func Content() string {
	return string(skillMDBytes)
}

// InstallResult summarizes a meta-skill bootstrap installation.
type InstallResult struct {
	Skill         core.SkillView `json:"skill"`
	LinkedTargets []string       `json:"linked_targets"`
	Skipped       []string       `json:"skipped,omitempty"`
}

// Install writes the embedded skill-manager meta-skill into the canonical store
// and projects it to specified targets (or all detected installed agents when targets is empty).
func Install(mgr *core.Manager, targets []string, force bool) (*InstallResult, error) {
	st := mgr.Store()
	if err := st.EnsureLayout(); err != nil {
		return nil, err
	}

	canonicalDir := st.CanonicalSkillDir(SkillID)
	manifest, err := st.Load()
	if err != nil {
		return nil, err
	}
	existing, idx := manifest.FindSkill(SkillID)

	if err := os.MkdirAll(canonicalDir, 0o755); err != nil {
		return nil, fmt.Errorf("create meta-skill dir %s: %w", canonicalDir, err)
	}
	skillPath := filepath.Join(canonicalDir, parser.SkillFileName)
	if _, statErr := os.Stat(skillPath); statErr == nil && !force && idx != -1 {
		// Still ensure latest embedded content when force is true, or keep existing if present.
	} else {
		if err := os.WriteFile(skillPath, skillMDBytes, 0o644); err != nil {
			return nil, fmt.Errorf("write meta-skill %s: %w", skillPath, err)
		}
	}
	if force {
		if err := os.WriteFile(skillPath, skillMDBytes, 0o644); err != nil {
			return nil, fmt.Errorf("overwrite meta-skill %s: %w", skillPath, err)
		}
	}

	parsed, err := parser.ParseDir(canonicalDir)
	if err != nil {
		return nil, fmt.Errorf("parse embedded meta-skill: %w", err)
	}
	hash, err := linker.HashDir(canonicalDir)
	if err != nil {
		return nil, fmt.Errorf("hash meta-skill: %w", err)
	}

	now := time.Now().UTC()
	rec := store.SkillRecord{
		ID:          SkillID,
		Name:        parsed.Frontmatter.Name,
		Description: parsed.Frontmatter.Description,
		SourceType:  store.SourceScaffolded,
		ContentHash: hash,
		InstalledAt: now,
		UpdatedAt:   now,
		Projections: []store.Projection{},
	}
	if existing != nil {
		rec.InstalledAt = existing.InstalledAt
		rec.Projections = existing.Projections
	}

	if _, err := st.Update(func(m *store.Manifest) error {
		m.UpsertSkill(rec)
		return nil
	}); err != nil {
		return nil, err
	}

	// Determine target agents.
	resolvedTargets := make([]string, 0, len(targets))
	for _, t := range targets {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			resolvedTargets = append(resolvedTargets, trimmed)
		}
	}
	if len(resolvedTargets) == 0 {
		reg, err := mgr.Registry()
		if err != nil {
			return nil, err
		}
		for _, a := range reg.Detected() {
			resolvedTargets = append(resolvedTargets, a.ID())
		}
	}

	res := &InstallResult{
		LinkedTargets: make([]string, 0, len(resolvedTargets)),
		Skipped:       make([]string, 0),
	}

	for _, target := range resolvedTargets {
		if _, err := mgr.LinkSkill(core.LinkRequest{
			SkillID: SkillID,
			Target:  target,
		}); err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", target, err))
			continue
		}
		res.LinkedTargets = append(res.LinkedTargets, target)
	}

	detail, err := mgr.InspectSkill(SkillID)
	if err != nil {
		return nil, err
	}
	res.Skill = detail.SkillView
	return res, nil
}
