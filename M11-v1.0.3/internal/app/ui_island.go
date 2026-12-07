package app

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

const (
	islandGap                             = 10
	islandMiniW, islandMiniH, islandMiniR = 360, 38, 19
	islandOpenW, islandOpenH, islandOpenR = 420, 176, 30
	islandMorph                           = 560 * time.Millisecond
	islandLineChange                      = 320 * time.Millisecond
)

var islandEase = ui.CubicBezier(.34, 1.36, .5, 1)

type islandState struct {
	hideLyrics                           bool
	track                                int64
	angle                                float32
	lastSpin                             time.Time
	title, artist, fullTitle, fullArtist islandText
	line, outgoing                       islandText
	glow                                 *ui.Bitmap
	glowTint                             ui.Color
}

func (n *notch) islandView(c *ui.Context) {
	a := n.a
	base := ui.Hex(notchEdgeBackground)
	c.Root().Background(base).Font(a.fontFamily()).TextColor(white)
	stage := ui.Box(c).Fill()
	morph := ui.Animation{Duration: islandMorph, Ease: islandEase}
	tw, th := n.target()
	w := stage.AnimateTo("width", tw, morph)
	h := stage.AnimateTo("height", th, morph)
	radius := stage.AnimateTo("radius", islandMiniR+(islandOpenR-islandMiniR)*b2f(n.open), morph)
	fade := func(key string, visible bool) float32 {
		timing := ui.Animation{Duration: 180 * time.Millisecond}
		if visible {
			timing.Duration, timing.Delay = 360*time.Millisecond, 140*time.Millisecond
		}
		return stage.AnimateTo(key, b2f(visible), timing)
	}
	mini, full := fade("mini", !n.open), fade("full", n.open)
	if w < 1 || h < 1 {
		n.clipEdge(0, 0, radius)
		return
	}
	n.clipEdge(w, h, radius)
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
			hideLyrics := n.island.hideLyrics
			n.island = islandState{track: tr.ID, hideLyrics: hideLyrics}
		}
	}
	stage.Children(func() {
		panel := ui.Box(c).Absolute().Top(0).Left((n.winW-w)/2).Size(w, h).Radius(radius).Clip().Background(base)
		panel.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, white.Alpha(.07+.025*full), radius, .5)
		})
		panel.Children(func() {
			if full > 0 {
				glow := n.island.glowFor(tint)
				ui.Box(c).Absolute().Top(0).Left(0).Size(w, h).Opacity(full).Draw(func(p *ui.Painter, r ui.Rect) {
					p.ImageRegion(glow, ui.Rect{}, r, ui.ImageOptions{})
				})
			}
			if mini > .001 {
				layer := ui.Box(c).Absolute().Top(0).Left((w-islandMiniW)/2).Size(islandMiniW, islandMiniH).
					Opacity(mini).Blur(8*(1-mini)).Scale(1+.04*(1-mini), 1+.04*(1-mini))
				layer.Children(func() { n.islandMini(c, tr, cover, tint) })
			}
			if full > .001 {
				layer := ui.Box(c).Absolute().Top(0).Left((w-islandOpenW)/2).Size(islandOpenW, islandOpenH).
					Opacity(full).Blur(10*(1-full)).TransformOrigin(.5, 0).Scale(.94+.06*full, .94+.06*full)
				layer.Children(func() { n.islandFull(c, tr, cover) })
			}
		})
	})
	a.syncWindows()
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

func (n *notch) islandMini(c *ui.Context, tr *netease.Track, cover *ui.Bitmap, tint ui.Color) {
	title, artist, line := n.islandMetadata(c, tr)
	state := &n.island
	if state.line.value != line {
		state.outgoing = state.line
		state.line = islandText{value: line, since: c.Now()}
	}
	button := ui.ButtonBase(c.Key("island-mini")).Fill().FocusRing(false).Label("展开迷你播放器").Disabled(n.open)
	button.Children(func() {
		ui.Row(c).Fill().Padding(0, 14, 0, 6).Gap(8).AlignItems(ui.Center).Children(func() {
			n.islandCover(c, 26, cover)
			ui.Column(c).Width(112).Children(func() {
				n.islandLabel(c, &state.title, title, 12, 600, 14, white, false, true)
				n.islandLabel(c, &state.artist, artist, 10, 400, 12, white.Alpha(.6), false, true)
			})
			ui.Box(c).Grow(1).MinWidth(0).Height(18).Draw(func(p *ui.Painter, r ui.Rect) {
				progress := min(1, max(0, float32(p.Now().Sub(state.line.since))/float32(islandLineChange)))
				if state.outgoing.value != "" && progress < 1 {
					state.outgoing.paint(p, r, n.a.fontFamily(), 12, 400, white.Alpha(.86*(1-progress)), true, true, -8*progress)
					p.After(time.Second / 60)
				}
				shift, opacity := float32(0), float32(.86)
				if state.outgoing.value != "" && progress < 1 {
					shift, opacity = 8*(1-progress), .86*progress
				}
				state.line.paint(p, r, n.a.fontFamily(), 12, 400, white.Alpha(opacity), true, true, shift)
			})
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

func (n *notch) islandMetadata(c *ui.Context, tr *netease.Track) (title, artist, line string) {
	if tr == nil {
		return "Rhine", "未在播放", ""
	}
	title, artist = tr.Name, tr.ArtistNames()
	if !n.island.hideLyrics {
		lines, _ := n.a.shownLyrics()
		if !lyrics.IsPlain(lines) {
			pos := n.a.lyricPos()
			i := lyrics.Index(lines, pos)
			if i >= 0 {
				line = strings.TrimSpace(lines[i].Text)
			}
			pl := n.a.pl
			if pl.Playing() && pl.Ready() && i+1 < len(lines) {
				c.After(max(15*time.Millisecond, time.Duration(float64(lines[i+1].At-pos)/pl.Speed())))
			}
			if line == "" && len(lines) > 0 {
				line = "♪"
			}
		}
	}
	if line == "" {
		line = title
		if artist != "" {
			line += " - " + artist
		}
	}
	return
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
	ui.Column(c).Fill().Padding(18, 22, 0, 22).Children(func() {
		ui.Row(c).Height(56).Gap(14).AlignItems(ui.Center).Children(func() {
			coverButton := ui.ButtonBase(c.Key("island-cover")).Size(56, 56).Radius(28).FocusRing(false).Label("打开正在播放").Disabled(!n.open)
			coverButton.Children(func() { n.islandCover(c, 56, cover) })
			if coverButton.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.redraw()
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				n.islandLabel(c, &state.fullTitle, title, 18, 600, 24, white, false, false)
				n.islandLabel(c, &state.fullArtist, artist, 13, 400, 18, white.Alpha(.55), false, false)
			})
			output := islandButton(c.Key("island-output"), "输出设备", true, n.open)
			output.Children(func() { ui.Icon(c, iconVolume).Size(22, 22) })
			output.Menu(func(m *ui.Menu) {
				choose := func(id string) {
					if a.settings.OutputDevice != id {
						a.settings.OutputDevice = id
						a.applyOutput()
						a.changed()
					}
				}
				if m.Item("跟随系统默认").Checked(a.settings.OutputDevice == "").Chosen() {
					choose("")
				}
				for _, device := range a.outputs() {
					if m.Item(device.Name).Checked(a.settings.OutputDevice == device.ID).Chosen() {
						choose(device.ID)
					}
				}
			})
		})
		ui.Row(c).Margin(14, 6, 0, 6).Height(40).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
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
			lyric := islandButton(c.Key("island-lyrics"), "切换收起时的歌词", false, n.open)
			lyric.Children(func() { ui.Text(c, "词").FontSize(17).FontWeight(600).Opacity(1 - .55*b2f(state.hideLyrics)) })
			if lyric.Clicked() {
				state.hideLyrics = !state.hideLyrics
			}
		})
		ui.Row(c).Margin(12, 0, 0, 0).Height(18).Gap(12).AlignItems(ui.Center).Children(func() {
			pos := pl.Position()
			if n.scrub.held {
				pos = secs(n.scrub.v)
			}
			ui.Text(c, islandClock(pos)).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(.55))
			bar := a.scrubber(c.Key("island-scrub"), &n.scrub, white.Alpha(.18), white, 18, ui.Color{}).Grow(1)
			if !n.open && !n.scrub.held {
				bar.Disabled(true)
			}
			ui.Text(c, islandClock(pl.Duration())).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(.55))
		})
	})
}

func islandButton(c *ui.Context, label string, filled, enabled bool) ui.Element {
	button := ui.ButtonBase(c).Size(40, 40).Radius(20).Center().FocusRing(false).Label(label).Disabled(!enabled)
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
}

func (n *notch) islandLabel(c *ui.Context, state *islandText, value string, size float32, weight int, height float32, color ui.Color, right, fade bool) {
	if state.value != value {
		*state = islandText{value: value, since: c.Now()}
	}
	ui.Box(c).Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
		state.paint(p, r, n.a.fontFamily(), size, weight, color, right, fade, 0)
	})
}

func (s *islandText) paint(p *ui.Painter, r ui.Rect, family string, size float32, weight int, color ui.Color, right, fade bool, dy float32) {
	if s.value == "" || r.W <= 0 {
		return
	}
	if s.layout == nil || s.family != family {
		s.layout = ui.ShapeText(strings.Join(strings.Fields(s.value), " "), ui.Font{Family: family, Size: size, Weight: weight}, 0)
		s.family = family
	}
	width, height := s.layout.Size()
	overflow := width - r.W
	x := r.X
	if overflow > .5 {
		shift, next := islandMarquee(p.Now().Sub(s.since), overflow)
		x -= shift
		p.After(next)
	} else if right {
		x += max(0, -overflow)
	}
	p.Clip(r, 0, func() {
		p.TextLayout(s.layout, x, r.Y+(r.H-height)/2+dy, color)
		if overflow > .5 && fade {
			base := ui.Hex(notchEdgeBackground)
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: 6, H: r.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{At: 0, Color: base}, {At: 1, Color: base.Alpha(0)}}}, 0)
			p.FillGradient(ui.Rect{X: r.X + r.W - 12, Y: r.Y, W: 12, H: r.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{At: 0, Color: base.Alpha(0)}, {At: 1, Color: base}}}, 0)
		}
	})
}

// islandMarquee schedules just the next motion frame or the end of a hold.
func islandMarquee(elapsed time.Duration, overflow float32) (float32, time.Duration) {
	const initial = time.Second
	const frame = time.Second / 30
	if elapsed < initial {
		return 0, initial - elapsed
	}
	travel := max(500*time.Millisecond, time.Duration(float64(overflow)/28*float64(time.Second)))
	hold := max(350*time.Millisecond, travel*3/14)
	t := (elapsed - initial) % (2 * (travel + hold))
	switch {
	case t < travel:
		return overflow * ui.EaseInOut(float32(t)/float32(travel)), min(frame, travel-t)
	case t < travel+hold:
		return overflow, travel + hold - t
	case t < 2*travel+hold:
		return overflow * (1 - ui.EaseInOut(float32(t-travel-hold)/float32(travel))), min(frame, 2*travel+hold-t)
	default:
		return 0, 2*(travel+hold) - t
	}
}
