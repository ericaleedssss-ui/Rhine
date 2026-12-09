package app

import (
	"image"
	"math"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
)

var (
	islandSetParent       = user32.NewProc("SetParent")
	islandGetParent       = user32.NewProc("GetParent")
	islandSetStyle        = user32.NewProc("SetWindowLongW")
	islandGetDPIContext   = user32.NewProc("GetWindowDpiAwarenessContext")
	islandEqualDPIContext = user32.NewProc("AreDpiAwarenessContextsEqual")
	islandScreenToClient  = user32.NewProc("ScreenToClient")
)

const (
	islandGWLStyle     = ^uintptr(15)
	islandWSChild      = 0x40000000
	islandWSPopup      = 0x80000000
	islandDockRefresh  = 700 * time.Millisecond
	islandDockCacheTTL = 5 * time.Second
)

func islandMonitorPhysicalRect(display mygo.Display) image.Rectangle {
	if display.ID != 0 {
		var mi struct {
			size    uint32
			monitor trayRect
			work    trayRect
			flags   uint32
		}
		mi.size = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(uintptr(display.ID), uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return image.Rect(int(mi.monitor.left), int(mi.monitor.top), int(mi.monitor.right), int(mi.monitor.bottom))
		}
	}
	z := max(1, display.ScaleFactor)
	px := func(n int) int { return int(math.Round(float64(n) * z)) }
	d := display.Bounds
	return image.Rect(px(d.X), px(d.Y), px(d.X+d.Width), px(d.Y+d.Height))
}

func islandBarRect(hwnd uintptr) image.Rectangle {
	var rect trayRect
	if hwnd == 0 {
		return image.Rectangle{}
	}
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return image.Rectangle{}
	}
	return image.Rect(int(rect.left), int(rect.top), int(rect.right), int(rect.bottom))
}

func islandSameDPI(window, parent uintptr) bool {
	if islandGetDPIContext.Find() != nil || islandEqualDPIContext.Find() != nil {
		return false
	}
	a, _, _ := islandGetDPIContext.Call(window)
	b, _, _ := islandGetDPIContext.Call(parent)
	if a == 0 || b == 0 {
		return false
	}
	ok, _, _ := islandEqualDPIContext.Call(a, b)
	return ok != 0
}

// A reported rectangle on the edge is not enough: auto-hide leaves a thin
// visible sliver, which must never become a dock target.
func islandVisibleBar(parent uintptr, display mygo.Display) image.Rectangle {
	if ok, _, _ := procIsWindowVisible.Call(parent); ok == 0 {
		return image.Rectangle{}
	}
	r := islandBarRect(parent)
	z := max(1, display.ScaleFactor)
	px := func(n int) int { return int(math.Round(float64(n) * z)) }
	bounds := islandMonitorPhysicalRect(display)
	if r.Dx() <= r.Dy() || r.Dy() < px(26) || r.Intersect(bounds).Dy() < r.Dy()-4 {
		return image.Rectangle{}
	}
	return r
}

// warmDockLayout probes the monitor's taskbar UIA occupancy ahead of time
// as soon as a right-drag starts, so fast drags into the taskbar never stall.
func (n *notch) warmDockLayout(display mygo.Display) {
	if n.win == nil || !n.edgeAlpha {
		return
	}
	hwnd := n.win.NativeHandle()
	for _, parent := range taskbars() {
		if monitor, _, _ := floatMonitorFromWindow.Call(parent, 0); int64(monitor) == display.ID && islandSameDPI(hwnd, parent) {
			bar := islandVisibleBar(parent, display)
			if bar.Empty() {
				return
			}
			l := n.dock.layout
			if l.parent != parent || l.bar != bar || time.Since(l.at) >= islandDockRefresh || l.occupied == nil {
				n.probeDock(parent, bar)
			}
			return
		}
	}
}

func (n *notch) probeDock(parent uintptr, bar image.Rectangle) {
	if n.dock.probing {
		return
	}
	n.dock.probing = true
	win := n.win
	go func() {
		occupied := probeIslandTaskbar(parent, bar)
		result := islandDockLayout{parent: parent, bar: bar, occupied: occupied, at: time.Now()}
		mygo.RunOnMain(func() {
			n.dock.probing = false
			if n.win != win || n.a.quitting {
				return
			}
			// Keep a prior valid layout on transient UIA timeouts rather than
			// dropping out of preview mid-drag.
			if result.occupied != nil || n.dock.layout.parent != parent || n.dock.layout.bar != bar {
				n.dock.layout = result
			}
			if n.dock.request == parent && n.sheet == islandSettingsSheet {
				n.finishIslandDockRequest()
			}
			if n.dock.slot.parent == parent {
				n.maintainDock()
			}
			if n.dragStart != nil && n.dragStart.moved && n.dragStart.button == 1 && result.occupied != nil {
				n.refreshIslandDrag()
			}
		})
	}()
}

func (n *notch) dockSlot(parent uintptr, bar image.Rectangle, display mygo.Display, x int) islandDockSlot {
	l := n.dock.layout
	if l.parent != parent || l.bar != bar || time.Since(l.at) > islandDockCacheTTL || l.occupied == nil {
		return islandDockSlot{}
	}
	s := islandDockSlot{parent: parent, bar: bar, display: display}
	s.box = n.islandDockBox(bar, l.occupied, x, s.scale())
	if s.box.Empty() {
		return islandDockSlot{}
	}
	return s
}

// Resolve Explorer's horizontal taskbar once per monitor in this gesture.
// Refresh the rect (auto-hide can move it) on a bounded cadence and on drop.
func (n *notch) dragTaskbar(drag *islandDrag, display mygo.Display, drop bool) islandDockSlot {
	if drag.barChecked.IsZero() || drag.bar.display.ID != display.ID {
		drag.bar = islandDockSlot{display: display}
		for _, parent := range taskbars() {
			if monitor, _, _ := floatMonitorFromWindow.Call(parent, 0); int64(monitor) == display.ID && islandSameDPI(n.win.NativeHandle(), parent) {
				drag.bar.parent = parent
				break
			}
		}
		drag.barChecked = time.Time{}
	}
	if drop || time.Since(drag.barChecked) >= 180*time.Millisecond {
		if drag.bar.parent != 0 {
			drag.bar.bar = islandVisibleBar(drag.bar.parent, display)
		}
		drag.barChecked = time.Now()
	}
	return drag.bar
}

func (n *notch) previewIslandDock(drag *islandDrag, display mygo.Display, pt mygo.Point, x, y, w, h float32, drop bool) bool {
	if n.win == nil || !n.edgeAlpha {
		return false
	}
	target := n.dragTaskbar(drag, display, drop)
	bar := target.bar
	if bar.Empty() {
		return false
	}
	z := target.scale()
	px := func(d float32) int { return int(math.Round(float64(d * z))) }
	body := image.Rect(px(x), px(y), px(x+w), px(y+h))
	if !body.Overlaps(bar.Inset(-px(104))) {
		return false
	}
	l := n.dock.layout
	if l.parent != target.parent || l.bar != bar || time.Since(l.at) >= islandDockRefresh {
		n.probeDock(target.parent, bar)
	}
	// Hysteresis applies only to proximity; the pointer still needs a
	// verified gap on every move and the bar must still be valid on drop.
	margin := float32(5)
	if old := n.dock.preview; old.parent == target.parent && old.bar == bar {
		margin = 17
	}
	if !body.Overlaps(bar.Inset(-px(margin))) {
		return false
	}
	s := n.dockSlot(target.parent, bar, display, px(float32(pt.X)))
	if s.parent == 0 {
		return false
	}
	_, compactH := s.size()
	// Liquid surface-tension immersion: let the capsule visibly glide INTO the
	// taskbar across its lip as you push deeper, holding a 10-DIP final plunge
	// cushion so releasing right-click cleanly breaks surface tension and seats
	// into Explorer with an optical settle.
	const plungeHeadroom = 10
	slotTop := float32(s.box.Min.Y) / z
	var previewY, immerse float32
	if n.dockFromBottom(s) {
		barTop := float32(bar.Min.Y) / z
		restY := barTop - compactH - 2
		maxY := slotTop - plungeHeadroom
		rawTop := y + h - compactH
		if rawTop <= restY {
			previewY = rawTop
			immerse = clamp01((rawTop - (restY - 20)) / 20) * .25
		} else {
			penetration := rawTop - restY
			travel := max(1, maxY-restY)
			damped := travel * float32(1-math.Exp(-float64(penetration)/22))
			previewY = min(maxY, restY+damped)
			immerse = .25 + .75*clamp01(damped/travel)
		}
	} else {
		barBot := float32(bar.Max.Y) / z
		restY := barBot + 2
		minY := slotTop + plungeHeadroom
		if y >= restY {
			previewY = y
			immerse = clamp01(((restY + 20) - y) / 20) * .25
		} else {
			penetration := restY - y
			travel := max(1, restY-minY)
			damped := travel * float32(1-math.Exp(-float64(penetration)/22))
			previewY = max(minY, restY-damped)
			immerse = .25 + .75*clamp01(damped/travel)
		}
	}
	slotCenterX := float32(s.box.Min.X+s.box.Dx()/2)/z - n.winW/2
	previewX := slotCenterX
	if !drop && n.dock.preview.parent != 0 {
		previewX = lerp(n.screenX, slotCenterX, .45)
		if math.Abs(float64(previewX-slotCenterX)) < .75 {
			previewX = slotCenterX
		}
	}
	n.dock.immerse = immerse
	n.moveIslandDrag(previewX, previewY, n.dock.preview.display.ID != display.ID)
	// Keep the immersing capsule cleanly above TranslucentTB / Explorer while crossing the lip.
	keepOverTaskbar(n.win.NativeHandle())
	if drop {
		n.dock.immerse = 0
		n.captureIslandDockBackdrop(s)
		n.clearIslandDragBackdrop()
		n.landIslandDock(s)
	} else {
		n.setDockPreview(s)
	}
	return true
}

// The same composed HWND is handed to Explorer after the morph. Only a
// rectangular input region clips it, not the antialiased silhouette.
func (n *notch) finishDock() {
	s := n.dock.slot
	if n.win == nil || s.parent == 0 || n.open || n.sheet != islandNoSheet || n.dock.parent != 0 {
		return
	}
	hwnd := n.win.NativeHandle()
	bar := islandVisibleBar(s.parent, s.display)
	// Auto-hide or layout changes can invalidate the destination during the
	// animation. Adopt a refreshed verified slot if available; otherwise wait hidden.
	fresh := n.dockSlot(s.parent, bar, s.display, s.box.Min.X+s.box.Dx()/2)
	if bar != s.bar || fresh.parent == 0 {
		n.dock.hidden = true
		return
	}
	if fresh.box != s.box {
		s = fresh
		n.dock.slot = s
	}
	if !islandSameDPI(hwnd, s.parent) {
		n.clearDock()
		n.place()
		n.win.Invalidate()
		return
	}
	style, _, _ := notchGetExStyle.Call(hwnd, islandGWLStyle)
	islandSetStyle.Call(hwnd, islandGWLStyle, (style&^islandWSPopup)|islandWSChild)
	islandSetParent.Call(hwnd, s.parent)
	if parent, _, _ := islandGetParent.Call(hwnd); parent != s.parent {
		islandSetStyle.Call(hwnd, islandGWLStyle, style)
		n.clearDock()
		n.place()
		n.win.Invalidate()
		return
	}
	n.dock.parent = s.parent
	if n.dock.landing {
		n.dock.landed = time.Now()
		n.dock.landing = false
	}
	n.positionDockWindow(true)
	n.clipEdgeTarget()
	n.win.Invalidate()
}

func (n *notch) detachDockWindow() bool {
	if n.dock.parent == 0 || n.win == nil {
		return true
	}
	hwnd := n.win.NativeHandle()
	islandSetParent.Call(hwnd, 0)
	if parent, _, _ := islandGetParent.Call(hwnd); parent == n.dock.parent {
		return false
	}
	// A detached WS_CHILD temporarily has the desktop as its parent.
	style, _, _ := notchGetExStyle.Call(hwnd, islandGWLStyle)
	islandSetStyle.Call(hwnd, islandGWLStyle, (style&^islandWSChild)|islandWSPopup)
	n.dock.parent = 0
	n.dock.landed = time.Time{}
	pt, w, h := n.dockWindowPixels()
	const topmost = ^uintptr(0)
	floatSetWindowPos.Call(hwnd, topmost, uintptr(pt.x), uintptr(pt.y), w, h, islandDockNoActivate|islandDockFrameChanged)
	return true
}

const (
	islandDockNoSize       = 0x0001
	islandDockNoActivate   = 0x0010
	islandDockFrameChanged = 0x0020
)

// Cross-process SetParent can rescale the outer HWND even when both windows
// report the same DPI awareness. Reapply the full backing size on each handoff
// rather than carrying the shrunken rectangle into the next transition.
func (n *notch) dockWindowPixels() (trayPoint, uintptr, uintptr) {
	z := n.dock.slot.scale()
	px := func(d float32) int32 { return int32(math.Round(float64(d * z))) }
	return trayPoint{x: px(n.screenX), y: px(n.screenY)}, uintptr(px(n.winW)), uintptr(px(n.winH))
}

func (n *notch) keepDockOverTaskbar() {
	if n.win != nil {
		keepOverTaskbar(n.win.NativeHandle())
	}
}

func (n *notch) moveDockWindow() bool { return n.positionDockWindow(false) }

func (n *notch) positionDockWindow(reframe bool) bool {
	if n.dock.parent == 0 || n.win == nil {
		return false
	}
	pt, w, h := n.dockWindowPixels()
	if ok, _, _ := islandScreenToClient.Call(n.dock.parent, uintptr(unsafe.Pointer(&pt))); ok != 0 {
		flags := uintptr(islandDockNoActivate | islandDockNoSize)
		if reframe {
			flags = islandDockNoActivate | islandDockFrameChanged
		}
		floatSetWindowPos.Call(n.win.NativeHandle(), 0, uintptr(pt.x), uintptr(pt.y), w, h, flags)
	}
	return true
}

func (n *notch) maintainDock() {
	s := n.dock.slot
	if s.parent == 0 || n.win == nil || n.dock.move != nil || n.dock.collapsing {
		return
	}
	bar := islandVisibleBar(s.parent, s.display)
	if bar.Empty() {
		n.dock.hidden = true
		return
	}
	l := n.dock.layout
	if l.parent != s.parent || l.bar != bar || time.Since(l.at) >= islandDockRefresh {
		n.probeDock(s.parent, bar)
	}
	fresh := n.dockSlot(s.parent, bar, s.display, s.box.Min.X+s.box.Dx()/2)
	n.dock.hidden = fresh.parent == 0
	if n.dock.hidden {
		return
	}
	if fresh.box != s.box || fresh.bar != s.bar {
		if n.dock.parent == 0 {
			n.captureIslandDockBackdrop(fresh)
		} else if !fresh.box.In(n.dockBackdrop.rect) {
			n.clearIslandDockBackdrop()
		}
		n.dock.slot = fresh
		n.placeDock(fresh)
		n.win.Invalidate()
	}
	if !n.open && n.sheet == islandNoSheet && n.dock.parent == 0 {
		n.finishDock()
	}
}

// The settings action is a one-shot request through the same safety probe as
// dragging. Neither path makes a new native window or reserves system space.
func (n *notch) requestIslandDock() {
	if n.win == nil || !n.edgeAlpha || n.dock.probing {
		return
	}
	d := n.islandDisplay
	for _, parent := range taskbars() {
		if monitor, _, _ := floatMonitorFromWindow.Call(parent, 0); int64(monitor) != d.ID {
			continue
		}
		bar := islandVisibleBar(parent, d)
		if bar.Empty() || !islandSameDPI(n.win.NativeHandle(), parent) {
			continue
		}
		n.dock.request = parent
		n.dock.noGap = false
		if l := n.dock.layout; l.parent == parent && l.bar == bar && time.Since(l.at) < islandDockRefresh {
			n.finishIslandDockRequest()
		} else {
			n.probeDock(parent, bar)
		}
		return
	}
	n.dock.noGap = true
	n.win.Invalidate()
}

func (n *notch) finishIslandDockRequest() {
	parent := n.dock.request
	n.dock.request = 0
	d := n.islandDisplay
	bar := islandVisibleBar(parent, d)
	if !bar.Empty() && islandSameDPI(n.win.NativeHandle(), parent) {
		x := int(math.Round(float64(n.screenX+n.winW/2) * d.ScaleFactor))
		x = max(bar.Min.X, min(x, bar.Max.X-1))
		var nearest islandDockSlot
		// Check the current x and then scan outward for a usable text slot.
		// An available cover-only slot remains a fallback on crowded bars.
		for dist := 0; dist <= bar.Dx(); dist += 4 {
			for _, at := range [...]int{x - dist, x + dist} {
				if at < bar.Min.X || at >= bar.Max.X {
					continue
				}
				s := n.dockSlot(parent, bar, d, at)
				if s.parent == 0 {
					continue
				}
				if s.box.Dx() > s.box.Dy() {
					n.landIslandDock(s)
					return
				}
				if nearest.parent == 0 {
					nearest = s
				}
			}
		}
		if nearest.parent != 0 {
			n.landIslandDock(nearest)
			return
		}
	}
	n.dock.noGap = true
	n.win.Invalidate()
}

func (n *notch) landIslandDock(s islandDockSlot) {
	if n.dockBackdrop.bmp == nil || !s.box.In(n.dockBackdrop.rect) {
		n.captureIslandDockBackdrop(s)
	}
	n.clearIslandOpenBackdrop()
	n.dock.slot, n.dock.preview = s, islandDockSlot{}
	n.dock.landing = true
	n.dock.noGap = false
	n.open = false
	n.sheet = islandNoSheet
	n.wakeAt = time.Time{}
	n.animateDock()
}
