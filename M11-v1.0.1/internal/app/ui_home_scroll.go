// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
)

// MyGo uses a spring for a zero-duration animation. Settle direct input on the next frame.
var homeScrollSnap = ui.Animation{Duration: time.Nanosecond, Ease: ui.Linear}

const homeScrollSettle = 110 * time.Millisecond

type homeEdgeState struct {
	destination float32
	wheeling    bool
	observedY   float32
	quietAt     time.Time
}

func (a *app) homeScrollActive(c *ui.Context) bool {
	return a.route.page == pageHome && (a.pageScroll.Scrolling() || c.Now().Before(a.homeEdge.quietAt))
}

func (a *app) observeHomeScroll(c *ui.Context) {
	edge, now := &a.homeEdge, c.Now()
	if y := a.pageScroll.Y; y != edge.observedY {
		edge.observedY = y
		edge.quietAt = now.Add(homeScrollSettle)
	}
	if wait := edge.quietAt.Sub(now); wait > 0 {
		c.After(wait)
	}
}

// MyGo reports discrete wheel input in native line units converted to DIPs.
var homeWindowsNotch = func() float32 { return 99 }

func homeNotchDIPs() float32 {
	switch runtime.GOOS {
	case "windows":
		return homeWindowsNotch()
	case "darwin":
		return 40
	default:
		return 50
	}
}

func (a *app) homeWheel(ev ui.InputEvent, u float32, reduceMotion bool) bool {
	if ev.Kind != ui.InputScroll || ev.DY == 0 || ev.Mods&(ui.Shift|ui.Ctrl) != 0 {
		return false
	}
	s, edge := &a.pageScroll, &a.homeEdge
	if ev.DY < 0 && s.Y > 0 || ev.DY > 0 && s.Y < s.MaxY {
		edge.quietAt = ev.Time.Add(homeScrollSettle)
	}
	if ev.Precise {
		edge.wheeling = false
		return false
	}
	base := s.Y
	if edge.wheeling && s.Scrolling() {
		base = edge.destination
	}
	// Rhine: only a discrete wheel uses HomePageB's 76u step.
	edge.destination = min(s.MaxY, max(0, base+ev.DY/homeNotchDIPs()*76*u))
	edge.wheeling = true
	if edge.destination == s.Y && !s.Scrolling() {
		return true
	}
	animation := homeScrollSnap
	if !reduceMotion && a.motion != motionOff {
		animation = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	}
	s.ScrollTo(s.X, edge.destination, animation)
	return true
}
