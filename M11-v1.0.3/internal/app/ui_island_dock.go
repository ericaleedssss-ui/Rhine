package app

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo"
)

const islandDockDuration = 230 * time.Millisecond

type islandDockSlot struct {
	parent   uintptr
	bar, box image.Rectangle // physical screen pixels
	display  mygo.Display
}

type islandDockLayout struct {
	parent   uintptr
	bar      image.Rectangle
	occupied []image.Rectangle
	at       time.Time
}

type islandDockState struct {
	layout                islandDockLayout
	probing               bool
	preview, slot, visual islandDockSlot
	previewCompact        bool
	immerse               float32 // 0..1 approach depth while dragging toward the taskbar
	landed                time.Time
	landing               bool
	request               uintptr
	noGap                 bool
	parent                uintptr
	hidden                bool
	move                  *islandDockMove
	// Single-HWND VSync bloom state for bottom-taskbar expand/collapse.
	bloomJump  bool
	jumpX      float32
	jumpY      float32
	curOffX    float32
	curOffY    float32
	collapsing bool
	completing bool
	lyrics     islandDockLyricsState
}

type islandDockMove struct {
	start                  time.Time
	fromX, fromY, toX, toY float32
}

// Subtract occupied intervals and only accept the gap the user is pointing at.
// At rest, retain the selected gap; don't jump the capsule over system buttons.
func islandTaskbarGap(bar image.Rectangle, occupied []image.Rectangle, x, preferred, minWidth, height, pad int) image.Rectangle {
	left, right := bar.Min.X+pad, bar.Max.X-pad
	if x < left || x >= right || height > bar.Dy()-2*pad || height <= 0 {
		return image.Rectangle{}
	}
	for _, item := range occupied {
		if item = item.Intersect(bar); item.Empty() {
			continue
		}
		lo, hi := item.Min.X-pad, item.Max.X+pad
		switch {
		case x >= lo && x < hi:
			return image.Rectangle{}
		case hi <= x:
			left = max(left, hi)
		case lo > x:
			right = min(right, lo)
		}
	}
	room := right - left
	if room < minWidth {
		return image.Rectangle{}
	}
	w := min(preferred, room)
	if w < 110*height/32 {
		w = minWidth // leave the remaining gap free when there's no room for text
	}
	x = min(right-w, max(left, x-w/2))
	y := bar.Min.Y + (bar.Dy()-height)/2
	return image.Rect(x, y, x+w, y+height)
}

func (n *notch) islandDockWidth() float32 {
	return [...]float32{240, 316, 396}[n.islandWidthPreset()]
}

func (n *notch) islandDockBox(bar image.Rectangle, occupied []image.Rectangle, x int, scale float32) image.Rectangle {
	px := func(d float32) int { return int(math.Round(float64(d * scale))) }
	pad := px(3)
	h := min(px(islandDockH), bar.Dy()-2*pad)
	return islandTaskbarGap(bar, occupied, x, px(n.islandDockWidth()), h, h, pad)
}

func (n *notch) setIslandWidth(label string) {
	if n.a.settings.NotchWidth == label {
		return
	}
	n.a.settings.NotchWidth = label
	if n.dock.slot.parent != 0 {
		n.clearIslandDockBackdrop()
		n.maintainDock()
	}
	if n.win != nil {
		n.win.Invalidate()
	}
	n.a.changed()
}

func (s islandDockSlot) scale() float32 { return max(1, float32(s.display.ScaleFactor)) }
func (s islandDockSlot) size() (float32, float32) {
	return float32(s.box.Dx()) / s.scale(), float32(s.box.Dy()) / s.scale()
}

func islandDockSmooth(t float32) float32 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

func (n *notch) setDockPreview(s islandDockSlot) {
	old := n.dock.preview
	n.dock.preview = s
	if s.parent == 0 {
		n.dock.immerse, n.dock.previewCompact = 0, false
	}
	if n.win != nil && (old.parent != s.parent || old.box.Size() != s.box.Size() || old.scale() != s.scale() || s.parent != 0) {
		n.win.Invalidate()
	}
}

// The logical origin belongs to the pill, not the transparent backing HWND.
// Keep the whole backing surface on the selected monitor even at its edges;
// otherwise Windows can choose an adjacent monitor's DPI mid-gesture.
func (n *notch) islandWindowOrigin() (x, y float32) {
	x, y = n.screenX, n.screenY
	if !n.edgeAlpha {
		return
	}
	if s := n.dock.preview; s.parent != 0 {
		y = min(y, float32(s.box.Min.Y)/s.scale())
	}
	bounds := n.islandDisplay.Bounds
	if bounds.Width >= int(n.winW) {
		x = min(float32(bounds.X+bounds.Width)-n.winW, max(float32(bounds.X), x))
	}
	if bounds.Height >= int(n.winH) {
		y = min(float32(bounds.Y+bounds.Height)-n.winH, max(float32(bounds.Y), y))
	}
	return x, y
}

func (n *notch) compactDock() islandDockSlot {
	if s := n.dock.preview; s.parent != 0 && n.dock.previewCompact {
		return s
	}
	if !n.open && n.sheet == islandNoSheet {
		return n.dock.slot
	}
	return islandDockSlot{}
}

func (n *notch) dockCoordinates(s islandDockSlot) (x, y float32) {
	z := s.scale()
	center := float32(s.box.Min.X+s.box.Dx()/2) / z
	y = float32(s.box.Min.Y) / z
	if (n.open || n.sheet != islandNoSheet) && n.dock.preview.parent == 0 {
		area := s.display.WorkArea
		w, h := n.target()
		w, h = w*n.islandZoom(), h*n.islandZoom()
		center = min(float32(area.X+area.Width)-w/2, max(float32(area.X)+w/2, center))
		if s.bar.Min.Y >= int(math.Round(float64(float32(area.Y+area.Height)*z)))-2 {
			y = float32(area.Y+area.Height-islandGap) - h
		} else {
			y = float32(area.Y + islandGap)
		}
	}
	return center - n.winW/2, y
}

func (n *notch) placeDock(s islandDockSlot) {
	n.islandDisplay = s.display
	n.screenX, n.screenY = n.dockCoordinates(s)
	n.applyIslandPosition()
}

// beginDockExpand detaches from Explorer and positions the HWND once at the
// expanded destination so the entire bottom-up bloom runs on a single VSync
// GPU clock without per-frame SetWindowPos jitter.
func (n *notch) beginDockExpand() bool {
	s := n.dock.slot
	if s.parent == 0 {
		return false
	}
	tw, th := n.target()
	wasSeated := n.dock.parent != 0
	if wasSeated {
		n.captureIslandOpenBackdrop(s, tw, th)
	}
	if !n.detachDockWindow() {
		return false
	}
	n.islandDisplay = s.display
	n.dock.move = nil
	n.dock.collapsing = false
	n.dock.completing = false
	if !n.dockFromBottom(s) {
		n.animateDock()
		return true
	}
	z := n.islandZoom()
	scale := s.scale()
	var curTop, curCX float32
	if wasSeated {
		curTop = float32(s.box.Min.Y) / scale
		curCX = float32(s.box.Min.X+s.box.Dx()/2) / scale
	} else {
		curTop = n.screenY + n.dock.curOffY*z
		curCX = n.screenX + n.winW/2 + n.dock.curOffX*z
	}
	expX, expY := n.dockCoordinates(s)
	jumpY := (curTop - expY) / z
	jumpX := (curCX - (expX + n.winW/2)) / z
	// Fall back to window glide if the vertical span exceeds our backing HWND.
	if jumpY < 0 || jumpY*z+islandDockH > n.winH-2 {
		n.animateDock()
		return true
	}
	n.screenX, n.screenY = expX, expY
	n.dock.jumpX, n.dock.jumpY = jumpX, jumpY
	n.dock.curOffX, n.dock.curOffY = jumpX, jumpY
	n.dock.bloomJump = true
	n.applyIslandPosition()
	if n.win != nil {
		n.win.Invalidate()
	}
	return true
}

// beginDockCollapse smoothly folds the expanded panel back into the taskbar
// slot inside the same fixed HWND, handing it back to Explorer once settled.
func (n *notch) beginDockCollapse() {
	s := n.dock.slot
	if s.parent == 0 || n.dock.parent != 0 {
		return
	}
	if !n.dockFromBottom(s) {
		n.animateDock()
		return
	}
	scale := s.scale()
	slotTop := float32(s.box.Min.Y) / scale
	if slotTop < n.screenY || slotTop-n.screenY+islandDockH > n.winH-2 {
		n.animateDock()
		return
	}
	n.dock.move = nil
	n.dock.collapsing = true
	n.dock.completing = false
	if n.win != nil {
		n.win.Invalidate()
	}
	// Safety completion watchdog if the window is occluded and pauses paints.
	time.AfterFunc(islandDockCollapseMorph+70*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if n.dock.collapsing && !n.dock.completing && !n.open && n.sheet == islandNoSheet {
				n.completeDockCollapse()
			}
		})
	})
}

func (n *notch) completeDockCollapse() {
	n.dock.completing = false
	if !n.dock.collapsing || n.open || n.sheet != islandNoSheet || n.dock.slot.parent == 0 || n.a.quitting {
		return
	}
	n.dock.collapsing = false
	n.clearIslandOpenBackdrop()
	n.dock.jumpX, n.dock.jumpY = 0, 0
	n.dock.curOffX, n.dock.curOffY = 0, 0
	n.dock.bloomJump = true
	n.placeDock(n.dock.slot)
	if n.win != nil {
		n.finishDock()
		n.poll()
	}
}

func (n *notch) animateDock() {
	s := n.dock.slot
	n.islandDisplay = s.display
	x, y := n.dockCoordinates(s)
	m := &islandDockMove{start: time.Now(), fromX: n.screenX, fromY: n.screenY, toX: x, toY: y}
	n.dock.move = m
	n.dock.collapsing = false
	n.dock.completing = false
	if n.win != nil {
		n.win.Invalidate()
	}
	// Safety completion watchdog in case the window is hidden or occluded;
	// while visible, stepDockMove advances every display VSync frame inside islandView.
	n.scheduleDockWatchdog(m)
}

func (n *notch) stepDockMove(now time.Time) bool {
	m := n.dock.move
	if m == nil || n.win == nil || n.a.quitting {
		return false
	}
	k := clamp01(float32(now.Sub(m.start)) / float32(islandDockDuration))
	ease := 1 - (1-k)*(1-k)*(1-k)
	n.screenX, n.screenY = lerp(m.fromX, m.toX, ease), lerp(m.fromY, m.toY, ease)
	n.applyIslandPosition()
	if n.dock.landing {
		n.keepDockOverTaskbar()
	}
	if k < 1 {
		return true
	}
	n.dock.move = nil
	time.AfterFunc(0, func() {
		mygo.RunOnMain(func() {
			if n.win == nil || n.a.quitting || n.dock.move != nil {
				return
			}
			if !n.open && n.sheet == islandNoSheet {
				n.finishDock()
			} else {
				n.lastInside = time.Now()
			}
			n.poll()
		})
	})
	return false
}

func (n *notch) scheduleDockWatchdog(m *islandDockMove) {
	time.AfterFunc(islandDockDuration+24*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if n.dock.move != m || n.win == nil || n.a.quitting {
				return
			}
			n.screenX, n.screenY = m.toX, m.toY
			n.applyIslandPosition()
			n.dock.move = nil
			if !n.open && n.sheet == islandNoSheet {
				n.finishDock()
			} else {
				n.lastInside = time.Now()
			}
			n.poll()
		})
	})
}

func (n *notch) openDock() {
	if n.open || n.sheet != islandNoSheet || n.dock.slot.parent == 0 || n.dock.hidden {
		return
	}
	n.open = true
	n.wakeAt = time.Time{}
	n.lastInside = time.Now()
	if !n.beginDockExpand() {
		n.open = false
		return
	}
	n.poll()
}

func (n *notch) clearDock() bool {
	if !n.detachDockWindow() {
		return false
	}
	n.dock.slot, n.dock.preview, n.dock.move = islandDockSlot{}, islandDockSlot{}, nil
	n.dock.immerse, n.dock.previewCompact = 0, false
	n.dock.hidden, n.dock.landing = false, false
	n.dock.collapsing, n.dock.completing, n.dock.bloomJump = false, false, false
	n.dock.jumpX, n.dock.jumpY, n.dock.curOffX, n.dock.curOffY = 0, 0, 0, 0
	n.dock.landed = time.Time{}
	n.clearIslandOpenBackdrop()
	n.clearIslandDockBackdrop()
	return true
}
