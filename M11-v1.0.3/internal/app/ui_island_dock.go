package app

import (
	"image"
	"math"
	"time"

	"github.com/egoist/mygo"
)

const islandDockDuration = 340 * time.Millisecond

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
	landed                time.Time
	landing               bool
	request               uintptr
	noGap                 bool
	parent                uintptr
	hidden                bool
	move                  *islandDockMove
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

func (n *notch) setDockPreview(s islandDockSlot) {
	old := n.dock.preview
	n.dock.preview = s
	if n.win != nil && (old.parent != s.parent || old.box.Size() != s.box.Size() || old.scale() != s.scale()) {
		n.win.Invalidate()
	}
}

func (n *notch) compactDock() islandDockSlot {
	if s := n.dock.preview; s.parent != 0 {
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

func (n *notch) animateDock() {
	s := n.dock.slot
	n.islandDisplay = s.display
	x, y := n.dockCoordinates(s)
	m := &islandDockMove{start: time.Now(), fromX: n.screenX, fromY: n.screenY, toX: x, toY: y}
	n.dock.move = m
	n.win.Invalidate()
	n.scheduleDockFrame(m)
}

func (n *notch) scheduleDockFrame(m *islandDockMove) {
	elapsed := time.Since(m.start)
	next := min(islandDockDuration, (elapsed/islandReturnFrame+1)*islandReturnFrame)
	time.AfterFunc(max(0, next-elapsed), func() {
		mygo.RunOnMain(func() {
			if n.dock.move != m || n.win == nil || n.a.quitting {
				return
			}
			k := clamp01(float32(time.Since(m.start)) / float32(islandDockDuration))
			ease := 1 - (1-k)*(1-k)*(1-k)
			n.screenX, n.screenY = lerp(m.fromX, m.toX, ease), lerp(m.fromY, m.toY, ease)
			n.applyIslandPosition()
			if k < 1 {
				n.scheduleDockFrame(m)
				return
			}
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
	if n.open || n.sheet != islandNoSheet || n.dock.slot.parent == 0 || n.dock.hidden || !n.detachDockWindow() {
		return
	}
	n.open = true
	n.wakeAt = time.Time{}
	n.lastInside = time.Now()
	n.animateDock()
}

func (n *notch) clearDock() bool {
	if !n.detachDockWindow() {
		return false
	}
	n.dock.slot, n.dock.preview, n.dock.move = islandDockSlot{}, islandDockSlot{}, nil
	n.dock.hidden, n.dock.landing = false, false
	n.dock.landed = time.Time{}
	return true
}
