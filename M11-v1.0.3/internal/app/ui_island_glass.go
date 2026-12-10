package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (s *settings) islandGlassMode() string {
	switch s.NotchGlassMode {
	case "dark", "light", "clear":
		return s.NotchGlassMode
	}
	if s.NotchLightGlass {
		return "light"
	}
	return "dark"
}

func (n *notch) islandInk() palette {
	mode := n.a.settings.islandGlassMode()
	dark := mode != "light"
	if mode == "clear" {
		dark = n.a.pal.dark // system appearance is the fallback without a trustworthy backdrop sample
	}
	return paletteFor(&ui.Theme{Dark: dark})
}

func (n *notch) islandClearMode() bool {
	return n.a.settings.islandGlassMode() == "clear" && n.edgeAlpha && !n.a.opaqueGlass
}

func (n *notch) islandGlassTransmits(clear float32) bool {
	return n.islandClearMode() || n.edgeAlpha && !n.a.opaqueGlass && clear > 0
}

func (n *notch) islandOptics() (clear, bend float32) {
	clear = float32(*n.a.glassClearFor(n.islandInk().dark, false))
	return clamp01(clear), clamp01(float32(n.a.settings.GlassBend))
}

// paintIslandGlass renders Rhine's real GPU barGlassShader (Snell's-law edge
// refraction, RGB dispersion, tone curve and directional rim) whenever a clean
// desktop/taskbar backdrop covers the panel, and falls back to crystal-clear
// composed DirectComposition glass (or solid surface when transparency is off)
// without muddy color casts.
func (n *notch) paintIslandGlass(p *ui.Painter, r ui.Rect, panelLeft, panelTop, radius, zoom float32, ink palette, clear, bend float32, tint ui.Color, wake float32, waking bool, immerse float32) {
	if r.W < 1 || r.H < 1 {
		return
	}
	opaque, clearMode := !n.edgeAlpha || n.a.opaqueGlass, n.islandClearMode()
	refracted := false
	if !opaque {
		refracted = n.paintIslandBackdrop(p, r, panelLeft, panelTop, radius, zoom)
	}
	if refracted {
		// Real Rhine barGlassShader on the GPU: exact Snell's law lens refraction,
		// chromatic dispersion, tone compression and directional rim.
		extraBend := .28 * immerse
		g := barGlass{
			dark:      ink.dark,
			island:    true,
			clearMode: clearMode,
			floating:  n.dock.slot.parent == 0 && n.dragStart == nil && !n.dock.landing && r.H <= islandMiniH+2,
			surface:   true,
			clear:     clear,
			bend:      min(1, bend+extraBend),
		}
		g.PaintMaterial(p, r, [4]float32{radius, radius, radius, radius})
	} else {
		// Live composed alpha fallback (e.g. stationary floating pill over live
		// changing windows) or opaque mode: crisp obsidian / luminous pearl glass
		// with genuine live transmission and zero muddy color cast.
		base := ui.Hex("#f6f8fd")
		alpha := lerp(.72, .44, clear)
		if ink.dark {
			base, alpha = ui.Hex("#0d0f16"), lerp(.74, .46, clear)
		}
		if clearMode {
			alpha = lerp(.22, .06, clear)
		}
		if opaque {
			alpha = 1
			if ink.dark {
				base = ui.Hex("#232327")
			} else {
				base = ui.Hex("#f6f6f8")
			}
		}
		path := islandGlassPath(p, r, radius)
		p.FillPath(&path, base.Alpha(alpha))
		// Subtle vertical optical depth sheen & inner lens edge inside the crystal surface.
		if !opaque {
			p.Clip(r, radius, func() {
				topSheen := white.Alpha(.08 + .04*wake)
				botSheen := ui.RGBA(0, 0, 0, .14)
				if !ink.dark {
					topSheen = white.Alpha(.16)
					botSheen = ui.RGBA(18, 22, 34, .05)
				}
				p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{At: 0, Color: topSheen},
					{At: .28, Color: white.Alpha(0)},
					{At: 1, Color: botSheen},
				}}, 0)
				// Subtle tight inner refraction bevel hugging the outer specular rim.
				ringInset := 1.15 / p.Scale()
				if r.W > 2*ringInset+4 && r.H > 2*ringInset+4 {
					inner := islandGlassPath(p, ui.Rect{X: r.X + ringInset, Y: r.Y + ringInset, W: r.W - 2*ringInset, H: r.H - 2*ringInset}, max(0, radius-ringInset))
					innerTop := white.Alpha(.09 + .07*bend)
					innerBot := white.Alpha(.04 + .04*bend)
					if !ink.dark {
						innerTop = white.Alpha(.20 + .08*bend)
						innerBot = ui.RGBA(28, 36, 56, .05)
					}
					p.StrokePathGradient(&inner, 1.3*(.7+.3*bend), ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{At: 0, Color: innerTop},
						{At: .28, Color: white.Alpha(0)},
						{At: .76, Color: white.Alpha(0)},
						{At: 1, Color: innerBot},
					}})
				}
			})
		}
	}

	// Cover-tinted soft ambient glow (subtle when compact, richer when expanded).
	if !clearMode && (!opaque || n.open && n.sheet == islandNoSheet) && r.H > 10 {
		glow := n.island.glowFor(tint)
		inset := 1.5 / p.Scale()
		glowAlpha := float32(.18 + .10*bend)
		if n.open && n.sheet == islandNoSheet {
			glowAlpha = .56
			if !ink.dark {
				glowAlpha = .28
			}
		} else if !ink.dark {
			glowAlpha = .12
		}
		p.Clip(ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset), func() {
			p.ImageRegion(glow, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(glowAlpha)})
		})
	}

	// Directional specular glass rim matching barGlassShader's abs(n.y) light catch:
	// crisp specular top edge, airy transparent flanks, softer bottom reflection.
	if !refracted || wake > .01 {
		inset := .6 / p.Scale()
		rim := islandGlassPath(p, ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset))
		topRim := white.Alpha(.54 + .24*wake)
		botRim := white.Alpha(.20 + .16*bend)
		if !ink.dark {
			topRim = white.Alpha(.88)
			botRim = ui.RGBA(20, 24, 36, .16)
		}
		if refracted {
			// Subtle extra brighten on top edge while hover-waking over shader rim.
			topRim = white.Alpha(.36 * wake)
			botRim = white.Alpha(.12 * wake)
		}
		p.StrokePathGradient(&rim, barGlassRimWide*(.65+.25*bend), ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{At: 0, Color: topRim},
			{At: .28, Color: white.Alpha(.04)},
			{At: .74, Color: white.Alpha(0)},
			{At: 1, Color: botRim},
		}})
	}

	// Live drag-immersion meniscus glow as the capsule presses through the taskbar lip.
	if immerse > .02 && n.dock.preview.parent != 0 {
		bottomBar := n.dockFromBottom(n.dock.preview)
		w := r.W * lerp(.38, .92, immerse)
		h := max(1.8, 2.0/p.Scale())
		edge := r.Y + r.H - h - .6
		washAngle := float32(0) // bottom -> upward inward wash
		if !bottomBar {
			edge = r.Y + .6
			washAngle = 180
		}
		p.Clip(r, radius, func() {
			p.FillGradient(r, ui.LinearGradient{Angle: washAngle, Stops: []ui.GradientStop{
				{At: 0, Color: white.Alpha(.20 * immerse)},
				{At: .34, Color: white.Alpha(0)},
			}}, 0)
			p.FillGradient(ui.Rect{X: r.X + (r.W-w)/2, Y: edge, W: w, H: h}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{At: 0, Color: white.Alpha(0)},
				{At: .35, Color: white.Alpha(.78 * immerse)},
				{At: .5, Color: islandAccent.Mix(white, .62).Alpha(.86 * immerse)},
				{At: .65, Color: white.Alpha(.78 * immerse)},
				{At: 1, Color: white.Alpha(0)},
			}}, h/2)
		})
	}

	// Optical Immersion landing pulse: luminous taskbar-lip sweep + inner glass
	// light wash + perimeter flash when the capsule seats cleanly in Explorer.
	if landing := n.dock.landed; !landing.IsZero() && n.dock.parent != 0 {
		const pulseDuration = 660 * time.Millisecond
		k := clamp01(float32(p.Now().Sub(landing)) / float32(pulseDuration))
		if k < 1 {
			ease := ui.EaseOut(k)
			fade := (1 - k) * (1 - k)
			bottomBar := n.dockFromBottom(n.dock.slot)
			w := r.W * lerp(.16, 1.0, ease)
			h := max(2.2, 2.4/p.Scale())
			edge := r.Y + .6
			washAngle := float32(180) // top -> downward inward wash
			if !bottomBar {
				edge = r.Y + r.H - h - .6
				washAngle = 0
			}
			// Inner glass light wave + razor-bright lip beam clipped cleanly to the pill arc.
			p.Clip(r, radius, func() {
				p.FillGradient(r, ui.LinearGradient{Angle: washAngle, Stops: []ui.GradientStop{
					{At: 0, Color: white.Alpha(.34 * fade)},
					{At: .45, Color: islandAccent.Mix(white, .72).Alpha(.10 * fade)},
					{At: 1, Color: white.Alpha(0)},
				}}, 0)
				p.FillGradient(ui.Rect{X: r.X + (r.W-w)/2, Y: edge, W: w, H: h}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{At: 0, Color: white.Alpha(0)},
					{At: .28, Color: white.Alpha(.96 * fade)},
					{At: .5, Color: islandAccent.Mix(white, .52).Alpha(.98 * fade)},
					{At: .72, Color: white.Alpha(.96 * fade)},
					{At: 1, Color: white.Alpha(0)},
				}}, h/2)
			})
			// Crisp perimeter specular flash decaying across the bevel.
			inset := .6 / p.Scale()
			flashRim := islandGlassPath(p, ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, max(0, radius-inset))
			p.StrokePath(&flashRim, 1.35, white.Alpha(.50*fade))
			p.AnimationFrame()
		}
	}

	// Hover dwell charging arc: delicate luminous highlight spreading outward
	// along the top rim over the 850ms dwell before expanding.
	charge := float32(0)
	if waking {
		charge = clamp01(float32(p.Now().Sub(n.wakeAt)) / float32(islandDwell))
	}
	if wake > 0 && r.W > 2*radius+6 {
		w := (r.W - 2*radius) * max(.08, charge)
		p.FillGradient(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + .9, W: w, H: 1.5}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{At: 0, Color: white.Alpha(0)},
			{At: .35, Color: white.Alpha(.82 * wake)},
			{At: .65, Color: islandAccent.Mix(white, .35).Alpha(.85 * wake)},
			{At: 1, Color: white.Alpha(0)},
		}}, .75)
	}
	if waking && charge < 1 {
		p.AnimationFrame()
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
		if px >= max(x, left)-6 && px < min(x+w, right)+6 {
			if n.dockFromBottom(s) && py >= y+h-2 && py < top+2 {
				return true
			}
			if !n.dockFromBottom(s) && py >= bottom-2 && py < y+2 {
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
	return px >= x-4 && px < x+w+4 && py >= y-4 && py < y+h+4
}

func (n *notch) updateIslandPointer(pt mygo.Point, now time.Time) (inside, changed bool) {
	if n.dragStart != nil || n.returnMove != nil || n.dock.move != nil || n.sheet != islandNoSheet || n.scrub.held || n.a.mini.fold != nil || now.Before(n.returnUntil) {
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
	} else if n.open && !n.a.settings.NotchPinOpen && now.Sub(n.lastInside) >= 450*time.Millisecond {
		n.open = false
		changed = true
	}
	return inside, changed
}
