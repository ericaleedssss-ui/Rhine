// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) homeRankPaper(card ui.Element, art *artwork, u float32, reduced bool) {
	glass := a.homeGlass()
	surface, seamInk := ui.Hex("#F7F5F1"), ui.Hex("#CFCED3")
	if a.pal.dark {
		surface = a.pal.bg.Mix(a.pal.text, .09)
		seamInk = a.pal.text.Alpha(.24)
	}
	if glass {
		surface = surface.Alpha(.60)
	}
	wash := discoveryCoverWash(art, a.pal.dark)
	if !reduced {
		wash = card.AnimateColor("cover-wash", wash, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseInOut})
	}
	var gradient ui.LinearGradient
	if wash.A > 0 {
		gradient = homeRankPaperGradient(surface, wash)
	}
	paths := &a.homeSections.rankPaper
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		paths.layout(r.W, r.H, homeRankStub*u, 20*u, u, p.Scale())
		p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
			if len(gradient.Stops) > 0 {
				paths.fillGradient(p, gradient)
			} else {
				paths.fill(p, surface)
			}
			if glass {
				paths.stroke(p, u, homeFrostBorder)
			}
			p.StrokePath(&paths.perforation, 2*u, seamInk)
		})
	})
}

// Bend the cover hue towards a cool highlight, then fade it into the ticket stock.
func homeRankPaperGradient(surface, wash ui.Color) ui.LinearGradient {
	strength := float32(wash.A) / 255
	prism, pearl := homeTicketFoilColors(wash)
	wash.A, prism.A, pearl.A = surface.A, surface.A, surface.A
	return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: surface.Mix(wash, .85*strength)},
		{At: .26, Color: surface.Mix(wash, .62*strength)},
		{At: .43, Color: surface.Mix(prism, .60*strength)},
		{At: .55, Color: surface.Mix(pearl, .45*strength)},
		{At: .69, Color: surface.Mix(prism, .25*strength)},
		{At: 1, Color: surface},
	}}
}

const (
	homeRankFieldHeight = 24
	homeRankFieldGap    = 14
	homeRankBarcodeSize = 70
)

func (a *app) homeRankTicketStub(c *ui.Context, updatedAt int64, count int, u float32) {
	valueInk, labelInk, admitInk, barcodeInk := ui.Hex("#2A2A31"), ui.Hex("#9A9AA2"), ui.Hex("#B4B3BA"), ui.Hex("#1D1D22").Alpha(.4)
	if a.pal.dark {
		valueInk, labelInk, admitInk, barcodeInk = a.pal.text, a.pal.text.Alpha(.58), a.pal.text.Alpha(.35), a.pal.text.Alpha(.4)
	}
	now := c.Now().In(beijing)
	year, month, day := now.Date()
	c.After(time.Date(year, month, day+1, 0, 0, 0, 0, beijing).Sub(now))
	doors, serial := "—", "№ —"
	if updatedAt > 0 {
		updated := time.UnixMilli(updatedAt).In(beijing)
		doors, serial = updated.Format("15:04"), "№ "+updated.Format("0102-1504")
	}
	fields := [...]struct {
		label, value string
		ink          ui.Color
	}{
		{"DATE", now.Format("01.02"), valueInk},
		{"DOORS", doors, valueInk},
		{"GATE", "R", valueInk},
		{"SEATS", fmt.Sprintf("%02d", count), homeOrange},
	}
	ui.Column(c.Key("fields")).Absolute().Top(homeRankTop * u).Left(0).Width(homeRankStub * u).
		AlignItems(ui.Center).Gap(homeRankFieldGap * u).PassThrough().Children(func() {
		for _, field := range fields {
			ui.Column(c.Key(field.label)).Height(homeRankFieldHeight * u).AlignItems(ui.Center).Gap(2 * u).PassThrough().Children(func() {
				ui.Text(c, field.label).Font(homeFigureFont).FontSize(7 * u).LetterSpacing(.14 * 7 * u).
					TextColor(labelInk).SingleLine().Shrink(0)
				ui.Text(c, field.value).Font(homeFigureFont).FontSize(11 * u).FontWeight(600).LetterSpacing(.02 * 11 * u).
					TextColor(field.ink).SingleLine().Shrink(0)
			})
		}
	})

	admit := ui.Span{Text: "ADMIT ONE", Font: homeFigureFont, Size: 9 * u, LetterSpacing: .3 * 9 * u, Weight: 600}
	number := ui.Span{Text: serial, Font: homeFigureFont, Size: 9 * u, LetterSpacing: .22 * 9 * u}
	admitWidth, _ := c.MeasureText(0, admit)
	numberWidth, _ := c.MeasureText(0, number)
	fieldsEnd := float32(homeRankTop+len(fields)*homeRankFieldHeight+(len(fields)-1)*homeRankFieldGap) * u
	admitTop := max((homeRankHeight/2.0-50)*u-admitWidth/2, fieldsEnd+12*u)
	homeRankStubText(c.Key("admit"), admit, admitWidth, admitTop, u, admitInk)

	rowsEnd := float32(homeRankTop+homeRankExpandedHeight+max(0, count-1)*homeRankRowHeight) * u
	barcodeTop := admitTop + admitWidth + 12*u
	numberSpace := numberWidth + 12*u
	// Short charts can use the spare space below the rows rather than overlap the fields.
	bottom := max(rowsEnd, barcodeTop+numberSpace+28*u)
	barcodeHeight := min(homeRankBarcodeSize*u, bottom-barcodeTop-numberSpace)
	ui.Box(c.Key("barcode")).Absolute().Left((homeRankStub-12)*u/2).Top(bottom-numberSpace-barcodeHeight).
		Size(12*u, barcodeHeight).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		drawHomeRankBarcode(p, r, barcodeInk)
	})
	homeRankStubText(c.Key("serial"), number, numberWidth, bottom-numberWidth, u, labelInk)
}

func homeRankStubText(c *ui.Context, span ui.Span, width, top, u float32, ink ui.Color) {
	height := 14 * u
	ui.Text(c, span.Text).Absolute().Left((homeRankStub*u+height)/2).Top(top).Size(width+u, height).
		Font(span.Font).FontSize(span.Size).FontWeight(span.Weight).LetterSpacing(span.LetterSpacing).TextColor(ink).SingleLine().
		TransformOrigin(0, 0).Rotate(90).PassThrough()
}

var homeRankBarcodeEdges = func() []int {
	seed := rand.New(rand.NewPCG(1123, 800))
	bars, gaps := [...]int{1, 1, 1, 2, 3, 4}, [...]int{1, 1, 2, 3}
	edges := []int{0}
	for start := 0; start < homeRankBarcodeSize; {
		end := min(homeRankBarcodeSize, start+bars[seed.IntN(len(bars))])
		edges = append(edges, end)
		start = end + gaps[seed.IntN(len(gaps))]
		if start < homeRankBarcodeSize {
			edges = append(edges, start)
		}
	}
	return edges
}()

func drawHomeRankBarcode(p *ui.Painter, r ui.Rect, ink ui.Color) {
	scale := float64(p.Scale())
	left := math.Round(float64(r.X) * scale)
	right := math.Round(float64(r.X+r.W) * scale)
	top := math.Round(float64(r.Y) * scale)
	height := int(math.Round(float64(r.H) * scale))
	segments := min(len(homeRankBarcodeEdges)-1, height)
	if segments%2 == 0 {
		segments--
	}
	if segments < 1 {
		return
	}
	modules := homeRankBarcodeEdges[segments]
	previous := 0
	for i := 1; i <= segments; i++ {
		next := (homeRankBarcodeEdges[i]*height + modules/2) / modules
		next = min(max(next, previous+1), height-(segments-i))
		if i%2 != 0 {
			p.Fill(ui.Rect{
				X: float32(left / scale), Y: float32((top + float64(previous)) / scale),
				W: float32((right - left) / scale), H: float32(float64(next-previous) / scale),
			}, ink, 0)
		}
		previous = next
	}
}
