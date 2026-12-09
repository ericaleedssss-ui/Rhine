package app

import (
	"image"
	"testing"
)

// Taskbar gaps never cover the tray or app buttons, including when tabs fill the gap.
func TestIslandTaskbarGap(t *testing.T) {
	bar := image.Rect(-1600, 1000, 0, 1048)
	occupied := []image.Rectangle{image.Rect(-1180, 1000, -400, 1048), image.Rect(-300, 1000, 0, 1048)}
	for _, tc := range []struct{ x, w int }{{-1500, 238}, {-1000, 0}, {-350, 32}, {-75, 0}} {
		box := islandTaskbarGap(bar, occupied, tc.x, 238, 32, 32, 4)
		if box.Dx() != tc.w {
			t.Errorf("at %d: %v, expected width %d", tc.x, box, tc.w)
		}
		for _, icon := range occupied {
			if box.Overlaps(icon) {
				t.Errorf("capsule overlaps %v", icon)
			}
		}
	}
}
