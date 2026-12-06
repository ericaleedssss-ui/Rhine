package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/musiclink"
	"netease-music-mygo/internal/netease"
)

const (
	linkCapsuleWidth       = 620
	linkCapsuleHeight      = 66
	linkCapsuleBorder      = 1
	linkCapsulePaddingLeft = 9
	linkCoverSize          = 46
	linkCoverInset         = linkCapsulePaddingLeft + linkCapsuleBorder
	linkProbeTime          = 950 * time.Millisecond
)

var linkSlide = ui.Animation{Duration: 320 * time.Millisecond}

type linkCoverFlight struct {
	cover    *ui.Bitmap
	from, to ui.Rect
	at       time.Time
	player   bool
}

func (a *app) musicLinkCapsule(c *ui.Context) {
	s := &a.musicLinks
	a.musicLinkFlight(c)
	if !s.capsule.shown || s.preview == nil || (a.win != nil && !s.foreground) {
		return
	}
	w, _ := c.Size()
	width := min(linkCapsuleWidth, w-32)
	_, bottom := a.insets(c)
	bottom = max(102, bottom+12)
	now := c.Now()
	state := &s.capsule
	if state.since.IsZero() {
		state.since = now
	}
	rich := a.motion == motionFull && !a.settings.PowerSaver
	probeEnds := state.since.Add(linkProbeTime)
	probing := rich && now.Before(probeEnds)
	if probing {
		c.After(probeEnds.Sub(now))
	}
	ringStart := state.since
	if rich {
		ringStart = probeEnds
	}
	result := *s.preview
	ink := a.inkOn(a.nowPlaying)
	panel := ui.Row(c.Key("share-link-capsule")).Absolute().Left((w-width)/2).Bottom(bottom).
		Size(width, linkCapsuleHeight).Padding(0, 10, 0, linkCapsulePaddingLeft).AlignItems(ui.Center).TextColor(ink.text)
	a.musicLinkCapsuleSurface(panel)
	if a.motion != motionOff {
		panel.Transition(ui.ElementTransition{Animation: &linkSlide, Enter: &ui.Motion{Y: 6}, Exit: &ui.Motion{Y: 6}})
	}
	// Focus, the pointer and the playlist menu keep the listener's controls
	// available. Only the border painter requests intermediate frames.
	elapsed := state.elapsed(now, ringStart, panel.Hovered() || panel.FocusWithin())
	closeCapsule := func() { a.foldMusicLink(c, false, panel.LayoutBounds()) }
	if elapsed >= linkCapsuleDuration {
		closeCapsule()
		return
	}
	if state.paused.IsZero() && !probing {
		c.After(linkCapsuleDuration - elapsed)
	}
	panel.Children(func() {
		cover := ui.Box(c.Key("share-cover")).Size(linkCoverSize, linkCoverSize).Shrink(0).Radius(linkCoverSize / 2)
		cover.Shadow(0, 1, 4, 0, ink.text.Alpha(.16)).Children(func() {
			if probing || result.Song.Cover == "" {
				ui.Box(c).Fill().Radius(linkCoverSize / 2).Background(ink.hover).Center().Children(func() {
					ui.Icon(c, iconLink).Size(16, 16).TextColor(ink.muted)
				})
			} else {
				a.cover(c.Key(result.Song.ID), result.Song.Cover, 96, linkCoverSize, linkCoverSize/2)
			}
		})
		text := ui.Column(c.Key(probing)).Grow(1).Shrink(1).MinWidth(0).Padding(0, 16, 0, 12).Gap(2)
		if rich {
			text.Transition(ui.ElementTransition{Duration: 280 * time.Millisecond, Enter: &ui.Motion{Y: 4}})
		}
		text.Children(func() {
			if probing {
				ui.Text(c, "识别到分享链接").FontSize(15).FontWeight(600).SingleLine()
				ui.Text(c, "正在准备预览…").FontSize(13).TextColor(ink.muted).SingleLine()
				return
			}
			ui.Text(c, result.Song.Name).FontSize(15).FontWeight(600).SingleLine()
			ui.Text(c, linkCredit(result.Song)).FontSize(13).TextColor(ink.muted).SingleLine()
		})
		if !probing {
			a.musicLinkActions(c, panel.LayoutBounds(), result, ink, closeCapsule)
		} else if musicLinkClose(c, ink).Clicked() {
			closeCapsule()
		}
	})
	if rich && !probing {
		paused, start := state.paused, ringStart.Add(state.pauseTime)
		colors := musicLinkRimColors(result.Song.Link.Platform)
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			at := p.Now()
			if !paused.IsZero() {
				at = paused
			} else if at.Before(start.Add(linkCapsuleDuration)) {
				p.After(time.Second / 60)
			}
			drawMusicLinkRim(p, r, float64(at.Sub(start))/float64(linkCapsuleDuration), colors)
		})
	}
	panel.OnShortcut(0, ui.KeyEscape, closeCapsule)
}

// The share capsule uses the frosted material in the visual draft. The
// Windows reduced-transparency setting still gets a solid reading surface.
func (a *app) musicLinkCapsuleSurface(e ui.Element) {
	tint, rim := ui.Hex("#f0f3f7"), white.Alpha(.7)
	if a.pal.dark || a.nowPlaying {
		tint, rim = ui.Hex("#232327"), white.Alpha(.17)
	}
	e.Radius(linkCapsuleHeight/2).Shadow(0, 10, 32, 0, ui.RGBA(30, 40, 60, .14)).Border(linkCapsuleBorder, rim)
	if a.opaqueGlass || a.settings.PowerSaver {
		e.Background(tint)
		return
	}
	e.Material(frostedSurface{blur: glass.Blur{Radius: 24}, tint: tint, veil: .7})
}

func (s *linkCapsule) elapsed(now, start time.Time, hold bool) time.Duration {
	if hold && s.paused.IsZero() && !now.Before(start) {
		s.paused = now
	} else if !hold && !s.paused.IsZero() {
		s.pauseTime += now.Sub(s.paused)
		s.paused = time.Time{}
	}
	if !s.paused.IsZero() {
		now = s.paused
	}
	return max(0, now.Sub(start)-s.pauseTime)
}

func musicLinkClose(c *ui.Context, ink paneInk) ui.Element {
	return iconButton(c.Key("share-close"), iconX, 10, ink.muted, "关闭链接提示").Size(26, 26).Tooltip("关闭")
}

var (
	linkPlayIcon = strokeIcon(`<path d="M8 5l11 7-11 7z"/>`)
	linkNextIcon = strokeIcon(`<path d="M6 5l9 7-9 7zM18 5v14"/>`)
)

func (a *app) musicLinkActions(c *ui.Context, bounds ui.Rect, result musiclink.Result, ink paneInk, closeCapsule func()) {
	tr := result.Exact
	playable := tr.ID != 0 && tr.Playable()
	playInk := ink.text
	if !playable {
		playInk = ink.faint
	}

	ui.Row(c.Key("share-actions")).Gap(4).Shrink(0).AlignItems(ui.Center).Children(func() {
		play := iconButton(c.Key("share-play"), linkPlayIcon, 15, playInk, "播放分享歌曲").
			Size(28, 28).Disabled(!playable).Tooltip("播放")
		if play.Clicked() {
			a.foldMusicLink(c, true, bounds)
			a.pl.PlayNow(tr)
			return
		}
		next := iconButton(c.Key("share-next"), linkNextIcon, 15, playInk, "下一首播放").
			Size(28, 28).Disabled(!playable).Tooltip("下一首播放")
		if next.Clicked() {
			a.musicLinks.clear()
			a.playNext([]netease.Track{tr})
			return
		}
		view := iconButton(c.Key("share-find"), iconSearch, 15, ink.text, "前往查看").
			Size(28, 28).Tooltip("前往查看")
		if view.Clicked() {
			a.viewMusicLink(result)
			return
		}
		if musicLinkClose(c, ink).Margin(0, 0, 0, 5).Clicked() {
			closeCapsule()
		}
	})
}

func (a *app) foldMusicLink(c *ui.Context, player bool, bounds ui.Rect) {
	s := &a.musicLinks
	if s.preview == nil {
		return
	}
	cover := bitmap(a.art.peek(netease.Sized(s.preview.Song.Cover, 96)))
	s.capsule = linkCapsule{}
	if player {
		s.clear()
	}
	if a.motion != motionFull || a.settings.PowerSaver || bounds.W == 0 {
		return
	}
	to := a.barSpot.cover
	if !player {
		target := c.Resolve(s.searchIcon)
		if !target.Valid() {
			return
		}
		to = target.LayoutBounds()
		to = ui.Rect{X: to.X + (to.W-12)/2, Y: to.Y + (to.H-12)/2, W: 12, H: 12}
	}
	if to.W > 0 && to.H > 0 {
		from := ui.Rect{X: bounds.X + linkCoverInset, Y: bounds.Y + (bounds.H-linkCoverSize)/2, W: linkCoverSize, H: linkCoverSize}
		s.flight = linkCoverFlight{cover: cover, from: from, to: to, at: c.Now().Add(160 * time.Millisecond), player: player}
		c.AnimationFrame()
	}
}

func (a *app) musicLinkFlight(c *ui.Context) {
	f := &a.musicLinks.flight
	if f.at.IsZero() {
		return
	}
	duration := 820 * time.Millisecond
	if f.player {
		duration = 520 * time.Millisecond
	}
	end := f.at.Add(duration)
	now := c.Now()
	if !now.Before(end) || a.motion != motionFull || a.settings.PowerSaver || c.Preferences().ReduceMotion {
		*f = linkCoverFlight{}
		return
	}
	if now.Before(f.at) {
		c.After(f.at.Sub(now))
		return
	}
	c.After(end.Sub(now)) // Release the bitmap when the flight finishes.
	flight, accent := *f, a.pal.accent
	left := min(f.from.X, f.to.X) - 8
	top := min(f.from.Y, f.to.Y) - 40
	right := max(f.from.X+f.from.W, f.to.X+f.to.W) + 8
	bottom := max(f.from.Y+f.from.H, f.to.Y+f.to.H) + 8
	ui.Box(c.Key("share-cover-flight")).Absolute().Left(left).Top(top).
		Size(right-left, bottom-top).PassThrough().Draw(func(p *ui.Painter, _ ui.Rect) {
		t := float32(p.Now().Sub(flight.at)) / float32(duration)
		if t >= 1 {
			return
		}
		// Repaint at display cadence without rebuilding the view or reloading artwork.
		p.AnimationFrame()
		k := t * t * (3 - 2*t)
		r := lerpRect(flight.from, flight.to, k)
		r.Y -= 32 * 4 * k * (1 - k)
		fade := min(1, (1-t)/.14)
		p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
			disk := ui.Rect{W: r.W, H: r.H}
			p.Fill(ui.Rect{X: -2, Y: -2, W: r.W + 4, H: r.H + 4}, accent.Alpha(.22*fade), r.W/2+2)
			if flight.cover == nil {
				p.Fill(disk, accent.Alpha(.7*fade), r.W/2)
				return
			}
			w, h := flight.cover.Size()
			side := float32(min(w, h))
			src := ui.Rect{X: (float32(w) - side) / 2, Y: (float32(h) - side) / 2, W: side, H: side}
			p.Clip(disk, r.W/2, func() {
				p.ImageRegion(flight.cover, src, disk, ui.ImageOptions{Tint: white.Alpha(fade)})
			})
		})
	})
}

func musicLinkRimColors(platform musiclink.Platform) [4]ui.Color {
	if platform == musiclink.QQ {
		return [4]ui.Color{ui.RGB(130, 230, 200), ui.RGB(80, 180, 230), ui.RGB(110, 120, 230), ui.RGB(190, 130, 230)}
	}
	return [4]ui.Color{ui.RGB(255, 190, 110), ui.RGB(240, 100, 140), ui.RGB(150, 110, 230), ui.RGB(90, 170, 255)}
}

// Paint the draft's tapered trail along a stadium, starting above the cover.
// Painter.Line only supports horizontal and vertical strokes. On the ends,
// follow the arc with a path rather than snapping the stroke to either axis.
func drawMusicLinkRim(p *ui.Painter, r ui.Rect, progress float64, colors [4]ui.Color) {
	if progress <= 0 || progress >= 1 || r.W < r.H || r.H <= 1 {
		return
	}
	const pieces = 48
	radius := float64(r.H)/2 - .5
	straight := float64(r.W - r.H)
	arc := math.Pi * radius
	length := 2 * (straight + arc)
	cover := float64(linkCoverInset + linkCoverSize/2)
	start := cover - float64(r.H)/2
	head := start + progress*length
	taper := min(1, progress/.08) * min(1, (1-progress)/.08)
	step := length * .34 * taper / pieces
	var path ui.Path
	for i := range pieces {
		end := head - float64(i)*step
		if end <= start {
			break
		}
		begin := max(start, end-step)
		u := float64(i) / (pieces - 1)
		alpha := float32(math.Pow(math.Sin(math.Pi*min(1, u*1.15)), .8))
		if alpha < .01 {
			continue
		}
		part := u * float64(len(colors)-1)
		idx := min(int(part), len(colors)-2)
		color := colors[idx].Mix(colors[idx+1], float32(part-float64(idx)))
		x0, y0 := musicLinkRimPoint(r, begin, straight, arc, radius)
		x1, y1 := musicLinkRimPoint(r, end, straight, arc, radius)
		if y0 == y1 {
			p.Line(x0, y0, x1, y1, 9, color.Alpha(.09*alpha))
			p.Line(x0, y0, x1, y1, 5, color.Alpha(.20*alpha))
			p.Line(x0, y0, x1, y1, 1.6, color.Alpha(.9*alpha))
			continue
		}
		path.Reset().MoveTo(x0, y0).Cap(ui.ButtCap)
		steps := int(math.Ceil((end - begin) / 2))
		for j := 1; j < steps; j++ {
			x, y := musicLinkRimPoint(r, begin+(end-begin)*float64(j)/float64(steps), straight, arc, radius)
			path.LineTo(x, y)
		}
		path.LineTo(x1, y1)
		p.StrokePath(&path, 9, color.Alpha(.09*alpha))
		p.StrokePath(&path, 5, color.Alpha(.20*alpha))
		p.StrokePath(&path, 1.6, color.Alpha(.9*alpha))
	}
}

func musicLinkRimPoint(r ui.Rect, d, straight, arc, radius float64) (float32, float32) {
	x, y := float64(r.X+r.H/2), float64(r.Y+r.H/2)
	d = math.Mod(d, 2*(straight+arc))
	switch {
	case d <= straight:
		x, y = x+d, y-radius
	case d <= straight+arc:
		s, c := math.Sincos((d-straight)/radius - math.Pi/2)
		x, y = x+straight+radius*c, y+radius*s
	case d <= 2*straight+arc:
		x, y = x+2*straight+arc-d, y+radius
	default:
		s, c := math.Sincos((d-2*straight-arc)/radius + math.Pi/2)
		x, y = x+radius*c, y+radius*s
	}
	return float32(x), float32(y)
}
