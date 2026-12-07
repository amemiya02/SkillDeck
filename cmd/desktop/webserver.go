package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	frontendassets "github.com/skillx/skilldeck/frontend"
	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/store"
)

// eventBroker fans out change notifications to Server-Sent Events clients in --web mode.
type eventBroker struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
}

func newEventBroker() *eventBroker {
	return &eventBroker{clients: make(map[chan string]struct{})}
}

func (b *eventBroker) subscribe() chan string {
	ch := make(chan string, 8)
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *eventBroker) unsubscribe(ch chan string) {
	b.mu.Lock()
	delete(b.clients, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *eventBroker) broadcast(reason string) {
	payload, _ := json.Marshal(map[string]any{
		"reason": reason,
		"at":     time.Now().UTC().Format(time.RFC3339Nano),
	})
	msg := string(payload)
	b.mu.Lock()
	for ch := range b.clients {
		select {
		case ch <- msg:
		default:
		}
	}
	b.mu.Unlock()
}

func newWebHandler(svc *SkillService, broker *eventBroker) http.Handler {
	mux := http.NewServeMux()

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	writeErr := func(w http.ResponseWriter, err error) {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrSkillNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
	}

	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, _ *http.Request) {
		snap, err := svc.GetOverview()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snap)
	})

	mux.HandleFunc("GET /api/skills/{id}", func(w http.ResponseWriter, r *http.Request) {
		detail, err := svc.InspectSkill(r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("GET /api/skills/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		rel := r.URL.Query().Get("path")
		fc, err := svc.ReadSkillFile(r.PathValue("id"), rel)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, fc)
	})

	mux.HandleFunc("POST /api/link", func(w http.ResponseWriter, r *http.Request) {
		var req core.LinkRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, err)
			return
		}
		proj, err := svc.LinkSkill(req)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, proj)
	})

	mux.HandleFunc("POST /api/unlink", func(w http.ResponseWriter, r *http.Request) {
		var req core.UnlinkRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, err)
			return
		}
		if err := svc.UnlinkSkill(req); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/preview-add", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Source string `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		preview, err := svc.PreviewAdd(r.Context(), body.Source)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, preview)
	})

	mux.HandleFunc("POST /api/install", func(w http.ResponseWriter, r *http.Request) {
		var req core.AddRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, err)
			return
		}
		res, err := svc.InstallSource(r.Context(), req)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		sv, err := svc.UpdateSkill(r.Context(), body.ID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sv)
	})

	mux.HandleFunc("POST /api/remove", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		if err := svc.RemoveSkill(body.ID); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.ScanScattered()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/adopt", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path        string `json:"path"`
			SkillID     string `json:"skill_id"`
			PreferCopy  bool   `json:"prefer_copy"`
			AllowRename bool   `json:"allow_rename"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		sv, err := svc.AdoptSkill(body.Path, body.SkillID, body.PreferCopy, body.AllowRename)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sv)
	})

	mux.HandleFunc("POST /api/adopt-all", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PreferCopy  bool `json:"prefer_copy"`
			AllowRename bool `json:"allow_rename"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		res, err := svc.AdoptAll(body.PreferCopy, body.AllowRename)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": svc.AppVersion()})
	})

	mux.HandleFunc("GET /api/app-update", func(w http.ResponseWriter, r *http.Request) {
		info, err := svc.CheckForUpdate()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	})

	mux.HandleFunc("POST /api/app-update", func(w http.ResponseWriter, r *http.Request) {
		info, err := svc.InstallUpdate()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	})

	mux.HandleFunc("POST /api/restart", func(w http.ResponseWriter, r *http.Request) {
		if err := svc.RestartApp(); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/merge", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path  string `json:"path"`
			Force bool   `json:"force"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		res, err := svc.MergeDuplicate(body.Path, body.Force)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/track", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path        string `json:"path"`
			SkillID     string `json:"skill_id"`
			AllowRename bool   `json:"allow_rename"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		sv, err := svc.TrackSkill(body.Path, body.SkillID, body.AllowRename)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sv)
	})

	mux.HandleFunc("POST /api/scaffold", func(w http.ResponseWriter, r *http.Request) {
		var req core.ScaffoldRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, err)
			return
		}
		sv, err := svc.ScaffoldSkill(req)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sv)
	})

	mux.HandleFunc("POST /api/install-meta", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Targets []string `json:"targets"`
			Force   bool     `json:"force"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		res, err := svc.InstallMetaSkill(body.Targets, body.Force)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/workspaces/add", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		rec, err := svc.AddWorkspace(body.Path, body.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rec)
	})

	mux.HandleFunc("POST /api/workspaces/remove", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		if err := svc.RemoveWorkspace(body.Path); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/doctor/fix", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IssueID string `json:"issue_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		rep, err := svc.FixDoctor(body.IssueID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rep)
	})

	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Settings     store.Settings            `json:"settings"`
			CustomAgents []store.CustomAgentConfig `json:"custom_agents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		sv, err := svc.UpdateSettings(body.Settings, body.CustomAgents)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sv)
	})

	mux.HandleFunc("POST /api/reveal", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		if err := svc.RevealInFileManager(body.Path); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/open-editor", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, err)
			return
		}
		if err := svc.OpenInEditor(body.Path); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch := broker.subscribe()
		defer broker.unsubscribe(ch)

		fmt.Fprintf(w, "event: ready\ndata: {}\n\n")
		flusher.Flush()

		for {
			select {
			case <-r.Context().Done():
				return
			case msg, open := <-ch:
				if !open {
					return
				}
				fmt.Fprintf(w, "event: changed\ndata: %s\n\n", msg)
				flusher.Flush()
			}
		}
	})

	// Silence Wails runtime probe cleanly in standalone web mode.
	mux.HandleFunc("/wails/custom.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("// SkillDeck web server mode\n"))
	})

	// Serve embedded SPA assets with fallback to index.html (injecting web-mode marker).
	distFS := frontendassets.DistFS()
	indexRaw, _ := fs.ReadFile(distFS, "index.html")
	webIndexHTML := strings.Replace(
		string(indexRaw),
		"</head>",
		`<meta name="skilldeck-mode" content="web" /></head>`,
		1,
	)
	fileServer := http.FileServer(http.FS(distFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath == "" || cleanPath == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(webIndexHTML))
			return
		}
		if _, err := fs.Stat(distFS, cleanPath); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(webIndexHTML))
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	return mux
}

func runWebServer(ctx context.Context, addr string, svc *SkillService, broker *eventBroker) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           newWebHandler(svc, broker),
		ReadHeaderTimeout: 10 * time.Second,
	}

	fmt.Printf("SkillDeck web workbench listening at http://%s\n", ln.Addr().String())
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
