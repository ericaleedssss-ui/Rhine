package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type windowMotionState struct {
	at   time.Time
	kind int
}

const (
	windowExpand = iota + 1
	windowContract
)

func (a *app) startWindowMotion(kind int) {
	a.windowMotion.at, a.windowMotion.kind = time.Now(), kind
	if a.win != nil {
		a.win.Invalidate()
	}
}

// A single damped rebound ends exactly at rest, without an idle frame loop.
func windowMotionOffset(kind int, elapsed time.Duration, lite bool) (y float32, done bool) {
	t := float64(elapsed) / float64(460*time.Millisecond)
	if t >= 1 {
		return 0, true
	}
	t = math.Max(0, t)
	k := float32(math.Exp(-5*t) * math.Cos(2.5*math.Pi*t) * (1 - t) * (1 - t))
	strength := float32(1)
	if lite {
		strength = .35
	}
	switch kind {
	case windowExpand:
		y = 4 * k * strength
	case windowContract:
		y = -3 * k * strength
	}
	return y, false
}

func (a *app) animateWindow(c *ui.Context, root ui.Element) {
	s := &a.windowMotion
	if a.motion == motionOff {
		s.kind = 0
		return
	}
	if s.kind == 0 {
		return
	}
	// The small inset exposes the window surface; keep it from flashing white.
	back := a.pal.bg
	if a.route.page == pageHome {
		back = a.homeSurface()
	}
	if a.nowPlaying {
		back = ui.RGB(30, 31, 35)
	}
	c.Root().Background(back)
	y, done := windowMotionOffset(s.kind, c.Now().Sub(s.at), a.motion == motionLite)
	// A whole-window scale rasterizes the nested rounded clips on every frame.
	root.Translate(0, y)
	if !done {
		c.AnimationFrame()
	} else {
		s.kind = 0
	}
}
