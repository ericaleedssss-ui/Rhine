//go:build !windows

package app

func (n *notch) clipEdge(w, h, radius float32) {}
