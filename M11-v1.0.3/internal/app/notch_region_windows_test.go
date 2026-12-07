package app

import "testing"

// The window clip follows the compact panel at high DPI and vanishes with it.
func TestNotchRegionMatchesVisiblePanel(t *testing.T) {
	want := notchOutline{left: 140, right: 900, bottom: 80, diameter: 80}
	if got := notchRegionPixels(islandWindowW, islandMiniW, islandMiniH, islandMiniR, 2); got != want {
		t.Fatalf("compact outline = %+v, want %+v", got, want)
	}
	if got := notchRegionPixels(islandWindowW, 0, 0, islandMiniR, 2); got.right != 0 || got.bottom != 0 {
		t.Fatalf("collapsed outline occupies screen space: %+v", got)
	}
}
