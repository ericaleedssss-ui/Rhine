package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// A reachable window stays on its display, while a removed display uses the visible fallback.
func TestFloatSpotsUseVisibleWorkArea(t *testing.T) {
	const testW, testH = 420, 116
	primary := mygo.Display{ID: 1, WorkArea: mygo.Rectangle{Width: 1280, Height: 720}}
	side := mygo.Display{ID: 2, WorkArea: mygo.Rectangle{X: -960, Y: 130, Width: 960, Height: 510}, ScaleFactor: 1.5}
	displays := []mygo.Display{primary, side}
	pos, ok := fitFloat(displays, -220, 570, testW, testH)
	if !ok || pos.display.ID != 2 || pos.x+testW != 0 || pos.y+testH != 640 {
		t.Fatalf("crossing the edge did not fit on the second display: %+v", pos)
	}
	if _, ok := fitFloat(displays[:1], -960, 130, testW, testH); ok {
		t.Fatal("the removed display's spot is no longer reachable")
	}
	pos = defaultFloat(primary, deskW, deskH)
	if pos.x != (1280-deskW)/2 || pos.y != 720-deskH-40 {
		t.Fatalf("invalid fallback: %+v", pos)
	}
}

// Restoring lyrics near the taskbar should not move them up or onto another monitor.
func TestDeskRestoresPositionOverTaskbar(t *testing.T) {
	d := mygo.Display{
		Label: "side", Bounds: mygo.Rectangle{X: -1280, Width: 1280, Height: 720},
		WorkArea: mygo.Rectangle{X: -1280, Width: 1280, Height: 680},
	}
	displays := []mygo.Display{d}
	x, y := -1100, 560
	if pos, ok := fitSavedDesk(displays, x, y, deskW, deskH, d.Label); !ok || pos.x != x || pos.y != y {
		t.Fatalf("saved desktop lyrics moved: %+v, fits=%v", pos, ok)
	}
	if _, ok := fitSavedDesk(displays, x, y, deskW, deskH, "removed"); ok {
		t.Fatal("position from a disconnected monitor was reused")
	}
}
