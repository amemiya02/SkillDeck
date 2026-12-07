package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/skillx/skilldeck/internal/core"
)

func TestMCPServerJSONRPCToolInvocations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".cursor", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create an unmanaged local skill for adopt_skill testing.
	unmanagedDir := filepath.Join(userHome, ".cursor", "skills", "legacy-lint")
	if err := os.MkdirAll(unmanagedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unmanagedDir, "SKILL.md"), []byte("---\nname: legacy-lint\ndescription: Legacy lint rules\n---\n# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create an external local folder for install_skill testing.
	importDir := filepath.Join(root, "external-import", "sql-check")
	if err := os.MkdirAll(importDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(importDir, "SKILL.md"), []byte("---\nname: sql-check\ndescription: SQL migration checker\n---\n# SQL\n"), 0o644); err != nil {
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

	server := New(mgr)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()

	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect failed: %v", err)
	}
	defer serverSession.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect failed: %v", err)
	}
	defer session.Close()

	// 1. Verify all 10 required tools are registered and advertised.
	toolsResp, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	expectedTools := []string{
		"list_skills", "search_skills", "inspect_skill",
		"enable_skill", "disable_skill", "install_skill",
		"adopt_skill", "validate_skill", "scaffold_skill", "run_doctor",
	}
	toolSet := make(map[string]bool)
	for _, tool := range toolsResp.Tools {
		toolSet[tool.Name] = true
	}
	for _, name := range expectedTools {
		if !toolSet[name] {
			t.Errorf("missing expected MCP tool %q in %v", name, toolSet)
		}
	}

	callJSON := func(name string, args map[string]any, dst any) {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      name,
			Arguments: args,
		})
		if err != nil {
			t.Fatalf("CallTool(%s) transport error: %v", name, err)
		}
		if res.IsError {
			t.Fatalf("CallTool(%s) returned tool error: %+v", name, res.Content)
		}
		if res.StructuredContent != nil && dst != nil {
			b, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatalf("marshal structured content for %s: %v", name, err)
			}
			if err := json.Unmarshal(b, dst); err != nil {
				t.Fatalf("unmarshal structured content for %s: %v (raw=%s)", name, err, string(b))
			}
		}
	}

	// 2. scaffold_skill
	var scafOut scaffoldSkillOutput
	callJSON("scaffold_skill", map[string]any{
		"name":        "go-bench",
		"description": "Benchmark Go hot paths cleanly",
		"targets":     []string{"claude-code"},
	}, &scafOut)
	if scafOut.Skill.ID != "go-bench" || len(scafOut.Skill.Projections) != 1 {
		t.Fatalf("unexpected scaffold_skill output: %+v", scafOut)
	}

	// 3. install_skill from local folder
	var instOut installSkillOutput
	callJSON("install_skill", map[string]any{
		"source":  importDir,
		"targets": []string{"claude-code"},
	}, &instOut)
	if instOut.Count != 1 || instOut.Installed[0].ID != "sql-check" {
		t.Fatalf("unexpected install_skill output: %+v", instOut)
	}

	// 4. adopt_skill
	var adoptOut adoptSkillOutput
	callJSON("adopt_skill", map[string]any{
		"path": unmanagedDir,
		"mode": "adopt",
	}, &adoptOut)
	if adoptOut.Skill.ID != "legacy-lint" {
		t.Fatalf("unexpected adopt_skill output: %+v", adoptOut)
	}

	// 5. list_skills & search_skills
	var listOut listSkillsOutput
	callJSON("list_skills", map[string]any{}, &listOut)
	if listOut.Count != 3 {
		t.Fatalf("expected 3 managed skills, got %d", listOut.Count)
	}

	var searchOut searchSkillsOutput
	callJSON("search_skills", map[string]any{"query": "migration"}, &searchOut)
	if searchOut.Count != 1 || searchOut.Skills[0].ID != "sql-check" {
		t.Fatalf("unexpected search_skills output: %+v", searchOut)
	}

	// 6. inspect_skill + validate_skill
	var inspOut inspectSkillOutput
	callJSON("inspect_skill", map[string]any{"skill_id": "go-bench", "include_body": true}, &inspOut)
	if inspOut.Frontmatter.Name != "go-bench" || inspOut.Body == "" {
		t.Fatalf("unexpected inspect_skill output: %+v", inspOut)
	}

	var valOut validateSkillOutput
	callJSON("validate_skill", map[string]any{"target": "go-bench"}, &valOut)
	if !valOut.Valid {
		t.Fatalf("expected go-bench valid, got issues: %+v", valOut.Issues)
	}

	// 7. enable_skill & disable_skill
	var enOut enableSkillOutput
	callJSON("enable_skill", map[string]any{"skill_id": "go-bench", "target": "cursor"}, &enOut)
	if enOut.Projection.TargetID != "cursor" || enOut.Projection.Status != "ok" {
		t.Fatalf("unexpected enable_skill output: %+v", enOut)
	}

	var disOut disableSkillOutput
	callJSON("disable_skill", map[string]any{"skill_id": "go-bench", "target": "cursor"}, &disOut)
	if !disOut.Disabled {
		t.Fatalf("expected disabled=true")
	}

	// 8. run_doctor (break a link first and fix via MCP!)
	claudeLink := filepath.Join(userHome, ".claude", "skills", "go-bench")
	if err := os.Remove(claudeLink); err != nil {
		t.Fatal(err)
	}
	var docCheck map[string]any
	callJSON("run_doctor", map[string]any{"fix": false}, &docCheck)
	if docCheck["healthy"] != false {
		t.Fatalf("expected doctor unhealthy after removing link: %+v", docCheck)
	}

	var docFix map[string]any
	callJSON("run_doctor", map[string]any{"fix": true}, &docFix)
	if docFix["fixed_count"].(float64) < 1 || docFix["healthy"] != true {
		t.Fatalf("expected doctor fix to restore health: %+v", docFix)
	}
}
