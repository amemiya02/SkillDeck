package metaskill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/parser"
)

func TestEmbeddedMetaSkillValidAndInstallable(t *testing.T) {
	t.Parallel()
	parsed := parser.ParseContent([]byte(Content()), "SKILL.md", SkillID)
	if parsed.HasErrors() || len(parsed.Issues) > 0 {
		t.Fatalf("embedded SKILL.md has validation issues: %+v", parsed.Issues)
	}
	if parsed.Frontmatter.Name != SkillID {
		t.Fatalf("embedded SKILL.md name = %q, want %q", parsed.Frontmatter.Name, SkillID)
	}

	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".codex", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	mgr, err := core.NewManager(core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := Install(mgr, nil, false)
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if res.Skill.ID != SkillID || len(res.LinkedTargets) != 2 {
		t.Fatalf("unexpected meta-skill install result: %+v", res)
	}
}
