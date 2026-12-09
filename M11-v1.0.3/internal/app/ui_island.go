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
	islandWindowW                         = 660
	islandMiniW, islandMiniH, islandMiniR = 380, 40, 20
	islandOpenW, islandOpenH, islandOpenR = 420, 176, 36
	islandMorph                           = 560 * time.Millisecond
	islandPadX, islandPadTop              = 22, 18
	islandHeaderH, islandTransportGap     = 56, 14
	islandTransportInset, islandControl   = 6, 40
	islandLineChange                      = 320 * time.Millisecond
)

var islandEase = ui.CubicBezier(.34, 1.36, .5, 1)

type islandState struct {
	track                                int64
	angle                                float32
	lastSpin                             time.Time
	title, artist, fullTitle, fullArtist islandText
	glow                                 *ui.Bitmap
	glowTint                             ui.Color
	lyrics                               islandLyrics
}

func (n *notch) islandView(c *ui.Context) {
	a := n.a
	z := n.islandZoom()
	c.SetZoom(z)
	base := ui.Hex(notchEdgeBackground)
	c.Root().Font(a.fontFamily()).TextColor(white)
	if n.edgeAlpha {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(base)
	}
	stage := ui.Box(c).Fill()
	morph := ui.Animation{Duration: islandMorph, Ease: islandEase}
	dock := n.compactDock()
	if dock.parent != 0 || n.dock.slot.parent != 0 {
		morph = ui.Animation{Duration: islandDockDuration, Ease: ui.EaseOut}
	}
	tw, th := n.target()
	w := stage.AnimateTo("width", tw, morph)
	h := stage.AnimateTo("height", th, morph)
	targetRadius := islandMiniR + (islandOpenR-islandMiniR)*b2f(n.open)
	if dock.parent != 0 {
		targetRadius = th / 2
	}
	radius := stage.AnimateTo("radius", targetRadius, morph)
	fade := func(key string, visible bool) float32 {
		timing := ui.Animation{Duration: 180 * time.Millisecond}
		if visible {
			timing.Duration, timing.Delay = 360*time.Millisecond, 140*time.Millisecond
		}
		return stage.AnimateTo(key, b2f(visible), timing)
	}
	mini, full := fade("mini", !n.open && dock.parent == 0), fade("full", n.open && dock.parent == 0)
	compact := stage.AnimateTo("dock", b2f(dock.parent != 0), ui.Animation{Duration: 150 * time.Millisecond})
	if w < 1 || h < 1 {
		n.clipEdge(0, 0, radius)
		return
	}
	n.clipEdge(w*z, h*z, radius*z)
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
	stage.Children(func() {
		panel := ui.Box(c).Absolute().Top(0).Left((n.winW/z-w)/2).Size(w, h).Radius(radius).Draw(func(p *ui.Painter, r ui.Rect) {
			paintIslandSilhouette(p, r, radius, base)
		})
		panel.HandleInput(n.islandDragInput)
		panel.Children(func() {
			ui.Box(c).Fill().Radius(radius).Clip().Children(func() {
				if full > 0 {
					glow := n.island.glowFor(tint)
					ui.Box(c).Absolute().Top(0).Left(0).Size(w, h).Opacity(full).Draw(func(p *ui.Painter, r ui.Rect) {
						// Keep the decorative glow within the opaque part of the silhouette.
						inset := 2 / p.Scale()
						p.Clip(ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset), func() {
							p.ImageRegion(glow, ui.Rect{}, r, ui.ImageOptions{})
						})
					})
				}
				if compact > .001 {
					ui.Box(c).Absolute().Top(0).Left(0).Size(w, h).Opacity(compact).Children(func() { n.islandDockCapsule(c, tr, cover, w, h) })
				}
				if mini > .001 {
					miniW := n.islandWidth()
					layer := ui.Box(c).Absolute().Top(0).Left((w-miniW)/2).Size(miniW, islandMiniH).
						Opacity(mini).Blur(8*(1-mini)).Scale(1+.04*(1-mini), 1+.04*(1-mini))
					layer.Children(func() { n.islandMini(c, tr, cover, tint, miniW) })
				}
				if full > .001 {
					layer := ui.Box(c).Absolute().Top(0).Left((w-islandOpenW)/2).Size(islandOpenW, islandOpenH).
						Opacity(full).Blur(10*(1-full)).TransformOrigin(.5, 0).Scale(.94+.06*full, .94+.06*full)
					layer.Children(func() { n.islandFull(c, tr, cover) })
				}
			})
		})
	})
	a.syncWindows()
}

// Paint a circular arc through the path rasterizer. Its coverage is independent
// of the rounded-rectangle mask used to clip the panel's children.
func paintIslandSilhouette(p *ui.Painter, box ui.Rect, radius float32, color ui.Color) {
	scale := p.Scale()
	snap := func(x float32) float32 { return float32(math.Round(float64(x*scale))) / scale }
	left, top, right, bottom := snap(box.X), snap(box.Y), snap(box.X+box.W), snap(box.Y+box.H)
	r := min(radius, (right-left)/2, (bottom-top)/2)
	const quarterCircle = .55228475
	d := r * quarterCircle
	var path ui.Path
	path.MoveTo(left+r, top).LineTo(right-r, top).
		CubeTo(right-r+d, top, right, top+r-d, right, top+r).
		LineTo(right, bottom-r).CubeTo(right, bottom-r+d, right-r+d, bottom, right-r, bottom).
		LineTo(left+r, bottom).CubeTo(left+r-d, bottom, left, bottom-r+d, left, bottom-r).
		LineTo(left, top+r).CubeTo(left, top+r-d, left+r-d, top, left+r, top).Close()
	p.FillPath(&path, color)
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

func (n *notch) islandWidth() float32 {
	width := float32(islandMiniW)
	switch n.a.settings.NotchWidth {
	case islandWidths[0]:
		width = 340
	case islandWidths[2]:
		width = 450
	}
	if n.edgeWidth > 0 {
		width = min(width, n.edgeWidth/n.islandZoom())
	}
	return width
}

func (n *notch) islandMini(c *ui.Context, tr *netease.Track, cover *ui.Bitmap, tint ui.Color, width float32) {
	state := &n.island
	title, artist := "Rhine", "未在播放"
	if tr != nil {
		title, artist = tr.Name, tr.ArtistNames()
	}
	button := ui.ButtonBase(c.Key("island-mini")).Fill().FocusRing(false).Label("展开迷你播放器").Disabled(n.open)
	button.Children(func() {
		ui.Row(c).Fill().Padding(0, 12, 0, 7).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				n.islandCover(c, 26, cover)
				ui.Column(c).Width(min(100, width*.25)).Children(func() {
					n.islandLabel(c, &state.title, title, 12, 600, 14, white, true, false)
					n.islandLabel(c, &state.artist, artist, 10, 400, 12, white.Alpha(.6), true, false)
				})
			})
			n.islandLyricView(c, tr, false)
			if tr != nil && n.a.settings.NotchActivity {
				ui.Box(c).Size(18, 14).Draw(func(p *ui.Painter, r ui.Rect) {
					levels, live := n.a.pl.Levels()
					n.bars.step(p.Now(), levels, live)
					drawBars(p, r, &n.bars, 4, tint.Mix(white, .4), 3)
					if live {
						p.After(time.Second / 30)
					}
				})
			}
		})
	})
	if button.Clicked() {
		n.open = true
		n.lastInside = c.Now()
		if n.win != nil {
			n.win.Invalidate()
		}
	}
}

func (n *notch) islandFull(c *ui.Context, tr *netease.Track, cover *ui.Bitmap) {
	a, state := n.a, &n.island
	pl := a.pl
	a.tickTimes(c)
	if tr == nil {
		n.idle(c, 1, (islandOpenW-notchIdleW)/2)
		return
	}
	title, artist := tr.Name, tr.ArtistNames()
	if pl.Loading() {
		artist = "正在缓冲…"
	}
	ui.Column(c).Fill().Padding(islandPadTop, islandPadX, 0, islandPadX).Children(func() {
		ui.Row(c).Height(islandHeaderH).Gap(14).AlignItems(ui.Center).Children(func() {
			coverButton := ui.ButtonBase(c.Key("island-cover")).Size(56, 56).Radius(28).FocusRing(false).Label("打开正在播放").Disabled(!n.open)
			coverButton.Children(func() { n.islandCover(c, 56, cover) })
			if coverButton.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.redraw()
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				n.islandLabel(c, &state.fullTitle, title, 18, 600, 24, white, false, true)
				n.islandLabel(c, &state.fullArtist, artist, 13, 400, 18, white.Alpha(.55), false, false)
			})
			output := islandButton(c.Key("island-output"), "输出设备", true, n.open)
			output.Children(func() { ui.Icon(c, iconVolume).Size(22, 22) })
			if output.Clicked() && n.win != nil {
				n.toggleIslandOutputs(output.Bounds())
			}
		})
		ui.Row(c).Margin(islandTransportGap, islandTransportInset, 0, islandTransportInset).Height(islandControl).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			if heartless(tr) {
				ui.Box(c).Size(40, 40)
			} else {
				icon, color, label := iconHeart, white, "喜欢"
				if a.isLiked(tr) {
					icon, color, label = iconHeartFill, ui.Hex("#ff4d6a"), "取消喜欢"
				}
				like := islandButton(c.Key("island-like"), label, false, n.open)
				like.Children(func() { ui.Icon(c, icon).Size(24, 24).TextColor(color) })
				if like.Clicked() {
					a.toggleLike(tr)
				}
			}
			prev := islandButton(c.Key("island-prev"), "上一首", false, n.open && !strings.HasPrefix(pl.Radio(), "fm:"))
			prev.Children(func() { ui.Icon(c, iconPrev).Size(24, 24) })
			if prev.Clicked() {
				pl.Prev()
			}
			play := playButton(c.Key("island-play"), pl.Playing(), 32, white).Size(40, 40).Disabled(!n.open)
			if play.Clicked() {
				pl.TogglePlay()
			}
			next := islandButton(c.Key("island-next"), "下一首", false, n.open)
			next.Children(func() { ui.Icon(c, iconNext).Size(24, 24) })
			if next.Clicked() {
				pl.Next()
			}
			lyric := islandButton(c.Key("island-lyrics"), "桌面歌词", false, n.open)
			lyric.Children(func() { ui.Text(c, "词").FontSize(17).FontWeight(600).Opacity(1 - .55*b2f(!a.settings.DeskLyrics)) })
			if lyric.Clicked() {
				n.toggleIslandDeskLyrics(lyric.Bounds())
			}
		})
		ui.Row(c).Margin(12, 0, 0, 0).Height(18).Gap(12).AlignItems(ui.Center).Children(func() {
			pos := pl.Position()
			if n.scrub.held {
				pos = secs(n.scrub.v)
			}
			ui.Text(c, islandClock(pos)).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(.55))
			bar := a.scrubber(c.Key("island-scrub"), &n.scrub, white.Alpha(.18), white, 18, ui.Color{}, n.islandDragInput).Grow(1)
			if !n.open && !n.scrub.held {
				bar.Disabled(true)
			}
			ui.Text(c, islandClock(pl.Duration())).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(.55))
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

func islandButton(c *ui.Context, label string, filled, enabled bool) ui.Element {
	button := ui.ButtonBase(c).Size(islandControl, islandControl).Radius(islandControl / 2).Center().FocusRing(false).Label(label).Disabled(!enabled)
	if button.Hovered() || filled {
		button.Background(white.Alpha(.1))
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
	label := ui.Box(c).Height(height)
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
			if overflow > .5 && fade {
				base := ui.Hex(notchEdgeBackground)
				p.FillGradient(ui.Rect{X: r.X + r.W - 12, Y: r.Y, W: 12, H: r.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{At: 0, Color: base.Alpha(0)}, {At: 1, Color: base}}}, 0)
			}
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
	button := ui.ButtonBase(c.Key("island-docked")).Fill().Center().FocusRing(false).Label("展开任务栏灵动岛")
	button.Children(func() {
		coverSize := max(1, min(w, h)-6/n.islandZoom())
		if w*n.islandZoom() < 100 {
			n.islandCover(c, coverSize, cover)
			return
		}
		ui.Row(c).Fill().Padding(0, 8/n.islandZoom(), 0, 4/n.islandZoom()).Gap(6 / n.islandZoom()).AlignItems(ui.Center).Children(func() {
			n.islandCover(c, coverSize, cover)
			if tr == nil {
				ui.Text(c, "Rhine").SingleLine().FontSize(12)
			} else {
				n.islandLyricView(c, tr, true)
			}
		})
	})
	if button.Clicked() {
		n.openDock()
	}
}
