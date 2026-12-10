package app

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	islandGap                             = 10
	islandWindowW, islandWindowH          = 780, 448 // fits 140% Cinema Panorama + bottom-taskbar bloom
	islandStandardW, islandStandardH      = 592, 300 // fits the 100% card and its docked capsule in one surface
	islandMiniW, islandMiniH, islandMiniR = 404, 44, 22
	islandDockH                           = 38
	islandOpenW, islandOpenH, islandOpenR = 544, 226, 28
	islandSettingsW, islandSettingsH      = islandOpenW, islandOpenH
	islandOutputW, islandOutputH          = islandOpenW, islandOpenH
	islandMorph                           = 290 * time.Millisecond
	islandDockCollapseMorph               = 230 * time.Millisecond
	islandDwell                           = 850 * time.Millisecond
	islandControl                         = 38
	islandLineChange                      = 300 * time.Millisecond
)

var islandAccent = ui.Hex("#ff5d35")

type islandState struct {
	track                    int64
	angle                    float32
	lastSpin                 time.Time
	title, artist, dockTitle islandText
	glow                     *ui.Bitmap
	glowTint                 ui.Color
	lyrics                   islandLyrics
	cinema                   islandCinemaCache
	cinemaLyrics             islandCinemaLyrics
	tools                    cinemaToolState
	volumeOpen               bool
}

func (n *notch) islandRadius(h float32) float32 {
	switch {
	case n.compactDock().parent != 0:
		return h / 2
	case n.sheet != islandNoSheet || n.open:
		return islandOpenR
	default:
		return islandMiniR
	}
}

func (n *notch) islandView(c *ui.Context) {
	a := n.a
	// Advance window glides in lockstep with D3D11 VSync instead of coarse 15.6ms timers.
	if n.stepDockMove(c.Now()) || n.stepIslandReturn(c.Now()) {
		c.AnimationFrame()
	}
	z := n.islandZoom()
	c.SetZoom(z)
	ink := n.islandInk()
	c.Root().Font(a.fontFamily()).TextColor(ink.text).Background(ui.Transparent)
	if n.sheet != islandNoSheet {
		c.OnShortcut(0, ui.KeyEscape, n.closeIslandOutputs)
	}
	stage := ui.Box(c).Fill()
	morph := ui.Animation{Duration: islandMorph, Ease: ui.CubicBezier(.26, 1.10, .38, 1)}
	dock := n.compactDock()
	moving := n.dragStart != nil && n.dragStart.moved && n.dragStart.button == 1 || n.dock.landing
	if moving {
		morph = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	} else if n.dock.collapsing {
		morph = ui.Animation{Duration: islandDockCollapseMorph, Ease: ui.CubicBezier(.22, 1, .36, 1)}
	}
	if n.dock.bloomJump {
		stage.Jump("dockX", n.dock.jumpX)
		stage.Jump("dockY", n.dock.jumpY)
		n.dock.bloomJump = false
	}
	var targetOffX, targetOffY float32
	if n.dock.collapsing && n.dock.slot.parent != 0 && n.dock.parent == 0 {
		scale := n.dock.slot.scale()
		slotTop := float32(n.dock.slot.box.Min.Y) / scale
		slotCX := float32(n.dock.slot.box.Min.X+n.dock.slot.box.Dx()/2) / scale
		targetOffX = (slotCX - (n.screenX + n.winW/2)) / z
		targetOffY = (slotTop - n.screenY) / z
	}
	tw, th := n.target()
	flight := a.mini.flight
	landingMini := flight != nil && !flight.landed.IsZero() && !n.open && !n.dock.collapsing
	if landingMini {
		// The traveling capsule already performed the morph.
		stage.Jump("width", tw)
		stage.Jump("height", th)
		stage.Jump("radius", n.islandRadius(th))
		stage.Jump("wake", 0)
	}
	w := stage.AnimateTo("width", tw, morph)
	h := stage.AnimateTo("height", th, morph)
	radius := stage.AnimateTo("radius", n.islandRadius(th), morph)
	offX := stage.AnimateTo("dockX", targetOffX, morph)
	offY := stage.AnimateTo("dockY", targetOffY, morph)
	n.dock.curOffX, n.dock.curOffY = offX, offY

	waking := !n.wakeAt.IsZero() && n.sheet == islandNoSheet && !n.open
	wake := stage.AnimateTo("wake", b2f(waking), ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.CubicBezier(.26, 1.12, .38, 1)})

	// The docked child stays within its verified gap during hover wake.
	grow := 1 + .032*wake
	if n.dock.parent != 0 {
		grow = 1
	}
	if moving {
		grow = 1
	}
	// Subtle surface tension as the held pill approaches the taskbar lip.
	immerse := stage.AnimateTo("immerse", n.dock.immerse, ui.Animation{Duration: 90 * time.Millisecond, Ease: ui.EaseOut})
	scaleX := grow * (1 + .026*immerse)
	scaleY := grow * (1 - .046*immerse)

	// Tactile Optical Immersion elastic squash-and-settle when seating in Explorer.
	settling := false
	if landing := n.dock.landed; !landing.IsZero() && n.dock.parent != 0 && !waking {
		const settleDur = 400 * time.Millisecond
		if elapsed := c.Now().Sub(landing); elapsed >= 0 && elapsed < settleDur {
			settling = true
			k := float32(elapsed) / float32(settleDur)
			decay := float32(math.Exp(-5.0 * float64(k)))
			wave := float32(math.Sin(float64(k) * 2.5 * math.Pi))
			scaleX *= min(1, 1+.046*decay*wave)
			scaleY *= min(1, 1-.092*decay*wave)
			c.AnimationFrame()
		}
	}
	scaleMax := max(scaleX, scaleY)

	if n.dock.parent != 0 && dock.parent != 0 {
		w, h, radius = tw, th, th/2
		offX, offY = 0, 0
	}
	if w < 1 || h < 1 {
		n.clipEdge(0, 0, radius)
		return
	}

	// Complete bottom-up single-HWND collapse once the morph settles on the slot.
	if n.dock.collapsing && n.dock.parent == 0 && !n.dock.completing &&
		stage.Settled("dockY") && stage.Settled("dockX") && stage.Settled("height") && stage.Settled("width") {
		n.dock.completing = true
		time.AfterFunc(0, func() { mygo.RunOnMain(n.completeDockCollapse) })
	}

	// The recess is an independent, hit-transparent layer of this HWND.
	// Its screen position stays locked to the UIA-verified box, not the pill.
	originX, originY := n.islandWindowOrigin()
	backingX, backingY := (n.screenX-originX)/z, (n.screenY-originY)/z
	var recess ui.Rect
	if slot := n.dock.preview; slot.parent != 0 && n.dragStart != nil {
		pxPerUnit := slot.scale() * z
		wx := float32(math.Round(float64(originX * slot.scale())))
		wy := float32(math.Round(float64(originY * slot.scale())))
		recess = ui.Rect{X: (float32(slot.box.Min.X) - wx) / pxPerUnit, Y: (float32(slot.box.Min.Y) - wy) / pxPerUnit,
			W: float32(slot.box.Dx()) / pxPerUnit, H: float32(slot.box.Dy()) / pxPerUnit}
	}
	offX, offY = offX+backingX, offY+backingY
	targetOffX, targetOffY = targetOffX+backingX, targetOffY+backingY

	// Avoid calling Win32 SetWindowRgn on every intermediate animation frame:
	// while in flight, grow the hit region at most once to cover current and
	// target bounds, then tighten to exact resting bounds on settle.
	settled := stage.Settled("width") && stage.Settled("height") && stage.Settled("dockX") && stage.Settled("dockY") && stage.Settled("wake") && stage.Settled("immerse") && !settling
	left, right := offX*z-w*scaleMax*z/2, offX*z+w*scaleMax*z/2
	top, bottom := offY*z, offY*z+h*scaleMax*z
	if !settled {
		const tGrow = 1.05
		left = min(left, targetOffX*z-tw*tGrow*z/2)
		right = max(right, targetOffX*z+tw*tGrow*z/2)
		top = min(top, targetOffY*z)
		bottom = max(bottom, (targetOffY+th*tGrow)*z)
	}
	if recess.W > 0 {
		left = min(left, recess.X*z-n.winW/2)
		right = max(right, (recess.X+recess.W)*z-n.winW/2)
		top = min(top, recess.Y*z)
		bottom = max(bottom, (recess.Y+recess.H)*z)
	}
	n.clipEdgeAt((left+right)/2, top, right-left, bottom-top, radius*scaleMax*z, !settled)

	tr := a.pl.Current()
	var cover *ui.Bitmap
	tint := ui.RGB(224, 132, 108)
	if tr != nil {
		art := a.art.get(netease.Sized(tr.Album.PicURL, 200), false)
		cover = bitmap(art)
		if cover != nil {
			tint = art.tint
		}
		if n.island.track != tr.ID {
			// Preserve the one in-flight panorama slot across songs. Its result
			// is accepted only if the new view still wants the same key.
			n.island = islandState{track: tr.ID, cinema: n.island.cinema, volumeOpen: n.island.volumeOpen}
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
	previous := ui.Local(stage, "memory-shape", func() string { return active })
	if *previous != active {
		*previous = active
		n.a.scheduleMiniMemory()
	}
	if active != "full" {
		n.island.volumeOpen = false
	}
	if tr == nil {
		n.island.tools = cinemaToolState{}
	}
	panorama := n.islandPanorama(tr, ink.dark, active == "full" || waking)
	fromBottom := n.dockFromBottom(n.dock.slot)
	clear, bend := n.islandOptics()
	panelLeft := (n.winW/z-w)/2 + offX
	panelTop := offY
	transformY := float32(0)
	if settling || immerse > .01 || (fromBottom && n.dock.parent == 0 && offY-backingY > 2) {
		transformY = .5
	}
	stage.Children(func() {
		if recess.W > 0 {
			depth := islandDockSmooth((immerse - .12) / .64)
			ui.Box(c.Key("taskbar-recess")).Absolute().Left(recess.X).Top(recess.Y).Size(recess.W, recess.H).
				PassThrough().Radius(recess.H/2).Background(ui.RGBA(26, 22, 31, .26*depth)).
				InsetShadow(0, 1.5/z, 4/z, 0, ui.RGBA(0, 0, 0, .44*depth)).
				InsetShadow(0, -1/z, 1.8/z, 0, white.Alpha(.42*depth))
		}
		cinemaSolid := false // set by the full layer before paint, after its entrance settles
		panel := ui.Box(c.Key("island-panel")).Absolute().Top(panelTop).Left(panelLeft).Size(w, h).Radius(radius).
			TransformOrigin(.5, transformY).Scale(scaleX, scaleY).Draw(func(p *ui.Painter, r ui.Rect) {
			if !cinemaSolid {
				n.paintIslandGlass(p, r, panelLeft-backingX, panelTop-backingY, radius, z, ink, clear, bend, tint, wake, waking, immerse)
			}
		})
		panel.HandleInput(n.islandDragInput)
		panel.Children(func() {
			ui.Box(c).Fill().Radius(radius).Clip().Children(func() {
				// Apple Blur -> Morph -> Crystallize choreography: departing content
				// softly blurs away first; entering content resolves out of blur once open.
				layer := func(key string, lw, lh, scale float32, view func(*ui.Context)) {
					k := c.Key(key)
					x := ui.Box(k).Absolute().Top(0).Left((w-lw)/2).Size(lw, lh)
					timing := ui.Animation{Duration: 105 * time.Millisecond, Ease: ui.EaseOut}
					current := active == key
					if moving {
						timing.Duration = morph.Duration
					} else if current {
						if key == "dock" || key == "mini" {
							timing.Duration, timing.Delay = 175*time.Millisecond, 75*time.Millisecond
						} else {
							timing.Duration, timing.Delay = 195*time.Millisecond, 95*time.Millisecond
						}
					}
					if landingMini {
						x.Jump("alpha", b2f(current))
					}
					alpha := x.AnimateTo("alpha", b2f(current), timing)
					fold := a.mini.fold
					if fold != nil && !fold.ready && current && (key == "mini" || key == "dock") &&
						settled && alpha >= .995 && !n.dock.collapsing && n.dock.move == nil {
						fold.ready = true
						a.finishMiniFoldAfter(fold, 65*time.Millisecond)
					}
					if key == "full" {
						cinemaSolid = !n.islandGlassTransmits(clear) && current && alpha == 1 && w == islandOpenW && h == islandOpenH && radius == islandOpenR
					}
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
					zoom := scale * (.955 + .045*alpha)
					if !current {
						x.Disabled(true)
					}
					x.Opacity(alpha)
					if !moving && alpha < .995 {
						sigma := float32(8.5)
						if key == "dock" || key == "mini" {
							sigma = 5.5
						}
						x.Blur(sigma * (1 - alpha))
					}
					if !moving && key != "dock" && key != "mini" && alpha < .995 {
						slide := -6 * (1 - alpha)
						if fromBottom {
							slide = 6 * (1 - alpha)
						}
						x.Translate(0, slide)
					}
					x.TransformOrigin(.5, anchor).Scale(zoom, zoom).
						Children(func() { view(k) })
				}
				layer("mini", n.islandWidth(), islandMiniH, 1, func(c *ui.Context) { n.islandMini(c, tr, cover) })
				dockW, dockH := n.dockVisualSize()
				layer("dock", dockW, dockH, 1/z, func(c *ui.Context) { n.islandDockCapsule(c, tr, cover, dockW, dockH) })
				layer("full", islandOpenW, islandOpenH, 1, func(c *ui.Context) { n.islandFull(c, tr, cover, panorama) })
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
		p.Fill(r, ui.Hex("#2a2b32"), radius)
		if cover != nil {
			state := &n.island
			now := p.Now()
			moving := n.a.pl.Playing() && n.a.pl.Ready()
			if moving {
				if elapsed := now.Sub(state.lastSpin); elapsed > 0 && elapsed < 150*time.Millisecond {
					state.angle = float32(math.Mod(float64(state.angle)+elapsed.Seconds()*16, 360))
				}
				p.AnimationFrame()
			}
			state.lastSpin = now
			p.Clip(r, radius, func() {
				p.Transform(ui.Rotation(state.angle), r.X+radius, r.Y+radius, func() { p.Image(cover, r, ui.Cover) })
			})
		}
		p.Stroke(r, white.Alpha(.14), radius, .8)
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
	button := ui.ButtonBase(c.Key("island-mini")).Fill().FocusRing(false).Label("展开迷你播放器").
		Disabled(n.open || n.sheet != islandNoSheet || n.compactDock().parent != 0 || n.a.mini.fold != nil)
	button.Children(func() {
		// Exact concentricity: H=44 (R=22), Cover=32 (r=16) -> 6px gap on top/bottom/left.
		ui.Row(c).Fill().Padding(0, 14, 0, 6).Gap(10).AlignItems(ui.Center).Children(func() {
			n.islandCover(c, 32, cover)
			ui.Column(c).Width(min(86, n.islandWidth()*.24)).Children(func() {
				n.islandLabel(c, &state.title, title, 12, 600, 14, ink.text, true, false)
				n.islandLabel(c, &state.artist, artist, 10.5, 400, 13, ink.text.Alpha(.62), true, false)
			})
			ui.Box(c).Size(1, 18).Background(ink.text.Alpha(.16))
			n.islandLyricView(c.Key("mini-lyric"), tr, false)
			if n.a.settings.NotchActivity {
				n.islandStavePulse(c, ink, 26, 18)
			}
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
	overflow      bool
}

func (n *notch) islandLabel(c *ui.Context, state *islandText, value string, size float32, weight int, height float32, col ui.Color, fade, marquee bool) {
	if state.value != value {
		*state = islandText{value: value}
	}
	label := ui.Box(c).Height(height).Clip()
	// Only allocate an offscreen fade Effect when the text actually overflows.
	if fade && state.overflow {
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
		width, th := state.layout.Size()
		overflow := width - r.W
		state.overflow = overflow > .5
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
			p.TextLayout(state.layout, r.X-shift, r.Y+(r.H-th)/2, col)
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
	button := ui.ButtonBase(c.Key("island-docked")).Fill().Center().FocusRing(false).Label("展开任务栏迷你播放器").
		Disabled(n.open || n.sheet != islandNoSheet || n.dock.parent == 0 || n.a.mini.fold != nil)
	button.Children(func() {
		// Exact concentricity: H=38 (R=19), Cover=28 (r=14) -> 5px gap all around.
		inset := min(5, h/4)
		size := max(1, h-2*inset)
		if w < 100 {
			n.islandCover(c, size, cover)
			return
		}
		if w >= 350 {
			title, artist := "Rhine", "未在播放"
			if tr != nil {
				title, artist = tr.Name, tr.ArtistNames()
			}
			ui.Row(c).Fill().Padding(0, 12, 0, inset).Gap(9).AlignItems(ui.Center).Children(func() {
				n.islandCover(c, size, cover)
				ui.Column(c).Width(84).Children(func() {
					n.islandLabel(c, &n.island.title, title, 11.5, 600, 14, ink.text, true, false)
					n.islandLabel(c, &n.island.artist, artist, 10, 400, 12, ink.text.Alpha(.62), true, false)
				})
				ui.Box(c).Size(1, 16).Background(ink.text.Alpha(.16))
				n.islandLyricView(c.Key("dock-lyric-wide"), tr, false)
				if n.a.settings.NotchActivity {
					n.islandStavePulse(c, ink, 24, 17)
				}
			})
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
				n.islandLabel(c, &n.island.dockTitle, title, 10.5, 400, 13, ink.text.Alpha(.66), true, false)
			})
			if n.a.settings.NotchActivity {
				n.islandStavePulse(c, ink, 24, 17)
			}
		})
	})
	if button.Clicked() {
		n.openDock()
	}
}
