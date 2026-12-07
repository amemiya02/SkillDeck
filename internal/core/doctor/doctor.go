package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/parser"
	"github.com/skillx/skilldeck/internal/core/store"
)

// Severity classifies diagnostic issue urgency.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// IssueKind identifies the category of a Doctor finding.
type IssueKind string

const (
	KindMissingStoreDir    IssueKind = "missing_store_dir"
	KindBrokenLink         IssueKind = "broken_link"
	KindMissingLink        IssueKind = "missing_link"
	KindWrongTarget        IssueKind = "wrong_target"
	KindLinkConflict       IssueKind = "link_conflict"
	KindCopyDrift          IssueKind = "copy_drift"
	KindStoreHashDrift     IssueKind = "store_hash_drift"
	KindNameCollision      IssueKind = "name_collision"
	KindInvalidFrontmatter IssueKind = "invalid_frontmatter"
	KindUnmanagedSkill     IssueKind = "unmanaged_skill"
)

// Issue represents a single diagnostic finding discovered by Doctor.
type Issue struct {
	ID          string    `json:"id"`
	Kind        IssueKind `json:"kind"`
	Severity    Severity  `json:"severity"`
	SkillID     string    `json:"skill_id,omitempty"`
	TargetPath  string    `json:"target_path,omitempty"`
	AgentID     string    `json:"agent_id,omitempty"`
	Message     string    `json:"message"`
	Remediation string    `json:"remediation,omitempty"`
	AutoFixable bool      `json:"auto_fixable"`
	Fixed       bool      `json:"fixed,omitempty"`
	FixError    string    `json:"fix_error,omitempty"`
}

// Report aggregates all diagnostic findings and repair outcomes.
type Report struct {
	CheckedAt    time.Time `json:"checked_at"`
	SkillCount   int       `json:"skill_count"`
	Healthy      bool      `json:"healthy"`
	ErrorCount   int       `json:"error_count"`
	WarningCount int       `json:"warning_count"`
	InfoCount    int       `json:"info_count"`
	FixedCount   int       `json:"fixed_count"`
	Issues       []Issue   `json:"issues"`
}

// Check runs a comprehensive non-destructive health audit across the store,
// projections, frontmatter, collisions, and scattered unmanaged skills.
func Check(st *store.Store, reg *adapters.Registry) (*Report, error) {
	manifest, err := st.Load()
	if err != nil {
		return nil, err
	}

	report := &Report{
		CheckedAt:  time.Now().UTC(),
		SkillCount: len(manifest.Skills),
		Issues:     make([]Issue, 0),
	}

	targetPathOwners := make(map[string][]string)

	for _, sk := range manifest.Skills {
		skillDir := st.ResolveSkillDir(sk)

		// 1. Verify backing store/tracked directory exists.
		if info, err := os.Stat(skillDir); err != nil || !info.IsDir() {
			report.Issues = append(report.Issues, Issue{
				ID:          fmt.Sprintf("missing-store:%s", sk.ID),
				Kind:        KindMissingStoreDir,
				Severity:    SeverityError,
				SkillID:     sk.ID,
				TargetPath:  skillDir,
				Message:     fmt.Sprintf("backing directory for skill %q is missing at %s", sk.ID, skillDir),
				Remediation: "re-install the skill or remove the stale manifest entry",
				AutoFixable: false,
			})
			continue
		}

		// 2. Verify content hash drift against manifest.
		currentHash, hashErr := linker.HashDir(skillDir)
		if hashErr == nil && sk.ContentHash != "" && currentHash != sk.ContentHash {
			report.Issues = append(report.Issues, Issue{
				ID:          fmt.Sprintf("store-drift:%s", sk.ID),
				Kind:        KindStoreHashDrift,
				Severity:    SeverityWarning,
				SkillID:     sk.ID,
				TargetPath:  skillDir,
				Message:     fmt.Sprintf("skill %q contents changed on disk since manifest was updated", sk.ID),
				Remediation: "run `sd doctor --fix` to refresh content hash and sync copy projections",
				AutoFixable: true,
			})
		}

		// 3. Validate SKILL.md frontmatter.
		parsed, parseErr := parser.ParseDir(skillDir)
		if parseErr != nil && parsed == nil {
			report.Issues = append(report.Issues, Issue{
				ID:          fmt.Sprintf("frontmatter:%s:read", sk.ID),
				Kind:        KindInvalidFrontmatter,
				Severity:    SeverityError,
				SkillID:     sk.ID,
				TargetPath:  filepath.Join(skillDir, parser.SkillFileName),
				Message:     fmt.Sprintf("cannot read SKILL.md for %q: %v", sk.ID, parseErr),
				Remediation: "create or restore a valid SKILL.md with YAML frontmatter",
				AutoFixable: false,
			})
		} else if parsed != nil {
			for _, vi := range parsed.Issues {
				sev := SeverityWarning
				if vi.Severity == parser.SeverityError {
					sev = SeverityError
				}
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("frontmatter:%s:%s", sk.ID, vi.Code),
					Kind:        KindInvalidFrontmatter,
					Severity:    sev,
					SkillID:     sk.ID,
					TargetPath:  parsed.FilePath,
					Message:     fmt.Sprintf("skill %q frontmatter: %s", sk.ID, vi.Message),
					Remediation: "edit SKILL.md frontmatter to resolve validation finding",
					AutoFixable: false,
				})
			}
		}

		// 4. Inspect each projection link / copy.
		expectedHash := currentHash
		if expectedHash == "" {
			expectedHash = sk.ContentHash
		}
		for _, proj := range sk.Projections {
			cleanTarget := filepath.Clean(proj.TargetPath)
			targetPathOwners[cleanTarget] = append(targetPathOwners[cleanTarget], sk.ID)

			info, inspectErr := linker.InspectLink(cleanTarget, skillDir, proj.Mode, expectedHash)
			if inspectErr != nil {
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("link-err:%s:%s", sk.ID, cleanTarget),
					Kind:        KindBrokenLink,
					Severity:    SeverityError,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("unable to inspect projection %s: %v", cleanTarget, inspectErr),
					AutoFixable: false,
				})
				continue
			}

			switch info.Status {
			case linker.StatusOK:
				// Healthy.
			case linker.StatusMissing:
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("missing-link:%s:%s", sk.ID, cleanTarget),
					Kind:        KindMissingLink,
					Severity:    SeverityError,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("projection for %q is missing at %s", sk.ID, cleanTarget),
					Remediation: "run `sd doctor --fix` to recreate the link",
					AutoFixable: true,
				})
			case linker.StatusBroken:
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("broken-link:%s:%s", sk.ID, cleanTarget),
					Kind:        KindBrokenLink,
					Severity:    SeverityError,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("broken projection link for %q at %s: %s", sk.ID, cleanTarget, info.Message),
					Remediation: "run `sd doctor --fix` to repair the link",
					AutoFixable: true,
				})
			case linker.StatusWrongTarget:
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("wrong-target:%s:%s", sk.ID, cleanTarget),
					Kind:        KindWrongTarget,
					Severity:    SeverityError,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("projection %s points to %s instead of %s", cleanTarget, info.ResolvedTarget, skillDir),
					Remediation: "inspect and relink explicitly so foreign target is not accidentally replaced",
					AutoFixable: false,
				})
			case linker.StatusConflict:
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("conflict:%s:%s", sk.ID, cleanTarget),
					Kind:        KindLinkConflict,
					Severity:    SeverityError,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("unmanaged path blocks projection for %q at %s (%s)", sk.ID, cleanTarget, info.Message),
					Remediation: "adopt, move, or remove the unmanaged path manually before relinking",
					AutoFixable: false,
				})
			case linker.StatusDrift:
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("copy-drift:%s:%s", sk.ID, cleanTarget),
					Kind:        KindCopyDrift,
					Severity:    SeverityWarning,
					SkillID:     sk.ID,
					TargetPath:  cleanTarget,
					AgentID:     proj.AgentID,
					Message:     fmt.Sprintf("copy projection for %q at %s has drifted from canonical store", sk.ID, cleanTarget),
					Remediation: "run `sd doctor --fix` to re-sync copy from canonical store",
					AutoFixable: true,
				})
			}
		}
	}

	// 5. Detect projection path collisions across different skills.
	for targetPath, owners := range targetPathOwners {
		if len(owners) > 1 {
			sort.Strings(owners)
			report.Issues = append(report.Issues, Issue{
				ID:          fmt.Sprintf("collision:%s", targetPath),
				Kind:        KindNameCollision,
				Severity:    SeverityError,
				TargetPath:  targetPath,
				Message:     fmt.Sprintf("multiple skills (%v) project to the same target path %s", owners, targetPath),
				Remediation: "unlink or rename one of the colliding skills",
				AutoFixable: false,
			})
		}
	}

	// 6. Surface scattered unmanaged skills & name collisions with managed skills.
	if scanRes, scanErr := discovery.Scan(st, reg, manifest); scanErr == nil {
		for _, u := range scanRes.Unmanaged {
			if u.HasConflict && u.Duplicate {
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("name-collision:%s", u.Path),
					Kind:        KindNameCollision,
					Severity:    SeverityWarning,
					SkillID:     u.ConflictWithSkill,
					TargetPath:  u.Path,
					AgentID:     u.AgentID,
					Message:     fmt.Sprintf("duplicate copy of managed skill %q at %s (identical contents)", u.ConflictWithSkill, u.Path),
					Remediation: "run `sd doctor --fix` to replace the copy with a link (the copy is moved to backups)",
					AutoFixable: true,
				})
			} else if u.HasConflict {
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("name-collision:%s", u.Path),
					Kind:        KindNameCollision,
					Severity:    SeverityWarning,
					SkillID:     u.ConflictWithSkill,
					TargetPath:  u.Path,
					AgentID:     u.AgentID,
					Message:     fmt.Sprintf("copy of managed skill %q at %s differs from the library version", u.ConflictWithSkill, u.Path),
					Remediation: fmt.Sprintf("keep the library version with `sd merge --force %s` (the copy is moved to backups), or adopt it under a new ID", u.Path),
					AutoFixable: false,
				})
			} else {
				report.Issues = append(report.Issues, Issue{
					ID:          fmt.Sprintf("unmanaged:%s", u.Path),
					Kind:        KindUnmanagedSkill,
					Severity:    SeverityInfo,
					TargetPath:  u.Path,
					AgentID:     u.AgentID,
					Message:     fmt.Sprintf("unmanaged skill %q discovered at %s", u.Name, u.Path),
					Remediation: fmt.Sprintf("run `sd adopt %s` or `sd track %s`", u.Path, u.Path),
					AutoFixable: false,
				})
			}
		}
	}

	finalizeReport(report)
	return report, nil
}

// Fix repairs all safe auto-fixable issues (or only the specified issueID when non-empty).
// Guardrail: never deletes unmanaged real directories or overwrites foreign links; identical
// duplicate copies are moved to <home>/backups before being replaced with a link.
func Fix(st *store.Store, reg *adapters.Registry, issueID string) (*Report, error) {
	initial, err := Check(st, reg)
	if err != nil {
		return nil, err
	}

	manifest, err := st.Load()
	if err != nil {
		return nil, err
	}

	manifestDirty := false
	fixedCount := 0

	for i := range initial.Issues {
		iss := &initial.Issues[i]
		if issueID != "" && iss.ID != issueID {
			continue
		}
		if !iss.AutoFixable || iss.Kind == KindNameCollision {
			continue
		}

		sk, idx := manifest.FindSkill(iss.SkillID)
		if idx == -1 {
			continue
		}
		skillDir := st.ResolveSkillDir(*sk)

		switch iss.Kind {
		case KindStoreHashDrift:
			hash, hashErr := linker.HashDir(skillDir)
			if hashErr != nil {
				iss.FixError = hashErr.Error()
				continue
			}
			sk.ContentHash = hash
			sk.UpdatedAt = time.Now().UTC()
			manifestDirty = true
			iss.Fixed = true
			fixedCount++

		case KindMissingLink, KindBrokenLink:
			proj := findProjection(sk, iss.TargetPath)
			if proj == nil {
				continue
			}
			if iss.Kind == KindBrokenLink {
				// Only remove if it is a verified symlink/junction (never a real dir).
				if remErr := linker.RemoveLink(proj.TargetPath, proj.Mode, ""); remErr != nil {
					iss.FixError = remErr.Error()
					continue
				}
			}
			mode, linkErr := linker.CreateLink(skillDir, proj.TargetPath, linker.LinkOptions{
				PreferCopy: proj.Mode == linker.ModeCopy,
			})
			if linkErr != nil {
				iss.FixError = linkErr.Error()
				continue
			}
			proj.Mode = mode
			proj.LinkedAt = time.Now().UTC()
			if hash, hErr := linker.HashDir(skillDir); hErr == nil {
				proj.ContentHash = hash
			}
			manifestDirty = true
			iss.Fixed = true
			fixedCount++

		case KindCopyDrift:
			proj := findProjection(sk, iss.TargetPath)
			if proj == nil || proj.Mode != linker.ModeCopy {
				continue
			}
			if repErr := linker.ReplaceCopyDir(skillDir, proj.TargetPath); repErr != nil {
				iss.FixError = repErr.Error()
				continue
			}
			if hash, hErr := linker.HashDir(skillDir); hErr == nil {
				sk.ContentHash = hash
				proj.ContentHash = hash
			}
			proj.LinkedAt = time.Now().UTC()
			manifestDirty = true
			iss.Fixed = true
			fixedCount++
		}
	}

	if manifestDirty {
		if err := st.Save(manifest); err != nil {
			return nil, fmt.Errorf("persist manifest after doctor fix: %w", err)
		}
	}

	// Duplicate merges write the manifest themselves, so they run after the batch save above.
	for i := range initial.Issues {
		iss := &initial.Issues[i]
		if iss.Kind != KindNameCollision || !iss.AutoFixable || (issueID != "" && iss.ID != issueID) {
			continue
		}
		if _, mErr := discovery.Merge(st, reg, iss.TargetPath, discovery.MergeOptions{}); mErr != nil {
			iss.FixError = mErr.Error()
			continue
		}
		iss.Fixed = true
		fixedCount++
	}

	initial.FixedCount = fixedCount
	finalizeReport(initial)
	return initial, nil
}

func findProjection(sk *store.SkillRecord, targetPath string) *store.Projection {
	clean := filepath.Clean(targetPath)
	for i := range sk.Projections {
		if filepath.Clean(sk.Projections[i].TargetPath) == clean {
			return &sk.Projections[i]
		}
	}
	return nil
}

func finalizeReport(r *Report) {
	sort.Slice(r.Issues, func(i, j int) bool {
		if r.Issues[i].Severity != r.Issues[j].Severity {
			return severityRank(r.Issues[i].Severity) < severityRank(r.Issues[j].Severity)
		}
		return r.Issues[i].ID < r.Issues[j].ID
	})

	r.ErrorCount = 0
	r.WarningCount = 0
	r.InfoCount = 0
	for _, iss := range r.Issues {
		if iss.Fixed {
			continue
		}
		switch iss.Severity {
		case SeverityError:
			r.ErrorCount++
		case SeverityWarning:
			r.WarningCount++
		case SeverityInfo:
			r.InfoCount++
		}
	}
	r.Healthy = r.ErrorCount == 0 && r.WarningCount == 0
}

func severityRank(s Severity) int {
	switch s {
	case SeverityError:
		return 0
	case SeverityWarning:
		return 1
	default:
		return 2
	}
}
