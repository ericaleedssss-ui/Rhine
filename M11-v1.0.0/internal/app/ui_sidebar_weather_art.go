package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

var sideWeatherFaceMask = sync.OnceValue(func() shader.Effect {
	return shader.MustCompile(`package main
func LayerEffect(pos vec2) vec4 {
	return layerAt(pos) * clamp((0.64 - pos.x / rectSize().x) / 0.30, 0.0, 1.0)
}`).Effect(shader.Options{})
})

var sideWeatherMoonOutline = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 199 77"><path d="M40 16a9 9 0 1 0 9 13 7 7 0 1 1-9-13z" fill="none" stroke="currentColor" stroke-width=".6"/></svg>`))
var sideWeatherSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="-3.2 -3.2 6.4 6.4"><path d="M0-3.2Q.3-.3 3.2 0Q.3 .3 0 3.2Q-.3 .3-3.2 0Q-.3-.3 0-3.2z" fill="currentColor"/></svg>`))
var sideWeatherHaloEase = ui.CubicBezier(.15, .7, .3, 1)

func sideWeatherArtwork(c *ui.Context, width float32, weights sideWeatherPalette, ink ui.Color, start time.Time, elapsed time.Duration) {
	ui.Box(c.Key("weather-art")).Absolute().Left(0).Top(0).Size(width, sideWeatherFaceHeight).
		PassThrough().Clip().Effect(sideWeatherFaceMask()).Draw(func(p *ui.Painter, r ui.Rect) {
		age := elapsed
		if !start.IsZero() {
			age += p.Now().Sub(start)
			p.AnimationFrameRate(30)
		}
		t := age.Seconds()
		for kind, opacity := range weights {
			if opacity <= 0 {
				continue
			}
			paintSideWeather(p, r, ink, sideWeatherKind(kind), t, opacity)
		}
	})
}

type sideWeatherPen struct {
	p     *ui.Painter
	r     ui.Rect
	ink   ui.Color
	alpha float32
}

func (s sideWeatherPen) color(opacity float32) ui.Color {
	return s.ink.Alpha(s.alpha * opacity)
}

func (s sideWeatherPen) dot(x, y, radius, opacity float32) {
	s.p.Fill(ui.Rect{X: s.r.X + x - radius, Y: s.r.Y + y - radius, W: 2 * radius, H: 2 * radius}, s.color(opacity), radius)
}

func (s sideWeatherPen) ring(x, y, radius, weight, opacity float32) {
	// Painter.Stroke is inset, while the SVG stroke is centered.
	outer := radius + weight/2
	s.p.Stroke(ui.Rect{X: s.r.X + x - outer, Y: s.r.Y + y - outer, W: 2 * outer, H: 2 * outer}, s.color(opacity), outer, weight)
}

func (s sideWeatherPen) limit() float32 {
	return s.r.W * .64
}

func weatherCycle(seconds, period float64) float32 {
	return float32(math.Mod(seconds, period) / period)
}

func paintSideWeather(p *ui.Painter, r ui.Rect, ink ui.Color, kind sideWeatherKind, t float64, alpha float32) {
	s := sideWeatherPen{p, r, ink, alpha}
	switch kind {
	case sideWeatherSun:
		s.sun(t)
	case sideWeatherMoon:
		s.moon(t)
	case sideWeatherCloud:
		s.cloud(t)
	case sideWeatherRain:
		s.rain(t)
	case sideWeatherSnow:
		s.snow(t)
	}
}

func (s sideWeatherPen) sun(t float64) {
	const bottom = sideWeatherFaceHeight
	breath := weatherCycle(t, 2.4)
	lift := breath / .12
	if breath > .12 {
		lift = (1 - breath) / .88
	}
	s.dot(0, bottom, 7+1.4*lift, .5)
	for i, radius := range [...]float32{15, 23, 31, 40, 50, 61, 73, 86} {
		if i%2 == 0 {
			s.ring(0, bottom, radius, .4, .09)
			continue
		}
		turn := math.Mod(t, 90+20*float64(i)) / (90 + 20*float64(i)) * 2 * math.Pi
		if i%4 == 3 {
			turn = -turn
		}
		step := (.1 + 2.6 + float64(i)*.15) / float64(radius)
		for d := .05 / float64(radius); d < 2*math.Pi; d += step {
			angle := d + turn
			x := radius * float32(math.Cos(angle))
			y := radius * float32(math.Sin(angle))
			if x >= -.4 && x <= s.limit()+.4 && y <= .4 {
				s.dot(x, bottom+y, .35, .2)
			}
		}
	}
	for i := range 3 {
		progress := weatherCycle(t+2.4*float64(i), 7.2)
		k := sideWeatherHaloEase(progress)
		s.ring(0, bottom, lerp(8, 118, k), lerp(1, .3, progress), .38*(1-k))
	}
	for i, star := range [...][2]float64{{31, -30}, {50, -58}, {40, -18}, {61, -40}, {23, -70}} {
		k := weatherCycle(t+1.8*float64(i), 9)
		scale := min(clamp01((k-.4)/.08), clamp01((.58-k)/.10))
		if scale <= 0 {
			continue
		}
		angle := star[1] * math.Pi / 180
		x := float32(math.Round(10*star[0]*math.Cos(angle)) / 10)
		y := float32(math.Round(10*(bottom+star[0]*math.Sin(angle))) / 10)
		r := 3.2 * scale
		s.p.Icon(sideWeatherSpark, ui.Rect{X: s.r.X + x - r, Y: s.r.Y + y - r, W: 2 * r, H: 2 * r}, s.color(.55))
	}
}

func weatherRandom(index, salt int, multiplier float64) float64 {
	v := math.Sin(float64(index)*multiplier+float64(salt)) * 43758.5
	return v - math.Floor(v)
}

func roundedWeather(value float64, digits float64) float64 {
	return math.Round(value*digits) / digits
}

type sideWeatherStar struct {
	x, y, radius   float32
	period, offset float64
}

var sideWeatherStars = func() [14]sideWeatherStar {
	var stars [14]sideWeatherStar
	for i := range stars {
		r := func(salt int) float64 { return weatherRandom(i, salt, 127.1) }
		stars[i] = sideWeatherStar{
			float32(roundedWeather(8+r(1)*105, 10)),
			float32(roundedWeather(4+r(2)*68, 10)),
			float32(roundedWeather(.5+r(3)*.5, 100)),
			roundedWeather(2.5+r(4)*3, 10), roundedWeather(r(5)*4, 10),
		}
	}
	return stars
}()

func (s sideWeatherPen) moon(t float64) {
	for y := float32(3.5); y < s.r.H; y += 7 {
		for x := float32(3.5); x <= s.limit(); x += 7 {
			s.dot(x, y, .45, .14)
		}
	}
	bob := 1 - 2*float32(math.Abs(float64(weatherCycle(t, 6)-.5)))
	s.p.Icon(sideWeatherMoonOutline, ui.Rect{X: s.r.X, Y: s.r.Y - 1.5*bob, W: 199, H: 77}, s.color(.45))
	for _, star := range sideWeatherStars {
		pulse := 1 - 2*float32(math.Abs(float64(weatherCycle(t+star.offset, star.period)-.5)))
		s.dot(star.x, star.y, star.radius, lerp(.08, .5, pulse))
	}
}

func (s sideWeatherPen) cloud(t float64) {
	s.wave(34, 3, 3.5, weatherCycle(t, 9)*34, .12)
	s.wave(26, -3.5, 0, weatherCycle(t, 5)*26, .2)
}

func (s sideWeatherPen) wave(period, bend, dy, dx, opacity float32) {
	var path ui.Path
	for y := dy + 3.5 - 7; y < s.r.H+4; y += 7 {
		top := s.r.Y + y
		x0 := s.r.X + dx - period
		path.MoveTo(x0, top)
		for x := x0; x < s.r.X+s.limit(); x += period {
			path.QuadTo(x+period/4, top+bend, x+period/2, top).
				QuadTo(x+3*period/4, top-bend, x+period, top)
		}
	}
	s.p.StrokePath(&path, .55, s.color(opacity))
}

type sideWeatherDrop struct {
	x, y, radius   float32
	period, offset float64
}

var sideWeatherDrops = func() [11]sideWeatherDrop {
	var drops [11]sideWeatherDrop
	for i := range drops {
		r := func(salt int) float64 { return weatherRandom(i, salt, 91.7) }
		drops[i] = sideWeatherDrop{
			float32(roundedWeather(8+r(1)*110, 10)),
			float32(roundedWeather(6+r(2)*66, 10)),
			float32(roundedWeather(3+r(5)*3, 10)),
			roundedWeather(1.6+r(3)*1.4, 100), roundedWeather(r(4)*3, 100),
		}
	}
	return drops
}()

func (s sideWeatherPen) rain(t float64) {
	s.rainStreaks(weatherCycle(t, .9), 11, 17, -4.6, 3, 8, -1, 3.5, .5, .16)
	s.rainStreaks(weatherCycle(t, .6), 8, 14, -3.8, 5.5, 1, -1.5, 5.5, .6, .3*.7)
	for _, drop := range sideWeatherDrops {
		k := weatherCycle(t+drop.offset, drop.period)
		s.ring(drop.x, drop.y, lerp(.5, drop.radius, k), .5, .45*(1-k))
		if k < .35 {
			s.dot(drop.x, drop.y, .8, .4*(1-k/.35))
		}
	}
}

func (s sideWeatherPen) rainStreaks(phase, w, h, drift, x0, y0, dx, dy, weight, opacity float32) {
	var path ui.Path
	for y := phase*h - h + y0; y < s.r.H; y += h {
		for x := phase*drift + x0; x <= s.limit()+w; x += w {
			path.MoveTo(s.r.X+x, s.r.Y+y).LineTo(s.r.X+x+dx, s.r.Y+y+dy)
		}
	}
	s.p.StrokePath(&path, weight, s.color(opacity))
}

func (s sideWeatherPen) snow(t float64) {
	s.flakes(weatherCycle(t, 6.5), 17, -2, 8, 5, .5, .16)
	k := weatherCycle(t, 4)
	s.flakes(k, 13, 2, 3, 3, .85, .32)
	s.flakes(k, 13, 2, 9.5, 9.5, .6, .2)
}

func (s sideWeatherPen) flakes(phase, period, swing, x0, y0, radius, opacity float32) {
	dx := swing * (1 - 2*float32(math.Abs(float64(phase-.5))))
	for y := y0 + (phase-1)*period; y < s.r.H+radius; y += period {
		for x := x0 + dx - period; x <= s.limit()+radius; x += period {
			s.dot(x, y, radius, opacity)
		}
	}
}
