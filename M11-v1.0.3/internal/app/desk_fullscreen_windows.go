package app

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	procSHQueryUserNotificationState = syscall.NewLazyDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
	procGetWindowThreadProcessIdDesk = switcherUser32.NewProc("GetWindowThreadProcessId")
	procIsIconicDesk                 = switcherUser32.NewProc("IsIconic")
	procGetWindowRectDesk            = switcherUser32.NewProc("GetWindowRect")
	procGetMonitorInfoDesk           = switcherUser32.NewProc("GetMonitorInfoW")
	procMonitorFromWindowDesk        = switcherUser32.NewProc("MonitorFromWindow")
)

var procIsWindowVisibleDesk = switcherUser32.NewProc("IsWindowVisible")

type deskNativeRect struct{ left, top, right, bottom int32 }

// fullscreenInFront reports whether another app is full screen in front: a
// game, in a full-screen mode of its own or in a window as large as the
// screen, a video played full screen, or a presentation. Windows says so as
// it holds back its notifications. Only the lyrics window's monitor is checked.
func fullscreenInFront(desk uintptr) bool {
	if procSHQueryUserNotificationState.Find() != nil {
		return false
	}
	var state int32
	if hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); hr != 0 {
		return false
	}
	const (
		qunsBusy             = 2 // a full-screen app
		qunsRunningD3DFull   = 3 // a full-screen Direct3D app, a game
		qunsPresentationMode = 4
	)
	if state != qunsBusy && state != qunsRunningD3DFull && state != qunsPresentationMode {
		return false
	}
	hwnd, _, _ := procGetForegroundWnd.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessIdDesk.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	iconic, _, _ := procIsIconicDesk.Call(hwnd)
	visible, _, _ := procIsWindowVisibleDesk.Call(hwnd)
	if int(pid) == os.Getpid() || iconic != 0 || visible == 0 {
		return false
	}
	var name [64]uint16
	procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if shellWindowClass(syscall.UTF16ToString(name[:])) {
		return false
	}
	var win deskNativeRect
	if ok, _, _ := procGetWindowRectDesk.Call(hwnd, uintptr(unsafe.Pointer(&win))); ok == 0 {
		return false
	}
	monitor, _, _ := floatMonitorFromWindow.Call(hwnd, 2 /* nearest */)
	if desk != 0 {
		own, _, _ := floatMonitorFromWindow.Call(desk, 2 /* nearest */)
		if own != 0 && own != monitor {
			return false
		}
	}
	var info struct {
		size          uint32
		monitor, work deskNativeRect
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetMonitorInfoDesk.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return false
	}
	return coversMonitor(win, info.monitor)
}

// ownFullscreenInFront reports whether the app's own window main, full
// screen, is in front on the lyrics' monitor (desk; 0: any): Now Playing
// in full screen shows the lyrics itself, and the desktop lyrics over it
// went on showing with 全屏时也显示 off (#594). The app's other windows in
// front, a menu or a dialog over it, count as it.
func ownFullscreenInFront(main, desk uintptr) bool {
	if main == 0 {
		return false
	}
	hwnd, _, _ := procGetForegroundWnd.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	procGetWindowThreadProcessIdDesk.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		return false
	}
	if v, _, _ := procIsIconicDesk.Call(main); v != 0 {
		return false
	}
	if desk != 0 {
		mon, _, _ := procMonitorFromWindowDesk.Call(main, 2 /* nearest */)
		if own, _, _ := procMonitorFromWindowDesk.Call(desk, 2 /* nearest */); own != 0 && own != mon {
			return false
		}
	}
	return true
}

func deskMouseHeld() bool {
	r, _, _ := procSwitcherKeyState.Call(0x01)
	return r&0x8000 != 0
}

func shellWindowClass(class string) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return true
	default:
		return false
	}
}

func coversMonitor(win, mon deskNativeRect) bool {
	const slack = 2
	return win.left <= mon.left+slack && win.top <= mon.top+slack &&
		win.right >= mon.right-slack && win.bottom >= mon.bottom-slack
}
