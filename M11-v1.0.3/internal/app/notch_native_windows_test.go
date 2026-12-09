package app

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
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
	testIslandNativeFlyout(t, false)
}

// The lyrics flight starts at the transport button and returns after repositioning and scaling.
func TestIslandNativeLyricsFlight(t *testing.T) {
	testIslandNativeFlyout(t, true)
}

func testIslandNativeFlyout(t *testing.T, flightOnly bool) {
	t.Helper()
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	var art *artwork
	if !flightOnly && os.Getenv("RHINE_ISLAND_FRAMES") != "" {
		art, _ = loadCinemaQA(t)
	}
	result := make(chan error, 1)
	mygo.RunOnMain(func() {
		a := newTestApp()
		a.settings.Notch, a.settings.NotchVirtual = true, true
		a.opaqueGlass = true // isolate silhouette coverage from glass tint
		a.pl.Cue([]netease.Track{{ID: 1, Name: "Rhine Island", Artists: []netease.Artist{{Name: "Native QA"}}}})
		d := mygo.Screen.PrimaryDisplay()
		x, y := d.Bounds.X+(d.Bounds.Width-islandWindowW)/2, d.WorkArea.Y
		backdrop := "light"
		background := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Panel: true, DisableShadow: true, X: x - 16, Y: y, Width: islandWindowW + 32, Height: 260, Content: ui.View(func(c *ui.Context) {
			c.Root().Background(ui.RGB(242, 227, 171))
			if backdrop == "dark" {
				c.Root().Background(ui.RGB(80, 87, 100))
			}
			if backdrop == "pattern" {
				ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
					for i := 0; i < int(r.H); i += 7 {
						colors := []ui.Color{ui.RGB(80, 87, 100), ui.RGB(242, 227, 171), ui.RGB(144, 180, 220)}
						p.Fill(ui.Rect{X: r.X, Y: r.Y + float32(i), W: r.W, H: 7}, colors[(i/7)%3], 0)
					}
				})
			}
		})})
		background.SetAlwaysOnTop(true)
		background.ShowInactive()
		pointer := cursorPoint
		point := mygo.Point{X: x + islandWindowW/2, Y: y + 100}
		cursorPoint = func() mygo.Point { return point }
		a.initNotch()
		n := a.notch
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
		if a.tray == nil || !n.edgeAlpha {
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
				file, err := os.Create(filepath.Join(dir, fmt.Sprintf("native-%s-%d.png", backdrop, width)))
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
				outside := read(left-5, dy)
				threshold := max(3, (outside-inner)/12)
				for dx := -2; dx <= edge; dx++ {
					r := read(left+dx, dy)
					if r > inner+threshold && r < outside-threshold {
						blendedRows++
						break
					}
				}
			}
			t.Logf("width %d at %.2fx: corner %d, background %d, panel %d, blended edge rows %d/%d", width, scale, corner, outer, inner, blendedRows, edge)
			if outer < 60 || corner != outer || inner > 80 || blendedRows < edge*9/10 {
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
			button := islandTransportButton(cinemaLyricButton)
			button.X += (islandWindowW - islandOpenW) / 2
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
				a.settings.NotchScale = 1.25
				n.place()
				point = mygo.Point{X: x + islandWindowW/2, Y: y + 24}
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Mods: ui.Shift})
				point = mygo.Point{X: d.WorkArea.X + d.WorkArea.Width - 2, Y: d.WorkArea.Y + d.WorkArea.Height - 2}
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1, Mods: ui.Shift})
				pos := a.settings.NotchPosition
				if pos == nil || pos.X != 1 || pos.Y != 1 {
					finish(fmt.Errorf("drag did not snap to the bottom right: %+v", pos))
					return
				}
				a.deskWin.Close()
				if f.win == nil || f.opening || a.settings.DeskLyrics || !n.open {
					finish(fmt.Errorf("native lyrics close did not start a return to the island"))
					return
				}
				flying := f.win.ContentBounds()
				left := n.screenX + islandWindowW/2 + (button.X-islandWindowW/2)*1.25
				top := n.screenY + float32(islandControlY)*1.25
				if dx, dy := float32(flying.X)+f.from.X-left, float32(flying.Y)+f.from.Y-top; dx < -2 || dx > 2 || dy < -2 || dy > 2 || f.from.W != islandControl*1.25 || f.from.H != islandControl*1.25 {
					finish(fmt.Errorf("the flight missed the moved and scaled button by %v, %v DIPs (bounds %v)", dx, dy, f.from))
					return
				}
				finish(nil)
			}
			checkReturn(60)
		}
		if flightOnly {
			n.open = true
			n.lastInside = time.Now()
			n.place()
			n.win.Invalidate()
			frame(islandMorph+100*time.Millisecond, startFlight)
			return
		}
		showCinema := func() {
			if art == nil {
				startFlight()
				return
			}
			// Enable the real app.post handoff for asynchronous panorama assembly.
			a.win = background
			seedCinemaQA(a, art)
			z := n.islandZoom()
			show := func(light bool) error {
				name := "dark"
				if light {
					name = "light"
				}
				if cached := n.island.cinema; cached.bitmap == nil || cached.ready != (islandCinemaKey{trackID: 9, cover: art.bmp, dark: !light}) {
					return fmt.Errorf("%s panorama was not built from the current cover", name)
				}
				img, panel, err := nativeCinemaCapture(n, z)
				if err != nil {
					return err
				}
				outside := img.At(panel.Min.X-4, panel.Min.Y+2)
				for _, x := range []int{panel.Min.X + 2, panel.Max.X - 3} {
					if img.At(x, panel.Min.Y+2) != outside {
						return fmt.Errorf("%s panorama clipped a corner", name)
					}
				}
				return saveNativeCinemaFrame(img, panel, "native-cinema-"+name)
			}
			playback := func() {
				// Also sample the lyric painter's actual frame clock on this HWND,
				// without requesting any frames from the sampling code.
				last := n.island.cinemaLyrics.clock.at
				frame(280*time.Millisecond, func() {
					if last.IsZero() || !n.island.cinemaLyrics.clock.at.Equal(last) {
						finish(fmt.Errorf("settled Cinema repainted while idle"))
						return
					}
					out := audio.NewPlayer(&silence{}).SetVolume(0)
					out.Seek(25 * time.Second)
					out.Play()
					a.pl.Attach(out)
					n.win.Invalidate()
					started := time.Now()
					count := 0
					var sampledAt time.Time
					var largestGap time.Duration
					var samplePlayback func()
					samplePlayback = func() {
						at := n.island.cinemaLyrics.clock.at
						if at.After(sampledAt) && at.After(started) {
							if !sampledAt.IsZero() {
								largestGap = max(largestGap, at.Sub(sampledAt))
							}
							count++
							sampledAt = at
						}
						elapsed := time.Since(started)
						if elapsed < 850*time.Millisecond {
							frame(6*time.Millisecond, samplePlayback)
							return
						}
						a.pl.TogglePlay()
						out.Close()
						n.win.Invalidate()
						t.Logf("Cinema HWND lyric painter: %d distinct sampled frames in %s (largest observed gap %s)", count, elapsed.Round(time.Millisecond), largestGap.Round(time.Millisecond))
						if count < 20 {
							finish(fmt.Errorf("playing Cinema did not keep drawing"))
							return
						}
						frame(100*time.Millisecond, func() {
							paused := n.island.cinemaLyrics.clock.at
							frame(280*time.Millisecond, func() {
								if !n.island.cinemaLyrics.clock.at.Equal(paused) {
									finish(fmt.Errorf("settled Cinema kept drawing after pause"))
									return
								}
								t.Log("Cinema HWND: no lyric repaint over 280 ms while idle or paused")
								startFlight()
							})
						})
					}
					frame(6*time.Millisecond, samplePlayback)
				})
			}
			n.win.Invalidate()
			frame(490*time.Millisecond, func() {
				if err := show(false); err != nil {
					finish(err)
					return
				}
				a.settings.NotchLightGlass = true
				n.win.Invalidate()
				frame(490*time.Millisecond, func() {
					if err := show(true); err != nil {
						finish(err)
						return
					}
					playback()
				})
			})
		}

		continueQA := func() {
			point = mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY + 20)}
			n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Time: time.Now()})
			n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1, Time: time.Now()})
			if n.sheet != islandSettingsSheet || n.open {
				finish(fmt.Errorf("compact context menu failed"))
				return
			}
			n.closeIslandOutputs()
			if n.sheet != islandNoSheet {
				finish(fmt.Errorf("settings menu did not close"))
				return
			}
			point = mygo.Point{X: x + islandWindowW/2, Y: y + 100}
			a.settings.NotchScale = 1.25
			n.place()
			n.win.Invalidate()
			frame(350*time.Millisecond, func() {
				if err := sample(505, 28); err != nil {
					finish(err)
					return
				}
				n.open = true
				n.lastInside = time.Now()
				n.win.Invalidate()
				frame(700*time.Millisecond, func() {
					if err := sample(islandOpenW*5/4, islandOpenR*5/4); err != nil {
						finish(err)
						return
					}
					n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Time: time.Now()})
					n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1, Time: time.Now()})
					if n.sheet != islandSettingsSheet || !n.open {
						finish(fmt.Errorf("expanded context menu failed"))
						return
					}
					n.toggleIslandOutputs()
					if n.sheet != islandOutputSheet || !n.win.IsVisible() {
						finish(fmt.Errorf("output menu did not show"))
						return
					}
					n.closeIslandOutputs()
					if n.sheet != islandNoSheet {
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
						showCinema()
					})
				})
			})
		}
		// Change only the backdrop to measure actual center transmission. This
		// catches an opaque paint fallback even if DComp still blends the arc.
		var checkGlass func(int)
		var levels [3][2]int
		checkGlass = func(i int) {
			if i == 6 {
				for j, name := range []string{"dark glass", "light glass", "opaque"} {
					delta := levels[j][0] - levels[j][1]
					t.Logf("%s center red over light/dark backdrop: %v (delta %d)", name, levels[j], delta)
					if j < 2 && delta < 50 || j == 2 && (delta < -2 || delta > 2) {
						finish(fmt.Errorf("unexpected backdrop transmission in %s: %v", name, levels[j]))
						return
					}
				}
				a.opaqueGlass = true
				a.settings.NotchLightGlass = false
				backdrop = "light"
				background.Invalidate()
				continueQA()
				return
			}
			a.settings.GlassClear = .6
			a.settings.NotchLightGlass = i/2 == 1
			a.opaqueGlass = i/2 == 2
			backdrop = [...]string{"light", "dark"}[i%2]
			background.Invalidate()
			n.win.Invalidate()
			frame(160*time.Millisecond, func() {
				img := captureBehind(n.win.NativeHandle())
				if img == nil {
					finish(fmt.Errorf("no native glass pixels"))
					return
				}
				width := img.Bounds().Dx()
				scale := float64(width) / islandWindowW
				r, _, _, _ := img.At(width/2, int(7*scale)).RGBA()
				levels[i/2][i%2] = int(r >> 8)
				if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" && i < 4 {
					// Crop to the synthetic backdrop and the capsule under test.
					left := (width - int((islandMiniW+24)*scale)) / 2
					crop := image.NewRGBA(image.Rect(0, 0, width-2*left, int((islandMiniH+10)*scale)))
					draw.Draw(crop, crop.Bounds(), img, image.Pt(left, 0), draw.Src)
					file, err := os.Create(filepath.Join(dir, fmt.Sprintf("glass-%d-%s.png", i/2, backdrop)))
					if err == nil {
						err = png.Encode(file, crop)
						file.Close()
					}
					if err != nil {
						finish(err)
						return
					}
				}
				checkGlass(i + 1)
			})
		}

		frame(650*time.Millisecond, func() {
			if err := sample(islandMiniW, islandMiniR); err != nil {
				finish(err)
				return
			}
			backdrop = "dark"
			background.Invalidate()
			frame(200*time.Millisecond, func() {
				if err := sample(islandMiniW, islandMiniR); err != nil {
					finish(err)
					return
				}
				backdrop = "pattern"
				background.Invalidate()
				frame(200*time.Millisecond, func() {
					if err := sample(islandMiniW, islandMiniR); err != nil {
						finish(err)
						return
					}
					checkGlass(0)
				})
			})
		})
	})
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

// The actual player volume popover is a scene overlay, not a second HWND.
func TestVolumeNativeContour(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	result := make(chan error, 1)
	mygo.RunOnMain(func() {
		a := newTestApp()
		a.settings = defaultSettings()
		a.volume, a.volumeOpen, a.motion = .63, true, motionFull
		d := mygo.Screen.PrimaryDisplay()
		w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Frameless: true, Panel: true, DisableShadow: true,
			X: d.WorkArea.X + 100, Y: d.WorkArea.Y + 100, Width: 260, Height: 320, Content: ui.View(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				c.Root().Background(ui.RGB(242, 227, 171))
				ui.Row(c).Absolute().Top(260).Left(112).Children(func() { a.volumeButton(c, a.pal.text) })
			})})
		w.SetAlwaysOnTop(true)
		w.ShowInactive()
		time.AfterFunc(700*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				defer w.Destroy()
				img := captureBehind(w.NativeHandle())
				if img == nil || !a.volumeOpen {
					result <- fmt.Errorf("no visible volume popover")
					return
				}
				if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
					f, err := os.Create(filepath.Join(dir, "volume-native.png"))
					if err != nil {
						result <- err
						return
					}
					err = png.Encode(f, img)
					f.Close()
					if err != nil {
						result <- err
						return
					}
				}
				result <- nil
			})
		})
	})
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

// Coordinates here deliberately distinguish the monitor-clamped HWND from
// the logical origin of the island inside it.
func nativeCinemaCapture(n *notch, z float32) (image.Image, image.Rectangle, error) {
	hwnd := n.win.NativeHandle()
	bounds := islandBarRect(hwnd)
	img := captureBehind(hwnd)
	if img == nil {
		return nil, image.Rectangle{}, fmt.Errorf("no native Cinema pixels")
	}
	scale := max(1, float32(n.islandDisplay.ScaleFactor))
	px := func(x float32) int { return int(math.Round(float64(x * scale))) }
	x, y := n.screenX+(n.winW-islandOpenW*z)/2, n.screenY
	panel := image.Rect(px(x), px(y), px(x+islandOpenW*z), px(y+islandOpenH*z)).Sub(bounds.Min)
	if !panel.In(img.Bounds()) {
		return nil, panel, fmt.Errorf("Cinema panel %v is clipped by native image %v", panel, img.Bounds())
	}
	return img, panel, nil
}

func saveNativeCinemaFrame(img image.Image, panel image.Rectangle, name string) error {
	crop := panel.Inset(-8).Intersect(img.Bounds())
	shot := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Draw(shot, shot.Bounds(), img, crop.Min, draw.Src)
	file, err := os.Create(filepath.Join(os.Getenv("RHINE_ISLAND_FRAMES"), name+".png"))
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, shot)
}
