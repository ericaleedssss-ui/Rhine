package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (n *notch) paintIslandPlay(p *ui.Painter, r ui.Rect, playing, hovered bool) {
	rad := min(r.W, r.H) / 2
	// Subtle warm ambient aura behind the vermilion play orb.
	glowAlpha := float32(.22)
	if hovered {
		glowAlpha = .34
	}
	p.Shadow(r, rad, 0, 4, 14, -2, islandAccent.Alpha(glowAlpha))
	p.Fill(r, islandAccent, rad)
	// Crisp top inner specular rim for jewel-like depth.
	inset := .6 / p.Scale()
	inner := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
	rim := islandGlassPath(p, inner, max(0, rad-inset))
	p.StrokePathGradient(&rim, 1, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: white.Alpha(.34)},
		{At: .45, Color: white.Alpha(0)},
		{At: 1, Color: white.Alpha(0)},
	}})
	x, y := r.X+r.W/2, r.Y+r.H/2
	if playing {
		p.Fill(ui.Rect{X: x - 5, Y: y - 6.2, W: 3.4, H: 12.4}, white, 1.4)
		p.Fill(ui.Rect{X: x + 1.6, Y: y - 6.2, W: 3.4, H: 12.4}, white, 1.4)
		return
	}
	// Area centroid shifted optically right so the triangle sits dead-center.
	var path ui.Path
	path.MoveTo(x-4.2, y-6.4).LineTo(x+7.8, y).LineTo(x-4.2, y+6.4).Close()
	p.FillPath(&path, white)
}

// paintIslandSpeaker uses the prototype cone and two waves, centered on
// their ink silhouette rather than the original 24-unit viewbox.
func paintIslandSpeaker(p *ui.Painter, r ui.Rect, col ui.Color) {
	u := min(r.W, r.H) / 24
	ox := r.X + r.W/2 - 12.45*u
	oy := r.Y + (r.H-24*u)/2
	px := func(x float32) float32 { return ox + x*u }
	py := func(y float32) float32 { return oy + y*u }
	var cone ui.Path
	cone.MoveTo(px(12.2), py(5.8)).
		LineTo(px(7.9), py(9.2)).
		LineTo(px(4.5), py(9.2)).
		LineTo(px(4.5), py(14.8)).
		LineTo(px(7.9), py(14.8)).
		LineTo(px(12.2), py(18.2)).
		Close()
	p.StrokePath(&cone, 1.85*u, col)
	var inner, outer ui.Path
	inner.MoveTo(px(15.6), py(9.0)).CubeTo(px(17.4), py(10.7), px(17.4), py(13.3), px(15.6), py(15.0))
	outer.MoveTo(px(18.2), py(6.6)).CubeTo(px(21.1), py(9.6), px(21.1), py(14.4), px(18.2), py(17.4))
	p.StrokePath(&inner, 1.85*u, col)
	p.StrokePath(&outer, 1.85*u, col.Mix(ui.Transparent, .28))
}

func (n *notch) islandStavePulse(c *ui.Context, ink palette, w, h float32) {
	ui.Box(c).Size(w, h).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		if !n.a.settings.NotchActivity {
			return
		}
		pl := n.a.pl
		live := pl.Playing() && pl.Ready()
		y := r.Y + r.H/2
		for i := -1; i <= 1; i++ {
			ly := y + float32(i)*4.5
			p.Line(r.X, ly, r.X+r.W, ly, .65, ink.text.Alpha(.18))
		}
		var phase float64
		amp := float32(0)
		if live {
			phase = p.Now().Sub(p.Now().Truncate(2*time.Second)).Seconds() * math.Pi * 2
			amp = 4.2
			p.AnimationFrame()
		}
		restOffsets := [...]float32{0, -2.2, 2.2}
		colors := [...]ui.Color{islandAccent, ink.text, ink.text.Alpha(.70)}
		for i := range 3 {
			x := r.X + r.W*(float32(i)+1)/4
			dy := restOffsets[i]
			if live {
				dy = float32(math.Sin(phase+float64(i)*1.45)) * amp
			}
			p.Fill(ui.Rect{X: x - 1.9, Y: y + dy - 1.9, W: 3.8, H: 3.8}, colors[i], 1.9)
		}
	})
}

func (n *notch) islandTime(c *ui.Context, ink palette, end bool) {
	ui.Box(c).Size(34, 18).Draw(func(p *ui.Painter, r ui.Rect) {
		dir := float32(0)
		pl := n.a.pl
		t := pl.Position()
		if end {
			t, dir = pl.Duration(), 1
		} else if n.scrub.held {
			t = secs(n.scrub.v)
		} else if pl.Playing() && pl.Ready() {
			p.After(max(16*time.Millisecond, time.Duration(float64(time.Second-t%time.Second)/pl.Speed())))
		}
		layout := ui.ShapeText(islandClock(t), ui.Font{Family: "Cascadia Mono, Consolas, monospace", Size: 11}, 0)
		w, h := layout.Size()
		p.TextLayout(layout, r.X+(r.W-w)*dir, r.Y+(r.H-h)/2, ink.text.Alpha(.66))
	})
}

func (n *notch) islandProgress(c *ui.Context, ink palette, enabled bool) ui.Element {
	pl, st := n.a.pl, &n.scrub
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(cinemaStaveH).FocusRing(false).Label("播放进度").Cursor(ui.CursorPointer).Disabled(!enabled || dur <= 0)
	s.HandleInput(func(ev ui.InputEvent) bool {
		if n.islandDragInput(ev) {
			return true
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	switch {
	case st.held:
		st.active = true
	case st.active || s.Changed():
		st.active = false
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	}
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		// Spacious 5-line musical stave strictly within the progress strip.
		for i := -2; i <= 2; i++ {
			yy := y + float32(i)*(r.H-2)/4
			p.Line(r.X, yy, r.X+r.W, yy, .65, ink.text.Alpha(.16))
		}
		var phase float64
		amp := 1.6
		if pl.Playing() && pl.Ready() {
			phase = p.Now().Sub(p.Now().Truncate(2*time.Second)).Seconds() * math.Pi * 2
			amp = 7.2
			p.AnimationFrame()
		}
		height := func(k float32) float32 {
			t := float64(k)
			return y + float32(math.Sin(t*math.Pi*5.2-phase)*amp*(.35+.65*math.Sin(math.Pi*t)))
		}
		pos := pl.Position().Seconds()
		if st.held {
			pos = st.v
		}
		fraction := clamp01(float32(pos / max(1, dur)))
		const segs = 64
		var wave, fill ui.Path
		wave.MoveTo(r.X, height(0))
		fill.MoveTo(r.X, height(0))
		for i := 1; i <= segs; i++ {
			k := float32(i) / segs
			wave.LineTo(r.X+r.W*k, height(k))
			if k < fraction {
				fill.LineTo(r.X+r.W*k, height(k))
			}
		}
		x, hy := r.X+r.W*fraction, height(fraction)
		fill.LineTo(x, hy)
		p.StrokePath(&wave, 1.4, ink.text.Alpha(.26))
		if fraction > 0 {
			p.StrokePath(&fill, 2.1, islandAccent)
		}
		// Jewel-like note-head playhead: soft glow, vermilion ring, crisp white core.
		p.Fill(ui.Rect{X: x - 7.5, Y: hy - 7.5, W: 15, H: 15}, islandAccent.Alpha(.20), 7.5)
		p.Fill(ui.Rect{X: x - 4.4, Y: hy - 4.4, W: 8.8, H: 8.8}, islandAccent, 4.4)
		p.Fill(ui.Rect{X: x - 2.2, Y: hy - 2.2, W: 4.4, H: 4.4}, white, 2.2)
	})
	return s
}
