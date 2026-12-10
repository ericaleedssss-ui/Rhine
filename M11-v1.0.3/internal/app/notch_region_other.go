//go:build !windows

package app

func disableNotchWindowFrame(hwnd uintptr) {}

func (n *notch) clipEdge(w, h, radius float32) {}

func (n *notch) clipEdgeAt(offsetX, offsetY, w, h, radius float32, growOnly bool) {}

func notchUsesAlpha(uintptr) bool    { return false }
func disableMiniFlightInput(uintptr) {}

func islandCursorMonitor() int64 { return -1 }
