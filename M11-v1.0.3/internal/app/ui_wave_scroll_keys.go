package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

type waveKeyFrame struct {
	unit, progress, velocity, visibility, hover float32
	upward, motion                              bool
	accent, passed, unpassed                    ui.Color
}

type waveKeyPaint struct {
	keys                                    [waveScrollBars]waveKey
	at                                      time.Time
	speed, phase, energy, hover, hoverIndex float32
	wave                                    seekWave
}

type waveKey struct {
	fusion     float32
	shift, vel float32
}

// draw renders the HTML prototype's split keys, glass-free seam and glissando.
func (s *waveKeyPaint) draw(p *ui.Painter, bounds ui.Rect, f waveKeyFrame, levels [player.Bands]float32, live bool) {
	now := p.Now()
	first := s.at.IsZero()
	dt := min(.04, max(0, float32(now.Sub(s.at).Seconds())))
	if first {
		dt = 1.0 / 60
	}
	s.at = now
	dtNorm := float64(dt * 60)
	smooth := func(retain float64) float32 { return float32(1 - math.Pow(retain, dtNorm)) }

	hoverGoal := b2f(f.hover >= 0)
	if f.hover >= 0 {
		s.hoverIndex = f.hover
	}
	if f.motion {
		s.speed = lerp(s.speed, f.velocity, smooth(.74))
		speed := float32(math.Abs(float64(s.speed)))
		s.phase += speed * 32 * dt
		energy := clamp01(speed * 3.8)
		retain := .88
		if energy > s.energy {
			retain = .62
		}
		s.energy = lerp(s.energy, energy, smooth(retain))
		s.hover = lerp(s.hover, hoverGoal, smooth(.8))
	} else {
		s.speed, s.phase, s.energy, s.hover = 0, 0, 0, hoverGoal
	}
	levels, audioMoving := s.wave.step(now, levels)

	const last = waveScrollBars - 1
	const stagger = float32(7*time.Millisecond*last) / float32(waveScrollEnter)
	const seam = float32(2.2)
	const tick = float32(4)
	u := f.unit
	inset := waveScrollInset * u
	travel := max(1, bounds.H-2*inset)
	right := bounds.X + bounds.W - 9*u
	seamX := right - (tick+seam*.5)*u
	focus := f.progress * last
	speed := clamp01(float32(math.Abs(float64(s.speed))) * last / 30)
	direction := float32(1)
	if f.upward {
		direction = -1
	}

	fusionMix := smooth(.56)
	moving := s.energy > .003 || math.Abs(float64(s.hover-hoverGoal)) > .003
	for i := range s.keys {
		t := float32(i) / last
		order := t
		if f.upward {
			order = 1 - t
		}
		visibility := easeOutCubic((f.visibility - order*stagger) / (1 - stagger))
		if visibility <= .002 {
			continue
		}

		key := &s.keys[i]
		d := float32(i) - focus
		peak := keyBell(d, .62)
		neighbor := keyBell(d, 1.45)
		targetFusion := clamp01(1.15*peak + max(0, neighbor-.18)*.55)
		window := keyBell(d, 4.4)
		parity := float32(1 - 2*(i%2))
		trail := float32(math.Sin(float64(s.phase*1.5 - d*.62*direction)))
		targetShift := (parity*trail*(1.5+speed*1.7)*s.energy - s.speed*1.4) * window
		if first || !f.motion {
			key.fusion, key.shift, key.vel = targetFusion, 0, 0
		} else {
			key.fusion = lerp(key.fusion, targetFusion, fusionMix)
			key.vel += ((targetShift-key.shift)*185 - key.vel*22) * dt
			key.shift += key.vel * dt
			moving = moving || math.Abs(float64(key.fusion-targetFusion)) > .003 ||
				math.Abs(float64(key.shift-targetShift)) > .02 || math.Abs(float64(key.vel)) > .06
		}

		hover := float32(0)
		if s.hover > .005 {
			hover = keyBell(float32(i)-s.hoverIndex, 1.5) * s.hover * 3
		}
		depress := peak*3.5 + (neighbor-peak*.5)*1.2 + hover
		xShift := ((1-visibility)*14 + key.shift - depress) * u
		passed := float32(1 / (1 + math.Exp(float64(d*3.1))))
		warm := clamp01(peak*1.08 + max(0, neighbor-.55)*.55)
		alpha := clamp01(lerp(lerp(.22, .72, passed), 1, warm)+hover*.05) * visibility
		ink := f.unpassed.Mix(f.passed, passed).Mix(f.accent, warm).Alpha(alpha)

		level := levels[i*player.Bands/waveScrollBars]
		base := 12 + float32(math.Sin(float64(t)*math.Pi*6+.8)) + 2*level
		h := (1.6 + peak*.35) * u
		y := bounds.Y + inset + t*travel - h/2
		gap := seam * (1 - key.fusion)
		radius := .5 * u
		if gap <= .28 {
			w := lerp(base+seam+tick, 25, peak) * u
			bar := ui.Rect{X: right + xShift - w, Y: y, W: w, H: h}
			if peak > .35 {
				p.Shadow(bar, radius, 0, 0, 7*peak*u, 0, f.accent.Alpha(.28*peak*visibility))
			}
			p.Fill(bar, ink, radius)
			continue
		}
		leftWidth := (lerp(base, 18.8, key.fusion*.55) + (seam-gap)*.65) * u
		rightWidth := (tick + (seam-gap)*.35) * u
		leftEnd := seamX - gap*.5*u + xShift
		rightStart := seamX + gap*.5*u + xShift
		p.Fill(ui.Rect{X: leftEnd - leftWidth, Y: y, W: leftWidth, H: h}, ink, radius)
		p.Fill(ui.Rect{X: rightStart, Y: y, W: rightWidth, H: h}, ink, radius)
	}
	if f.motion && moving {
		p.AnimationFrame()
	} else if live || audioMoving {
		p.AnimationFrameRate(24)
	}
}

func keyBell(distance, spread float32) float32 {
	x := float64(distance / spread)
	return float32(math.Exp(-.5 * x * x))
}
