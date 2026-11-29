// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	homeTicketHeight = 228
	homeStampHold    = 900 * time.Millisecond
	homeTearEnd      = 1000
	homeMoveStart    = homeTearEnd + 160
	homeMoveEnd      = homeMoveStart + 1000
	homeAdmissionEnd = homeMoveEnd + 280
)

var (
	admissionSlide = ui.CubicBezier(.6, 0, .25, 1)
	admissionFlip  = ui.CubicBezier(.1, .4, .5, 1)
	admissionPress = ui.CubicBezier(.25, .6, .3, 1)
)

type homeAdmission struct {
	front   *loginState
	at      time.Time
	faces   *ui.Bitmap
	faceCut float32
	faceW   float32
}

type admissionPose struct {
	active                  bool
	ms, tear, rawMove, move float32
}

func homePhase(ms, start, duration float32) float32 { return min(1, max(0, (ms-start)/duration)) }
func homeLerp(a, b, t float32) float32              { return a + (b-a)*t }

func (a *app) homeMotion(c *ui.Context) bool {
	return a.motion != motionOff && !a.settings.PowerSaver && !c.Preferences().ReduceMotion
}

func (a *app) homeAdmissionPose(c *ui.Context) admissionPose {
	s := &a.homeSections.admission
	if s.front == nil {
		return admissionPose{}
	}
	if s.at.IsZero() {
		s.at = c.Now()
	}
	ms := float32(c.Now().Sub(s.at).Seconds() * 1000)
	if ms >= homeAdmissionEnd || !a.homeMotion(c) {
		*s = homeAdmission{}
		return admissionPose{}
	}
	// Only phase changes rebuild the view while the paper swaps sides. The
	// moving strip is repainted on its own at the display refresh rate.
	switch {
	case ms < homeTearEnd || ms >= homeMoveEnd:
		c.AnimationFrame()
	case ms < homeMoveStart:
		c.After(remainingAdmissionTime(c.Now(), s.at, homeMoveStart))
	default:
		c.After(remainingAdmissionTime(c.Now(), s.at, homeMoveEnd))
	}
	return homeAdmissionAt(ms)
}

func remainingAdmissionTime(now, start time.Time, phase int) time.Duration {
	return max(time.Nanosecond, start.Add(time.Duration(phase)*time.Millisecond).Sub(now))
}

func homeAdmissionAt(ms float32) admissionPose {
	tear := homePhase(ms, 0, homeTearEnd)
	if tear < .5 {
		tear = 2 * tear * tear
	} else {
		tear = 1 - 2*(1-tear)*(1-tear)
	}
	move := homePhase(ms, homeMoveStart, homeMoveEnd-homeMoveStart)
	return admissionPose{true, ms, tear, move, admissionSlide(move)}
}

func (a *app) loginAdmissionStamp(c *ui.Context, size float32, l *loginState) {
	hit := float32(1)
	if l == &a.login && a.homeMotion(c) {
		if l.stampAt.IsZero() {
			l.stampAt = c.Now()
		}
		hit = admissionPress(homePhase(float32(c.Now().Sub(l.stampAt).Seconds()*1000), 0, 520))
		if hit < 1 {
			c.AnimationFrame()
		}
	}
	stamp := ui.Column(c).Width(size*.84).Padding(5, 4).Gap(1).Radius(5).
		Border(1.2, loginOrange).Background(loginPaper.Alpha(.94)).
		AlignItems(ui.Center).Opacity(.97*hit).Rotate(-6-2*hit).Scale(1.18-.18*hit, 1.18-.18*hit).
		Label("登录成功")
	stamp.Children(func() {
		ui.Text(c, "RHINE HALL").Font("Consolas").LetterSpacing(1).FontSize(7).TextColor(loginOrange)
		ui.Text(c, "Admitted").Font("Georgia").Italic().FontWeight(700).FontSize(min(19, size*.19)).TextColor(loginInk)
		ui.Box(c).Width(size * .55).Height(1).Background(loginOrange.Alpha(.52))
		ui.Text(c, c.Now().Format("01.02")+" · SEAT 07").Font("Consolas").FontSize(7).TextColor(loginOrange)
	})
}

// The stub crosses beneath the wider half; both end at the real card bounds.
func (k admissionPose) paperBounds(width, split, u float32, right bool) (x, top, w, h float32) {
	radar, pick := homeDiscoverySizes(width, u)
	top = homeLerp(homeHeroHeight*u+24, homeRadarTop*u, k.move)
	h = homeLerp(homeTicketHeight, discoveryHeight*u, k.move)
	if right {
		x = homeLerp(split+3*k.tear, 0, k.move)
		w = homeLerp(width-split, radar, k.move)
	} else {
		x = homeLerp(-2*k.tear, radar+16*u, k.move)
		w = homeLerp(split, pick, k.move)
	}
	return
}

func (a *app) drawHomeAdmission(c *ui.Context, width, split, u float32, k admissionPose) {
	if k.ms >= homeMoveEnd {
		return
	}
	s := &a.homeSections.admission
	if k.ms >= homeTearEnd && s.faces == nil && k.rawMove < .5 {
		// Prepare the two fronts in the quiet beat after the tear, not on
		// every frame and not once they are already moving.
		a.freezeAdmissionFronts(s, width, split)
	}
	if k.ms >= homeMoveStart {
		const margin = 8
		ui.Box(c.Key("swap")).Absolute().Top(homeRadarTop*u-margin).Left(-margin).
			Size(width+2*margin, max(homeTicketHeight+24+(homeHeroHeight-homeRadarTop)*u, discoveryHeight*u)+64+2*margin).
			PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			ms := float32(p.Now().Sub(s.at).Seconds() * 1000)
			if ms < homeMoveEnd {
				p.AnimationFrameRate(120)
			}
			paintAdmissionSwap(p, r.X+margin, r.Y+margin-homeRadarTop*u, width, split, u, homeAdmissionAt(ms), s)
		})
		return
	}
	// The paper still tears from its top notch to the bottom. The only
	// transform here is a shallow, affine tilt about the short stub's hinge.
	for _, right := range []bool{true, false} {
		x, top, w, h := k.paperBounds(width, split, u, right)
		face := ui.Box(c.Key(right)).Absolute().Left(x).Top(top).Size(w, h).PassThrough()
		if right {
			face.TransformOrigin(0, 1).Rotate(2.4*k.tear).Translate(0, -2*k.tear)
		}
		a.admissionFront(c, face, s.front, w, k, right)
	}
	ui.Box(c.Key("fibers")).Absolute().Left(split).Top(homeHeroHeight*u+24).Size(1, homeTicketHeight).
		PassThrough().Draw(func(p *ui.Painter, r ui.Rect) { paintAdmissionFibers(p, r, k) })
}

func (a *app) admissionFront(c *ui.Context, face ui.Element, front *loginState, width float32, k admissionPose, right bool) {
	face.Draw(func(p *ui.Painter, r ui.Rect) { paintAdmissionPaper(p, r, k, right) }).Children(func() {
		if right {
			a.loginTicketStub(c.Key("stub"), 0, width, front)
		} else {
			a.loginTicketCopy(c.Key("copy"), width)
		}
	})
}

func (a *app) freezeAdmissionFronts(s *homeAdmission, width, split float32) {
	w, cut := int(math.Ceil(float64(width))), int(math.Round(float64(split)))
	if cut <= 0 || cut >= w || w > 4096 {
		return
	}
	img := ui.Render(func(c *ui.Context) {
		c.Root().Background(ui.Transparent)
		ui.Box(c).Fill().Children(func() {
			for i, span := range [2]int{cut, w - cut} {
				face := ui.Box(c.Key(i)).Absolute().Left(float32(i*cut)).Top(0).Size(float32(span), homeTicketHeight)
				a.admissionFront(c, face, s.front, float32(span), admissionPose{tear: 1}, i == 1)
			}
		})
	}, w, homeTicketHeight, 1)
	s.faces, s.faceCut, s.faceW = ui.NewBitmap(img), float32(cut), float32(w)
}

func admissionBackInk(right bool) ui.Color {
	if right {
		return loginTicket
	}
	return ui.Hex("#f5f4f7")
}

func paintAdmissionSwap(p *ui.Painter, x, y, width, split, u float32, k admissionPose, state *homeAdmission) {
	front := k.rawMove < .5
	turn := float32(1)
	if front {
		turn = ui.EaseIn(k.rawMove * 2)
	} else {
		turn = 1 - admissionFlip((k.rawMove-.5)*2)
	}
	// Approximate the edge-on silhouette with cosine foreshortening and
	// a slight shear. These affine quads never put a live card or a
	// projective clip in the renderer's per-frame path.
	sin, cos := math.Sincos(float64(turn) * math.Pi / 2)
	for _, right := range []bool{true, false} {
		left, top, w, h := k.paperBounds(width, split, u, right)
		slim := max(1, w*float32(cos))
		if right {
			top += 8 * float32(math.Sin(float64(k.move)*math.Pi))
		}
		dst := ui.Rect{X: x + left + (w-slim)/2, Y: y + top, W: slim, H: h}
		skew := 3 * float32(sin)
		if !front {
			skew = -skew
		}
		draw := func() {
			if front && state.faces != nil {
				src := ui.Rect{W: state.faceCut, H: homeTicketHeight}
				if right {
					src.X, src.W = state.faceCut, state.faceW-state.faceCut
				}
				p.ImageRegion(state.faces, src, dst, ui.ImageOptions{})
			} else {
				ink := admissionBackInk(right)
				if front && !right {
					ink = loginTicket
				}
				p.Fill(dst, ink, min(discoveryCorner*u, dst.W*.22))
			}
		}
		if p.Accelerated() {
			p.Transform(ui.Skewing(0, skew), dst.X+dst.W/2, dst.Y+dst.H/2, draw)
		} else {
			// Keep the software path on the fast, axis-aligned image blitter.
			draw()
		}
	}
	paintAdmissionFibers(p, ui.Rect{X: x + split, Y: y + homeHeroHeight*u + 24, W: 1, H: homeTicketHeight}, k)
}

// The tear grows from the upper notch to the lower one. Both sides use the
// same deterministic edge; small exposed fibers catch the light as it opens.
func paintAdmissionPaper(p *ui.Painter, r ui.Rect, k admissionPose, right bool) {
	edge, outside, ink := r.X+r.W, r.X, loginTicket
	clip := r
	if right {
		edge, outside, ink = r.X, r.X+r.W, loginStub
		clip.X -= 24
	}
	clip.W += 24 // round only the outer corners, not the seam
	const radius, tangent = 13, 13 * .55228475
	sign := float32(-1)
	if right {
		sign = 1
	}
	y, end := r.Y, r.Y+r.H
	var paper, fiber ui.Path
	paper.MoveTo(outside, y).LineTo(edge+sign*radius, y).
		CubeTo(edge+sign*radius, y+tangent, edge+sign*tangent, y+radius, edge, y+radius)
	fiber.MoveTo(edge, y+radius)
	tip := homeLerp(y+radius, end-radius, k.tear)
	for i, offset := 1, float32(4); y+radius+offset < tip; i, offset = i+1, offset+4 {
		dx := float32((i*137+i*i*23)%17-8) * .29
		paper.LineTo(edge+dx, y+radius+offset)
		fiber.LineTo(edge+dx, y+radius+offset)
	}
	fiber.LineTo(edge, tip)
	paper.LineTo(edge, tip).LineTo(edge, end-radius).
		CubeTo(edge+sign*tangent, end-radius, edge+sign*radius, end-tangent, edge+sign*radius, end).
		LineTo(outside, end).Close()
	p.Clip(clip, 22, func() {
		p.FillPath(&paper, ink)
		if k.tear > 0 {
			p.StrokePath(&fiber, .85, loginPaper.Alpha(min(.69, k.tear*2)*(1-k.rawMove)))
		}
	})
	if !right {
		top := y + (r.H-45)/2
		for i := range 5 {
			p.Fill(ui.Rect{X: r.X, Y: top + float32(i)*11, W: r.W - 31, H: 1}, loginPaper.Alpha(.07), 0)
		}
		for _, dx := range []float32{32, 27} {
			p.Fill(ui.Rect{X: edge - dx, Y: top, W: 1.5, H: 45}, loginPaper.Alpha(.22), 0)
		}
	} else if k.rawMove < .5 {
		p.FillGradient(ui.Rect{X: edge + 3, Y: y + 14, W: r.W * .28, H: r.H - 28}, ui.LinearGradient{
			Angle: 90, Stops: []ui.GradientStop{{Color: loginPaper.Alpha(.13 * k.tear * (1 - 2*k.rawMove)), At: 0}, {Color: loginPaper.Alpha(0), At: 1}},
		}, 0)
	}
}

func paintAdmissionFibers(p *ui.Painter, r ui.Rect, k admissionPose) {
	for y := float32(20); y < r.H-20; y += 5 {
		if alpha := .22 * (1 - homePhase(k.ms, 0, 500)); alpha > 0 {
			p.Fill(ui.Rect{X: r.X - 1, Y: r.Y + y, W: 2, H: 2}, loginPaper.Alpha(alpha), 1)
		}
	}
	for i := range 6 {
		born := float32(260 + 118*i)
		age := homePhase(k.ms, born, 1360)
		if age == 0 || age == 1 {
			continue
		}
		start := born / homeTearEnd
		if start < .5 {
			start = 2 * start * start
		} else {
			start = 1 - 2*(1-start)*(1-start)
		}
		x := r.X + float32((i*13)%27-13)*age
		y := r.Y + 13 + (r.H-26)*start + 58*age*age
		var piece ui.Path
		piece.MoveTo(x-1, y).LineTo(x+1.7, y-1+2*age).LineTo(x+.5, y+1.8).Close()
		p.FillPath(&piece, loginPaper.Alpha(.86*(1-age)))
	}
}
