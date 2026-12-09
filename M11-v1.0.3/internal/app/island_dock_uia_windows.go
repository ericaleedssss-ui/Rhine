package app

import (
	"image"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	islandOLE            = windows.NewLazySystemDLL("ole32.dll")
	islandCoInitialize   = islandOLE.NewProc("CoInitializeEx")
	islandCoUninitialize = islandOLE.NewProc("CoUninitialize")
	islandCoCreate       = islandOLE.NewProc("CoCreateInstance")
)

func islandUIACall(obj uintptr, slot uintptr, args ...uintptr) uintptr {
	vtable := *(*uintptr)(unsafe.Pointer(obj))
	method := *(*uintptr)(unsafe.Pointer(vtable + slot*unsafe.Sizeof(obj)))
	r, _, _ := syscall.SyscallN(method, append([]uintptr{obj}, args...)...)
	return r
}

func islandUIAFailed(hr uintptr) bool { return int32(hr) < 0 }

// Sample Explorer on a short-lived MTA thread, never on the render thread.
// Cache rectangle and type data as one UIA request; fail closed if the Shell
// doesn't expose a useful control tree. Nil means no safe dock target.
func probeIslandTaskbar(parent uintptr, bar image.Rectangle) []image.Rectangle {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const rpcEChangedMode = 0x80010106
	hr, _, _ := islandCoInitialize.Call(0, 0) // COINIT_MULTITHREADED
	if islandUIAFailed(hr) && uint32(hr) != rpcEChangedMode {
		return nil
	}
	if !islandUIAFailed(hr) {
		defer islandCoUninitialize.Call()
	}
	clsid := windows.GUID{Data1: 0xe22ad333, Data2: 0xb25f, Data3: 0x460c, Data4: [8]byte{0x83, 0xd0, 0x05, 0x81, 0x10, 0x73, 0x95, 0xc9}} // CUIAutomation8
	iid := windows.GUID{Data1: 0x34723aff, Data2: 0x0c9d, Data3: 0x49d0, Data4: [8]byte{0x98, 0x96, 0x7a, 0xb5, 0x2d, 0xf8, 0xcd, 0x8a}}   // IUIAutomation2
	var automation, root, cache, condition, elements uintptr
	hr, _, _ = islandCoCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&automation)))
	if islandUIAFailed(hr) || automation == 0 {
		return nil
	}
	defer islandUIACall(automation, 2)
	islandUIACall(automation, 61, 600) // ConnectionTimeout
	islandUIACall(automation, 63, 600) // TransactionTimeout
	if islandUIAFailed(islandUIACall(automation, 6, parent, uintptr(unsafe.Pointer(&root)))) || root == 0 {
		return nil
	}
	defer islandUIACall(root, 2)
	if islandUIAFailed(islandUIACall(automation, 20, uintptr(unsafe.Pointer(&cache)))) || cache == 0 {
		return nil
	}
	defer islandUIACall(cache, 2)
	for _, prop := range []uintptr{30001, 30002, 30003, 30022} { // bounds, PID, type, offscreen
		if islandUIAFailed(islandUIACall(cache, 3, prop)) {
			return nil
		}
	}
	if islandUIAFailed(islandUIACall(automation, 21, uintptr(unsafe.Pointer(&condition)))) || condition == 0 {
		return nil
	}
	defer islandUIACall(condition, 2)
	if islandUIAFailed(islandUIACall(root, 8, 4, condition, cache, uintptr(unsafe.Pointer(&elements)))) || elements == 0 {
		return nil
	}
	defer islandUIACall(elements, 2)
	var count int32
	if islandUIAFailed(islandUIACall(elements, 3, uintptr(unsafe.Pointer(&count)))) || count < 1 || count > 2048 {
		return nil
	}
	var pid uint32
	procGetWindowThreadProcessIdDesk.Call(parent, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return nil
	}
	maxButtonW := bar.Dx() * 3 / 4
	occupied := make([]image.Rectangle, 0, count)
	for i := int32(0); i < count; i++ {
		var item uintptr
		if islandUIAFailed(islandUIACall(elements, 4, uintptr(i), uintptr(unsafe.Pointer(&item)))) || item == 0 {
			return nil
		}
		var id, kind, offscreen int32
		var r trayRect
		// Cached getters don't enter Explorer again.
		ok := !islandUIAFailed(islandUIACall(item, 52, uintptr(unsafe.Pointer(&id)))) &&
			!islandUIAFailed(islandUIACall(item, 53, uintptr(unsafe.Pointer(&kind)))) &&
			!islandUIAFailed(islandUIACall(item, 70, uintptr(unsafe.Pointer(&offscreen)))) &&
			!islandUIAFailed(islandUIACall(item, 75, uintptr(unsafe.Pointer(&r))))
		islandUIACall(item, 2)
		if !ok {
			return nil
		}
		if offscreen != 0 || uint32(id) != pid {
			continue
		}
		switch kind {
		case 50000, 50002, 50003, 50004, 50005, 50007, 50011, 50013, 50015, 50019, 50027, 50031: // interactive controls
			box := image.Rect(int(r.left), int(r.top), int(r.right), int(r.bottom)).Intersect(bar)
			if !box.Empty() && box.Dx() <= maxButtonW {
				occupied = append(occupied, box)
			}
		}
	}
	if len(occupied) < 1 {
		return nil
	}
	return occupied
}
