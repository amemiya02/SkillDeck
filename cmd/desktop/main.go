package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	frontendassets "github.com/skillx/skilldeck/frontend"
	"github.com/skillx/skilldeck/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func main() {
	var (
		webMode bool
		addr    string
		homeDir string
	)
	flag.BoolVar(&webMode, "web", false, "Run SkillX as a local HTTP web server instead of a native desktop window")
	flag.StringVar(&addr, "addr", "127.0.0.1:47321", "HTTP listen address when running with --web")
	flag.StringVar(&homeDir, "home", "", "Override SkillDeck home directory (default $SKILLDECK_HOME or ~/.skilldeck)")
	flag.Parse()

	mgr, err := core.NewManager(core.ManagerOptions{HomeDir: homeDir})
	if err != nil {
		log.Fatalf("initialize skill manager: %v", err)
	}

	svc := NewSkillService(mgr)

	if webMode {
		broker := newEventBroker()
		svc.setOnChange(broker.broadcast)

		watcher, err := StartManifestWatcher(mgr.Store(), broker.broadcast)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: live file watcher disabled: %v\n", err)
		} else {
			defer watcher.Close()
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := runWebServer(ctx, addr, svc, broker); err != nil {
			log.Fatalf("web server error: %v", err)
		}
		return
	}

	var watcher *ManifestWatcher
	app := application.New(application.Options{
		Name:        "SkillX",
		Description: "Cross-platform Agent Skill Manager (SkillDeck)",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendassets.DistFS()),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			if watcher != nil {
				_ = watcher.Close()
			}
		},
	})
	svc.setApp(app)

	emitChange := func(reason string) {
		app.Event.Emit("skilldeck:changed", map[string]any{
			"reason": reason,
			"at":     time.Now().UTC().Format(time.RFC3339Nano),
		})
	}
	svc.setOnChange(emitChange)

	watcher, err = StartManifestWatcher(mgr.Store(), emitChange)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: live file watcher disabled: %v\n", err)
	}

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "SkillX",
		Width:          1280,
		Height:         820,
		MinWidth:       960,
		MinHeight:      620,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropNormal,
			TitleBar: application.MacTitleBar{
				AppearsTransparent:   true,
				HideTitle:            true,
				FullSizeContent:      true,
				UseToolbar:           true,
				HideToolbarSeparator: true,
			},
		},
		URL: "/",
	})

	win.OnWindowEvent(events.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
		files := ev.Context().DroppedFiles()
		if len(files) > 0 {
			app.Event.Emit("skilldeck:files-dropped", files)
		}
	})

	if err := app.Run(); err != nil {
		log.Fatalf("run SkillX desktop app: %v", err)
	}
}
