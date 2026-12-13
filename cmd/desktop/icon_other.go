//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func platformAppIcon() []byte {
	return appIcon
}

func applyWindowsWindowIcon(_ *application.WebviewWindow) {}
