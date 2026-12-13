//go:build windows

package main

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const (
	// windowsAppIconResID matches winres.RT_ICON (3), the resource ID embedded by
	// build/windows/gen-syso.sh (via `wails3 generate syso`) and expected by Wails v3.
	windowsAppIconResID = 3

	winLRShared = 0x00008000
)

var (
	user32DLL      = windows.NewLazySystemDLL("user32.dll")
	procLoadImageW = user32DLL.NewProc("LoadImageW")
)

func platformAppIcon() []byte {
	return appIconICO
}

// applyWindowsWindowIcon sets both ICON_SMALL (titlebar) and ICON_BIG (taskbar / Alt+Tab)
// using DPI-appropriate sizes from the embedded PE resource, falling back to appIconICO so
// even a local bare `go build` without a .syso displays the SkillDeck icon cleanly.
func applyWindowsWindowIcon(win *application.WebviewWindow) {
	var once sync.Once
	apply := func() {
		native := win.NativeWindow()
		if native == nil {
			return
		}
		hwnd := w32.HWND(uintptr(native))
		if hwnd == 0 {
			return
		}
		hInst := w32.GetModuleHandle("")

		smallIcon := loadWindowsResourceIcon(hInst, windowsAppIconResID, w32.GetSystemMetrics(w32.SM_CXSMICON), w32.GetSystemMetrics(w32.SM_CYSMICON))
		if smallIcon == 0 && len(appIconICO) > 0 {
			smallIcon, _ = w32.CreateSmallHIconFromImage(appIconICO)
		}
		if smallIcon != 0 {
			w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(smallIcon))
		}

		bigIcon := loadWindowsResourceIcon(hInst, windowsAppIconResID, w32.GetSystemMetrics(w32.SM_CXICON), w32.GetSystemMetrics(w32.SM_CYICON))
		if bigIcon == 0 && len(appIconICO) > 0 {
			bigIcon, _ = w32.CreateLargeHIconFromImage(appIconICO)
		}
		if bigIcon != 0 {
			w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(bigIcon))
		}
	}

	win.OnWindowEvent(events.Windows.WindowShow, func(_ *application.WindowEvent) {
		once.Do(apply)
	})
}

func loadWindowsResourceIcon(hInst w32.HINSTANCE, resID uint16, cx, cy int) w32.HICON {
	if hInst == 0 {
		return 0
	}
	ret, _, _ := procLoadImageW.Call(
		uintptr(hInst),
		uintptr(resID),
		uintptr(w32.IMAGE_ICON),
		uintptr(cx),
		uintptr(cy),
		uintptr(winLRShared),
	)
	return w32.HICON(ret)
}
