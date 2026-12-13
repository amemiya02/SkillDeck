package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	frontendassets "github.com/skillx/skilldeck/frontend"
	"github.com/skillx/skilldeck/internal/core"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// appIcon is rendered from appicon.svg with transparent background
// (rsvg-convert -w 1024 -h 1024 appicon.svg -o appicon.png); it drives the macOS Dock icon.
//
//go:embed appicon.png
var appIcon []byte

// appIconICO is the multi-resolution Windows icon (16, 24, 32, 48, 64, 128, 256 px)
// embedded in Windows PE resources by build/windows/gen-syso.sh and used as the runtime
// icon on Windows (including bare builds without a .syso).
//
//go:embed appicon.ico
var appIconICO []byte

// Version is set via -ldflags "-X main.Version=..." by the release workflow; the updater compares against it.
var Version = "0.1.0-dev"

func main() {
	var (
		webMode bool
		addr    string
		homeDir string
	)
	flag.BoolVar(&webMode, "web", false, "Run SkillDeck as a local HTTP web server instead of a native desktop window")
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
		Name:        "SkillDeck",
		Description: "Cross-platform Agent Skill Manager (SkillDeck)",
		Icon:        platformAppIcon(),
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

	// On macOS, Wails applies Options.Icon before ApplicationDidFinishLaunching switches an
	// unbundled binary to ActivationPolicyRegular, leaving the Dock with a generic "exec" icon.
	// Re-apply the embedded PNG after launch and on first activation so bare binaries get the icon too.
	if runtime.GOOS == "darwin" && len(appIcon) > 0 {
		var applyIconOnce sync.Once
		reapplyIcon := func() {
			app.SetIcon(appIcon)
		}
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidFinishLaunching, func(_ *application.ApplicationEvent) {
			time.AfterFunc(150*time.Millisecond, reapplyIcon)
		})
		app.Event.OnApplicationEvent(events.Mac.ApplicationDidBecomeActive, func(_ *application.ApplicationEvent) {
			applyIconOnce.Do(reapplyIcon)
		})
	}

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
		Title:          "SkillDeck",
		Width:          1440,
		Height:         900,
		MinWidth:       1040,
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

	applyWindowsWindowIcon(win)

	win.OnWindowEvent(events.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
		files := ev.Context().DroppedFiles()
		if len(files) > 0 {
			app.Event.Emit("skilldeck:files-dropped", files)
		}
	})

	if err := app.Run(); err != nil {
		log.Fatalf("run SkillDeck desktop app: %v", err)
	}
}
