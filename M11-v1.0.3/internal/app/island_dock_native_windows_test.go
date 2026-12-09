package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// The real Shell receives the composed capsule HWND, but not the expanded panel.
func TestIslandNativeTaskbarDock(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	result := make(chan error, 1)
	mygo.RunOnMain(func() {
		a := newTestApp()
		a.settings.Notch, a.settings.NotchVirtual = true, true
		a.pl.Cue([]netease.Track{{ID: 1, Name: "Rhine Taskbar Dock", Artists: []netease.Artist{{Name: "Native QA"}}}})
		original := cursorPoint
		point := mygo.Point{}
		cursorPoint = func() mygo.Point { return point }
		a.initNotch()
		n := a.notch
		finish := func(err error) {
			a.quitting = true
			cursorPoint = original
			if n.win != nil {
				n.clearDock()
				n.win.Destroy()
			}
			if a.tray != nil {
				a.tray.Destroy()
			}
			result <- err
		}
		if !n.edgeAlpha {
			finish(fmt.Errorf("composed flyout unavailable"))
			return
		}
		d := mygo.Screen.PrimaryDisplay()
		var parent uintptr
		for _, h := range taskbars() {
			if m, _, _ := floatMonitorFromWindow.Call(h, 0); int64(m) == d.ID {
				parent = h
				break
			}
		}
		bar := islandVisibleBar(parent, d)
		if bar.Empty() {
			finish(fmt.Errorf("no visible horizontal primary taskbar"))
			return
		}
		frame := func(delay time.Duration, f func()) { time.AfterFunc(delay, func() { mygo.RunOnMain(f) }) }
		go func() {
			busy := probeIslandTaskbar(parent, bar)
			mygo.RunOnMain(func() {
				if len(busy) == 0 {
					finish(fmt.Errorf("no taskbar UI Automation occupancy"))
					return
				}
				n.dock.layout = islandDockLayout{parent: parent, bar: bar, occupied: busy, at: time.Now()}
				var s islandDockSlot
				for x := bar.Min.X + 10; x < bar.Max.X; x += 16 {
					s = n.dockSlot(parent, bar, d, x)
					if s.box.Dx() >= int(160*s.scale()) {
						break
					}
				}
				if s.parent == 0 {
					finish(fmt.Errorf("no safe gap found in %v (%d controls)", bar, len(busy)))
					return
				}
				t.Logf("taskbar %v, %d occupied controls, capsule %v at %.2fx", bar, len(busy), s.box, s.scale())
				input := func(kind ui.InputKind, button int) {
					n.islandDragInput(ui.InputEvent{Kind: kind, Button: button, Time: time.Now()})
				}
				point = mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY) + 20}
				input(ui.InputPointerDown, 1)
				point = mygo.Point{X: int(float32(s.box.Min.X+s.box.Dx()/2) / s.scale()), Y: int(float32(s.box.Min.Y+s.box.Dy()/2) / s.scale())}
				input(ui.InputPointerMove, 1)
				if n.dock.preview.parent != parent || n.dock.parent != 0 {
					finish(fmt.Errorf("right drag did not preview without attaching"))
					return
				}
				input(ui.InputPointerUp, 1)
				if n.dock.move == nil || n.dock.parent != 0 {
					finish(fmt.Errorf("right release did not start the handoff animation"))
					return
				}
				s = n.dock.slot
				frame(360*time.Millisecond, func() {
					hwnd := n.win.NativeHandle()
					dp := n.dock.parent
					if p, _, _ := islandGetParent.Call(hwnd); p != parent || dp != parent || !n.win.IsVisible() {
						finish(fmt.Errorf("dock failed: actual %x, tracked %x; wanted %x", p, dp, parent))
						return
					}
					actual := islandBarRect(hwnd)
					painted := image.Rect(actual.Min.X+int(n.winW*s.scale()/2)-s.box.Dx()/2, actual.Min.Y, actual.Min.X+int(n.winW*s.scale()/2)+(s.box.Dx()+1)/2, actual.Min.Y+s.box.Dy())
					if !painted.In(bar) || (painted.Min.Sub(s.box.Min)).X > 2 || (painted.Min.Sub(s.box.Min)).X < -2 || painted.Min.Y != s.box.Min.Y {
						finish(fmt.Errorf("native capsule %v is not in its taskbar slot %v (HWND %v)", painted, s.box, actual))
						return
					}
					if !islandSameDPI(hwnd, parent) {
						finish(fmt.Errorf("DPI awareness changed on docking"))
						return
					}
					if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
						img := captureBehind(hwnd)
						if img == nil {
							finish(fmt.Errorf("no desktop pixels after dock"))
							return
						}
						crop := painted.Sub(actual.Min).Inset(-4).Intersect(img.Bounds())
						if source, ok := img.(interface {
							SubImage(image.Rectangle) image.Image
						}); ok {
							img = source.SubImage(crop)
						}
						f, err := os.Create(filepath.Join(dir, "native-taskbar-docked.png"))
						if err != nil {
							finish(err)
							return
						}
						err = png.Encode(f, img)
						f.Close()
						if err != nil {
							finish(err)
							return
						}
					}
					n.openDock()
					if m := n.dock.move; m != nil {
						point = mygo.Point{X: int(m.toX + n.winW/2), Y: int(m.toY + 30)}
					}
					frame(300*time.Millisecond, func() {
						if p, _, _ := islandGetParent.Call(hwnd); p != 0 || !n.open || n.dock.slot.parent != parent {
							finish(fmt.Errorf("opening docked capsule did not detach its panel: parent %x, open %v, slot %x", p, n.open, n.dock.slot.parent))
							return
						}
						n.open = false
						n.animateDock()
						frame(320*time.Millisecond, func() {
							if p, _, _ := islandGetParent.Call(hwnd); p != parent {
								finish(fmt.Errorf("collapsed panel did not return to the taskbar"))
								return
							}
							point = mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY) + 12}
							input(ui.InputPointerDown, 1)
							point.Y -= 160
							input(ui.InputPointerMove, 1)
							input(ui.InputPointerUp, 1)
							if p, _, _ := islandGetParent.Call(hwnd); p != 0 || n.dock.slot.parent != 0 || n.currentPos == nil || a.settings.NotchPosition != nil {
								finish(fmt.Errorf("right drag out did not restore floating mode without changing home"))
								return
							}
							finish(nil)
						})
					})
				})
			})
		}()
	})
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("taskbar dock timed out")
	}
}
