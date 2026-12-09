package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (n *notch) paintIslandPlay(p *ui.Painter, r ui.Rect, playing bool) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	if playing {
		p.Fill(ui.Rect{X: x - 5, Y: y - 6, W: 3.4, H: 12}, white, 1.3)
		p.Fill(ui.Rect{X: x + 1.6, Y: y - 6, W: 3.4, H: 12}, white, 1.3)
		return
	}
	// Its area centroid, rather than its bounding box, sits at the orb center.
	var path ui.Path
	path.MoveTo(x-4.4, y-6.5).LineTo(x+8.8, y).LineTo(x-4.4, y+6.5).Close()
	p.FillPath(&path, white)
}

func (n *notch) islandStavePulse(c *ui.Context, ink palette, w, h float32) {
	ui.Box(c).Size(w, h).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		if !n.a.settings.NotchActivity {
			return
		}
		pl := n.a.pl
		live := pl.Playing() && pl.Ready()
		var phase float64
		if live {
			phase = p.Now().Sub(p.Now().Truncate(2*time.Second)).Seconds() * math.Pi * 2
			p.After(time.Second / 30)
		}
		y := r.Y + r.H/2
		for i := -2; i <= 2; i++ {
			ly := y + float32(i)*2.2
			p.Line(r.X, ly, r.X+r.W, ly, .55, ink.text.Alpha(.20))
		}
		for i := range 3 {
			x := r.X + r.W*(float32(i)+1)/4
			dy := float32(math.Sin(phase+float64(i)*1.45)) * 3.6
			p.Fill(ui.Rect{X: x - 1.5, Y: y + dy - 1.5, W: 3, H: 3}, islandAccent, 1.5)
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
		layout := ui.ShapeText(islandClock(t), ui.Font{Family: n.a.fontFamily(), Size: 11}, 0)
		w, h := layout.Size()
		p.TextLayout(layout, r.X+(r.W-w)*dir, r.Y+(r.H-h)/2, ink.text.Alpha(.67))
	})
}

func (n *notch) islandProgress(c *ui.Context, ink palette, enabled bool) ui.Element {
	pl, st := n.a.pl, &n.scrub
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(34).FocusRing(false).Label("播放进度").Cursor(ui.CursorPointer).Disabled(!enabled || dur <= 0)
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
		for i := -2; i <= 2; i++ {
			yy := y + float32(i)*3.5
			p.Line(r.X, yy, r.X+r.W, yy, .58, ink.text.Alpha(.19))
		}
		var phase float64
		amp := 1.3
		if pl.Playing() && pl.Ready() {
			phase = p.Now().Sub(p.Now().Truncate(2*time.Second)).Seconds() * math.Pi * 2
			amp = 6.6
			p.After(islandReturnFrame)
		}
		height := func(k float32) float32 {
			t := float64(k)
			return y + float32(math.Sin(t*math.Pi*6-phase)*amp*(.35+.65*math.Sin(math.Pi*t)))
		}
		pos := pl.Position().Seconds()
		if st.held {
			pos = st.v
		}
		fraction := clamp01(float32(pos / max(1, dur)))
		var wave, fill ui.Path
		wave.MoveTo(r.X, height(0))
		fill.MoveTo(r.X, height(0))
		for i := 1; i <= 40; i++ {
			k := float32(i) / 40
			wave.LineTo(r.X+r.W*k, height(k))
			if k < fraction {
				fill.LineTo(r.X+r.W*k, height(k))
			}
		}
		x, hy := r.X+r.W*fraction, height(fraction)
		fill.LineTo(x, hy)
		p.StrokePath(&wave, 1, ink.text.Alpha(.22))
		if fraction > 0 {
			p.StrokePath(&fill, 1.65, islandAccent)
		}
		p.Fill(ui.Rect{X: x - 6, Y: hy - 6, W: 12, H: 12}, islandAccent.Alpha(.18), 6)
		p.Fill(ui.Rect{X: x - 3.3, Y: hy - 3.3, W: 6.6, H: 6.6}, islandAccent, 3.3)
	})
	return s
}
