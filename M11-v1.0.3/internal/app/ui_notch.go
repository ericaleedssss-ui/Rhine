package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// notch is the quick player around the camera housing at the top of the
// screen: black like the housing, it grows out of it as music plays (the
// cover on the left, the music's levels on the right) and opens into the
// player under the pointer. On a display without a notch it hangs from the
// top of the screen all the same.
type notch struct {
	a   *app
	win *mygo.Window

	w0, h0             float32 // the housing's size
	real               bool    // the display has one: else the notch hides until wanted
	winW, winH         float32
	screenX            float32 // the window's left on the screen
	screenY            float32
	nativeReady        bool // the app loop can create the window on demand
	edgeAlpha          bool // the Windows compositor preserves per-pixel alpha
	currentPos         *islandPosition
	returnMove         *islandReturnMove
	dragStart          *islandDrag
	dock               islandDockState
	sheet              islandSheet
	outputDevices      []audio.Output
	opticsDirty        string
	wakeAt             time.Time
	floatBackdrop      islandBackdrop
	dockBackdrop       islandBackdrop
	openBackdrop       islandBackdrop
	dragBackdrop       islandBackdrop
	backdropGen        uint64
	islandDisplay      mygo.Display
	returnUntil        time.Time
	edgeWidth          float32 // room for the capsule on the current display
	edge               bool    // Windows opens a standalone panel from the top edge
	triggerY           float32 // physical edge, above the work area with a top taskbar
	hideAt             time.Time
	backingX, backingY float32      // logical pill offset from monitor-clamped HWND
	region             notchOutline // last native outline in device pixels

	open       bool // the pointer is over it: it shows the player
	hello      bool // it shows itself, turned off, with a way to keep it
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // clicks pass through to what is under the window
	watched    bool   // the pointer's moves poll
	unwatch    func() // stops them polling, nil while they don't
	active     bool   // the app is active, when they go unseen over the menu bar
	polling    bool   // a poll is due

	bars   barState
	scrub  scrubState
	island islandState
}

type notchOutline struct{ left, top, right, bottom, diameter int32 }

const (
	notchOpenW          = 468
	notchIdleW          = 330
	notchHelloW         = 340
	notchEdgeBackground = "#0c0c0f"
)

// The Windows player needs the tray's composed flyout before it is created.
func (a *app) initNotch() {
	a.applyTray()
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		a.notch = newNotch(a)
	}
}

func newNotch(a *app) *notch {
	n := &notch{a: a, edge: runtime.GOOS == "windows", nativeReady: true}
	n.measure()
	n.winW, n.winH = notchOpenW+60, 240
	if n.edge {
		n.winW = islandWindowW
		n.winH = islandWindowH
	}
	mygo.Screen.OnDisplaysChanged(func() {
		if n.win == nil {
			return
		}
		n.measure()
		n.clearIslandFloatingBackdrop()
		if n.dragStart != nil {
			n.dragStart.barChecked = time.Time{}
			n.setDockPreview(islandDockSlot{})
		}
		if n.dock.slot.parent != 0 {
			if !n.clearDock() {
				return
			}
			n.win.Invalidate()
			n.dock.layout = islandDockLayout{}
		}
		n.place()
		if n.edge {
			n.poll()
		}
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	})
	// The pointer's moves wake the notch: it polls only while one may
	// soon open or close it, and costs nothing at rest.
	n.active = true
	mygo.App.OnDidBecomeActive(func() { n.active = true; n.poll() })
	mygo.App.OnDidResignActive(func() { n.active = false })
	if !n.edge || n.enabled() {
		n.createWindow()
	}
	return n
}

func (n *notch) createWindow() {
	a := n.a
	if n.edge && n.enabled() && a.settings.NotchPinOpen && !n.hello && !a.mini.present() {
		n.open = true
	}
	n.place()
	background := ""
	if n.edge {
		background = notchEdgeBackground
	}
	if n.edge && a.tray != nil {
		n.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: int(n.winW), Height: int(n.winH), Content: ui.View(n.view)})
		n.edgeAlpha = notchUsesAlpha(n.win.NativeHandle())
	} else {
		n.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           mygo.App.Name() + "迷你播放器",
			Panel:           true,
			Hidden:          true,
			Frameless:       true,
			Transparent:     !n.edge,
			BackgroundColor: background,
			DisableShadow:   true,
			DisableResize:   true,
			X:               int(n.screenX),
			Y:               int(n.screenY),
			Width:           int(n.winW),
			Height:          int(n.winH),
			Content:         ui.View(n.view),
		})
	}
	if n.edge {
		n.place()
		disableNotchWindowFrame(n.win.NativeHandle())
		n.win.SetAlwaysOnTop(true)
	}
	window := n.win
	window.OnClosed(func() {
		if n.win != window || n.dock.slot.parent == 0 {
			return
		}
		// Explorer can destroy its child HWND while rebuilding the taskbar.
		n.win = nil
		n.dock = islandDockState{}
		n.open, n.dragStart, n.region = false, nil, notchOutline{}
		n.sheet, n.wakeAt = islandNoSheet, time.Time{}
		time.AfterFunc(0, func() {
			mygo.RunOnMain(func() {
				if !a.quitting && n.enabled() && n.win == nil {
					n.createWindow()
				}
			})
		})
	})
	// Escape and the like close a panel: this one stays, until the app quits.
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			n.closeIslandOutputs()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.ignorePointer(true)
	n.passing = true
	if n.enabled() && (!n.edge || n.open || n.islandPinned()) {
		n.clipEdgeTarget()
		n.win.ShowInactive()
		if n.edge {
			n.place()
		}
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	}
	n.watch()
	n.poll()
}

// watch follows the pointer's moves while the notch shows, turned on or
// greeting. Otherwise it lets them be: each, anywhere on the screen, would
// wake the app for nothing.
func (n *notch) watch() {
	on := n.enabled() || n.hello
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

// measure finds the housing of the display with the menu bar.
func (n *notch) measure() {
	n.w0, n.h0, n.real = 200, 32, false
	if w, h, ok := notchSize(); ok {
		n.w0, n.h0, n.real = float32(w), float32(h), true
	} else if h := menuBarHeight(); h > 0 {
		// A notch of its own, as high as the menu bar it hangs over.
		n.h0 = float32(h)
	}
	if n.win != nil {
		n.win.Invalidate()
	}
}

// place centers the window at the top of the display with the menu bar,
// where the pointer finds it.
func (n *notch) place() {
	if n.dock.slot.parent != 0 {
		if n.dock.move == nil {
			n.placeDock(n.dock.slot)
		}
		return
	}
	d := n.islandDisplay
	if n.win != nil || d.WorkArea.Width == 0 {
		d = mygo.Screen.PrimaryDisplay()
	}
	n.screenX = float32(d.Bounds.X) + (float32(d.Bounds.Width)-n.winW)/2
	n.screenY = float32(d.Bounds.Y)
	n.triggerY = n.screenY
	if n.edge {
		n.placeIsland(n.resolveIslandDisplay())
	}
}

// Resolve the destination even before the native mini player exists.
func (n *notch) resolveIslandDisplay() mygo.Display {
	if n.dock.slot.parent != 0 {
		return n.dock.slot.display
	}
	if saved := n.islandPosition(); saved != nil && saved.Display != "" {
		for _, display := range mygo.Screen.Displays() {
			if display.Label == saved.Display {
				return display
			}
		}
	}
	if n.win == nil && n.islandDisplay.WorkArea.Width > 0 {
		return n.islandDisplay
	}
	return mygo.Screen.PrimaryDisplay()
}

func (a *app) toggleNotch() { a.setNotchEnabled(!a.settings.Notch) }

func (a *app) setNotchEnabled(on bool) {
	a.settings.Notch = on
	a.changed()
}

// setEnabled applies the setting. On Windows, turning it off releases the flyout renderer.
func (n *notch) setEnabled(on bool) {
	if n.edge {
		if on {
			if n.win != nil {
				n.poll()
			} else if n.nativeReady {
				n.createWindow()
			}
		} else if n.win != nil {
			n.closeIslandOutputs()
			n.open, n.passing, n.dragStart, n.returnMove = false, true, nil, nil
			n.lastInside, n.hideAt, n.returnUntil, n.wakeAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
			n.watch()
			n.clearDock()
			window := n.win
			n.win = nil
			n.dock = islandDockState{}
			n.clearIslandDragBackdrop()
			n.clearIslandFloatingBackdrop()
			n.clearIslandOpenBackdrop()
			n.clearIslandDockBackdrop()
			window.Destroy()
			n.region = notchOutline{}
			n.island = islandState{}
		}
		return
	}
	if n.win == nil {
		return // as in tests
	}
	if on == n.win.IsVisible() {
		n.win.Invalidate()
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.win.Hide()
	n.watch()
}

// greet shows the notch once, as the first song plays, to a listener who
// never turned it on: it grows out of the housing, or the top of a screen
// without one, with the song and a way to keep it, and goes back in.
func (n *notch) greet() {
	s := &n.a.settings
	if runtime.GOOS != "darwin" || n.enabled() || s.NotchGreeted {
		return
	}
	s.NotchGreeted = true
	s.save()
	n.hello = true
	if n.win == nil {
		return // as in tests
	}
	n.win.ShowInactive()
	pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon ends the greeting after d, unless the pointer is on it then.
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye ends the greeting: the notch goes back into the housing and, still
// turned off, hides there.
func (n *notch) bye() {
	n.hello = false
	n.win.Invalidate()
	if n.enabled() {
		return
	}
	n.open = false
	n.passing = true
	n.ignorePointer(true)
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.enabled() {
				n.win.Hide()
				n.watch()
			}
		})
	})
}

// keep turns the notch player on, from its greeting.
func (n *notch) keep() {
	n.hello = false
	n.a.setNotchEnabled(true)
}

// target returns the size the shape goes to.
func (n *notch) target() (w, h float32) {
	if d := n.compactDock(); d.parent != 0 {
		w, h = d.size()
		z := n.islandZoom()
		return w / z, h / z
	}
	if n.edge {
		if n.sheet != islandNoSheet || n.open {
			return islandOpenW, islandOpenH
		}
		if n.islandPinned() || n.dragStart != nil || !n.wakeAt.IsZero() || !n.hideAt.IsZero() {
			return n.islandWidth(), islandMiniH
		}
		return 0, 0
	}
	tr := n.a.pl.Current()
	s := n.a.settings
	switch {
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		return notchOpenW, n.h0 + 178
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// Over a menu bar without a notch, it would hide the menus and
		// icons there: nothing shows until the pointer asks for it.
		return 0, 0
	case tr != nil && s.NotchActivity && n.enabled():
		// Wings just wide enough for the cover and the levels, so they
		// hide no more of the menu bar than they must.
		return n.w0 + 2*max(0, n.h0-12) + 20, n.h0
	default:
		return n.w0, n.h0
	}
}

// cursorPoint is where the pointer is on the screen.
var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// poll follows the pointer, which the window cannot always see: it lets
// clicks through where it draws nothing, and opens while over it.
func (n *notch) poll() {
	if n.a.quitting || !n.enabled() && !n.hello || n.a.mini.active && !n.a.mini.present() {
		return
	}
	now := time.Now()
	if n.dock.slot.parent != 0 {
		n.maintainDock()
	}
	wasOpen := n.open
	inside, changed := n.updatePointer(cursorPoint(), now)
	if n.win != nil && wasOpen != n.open && n.dock.slot.parent != 0 {
		if n.open {
			if !n.beginDockExpand() {
				n.open = false
			}
		} else {
			n.beginDockCollapse()
		}
	}

	pass := !inside || n.edge && !n.open && !n.islandPinned()
	if n.win == nil {
		n.passing = pass
		return // as in tests
	}
	if pass != n.passing {
		n.passing = pass
		n.ignorePointer(pass)
	}
	if n.edge {
		if wasOpen && !n.open && n.dock.slot.parent == 0 {
			n.hideAt = now.Add(islandMorph)
		}
		visible := n.open || n.islandPinned() || n.dragStart != nil || n.returnMove != nil || n.sheet != islandNoSheet || !n.wakeAt.IsZero() || now.Before(n.hideAt)
		if n.dock.slot.parent != 0 {
			visible = !n.dock.hidden || n.open || n.sheet != islandNoSheet || n.dock.move != nil || n.dock.collapsing
		}
		if visible && !n.win.IsVisible() {
			n.clipEdgeTarget()
			n.win.ShowInactive()
			n.place()
		} else if !visible && n.win.IsVisible() {
			n.win.Hide()
		}
		if !visible {
			n.hideAt = time.Time{}
			n.clearIslandFloatingBackdrop()
		}
	}
	if changed {
		if n.edge && n.dragStart == nil && n.islandPosition() != nil && n.dock.slot.parent == 0 {
			n.placeIsland(n.islandDisplay)
		}
		n.win.Invalidate()
	}
	if n.edge {
		n.updateIslandFloatingBackdrop(now)
	}
	n.pollAgain(inside)
}

// The composed window's native region already passes the pointer around it.
// Toggling WS_EX_LAYERED would replace the transparent composition path.
func (n *notch) ignorePointer(pass bool) {
	if !n.edgeAlpha {
		n.win.SetIgnoreMouseEvents(pass)
	}
}

func (n *notch) clipEdgeTarget() {
	if n.edge {
		w, h := n.target()
		z := n.islandZoom()
		radius := n.islandRadius(h)
		x, y := n.islandWindowOrigin()
		n.clipEdgeAt(n.screenX-x, n.screenY-y, w*z, h*z, radius*z, false)
	}
}

func (n *notch) updatePointer(pt mygo.Point, now time.Time) (inside, changed bool) {
	if n.edge {
		return n.updateIslandPointer(pt, now)
	}
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	inside = px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= n.screenY+h+slack
	if !n.edge && !n.real && !n.islandPinned() && !n.open && !n.hello {
		// Without a notch, the pointer pressed against the top edge of
		// the screen, about its middle, opens it.
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py <= n.screenY+1
	}
	enterDelay, leaveDelay := 300*time.Millisecond, 300*time.Millisecond
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// A pointer passing by to the menu bar does not open it: one that
		// rests there does. While it greets it stays as it is, the pointer
		// on its button.
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= enterDelay {
			n.open, changed = true, true
		}
	} else if n.open && now.After(n.returnUntil) && now.Sub(n.lastInside) >= leaveDelay {
		n.open, changed = false, true
	}
	return inside, changed
}

// pollAgain polls again soon while the pointer is over the notch or it is
// open, for the times it rests and leaves; and, more slowly, while the app
// is active, when the pointer's moves outside its windows go unseen, or
// when they are never seen. Otherwise the next move polls.
const islandFloatingRefresh = 240 * time.Millisecond

func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open || !n.hideAt.IsZero() || n.returnMove != nil:
		d = 33 * time.Millisecond
	case n.dock.slot.parent != 0:
		d = 180 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	case n.edge && n.islandPinned() && n.win != nil && n.win.IsVisible() && n.watchesIslandFloatingBackdrop():
		d = islandFloatingRefresh // refresh a parked capsule even while another app is active
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape returns the outline of the housing grown to w×h: straight sides
// that flare into the top edge, and a rounded foot.
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // a quarter circle's control points
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

func (n *notch) view(c *ui.Context) {
	if n.edge {
		n.islandView(c)
		return
	}
	a := n.a
	pl := a.pl
	tr := pl.Current()
	c.Root().Background(ui.Transparent).Font(a.fontFamily())

	tw, th := n.target()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.28}}
	if !n.open {
		spring.Spring.Bounce = 0.12
	}
	stage := ui.Box(c).Fill()
	// A spring overshoots: never below nothing.
	w := max(0, stage.AnimateTo("w", tw, spring))
	h := max(0, stage.AnimateTo("h", th, spring))
	opened := float32(0)
	if n.open {
		opened = 1
	}
	open := stage.AnimateTo("open", opened, spring)
	hello := stage.AnimateTo("hello", b2f(n.hello), spring)
	foot := 10 + 18*open
	flare := 6 + 8*open
	cx := n.winW / 2

	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		if w < 1 || h < 1 {
			return
		}
		path := shape(r.X+cx, w, h, flare, foot)
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, ui.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(path, ui.RGB(0, 0, 0))
	})
	stage.Children(func() {
		body := ui.Box(c).Absolute().Top(0).Left(cx-w/2).Size(w, h).Radius(0, 0, foot, foot).Clip().TextColor(white)
		body.Children(func() {
			if tr == nil {
				n.idle(c, open, (w-notchIdleW)/2)
				return
			}
			if a.settings.NotchActivity || !n.enabled() {
				n.compact(c, tr, 1-open)
			}
			n.helloRow(c, hello*(1-open), (w-notchHelloW)/2)
			if open > 0.02 {
				n.expanded(c, tr, open, (w-notchOpenW)/2)
			}
		})
	})
	a.syncWindows()
}

// compact shows the cover on the housing's left and the levels on its right.
func (n *notch) compact(c *ui.Context, tr *netease.Track, shown float32) {
	if shown < 0.02 {
		return
	}
	art := n.a.art.get(netease.Sized(tr.Album.PicURL, 96), false)
	s := n.h0 - 12
	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(n.h0).PaddingX(7).AlignItems(ui.Center).Opacity(shown).Children(func() {
		cov := ui.Box(c).Size(s, s).Radius(s * 0.28)
		in := artIn(cov, bitmap(art))
		if in < 1 {
			cov.Background(white.Alpha(0.12))
		}
		cov.Children(func() { artImage(c, bitmap(art), s*0.28, in) })
		ui.Spacer(c)
		n.levels(c, tr, 16, s*0.7, 4)
	})
}

// levels draws the music's levels in the cover's color.
func (n *notch) levels(c *ui.Context, tr *netease.Track, w, h float32, count int) {
	a := n.a
	color := ui.RGB(255, 255, 255)
	if art := a.art.get(netease.Sized(tr.Album.PicURL, 96), false); art != nil && !art.failed {
		color = art.tint.Mix(white, 0.35)
	}
	ui.Box(c).Size(w, h).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawBars(p, r, &n.bars, count, color, 2.5)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}

func (n *notch) expanded(c *ui.Context, tr *netease.Track, open, left float32) {
	a := n.a
	pl := a.pl
	art := a.art.get(netease.Sized(tr.Album.PicURL, 200), false)
	a.tickTimes(c)
	col := ui.Column(c).Absolute().Top(n.h0+6).Left(left).Width(notchOpenW).Padding(8, 22, 16, 22).Gap(12).Opacity(max(0, open*1.4-0.4))
	col.Translate(0, (1-open)*-10)
	col.Children(func() {
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			cov := ui.ButtonBase(c.Key("cover")).Size(60, 60).Radius(12).FocusRing(false).Label("打开正在播放")
			lift := ui.Pose{}
			if cov.Hovered() {
				lift.Scale = 1.05
			}
			cov.AnimatePose(lift, ui.Snappy)
			in := artIn(cov, bitmap(art))
			if in < 1 {
				cov.Background(white.Alpha(0.12))
			}
			cov.Children(func() { artImage(c, bitmap(art), 12, in) })
			if cov.Clicked() {
				a.nowPlaying = true
				a.showMain()
				a.win.Invalidate()
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tr.Name).FontSize(15).FontWeight(700).SingleLine()
				if pl.Loading() {
					ui.Text(c, "正在缓冲…").FontSize(12.5).TextColor(white.Alpha(0.55)).SingleLine()
				} else {
					a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
				}
			})
			a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.6))
			n.levels(c, tr, 26, 22, 5)
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(30)
			a.scrubber(c.Key("notch-scrub"), &n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, ui.Color{}).Grow(1)
			ui.Text(c, "-"+clock(pl.Duration()-pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5)).Width(34).TextAlign(ui.End)
		})
		ui.Box(c).Margin(-6, 0, 0, 0).Children(func() {
			a.transport(c, white, white.Alpha(0.4), white, 20)
		})
	})
}

// helloRow says, under the housing, what the notch is, while it greets.
func (n *notch) helloRow(c *ui.Context, shown, left float32) {
	if shown < 0.02 {
		return
	}
	a := n.a
	row := ui.Row(c).Absolute().Top(n.h0+2).Left(left).Width(notchHelloW).Padding(6, 14, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, shown*1.4-0.4))
	row.Translate(0, (1-shown)*-8)
	row.Children(func() {
		title, hint := "刘海里也能控制播放", "指针停在这里，即可暂停、切歌"
		if !n.real {
			title, hint = "屏幕顶部也能控制播放", "指针移到顶部中央，即可暂停、切歌"
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(700).SingleLine()
			ui.Text(c, hint).FontSize(11.5).TextColor(white.Alpha(0.55)).SingleLine()
		})
		b := ui.ButtonBase(c.Key("keep")).Padding(6, 14).Radius(999).Background(a.pal.accent).FocusRing(false).Label("开启迷你模式")
		b.Children(func() { ui.Text(c, "开启").FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			n.keep()
		}
	})
}

// idle is the notch with nothing to play: it opens on a way to the app.
func (n *notch) idle(c *ui.Context, open, left float32) {
	if open < 0.02 {
		return
	}
	a := n.a
	ui.Row(c).Absolute().Top(n.h0+4).Left(left).Width(notchIdleW).Padding(10, 20, 14, 20).Gap(12).AlignItems(ui.Center).
		Opacity(max(0, open*1.4-0.4)).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(a.pal.accent).Center().Children(func() {
			ui.Icon(c, iconNote).Size(18, 18).TextColor(white)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, mygo.App.Name()).FontSize(14).FontWeight(700)
			ui.Text(c, "未在播放").FontSize(12).TextColor(white.Alpha(0.5))
		})
		b := ui.ButtonBase(c.Key("open")).Padding(6, 14).Radius(999).Background(white.Alpha(0.14)).FocusRing(false)
		b.Children(func() { ui.Text(c, "打开").FontSize(12.5).FontWeight(600) })
		if b.Clicked() {
			a.showMain()
		}
	})
}

// syncWindows redraws both windows when what plays changed in one of
// them, so the other shows it too.
func (a *app) syncWindows() {
	pl := a.pl
	var id int64
	if tr := pl.Current(); tr != nil {
		id = tr.ID
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume, a.nowPlaying, pl.Err()}
	if sig != a.sig {
		a.sig = sig
		a.redraw()
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      int64
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
