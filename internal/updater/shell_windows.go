//go:build windows

package updater

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	shcneUpdateItem   = 0x00002000
	shcneAssocChanged = 0x08000000
	shcnfIDList       = 0x0000
	shcnfPathW        = 0x0005
)

var (
	shell32DLL         = windows.NewLazySystemDLL("shell32.dll")
	procSHChangeNotify = shell32DLL.NewProc("SHChangeNotify")
)

// refreshWindowsShellIcon nudges Windows Explorer to refresh cached icon/version
// metadata for an executable replaced in-place by an in-app update.
func refreshWindowsShellIcon(exe string) {
	if p, err := windows.UTF16PtrFromString(exe); err == nil {
		_, _, _ = procSHChangeNotify.Call(
			uintptr(shcneUpdateItem),
			uintptr(shcnfPathW),
			uintptr(unsafe.Pointer(p)),
			0,
		)
	}
	_, _, _ = procSHChangeNotify.Call(
		uintptr(shcneAssocChanged),
		uintptr(shcnfIDList),
		0,
		0,
	)
}
