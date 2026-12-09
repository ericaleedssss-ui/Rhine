package app

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Repeatedly handing the HWND to Explorer must not shrink or clip the capsule or the expanded panel.
func TestIslandNativeTaskbarDock(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	art, photo := loadCinemaQA(t)
	result := make(chan error, 1)
	mygo.RunOnMain(func() {
		a := newTestApp()
		a.settings.Notch, a.settings.NotchVirtual = true, true
		a.settings.NotchScale = 1.4
		a.opaqueGlass = true // keep captured edge pixels independent of the wallpaper
		seedCinemaQA(a, art)
		original := cursorPoint
		point := mygo.Point{}
		cursorPoint = func() mygo.Point { return point }
		a.initNotch()
		n := a.notch
		presetCinemaQABitmap(n, art, photo, true)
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
				point = mygo.Point{X: int(float32(s.box.Min.X+s.box.Dx()/2) / s.scale()), Y: int(float32(s.box.Min.Y+s.box.Dy()/2) / s.scale())}
				// Drive the drop on this display without moving the real mouse.
				drag := &islandDrag{}
				preview := func(drop bool) bool {
					return n.previewIslandDock(drag, d, point, float32(point.X)-100, float32(point.Y)-20, 200, 40, drop)
				}
				if !preview(false) || n.dock.preview.parent != parent || n.dock.parent != 0 {
					finish(fmt.Errorf("right drag did not preview without attaching"))
					return
				}
				if !preview(true) || n.dock.move == nil || n.dock.parent != 0 {
					finish(fmt.Errorf("right release did not start the handoff animation"))
					return
				}
				s = n.dock.slot
				frame(440*time.Millisecond, func() {
					hwnd := n.win.NativeHandle()
					dp := n.dock.parent
					if p, _, _ := islandGetParent.Call(hwnd); p != parent || dp != parent || !n.win.IsVisible() {
						finish(fmt.Errorf("dock failed: actual %x, tracked %x; wanted %x", p, dp, parent))
						return
					}
					actual := islandBarRect(hwnd)
					painted := s.box
					if !painted.In(bar) || !painted.In(actual) {
						finish(fmt.Errorf("capsule %v not contained in taskbar %v and backing %v", painted, bar, actual))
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
					sample := func(label string, width, height float32) error {
						px := func(x float32) int { return int(math.Round(float64(x * s.scale()))) }
						want := image.Pt(px(n.winW), px(n.winH))
						bounds := islandBarRect(hwnd)
						if got := bounds.Size(); got != want {
							return fmt.Errorf("%s: backing HWND shrank to %v, want %v", label, got, want)
						}
						img := captureBehind(hwnd)
						if img == nil {
							return fmt.Errorf("%s: no desktop pixels", label)
						}
						// Probe both edges that used to be cropped, just inside the
						// silhouette and away from the text and transport controls.
						spots := []image.Point{
							{X: px((n.winW+width)/2) - px(5), Y: px(height / 2)},
							{X: px(n.winW / 2), Y: px(height) - px(4)},
						}
						offset := image.Pt(px(n.screenX)-bounds.Min.X, px(n.screenY)-bounds.Min.Y)
						for _, at := range spots {
							at = at.Add(offset)
							r, g, b, a := img.At(at.X, at.Y).RGBA()
							if a == 0 || r>>8 < 10 || r>>8 > 65 || g>>8 > 70 || b>>8 > 80 {
								return fmt.Errorf("%s: missing panel at %v (RGBA %d,%d,%d,%d)", label, at, r>>8, g>>8, b>>8, a>>8)
							}
						}
						return nil
					}
					var cycle func(int)
					cycle = func(i int) {
						w, h := n.dock.slot.size()
						if err := sample(fmt.Sprintf("docked %d", i), w, h); err != nil {
							finish(err)
							return
						}
						if i == 5 {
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
							return
						}
						if i == 0 {
							point = mygo.Point{X: int(float32(s.box.Min.X+s.box.Dx()/2) / s.scale()), Y: int(float32(s.box.Min.Y+s.box.Dy()/2) / s.scale())}
							n.wakeAt = time.Now().Add(-islandDwell)
							n.poll()
						} else {
							n.openDock()
						}
						if i != 0 {
							if m := n.dock.move; m != nil {
								point = mygo.Point{X: int(m.toX + n.winW/2), Y: int(m.toY + 30)}
							} else {
								point = mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY + 30)}
							}
						}
						pause := 440 * time.Millisecond
						if i == 0 {
							pause = 860 * time.Millisecond
						}
						frame(pause, func() {
							if p, _, _ := islandGetParent.Call(hwnd); p != 0 || !n.open || n.dock.slot.parent != parent {
								finish(fmt.Errorf("opening docked capsule did not detach its panel: parent %x, open %v, slot %x", p, n.open, n.dock.slot.parent))
								return
							}
							z := n.islandZoom()
							if err := sample(fmt.Sprintf("expanded %d", i), islandOpenW*z, islandOpenH*z); err != nil {
								finish(err)
								return
							}
							if i == 0 && os.Getenv("RHINE_ISLAND_FRAMES") != "" {
								img, panel, err := nativeCinemaCapture(n, z)
								if err == nil {
									err = saveNativeCinemaFrame(img, panel, "native-cinema-taskbar-140")
								}
								if err != nil {
									finish(err)
									return
								}
							}

							point = mygo.Point{X: -10000, Y: -10000}
							// Skip the hover grace period but use the real close path.
							n.lastInside = time.Now().Add(-time.Second)
							n.poll()
							frame(440*time.Millisecond, func() {
								if p, _, _ := islandGetParent.Call(hwnd); p != parent || n.open {
									finish(fmt.Errorf("collapsed panel did not return to the taskbar"))
									return
								}
								cycle(i + 1)
							})
						})
					}
					// Open the in-place sheet from the actual child at maximum scale.
					n.beginIslandAdjust()
					frame(460*time.Millisecond, func() {
						if p, _, _ := islandGetParent.Call(hwnd); p != 0 || n.sheet != islandSettingsSheet {
							finish(fmt.Errorf("settings did not detach into the same HWND"))
							return
						}
						z := n.islandZoom()
						if err := sample("settings at 140%", islandSettingsW*z, islandSettingsH*z); err != nil {
							finish(err)
							return
						}
						var widths [3]float32
						// Leave the capsule compact for the following open/close cycles.
						for _, preset := range []int{2, 1, 0} {
							slot := n.dock.slot
							n.setIslandWidth(islandWidths[preset])
							px := func(dip float32) int { return int(math.Round(float64(dip * slot.scale()))) }
							h := min(px(islandDockH), bar.Dy()-2*px(3))
							wanted := islandTaskbarGap(bar, n.dock.layout.occupied, slot.box.Min.X+slot.box.Dx()/2,
								px([...]float32{240, 316, 396}[preset]), h, h, px(3))
							if n.dock.hidden || n.dock.slot.box != wanted || wanted.Empty() {
								finish(fmt.Errorf("%s width did not update the verified slot: %v, want %v", islandWidths[preset], n.dock.slot.box, wanted))
								return
							}
							widths[preset], _ = n.dock.slot.size()
						}
						t.Logf("widths in the actual gap (DIP): %v", widths)
						n.closeIslandOutputs()
						frame(460*time.Millisecond, func() {
							if p, _, _ := islandGetParent.Call(hwnd); p != parent {
								finish(fmt.Errorf("settings did not return to taskbar"))
								return
							}
							w, h := n.dock.slot.size()
							if err := sample("compact dock after changing width", w, h); err != nil {
								finish(err)
								return
							}
							cycle(0)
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
