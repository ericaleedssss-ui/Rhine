package app

import "testing"

// The window clip follows the compact panel at high DPI and vanishes with it.
func TestNotchRegionMatchesVisiblePanel(t *testing.T) {
	want := notchOutline{left: 268, right: 788, bottom: 64, diameter: 40}
	if got := notchRegionPixels(528, 260, 32, 10, 2); got != want {
		t.Fatalf("compact outline = %+v, want %+v", got, want)
	}
	if got := notchRegionPixels(528, 0, 0, 10, 2); got.right != 0 || got.bottom != 0 {
		t.Fatalf("collapsed outline occupies screen space: %+v", got)
	}
}
