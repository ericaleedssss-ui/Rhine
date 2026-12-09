package app

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	islandGap                             = 10
	islandWindowW, islandWindowH          = 660, 388 // maximum scaled sheet plus animation headroom
	islandMiniW, islandMiniH, islandMiniR = 404, 44, 22
	islandDockH                           = 38
	islandOpenW, islandOpenH, islandOpenR = 440, 198, 30
	islandSettingsW, islandSettingsH      = 424, 268
	islandOutputW, islandOutputH          = 344, 212
	islandMorph                           = 360 * time.Millisecond
	islandDwell                           = 850 * time.Millisecond
	islandPadX, islandPadTop              = 20, 18
	islandHeaderH, islandControl          = 57, 38
	islandTransportInset                  = 6
	islandControlY                        = 139 // centered in the 44-DIP transport row at y=136
	islandLineChange                      = 320 * time.Millisecond
)

var islandAccent = ui.Hex("#ff5d35")

type islandState struct {
	track                                           int64
	angle                                           float32
	lastSpin                                        time.Time
	title, artist, fullTitle, fullArtist, dockTitle islandText
	glow                                            *ui.Bitmap
	glowTint                                        ui.Color
	lyrics                                          islandLyrics
}

func (n *notch) islandRadius(h float32) float32 {
	switch {
	case n.compactDock().parent != 0:
		return h / 2
	case n.sheet == islandSettingsSheet:
		return 28
	case n.sheet == islandOutputSheet:
		return 26
	case n.open:
		return islandOpenR
	default:
		return islandMiniR
	}
}

func (n *notch) islandView(c *ui.Context) {
	a := n.a
	z := n.islandZoom()
	c.SetZoom(z)
	ink := n.islandInk()
	c.Root().Font(a.fontFamily()).TextColor(ink.text).Background(ui.Transparent)
	if n.sheet != islandNoSheet {
		c.OnShortcut(0, ui.KeyEscape, n.closeIslandOutputs)
	}
	stage := ui.Box(c).Fill()
	morph := ui.Animation{Duration: islandMorph, Ease: ui.CubicBezier(.22, .94, .36, 1)}
	dock := n.compactDock()
	moving := n.dragStart != nil && n.dragStart.moved && n.dragStart.button == 1 || n.dock.landing
	if moving {
		morph.Duration = 140 * time.Millisecond
	}
	tw, th := n.target()
	w := stage.AnimateTo("width", tw, morph)
	h := stage.AnimateTo("height", th, morph)
	radius := stage.AnimateTo("radius", n.islandRadius(th), morph)
	waking := !n.wakeAt.IsZero() && n.sheet == islandNoSheet && !n.open
	wake := stage.AnimateTo("wake", b2f(waking), ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})

	// A docked child must stay within its safe slot, including while charging.
	grow := 1 + .032*wake
	if n.dock.parent != 0 || moving {
		grow = 1
	}
	if n.dock.parent != 0 && dock.parent != 0 {
		w, h, radius = tw, th, th/2
	}
	if w < 1 || h < 1 {
		n.clipEdge(0, 0, radius)
		return
	}
	n.clipEdge(w*grow*z, h*grow*z, radius*grow*z)
	tr := a.pl.Current()
	var cover *ui.Bitmap
	tint := ui.RGB(70, 130, 150)
	if tr != nil {
		art := a.art.get(netease.Sized(tr.Album.PicURL, 200), false)
		cover = bitmap(art)
		if cover != nil {
			tint = art.tint
		}
		if n.island.track != tr.ID {
			n.island = islandState{track: tr.ID}
		}
	}
	active := "mini"
	switch {
	case n.sheet == islandSettingsSheet:
		active = "settings"
	case n.sheet == islandOutputSheet:
		active = "outputs"
	case dock.parent != 0:
		active = "dock"
	case n.open:
		active = "full"
	}
	if tw == 0 {
		active = ""
	}
	fromBottom := n.dockFromBottom(n.dock.slot)
	clear, bend := n.islandOptics()
	stage.Children(func() {
		panel := ui.Box(c).Absolute().Top(0).Left((n.winW/z-w)/2).Size(w, h).Radius(radius).
			TransformOrigin(.5, 0).Scale(grow, grow).Draw(func(p *ui.Painter, r ui.Rect) {
			n.paintIslandGlass(p, r, radius, ink, clear, bend, tint, wake, waking)
		})
		panel.HandleInput(n.islandDragInput)
		panel.Children(func() {
			ui.Box(c).Fill().Radius(radius).Clip().Children(func() {
				// Fade the departing layer before letting the next one resolve.
				layer := func(key string, lw, lh, scale float32, view func(*ui.Context)) {
					k := c.Key(key)
					x := ui.Box(k).Absolute().Top(0).Left((w-lw)/2).Size(lw, lh)
					timing := ui.Animation{Duration: 115 * time.Millisecond, Ease: ui.EaseOut}
					current := active == key
					if moving {
						timing.Duration = morph.Duration
					} else if current {
						timing.Duration, timing.Delay = 200*time.Millisecond, 160*time.Millisecond
					}
					alpha := x.AnimateTo("alpha", b2f(current), timing)
					if alpha < .002 {
						x.PassThrough().Opacity(0)
						return
					}
					anchor := float32(0)
					if fromBottom && key != "mini" && key != "dock" {
						anchor = 1
						x.Top(h - lh)
					}
					if key == "dock" && scale != 1 {
						x.Top((h - lh*scale) / 2)
					}
					zoom := scale * (.962 + .038*alpha)
					if !current {
						x.Disabled(true)
					}
					x.Opacity(alpha)
					if !moving && key != "dock" && key != "mini" {
						x.Blur(8 * (1 - alpha))
					}
					x.TransformOrigin(.5, anchor).Scale(zoom, zoom).
						Children(func() { view(k) })
				}
				layer("mini", n.islandWidth(), islandMiniH, 1, func(c *ui.Context) { n.islandMini(c, tr, cover) })
				dockW, dockH := n.dockVisualSize()
				layer("dock", dockW, dockH, 1/z, func(c *ui.Context) { n.islandDockCapsule(c, tr, cover, dockW, dockH) })
				layer("full", islandOpenW, islandOpenH, 1, func(c *ui.Context) { n.islandFull(c, tr, cover) })
				layer("settings", islandSettingsW, islandSettingsH, 1, n.islandAdjustView)
				layer("outputs", islandOutputW, islandOutputH, 1, n.islandOutputView)
			})
		})
	})
	a.syncWindows()
}

// Snap the antialiased path to device pixels; the HWND region is only a
// rectangular input boundary and must not cut through the rounded alpha edge.
func islandGlassPath(p *ui.Painter, box ui.Rect, radius float32) ui.Path {
	scale := p.Scale()
	snap := func(x float32) float32 { return float32(math.Round(float64(x*scale))) / scale }
	left, top, right, bottom := snap(box.X), snap(box.Y), snap(box.X+box.W), snap(box.Y+box.H)
	r := min(radius, (right-left)/2, (bottom-top)/2)
	d := r * .55228475
	var path ui.Path
	path.MoveTo(left+r, top).LineTo(right-r, top).
		CubeTo(right-r+d, top, right, top+r-d, right, top+r).
		LineTo(right, bottom-r).CubeTo(right, bottom-r+d, right-r+d, bottom, right-r, bottom).
		LineTo(left+r, bottom).CubeTo(left+r-d, bottom, left, bottom-r+d, left, bottom-r).
		LineTo(left, top+r).CubeTo(left, top+r-d, left+r-d, top, left+r, top).Close()
	return path
}

// glowFor caches a low-resolution pair of soft, cover-tinted lights.
func (s *islandState) glowFor(tint ui.Color) *ui.Bitmap {
	if s.glow != nil && s.glowTint == tint {
		return s.glow
	}
	const width, height = 96, 48
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			u, v := float64(x)/float64(width-1), float64(y)/float64(height-1)
			bottom := .60 * max(0, 1-math.Hypot((u-.12)/.68, (v-1.15)/.59))
			top := .16 * max(0, 1-math.Hypot((u-1)/.49, v/.49))
			img.SetNRGBA(x, y, color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: uint8(255 * (1 - (1-bottom)*(1-top)))})
		}
	}
	s.glow, s.glowTint = ui.NewBitmap(img), tint
	return s.glow
}

func (n *notch) islandCover(c *ui.Context, size float32, cover *ui.Bitmap) {
	el := ui.Box(c).Size(size, size)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		radius := size / 2
		p.Fill(r, ui.Hex("#333338"), radius)
		if cover != nil {
			state := &n.island
			now := p.Now()
			moving := n.a.pl.Playing() && n.a.pl.Ready()
			if moving {
				// Keep the current angle across pauses and when the panel is hidden.
				if elapsed := now.Sub(state.lastSpin); elapsed > 0 && elapsed < 150*time.Millisecond {
					state.angle = float32(math.Mod(float64(state.angle)+elapsed.Seconds()*15, 360))
				}
				p.After(time.Second / 30)
			}
			state.lastSpin = now
			p.Clip(r, radius, func() {
				p.Transform(ui.Rotation(state.angle), r.X+radius, r.Y+radius, func() { p.Image(cover, r, ui.Cover) })
			})
		}
		p.Stroke(r, white.Alpha(.12), radius, 1)
	})
}

var islandWidths = [...]string{"紧凑", "标准", "宽阔"}

func (n *notch) islandWidthPreset() int {
	for i, label := range islandWidths {
		if n.a.settings.NotchWidth == label {
			return i
		}
	}
	return 1
}

func (n *notch) islandWidth() float32 {
	width := [...]float32{356, islandMiniW, 456}[n.islandWidthPreset()]
	if n.edgeWidth > 0 {
		width = min(width, n.edgeWidth/n.islandZoom())
	}
	return width
}

func (n *notch) islandMini(c *ui.Context, tr *netease.Track, cover *ui.Bitmap) {
	ink, state := n.islandInk(), &n.island
	title, artist := "Rhine", "未在播放"
	if tr != nil {
		title, artist = tr.Name, tr.ArtistNames()
	}
	button := ui.ButtonBase(c.Key("island-mini")).Fill().FocusRing(false).Label("展开迷你播放器").Disabled(n.open || n.sheet != islandNoSheet || n.compactDock().parent != 0)
	button.Children(func() {
		ui.Row(c).Fill().Padding(0, 14, 0, 6).Gap(10).AlignItems(ui.Center).Children(func() {
			n.islandCover(c, 32, cover)
			ui.Column(c).Width(min(86, n.islandWidth()*.25)).Children(func() {
				n.islandLabel(c, &state.title, title, 12, 600, 14, ink.text, true, false)
				n.islandLabel(c, &state.artist, artist, 10.5, 400, 13, ink.text.Alpha(.64), true, false)
			})
			ui.Box(c).Size(1, 18).Background(ink.text.Alpha(.20))
			n.islandLyricView(c.Key("mini-lyric"), tr, false)
			n.islandStavePulse(c, ink, 28, 20)
		})
	})
	if button.Clicked() {
		n.open, n.wakeAt, n.lastInside = true, time.Time{}, c.Now()
		if n.win != nil {
			n.place()
			n.win.Invalidate()
		}
	}
}

func (n *notch) islandFull(c *ui.Context, tr *netease.Track, cover *ui.Bitmap) {
	a, state, ink := n.a, &n.island, n.islandInk()
	pl := a.pl
	enabled := n.open && n.sheet == islandNoSheet
	title, artist := "Rhine", "未在播放"
	if tr != nil {
		title, artist = tr.Name, tr.ArtistNames()
	}
	if pl.Loading() {
		artist = "正在缓冲…"
	}
	ui.Column(c).Fill().Padding(islandPadTop, islandPadX, 16, islandPadX).Children(func() {
		ui.Row(c).Height(islandHeaderH).Gap(12).AlignItems(ui.Center).Children(func() {
			coverButton := ui.ButtonBase(c.Key("island-cover")).Size(54, 54).Radius(27).FocusRing(false).Label("打开正在播放").Disabled(!enabled || tr == nil)
			coverButton.Children(func() { n.islandCover(c, 54, cover) })
			if coverButton.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.redraw()
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				n.islandLabel(c, &state.fullTitle, title, 16, 650, 20, ink.text, true, true)
				n.islandLabel(c, &state.fullArtist, artist, 12, 400, 16, ink.text.Alpha(.67), true, false)
				if tr != nil {
					n.islandLyricView(c.Key("hint"), tr, true)
				}
			})
			output := n.islandButton(c.Key("island-output"), "输出设备", true, enabled)
			output.Children(func() { ui.Icon(c, iconVolume).Size(20, 20).Translate(1.4, 0) })
			if output.Clicked() {
				n.toggleIslandOutputs()
			}
		})
		ui.Row(c).Margin(17, 0, 0, 0).Height(34).Gap(9).AlignItems(ui.Center).Children(func() {
			n.islandTime(c, ink, false)
			n.islandProgress(c.Key("island-scrub"), ink, enabled).Grow(1)
			n.islandTime(c, ink, true)
		})
		ui.Row(c).Margin(10, islandTransportInset, 0, islandTransportInset).Height(44).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			icon, color, label := iconHeart, ink.text, "喜欢"
			if tr != nil && a.isLiked(tr) {
				icon, color, label = iconHeartFill, islandAccent, "取消喜欢"
			}
			like := n.islandButton(c.Key("island-like"), label, false, enabled && tr != nil && !heartless(tr))
			like.Children(func() { ui.Icon(c, icon).Size(20, 20).TextColor(color) })
			if like.Clicked() && tr != nil {
				a.toggleLike(tr)
			}
			prev := n.islandButton(c.Key("island-prev"), "上一首", false, enabled && !strings.HasPrefix(pl.Radio(), "fm:"))
			prev.Children(func() { ui.Icon(c, iconPrev).Size(22, 22) })
			if prev.Clicked() {
				pl.Prev()
			}
			playLabel := "播放"
			if pl.Playing() {
				playLabel = "暂停"
			}
			play := ui.ButtonBase(c.Key("island-play")).Size(44, 44).Radius(22).Center().FocusRing(false).Label(playLabel).Disabled(!enabled).Background(islandAccent)
			play.Draw(func(p *ui.Painter, r ui.Rect) { n.paintIslandPlay(p, r, pl.Playing()) })
			if play.Clicked() {
				pl.TogglePlay()
			}
			next := n.islandButton(c.Key("island-next"), "下一首", false, enabled)
			next.Children(func() { ui.Icon(c, iconNext).Size(22, 22) })
			if next.Clicked() {
				pl.Next()
			}
			lyric := n.islandButton(c.Key("island-lyrics"), "桌面歌词", false, enabled)
			lyric.Children(func() { ui.Text(c, "词").FontSize(16).FontWeight(600).Opacity(1 - .35*b2f(!a.settings.DeskLyrics)) })
			if lyric.Clicked() {
				n.toggleIslandDeskLyrics(lyric.Bounds())
			}
		})
	})
}

func (n *notch) toggleIslandDeskLyrics(origin ui.Rect) {
	if n.win != nil {
		bounds := n.win.ContentBounds()
		origin = n.islandScreenRect(origin, float32(bounds.X), float32(bounds.Y))
	}
	n.a.toggleDeskLyricsFrom(origin, true)
}

func (n *notch) islandButton(c *ui.Context, label string, filled, enabled bool) ui.Element {
	button := ui.ButtonBase(c).Size(islandControl, islandControl).Radius(islandControl / 2).Center().FocusRing(false).Label(label).Disabled(!enabled)
	if button.Hovered() || filled {
		button.Background(n.islandInk().text.Alpha(.10))
	}
	return button
}

func islandClock(pos time.Duration) string {
	text := clock(pos)
	if len(text) == 4 {
		return "0" + text
	}
	return text
}

type islandText struct {
	value, family string
	layout        *ui.TextLayout
	since         time.Time
	hovered       bool
}

func (n *notch) islandLabel(c *ui.Context, state *islandText, value string, size float32, weight int, height float32, color ui.Color, fade, marquee bool) {
	if state.value != value {
		*state = islandText{value: value}
	}
	label := ui.Box(c).Height(height).Clip()
	if fade {
		label.Effect(islandEdgeFade{right: true})
	}
	hovered := marquee && n.open && n.a.motionLevel(c) == motionFull && label.Hovered()
	if hovered && !state.hovered && state.since.IsZero() {
		state.since = c.Now()
	}
	if !hovered && !state.since.IsZero() && c.Now().Sub(state.since) < islandMarqueeDelay {
		state.since = time.Time{}
	}
	state.hovered = hovered
	label.Draw(func(p *ui.Painter, r ui.Rect) {
		if state.value == "" || r.W <= 0 {
			return
		}
		family := n.a.fontFamily()
		if state.layout == nil || state.family != family {
			state.layout = ui.ShapeText(strings.Join(strings.Fields(value), " "), ui.Font{Family: family, Size: size, Weight: weight}, 0)
			state.family = family
		}
		width, height := state.layout.Size()
		overflow := width - r.W
		shift := float32(0)
		if overflow > .5 && !state.since.IsZero() {
			var next time.Duration
			shift, next = islandMarquee(p.Now().Sub(state.since), overflow)
			if next > 0 {
				p.After(next)
			} else {
				state.since = time.Time{}
			}
		}
		p.Clip(r, 0, func() {
			p.TextLayout(state.layout, r.X-shift, r.Y+(r.H-height)/2, color)

		})
	})
}

const islandMarqueeDelay = 850 * time.Millisecond

// Hover previews the full name once, with a pause to read its last words.
func islandMarquee(elapsed time.Duration, overflow float32) (float32, time.Duration) {
	if elapsed < islandMarqueeDelay {
		return 0, islandMarqueeDelay - elapsed
	}
	travel := max(1200*time.Millisecond, time.Duration(float64(overflow)/24*float64(time.Second)))
	const hold = 1300 * time.Millisecond
	const frame = time.Second / 30
	t := elapsed - islandMarqueeDelay
	switch {
	case t < travel:
		return overflow * ui.EaseInOut(float32(t)/float32(travel)), min(frame, travel-t)
	case t < travel+hold:
		return overflow, travel + hold - t
	case t < 2*travel+hold:
		return overflow * (1 - ui.EaseInOut(float32(t-travel-hold)/float32(travel))), min(frame, 2*travel+hold-t)
	default:
		return 0, 0
	}
}

func (n *notch) islandDockCapsule(c *ui.Context, tr *netease.Track, cover *ui.Bitmap, w, h float32) {
	ink := n.islandInk()
	button := ui.ButtonBase(c.Key("island-docked")).Fill().Center().FocusRing(false).Label("展开任务栏灵动岛").Disabled(n.open || n.sheet != islandNoSheet || n.dock.parent == 0)
	button.Children(func() {
		inset := min(5, h/4)
		size := max(1, h-2*inset)
		if w < 100 {
			n.islandCover(c, size, cover)
			return
		}
		ui.Row(c).Fill().Padding(0, 12, 0, inset).Gap(9).AlignItems(ui.Center).Children(func() {
			n.islandCover(c, size, cover)
			ui.Column(c).Grow(1).MinWidth(0).Justify(ui.Center).Children(func() {
				n.islandLyricView(c.Key("dock-lyric"), tr, true)
				title := "Rhine"
				if tr != nil {
					title = tr.Name
					if artist := tr.ArtistNames(); artist != "" {
						title += " · " + artist
					}
				}
				n.islandLabel(c, &n.island.dockTitle, title, 10.5, 400, 13, ink.text.Alpha(.67), true, false)
			})
			n.islandStavePulse(c, ink, 24, 17)
		})
	})
	if button.Clicked() {
		n.openDock()
	}
}
