package app

import (
	"fmt"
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
	pointer      mygo.Point
	grabX, grabY float32
	moved        bool
	button       int
	save         bool
}

func (n *notch) islandZoom() float32 {
	scale := n.a.settings.NotchScale
	if scale <= 0 || math.IsNaN(scale) {
		scale = 1
	}
	scale = min(islandMaxScale, max(islandMinScale, scale))
	if area := n.islandDisplay.WorkArea; area.Width > 0 && area.Height > 0 {
		scale = min(scale, float64(max(1, area.Width-2*islandGap))/islandOpenW, float64(max(1, area.Height-2*islandGap))/islandOpenH)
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
	if n.win != nil && !n.moveDockWindow() {
		(floatSpot{x: int(math.Round(float64(n.screenX))), y: int(math.Round(float64(n.screenY))), display: n.islandDisplay}).apply(n.win)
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
	if !n.a.settings.Notch || n.win == nil {
		return
	}
	w, h := n.target()
	z := n.islandZoom()
	if w <= 0 {
		w, h = n.islandWidth(), islandMiniH
		n.hideAt = time.Now().Add(islandMorph)
	}
	anchor := ui.Rect{X: n.screenX + (n.winW-w*z)/2, Y: n.screenY, W: w * z, H: h * z}
	n.showIslandMenu(anchor, true, nil)
	n.poll()
}

func (n *notch) islandAdjustView(c *ui.Context, ink palette) {
	ui.Column(c).Fill().Padding(9, 8).Gap(8).Children(func() {
		ui.Row(c).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "大小").FontSize(13).Grow(1)
			percent := int(math.Round(float64(n.islandZoom()) * 100))
			for _, step := range []struct {
				symbol, label string
				amount        int
			}{{"−", "缩小灵动岛", -5}, {"+", "放大灵动岛", 5}} {
				if step.amount > 0 {
					ui.Text(c, fmt.Sprintf("%d%%", percent)).Width(42).FontSize(13).TextAlign(ui.Center)
				}
				next := min(int(islandMaxScale*100), max(int(islandMinScale*100), percent+step.amount))
				button := ui.ButtonBase(c.Key(step.label)).Size(30, 28).Radius(9).Center().Background(white.Alpha(.10)).Label(step.label).Disabled(next == percent)
				button.Children(func() { ui.Text(c, step.symbol).FontSize(17) })
				if button.Clicked() {
					n.setIslandScale(float64(next) / 100)
				}
			}
		})
		if menuItemWithPalette(c, ink, iconSettings, "恢复默认尺寸", "").Clicked() {
			n.setIslandScale(1)
		}
		if menuItemWithPalette(c, ink, iconHome, "恢复默认位置", "").Clicked() {
			n.resetIslandPosition(time.Now())
		}
		if menuItemWithPalette(c, ink, iconX, "关闭灵动岛", "").Clicked() {
			n.a.setNotchEnabled(false)
		}
		ui.Box(c).Height(.5).Background(ink.hairline)
		ui.Text(c, "右键拖动 · 中键归位").FontSize(11).TextColor(ink.muted)
		ui.Text(c, "Shift + 右键拖动可保存常驻位置").FontSize(11).TextColor(ink.muted)
	})
}

func (n *notch) setIslandScale(scale float64) {
	n.a.settings.NotchScale = scale
	n.place()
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
		n.scheduleIslandReturnFrame(move)
	}
}

// The return runs at its own frame cadence, independent of hover polling.
// Schedule against elapsed time so slow frames do not accumulate delay.
func (n *notch) scheduleIslandReturnFrame(move *islandReturnMove) {
	elapsed := time.Since(move.start)
	next := min(islandReturnDuration, (elapsed/islandReturnFrame+1)*islandReturnFrame)
	time.AfterFunc(max(0, next-elapsed), func() {
		mygo.RunOnMain(func() {
			if n.returnMove != move || n.a.quitting {
				return
			}
			n.advanceIslandReturn(time.Now())
			if n.returnMove == move {
				n.scheduleIslandReturnFrame(move)
			} else {
				n.poll()
			}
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
		if n.dock.slot.parent != 0 {
			n.closeIslandOutputs()
		}
		n.dragStart = &islandDrag{button: event.Button, save: event.Mods&ui.Shift != 0, pointer: pt,
			grabX: (float32(pt.X) - n.screenX - (n.winW-w*z)/2) / z, grabY: (float32(pt.Y) - n.screenY) / z}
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
		drag.moved = true
		if drag.button != 1 {
			return true
		}
		n.closeIslandOutputs()
		if n.dock.slot.parent != 0 {
			if !n.clearDock() {
				return true
			}
			if !n.open {
				drag.grabX, drag.grabY = n.islandWidth()/2, islandMiniH/2
				n.hideAt = time.Now().Add(islandMorph)
			}
			if n.win != nil {
				n.win.Invalidate()
			}
		}
		display := n.islandDisplay
		if n.win != nil {
			monitor := islandCursorMonitor()
			for _, candidate := range mygo.Screen.Displays() {
				if candidate.ID == monitor {
					display = candidate
					break
				}
			}
		}
		n.islandDisplay = display
		z := n.islandZoom()
		x := int(math.Round(float64(float32(pt.X) - drag.grabX*z)))
		y := int(math.Round(float64(float32(pt.Y) - drag.grabY*z)))
		w, h := n.islandWidth(), float32(islandMiniH)
		if n.open {
			w, h = islandOpenW, islandOpenH
		}
		drop := event.Kind == ui.InputPointerUp
		if !drag.save && event.Mods&ui.Shift == 0 && n.previewIslandDock(display, pt, float32(x), float32(y), w*z, h*z, drop) {
			return true
		}
		if n.dock.preview.parent != 0 {
			n.dock.preview = islandDockSlot{}
			if n.win != nil {
				n.win.Invalidate()
			}
		}
		sx, sy, dx, dy := islandTravel(display.WorkArea, int(math.Ceil(float64(w*z))), int(math.Ceil(float64(h*z))))
		n.currentPos = &islandPosition{Display: display.Label, X: islandSnap(x, sx, dx), Y: islandSnap(y, sy, dy)}
		n.placeIsland(display)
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
	bounds := n.win.ContentBounds()
	z := n.islandZoom()
	// The rightmost 40-DIP control on the expanded island's transport row.
	button := ui.Rect{
		X: (n.winW/z+islandOpenW)/2 - islandPadX - islandTransportInset - islandControl,
		Y: islandPadTop + islandHeaderH + islandTransportGap,
		W: islandControl, H: islandControl,
	}
	return n.islandScreenRect(button, float32(bounds.X), float32(bounds.Y))
}
