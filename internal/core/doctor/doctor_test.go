package doctor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skillx/skilldeck/internal/adapters"
	"github.com/skillx/skilldeck/internal/core/linker"
	"github.com/skillx/skilldeck/internal/core/store"
)

func TestDoctorDetectsAndSafelyFixesIssuesWithoutDeletingUnmanagedDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")

	st, err := store.New(stHome)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureLayout(); err != nil {
		t.Fatal(err)
	}

	// Create canonical skill "alpha".
	alphaDir := st.CanonicalSkillDir("alpha")
	if err := os.MkdirAll(alphaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaDir, "SKILL.md"), []byte("---\nname: alpha\ndescription: Healthy skill\n---\n# Alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	alphaHash, err := linker.HashDir(alphaDir)
	if err != nil {
		t.Fatal(err)
	}

	// Projection 1: missing link (should auto-fix).
	missingPath := filepath.Join(userHome, ".claude", "skills", "alpha")

	// Projection 2: copy mode with drift (should auto-fix).
	copyPath := filepath.Join(userHome, ".cursor", "skills", "alpha")
	if _, err := linker.CreateLink(alphaDir, copyPath, linker.LinkOptions{PreferCopy: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copyPath, "SKILL.md"), []byte("local drift edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Projection 3: unmanaged real directory conflict (MUST NOT auto-delete!).
	conflictPath := filepath.Join(userHome, ".codex", "skills", "alpha")
	if err := os.MkdirAll(conflictPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conflictPath, "IMPORTANT.txt"), []byte("user data"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	m := store.NewManifest()
	m.UpsertSkill(store.SkillRecord{
		ID:          "alpha",
		Name:        "alpha",
		Description: "Healthy skill",
		SourceType:  store.SourceScaffolded,
		ContentHash: alphaHash,
		InstalledAt: now,
		UpdatedAt:   now,
		Projections: []store.Projection{
			{
				TargetType: store.TargetTypeAgent,
				TargetID:   "claude-code",
				AgentID:    "claude-code",
				Mode:       linker.DefaultMode(),
				TargetPath: missingPath,
				LinkedAt:   now,
			},
			{
				TargetType:  store.TargetTypeAgent,
				TargetID:    "cursor",
				AgentID:     "cursor",
				Mode:        linker.ModeCopy,
				TargetPath:  copyPath,
				ContentHash: alphaHash,
				LinkedAt:    now,
			},
			{
				TargetType: store.TargetTypeAgent,
				TargetID:   "codex",
				AgentID:    "codex",
				Mode:       linker.DefaultMode(),
				TargetPath: conflictPath,
				LinkedAt:   now,
			},
		},
	})
	if err := st.Save(m); err != nil {
		t.Fatal(err)
	}

	reg := adapters.NewRegistry(userHome, nil, adapters.WithLookupPath(nil))

	checkReport, err := Check(st, reg)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if checkReport.Healthy {
		t.Fatalf("expected unhealthy report")
	}

	kinds := map[IssueKind]Issue{}
	for _, iss := range checkReport.Issues {
		kinds[iss.Kind] = iss
	}
	if _, ok := kinds[KindMissingLink]; !ok {
		t.Errorf("expected KindMissingLink in %+v", checkReport.Issues)
	}
	if _, ok := kinds[KindCopyDrift]; !ok {
		t.Errorf("expected KindCopyDrift in %+v", checkReport.Issues)
	}
	if c, ok := kinds[KindLinkConflict]; !ok || c.AutoFixable {
		t.Errorf("expected non-autofixable KindLinkConflict, got %+v", c)
	}

	// Run safe auto-fix.
	fixReport, err := Fix(st, reg, "")
	if err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	if fixReport.FixedCount != 2 {
		t.Fatalf("expected 2 issues fixed (missing link + copy drift), got %d (%+v)", fixReport.FixedCount, fixReport.Issues)
	}

	// Verify missing link was recreated and copy drift was re-synced.
	if info, _ := linker.InspectLink(missingPath, alphaDir, linker.DefaultMode(), alphaHash); info.Status != linker.StatusOK {
		t.Errorf("missing link not repaired: %+v", info)
	}
	if info, _ := linker.InspectLink(copyPath, alphaDir, linker.ModeCopy, alphaHash); info.Status != linker.StatusOK {
		t.Errorf("copy drift not repaired: %+v", info)
	}

	// Critical guardrail: unmanaged directory MUST STILL EXIST untouched!
	if data, err := os.ReadFile(filepath.Join(conflictPath, "IMPORTANT.txt")); err != nil || string(data) != "user data" {
		t.Fatalf("guardrail violated: unmanaged conflict directory was altered! data=%q err=%v", string(data), err)
	}
}
