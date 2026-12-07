package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/store"
)

func writeSkill(t *testing.T, dir, name, desc string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + desc + "\n---\n\n# " + name + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanIgnoresNoiseAndFindsGlobalAndWorkspaceSkills(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	ws := filepath.Join(root, "workspace-app")

	// Global unmanaged skill in Claude Code.
	claudeSkill := filepath.Join(userHome, ".claude", "skills", "global-helper")
	writeSkill(t, claudeSkill, "global-helper", "Global skill in Claude")

	// Workspace skill in .cursor/skills.
	wsSkill := filepath.Join(ws, ".cursor", "skills", "repo-lint")
	writeSkill(t, wsSkill, "repo-lint", "Workspace private skill")

	// Noise skills inside ignored directories MUST NOT be discovered!
	writeSkill(t, filepath.Join(ws, "node_modules", "pkg", "fake-skill"), "fake-node", "Should be ignored")
	writeSkill(t, filepath.Join(ws, ".git", "hooks", "git-skill"), "fake-git", "Should be ignored")
	writeSkill(t, filepath.Join(ws, "vendor", "dep", "vendor-skill"), "fake-vendor", "Should be ignored")
	writeSkill(t, filepath.Join(ws, "dist", "bundle", "dist-skill"), "fake-dist", "Should be ignored")
	writeSkill(t, filepath.Join(ws, "target", "debug", "target-skill"), "fake-target", "Should be ignored")

	st, err := store.New(stHome)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Update(func(m *store.Manifest) error {
		_, err := m.AddWorkspace(ws, "workspace-app")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reg := adapters.NewRegistry(userHome, nil, adapters.WithLookupPath(nil))
	res, err := Scan(st, reg, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if len(res.Unmanaged) != 2 {
		t.Fatalf("expected exactly 2 unmanaged skills, got %d: %+v", len(res.Unmanaged), res.Unmanaged)
	}
	found := map[string]DiscoveredSkill{}
	for _, u := range res.Unmanaged {
		found[u.Name] = u
	}
	if g, ok := found["global-helper"]; !ok || g.Scope != ScopeGlobal || g.AgentID != "claude-code" {
		t.Errorf("unexpected global discovery: %+v", g)
	}
	if w, ok := found["repo-lint"]; !ok || w.Scope != ScopeWorkspace || w.AgentID != "cursor" {
		t.Errorf("unexpected workspace discovery: %+v", w)
	}
}

func TestAdoptMovesToStoreAndLinksBack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")

	origDir := filepath.Join(userHome, ".claude", "skills", "deploy-check")
	writeSkill(t, origDir, "deploy-check", "Pre-deploy verification checklist")

	st, err := store.New(stHome)
	if err != nil {
		t.Fatal(err)
	}
	reg := adapters.NewRegistry(userHome, nil, adapters.WithLookupPath(nil))

	rec, err := Adopt(st, reg, origDir, AdoptOptions{})
	if err != nil {
		t.Fatalf("Adopt failed: %v", err)
	}

	if rec.ID != "deploy-check" || rec.SourceType != store.SourceLocalAdopted {
		t.Fatalf("unexpected adopted record: %+v", rec)
	}

	// Canonical store must now hold the real skill files.
	canonical := st.CanonicalSkillDir("deploy-check")
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatalf("canonical store missing SKILL.md: %v", err)
	}

	// Original location must now be a healthy link back to canonical store.
	info, err := linker.InspectLink(origDir, canonical, linker.DefaultMode(), rec.ContentHash)
	if err != nil {
		t.Fatalf("InspectLink failed: %v", err)
	}
	if info.Status != linker.StatusOK {
		t.Fatalf("expected healthy replacement link, got %+v", info)
	}

	// Subsequent scan must report zero unmanaged skills!
	scanRes, err := Scan(st, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(scanRes.Unmanaged) != 0 {
		t.Fatalf("expected 0 unmanaged skills after Adopt, got %+v", scanRes.Unmanaged)
	}
}

func TestTrackInPlaceLeavesFilesUntouched(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stHome := filepath.Join(root, "skilldeck")
	wsSkill := filepath.Join(root, "repo", ".claude", "skills", "git-committed")
	writeSkill(t, wsSkill, "git-committed", "Tracked in-place project skill")

	st, err := store.New(stHome)
	if err != nil {
		t.Fatal(err)
	}

	rec, err := TrackInPlace(st, wsSkill, TrackOptions{})
	if err != nil {
		t.Fatalf("TrackInPlace failed: %v", err)
	}
	if rec.SourceType != store.SourceLocalTracked {
		t.Fatalf("expected SourceLocalTracked, got %q", rec.SourceType)
	}
	if filepath.Clean(st.ResolveSkillDir(rec)) != filepath.Clean(wsSkill) {
		t.Fatalf("ResolveSkillDir = %q, want %q", st.ResolveSkillDir(rec), wsSkill)
	}

	// Physical path must remain a real directory, not a symlink.
	if isLink, _ := linker.ReadLinkTarget(wsSkill); isLink {
		t.Fatalf("tracked-in-place skill should NOT be converted to a link")
	}
	// Canonical store should NOT have a duplicate directory.
	if _, err := os.Stat(st.CanonicalSkillDir(rec.ID)); !os.IsNotExist(err) {
		t.Fatalf("tracked-in-place skill should not copy into canonical store")
	}
}

func TestMergeReplacesDuplicatesWithLinksAndBacksUp(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	st, err := store.New(filepath.Join(root, "skilldeck"))
	if err != nil {
		t.Fatal(err)
	}
	reg := adapters.NewRegistry(userHome, nil, adapters.WithLookupPath(nil))

	// Adopt the Claude copy, then leave identical and edited copies in Cursor and Codex.
	claude := filepath.Join(userHome, ".claude", "skills", "pdf")
	writeSkill(t, claude, "pdf", "Read PDFs")
	if _, err := Adopt(st, reg, claude, AdoptOptions{}); err != nil {
		t.Fatal(err)
	}
	same := filepath.Join(userHome, ".cursor", "skills", "pdf")
	writeSkill(t, same, "pdf", "Read PDFs")
	edited := filepath.Join(userHome, ".codex", "skills", "pdf")
	writeSkill(t, edited, "pdf", "Read PDFs, locally edited")

	res, err := Scan(st, reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	dup := map[string]bool{}
	for _, u := range res.Unmanaged {
		dup[u.Path] = u.Duplicate
	}
	if !dup[same] || dup[edited] {
		t.Fatalf("duplicate flags wrong: %v", dup)
	}

	mr, err := Merge(st, reg, same, MergeOptions{})
	if err != nil {
		t.Fatalf("merge identical: %v", err)
	}
	if isLink, target := linker.ReadLinkTarget(same); !isLink || target != st.CanonicalSkillDir("pdf") {
		t.Fatalf("expected link to store, got link=%v target=%s", isLink, target)
	}
	if _, err := os.Stat(filepath.Join(mr.BackupPath, "SKILL.md")); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if len(mr.Skill.Projections) != 2 {
		t.Fatalf("expected 2 projections, got %+v", mr.Skill.Projections)
	}

	if _, err := Merge(st, reg, edited, MergeOptions{}); !linker.IsConflict(err) {
		t.Fatalf("differing copy must be refused without force, got %v", err)
	}
	mr, err = Merge(st, reg, edited, MergeOptions{Force: true})
	if err != nil {
		t.Fatalf("forced merge: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(mr.BackupPath, "SKILL.md"))
	if !bytesContains(b, "locally edited") {
		t.Fatal("edited copy was not preserved in backup")
	}
}

func bytesContains(b []byte, s string) bool { return len(b) > 0 && strings.Contains(string(b), s) }
