package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Mini mode temporarily replaces the main window. The saved Notch preference
// independently controls whether the same player also appears with main open.
type miniMode struct {
	active bool
	flight *miniFlight
}

func (m miniMode) present() bool { return m.active && m.flight == nil }

func (n *notch) enabled() bool { return n.a.settings.Notch || n.a.mini.present() }

// onShowMini stands in for the window switch in input tests.
var onShowMini func(*app)

func (a *app) toggleMini() {
	if a.mini.active {
		a.closeMini()
	} else {
		a.showMini()
	}
}

func (a *app) showMini() {
	if onShowMini != nil {
		onShowMini(a)
		return
	}
	n := a.notch
	if a.win == nil || n == nil || !n.nativeReady || a.mini.active {
		return
	}
	if a.mini.flight != nil {
		a.stopMiniFlight()
		a.win.SetOpacity(1)
	}
	a.mini.active = true
	if !automationQuiet() && a.win.IsVisible() && !a.win.IsMinimized() && a.startMiniFlight(true) {
		return
	}
	a.landMini()
}

func (a *app) landMini() {
	n := a.notch
	n.closeIslandOutputs()
	// Let the user reach the window before normal hover-to-collapse resumes.
	n.returnUntil = time.Now().Add(1300 * time.Millisecond)
	if !n.open && n.dock.slot.parent != 0 {
		n.open = true
		if !n.beginDockExpand() {
			n.open = false
		}
	} else {
		n.open = true
		if n.win != nil && n.dock.slot.parent == 0 {
			n.place()
		}
	}
	n.setEnabled(true)
	if n.win != nil && n.win.IsVisible() {
		n.win.Invalidate()
		a.win.Hide()
	} else {
		// A failed native window switch must not strand the user.
		a.mini.active = false
		n.setEnabled(n.enabled())
	}
	a.win.SetOpacity(1)
}

func (a *app) closeMini() {
	if !a.mini.active {
		return
	}
	n := a.notch
	incoming := a.mini.flight != nil
	a.stopMiniFlight()
	a.mini.active = false
	// A background player may stay visible, so don't make a second copy of it
	// fly to the bar. Never fade the native DirectComposition HWND itself.
	animate := !incoming && !n.enabled() && n.open && n.sheet == islandNoSheet &&
		n.win != nil && n.win.IsVisible() && !a.win.IsMinimized() && !automationQuiet() && a.startMiniFlight(false)
	n.returnUntil = time.Time{}
	n.setEnabled(n.enabled())
	if animate {
		a.win.SetOpacity(0)
	} else {
		a.win.SetOpacity(1)
	}
	if automationQuiet() {
		a.win.ShowInactive()
	} else {
		a.showMainWindow()
	}
}

const miniFlightTime = 460 * time.Millisecond

// Only the traveling silhouette uses a transient flyout. The destination is
// always the existing notch window (including a player seated in the taskbar).
type miniFlight struct {
	win       *mygo.Window
	toMini    bool
	box, disc [2]ui.Rect
	corner    [2]float32
	at        time.Time
	done      bool
}

func (n *notch) miniFlightTarget() (box, disc ui.Rect, radius float32) {
	display := n.resolveIslandDisplay()
	z := n.islandZoomFor(display)
	x, y := n.floatingIslandOrigin(display.WorkArea, islandOpenW*z, islandOpenH*z)
	wasOpen, sheet := n.open, n.sheet
	if slot := n.dock.slot; slot.parent != 0 {
		n.open, n.sheet = true, islandNoSheet
		x, y = n.dockCoordinates(slot)
		n.open, n.sheet = wasOpen, sheet
	}
	box = ui.Rect{X: x + (n.winW-islandOpenW*z)/2, Y: y, W: islandOpenW * z, H: islandOpenH * z}
	disc = ui.Rect{X: box.X + (cinemaPadX+3)*z, Y: box.Y + (cinemaPadTop+3)*z, W: 24 * z, H: 24 * z}
	return box, disc, islandOpenR * z
}

func (a *app) startMiniFlight(toMini bool) bool {
	n := a.notch
	if !n.edge || n.dragStart != nil || n.returnMove != nil || n.dock.move != nil || a.motion != motionFull || a.tray == nil || a.mini.flight != nil || a.barBox.W <= 0 {
		return false
	}
	cb := a.win.ContentBounds()
	onScreen := func(r ui.Rect) ui.Rect {
		r.X += float32(cb.X)
		r.Y += float32(cb.Y)
		return r
	}
	bar, cover := onScreen(a.barBox), onScreen(a.barSpot.cover)
	box, disc, radius := n.miniFlightTarget()
	left := int(math.Floor(float64(min(bar.X, box.X)))) - 8
	top := int(math.Floor(float64(min(bar.Y, box.Y)))) - 8
	w := int(math.Ceil(float64(max(bar.X+bar.W, box.X+box.W)))) + 8 - left
	h := int(math.Ceil(float64(max(bar.Y+bar.H, box.Y+box.H)))) + 8 - top
	in := func(r ui.Rect) ui.Rect {
		r.X -= float32(left)
		r.Y -= float32(top)
		return r
	}
	m := &miniFlight{toMini: toMini, box: [2]ui.Rect{in(bar), in(box)}, disc: [2]ui.Rect{in(cover), in(disc)}, corner: [2]float32{bar.H / 2, radius}}
	a.mini.flight = m
	m.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: w, Height: h, Content: ui.View(func(c *ui.Context) { a.miniFlightView(c, m) })})
	m.win.SetPosition(left, top)
	m.win.SetAlwaysOnTop(true)
	m.win.SetIgnoreMouseEvents(true)
	m.win.ShowInactive()
	return true
}

func (a *app) stopMiniFlight() {
	if m := a.mini.flight; m != nil {
		a.mini.flight = nil
		m.win.Hide()
		m.win.Destroy()
	}
}

func (a *app) miniFlightView(c *ui.Context, m *miniFlight) {
	if a.mini.flight != m {
		return
	}
	if m.at.IsZero() {
		m.at = c.Now()
	}
	t := clamp01(float32(c.Now().Sub(m.at)) / float32(miniFlightTime))
	k := 1 - (1-t)*(1-t)*(1-t)
	fill := float32(1)
	if m.toMini {
		a.win.SetOpacity(float64(1 - easeRange(t, 0, .75)))
	} else {
		a.win.SetOpacity(float64(easeRange(t, .2, .8)))
		k = 1 - k
		fill = 1 - easeRange(t, .55, 1)
	}
	box, disc := lerpRect(m.box[0], m.box[1], k), lerpRect(m.disc[0], m.disc[1], k)
	ui.Box(c.Key("mini-flight")).Absolute().Left(box.X).Top(box.Y).Size(box.W, box.H).Radius(lerp(m.corner[0], m.corner[1], k)).
		Background(a.floatingTint().Alpha(fill)).Border(1, white.Alpha(.16*fill)).PassThrough()
	if tr := a.pl.Current(); tr != nil && disc.W > 0 {
		a.barDisc(c, tr, disc.W, discSmooth).Absolute().Left(disc.X).Top(disc.Y).Opacity(fill).PassThrough()
	}
	if t < 1 {
		c.AnimationFrame()
	} else if !m.done {
		m.done = true
		a.post(func() {
			if a.mini.flight != m {
				return
			}
			a.stopMiniFlight()
			if m.toMini {
				a.landMini()
			} else {
				a.win.SetOpacity(1)
			}
		})
	}
}
