package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skillx/skilldeck/internal/core"
)

func runCLI(t *testing.T, opts core.ManagerOptions, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runWithOptions(args, &stdout, &stderr, opts)
	return code, stdout.String(), stderr.String()
}

func TestCLIDeterministicJSONAndExitCodes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".cursor", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	opts := core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	}

	// 1. `sd init --json` installs embedded meta-skill and links detected agents.
	code, out, errOut := runCLI(t, opts, "init", "--json")
	if code != ExitOK {
		t.Fatalf("init exit=%d stderr=%s", code, errOut)
	}
	var initResp map[string]any
	if err := json.Unmarshal([]byte(out), &initResp); err != nil {
		t.Fatalf("init invalid JSON: %v\n%s", err, out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("non-TTY JSON output must never contain ANSI escapes")
	}

	// 2. `sd scaffold` + `sd list --json` + `sd search --json`
	code, _, errOut = runCLI(t, opts, "scaffold", "release-notes", "-d", "Draft semantic release changelogs", "-t", "claude-code", "--json")
	if code != ExitOK {
		t.Fatalf("scaffold exit=%d stderr=%s", code, errOut)
	}

	code, out, errOut = runCLI(t, opts, "list", "--json")
	if code != ExitOK {
		t.Fatalf("list exit=%d stderr=%s", code, errOut)
	}
	var listResp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal([]byte(out), &listResp); err != nil || listResp.Count != 2 {
		t.Fatalf("expected 2 skills in list, got out=%s err=%v", out, err)
	}

	// 3. Semantic exit code 3 (NotFound) on inspecting missing skill.
	code, _, errOut = runCLI(t, opts, "inspect", "does-not-exist", "--json")
	if code != ExitNotFound {
		t.Fatalf("expected ExitNotFound (%d), got %d (stderr=%s)", ExitNotFound, code, errOut)
	}
	var errJSON map[string]any
	if err := json.Unmarshal([]byte(errOut), &errJSON); err != nil || errJSON["code"] != "not_found" {
		t.Fatalf("expected structured JSON error on stderr, got: %s", errOut)
	}

	// 4. Semantic exit code 4 (Conflict) when linking over an unmanaged real directory.
	conflictDir := filepath.Join(userHome, ".cursor", "skills", "release-notes")
	if err := os.MkdirAll(conflictDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conflictDir, "SKILL.md"), []byte("---\nname: release-notes\ndescription: Unmanaged copy\n---\n# Real\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runCLI(t, opts, "link", "release-notes", "--target", "cursor", "--json")
	if code != ExitConflict {
		t.Fatalf("expected ExitConflict (%d), got %d (stderr=%s)", ExitConflict, code, errOut)
	}

	// 5. `sd scan --json` detects the unmanaged skill.
	code, out, errOut = runCLI(t, opts, "scan", "--json")
	if code != ExitOK {
		t.Fatalf("scan exit=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "release-notes") {
		t.Fatalf("expected scan to detect unmanaged release-notes: %s", out)
	}

	// 6. Break claude-code link -> `sd doctor --json` exits with ExitUnhealthy (5),
	// then `sd doctor --fix --json` exits with ExitOK (0)!
	if err := os.Remove(filepath.Join(userHome, ".claude", "skills", "release-notes")); err != nil {
		t.Fatal(err)
	}
	code, _, _ = runCLI(t, opts, "doctor", "--json")
	if code != ExitUnhealthy {
		t.Fatalf("expected ExitUnhealthy (%d) on broken link, got %d", ExitUnhealthy, code)
	}

	code, out, errOut = runCLI(t, opts, "doctor", "--fix", "--json")
	if code != ExitOK {
		t.Fatalf("expected ExitOK after doctor --fix, got %d (stderr=%s, out=%s)", code, errOut, out)
	}

	// 7. Plain non-TTY output must disable ANSI escape codes automatically.
	code, plainOut, _ := runCLI(t, opts, "list")
	if code != ExitOK {
		t.Fatalf("plain list failed: %d", code)
	}
	if strings.Contains(plainOut, "\x1b[") {
		t.Fatalf("plain non-TTY stdout should not contain ANSI color sequences: %q", plainOut)
	}
}
