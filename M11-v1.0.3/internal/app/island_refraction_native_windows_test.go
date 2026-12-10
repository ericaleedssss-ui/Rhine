package app

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The floating island must bend background stripes, not just tint them or
// brighten its rim. Capture exclusions must not persist after grabbing a frame.
func TestIslandNativeFloatingRefraction(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	result := make(chan error, 1)
	later := func(f func()) { time.AfterFunc(300*time.Millisecond, func() { mygo.RunOnMain(f) }) }
	mygo.RunOnMain(func() {
		a := newTestApp()
		a.settings = defaultSettings()
		a.mini.active = true
		a.settings.NotchGlassMode = "clear"
		a.settings.GlassClear, a.settings.GlassBend = 1, 0
		a.opaqueGlass = false
		d := mygo.Screen.PrimaryDisplay()
		x := d.WorkArea.X + (d.WorkArea.Width-islandWindowW)/2
		y := d.WorkArea.Y
		shift := 0
		bg := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, DisableShadow: true, X: x - 16, Y: y, Width: islandWindowW + 32, Height: 150, Content: ui.View(func(c *ui.Context) {
			offset := shift
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				for i := 0; i < int(r.H); i += 5 {
					col := ui.Hex("#dfebf8")
					if (i/5+offset)%2 == 0 {
						col = ui.Hex("#315e84")
					}
					p.Fill(ui.Rect{X: r.X, Y: r.Y + float32(i), W: r.W, H: 5}, col, 0)
				}
			})
		})})
		bg.SetAlwaysOnTop(true)
		bg.ShowInactive()
		later(func() {
			oldCursor := cursorPoint
			cursorPoint = func() mygo.Point { return mygo.Point{X: x - 40, Y: y + 100} }
			a.initNotch()
			n := a.notch
			finish := func(err error) {
				a.quitting = true
				cursorPoint = oldCursor
				n.win.Destroy()
				bg.Destroy()
				a.tray.Destroy()
				result <- err
			}
			if !n.edgeAlpha {
				finish(fmt.Errorf("flyout missing composition"))
				return
			}
			a.notch = n
			scale := float32(d.ScaleFactor)
			px := func(n float32) int { return int(n*scale + .5) }
			panel := func() image.Rectangle {
				w := n.islandWidth()
				left := n.screenX + (n.winW-w)/2
				return image.Rect(px(left), px(n.screenY), px(left+w), px(n.screenY+islandMiniH))
			}
			// Compare a strip near each straight horizontal edge, clear of controls,
			// where lens displacement is large but the normal specular rim has ended.
			differs := func(before, after *image.RGBA) (rows, peak int) {
				for y := px(4); y < px(16); y++ {
					delta := 0
					for x := px(55); x < px(85); x++ {
						aa, bb := before.RGBAAt(x, y), after.RGBAAt(x, y)
						x, y := int(aa.B), int(bb.B)
						delta += max(x-y, y-x)
					}
					delta /= px(85) - px(55)
					if delta > 30 {
						rows++
					}
					peak = max(peak, delta)
				}
				return
			}
			later(func() {
				if n.floatBackdrop.bmp == nil {
					finish(fmt.Errorf("floating capture unavailable; scale=%v HWND=%v", scale, n.win.NativeHandle()))
					return
				}
				var affinity uint32
				if ok, _, _ := islandGetCaptureAffinity.Call(n.win.NativeHandle(), uintptr(unsafe.Pointer(&affinity))); ok == 0 || affinity != 0 {
					finish(fmt.Errorf("capture affinity was not restored: %v", affinity))
					return
				}
				before := captureScreenRect(panel())
				if before == nil {
					finish(fmt.Errorf("missing 0%% desktop screenshot"))
					return
				}
				still, pixels := n.floatBackdrop.bmp, n.floatBackdrop.rgba
				later(func() {
					if n.floatBackdrop.bmp != still || n.floatBackdrop.rgba != pixels {
						finish(fmt.Errorf("static background replaced its texture or pixels"))
						return
					}
					a.settings.GlassBend = 1
					n.win.Invalidate()
					later(func() {
						after := captureScreenRect(panel())
						if after == nil {
							finish(fmt.Errorf("missing 100%% desktop screenshot"))
							return
						}
						if err := saveNativeCinemaFrame(before, before.Bounds(), "native-floating-bend-0"); err != nil {
							finish(err)
							return
						}
						if err := saveNativeCinemaFrame(after, after.Bounds(), "native-floating-bend-100"); err != nil {
							finish(err)
							return
						}
						rows, peak := differs(before, after)
						t.Logf("0%% → 100%% at %.2fx: %d visibly displaced stripe rows, mean row blue delta up to %d", scale, rows, peak)
						if rows < px(3) {
							finish(fmt.Errorf("floating background was not displaced by the shader"))
							return
						}
						shift = 1
						bg.Invalidate()
						var checkRefresh func(int)
						checkRefresh = func(attempts int) {
							if n.floatBackdrop.bmp == still && n.floatBackdrop.rgba != pixels {
								finish(nil)
							} else if attempts == 0 {
								finish(fmt.Errorf("changed backdrop did not refresh"))
							} else {
								later(func() { checkRefresh(attempts - 1) })
							}
						}
						later(func() { checkRefresh(3) })
					})
				})
			})
		})
	})
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("native refraction timed out")
	}
}
