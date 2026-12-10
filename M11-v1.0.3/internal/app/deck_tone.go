package app

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// pageTone is the color of the home surface under its cards.
func (a *app) pageTone() ui.Color {
	base := a.homeSurface()
	if !a.pageImageOn() {
		return base
	}
	g := &a.pageImg
	if a.settings.PageImage == "" {
		g = &a.pageImgOut
	}
	return base.Mix(g.tone.Over(base), g.show)
}

// deckColors returns a calendar page's colors for its cover art on a page
// of tone: a deep and a rich shade, which white reads over, and the cover's
// own color to glow. The shades take the page's hue, turned an eighth of the
// way to the cover's, and its chroma, held low: lighter than a dark page,
// darker than a light one. A page with no hue of its own (white, black,
// gray) lends none: the shades take the cover's, faintly.
func deckColors(art *artwork, tone ui.Color) (deep, rich, glow ui.Color) {
	cc, ch := 0.0, 0.0
	if art != nil && !art.failed {
		_, cc, ch = oklchOf(art.tint)
	}
	bl, bc, bh := oklchOf(tone)
	// Darker than all but the darkest pages, a step at a time as the page
	// lightens, never a leap.
	l := min(0.2+0.3*bl, 0.38)
	var c, h float64
	if bc < deckGray {
		h, c = ch, 0.012
		if cc > deckGray*3 {
			c = 0.045
		}
	} else {
		turn := 0.0
		if cc > deckGray*3 {
			turn = 0.12
		}
		h, c = mixHue(bh, ch, turn), min(max(bc*0.6+0.035, 0.035), 0.1)
	}
	deep = ui.Oklch(float32(l), float32(c), float32(h))
	rich = ui.Oklch(float32(l+0.1), float32(c*1.15), float32(math.Mod(h+8, 360)))
	glow = ui.Oklch(0.78, float32(min(cc*1.1, 0.16)), float32(ch))
	return deep, rich, glow
}

// deckGray is the chroma under which a color counts as gray.
const deckGray = 0.012

// mixHue returns the hue t of the way from a to b, both in degrees, the
// short way round.
func mixHue(a, b, t float64) float64 {
	d := math.Mod(b-a+540, 360) - 180
	return math.Mod(a+d*t+360, 360)
}

// meanColor is img's color on the whole, as clear as it is on the whole:
// the mean of a grid of its pixels, which are premultiplied.
func meanColor(img image.Image) ui.Color {
	b := img.Bounds()
	if b.Empty() {
		return ui.Transparent
	}
	var r, g, bl, al, n uint64
	for y := range 32 {
		for x := range 32 {
			cr, cg, cb, ca := img.At(b.Min.X+(2*x+1)*b.Dx()/64, b.Min.Y+(2*y+1)*b.Dy()/64).RGBA()
			r, g, bl, al, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), al+uint64(ca), n+1
		}
	}
	if al == 0 {
		return ui.Transparent
	}
	un := func(v uint64) uint8 { return uint8(min(255, v*255/al)) }
	return ui.RGBA(un(r), un(g), un(bl), float32(al)/float32(0xffff*n))
}
