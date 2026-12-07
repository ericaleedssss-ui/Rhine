//go:build !windows

package app

func disableNotchWindowFrame(hwnd uintptr) {}

func (n *notch) clipEdge(w, h, radius float32) {}

func notchUsesAlpha(uintptr) bool { return false }

func islandCursorMonitor() int64 { return -1 }
