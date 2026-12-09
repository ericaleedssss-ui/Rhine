package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (n *notch) islandInk() palette {
	return paletteFor(&ui.Theme{Dark: !n.a.settings.NotchLightGlass})
}

func (n *notch) islandOptics() (clear, bend float32) {
	s := &n.a.settings
	clear = float32(s.GlassClear)
	if !s.NotchLightGlass && s.GlassClearDark != nil {
		clear = float32(*s.GlassClearDark)
	}
	return clamp01(clear), clamp01(float32(s.GlassBend))
}

// This HWND has no application backdrop to pass to barGlassShader. Use the
// same tone, clarity and bezel controls over actual composed alpha, without
// capturing the desktop or sampling a stale image while the island moves.
func (n *notch) paintIslandGlass(p *ui.Painter, r ui.Rect, radius float32, ink palette, clear, bend float32, tint ui.Color, wake float32, waking bool) {
	if r.W < 1 || r.H < 1 {
		return
	}
	// Accelerated describes the painter, not the HWND's blend mode. MyGo
	// also presents software frames through a premultiplied DComp surface.
	opaque := !n.edgeAlpha || n.a.opaqueGlass
	base := ui.Hex("#f2f4fa")
	alpha := lerp(.76, .56, clear)
	if ink.dark {
		base, alpha = ui.Hex("#181a24"), lerp(.76, .57, clear)
	}
	if opaque {
		alpha = 1
		if ink.dark {
			base = ui.Hex("#232327")
		}
	}
	path := islandGlassPath(p, r, radius)
	p.FillPath(&path, base.Alpha(alpha))
	// Small, cached lights at opposite corners. Leave the center to the
	// compositor; a full-width gradient would read as a stripe on the bar.
	if !opaque || n.open && n.sheet == islandNoSheet {
		glow := n.island.glowFor(tint)
		inset := 2 / p.Scale()
		p.Clip(ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset), func() {
			p.ImageRegion(glow, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(.23 + .14*bend)})
		})
	}
	// Opposing diagonal catches, transparent in between instead of a
	// continuous outline. Fits inside the existing antialiased silhouette.
	inset := .6 / p.Scale()
	rim := islandGlassPath(p, ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset))
	p.StrokePathGradient(&rim, barGlassRimWide*(.53+.32*bend), ui.LinearGradient{Angle: 124, Stops: []ui.GradientStop{
		{At: 0, Color: white.Alpha(.63 + .16*wake)}, {At: .27, Color: white.Alpha(.05)},
		{At: .70, Color: white.Alpha(0)}, {At: 1, Color: white.Alpha(.23 + .18*bend)},
	}})
	// A single specular pulse spreads along the lip after the same HWND
	// has seated. Keep it local to the capsule, never over Explorer's icons.
	if landing := n.dock.landed; !landing.IsZero() && n.dock.parent != 0 {
		k := clamp01(float32(p.Now().Sub(landing)) / float32(islandDockDuration))
		if k < 1 {
			w := (max(0, r.W-2*radius) + min(6, .32*radius)) * lerp(.25, 1, k)
			h := 1 / p.Scale()
			edge := r.Y + h
			if !n.dockFromBottom(n.dock.slot) {
				edge = r.Y + r.H - 2*h
			}
			p.FillGradient(ui.Rect{X: r.X + (r.W-w)/2, Y: edge, W: w, H: h}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{At: 0, Color: white.Alpha(0)}, {At: .5, Color: white.Alpha(.88 * (1 - k))}, {At: 1, Color: white.Alpha(0)},
			}}, h/2)
			p.After(islandReturnFrame)
		}
	}
	charge := float32(0)
	if waking {
		charge = clamp01(float32(p.Now().Sub(n.wakeAt)) / float32(islandDwell))
	}
	if wake > 0 && r.W > 2*radius+5 {
		w := (r.W - 2*radius) * max(.08, charge)
		p.FillGradient(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + .8, W: w, H: 1}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{At: 0, Color: white.Alpha(0)}, {At: .5, Color: white.Alpha(.68 * wake)}, {At: 1, Color: white.Alpha(0)},
		}}, .5)
	}
	if waking && charge < 1 {
		p.After(islandReturnFrame)
	}
}

func (n *notch) dockFromBottom(s islandDockSlot) bool {
	return s.parent != 0 && float32(s.bar.Min.Y)/s.scale() >= float32(s.display.WorkArea.Y+s.display.WorkArea.Height)-2
}

func (n *notch) dockVisualSize() (w, h float32) {
	if s := n.compactDock(); s.parent != 0 {
		n.dock.visual = s
	}
	if n.dock.visual.parent != 0 {
		return n.dock.visual.size()
	}
	return n.islandDockWidth(), islandDockH
}

func (n *notch) islandHoverZone(px, py float32) bool {
	w, h := n.target()
	z := n.islandZoom()
	w, h = w*z, h*z
	x, y := n.screenX+(n.winW-w)/2, n.screenY
	if s := n.dock.slot; s.parent != 0 {
		z = s.scale()
		left, top := float32(s.box.Min.X)/z, float32(s.box.Min.Y)/z
		right, bottom := float32(s.box.Max.X)/z, float32(s.box.Max.Y)/z
		inSlot := px >= left && px < right && py >= top && py < bottom
		if !n.open && n.sheet == islandNoSheet {
			return !n.dock.hidden && inSlot
		}
		if inSlot {
			return true
		}
		// Connect the two real rectangles, including the taskbar inset and the
		// 10-DIP air gap. Narrow the corridor to their shared horizontal span.
		if px >= max(x, left)-4 && px < min(x+w, right)+4 {
			if n.dockFromBottom(s) && py >= y+h && py < top {
				return true
			}
			if !n.dockFromBottom(s) && py >= bottom && py < y {
				return true
			}
		}
	}
	if w == 0 {
		return math.Abs(float64(px-n.screenX-n.winW/2)) <= float64(n.w0/2) && py >= n.triggerY && py <= n.triggerY+3
	}
	// Keep the hidden-mode preview accessible while crossing from the screen edge.
	if s := n.dock.slot; s.parent == 0 && !n.islandPinned() && n.islandPosition() == nil && px >= x && px < x+w && py >= n.triggerY && py < y {
		return true
	}
	return px >= x-3 && px < x+w+3 && py >= y-3 && py < y+h+3
}

func (n *notch) updateIslandPointer(pt mygo.Point, now time.Time) (inside, changed bool) {
	if n.dragStart != nil || n.returnMove != nil || n.dock.move != nil || n.sheet != islandNoSheet || n.scrub.held || now.Before(n.returnUntil) {
		changed = !n.wakeAt.IsZero()
		n.wakeAt = time.Time{}
		n.lastInside = now
		return true, changed
	}
	inside = n.islandHoverZone(float32(pt.X), float32(pt.Y))
	if inside {
		n.lastInside = now
		if !n.open && !n.hello {
			if n.wakeAt.IsZero() {
				n.wakeAt = now
				return true, true
			}
			if now.Sub(n.wakeAt) >= islandDwell {
				n.open = true
				n.wakeAt = time.Time{}
				return true, true
			}
		}
	} else if !n.wakeAt.IsZero() {
		n.wakeAt = time.Time{}
		if !n.islandPinned() && n.dock.slot.parent == 0 {
			n.hideAt = now.Add(islandMorph)
		}
		changed = true
	} else if n.open && now.Sub(n.lastInside) >= 450*time.Millisecond {
		n.open = false
		changed = true
	}
	return inside, changed
}
