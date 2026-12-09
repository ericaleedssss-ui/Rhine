package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// A real right-button drag reveals the taskbar recess before release and keeps the backing size through docking and hover.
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
		start = image.Pt(r.Min.X+int((n.backingX+n.winW/2)*s.scale()), r.Min.Y+int((n.backingY+islandMiniH/2)*s.scale()))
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
	taskbarFrame := func() image.Image {
		var frame image.Image
		main(func() { frame = captureBehind(parent) })
		if frame == nil {
			t.Fatal("could not sample the composited taskbar")
		}
		return frame
	}
	// While still holding the right button, compare real Explorer pixels
	// with the untouched bar. The capsule itself is outside this sample.
	at(x, edge-int(125*z))
	time.Sleep(130 * time.Millisecond)
	plain := taskbarFrame()
	at(x, edge-int(46*z))
	time.Sleep(160 * time.Millisecond)
	approach := taskbarFrame()
	at(x, edge+int(7*z))
	time.Sleep(180 * time.Millisecond)
	var previewBox image.Rectangle
	main(func() { previewBox = n.dock.preview.box })
	if previewBox.Empty() || !previewBox.In(bar) {
		t.Fatalf("the held drag did not verify a taskbar recess: %v", previewBox)
	}
	marked := taskbarFrame()
	local := previewBox.Sub(bar.Min)
	delta := func(a, b uint32) int { return int(max(a, b) - min(a, b)) }
	changed := func(before, after image.Image, box image.Rectangle) int {
		pixels := 0
		for py := box.Min.Y; py < box.Max.Y; py += 2 {
			for px := box.Min.X; px < box.Max.X; px += 2 {
				r, g, b, _ := before.At(px, py).RGBA()
				u, v, w, _ := after.At(px, py).RGBA()
				if delta(r, u)+delta(g, v)+delta(b, w) > 5*257 {
					pixels++
				}
			}
		}
		return pixels
	}
	inside := local.Inset(int(7 * z))
	pixels := changed(plain, marked, inside)
	if pixels < inside.Dx()*inside.Dy()/10 {
		t.Fatalf("no recessed slot visible in the real taskbar while holding right button: %d changed samples", pixels)
	}
	// At the same center pixel the shallow approach should be between the
	// untouched bar and the fully visible recess (no binary flash-on).
	center := local.Min.Add(local.Size().Div(2))
	pRed, _, _, _ := plain.At(center.X, center.Y).RGBA()
	aRed, _, _, _ := approach.At(center.X, center.Y).RGBA()
	mRed, _, _, _ := marked.At(center.X, center.Y).RGBA()
	if near, full := delta(pRed, aRed), delta(pRed, mRed); near == 0 || near >= full {
		t.Errorf("recess intensity did not increase on approach: %d → %d → %d", pRed>>8, aRed>>8, mRed>>8)
	}
	if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
		if img, ok := marked.(interface {
			SubImage(image.Rectangle) image.Image
		}); ok {
			file, err := os.Create(filepath.Join(dir, "native-held-recess.png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, img.SubImage(local.Inset(-int(3*z)).Intersect(marked.Bounds())))
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	at(x, edge-int(125*z))
	time.Sleep(170 * time.Millisecond)

	if pixels := changed(plain, taskbarFrame(), inside); pixels > inside.Dx()*inside.Dy()/50 {
		t.Fatalf("slot pixels remained after dragging away without releasing: %d", pixels)
	}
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
	var backing, inFlight, seated image.Rectangle
	main(func() {
		backing = islandBarRect(hwnd)
		before = int(n.screenY * z)
	})
	button.Call(rightUp, 0, 0, 0, 0)
	held = false
	time.Sleep(70 * time.Millisecond)
	var moving bool
	main(func() {
		moving = n.dock.move != nil && n.dock.parent == 0
		goal = n.dock.slot.box.Min.Y
		intermediate = int(n.screenY * z)
		inFlight = islandBarRect(hwnd)
	})
	time.Sleep(330 * time.Millisecond)
	main(func() {
		p, _, _ := islandGetParent.Call(hwnd)
		if p == parent {
			seated = islandBarRect(hwnd)
			attached = seated.Min.Y + int(n.region.top) + 2
		}
	})
	t.Logf("%.2fx: held recess %d changed samples; release Y %d → %d → %d (clip Y %d); backing %v → %v → %v", z, pixels, before, intermediate, goal, attached, backing, inFlight, seated)
	if !moving || attached < goal-2 || attached > goal+2 || attached == 0 || backing != inFlight || backing != seated {
		t.Fatal("did not animate and then attach the same HWND to Explorer")
	}
	// UIA pre-probes again during a real drag. Test hover over the verified
	// slot where it actually seated, not the initial estimate's center.
	var seatCenter image.Point
	main(func() { seatCenter = n.dock.slot.box.Min.Add(n.dock.slot.box.Size().Div(2)) })
	at(seatCenter.X, bar.Min.Y-int(120*z))
	at(seatCenter.X, seatCenter.Y)
	var opened, closed bool
	frameSize := backing.Size()
	checkSize := func() {
		if actual := islandBarRect(hwnd); actual.Size() != frameSize {
			t.Errorf("hover handoff resized the backing HWND: %v, want %v", actual, frameSize)
		}
	}
	main(func() {
		checkSize()
		if n.open {
			t.Error("hover opened before dwell")
		}
	})
	for deadline := time.Now().Add(islandDwell + 550*time.Millisecond); time.Now().Before(deadline); {
		time.Sleep(55 * time.Millisecond)
		main(func() {
			checkSize()
			p, _, _ := islandGetParent.Call(hwnd)
			opened = p != parent && n.open
		})
		if opened {
			break
		}
	}
	at(x, bar.Min.Y-int(350*z))
	for range 17 {
		time.Sleep(55 * time.Millisecond)
		main(checkSize)
	}
	main(func() {
		p, _, _ := islandGetParent.Call(hwnd)
		closed = p == parent && !n.open
	})
	if !opened || !closed {
		t.Fatalf("actual hover/leave did not open and reseat the capsule: open %v, close %v", opened, closed)
	}
	at(seatCenter.X, seatCenter.Y)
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
