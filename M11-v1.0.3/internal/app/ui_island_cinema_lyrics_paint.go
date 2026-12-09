package app

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

type cinemaRowPaint struct {
	scroll, left, right, sung float32
	dim, bright               ui.Color
	dy, alpha, scale, blur    float32
}

func paintCinemaCue(p *ui.Painter, r ui.Rect, slot cinemaLyricSlot, text *ui.TextLayout, color ui.Color, dy, alpha float32) {
	if text == nil {
		return
	}
	w, _ := text.Size()
	var right float32
	if w > cinemaTextW {
		right = 32
	}
	paintCinemaRow(p, r, slot, text, cinemaRowPaint{right: right, dim: color, bright: color, dy: dy, alpha: alpha, scale: 1}, nil)
}

// Evaluate singing and the two viewport edges in one glyph pass, with no
// offscreen surface during normal playback. The entry mask below is only for
// the incoming main line during the brief period when it is visibly blurred.
const cinemaInkShader = `package main
var Edges vec4 // left feather, right feather, viewport width, sung boundary
var Dim vec4
var Bright vec4

func ink(x float) vec4 {
	l := smoothstep(0.0, max(Edges.x, 0.0001), x)
	r := smoothstep(0.0, max(Edges.y, 0.0001), Edges.z-x)
	c := mix(Dim, Bright, clamp((Edges.w-x)/1.2+0.5, 0.0, 1.0))
	c.a *= l * r
	return vec4(c.rgb*c.a, c.a)
}
`

var cinemaGlyphShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(cinemaInkShader + `
func Fragment(dst vec4, pos vec2) vec4 {
	return ink(pos.x)
}
`)
})

var cinemaEntryShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(cinemaInkShader + `
var Mask vec3 // mask pixel scale, padding in pixels, sample radius in pixels

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos * Mask.x + vec2(Mask.y, Mask.y)
	d := Mask.z
	a := image0Sample(q).a * 0.25
	a += (image0Sample(q+vec2(d, 0)).a + image0Sample(q-vec2(d, 0)).a +
	      image0Sample(q+vec2(0, d)).a + image0Sample(q-vec2(0, d)).a) * 0.125
	a += (image0Sample(q+vec2(d, d)).a + image0Sample(q-vec2(d, d)).a +
	      image0Sample(q+vec2(d, -d)).a + image0Sample(q+vec2(-d, d)).a) * 0.0625
	return ink(pos.x) * a
}
`)
})

func paintCinemaRow(p *ui.Painter, stage ui.Rect, slot cinemaLyricSlot, text *ui.TextLayout, s cinemaRowPaint, mask **ui.Canvas) {
	_, h := text.Size()
	box := ui.Rect{X: stage.X + cinemaTextInset, Y: stage.Y + slot.top + s.dy, W: cinemaTextW, H: slot.height}
	x, y := box.X-s.scroll, box.Y+(box.H-h)/2
	s.dim, s.bright = s.dim.Alpha(s.alpha), s.bright.Alpha(s.alpha)
	plain := s.left == 0 && s.right == 0 && s.dim == s.bright
	if plain && s.blur < .35 && s.scale == 1 {
		p.TextLayout(text, x, y, s.dim)
		return
	}
	// Clip only horizontally to the viewport. The enclosing stage supplies the
	// vertical clip, so entry motion and tall fallback glyphs have breathing room.
	clip := ui.Rect{X: box.X, Y: stage.Y, W: box.W, H: stage.H}
	p.Clip(clip, 0, func() {
		if p.Accelerated() && mask != nil && s.blur >= .35 {
			paintCinemaEntryMask(p, box, text, x, y, s, mask)
			return
		}
		paint := func() {
			if plain {
				p.TextLayout(text, x, y, s.dim)
			} else if p.Accelerated() {
				cinemaGlyphShader().Fill(p, box, shader.Options{Uniforms: s.uniforms(box.W)}, func() {
					p.TextLayout(text, x, y, white)
				})
			} else {
				paintCinemaBands(p, clip, text, x, y, s)
			}
		}
		if s.scale < .999 {
			p.Transform(ui.Scaling(s.scale, s.scale), box.X, box.Y+box.H/2, paint)
		} else {
			paint()
		}
	})
}

func (s cinemaRowPaint) uniforms(width float32) map[string]any {
	return map[string]any{"Edges": [4]float32{s.left, s.right, width, s.sung - s.scroll}, "Dim": s.dim, "Bright": s.bright}
}

func paintCinemaEntryMask(p *ui.Painter, box ui.Rect, text *ui.TextLayout, x, y float32, s cinemaRowPaint, mask **ui.Canvas) {
	pixels := p.Scale()
	pad := float32(math.Ceil(float64(6 * pixels)))
	// Fixed viewport-sized storage, not a texture as wide as the song's text.
	r := ui.Rect{X: box.X, Y: box.Y - 4, W: box.W, H: box.H + 8}
	w, h := int(math.Ceil(float64(r.W*pixels+2*pad))), int(math.Ceil(float64(r.H*pixels+2*pad)))
	if *mask == nil {
		*mask = ui.NewCanvas(w, h)
	} else if cw, ch := (*mask).Size(); cw != w || ch != h {
		(*mask).Resize(w, h)
	}
	(*mask).Draw(p, func(cp *ui.Painter) {
		mid := (box.H/2 + 4) * pixels
		transform := ui.Scaling(pixels*s.scale, pixels*s.scale).Then(ui.Translation(pad, pad+mid*(1-s.scale)))
		cp.Transform(transform, 0, 0, func() {
			cp.TextLayout(text, x-r.X, y-r.Y, white)
		})
	})
	u := s.uniforms(r.W)
	u["Mask"] = [3]float32{pixels, pad, s.blur * 1.4 * pixels}
	cinemaEntryShader().Draw(p, r, shader.Options{Uniforms: u, Images: [4]*ui.Bitmap{(*mask).Bitmap()}})
}

// The software renderer never interprets a per-pixel shader for marquee text.
// A handful of antialiased glyph clips approximate the same gradual feather.
func paintCinemaBands(p *ui.Painter, clip ui.Rect, text *ui.TextLayout, x, y float32, s cinemaRowPaint) {
	band := func(lo, hi, alpha float32) {
		if hi <= lo || alpha <= 0 {
			return
		}
		paint := func(from, to float32, color ui.Color) {
			if to > from {
				p.Clip(ui.Rect{X: clip.X + from, Y: clip.Y, W: to - from, H: clip.H}, 0, func() {
					p.TextLayout(text, x, y, color.Alpha(alpha))
				})
			}
		}
		if s.dim == s.bright {
			paint(lo, hi, s.dim)
			return
		}
		boundary := min(hi, max(lo, s.sung-s.scroll))
		paint(lo, boundary, s.bright)
		paint(boundary, hi, s.dim)
	}
	band(s.left, clip.W-s.right, 1)
	const count = 8
	for i := range count {
		lo, hi := float32(i)/count, float32(i+1)/count
		alpha := islandDockSmooth((lo + hi) / 2)
		band(s.left*lo, s.left*hi, alpha)
		band(clip.W-s.right*hi, clip.W-s.right*lo, alpha)
	}
}
