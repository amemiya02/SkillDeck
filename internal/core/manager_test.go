package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/linker"
)

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".cursor", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	mgr, err := NewManager(ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	return mgr, root
}

func TestManagerEndToEndWorkflow(t *testing.T) {
	t.Parallel()
	mgr, root := newTestManager(t)
	ws := filepath.Join(root, "my-workspace")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Scaffold skill & immediately link to claude-code.
	sv, err := mgr.ScaffoldSkill(ScaffoldRequest{
		Name:        "API Design Review",
		Description: "Audit REST endpoints for pagination and status codes.",
		Tags:        []string{"api", "rest"},
		Targets:     []string{"claude-code"},
	})
	if err != nil {
		t.Fatalf("ScaffoldSkill failed: %v", err)
	}
	if sv.ID != "api-design-review" || len(sv.Projections) != 1 || sv.Projections[0].Status != linker.StatusOK {
		t.Fatalf("unexpected scaffolded view: %+v", sv)
	}

	// 2. Link same skill to workspace under cursor adapter.
	proj, err := mgr.LinkSkill(LinkRequest{
		SkillID: sv.ID,
		Target:  ws,
		AgentID: "cursor",
	})
	if err != nil {
		t.Fatalf("LinkSkill workspace failed: %v", err)
	}
	if proj.Status != linker.StatusOK || !strings.Contains(proj.TargetPath, filepath.Join(".cursor", "skills")) {
		t.Fatalf("unexpected workspace projection: %+v", proj)
	}

	// 3. Inspect & ReadSkillFile (plus path traversal block).
	detail, err := mgr.InspectSkill(sv.ID)
	if err != nil {
		t.Fatalf("InspectSkill failed: %v", err)
	}
	if len(detail.Files) != 1 || detail.Files[0].Name != "SKILL.md" {
		t.Fatalf("unexpected files tree: %+v", detail.Files)
	}
	fc, err := mgr.ReadSkillFile(sv.ID, "SKILL.md")
	if err != nil || !strings.Contains(fc.Content, "api-design-review") {
		t.Fatalf("ReadSkillFile failed: fc=%+v err=%v", fc, err)
	}
	if _, err := mgr.ReadSkillFile(sv.ID, "../manifest.toml"); err == nil {
		t.Fatalf("expected path traversal rejection")
	}

	// 4. SearchSkills ranks matching skill.
	matches, err := mgr.SearchSkills("pagination")
	if err != nil || len(matches) != 1 || matches[0].ID != sv.ID {
		t.Fatalf("SearchSkills mismatch: %+v err=%v", matches, err)
	}

	// 5. Track a workspace-private skill in-place and confirm RemoveSkill NEVER deletes its files.
	privateSkillDir := filepath.Join(ws, ".claude", "skills", "repo-secret")
	if err := os.MkdirAll(privateSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(privateSkillDir, "SKILL.md"), []byte("---\nname: repo-secret\ndescription: Committed to git\n---\n# Private\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tracked, err := mgr.Track(privateSkillDir, discovery.TrackOptions{})
	if err != nil {
		t.Fatalf("Track failed: %v", err)
	}
	if err := mgr.RemoveSkill(tracked.ID); err != nil {
		t.Fatalf("RemoveSkill tracked failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(privateSkillDir, "SKILL.md")); err != nil {
		t.Fatalf("guardrail violated: tracked skill files were deleted on RemoveSkill: %v", err)
	}

	// 6. Unlink & remove scaffolded canonical skill cleanly.
	if err := mgr.UnlinkSkill(UnlinkRequest{SkillID: sv.ID, Target: "claude-code"}); err != nil {
		t.Fatalf("UnlinkSkill failed: %v", err)
	}
	if err := mgr.RemoveSkill(sv.ID); err != nil {
		t.Fatalf("RemoveSkill scaffolded failed: %v", err)
	}
	if _, err := os.Stat(mgr.Store().CanonicalSkillDir(sv.ID)); !os.IsNotExist(err) {
		t.Fatalf("expected canonical skill dir removed after RemoveSkill")
	}
}
