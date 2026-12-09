package app

import (
	"sync"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// barGlass is the glass of the player bar: clearer and bending what shows
// through more than the glass plugin's, whose refraction is fixed. It follows
// the plugin's optics (its lens, normal and tone, see glass.hlsl), with these
// to tell it from them:
//
//   - it hardly blurs, so that what is under the bar can be read through its
//     flat middle;
//   - its curve reaches further in, on a rounder profile, and bends further,
//     so that the edges of the capsule visibly swim;
//   - red and blue bend a little apart, as through a thick lens;
//   - in place of a tint over everything, the lightness of what shows through
//     is squeezed: dark stays as it is, and only what is bright, which would
//     drown the bar's own words, comes down.
//
// clear and bend, from 0 to 1, are the listener's: clearer, it blurs less and
// lets more of what is bright through; bent more, the edge bends further, and
// its curve reaches further in. At 0.5 they are the glass as it was tuned.
type barGlass struct {
	opaque      bool
	dark        bool
	island      bool
	clearMode   bool // untinted island glass, not the player's contrast mask
	floating    bool // keep the text body quiet; concentrate refraction on the rim
	surface     bool // rounded navigation controls and player popovers
	moving      bool // use a tint while the sidebar is changing the player's layout
	clear, bend float32
}

func (a *app) liquidGlass() barGlass {
	return barGlass{opaque: a.opaqueGlass, dark: a.pal.dark, clear: float32(*a.glassClearValue(false)), bend: float32(a.settings.GlassBend)}
}

func (a *app) glassClearValue(write bool) *float64 {
	return a.glassClearFor(a.pal.dark, write)
}

func (a *app) glassClearFor(dark, write bool) *float64 {
	if dark {
		if write && a.settings.GlassClearDark == nil {
			clear := a.settings.GlassClear
			a.settings.GlassClearDark = &clear
		}
		if a.settings.GlassClearDark != nil {
			return a.settings.GlassClearDark
		}
	}
	return &a.settings.GlassClear
}

func (a *app) playerGlassDark() bool {
	return !a.settings.LightGlass
}

func (a *app) playerGlassInk() paneInk {
	return (&app{pal: palette{dark: a.playerGlassDark()}}).inkOn(false)
}

func (a *app) inPlayerBar(r ui.Rect) bool {
	b := a.barBox
	x, y := r.X+r.W/2, r.Y+r.H/2
	return b.W > 0 && b.H > 0 && x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H
}

// sharedGlass uses the player's optics and its darker right-hand shading.
func (a *app) sharedGlass(e ui.Element, radius float32) {
	g := a.liquidGlass()
	g.dark, g.island, g.surface = a.playerGlassDark(), true, true
	e.Radius(radius).Background(ui.Transparent)
	a.applyPlayerGlass(e, g)
}

func (a *app) applyPlayerGlass(e ui.Element, g barGlass) {
	if a.settings.BarFrost && !a.opaqueGlass && !g.moving {
		tint := ui.Hex("#f6f6f8").Alpha(.45)
		if g.dark {
			tint = ui.Hex("#202024").Alpha(.68)
		}
		e.Material(glass.Glass{Tint: tint})
	} else {
		e.Material(g)
	}
}

func (a *app) playerPane(e ui.Element, radius float32) paneInk {
	ink := a.playerGlassInk()
	e.Radius(radius).TextColor(ink.text).Shadow(0, 8, 28, -4, ui.RGBA(0, 0, 0, .4)).Border(.5, ink.line)
	if a.settings.LiquidGlass {
		a.sharedGlass(e, radius)
	} else {
		a.pane(e, radius, false)
		ink = a.inkOn(false)
		e.TextColor(ink.text)
	}
	return ink
}

// How the glass of the bar looks, whatever the listener chose.
const (
	barGlassSpread  = 0.05 // how far apart red and blue bend, of the bend
	barGlassRim     = 0.5  // how lit the rim is
	barGlassRimWide = 1.1  // how wide it is, in DIPs
)

const barGlassSource = `package main

var Bend float
var Bezel float
var Spread float
var Rim float
var RimWide float
var Tone vec4
var Ink vec4
var Corner float
var Surface float
var SurfaceInk float
var RimFloor float

// edge returns how far pos is inside the capsule, and in xy, the way out of
// it, smoothed around its ends.
func edge(pos, half vec2) vec3 {
	q := pos - half
	r := min(Corner, min(half.x, half.y))
	a := abs(q) - (half - vec2(r))
	m := max(a, vec2(0))
	inside := r - length(m) - min(max(a.x, a.y), 0)
	n := vec2(0)
	if m.x > 0.0 || m.y > 0.0 {
		n = sign(q) * m / length(m)
	} else if a.x > a.y {
		n.x = sign(q.x)
	} else {
		n.y = sign(q.y)
	}
	return vec3(n, max(inside, 0))
}

// lens returns how far the surface bends what shows through at x, 0 at the
// edge of the curve to 1 where it starts, the glass plugin's Snell's law over
// a surface that is a circle's rather than Apple's squircle: rounder, it
// keeps bending further in.
func lens(x float) float {
	u := clamp(1.0-x, 0.0, 1.0)
	v := sqrt(max(1.0-u*u, 0.0001))
	n := sqrt(u*u + v*v)
	s := u / n
	c := v / n
	st := s / 1.5
	ct := sqrt(1.0 - st*st)
	return (s*ct - c*st) / (c*ct + s*st) / 1.118034
}

func tone(c vec3) vec3 {
	l := dot(c, vec3(0.2126, 0.7152, 0.0722))
	t := Tone.x + (Tone.y-Tone.x)*(1.0-pow(max(1.0-l, 0.0), Tone.z))
	k := (Tone.y - Tone.x) * Tone.w
	return clamp(vec3(t)+(c-vec3(l))*k, vec3(0), vec3(1))
}

func Fragment(dst vec4, pos vec2) vec4 {
	half := rectSize() / 2.0
	e := edge(pos, half)
	bezel := min(Corner, half.y) * Bezel
	n := e.xy
	t := e.z
	// Only the bevel separates the color channels. The center samples once.
	var sample vec3
	if t < bezel && Bend > 0.0 {
		bend := n * Bend * lens(t/bezel)
		r := backdropSample(pos - bend*(1.0+Spread)).r
		g := backdropSample(pos - bend).g
		b := backdropSample(pos - bend*(1.0-Spread)).b
		sample = vec3(r, g, b)
	} else {
		sample = backdropSample(pos).rgb
	}
	c := tone(sample)
    // A detailed or high-contrast background calls for a little more tint.
    variation := max(max(sample.r, sample.g), sample.b) - min(min(sample.r, sample.g), sample.b)
    c = mix(c, Ink.rgb, variation*0.10)
	// Under what plays and the buttons at the end, what shows through keeps
	// to itself: words over words can't be read, however clear the glass.
	width := rectSize().x
	side := max(width*0.5-220.0, 130.0)
	under := max(1.0-smoothstep(side*0.72, side*1.02, pos.x), 0.7*smoothstep(width-side*0.6, width-side*0.35, pos.x))
	under = mix(under, SurfaceInk, Surface)
	c = mix(c, Ink.rgb, Ink.a*under)
	// The rim, a hairline lit where it faces up or down, and shaded where
	// it faces the sides.
	if Rim > 0.0 && t < 3.0*RimWide {
		x := t / RimWide
		c += (vec3(max(abs(n.y), RimFloor)) - c) * Rim * exp(-x*x)
	}
	return vec4(c, 1)
}
`

var barGlassShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(barGlassSource) })

// PaintMaterial paints the glass over box, a capsule by radii. On the CPU the
// shader, which runs interpreted, would take a good part of a second a frame:
// there it is the plugin's glass, which is drawn natively.
func (g barGlass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if g.opaque {
		tint := ui.Hex("#f6f6f8")
		if g.dark {
			tint = ui.Hex("#232327")
		}
		p.Fill(box, tint, radii[0])
		return
	}
	if g.moving {
		// Use a single translucent fill while the content behind the bar moves.
		tint, rim := ui.Hex("#F6F6F8").Alpha(.76-.12*g.clear), white.Alpha(.35)
		if g.dark {
			tint, rim = ui.Hex("#16161C").Alpha(.75-.18*g.clear), white.Alpha(.12)
		}
		p.Fill(box, tint, radii[0])
		p.Stroke(box, rim, radii[0], .65)
		return
	}
	if !p.Accelerated() {
		tint := ui.RGBA(255, 255, 255, 0.24)
		if g.island && g.dark {
			tint = ui.RGBA(21, 21, 27, 0.65+0.25*(1-g.clear))
		} else if g.dark {
			tint = ui.RGBA(0, 0, 0, 0.32)
		}
		glass.Paint(p, box, radii[0], glass.Glass{Tint: tint})
		return
	}
	// The lightness of black and white through it, how it bends between
	// them, and how much of its colors it keeps.
	tone := [4]float32{0.62 - 0.4*g.clear, 1, 1.2, 1.35}
	if g.dark {
		tone = [4]float32{0.03, 0.32 + 0.48*g.clear, 1.5, 2.4}
	}
	if g.island && g.dark {
		tone[1] = 0.18 + 0.27*g.clear
	}
	blur := 2.8 * (1 - g.clear) * (1 - g.clear)
	ink := [4]float32{0.97, 0.97, 0.98, 0.85}
	if g.dark {
		ink = [4]float32{0.05, 0.05, 0.06, 0.85}
	}
	surface, bend := float32(0), 144*g.bend
	surfaceInk, rimFloor := float32(.82), float32(0)
	if g.surface {
		// Cloudy's surface optics: a light film instead of the player's
		// strong text mask, with refraction limited to the control's size.
		surface, bend = 1, min(144*g.bend, 1.2*min(box.W, box.H)*g.bend, 76*g.bend)
		if !g.dark {
			surfaceInk, rimFloor = .18, .85
		}
	}
	spread, rim := float32(barGlassSpread), float32(barGlassRim)
	if g.clearMode {
		tone = [4]float32{0, 1, 1, 1.04}
		ink[3] = .02
		blur = 1.6 * (1 - g.clear) * (1 - g.clear)
		surfaceInk, rimFloor = .14*(1-g.clear), .42
		spread, rim = .065, rim*(1+.35*g.bend)
	}
	bezel := .33 + .66*g.bend
	if g.floating {
		// The general surface lens can pull opposite edges across a pill
		// at full strength. A short optical bevel keeps the body readable.
		bend = min(bend, 16*g.bend)
		bezel = .32 + .42*g.bend
		spread *= .55
	}
	barGlassShader().Draw(p, box, shader.Options{Radius: radii[0], BackdropBlur: blur, Uniforms: map[string]any{
		"Corner": radii[0], "Surface": surface,
		"SurfaceInk": surfaceInk, "RimFloor": rimFloor,
		"Bend": bend, "Bezel": bezel, "Spread": spread,
		"Rim": rim, "RimWide": barGlassRimWide, "Tone": tone[:], "Ink": ink[:],
	}})
}

func (a *app) refreshGlassOpacity() {
	a.opaqueGlass = !a.settings.IgnoreSystemTransparency && systemGlassOpaque()
}

// materialPreview draws a static backdrop and the same material as the selected control.
func (a *app) materialPreview(c *ui.Context, k *settingsKit, names []string) {
	place := a.glassPreviewPlace
	ui.Row(c.Key("glass-preview-options")).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, "玻璃预览").FontSize(13).TextColor(k.ink.muted)
		k.choose("glass-preview", "预览位置", names[place], names, func(i int) {
			a.glassPreviewPlace = glassLocation(i)
			a.redraw()
		})
	})
	ui.Box(c.Key("material-preview")).Height(94).Radius(14).ClipY().Center().Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 105, From: ui.Hex("#d8a5bd"), To: ui.Hex("#8baacb")}, 14)
		for i := range 7 {
			x := r.X + float32(i+1)*r.W/8
			p.Fill(ui.Rect{X: x, Y: r.Y + 5, W: 2, H: r.H - 10}, white.Alpha(.38), 1)
		}
	}).Children(func() {
		const sampleHeight = 42
		box := ui.Box(c.Key("sample")).Size(164, sampleHeight).Radius(14).Center()
		dark := a.pal.dark || place == glassAnalysis
		choice := a.settings.glassChoice(place)
		if place == glassBar {
			dark = a.playerGlassDark() || choice == glassDefault
			if !a.settings.BarDocked {
				box.Radius(sampleHeight / 2)
			}
		}
		if a.opaqueGlass || choice == glassDefault {
			color := ui.Hex("#f6f6f8")
			if dark {
				color = ui.Hex("#232327")
			}
			box.Background(color)
		} else if choice == glassFrosted {
			tint := ui.Hex("#f6f6f8").Alpha(.58)
			if dark {
				tint = ui.Hex("#232327").Alpha(.68)
			}
			box.Material(glass.Glass{Tint: tint})
		} else {
			g := a.liquidGlass()
			g.dark, g.surface = dark, true
			g.island = place == glassBar && !a.settings.BarDocked
			box.Material(g)
		}
		box.Children(func() {
			ink := a.inkOn(dark)
			ui.Text(c, names[place]).FontSize(13).FontWeight(600).TextColor(ink.text)
		})
	})
}
