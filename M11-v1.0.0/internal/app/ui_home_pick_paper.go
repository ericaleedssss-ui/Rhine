// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

func (a *app) discoveryPickPaper(paper ui.Element, art *artwork, indexWidth, u float32, reduced bool) {
	base := ui.Hex("#F5F4F7")
	if a.pal.dark {
		base = a.pal.bg.Mix(a.pal.text, .09)
	}
	glass := a.homeGlass()
	wash := discoveryCoverWash(art, a.pal.dark)
	if !reduced {
		wash = paper.AnimateColor("cover-wash", wash, ui.Animation{Duration: pickCoverWipe, Ease: discoveryStrike})
	}
	var prism, pearl ui.Color
	if wash.A > 0 {
		prism, pearl = homeTicketFoilColors(wash)
	}
	paths := &a.homeSections.recommendationPaper
	paper.Draw(func(p *ui.Painter, r ui.Rect) {
		seam := r.W - indexWidth
		paths.layout(r.W, r.H, seam, discoveryCorner*u, u, p.Scale())
		p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
			if glass {
				paths.fillGradient(p, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{At: 0, Color: base.Alpha(.66)}, {At: 1, Color: base.Alpha(.52)},
				}})
			} else {
				paths.fill(p, base)
			}
			if wash.A > 0 && seam > 0 {
				end := seam / r.W
				paths.fillGradient(p, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{At: 0, Color: wash},
						{At: .23 * end, Color: wash.Alpha(.79)},
						{At: .46 * end, Color: prism.Alpha(.57)},
						{At: .60 * end, Color: pearl.Alpha(.43)},
						{At: .78 * end, Color: prism.Alpha(.20)},
						{At: end, Color: wash.Alpha(0)},
					},
				})
			}
			p.StrokePath(&paths.perforation, 2*u, ui.Hex("#C9C8CD"))
			if glass {
				paths.stroke(p, 1, homeFrostBorder)
			}
		})
	})
}

// Only the edges need vector masks. The rectangular body goes straight to
// the renderer, leaving room in the atlas for text and other small masks.
type homeTicketPaths struct {
	geometry    [6]float32
	edges       [2]homeTicketEdge
	middle      ui.Rect
	perforation ui.Path
}

type homeTicketEdge struct {
	rect          ui.Rect
	fill, outline ui.Path
}

func (paths *homeTicketPaths) layout(width, height, seam, corner, u, scale float32) {
	geometry := [6]float32{width, height, seam, corner, u, scale}
	if paths.geometry == geometry {
		return
	}
	paths.geometry = geometry
	width = float32(math.Round(float64(width*scale))) / scale
	height = float32(math.Round(float64(height*scale))) / scale
	corner = min(corner, width/2, height/2)
	notch := min(8*u, height/2)
	band := min(float32(math.Ceil(float64(max(corner, notch)*scale)))/scale, height/2)
	paths.edges[0] = ticketEdge(width, 0, band, seam, corner, notch, 1)
	paths.edges[1] = ticketEdge(width, height, band, seam, corner, notch, -1)
	paths.middle = ui.Rect{Y: band, W: width, H: height - 2*band}
	paths.perforation.Reset().MoveTo(seam, 10*u).LineTo(seam, height-10*u).Cap(ui.ButtCap).Dash(0, 4*u, 4*u)
}

func (paths *homeTicketPaths) fill(p *ui.Painter, color ui.Color) {
	p.Fill(paths.middle, color, 0)
	for i := range paths.edges {
		p.FillPath(&paths.edges[i].fill, color)
	}
}

func (paths *homeTicketPaths) fillGradient(p *ui.Painter, gradient ui.LinearGradient) {
	height := paths.middle.H + 2*paths.middle.Y
	// One gradient spans the whole ticket. Retain stops outside a band's
	// bounds so its edges pick up exactly where the next band leaves off.
	var stops [8]ui.GradientStop
	forBand := func(r ui.Rect) ui.LinearGradient {
		if gradient.Angle != 180 || r.H <= 0 {
			return gradient
		}
		band := gradient
		band.Stops = append(stops[:0], gradient.Stops...)
		for i := range band.Stops {
			band.Stops[i].At = (band.Stops[i].At*height - r.Y) / r.H
		}
		return band
	}
	p.FillGradient(paths.middle, forBand(paths.middle), 0)
	for i := range paths.edges {
		edge := &paths.edges[i]
		p.FillPathGradient(&edge.fill, forBand(edge.rect))
	}
}

func (paths *homeTicketPaths) stroke(p *ui.Painter, width float32, color ui.Color) {
	for i := range paths.edges {
		p.StrokePath(&paths.edges[i].outline, width, color)
	}
	r := paths.middle
	scale := p.Scale()
	thickness := max(1, float32(math.Round(float64(width*scale)))) / scale
	side := ui.Rect{Y: r.Y, W: thickness, H: r.H}
	for _, x := range [...]float32{0, r.W} {
		p.Transform(ui.Translation(x-thickness/2, 0), 0, 0, func() {
			p.Fill(side, color.Alpha(min(1, width/thickness)), 0)
		})
	}
}

func discoveryCoverWash(art *artwork, dark bool) ui.Color {
	if art == nil || art.failed || art.tint.A == 0 {
		return ui.Transparent
	}
	tint := art.tint
	h, s, v := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s < .12 || v < .10 {
		return ui.Transparent
	}
	if dark {
		return hsvColor(h, min(s, .62), .64).Alpha(.33)
	}
	return hsvColor(h, min(s, .28), 1).Alpha(.40)
}

func homeTicketFoilColors(wash ui.Color) (prism, pearl ui.Color) {
	h, s, v := hsv(float64(wash.R)/255, float64(wash.G)/255, float64(wash.B)/255)
	prism = hsvColor(math.Mod(h+48, 360), s, v)
	pearl = hsvColor(math.Mod(h+90, 360), s*.35, max(v, .82))
	prism.A, pearl.A = wash.A, wash.A
	return prism, pearl
}

// Trace the top or bottom edge, leaving the notch transparent.
func ticketEdge(width, edge, band, seam, corner, notch, direction float32) homeTicketEdge {
	const circle = .55228475
	cr, nr := corner*circle, notch*circle
	y := func(distance float32) float32 { return edge + direction*distance }
	var outline ui.Path
	outline.MoveTo(0, y(band)).
		LineTo(0, y(corner)).
		CubeTo(0, y(corner-cr), corner-cr, edge, corner, edge).
		LineTo(seam-notch, edge).
		CubeTo(seam-notch, y(nr), seam-nr, y(notch), seam, y(notch)).
		CubeTo(seam+nr, y(notch), seam+notch, y(nr), seam+notch, edge).
		LineTo(width-corner, edge).
		CubeTo(width-corner+cr, edge, width, y(corner-cr), width, y(corner)).
		LineTo(width, y(band)).
		Cap(ui.ButtCap)
	fill := outline
	fill.Close()
	return homeTicketEdge{rect: ui.Rect{Y: min(edge, y(band)), W: width, H: band}, fill: fill, outline: outline}
}
