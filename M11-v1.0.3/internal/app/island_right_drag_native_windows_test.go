package app

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// A real right-button drag keeps the preview stable at the edge and leaves travel for release.
func TestIslandNativeRightDrag(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop and moves the mouse")
	}
	main := func(f func()) {
		done := make(chan struct{})
		mygo.RunOnMain(func() { f(); close(done) })
		<-done
	}
	var a *app
	var n *notch
	var hwnd, parent uintptr
	var d mygo.Display
	var bar image.Rectangle
	var cursor trayPoint
	main(func() {
		cursor = cursorPos()
		d = mygo.Screen.PrimaryDisplay()
		for _, h := range taskbars() {
			if m, _, _ := floatMonitorFromWindow.Call(h, 0); int64(m) == d.ID {
				parent = h
				break
			}
		}
		bar = islandVisibleBar(parent, d)
	})
	if bar.Empty() || bar.Min.Y < int(float64(d.WorkArea.Y+64)*d.ScaleFactor) {
		t.Skip("requires a visible bottom taskbar")
	}
	busy := probeIslandTaskbar(parent, bar)
	if len(busy) == 0 {
		t.Fatal("no taskbar UI Automation occupancy")
	}
	move := user32.NewProc("SetCursorPos")
	button := user32.NewProc("mouse_event")
	const rightDown, rightUp = 0x0008, 0x0010
	held := false
	t.Cleanup(func() {
		if held {
			button.Call(rightUp, 0, 0, 0, 0)
		}
		if n != nil {
			main(func() {
				a.quitting = true
				n.clearDock()
				n.win.Destroy()
				a.tray.Destroy()
			})
		}
		move.Call(uintptr(cursor.x), uintptr(cursor.y))
	})
	var s islandDockSlot
	var start image.Point
	main(func() {
		a = newTestApp()
		a.settings.Notch, a.settings.NotchVirtual = true, true
		a.initNotch()
		n = a.notch
		hwnd = n.win.NativeHandle()
		n.dock.layout = islandDockLayout{parent: parent, bar: bar, occupied: busy, at: time.Now()}
		for x := bar.Min.X + 10; x < bar.Max.X; x += 16 {
			s = n.dockSlot(parent, bar, d, x)
			if s.box.Dx() >= int(160*s.scale()) {
				break
			}
		}
		n.currentPos = &islandPosition{Display: d.Label, X: .5, Y: .55}
		n.placeIsland(d)
	})
	if s.parent == 0 || !n.edgeAlpha {
		t.Fatal("no available composed taskbar slot")
	}
	time.Sleep(350 * time.Millisecond)
	main(func() {
		r := islandBarRect(hwnd)
		start = image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+int(islandMiniH*s.scale()/2))
	})
	at := func(x, y int) {
		move.Call(uintptr(x), uintptr(y))
		time.Sleep(35 * time.Millisecond)
	}
	at(start.X, start.Y)
	button.Call(rightDown, 0, 0, 0, 0)
	held = true
	time.Sleep(30 * time.Millisecond)
	var started bool
	main(func() { started = n.dragStart != nil })
	if !started {
		t.Fatal("real right-button down did not reach the island")
	}
	x := s.box.Min.X + s.box.Dx()/2
	z := s.scale()
	half := int(islandMiniH * z / 2)
	// Enter first, then cross the previous entry threshold in both directions.
	edge := bar.Min.Y - int(5*z) - half
	at(x, edge-int(55*z))
	at(x, edge+int(7*z))
	changes := 0
	preview := func() bool {
		var on bool
		main(func() { on = n.dock.preview.parent != 0 })
		return on
	}
	if !preview() {
		t.Fatal("drag did not enter the dock preview")
	}
	last := true
	for _, offset := range []int{-3, 3, -3, 3} {
		at(x, edge+int(float32(offset)*z))
		on := preview()
		if on != last {
			changes++
		}
		last = on
	}
	at(x, s.box.Min.Y+half)
	var before, intermediate, goal, attached int
	main(func() { before = islandBarRect(hwnd).Min.Y })
	button.Call(rightUp, 0, 0, 0, 0)
	held = false
	time.Sleep(70 * time.Millisecond)
	var moving bool
	main(func() {
		moving = n.dock.move != nil && n.dock.parent == 0
		goal = n.dock.slot.box.Min.Y
		intermediate = islandBarRect(hwnd).Min.Y
	})
	time.Sleep(330 * time.Millisecond)
	main(func() {
		p, _, _ := islandGetParent.Call(hwnd)
		if p == parent {
			attached = islandBarRect(hwnd).Min.Y
		}
	})
	t.Logf("scale %.2f, preview toggles %d, release screen-Y %d → %d (in flight) → %d, attached Y %d", z, changes, before, intermediate, goal, attached)
	if !moving || attached != goal || attached == 0 {
		t.Fatal("did not animate and then attach the same HWND to Explorer")
	}
	at(x, goal+int(12*z))
	button.Call(rightDown, 0, 0, 0, 0)
	held = true
	time.Sleep(30 * time.Millisecond)
	at(x, bar.Min.Y-int(100*z))
	button.Call(rightUp, 0, 0, 0, 0)
	held = false
	time.Sleep(80 * time.Millisecond)
	var floating bool
	main(func() {
		p, _, _ := islandGetParent.Call(hwnd)
		floating = p != parent && n.dock.slot.parent == 0 && n.a.settings.NotchPosition == nil
	})
	if !floating {
		t.Error("drag-out did not detach, or changed the saved position")
	}
	if changes != 0 || goal-before < int(8*z) || intermediate <= before || intermediate >= goal {
		t.Error("preview toggled at the boundary or consumed the release travel")
	}
}
