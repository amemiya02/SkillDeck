package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/skillx/skilldeck/internal/core"
)

func TestLiveSyncManifestWatcherDetectsExternalMutation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Desktop manager watches ~/.skilldeck.
	desktopMgr, err := core.NewManager(core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	changed := make(chan string, 4)
	watcher, err := StartManifestWatcher(desktopMgr.Store(), func(reason string) {
		select {
		case changed <- reason:
		default:
		}
	})
	if err != nil {
		t.Fatalf("StartManifestWatcher failed: %v", err)
	}
	defer watcher.Close()

	// Separate Manager instance simulates external CLI / MCP server writing manifest.toml.
	externalMgr, err := core.NewManager(core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := externalMgr.ScaffoldSkill(core.ScaffoldRequest{
		Name:        "sync-probe",
		Description: "Created externally via CLI or MCP",
		Targets:     []string{"claude-code"},
	}); err != nil {
		t.Fatalf("external ScaffoldSkill failed: %v", err)
	}

	select {
	case reason := <-changed:
		if reason != "fs-sync" {
			t.Errorf("unexpected reason %q", reason)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for ManifestWatcher to detect external manifest.toml update")
	}

	// Verify desktop service immediately reads the externally created skill.
	svc := NewSkillService(desktopMgr)
	snap, err := svc.GetOverview()
	if err != nil {
		t.Fatalf("GetOverview failed: %v", err)
	}
	if len(snap.Skills) != 1 || snap.Skills[0].ID != "sync-probe" {
		t.Fatalf("desktop did not reflect external skill: %+v", snap.Skills)
	}
}

func TestWebServerAPIRoundTrip(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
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

	broker := newEventBroker()
	svc := NewSkillService(mgr)
	svc.setOnChange(broker.broadcast)

	ts := httptest.NewServer(newWebHandler(svc, broker))
	defer ts.Close()

	// Scaffold via HTTP API.
	body := `{"Name":"web-api-skill","Description":"Created over web server mode","Targets":["claude-code"]}`
	resp, err := http.Post(ts.URL+"/api/scaffold", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST /api/scaffold failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	// Read back via GET /api/overview.
	ovResp, err := http.Get(ts.URL + "/api/overview")
	if err != nil {
		t.Fatalf("GET /api/overview failed: %v", err)
	}
	defer ovResp.Body.Close()

	var snap WorkbenchSnapshot
	if err := json.NewDecoder(ovResp.Body).Decode(&snap); err != nil {
		t.Fatalf("decode overview failed: %v", err)
	}
	if len(snap.Skills) != 1 || snap.Skills[0].ID != "web-api-skill" {
		t.Fatalf("unexpected web overview skills: %+v", snap.Skills)
	}
}
