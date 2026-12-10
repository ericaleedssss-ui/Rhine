package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Mini mode temporarily replaces the main window.
type miniMode struct {
	active bool
	flight *miniFlight
	fold   *miniFold
}

type miniFold struct {
	ready bool
}

func (m miniMode) present() bool {
	return m.active && (m.flight == nil || !m.flight.landed.IsZero())
}

func (n *notch) enabled() bool {
	if n.edge {
		return n.a.mini.present()
	}
	return n.a.settings.Notch || n.a.mini.present()
}

// onShowMini stands in for the window switch in input tests.
var onShowMini func(*app)

func (a *app) toggleMini() {
	if m := a.mini.flight; m != nil && !m.toMini {
		return
	}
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
	}
	a.mini.active = true
	if !automationQuiet() && a.win.IsVisible() && !a.win.IsMinimized() && a.startMiniFlight(true) {
		a.hideMainForMini()
		return
	}
	a.landMini()
}

func (a *app) hideMainForMini() {
	if a.win.IsVisible() {
		a.closePrivateMessages()
		a.win.Hide()
	}
}

func (a *app) landMini() {
	n := a.notch
	n.closeIslandOutputs()
	n.open, n.wakeAt = false, time.Time{}
	// Give the capsule time to land before a pointer already over it can open it.
	n.returnUntil = time.Now().Add(200 * time.Millisecond)
	n.setEnabled(true)
	if n.win != nil && n.win.IsVisible() {
		n.win.Invalidate()
		a.hideMainForMini()
	} else {
		// A failed native window switch must not strand the user.
		a.mini.active = false
		n.setEnabled(n.enabled())
		if !a.win.IsVisible() {
			a.win.ShowInactive()
		}
	}
}

func (a *app) closeMini() {
	if !a.mini.active || a.mini.fold != nil {
		return
	}
	n := a.notch
	if a.canFlyBack() && (n.open || n.sheet != islandNoSheet) {
		fold := &miniFold{}
		a.mini.fold = fold
		n.closeIslandOutputs()
		n.open, n.wakeAt = false, time.Time{}
		if n.dock.slot.parent != 0 {
			n.beginDockCollapse()
		}
		n.win.Invalidate()
		// A suspended renderer must not prevent the main window from returning.
		a.finishMiniFoldAfter(fold, 850*time.Millisecond)
		return
	}
	a.finishMiniReturn()
}

func (a *app) canFlyBack() bool {
	n := a.notch
	return a.mini.present() && n.edge && n.win != nil && n.win.IsVisible() &&
		a.motion != motionOff && !a.nowPlaying && !a.win.IsMinimized() && !automationQuiet()
}

func (a *app) finishMiniFoldAfter(fold *miniFold, delay time.Duration) {
	time.AfterFunc(delay, func() {
		mygo.RunOnMain(func() {
			if a.mini.fold == fold && !a.quitting {
				a.finishMiniReturn()
			}
		})
	})
}

func (a *app) finishMiniReturn() {
	n := a.notch
	animate := a.canFlyBack()
	a.mini.fold = nil
	a.stopMiniFlight()
	a.mini.active = false
	n.returnUntil = time.Time{}
	if animate && a.startMiniFlight(false) {
		return
	}
	n.setEnabled(n.enabled())
	if automationQuiet() {
		a.win.ShowInactive()
	} else {
		a.showMainWindow()
	}
}

const miniFlightTime = 460 * time.Millisecond
const miniFlightHandoff = 65 * time.Millisecond
const miniReturnHandoff = 40 * time.Millisecond

// Only the traveling silhouette uses a transient flyout. The destination is
// always the existing notch window (including a player seated in the taskbar).
type miniFlight struct {
	win       *mygo.Window
	toMini    bool
	box, disc [2]ui.Rect
	corner    [2]float32
	at        time.Time
	duration  time.Duration
	landed    time.Time
	departed  bool
	mainShown bool
	barShown  bool
	done      bool
}

func (n *notch) miniFlightCapsule(toMini bool) (box, disc ui.Rect, radius float32) {
	display := n.resolveIslandDisplay()
	z := n.islandZoomFor(display)
	w, h := n.islandWidth()*z, islandMiniH*z
	inset, discSize := 6*z, 32*z
	x, y := n.screenX, n.screenY
	if toMini {
		x, y = n.floatingIslandOrigin(display.WorkArea, w, h)
	}
	if slot := n.dock.slot; slot.parent != 0 {
		w, h = slot.size()
		inset = min(5*z, h/4)
		discSize = h - 2*inset
		x = float32(slot.box.Min.X+slot.box.Dx()/2)/slot.scale() - n.winW/2
		y = float32(slot.box.Min.Y) / slot.scale()
	}
	box = ui.Rect{X: x + (n.winW-w)/2, Y: y, W: w, H: h}
	disc = ui.Rect{X: box.X + inset, Y: box.Y + inset, W: discSize, H: discSize}
	return box, disc, h / 2
}

func (a *app) startMiniFlight(toMini bool) bool {
	n := a.notch
	if !n.edge || n.dragStart != nil || n.returnMove != nil || n.dock.move != nil || a.motion == motionOff || a.tray == nil || a.mini.flight != nil || a.barBox.W <= 0 {
		return false
	}
	cb := a.win.ContentBounds()
	onScreen := func(r ui.Rect) ui.Rect {
		r.X += float32(cb.X)
		r.Y += float32(cb.Y)
		return r
	}
	bar, cover := onScreen(a.barBox), onScreen(a.barSpot.cover)
	box, disc, radius := n.miniFlightCapsule(toMini)
	left := int(math.Floor(float64(min(bar.X, box.X)))) - 8
	top := int(math.Floor(float64(min(bar.Y, box.Y)))) - 8
	w := int(math.Ceil(float64(max(bar.X+bar.W, box.X+box.W)))) + 8 - left
	h := int(math.Ceil(float64(max(bar.Y+bar.H, box.Y+box.H)))) + 8 - top
	in := func(r ui.Rect) ui.Rect {
		r.X -= float32(left)
		r.Y -= float32(top)
		return r
	}
	duration := miniFlightTime
	if a.motion == motionLite {
		duration = 280 * time.Millisecond
	}
	m := &miniFlight{toMini: toMini, duration: duration, box: [2]ui.Rect{in(bar), in(box)}, disc: [2]ui.Rect{in(cover), in(disc)}, corner: [2]float32{bar.H / 2, radius}}
	a.mini.flight = m
	m.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: w, Height: h, Content: ui.View(func(c *ui.Context) { a.miniFlightView(c, m) })})
	m.win.SetPosition(left, top)
	m.win.SetAlwaysOnTop(true)
	if hwnd := m.win.NativeHandle(); notchUsesAlpha(hwnd) {
		disableNotchWindowFrame(hwnd)
		disableMiniFlightInput(hwnd)
	} else {
		m.win.SetIgnoreMouseEvents(true)
	}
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
	c.Root().Background(ui.Transparent)
	if a.mini.flight != m {
		return
	}
	if m.at.IsZero() {
		m.at = c.Now()
	}
	elapsed := c.Now().Sub(m.at)
	if !m.toMini {
		// Let the overlay present at the capsule's position before removing
		// the native player underneath it.
		elapsed -= miniReturnHandoff
		if elapsed >= 0 && !m.departed {
			m.departed = true
			a.post(func() {
				if a.mini.flight == m {
					a.notch.setEnabled(false)
				}
			})
		}
	}
	t := clamp01(float32(elapsed) / float32(m.duration))
	k := 1 - (1-t)*(1-t)*(1-t)
	fill := float32(1)
	if m.toMini {
		if !m.landed.IsZero() {
			fill = 1 - clamp01(float32(c.Now().Sub(m.landed))/float32(miniFlightHandoff))
		}
	} else {
		k = 1 - k
		fill = 1 - easeRange(t, .8, 1)
		if t >= .55 && !m.mainShown {
			m.mainShown = true
			a.post(func() {
				if a.mini.flight == m {
					a.showMainWindow()
				}
			})
		}
		if t >= .8 && !m.barShown {
			m.barShown = true
			a.win.Invalidate()
		}
	}
	box, disc := lerpRect(m.box[0], m.box[1], k), lerpRect(m.disc[0], m.disc[1], k)
	ui.Box(c.Key("mini-flight")).Absolute().Left(box.X).Top(box.Y).Size(box.W, box.H).Radius(lerp(m.corner[0], m.corner[1], k)).
		Background(a.floatingTint().Alpha(fill)).Border(1, white.Alpha(.16*fill)).PassThrough()
	if tr := a.pl.Current(); tr != nil && disc.W > 0 {
		a.barDisc(c, tr, disc.W, discSmooth).Absolute().Left(disc.X).Top(disc.Y).Opacity(fill).PassThrough()
	}
	if t < 1 || !m.landed.IsZero() && fill > 0 {
		c.AnimationFrame()
	} else if !m.done {
		m.done = true
		a.post(func() {
			if a.mini.flight != m {
				return
			}
			if m.toMini && m.landed.IsZero() {
				m.landed = time.Now()
				a.landMini()
				m.done = false
				m.win.Invalidate()
				return
			}
			a.stopMiniFlight()
		})
	}
}
