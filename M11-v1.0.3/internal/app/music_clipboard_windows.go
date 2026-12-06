package app

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"netease-music-mygo/internal/musiclink"
)

const clipboardLinkSupported = true
const unicodeClipboardText = 13 // CF_UNICODETEXT

var (
	linkUser32            = windows.NewLazySystemDLL("user32.dll")
	linkKernel32          = windows.NewLazySystemDLL("kernel32.dll")
	linkClipboardSequence = linkUser32.NewProc("GetClipboardSequenceNumber")
	linkClipboardOwner    = linkUser32.NewProc("GetClipboardOwner")
	linkClipboardOpen     = linkUser32.NewProc("OpenClipboard")
	linkClipboardClose    = linkUser32.NewProc("CloseClipboard")
	linkClipboardFormat   = linkUser32.NewProc("IsClipboardFormatAvailable")
	linkClipboardData     = linkUser32.NewProc("GetClipboardData")
	linkForeground        = linkUser32.NewProc("GetForegroundWindow")
	linkGlobalSize        = linkKernel32.NewProc("GlobalSize")
	linkGlobalLock        = linkKernel32.NewProc("GlobalLock")
	linkGlobalUnlock      = linkKernel32.NewProc("GlobalUnlock")
)

func clipboardSequence() uint32 {
	value, _, _ := linkClipboardSequence.Call()
	return uint32(value)
}

func clipboardOwnedByRhine() bool {
	owner, _, _ := linkClipboardOwner.Call()
	if owner == 0 {
		return false
	}
	var pid uint32
	_, _ = windows.GetWindowThreadProcessId(windows.HWND(owner), &pid)
	return pid == uint32(os.Getpid())
}

// The clipboard owner can render text on demand. Read on a worker so a slow
// owner cannot hold up Rhine's main thread, and bound the native allocation.
func readLinkClipboard(hwnd uintptr, sequence uint32) (string, uint32) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	foreground, _, _ := linkForeground.Call()
	if hwnd == 0 || foreground != hwnd || clipboardSequence() != sequence {
		return "", 0
	}
	opened, _, _ := linkClipboardOpen.Call(0)
	if opened == 0 {
		return "", 0
	}
	defer linkClipboardClose.Call()
	if foreground, _, _ := linkForeground.Call(); foreground != hwnd || clipboardSequence() != sequence {
		return "", 0
	}
	if clipboardOwnedByRhine() {
		return "", clipboardSequence()
	}
	if available, _, _ := linkClipboardFormat.Call(unicodeClipboardText); available == 0 {
		return "", clipboardSequence()
	}
	handle, _, _ := linkClipboardData.Call(unicodeClipboardText)
	if handle == 0 {
		return "", 0
	}
	size, _, _ := linkGlobalSize.Call(handle)
	if size < 2 || size > 2*(musiclink.MaxText+1) {
		return "", clipboardSequence()
	}
	address, _, _ := linkGlobalLock.Call(handle)
	if address == 0 {
		return "", 0
	}
	text := windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(address)), int(size/2)))
	linkGlobalUnlock.Call(handle)
	// A delayed render can advance the sequence while this thread owns the lock.
	return text, clipboardSequence()
}
