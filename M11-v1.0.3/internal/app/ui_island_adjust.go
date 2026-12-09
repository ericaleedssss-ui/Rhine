package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	islandMinScale       = .70
	islandMaxScale       = 1.40
	islandSnapDistance   = 24
	islandReturnDuration = 250 * time.Millisecond
	islandReturnFrame    = time.Second / 60
)

// Fractions of the available travel keep the same edge after a resize.
type islandPosition struct {
	Display string  `json:"display"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

type islandDrag struct {
	pointer       mygo.Point
	grabX, grabY  float32
	width, height float32 // floating hit geometry, fixed for this gesture
	bar           islandDockSlot
	barChecked    time.Time
	moved         bool
	button        int
	save          bool
}

func (n *notch) islandScale() float64 {
	scale := n.a.settings.NotchScale
	if scale <= 0 || math.IsNaN(scale) {
		return 1
	}
	return min(islandMaxScale, max(islandMinScale, scale))
}

func (n *notch) islandZoom() float32 {
	scale := n.islandScale()
	if area := n.islandDisplay.WorkArea; area.Width > 0 && area.Height > 0 {
		scale = min(scale, float64(max(1, area.Width-2*islandGap))/islandOpenW, float64(max(1, area.Height-2*islandGap))/islandSettingsH)
	}
	return float32(scale)
}

func (n *notch) islandPinned() bool {
	return n.a.settings.NotchVirtual || n.islandPosition() != nil || n.dock.slot.parent != 0
}

func islandTravel(area mygo.Rectangle, w, h int) (x, y, dx, dy int) {
	return area.X + islandGap, area.Y + islandGap, max(0, area.Width-2*islandGap-w), max(0, area.Height-2*islandGap-h)
}

func islandSnap(p, start, travel int) float64 {
	if travel <= 0 {
		return 0
	}
	p = min(travel, max(0, p-start))
	if min(p, travel-p) <= islandSnapDistance {
		if p <= travel-p {
			return 0
		}
		return 1
	}
	return float64(p) / float64(travel)
}

func (n *notch) placeIsland(display mygo.Display) {
	n.islandDisplay = display
	area := display.WorkArea
	n.edgeWidth = float32(max(1, area.Width-2*islandGap))
	n.triggerY = float32(display.Bounds.Y)
	n.screenX = float32(area.X) + (float32(area.Width)-n.winW)/2
	n.screenY = float32(area.Y + islandGap)
	if pos := n.islandPosition(); pos != nil {
		w, h := n.target()
		scale := n.islandZoom()
		x, y, dx, dy := islandTravel(area, int(math.Ceil(float64(w*scale))), int(math.Ceil(float64(h*scale))))
		n.screenX = float32(x) + float32(math.Round(float64(dx)*min(1, max(0, pos.X)))) - (n.winW-w*scale)/2
		n.screenY = float32(y) + float32(math.Round(float64(dy)*min(1, max(0, pos.Y))))
	}
	if n.returnMove == nil {
		n.applyIslandPosition()
	}
}

func (n *notch) applyIslandPosition() {
	if n.win == nil {
		return
	}
	x, y := n.islandWindowOrigin()
	if dx, dy := n.screenX-x, n.screenY-y; dx != n.backingX || dy != n.backingY {
		n.backingX, n.backingY = dx, dy
		n.win.Invalidate()
	}
	if !n.moveDockWindow() {
		n.positionFloatingIsland()
	}
}

// The saved home is independent of the temporary offset used to avoid content.
func (n *notch) islandPosition() *islandPosition {
	if n.currentPos != nil {
		return n.currentPos
	}
	return n.a.settings.NotchPosition
}

func (n *notch) beginIslandAdjust() {
	if !n.a.settings.Notch {
		return
	}
	if n.sheet == islandSettingsSheet {
		n.closeIslandOutputs()
		return
	}
	n.showIslandSheet(islandSettingsSheet)
}

func (n *notch) setIslandScale(scale float64) {
	n.a.settings.NotchScale = scale
	if n.win != nil && n.dock.slot.parent != 0 && (n.open || n.sheet != islandNoSheet) {
		n.beginDockExpand() // retarget the bottom-up bloom cleanly at the new sheet height
	} else if n.win != nil && n.dock.move != nil {
		n.animateDock()
	} else {
		n.place()
	}
	if n.win != nil {
		n.win.Invalidate()
	}
	n.a.changed()
}

type islandReturnMove struct {
	start                  time.Time
	fromX, fromY, toX, toY float32
}

func (n *notch) returnIsland(now time.Time) {
	n.closeIslandOutputs()
	if n.currentPos == nil && n.dock.slot.parent == 0 {
		return
	}
	n.startIslandReturn(now)
}

func (n *notch) resetIslandPosition(now time.Time) {
	n.closeIslandOutputs()
	n.a.settings.NotchPosition = nil
	n.startIslandReturn(now)
	n.a.changed()
}

func (n *notch) startIslandReturn(now time.Time) {
	fromX, fromY := n.screenX, n.screenY
	if !n.clearDock() {
		return
	}
	fromScale := float32(n.islandDisplay.ScaleFactor)
	if fromScale <= 0 {
		fromScale = 1
	}
	move := &islandReturnMove{start: now}
	n.returnMove = move
	n.currentPos = nil
	n.hideAt = now.Add(islandMorph)
	// Resolve the destination once, avoiding display enumeration on every frame.
	n.place()
	toScale := float32(n.islandDisplay.ScaleFactor)
	if toScale <= 0 {
		toScale = 1
	}
	move.fromX, move.fromY = fromX*fromScale/toScale, fromY*fromScale/toScale
	move.toX, move.toY = n.screenX, n.screenY
	n.screenX, n.screenY = move.fromX, move.fromY
	if n.win != nil {
		n.poll()
		n.win.Invalidate()
		n.scheduleIslandReturnWatchdog(move)
	}
}

func (n *notch) stepIslandReturn(now time.Time) bool {
	move := n.returnMove
	if move == nil || n.a.quitting {
		return false
	}
	n.advanceIslandReturn(now)
	if n.returnMove == move {
		return true
	}
	time.AfterFunc(0, func() {
		mygo.RunOnMain(func() {
			if !n.a.quitting {
				n.poll()
			}
		})
	})
	return false
}

// Watchdog ensures returnMove completes even if the window is occluded and skips VSync.
func (n *notch) scheduleIslandReturnWatchdog(move *islandReturnMove) {
	time.AfterFunc(islandReturnDuration+24*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if n.returnMove != move || n.a.quitting {
				return
			}
			n.advanceIslandReturn(move.start.Add(islandReturnDuration))
			n.poll()
		})
	})
}

func (n *notch) advanceIslandReturn(now time.Time) {
	move := n.returnMove
	if move == nil {
		return
	}
	k := clamp01(float32(now.Sub(move.start)) / float32(islandReturnDuration))
	k = 1 - (1-k)*(1-k)*(1-k)
	n.screenX = lerp(move.fromX, move.toX, k)
	n.screenY = lerp(move.fromY, move.toY, k)
	n.applyIslandPosition()
	if k >= 1 {
		n.returnMove = nil
		n.hideAt = now.Add(islandMorph)
		n.lastInside = now
		n.enteredAt = now
	}
}

func (n *notch) islandDragInput(event ui.InputEvent) bool {
	switch event.Kind {
	case ui.InputPointerDown:
		if n.dock.move != nil {
			return true
		}
		if event.Button != 1 && event.Button != 2 {
			return false
		}
		if n.returnMove != nil {
			n.returnMove = nil
		}
		z := n.islandZoom()
		w, _ := n.target()
		pt := cursorPoint()
		n.dragStart = &islandDrag{button: event.Button, save: event.Mods&ui.Shift != 0, pointer: pt,
			grabX: (float32(pt.X) - n.screenX - (n.winW-w*z)/2) / z, grabY: (float32(pt.Y) - n.screenY) / z}
		if event.Button == 1 && event.Mods&ui.Shift == 0 {
			n.warmDockLayout(n.islandDisplay)
		}
		return true
	case ui.InputPointerMove, ui.InputPointerUp:
		drag := n.dragStart
		if drag == nil {
			return false
		}
		pt := cursorPoint()
		if event.Kind == ui.InputPointerUp {
			n.dragStart = nil
		}
		if !drag.moved && math.Hypot(float64(pt.X-drag.pointer.X), float64(pt.Y-drag.pointer.Y)) < 5 {
			if event.Kind == ui.InputPointerUp {
				if drag.button == 2 {
					n.returnIsland(event.Time)
				} else {
					n.beginIslandAdjust()
				}
			}
			return true
		}
		firstMove := !drag.moved
		drag.moved = true
		if drag.button != 1 {
			return true
		}
		if firstMove {
			compact := n.compactDock()
			if n.dock.slot.parent != 0 && !n.clearDock() {
				drag.moved = false
				return true
			}
			n.closeIslandOutputs()
			if compact.parent != 0 {
				// Keep the grab aligned to the existing capsule as it detaches.
				// Its unscaled floating footprint is then stable for the gesture.
				w, _ := compact.size()
				drag.grabX *= n.islandWidth() * n.islandZoom() / w
				n.hideAt = time.Now().Add(islandMorph)
				n.dock.preview, n.dock.previewCompact = compact, true
			}
			drag.width, drag.height = n.floatingDragSize()
			n.startIslandDragBackdrop(n.islandDisplay)
		}
		display := n.islandDisplay
		if n.win != nil {
			if monitor := islandCursorMonitor(); monitor != display.ID && monitor != -1 {
				for _, candidate := range mygo.Screen.Displays() {
					if candidate.ID == monitor {
						display = candidate
						break
					}
				}
			}
		}
		displayChanged := display != n.islandDisplay
		if displayChanged {
			n.startIslandDragBackdrop(display)
			n.warmDockLayout(display)
		}
		n.islandDisplay = display
		n.edgeWidth = float32(max(1, display.WorkArea.Width-2*islandGap))
		n.triggerY = float32(display.Bounds.Y)
		z := n.islandZoom()
		x := float32(pt.X) - drag.grabX*z
		y := float32(pt.Y) - drag.grabY*z
		drop := event.Kind == ui.InputPointerUp
		if !drag.save && event.Mods&ui.Shift == 0 && n.previewIslandDock(drag, display, pt, x, y, drag.width*z, drag.height*z, drop) {
			return true
		}
		hadPreview := n.dock.preview.parent != 0
		n.setDockPreview(islandDockSlot{})
		w, h := n.floatingDragSize()
		w, h = w*z, h*z
		sx, sy, dx, dy := islandTravel(display.WorkArea, int(math.Ceil(float64(w))), int(math.Ceil(float64(h))))
		if drop {
			n.clearIslandDragBackdrop()
			n.currentPos = &islandPosition{Display: display.Label, X: islandSnap(int(math.Round(float64(x))), sx, dx), Y: islandSnap(int(math.Round(float64(y))), sy, dy)}
			n.placeIsland(display)
		} else {
			// Apply edge snapping only on release. During capture a move should
			// not rewrite the stored position or redraw a stationary capsule.
			n.moveIslandDrag(min(float32(sx+dx), max(float32(sx), x))-(n.winW-w)/2,
				min(float32(sy+dy), max(float32(sy), y)), displayChanged || hadPreview)
		}
		if event.Kind == ui.InputPointerUp {
			n.enteredAt, n.lastInside = event.Time, event.Time
			if drag.save || event.Mods&ui.Shift != 0 {
				n.a.settings.NotchPosition = n.currentPos
				n.currentPos = nil
				n.a.changed()
			}
		}
		return true
	}
	return false
}

// refreshIslandDrag re-evaluates the active right-drag preview as soon as an
// asynchronous taskbar UIA probe finishes, so the capsule responds immediately
// even if the pointer is held still over the taskbar.
func (n *notch) refreshIslandDrag() {
	drag := n.dragStart
	if drag == nil || !drag.moved || drag.button != 1 || drag.save {
		return
	}
	pt := cursorPoint()
	z := n.islandZoom()
	x := float32(pt.X) - drag.grabX*z
	y := float32(pt.Y) - drag.grabY*z
	n.previewIslandDock(drag, n.islandDisplay, pt, x, y, drag.width*z, drag.height*z, false)
}

// The window can be briefly unpinned while a drag is in progress.
func (n *notch) floatingDragSize() (float32, float32) {
	if n.open {
		return islandOpenW, islandOpenH
	}
	return n.islandWidth(), islandMiniH
}

func (n *notch) moveIslandDrag(x, y float32, displayChanged bool) {
	changed := displayChanged || x != n.screenX || y != n.screenY
	n.screenX, n.screenY = x, y
	if changed {
		n.applyIslandPosition()
	}
}

func (n *notch) islandScreenRect(r ui.Rect, x, y float32) ui.Rect {
	z := n.islandZoom()
	return ui.Rect{X: x + r.X*z, Y: y + r.Y*z, W: r.W * z, H: r.H * z}
}

// The close animation can bring the island back even if hover mode hid it.
func (n *notch) deskReturnTarget() ui.Rect {
	if n.win == nil || !n.a.settings.Notch {
		return ui.Rect{}
	}
	now := time.Now()
	n.returnUntil = now.Add(1100 * time.Millisecond)
	n.lastInside = n.returnUntil
	n.sheet = islandNoSheet
	n.dock.collapsing = false
	n.dock.completing = false
	n.dock.jumpX, n.dock.jumpY, n.dock.curOffX, n.dock.curOffY = 0, 0, 0, 0
	n.dock.bloomJump = true
	if n.dock.slot.parent != 0 && !n.open {
		if !n.detachDockWindow() {
			return ui.Rect{}
		}
		n.dock.move = nil
	}
	n.open = true
	n.place()
	n.poll()
	n.win.Invalidate()
	z := n.islandZoom()
	// The rightmost 40-DIP control on the expanded island's transport row.
	button := ui.Rect{
		X: (n.winW/z+islandOpenW)/2 - islandPadX - islandTransportInset - islandControl,
		Y: islandControlY,
		W: islandControl, H: islandControl,
	}
	return n.islandScreenRect(button, n.screenX, n.screenY)
}
