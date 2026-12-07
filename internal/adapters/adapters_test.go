package adapters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/skillx/skilldeck/internal/core/store"
)

func TestRegistryBuiltinsCustomAndDetection(t *testing.T) {
	t.Parallel()
	userHome := t.TempDir()

	// Create only ~/.claude and ~/.config/opencode to test isolated detection.
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".config", "opencode", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	custom := []store.CustomAgentConfig{{
		ID:             "windsurf",
		DisplayName:    "Windsurf",
		GlobalDirs:     []string{"~/.windsurf/skills"},
		ProjectRelDirs: []string{".windsurf/skills"},
	}}
	reg := NewRegistry(userHome, custom, WithLookupPath(nil))

	if len(reg.All()) != 7 {
		t.Fatalf("expected 6 builtins + 1 custom = 7 adapters, got %d", len(reg.All()))
	}

	// Alias resolution.
	a, ok := reg.Get("claude")
	if !ok || a.ID() != "claude-code" {
		t.Fatalf("expected alias claude -> claude-code, got ok=%v id=%v", ok, a)
	}
	ws, ok := reg.Get("windsurf")
	if !ok || !ws.IsCustom() {
		t.Fatalf("expected custom windsurf adapter, got ok=%v", ok)
	}

	detected := reg.Detected()
	if len(detected) != 2 {
		t.Fatalf("expected 2 detected agents, got %d (%+v)", len(detected), detected)
	}

	id, scope := reg.MatchAgentForDir(filepath.Join(userHome, ".claude", "skills"))
	if id != "claude-code" || scope != "global" {
		t.Errorf("MatchAgentForDir global = (%q, %q), want (claude-code, global)", id, scope)
	}

	wsSkillParent := filepath.Join(userHome, "projects", "app", ".cursor", "skills")
	id2, scope2 := reg.MatchAgentForDir(wsSkillParent)
	if id2 != "cursor" || scope2 != "workspace" {
		t.Errorf("MatchAgentForDir workspace = (%q, %q), want (cursor, workspace)", id2, scope2)
	}
}
