package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	sideNarrow   = 72
	sideWide     = 272
	sideIconAxis = 36
	sideTextAxis = 64
	sideRowInset = 6
	sideBodyGap  = 10
	sideMast     = 84
	sideFoot     = 78
	sideLeave    = 260 * time.Millisecond
	sideHold     = time.Second
	sideQuiet    = 700 * time.Millisecond
)

// sideTravel is reversible: the width, clipping and text all read the same
// clock, so a reversal doesn't restart individual rows or reflow the list.
type sideTravel struct {
	at    time.Time
	from  time.Duration
	to    time.Duration
	limit time.Duration
}

func (s *sideTravel) position(now time.Time) time.Duration {
	v := s.to
	if !s.at.IsZero() && now.Sub(s.at) < absSideTime(s.to-s.from) {
		d := max(0, now.Sub(s.at))
		if s.to < s.from {
			d = -d
		}
		v = s.from + d
	}
	return v
}

func (s *sideTravel) value(now time.Time, target, snap bool, limit time.Duration) (time.Duration, bool) {
	v := s.position(now)
	to := time.Duration(0)
	if target {
		to = limit
	}
	if snap || target && s.limit != limit && v == s.limit && s.to == s.limit && s.limit != 0 {
		v = to
	}
	if s.to != to || snap {
		s.at, s.from, s.to = now, v, to
	}
	s.limit = limit
	return v, v != to
}

func absSideTime(t time.Duration) time.Duration {
	if t < 0 {
		return -t
	}
	return t
}

func sideFraction(t, delay, duration time.Duration) float32 {
	return clamp01(float32(t-delay) / float32(duration))
}

var (
	sideEase   = ui.CubicBezier(.32, .72, .24, 1)
	sideSpring = ui.CubicBezier(.3, 1.18, .5, 1)
)

type sideHoverRow struct {
	key          any
	label, count string
	y            float32
}

type collectionSideState struct {
	showAllGroup   string
	ticket         sideTicketState
	weather        sideWeatherState
	covers         sideCoverState
	fullList       ui.ListState
	wasAll         bool
	nav            sideNavState
	meter          barState
	resizing       bool
	dragWidth      float32
	railWidth      float32
	pinLayoutReady bool
	pinLayout      float32

	page                                               route
	started                                            bool
	open                                               bool
	expand                                             sideTravel
	wheel, hasSelection, wasExpanded                   bool
	seen                                               map[any]bool
	row                                                any
	rowAt, brandAt, gapAt, movedAt, quietUntil, leftAt time.Time
	x, y, gapX, gapY                                   float32
	inside, tip                                        bool
}

func (s *collectionSideState) resetHover() {
	s.row, s.tip = nil, false
	s.rowAt, s.brandAt, s.gapAt, s.movedAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
	clear(s.seen)
}

func (a *app) sideTogglePin(now time.Time) {
	a.settings.SidebarPinned = !a.settings.SidebarPinned
	s := &a.collectionSide
	s.open = false
	if !a.settings.SidebarPinned {
		s.quietUntil = now.Add(sideQuiet)
	}
	s.resetHover()
	a.changed()
}

func (a *app) sideBrandAction(now time.Time) {
	s := &a.collectionSide
	switch {
	case s.open || a.settings.SidebarPinned:
		a.sideTogglePin(now)
	default:
		s.open = true
		s.resetHover()
	}
}

// collectionSideWidth returns the expanded width in unscaled units. The
// collapsed width stays fixed; only the expanded body follows this width.
func (a *app) collectionSideWidth(w float32) float32 {
	s := &a.collectionSide
	width := float32(a.settings.CollectionSidebarWidth)
	if s.resizing {
		width = s.dragWidth
	} else if width <= 0 {
		width = sideWide
	}
	return clampCollectionSideWidth(width, w)
}

func clampCollectionSideWidth(width, w float32) float32 {
	most := max(sidebarMin, min(sidebarMax, w-pageMin-sideBodyGap))
	return max(sidebarMin, min(width, most))
}

// collectionSideResize is built only on the fully open board. The same
// width drives the clip and (when pinned) the page reserve. Store it only
// after the drag, so resizing does not write settings on each mouse move.
func (a *app) collectionSideResize(c *ui.Context, w float32) {
	s := &a.collectionSide
	edge := ui.Box(c.Key("collection-sidebar-resize")).Absolute().Right(0).Top(12).Bottom(12).
		Width(7).Cursor(ui.CursorResizeEW).Label("调整侧边栏宽度")
	if edge.DoubleClicked() {
		s.resizing = false
		a.saveCollectionSideWidth(0)
		c.AnimationFrame()
		return
	}
	if dx, _, moved := edge.Dragged(); moved && dx != 0 {
		width := a.collectionSideWidth(w)
		s.resizing = true
		s.dragWidth = clampCollectionSideWidth(width+dx, w)
		if s.dragWidth != width {
			c.AnimationFrame()
		}
	} else if s.resizing && !edge.Pressed() {
		s.resizing = false
		a.saveCollectionSideWidth(int(math.Round(float64(s.dragWidth))))
		c.AnimationFrame()
	}
	if edge.Hovered() || s.resizing {
		edge.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y + 8, W: 1, H: max(0, r.H-16)}, a.sideInk().Alpha(.18), .5)
		})
	}
}

func (a *app) saveCollectionSideWidth(width int) {
	if a.settings.CollectionSidebarWidth == width {
		return
	}
	a.settings.CollectionSidebarWidth = width
	if err := a.settings.save(); err != nil {
		a.toast = "设置保存失败：" + err.Error()
	}
}

func (a *app) updateSidePinLayout(main ui.Element) {
	s := &a.collectionSide
	target := b2f(a.settings.SidebarPinned)
	if a.motion == motionOff || a.settings.PowerSaver {
		s.pinLayout = main.Jump("sidebar-pin", target)
	} else {
		s.pinLayout = main.AnimateTo("sidebar-pin", target, ui.Animation{Duration: sideSubpageSlide, Ease: sideTicketEase})
	}
	s.pinLayoutReady = true
}

func (a *app) sidePinProgress() float32 {
	if a.collectionSide.pinLayoutReady {
		return a.collectionSide.pinLayout
	}
	return b2f(a.settings.SidebarPinned)
}

func (a *app) sideBodyInset(w float32) float32 {
	return lerp(sideNarrow, a.collectionSideWidth(w), a.sidePinProgress()) + sideBodyGap
}

func (a *app) sidePinInMotion() bool {
	f := a.collectionSide.nav.frame
	return a.sidePinProgress() != b2f(a.settings.SidebarPinned) || f.pinTakeover && f.flight
}

func (a *app) sideObserve(c *ui.Context, u, x, y float32, inside, brand bool, row sideHoverRow, wheel, clicked bool) {
	s := &a.collectionSide
	now := c.Now()
	due := func(at time.Time, d time.Duration) bool {
		if at.IsZero() {
			return false
		}
		if left := at.Add(d).Sub(now); left > 0 {
			c.After(left)
			return false
		}
		return true
	}
	if clicked {
		s.quietUntil = now.Add(sideQuiet)
		s.resetHover()
	}
	if inside {
		s.leftAt = time.Time{}
	} else {
		if s.inside || s.leftAt.IsZero() && s.open {
			s.leftAt = now
		}
		s.inside = false
		s.resetHover()
		if !a.settings.SidebarPinned && s.open && due(s.leftAt, sideLeave) {
			s.open = false
			c.AnimationFrame()
		}
		return
	}
	enter := !s.inside
	s.inside = true
	if a.settings.SidebarPinned || s.open || now.Before(s.quietUntil) {
		s.resetHover()
		if !a.settings.SidebarPinned && !s.open {
			c.After(s.quietUntil.Sub(now))
		}
		return
	}
	open := func() { s.open = true; s.resetHover(); c.AnimationFrame() }
	if wheel {
		open()
		return
	}
	if brand {
		s.row, s.tip, s.gapAt = nil, false, time.Time{}
		if s.brandAt.IsZero() {
			s.brandAt = now
		}
		if due(s.brandAt, 300*time.Millisecond) {
			open()
		}
		return
	}
	s.brandAt = time.Time{}
	if row.key != s.row {
		if s.row != nil {
			d := now.Sub(s.rowAt)
			if d > 450*time.Millisecond {
				clear(s.seen)
			} else if d >= 40*time.Millisecond {
				if s.seen == nil {
					s.seen = make(map[any]bool)
				}
				s.seen[s.row] = true
			}
		}
		s.row, s.rowAt = row.key, now
		if len(s.seen) >= 4 {
			open()
			return
		}
	}
	if s.row != nil {
		s.gapAt = time.Time{}
		if due(s.rowAt, sideHold) {
			open()
			return
		}
		if !s.tip && due(s.rowAt, 110*time.Millisecond) {
			s.tip = true
		}
	} else {
		s.tip = false
		dist := func(dx, dy float32) float32 { return float32(math.Hypot(float64(dx), float64(dy))) / u }
		d := dist(x-s.x, y-s.y)
		if enter || s.movedAt.IsZero() || d > 0 {
			if dist(x-s.gapX, y-s.gapY) > 4 {
				s.gapAt = time.Time{}
			}
			ms := max(1, float32(now.Sub(s.movedAt))/float32(time.Millisecond))
			if enter || s.movedAt.IsZero() || d/ms < .15 {
				if s.gapAt.IsZero() {
					s.gapAt, s.gapX, s.gapY = now, x, y
				}
			}
			s.movedAt, s.x, s.y = now, x, y
		}
		if s.gapAt.IsZero() {
			// A fast move into a gap still becomes a dwell if the mouse stops.
			if due(s.movedAt, 16*time.Millisecond) {
				s.gapAt, s.gapX, s.gapY = now, x, y
			} else {
				return
			}
		}
		if due(s.gapAt, 420*time.Millisecond) {
			open()
			return
		}
	}
	if s.row != nil {
		s.movedAt, s.x, s.y = now, x, y
	}
}
