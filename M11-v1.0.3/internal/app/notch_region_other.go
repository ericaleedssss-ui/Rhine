//go:build !windows

package app

func disableNotchWindowFrame(hwnd uintptr) {}

func (n *notch) clipEdge(w, h, radius float32) {}
