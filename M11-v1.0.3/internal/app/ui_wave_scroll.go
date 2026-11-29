package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

const (
	waveScrollIdle       = 1100 * time.Millisecond
	waveScrollScrollIdle = waveScrollIdle + 160*time.Millisecond
	waveScrollEnter      = 340 * time.Millisecond
	waveScrollExit       = 300 * time.Millisecond
	waveScrollBars       = 34
	waveScrollInset      = 14
	waveScrollProximity  = 96
)

type waveScrollState struct {
	y, grab  float32
	until    time.Time
	dragging bool
	hovered  bool
	upward   bool
	paint    waveKeyPaint
}

func (a *app) waveScrollColor() ui.Color {
	if a.route.page == pageHome {
		return homeOrange
	}
	return a.pal.accent
}

func (a *app) waveScrollbar(c *ui.Context, scroller ui.Element, scroll *ui.ScrollState, top, bottom float32) {
	_, u, _ := homeMeasures(c)
	home := a.route.page == pageHome
	isList := scroll == &a.listScroll
	reduceMotion := c.Preferences().ReduceMotion || a.motion == motionOff
	scroller.TrackScroll(scroll).ScrollbarInsets(top, -24*u, bottom, 0)
	if home && scroll == &a.pageScroll {
		a.observeHomeScroll(c)
	}
	edge := ui.Local(scroller, "wave-scroll", func() waveScrollState { return waveScrollState{y: scroll.Y} })
	wheel := func(ev ui.InputEvent) bool {
		if a.dismissMenuOnInput(ev) {
			return true
		}
		if ev.Kind != ui.InputScroll || ev.DY == 0 || ev.Mods&(ui.Shift|ui.Ctrl) != 0 {
			return false
		}
		if scroll.MaxY > 0 {
			if a.menu.open && a.menu.sourceID != 0 {
				a.menu.open, a.menu.sub = false, nil
			}
			edge.until = ev.Time.Add(waveScrollScrollIdle)
			c.Invalidate()
		}
		return home && a.homeWheel(ev, u, reduceMotion)
	}
	scroller.HandleInput(wheel)

	viewport := scroller.LayoutBounds()
	if viewport.H == 0 {
		c.AnimationFrame()
		return
	}
	if scroll.MaxY <= .5 {
		edge.y, edge.dragging, edge.hovered = scroll.Y, false, false
		edge.until, edge.upward, edge.paint = time.Time{}, false, waveKeyPaint{}
		return
	}
	now := c.Now()
	if scroll.Y != edge.y {
		edge.upward = scroll.Y < edge.y
		edge.y, edge.until = scroll.Y, now.Add(waveScrollScrollIdle)
	}

	height := min(viewport.H, min(310, max(220, viewport.H*.33)))
	inset := waveScrollInset * u
	travel := max(1, height-2*inset)
	fraction := clamp01(scroll.Y / scroll.MaxY)
	ink := a.waveScrollColor()
	pointerX, pointerY, inside := scroller.PointerPosition()
	near := inside && pointerX >= viewport.W-waveScrollProximity*u &&
		pointerY >= top && pointerY <= viewport.H-bottom && scroller.Hovered()
	scroller.Children(func() {
		bar := ui.Box(c.Key("wave-scrollbar")).Absolute().Top((viewport.H - height) / 2).Height(height).Right(0).Width(46 * u).
			Focusable().FocusRing(false).Role(ui.RoleScroll).Label("页面滚动条")
		over := bar.Hovered()
		hovered := near || over
		if edge.hovered && !hovered {
			edge.until = now.Add(waveScrollIdle)
		}
		edge.hovered = hovered
		awake := now.Before(edge.until)
		if awake && !hovered {
			c.After(edge.until.Sub(now))
		}
		engaged := over || bar.FocusVisible() || edge.dragging
		shown := awake || hovered || engaged
		visibility := b2f(shown)
		if reduceMotion {
			bar.Jump("visibility", visibility)
		} else {
			duration := waveScrollExit
			if shown {
				duration = waveScrollEnter
			}
			visibility = bar.AnimateTo("visibility", visibility, ui.Animation{Duration: duration, Ease: ui.Linear})
		}
		if !shown && visibility <= 0 {
			bar.PassThrough()
		} else {
			bar.Cursor(ui.CursorPointer)
		}

		position := fraction
		if reduceMotion || edge.dragging || visibility == 0 {
			bar.Jump("position", fraction)
		} else {
			position = clamp01(bar.Spring("position", fraction, ui.SpringOptions{Stiffness: 210, Damping: 27}))
		}
		velocity := bar.Velocity("position")
		mark := float32(math.Round(float64(position*(waveScrollBars-1)))) / (waveScrollBars - 1)
		markY := inset + mark*travel
		if edge.dragging {
			bar.Cursor(ui.CursorResizeNS)
		}
		bar.HandleInput(func(ev ui.InputEvent) bool {
			seek := func(y float32) {
				c.Invalidate()
				edge.until = ev.Time.Add(waveScrollIdle)
				if home {
					a.homeEdge.wheeling = false
				}
				if isList {
					a.listAim, a.listLocate = 0, -1
				}
				scroll.ScrollTo(scroll.X, min(scroll.MaxY, max(0, y)), homeScrollSnap)
			}
			drag := func(y float32) {
				ratio := clamp01((y - inset - edge.grab) / travel)
				seek(ratio * scroll.MaxY)
				if isList && ratio == 1 {
					a.trackList.ScrollToEnd()
				}
			}
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				edge.dragging, edge.grab = true, 0
				if math.Abs(float64(ev.Y-markY)) <= float64(5*u) {
					edge.grab = ev.Y - (inset + fraction*travel)
				}
				drag(ev.Y)
				return true
			case ui.InputPointerMove:
				if edge.dragging {
					drag(ev.Y)
					return true
				}
			case ui.InputPointerUp:
				if edge.dragging && ev.Button == 0 {
					edge.dragging = false
					edge.until = ev.Time.Add(waveScrollIdle)
					c.Invalidate()
					return true
				}
			case ui.InputKeyDown:
				y := scroll.Y
				switch ev.Key {
				case ui.KeyUp:
					y -= 60 * u
				case ui.KeyDown:
					y += 60 * u
				case ui.KeyPageUp:
					y -= viewport.H * .85
				case ui.KeyPageDown:
					y += viewport.H * .85
				case ui.KeyHome:
					y = 0
				case ui.KeyEnd:
					y = scroll.MaxY
					if isList {
						a.trackList.ScrollToEnd()
					}
				default:
					return false
				}
				seek(y)
				return true
			case ui.InputScroll:
				return wheel(ev)
			}
			return false
		})
		if visibility <= 0 {
			edge.paint = waveKeyPaint{}
			return
		}

		hover := float32(-1)
		if over && !edge.dragging {
			_, y, _ := bar.PointerPosition()
			hover = clamp01((y-inset)/travel) * (waveScrollBars - 1)
		}
		frame := waveKeyFrame{
			unit: u, progress: position, velocity: velocity, visibility: visibility,
			hover: hover, upward: edge.upward, motion: !reduceMotion,
			accent: ink, passed: a.pal.text, unpassed: a.pal.text.Mix(a.pal.muted, .25),
		}
		surface := a.pal.bg
		audio := !reduceMotion && !a.settings.PowerSaver && a.motion == motionFull
		bar.Draw(func(p *ui.Painter, bounds ui.Rect) {
			var levels [player.Bands]float32
			live := false
			if audio {
				levels, live = a.pl.Levels()
			}
			edge.paint.draw(p, bounds, frame, levels, live)
		})
		if engaged {
			bar.Children(func() {
				// Match the painter's inset at both ends of the same track.
				ui.Box(c.Key("wave-percent")).Absolute().Right(45*u).TopPercent(mark*100).
					Margin(inset*(1-2*mark)-12*u, 0, 0, 0).Size(44*u, 24*u).
					Center().Radius(8*u).Background(surface).Border(.5, a.pal.text.Alpha(.15)).Opacity(visibility).
					PassThrough().Children(func() {
					ui.Textf(c, "%d%%", int(fraction*100+.5)).FontSize(11 * u).FontFeatures("tnum").TextColor(a.pal.text)
				})
			})
		}
	})
}
