package app

import (
	"time"

	"github.com/egoist/mygo"
)

type floatSpot struct {
	x, y    int
	display mygo.Display
}

// Fit to the display containing the window's center, or the one with the
// most overlap. A window wholly outside the work areas needs a default spot.
func fitFloat(displays []mygo.Display, x, y, w, h int) (floatSpot, bool) {
	return fitFloatArea(displays, x, y, w, h, false)
}

func fitFloatArea(displays []mygo.Display, x, y, w, h int, coverTaskbar bool) (floatSpot, bool) {
	best, overlap := -1, 0
	cx, cy := x+w/2, y+h/2
	for i, d := range displays {
		if coverTaskbar {
			d = deskDisplayArea(d)
		}
		r := d.WorkArea
		if cx >= r.X && cx < r.X+r.Width && cy >= r.Y && cy < r.Y+r.Height {
			best = i
			break
		}
		ow := max(0, min(x+w, r.X+r.Width)-max(x, r.X))
		oh := max(0, min(y+h, r.Y+r.Height)-max(y, r.Y))
		if ow*oh > overlap {
			best, overlap = i, ow*oh
		}
	}
	if best < 0 {
		return floatSpot{x: x, y: y}, false
	}
	d := displays[best]
	if coverTaskbar {
		d = deskDisplayArea(d)
	}
	return clampFloat(d, x, y, w, h), true
}

func deskDisplayArea(d mygo.Display) mygo.Display {
	if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
		d.WorkArea = d.Bounds
	}
	return d
}

func fitSavedDesk(displays []mygo.Display, x, y, w, h int, label string) (floatSpot, bool) {
	if label == "" {
		if x != 0 || y != 0 {
			return fitFloatArea(displays, x, y, w, h, true)
		}
		return floatSpot{}, false
	}
	for i := range displays {
		if displays[i].Label == label {
			return fitFloatArea(displays[i:i+1], x, y, w, h, true)
		}
	}
	return floatSpot{}, false
}

func clampFloat(d mygo.Display, x, y, w, h int) floatSpot {
	r := d.WorkArea
	x = max(r.X, min(x, r.X+r.Width-w))
	y = max(r.Y, min(y, r.Y+r.Height-h))
	return floatSpot{x: x, y: y, display: d}
}

func defaultFloat(d mygo.Display, w, h int) floatSpot {
	r := d.WorkArea
	x, foot := r.X+(r.Width-w)/2, 40
	return clampFloat(d, x, r.Y+r.Height-h-foot, w, h)
}

func floatDisplay(win *mygo.Window, displays []mygo.Display) (mygo.Display, bool) {
	if id := floatMonitorID(win); id != 0 {
		for _, display := range displays {
			if display.ID == id {
				return display, true
			}
		}
		return mygo.Display{}, false
	}
	b := win.Bounds()
	pos, ok := fitFloat(displays, b.X, b.Y, b.Width, b.Height)
	return pos.display, ok
}

func (a *app) refitFloats() {
	win := a.deskWin
	displays := mygo.Screen.Displays()
	if win == nil || len(displays) == 0 {
		return
	}
	b := win.Bounds()
	d, ok := floatDisplay(win, displays)
	if !ok {
		a.placeDesk(a.deskSpot(0, 0))
		a.placeDeskMore()
		return
	}
	keep := a.deskBodyRect(a.desk.vertical, b.Width)
	pos := clampFloat(deskDisplayArea(d), b.X+int(keep.X), b.Y+int(keep.Y), int(keep.W), int(keep.H))
	pos.x -= int(keep.X)
	pos.y -= int(keep.Y)
	if pos.x != b.X || pos.y != b.Y {
		a.placeDesk(pos.x, pos.y)
		a.placeDeskMore()
	}
}

func (a *app) resetFloatSpots() {
	s := &a.settings
	s.DeskX, s.DeskY, s.DeskDisplay = 0, 0, ""
	if mygo.App.IsReady() && a.deskWin != nil {
		a.placeDesk(a.deskSpot(0, 0))
	}
	if a.notch != nil && a.notch.edge && a.notch.win != nil {
		a.notch.resetIslandPosition(time.Now())
		return
	}
	s.NotchPosition = nil
	a.changed()
}

func fitDeskTurn(old mygo.Rectangle, w, h int) (x, y int) {
	x, y = old.X+(old.Width-w)/2, old.Y+(old.Height-h)/2
	if mygo.App.IsReady() {
		if pos, ok := fitFloatArea(mygo.Screen.Displays(), old.X, old.Y, old.Width, old.Height, true); ok {
			pos = clampFloat(pos.display, x, y, w, h)
			return pos.x, pos.y
		}
	}
	return x, y
}
