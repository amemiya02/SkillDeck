package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/skillx/skilldeck/internal/core/store"
)

// ManifestWatcher watches ~/.skilldeck and ~/.skilldeck/store for external mutations
// (such as CLI `sd` or MCP `sd mcp` commands) and triggers debounced change notifications.
type ManifestWatcher struct {
	watcher  *fsnotify.Watcher
	homeDir  string
	storeDir string
	onChange func(reason string)
	stopCh   chan struct{}
	once     sync.Once
}

// StartManifestWatcher ensures the store layout exists and begins watching for filesystem changes.
func StartManifestWatcher(st *store.Store, onChange func(reason string)) (*ManifestWatcher, error) {
	if err := st.EnsureLayout(); err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	mw := &ManifestWatcher{
		watcher:  w,
		homeDir:  st.HomeDir(),
		storeDir: st.StoreDir(),
		onChange: onChange,
		stopCh:   make(chan struct{}),
	}

	if err := mw.addWatch(mw.homeDir); err != nil {
		_ = w.Close()
		return nil, err
	}
	_ = mw.addWatch(mw.storeDir)
	mw.watchExistingStoreChildren()

	go mw.loop()
	return mw, nil
}

func (mw *ManifestWatcher) addWatch(dir string) error {
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return mw.watcher.Add(dir)
	}
	return nil
}

func (mw *ManifestWatcher) watchExistingStoreChildren() {
	entries, err := os.ReadDir(mw.storeDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			_ = mw.addWatch(filepath.Join(mw.storeDir, e.Name()))
		}
	}
}

func (mw *ManifestWatcher) loop() {
	const debounce = 160 * time.Millisecond
	var timer *time.Timer
	var timerC <-chan time.Time

	resetTimer := func() {
		if timer == nil {
			timer = time.NewTimer(debounce)
			timerC = timer.C
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		}
	}

	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-mw.stopCh:
			return
		case ev, ok := <-mw.watcher.Events:
			if !ok {
				return
			}
			base := filepath.Base(ev.Name)
			// Ignore temporary manifest staging files until renamed into place.
			if strings.HasPrefix(base, ".manifest-") && strings.HasSuffix(base, ".tmp") {
				continue
			}
			if ev.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = mw.addWatch(ev.Name)
				}
			}
			resetTimer()
		case _, ok := <-mw.watcher.Errors:
			if !ok {
				return
			}
		case <-timerC:
			timerC = nil
			if mw.onChange != nil {
				mw.onChange("fs-sync")
			}
		}
	}
}

// Close shuts down the filesystem watcher cleanly.
func (mw *ManifestWatcher) Close() error {
	var err error
	mw.once.Do(func() {
		close(mw.stopCh)
		err = mw.watcher.Close()
	})
	return err
}
