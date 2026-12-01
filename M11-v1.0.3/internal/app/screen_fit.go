package app

import "github.com/egoist/mygo"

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

func defaultFloat(d mygo.Display, w, h int, mini bool) floatSpot {
	r := d.WorkArea
	x, foot := r.X+(r.Width-w)/2, 40
	if mini {
		x, foot = r.X+r.Width-w-24, 24
	}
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

func (a *app) floatingSpot(x, y, w, h int, label string, mini bool) floatSpot {
	if !mygo.App.IsReady() {
		return floatSpot{x: x, y: y}
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return floatSpot{x: x, y: y}
	}
	preferred := displays[0]
	if mini && a.win != nil && a.win.IsVisible() && !a.win.IsMinimized() {
		if d, ok := floatDisplay(a.win, displays); ok {
			preferred = d
			displays = []mygo.Display{d}
		}
	}
	if label != "" {
		for _, d := range displays {
			if d.Label == label {
				if pos, ok := fitFloat([]mygo.Display{d}, x, y, w, h); ok {
					return pos
				}
				break
			}
		}
	} else if x != 0 || y != 0 {
		if pos, ok := fitFloat(displays, x, y, w, h); ok {
			return pos
		}
	}
	return defaultFloat(preferred, w, h, mini)
}

func rememberFloatSpot(win *mygo.Window, x, y *int, label *string) {
	var lastMonitor int64
	win.OnMove(func() {
		if !win.IsVisible() {
			return
		}
		b := win.Bounds()
		*x, *y = b.X, b.Y
		if id := floatMonitorID(win); id > 0 && id != lastMonitor {
			lastMonitor = id
			if display, ok := floatDisplay(win, mygo.Screen.Displays()); ok {
				*label = display.Label
			}
		}
	})
}

func (a *app) refitFloats() {
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return
	}
	refit := func(win *mygo.Window, mini bool) {
		if win == nil {
			return
		}
		b := win.Bounds()
		d, ok := floatDisplay(win, displays)
		if !ok && !mini {
			a.placeDesk(a.deskSpot(0, 0))
			a.placeDeskMore()
			return
		}
		if !ok {
			defaultFloat(displays[0], b.Width, b.Height, mini).apply(win)
			return
		}
		pos := clampFloat(d, b.X, b.Y, b.Width, b.Height)
		if !mini {
			keep := a.deskBodyRect(a.desk.vertical, b.Width)
			pos = clampFloat(deskDisplayArea(d), b.X+int(keep.X), b.Y+int(keep.Y), int(keep.W), int(keep.H))
			pos.x -= int(keep.X)
			pos.y -= int(keep.Y)
		}
		if pos.x != b.X || pos.y != b.Y {
			if mini {
				pos.apply(win)
			} else {
				a.placeDesk(pos.x, pos.y)
				a.placeDeskMore()
			}
		}
	}
	refit(a.deskWin, false)
	refit(a.miniWin, true)
}

func (a *app) resetFloatSpots() {
	s := &a.settings
	s.DeskX, s.DeskY, s.MiniX, s.MiniY = 0, 0, 0, 0
	s.DeskDisplay, s.MiniDisplay = "", ""
	if mygo.App.IsReady() {
		primary := mygo.Screen.PrimaryDisplay()
		if a.deskWin != nil {
			a.placeDesk(a.deskSpot(0, 0))
		}
		if a.miniWin != nil {
			defaultFloat(primary, miniW, miniH, true).apply(a.miniWin)
		}
	}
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
