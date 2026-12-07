package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	islandMinScale     = .70
	islandMaxScale     = 1.40
	islandAdjustH      = 136
	islandSnapDistance = 24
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
	return n.a.settings.NotchVirtual || n.a.settings.NotchPosition != nil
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
	if pos := n.a.settings.NotchPosition; pos != nil {
		w, h := n.target()
		scale := n.islandZoom()
		x, y, dx, dy := islandTravel(area, int(math.Ceil(float64(w*scale))), int(math.Ceil(float64(h*scale))))
		n.screenX = float32(x) + float32(math.Round(float64(dx)*min(1, max(0, pos.X)))) - (n.winW-w*scale)/2
		n.screenY = float32(y) + float32(math.Round(float64(dy)*min(1, max(0, pos.Y))))
	}
	if n.win != nil {
		(floatSpot{x: int(math.Round(float64(n.screenX))), y: int(n.screenY), display: display}).apply(n.win)
	}
}

func (n *notch) beginIslandAdjust() {
	if !n.a.settings.Notch {
		return
	}
	n.closeIslandOutputs()
	n.adjusting, n.open = true, true
	if n.win != nil {
		n.place()
		n.poll()
		n.win.Invalidate()
	}
}

func (n *notch) islandAdjustButton(c *ui.Context) {
	button := islandButton(c.Key("island-adjust"), "调整灵动岛", false, n.open).Tooltip("调整大小和位置")
	button.Children(func() { ui.Icon(c, iconSettings).Size(20, 20).TextColor(white.Alpha(.72)) })
	if button.Clicked() {
		n.beginIslandAdjust()
	}
}

func (n *notch) islandAdjustView(c *ui.Context) {
	a := n.a
	ui.Column(c).Fill().Padding(10, 18, 10, 18).Gap(8).Children(func() {
		grab := ui.Box(c.Key("move-island")).Height(40).Radius(12).Background(white.Alpha(.10)).Center().Cursor(ui.CursorMove).Label("拖动灵动岛")
		grab.Children(func() { ui.Text(c, "拖动调整位置 · 靠近屏幕边缘自动吸附").FontSize(13) })
		grab.HandleInput(n.islandDragInput)
		ui.Row(c).Height(24).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "大小").FontSize(12).TextColor(white.Alpha(.72)).Grow(1)
			percent := int(math.Round(float64(n.islandZoom()) * 100))
			for _, step := range []struct {
				symbol, label string
				amount        int
			}{{"−", "缩小灵动岛", -5}, {"+", "放大灵动岛", 5}} {
				if step.amount > 0 {
					ui.Text(c, fmt.Sprintf("%d%%", percent)).Width(42).FontSize(12).TextAlign(ui.Center)
				}
				next := min(int(islandMaxScale*100), max(int(islandMinScale*100), percent+step.amount))
				button := ui.ButtonBase(c.Key(step.label)).Size(32, 24).Radius(8).Center().Background(white.Alpha(.12)).Label(step.label).Disabled(next == percent)
				button.Children(func() { ui.Text(c, step.symbol).FontSize(16) })
				if button.Clicked() {
					a.settings.NotchScale = float64(next) / 100
					n.place()
					if n.win != nil {
						n.win.Invalidate()
					}
				}
			}
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			reset := ui.ButtonBase(c.Key("reset-island")).Padding(5, 12).Radius(9).Background(white.Alpha(.10)).Label("恢复默认")
			reset.Children(func() { ui.Text(c, "恢复默认").FontSize(12) })
			if reset.Clicked() {
				a.settings.NotchPosition, a.settings.NotchScale = nil, 0
				n.place()
				if n.win != nil {
					n.win.Invalidate()
				}
			}
			done := ui.ButtonBase(c.Key("finish-island")).Padding(5, 14).Radius(9).Background(white.Alpha(.20)).Label("完成")
			done.Children(func() { ui.Text(c, "完成").FontSize(12).FontWeight(600) })
			if done.Clicked() {
				n.endIslandAdjust()
			}
		})
	})
	if c.Shortcut(0, ui.KeyEscape) {
		n.endIslandAdjust()
	}
}

func (n *notch) endIslandAdjust() {
	n.adjusting, n.open, n.dragStart = false, false, nil
	n.lastInside = time.Time{}
	n.hideAt = time.Now().Add(islandMorph)
	n.place()
	n.a.changed()
}

func (n *notch) islandDragInput(event ui.InputEvent) bool {
	switch event.Kind {
	case ui.InputPointerDown:
		if event.Button != 0 {
			return false
		}
		n.islandDragged = false
		z := n.islandZoom()
		w, _ := n.target()
		pt := cursorPoint()
		n.dragStart = &islandDrag{
			pointer: pt,
			grabX:   (float32(pt.X) - n.screenX - (n.winW-w*z)/2) / z,
			grabY:   (float32(pt.Y) - n.screenY) / z,
		}
	case ui.InputPointerMove, ui.InputPointerUp:
		drag := n.dragStart
		if drag == nil {
			return false
		}
		pt := cursorPoint()
		if event.Kind == ui.InputPointerUp {
			n.dragStart = nil
		}
		if !drag.moved && math.Hypot(float64(pt.X-drag.pointer.X), float64(pt.Y-drag.pointer.Y)) < 4 {
			return true
		}
		drag.moved, n.islandDragged = true, true
		display := n.islandDisplay
		monitor := islandCursorMonitor()
		for _, candidate := range mygo.Screen.Displays() {
			if candidate.ID == monitor {
				display = candidate
				break
			}
		}
		n.islandDisplay = display
		z := n.islandZoom()
		x := int(math.Round(float64(float32(pt.X) - drag.grabX*z)))
		y := int(math.Round(float64(float32(pt.Y) - drag.grabY*z)))
		w, h := n.target()
		sx, sy, dx, dy := islandTravel(display.WorkArea, int(math.Ceil(float64(w*z))), int(math.Ceil(float64(h*z))))
		n.a.settings.NotchPosition = &islandPosition{Display: display.Label, X: islandSnap(x, sx, dx), Y: islandSnap(y, sy, dy)}
		n.placeIsland(display)
		if event.Kind == ui.InputPointerUp && !n.adjusting {
			n.enteredAt, n.lastInside = event.Time, event.Time
			n.a.changed()
		}
	default:
		return false
	}
	return true
}

func (n *notch) islandScreenRect(r ui.Rect, x, y float32) ui.Rect {
	z := n.islandZoom()
	return ui.Rect{X: x + r.X*z, Y: y + r.Y*z, W: r.W * z, H: r.H * z}
}

// The close animation can bring the island back even if hover mode hid it.
func (n *notch) deskReturnTarget() ui.Rect {
	if n.win == nil || !n.a.settings.Notch || n.adjusting {
		return ui.Rect{}
	}
	now := time.Now()
	n.returnUntil = now.Add(1100 * time.Millisecond)
	n.lastInside = n.returnUntil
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
