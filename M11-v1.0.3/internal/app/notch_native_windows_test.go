package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestMain(m *testing.M) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		os.Exit(m.Run())
	}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		go func() { mygo.App.Exit(m.Run()) }()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}

// The composed capsule and expanded panel both blend their curved edge into the desktop.
func TestIslandNativeRoundedEdges(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	result := make(chan error, 1)
	mygo.RunOnMain(func() {
		a := newTestApp()
		var err error
		a.tray, err = mygo.NewTray(mygo.TrayOptions{ToolTip: "Rhine island QA"})
		if err != nil {
			result <- err
			return
		}
		a.settings.Notch, a.settings.NotchVirtual = true, true
		d := mygo.Screen.PrimaryDisplay()
		x, y := d.Bounds.X+(d.Bounds.Width-islandWindowW)/2, d.WorkArea.Y
		background := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Panel: true, DisableShadow: true, X: x - 16, Y: y, Width: islandWindowW + 32, Height: 260, Content: ui.View(func(c *ui.Context) { c.Root().Background(ui.RGB(242, 227, 171)) })})
		background.SetAlwaysOnTop(true)
		background.ShowInactive()
		pointer := cursorPoint
		point := mygo.Point{X: x + islandWindowW/2, Y: y + 100}
		cursorPoint = func() mygo.Point { return point }
		n := newNotch(a)
		a.notch = n
		finish := func(err error) {
			a.quitting = true
			a.stopDeskWatch()
			n.closeIslandOutputs()
			if a.deskFly.win != nil {
				a.deskFly.win.Destroy()
			}
			if a.deskWin != nil {
				a.deskWin.Destroy()
			}
			cursorPoint = pointer
			n.win.Destroy()
			background.Destroy()
			a.tray.Destroy()
			result <- err
		}
		if !n.edgeAlpha {
			finish(fmt.Errorf("Windows flyout is missing per-pixel composition"))
			return
		}
		sample := func(width, radius int) error {
			var rect trayRect
			procGetWindowRect.Call(n.win.NativeHandle(), uintptr(unsafe.Pointer(&rect)))
			scale := float64(rect.right-rect.left) / islandWindowW
			left := int(float64((islandWindowW-width)/2) * scale)
			img := captureBehind(n.win.NativeHandle())
			if img == nil {
				return fmt.Errorf("no desktop pixels")
			}
			if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
				file, err := os.Create(filepath.Join(dir, fmt.Sprintf("native-%d.png", width)))
				if err != nil {
					return err
				}
				err = png.Encode(file, img)
				file.Close()
				if err != nil {
					return err
				}
			}
			read := func(x, y int) int { r, _, _, _ := img.At(x, y).RGBA(); return int(r >> 8) }
			corner := read(left, 0)
			outer := read(left-5, 0)
			inner := read(left+int(float64(radius+4)*scale), 4)
			edge := int(float64(radius) * scale)
			blendedRows := 0
			for dy := 0; dy < edge; dy++ {
				for dx := -2; dx <= edge; dx++ {
					r := read(left+dx, dy)
					if r > inner+20 && r < outer-20 {
						blendedRows++
						break
					}
				}
			}
			t.Logf("width %d at %.2fx: corner %d, background %d, panel %d, blended edge rows %d/%d", width, scale, corner, outer, inner, blendedRows, edge)
			if outer < 230 || corner != outer || inner > 80 || blendedRows < edge*9/10 {
				return fmt.Errorf("width %d: desktop edge did not blend", width)
			}
			return nil
		}
		frame := func(delay time.Duration, fn func()) { time.AfterFunc(delay, func() { mygo.RunOnMain(fn) }) }
		startFlight := func() {
			a.win = background
			background.Hide()
			a.motion = motionFull
			a.pl.Cue([]netease.Track{{ID: 1, Name: "桌面歌词动画"}})
			button := ui.Rect{X: 472, Y: 88, W: 40, H: 40}
			origin := n.win.ContentBounds()
			n.toggleIslandDeskLyrics(button)
			f := &a.deskFly
			if f.win == nil {
				finish(fmt.Errorf("the island did not launch a flight with the main window hidden"))
				return
			}
			flying := f.win.ContentBounds()
			if dx, dy := float32(flying.X-origin.X)+f.from.X-button.X, float32(flying.Y-origin.Y)+f.from.Y-button.Y; dx < -2 || dx > 2 || dy < -2 || dy > 2 {
				finish(fmt.Errorf("the flight started %v, %v DIPs off the button", dx, dy))
				return
			}
			var checkReturn func(int)
			checkReturn = func(retries int) {
				if f.win != nil && retries > 0 {
					frame(50*time.Millisecond, func() { checkReturn(retries - 1) })
					return
				}
				if f.win != nil || a.deskWin == nil {
					finish(fmt.Errorf("the outward flight did not land"))
					return
				}
				n.beginIslandAdjust()
				a.settings.NotchScale = 1.25
				n.place()
				point = mygo.Point{X: x + islandWindowW/2, Y: y + 24}
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown})
				point = mygo.Point{X: d.WorkArea.X + d.WorkArea.Width - 2, Y: d.WorkArea.Y + d.WorkArea.Height - 2}
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp})
				pos := a.settings.NotchPosition
				if pos == nil || pos.X != 1 || pos.Y != 1 {
					finish(fmt.Errorf("drag did not snap to the bottom right: %+v", pos))
					return
				}
				n.endIslandAdjust()
				a.deskWin.Close()
				if f.win == nil || f.opening || a.settings.DeskLyrics || !n.open {
					finish(fmt.Errorf("native lyrics close did not start a return to the island"))
					return
				}
				flying := f.win.ContentBounds()
				island := n.win.ContentBounds()
				left := float32(island.X) + (islandWindowW+islandOpenW*1.25)/2 - 68*1.25
				top := float32(island.Y) + 88*1.25
				if dx, dy := float32(flying.X)+f.from.X-left, float32(flying.Y)+f.from.Y-top; dx < -2 || dx > 2 || dy < -2 || dy > 2 || f.from.W != 50 || f.from.H != 50 {
					finish(fmt.Errorf("the flight missed the moved and scaled button by %v, %v DIPs (bounds %v)", dx, dy, f.from))
					return
				}
				finish(nil)
			}
			checkReturn(60)
		}
		frame(650*time.Millisecond, func() {
			if err := sample(islandMiniW, islandMiniR); err != nil {
				finish(err)
				return
			}
			a.settings.NotchScale = 1.25
			n.place()
			n.win.Invalidate()
			frame(350*time.Millisecond, func() {
				if err := sample(475, 25); err != nil {
					finish(err)
					return
				}
				n.open = true
				n.lastInside = time.Now()
				n.win.Invalidate()
				frame(700*time.Millisecond, func() {
					if err := sample(525, 45); err != nil {
						finish(err)
						return
					}
					n.toggleIslandOutputs(ui.Rect{X: 410, Y: 26, W: 40, H: 40})
					if n.outputMenu == nil || !n.outputMenu.IsVisible() {
						finish(fmt.Errorf("output menu did not show"))
						return
					}
					n.outputMenu.Close()
					if n.outputMenu != nil {
						finish(fmt.Errorf("output menu did not dismiss"))
						return
					}
					a.settings.NotchScale = 1
					n.place()
					n.win.Invalidate()
					frame(350*time.Millisecond, func() {
						if err := sample(islandOpenW, islandOpenR); err != nil {
							finish(err)
							return
						}
						startFlight()
					})
				})
			})
		})
	})
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
