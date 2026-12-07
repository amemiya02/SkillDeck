package main

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/skillx/skilldeck/internal/core"
	mcpserver "github.com/skillx/skilldeck/internal/mcp"
)

// TestEndToEndMCPToDesktopLiveSync proves that mutations performed by an AI agent over MCP
// sharing the same manifest.toml are immediately pushed to the Desktop GUI over fsnotify + SSE.
func TestEndToEndMCPToDesktopLiveSync(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	root := t.TempDir()
	userHome := filepath.Join(root, "home")
	stHome := filepath.Join(root, "skilldeck")
	if err := os.MkdirAll(filepath.Join(userHome, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Start Desktop backend + fsnotify watcher + SSE server.
	desktopMgr, err := core.NewManager(core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	broker := newEventBroker()
	svc := NewSkillService(desktopMgr)
	svc.setOnChange(broker.broadcast)

	watcher, err := StartManifestWatcher(desktopMgr.Store(), broker.broadcast)
	if err != nil {
		t.Fatalf("StartManifestWatcher failed: %v", err)
	}
	defer watcher.Close()

	ts := httptest.NewServer(newWebHandler(svc, broker))
	defer ts.Close()

	// Subscribe to SSE /api/events just like the frontend does.
	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseResp, err := ts.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("connect /api/events failed: %v", err)
	}
	defer sseResp.Body.Close()

	scanner := bufio.NewScanner(sseResp.Body)
	ready := make(chan struct{}, 1)
	changed := make(chan string, 4)
	go func() {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ready") {
				select {
				case ready <- struct{}{}:
				default:
				}
			}
			if strings.HasPrefix(line, "event: changed") {
				select {
				case changed <- line:
				default:
				}
			}
		}
	}()

	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for SSE ready event")
	}

	// 2. Connect an independent MCP server & client sharing the exact same SKILLDECK_HOME.
	mcpMgr, err := core.NewManager(core.ManagerOptions{
		HomeDir:         stHome,
		UserHome:        userHome,
		DisablePathScan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := mcpserver.New(mcpMgr)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()

	cli := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1.0.0"}, nil)
	cs, err := cli.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	// 3. Agent calls scaffold_skill via MCP JSON-RPC.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "scaffold_skill",
		Arguments: map[string]any{
			"name":        "mcp-live-skill",
			"description": "Created by an agent via MCP and observed live by Desktop GUI",
			"targets":     []string{"claude-code"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("MCP scaffold_skill failed: err=%v res=%+v", err, res)
	}

	// 4. Verify Desktop SSE stream receives the live `changed` event!
	select {
	case <-changed:
	case <-time.After(3 * time.Second):
		t.Fatalf("Desktop SSE did not receive live change notification after MCP mutation")
	}

	// 5. Verify Desktop GetOverview now returns the MCP-created skill.
	snap, err := svc.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Skills) != 1 || snap.Skills[0].ID != "mcp-live-skill" {
		t.Fatalf("Desktop overview missing MCP-created skill: %+v", snap.Skills)
	}
}
