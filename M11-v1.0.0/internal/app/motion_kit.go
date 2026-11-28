package app

import (
	"github.com/egoist/mygo/ui"
	"time"
)

var (
	motionPress = ui.Snappy
	motionFade  = ui.Animation{Duration: 150 * time.Millisecond, Ease: motionEase}
	growOpen    = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: .1}}
	growClose   = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond}}
)

const growGone = .002

type motionKit struct {
	frame    uint64
	grows    map[string]*growKeep
	source   ui.Rect
	sourceAt time.Time
}

type growKeep struct {
	from  ui.Rect
	h     float32
	shown bool
	kseen uint64
	ready bool
	full  ui.Rect
}

type enterKick struct{}

func (a *app) growKeep(key string) *growKeep {
	if a.mk.grows == nil {
		a.mk.grows = map[string]*growKeep{}
	}
	g := a.mk.grows[key]
	if g == nil {
		g = &growKeep{}
		a.mk.grows[key] = g
	}
	return g
}

// growK is how far the pane key has grown out of what opened it: 0 put away,
// 1 open, a little over on the way. It is built whether the pane shows or
// not, for its first frame to start from where it was.
func (a *app) growK(c *ui.Context, key string, open bool, opening ui.Animation) float32 {
	g := a.growKeep(key)
	if open && (!g.shown || g.kseen+1 < a.mk.frame) {
		g.ready = false
	}
	g.shown, g.kseen = open, a.mk.frame
	if open && !g.ready && a.motion == motionFull {
		// Its first frame, which lays out what it holds, may be slow to
		// build: it grows from the next.
		return a.growHold(c, key)
	}
	stage := ui.Box(c.Key(key+"-grow")).Absolute().Size(0, 0).PassThrough()
	target := b2f(open)
	anim := growClose
	if open {
		anim = opening
	}
	if a.motion == motionLite {
		anim = motionFade
	}
	k := stage.AnimateTo("k", target, anim)
	if a.motion == motionOff {
		return target
	}
	return k
}

// growHold keeps the pane key where it starts, put away, and asks for the
// next frame: a dialog flies once its first frame, slow to build as the
// settings are, is on screen, rather than be half way out by then.
func (a *app) growHold(c *ui.Context, key string) float32 {
	stage := ui.Box(c.Key(key+"-grow")).Absolute().Size(0, 0).PassThrough()
	stage.Jump("k", 0)
	stage.Jump(enterKick{}, 0)
	stage.AnimateTo(enterKick{}, 1, ui.Animation{Duration: time.Millisecond})
	return 0
}

// pressPose sinks el, a row or a card, to scale as it is pressed, and lets
// it spring back as it is let go: what the pointer holds answers it.
func (a *app) pressPose(el ui.Element, scale float32) {
	if a.motion != motionFull {
		return
	}
	p := ui.Pose{}
	if el.Pressed() {
		p.Scale = scale
	}
	el.AnimatePose(p, motionPress)
}

// growInside grows a panel the framework places, a popover's or a
// combobox's, out of from, k of the way: the panel shows nothing of its
// own; a pane of glass inside it goes from from to the panel's box, holding
// what fill builds where it is open, width wide and height tall (as tall
// as it is, with none), which it uncovers as it grows. Grown, the glass is
// the panel's pane. Before the panel has a box, the frame shows nothing of
// it. The panel's padding and gaps go to the body fill fills.
func (a *app) growInside(c *ui.Context, panel ui.Element, key string, k float32, open bool, from ui.Rect, fromR, radius, width, height float32, fill func(body ui.Element)) {
	g := a.growKeep(key)
	full := panel.LayoutBounds()
	switch {
	case full.W > 0 && open:
		g.full = full
	case full.W <= 0 && !open:
		// Going, built anew where it was (growGhost).
		full = g.full
	}
	growing := a.motion == motionFull && (k < 0.999 || k > 1.001) && from.W > 0 && from.H > 0
	// Going, its elements are others than the panel's, which the
	// framework would take for these moved.
	part := key
	if !open {
		part += "-going"
	}
	shape := ui.Column(c.Key(part + "-glass")).AlignItems(ui.Stretch)
	var dx, dy float32
	if growing && full.W > 0 {
		fullH := height
		if fullH <= 0 {
			fullH = max(g.h, from.H)
		}
		// The panel keeps its height as the glass grows in it: smaller,
		// it would fit under what opened it and show there, then go over
		// it as it grew too tall to.
		panel.Height(fullH)
		t := 1 - k
		dx, dy = (from.X-full.X)*t, (from.Y-full.Y)*t
		// Placed, not moved by a transform: a clip under a transform is
		// drawn on the CPU, which draws no glass, the pane going white.
		shape.Absolute().Left(dx).Top(dy).Width(lerp(from.W, width, k)).Height(lerp(from.H, fullH, k)).Clip()
		a.pane(shape, lerp(fromR, radius, clamp01(k)), false)
		if f := smoothstep(0, 0.18, k); f < 1 {
			shape.Opacity(f)
		}
		if !open {
			shape.PassThrough()
		}
	} else {
		shape.Width(width)
		if height > 0 {
			shape.Height(height)
		}
		a.pane(shape, radius, false)
		if growing || a.motion == motionLite && k < 1 {
			// No box yet to grow into, or lite: it only fades.
			shape.Opacity(clamp01(k) * b2f(full.W > 0 || !growing))
		}
	}
	shape.Children(func() {
		body := ui.Column(c.Key(part + "-body")).Width(width)
		if height > 0 {
			body.Height(height)
		}
		if growing {
			if full.W > 0 {
				body.Absolute().Left(-dx).Top(-dy)
			}
			shown := popupContentShown(k, open)
			if shown < 1 {
				body.Opacity(shown)
			}
		}
		fill(body)
		if b := body.LayoutBounds(); b.H > 0 {
			g.h, g.ready = b.H, true
		}
	})
}

func (a *app) growGhost(c *ui.Context, key string, k float32, from ui.Rect, fromR, radius, width, height float32, fill func(body ui.Element)) {
	g := a.growKeep(key)
	if k <= growGone || g.full.W <= 0 || a.motion == motionOff {
		return
	}
	ui.Overlay(c, func() {
		panel := ui.Box(c.Key(key + "-ghost")).Absolute().Left(g.full.X).Top(g.full.Y).Width(g.full.W).PassThrough()
		panel.Children(func() {
			a.growInside(c, panel, key, k, false, from, fromR, radius, width, height, fill)
		})
	})
}

// How a highlight that slides from one choice to the next, a segmented
// control's capsule or a select's row, rises into a lens of liquid glass on
// its way and lands as one with where it goes: Apple's lens, floating over
// what it crosses.
var (
	lensLiftUp   = ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond}}
	lensLiftDown = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond}}
	lensSlide    = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.06}}
)

// lensLift is how far the highlight el slides, now at pos on its way to
// to, has risen into a lens: up as it is held or sets off, and down as it
// nears to, by how near it is, so that it is down as it gets there rather
// than float a moment after.
func lensLift(el ui.Element, pos, to float32, held bool) float32 {
	dist := pos - to
	if dist < 0 {
		dist = -dist
	}
	up := held || dist > 0.02
	anim := lensLiftDown
	if up {
		anim = lensLiftUp
	}
	lift := clamp01(el.AnimateTo("lift", b2f(up), anim))
	if !held {
		// Down before the spring's long last stretch, which would leave
		// it hanging there, half a lens, as it crept the last of the way.
		lift = min(lift, smoothstep(0.06, 0.5, dist))
	}
	return lift
}

// liquidLens builds the lens over r, in its parent, lift of the way risen:
// grown by grow of its width and height, centered on r, the app's liquid
// glass, the player bar's, clear in its middle, what is under it read
// through it, and bending it only at its rim, its shadow under it. It takes
// no presses.
func (a *app) liquidLens(c *ui.Context, key string, r ui.Rect, lift, growW, growH float32) {
	w, h := r.W*(1+growW*lift), r.H*(1+growH*lift)
	ui.Box(c.Key(key)).Absolute().Left(r.X-(w-r.W)/2).Top(r.Y-(h-r.H)/2).Size(w, h).Radius(h/2).PassThrough().
		Shadow(0, 5*lift, 16*lift, -2, ui.RGBA(0, 0, 0, 0.16*lift)).
		Material(barGlass{dark: a.pal.dark, clear: 1, bend: 0.18, surface: true}).Opacity(smoothstep(0.05, 0.45, lift))
}

// liquidOK reports whether highlights may rise into lenses: with full
// motion, and glass, as not saving power.
func (a *app) liquidOK() bool {
	return a.motion == motionFull && a.settings.glassChoice(glassMenu) == glassLiquid && !a.settings.PowerSaver && !a.opaqueGlass
}

func popupContentShown(k float32, open bool) float32 {
	if open {
		return smoothstep(.2, .85, k)
	}
	return smoothstep(.45, .9, k)
}

// rememberDialogTrigger is called by controls that may open a dialog.
func (a *app) rememberDialogTrigger(el ui.Element) {
	a.mk.source, a.mk.sourceAt = el.Bounds(), time.Now()
}
