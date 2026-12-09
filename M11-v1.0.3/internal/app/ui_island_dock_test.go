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

// A width setting changes the dock's DIP width, not its height or safety margins.
func TestIslandDockWidthInSafeGap(t *testing.T) {
	a := newTestApp()
	a.settings.NotchScale = 1.4
	n := &notch{a: a}
	bar := image.Rect(0, 1000, 1600, 1096)
	for i, want := range []int{480, 632, 792} {
		a.settings.NotchWidth = islandWidths[i]
		if got := n.islandDockBox(bar, nil, 700, 2); got.Size() != image.Pt(want, 76) {
			t.Errorf("%s: got %v, want %dx76", islandWidths[i], got.Size(), want)
		}
	}
	busy := []image.Rectangle{image.Rect(512, 1000, 1400, 1096)}
	if got := n.islandDockBox(bar, busy, 250, 2); got.Dx() != 500 || got.Max.X != 506 {
		t.Errorf("wide capsule did not shrink to the safe gap: %v", got)
	}
	if got := n.islandDockBox(bar, busy, 1500, 2); got.Size() != image.Pt(76, 76) || got.Overlaps(busy[0]) {
		t.Errorf("narrow gap did not fall back to a safe cover: %v", got)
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

// Bottom-taskbar expand/collapse blooms inside one fixed HWND even at 140% scale,
// avoiding SetWindowPos jitter during the morph.
func TestIslandDockSingleHWNDBloom(t *testing.T) {
	a := newTestApp()
	a.settings.NotchScale = 1.4
	n := &notch{a: a, edge: true, winW: islandWindowW, winH: islandWindowH}
	d := mygo.Display{ScaleFactor: 2, WorkArea: mygo.Rectangle{Width: 1600, Height: 852}}
	s := islandDockSlot{parent: 1, bar: image.Rect(0, 1704, 3200, 1800), box: image.Rect(1000, 1714, 1632, 1790), display: d}
	n.dock.slot = s
	n.dock.parent = 1
	n.placeDock(s)

	// Open settings at maximum 140% scale and verify single-HWND bloom math.
	n.sheet = islandSettingsSheet
	n.dock.parent = 0 // detachDockWindow is a no-op without a live HWND; simulate detach
	// Re-seat for beginDockExpand's wasSeated check by calling with fake parent=0 fallback:
	n.dock.curOffX, n.dock.curOffY = 0, 0
	if !n.beginDockExpand() {
		t.Fatal("beginDockExpand failed")
	}
	if n.dock.move != nil {
		t.Fatal("bottom-taskbar settings at 140% unexpectedly fell back to dock.move")
	}
	if !n.dock.bloomJump || n.dock.jumpY <= 0 {
		t.Fatalf("expected positive upward bloom offset, got jump=%v y=%v", n.dock.bloomJump, n.dock.jumpY)
	}
	wantTop := float32(d.WorkArea.Y+d.WorkArea.Height-islandGap) - islandSettingsH*1.4
	if got := n.screenY; got < wantTop-.5 || got > wantTop+.5 {
		t.Fatalf("expanded HWND top %v, want %v", got, wantTop)
	}

	// Collapse back inside the same HWND without creating a dock.move.
	n.sheet = islandNoSheet
	n.open = false
	n.beginDockCollapse()
	if !n.dock.collapsing || n.dock.move != nil {
		t.Fatalf("expected single-HWND collapse, got collapsing=%v move=%v", n.dock.collapsing, n.dock.move)
	}
	n.completeDockCollapse()
	if n.dock.collapsing || n.dock.jumpY != 0 || n.dock.curOffY != 0 {
		t.Fatalf("completeDockCollapse did not reset bloom state: %+v", n.dock)
	}
	if got := n.screenY; got != float32(s.box.Min.Y)/s.scale() {
		t.Fatalf("restored slot top %v, want %v", got, float32(s.box.Min.Y)/s.scale())
	}
}
