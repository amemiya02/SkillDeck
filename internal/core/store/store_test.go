package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skillx/skilldeck/internal/core/linker"
)

func TestStoreSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()
	home := filepath.Join(t.TempDir(), "skilldeck-home")
	st, err := New(home)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	// Empty load returns initialized schema v1 manifest.
	m, err := st.Load()
	if err != nil {
		t.Fatalf("empty Load failed: %v", err)
	}
	if m.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", m.SchemaVersion, CurrentSchemaVersion)
	}

	now := time.Now().UTC().Truncate(time.Second)
	m.UpsertSkill(SkillRecord{
		ID:          "pdf-tools",
		Name:        "pdf-tools",
		Description: "PDF editing helper",
		SourceType:  SourceGit,
		SourceURL:   "https://github.com/acme/skills",
		ContentHash: "sha256:abc123",
		InstalledAt: now,
		UpdatedAt:   now,
		Projections: []Projection{{
			TargetType: TargetTypeAgent,
			TargetID:   "claude-code",
			AgentID:    "claude-code",
			Mode:       linker.ModeSymlink,
			TargetPath: filepath.Join(home, "fake-claude", "pdf-tools"),
			LinkedAt:   now,
		}},
	})

	wsDir := t.TempDir()
	if _, err := m.AddWorkspace(wsDir, "demo-repo"); err != nil {
		t.Fatalf("AddWorkspace failed: %v", err)
	}

	if err := st.Save(m); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if _, err := os.Stat(st.ManifestPath()); err != nil {
		t.Fatalf("manifest.toml missing after Save: %v", err)
	}

	loaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load after Save failed: %v", err)
	}
	if len(loaded.Skills) != 1 || loaded.Skills[0].ID != "pdf-tools" {
		t.Fatalf("unexpected loaded skills: %+v", loaded.Skills)
	}
	if len(loaded.Skills[0].Projections) != 1 || loaded.Skills[0].Projections[0].TargetID != "claude-code" {
		t.Fatalf("unexpected loaded projections: %+v", loaded.Skills[0].Projections)
	}
	if len(loaded.Workspaces) != 1 || loaded.Workspaces[0].Name != "demo-repo" {
		t.Fatalf("unexpected loaded workspaces: %+v", loaded.Workspaces)
	}

	// UniqueID collision avoidance.
	if got := loaded.UniqueID("pdf-tools"); got != "pdf-tools-2" {
		t.Errorf("UniqueID collision got %q, want pdf-tools-2", got)
	}
}

func TestEnvHomeOverride(t *testing.T) {
	customHome := filepath.Join(t.TempDir(), "env-home")
	t.Setenv(EnvHome, customHome)

	resolved, err := DefaultHomeDir()
	if err != nil {
		t.Fatalf("DefaultHomeDir failed: %v", err)
	}
	if filepath.Clean(resolved) != filepath.Clean(customHome) {
		t.Errorf("DefaultHomeDir() = %q, want %q", resolved, customHome)
	}
}
