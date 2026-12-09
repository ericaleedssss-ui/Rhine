package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo"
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

// Leaving the slot early cancels the dwell; after expansion, the slot and
// corridor keep it open until the pointer leaves the entire union.
func TestIslandDockHoverUnion(t *testing.T) {
	a := newTestApp()
	n := &notch{a: a, edge: true, winW: islandWindowW, winH: islandWindowH}
	d := mygo.Display{ScaleFactor: 2, WorkArea: mygo.Rectangle{Width: 1600, Height: 852}}
	s := islandDockSlot{parent: 1, bar: image.Rect(0, 1704, 3200, 1800), box: image.Rect(1000, 1714, 1632, 1790), display: d}
	n.dock.slot = s
	n.placeDock(s)
	now := time.Unix(100, 0)
	at := mygo.Point{X: 660, Y: 877}
	out := mygo.Point{X: 1000, Y: 800}
	n.updatePointer(at, now)
	n.updatePointer(out, now.Add(islandDwell-time.Millisecond))
	if n.open || !n.wakeAt.IsZero() {
		t.Fatal("an early exit should cancel the dock dwell")
	}
	n.updatePointer(at, now.Add(time.Second))
	n.updatePointer(at, now.Add(time.Second+islandDwell))
	if !n.open {
		t.Fatal("hover did not open the taskbar capsule")
	}
	n.placeDock(s)
	if got := n.screenY + islandOpenH; got != 842 {
		t.Fatalf("panel bottom %v, want 842", got)
	}
	for i, pt := range []mygo.Point{at, {X: 660, Y: 849}, {X: 660, Y: 820}} {
		if inside, _ := n.updatePointer(pt, now.Add(time.Duration(i+3)*time.Second)); !inside || !n.open {
			t.Fatalf("lost the panel at %v in the hover union", pt)
		}
	}
	n.updatePointer(out, now.Add(6*time.Second))
	if n.open {
		t.Fatal("outside the union, the panel must close")
	}
}
