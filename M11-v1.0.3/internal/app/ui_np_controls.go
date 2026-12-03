package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/player"
	"time"
)

const scrubTouch = 6

func (a *app) npScrubber(c *ui.Context, st *scrubState, track, fill ui.Color, height float32, smoke ui.Color) ui.Element {
	pl := a.pl
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	// It takes hold scrubTouch over and under what it takes up, for a
	// finger on a touch screen: the thin bar was hard to catch.
	s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(height+2*scrubTouch).Margin(-scrubTouch, 0, -scrubTouch, 0).
		FocusRing(false).Label("播放进度").Cursor(ui.CursorPointer)
	// The press and its release come to the bar wherever the pointer is,
	// and go on to the slider, which follows the pointer.
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	pressed := st.held
	switch {
	case pressed:
		st.active = true
	case st.active:
		// Let go: there, but not right at the end, which would end the
		// song as it begins to play.
		st.active = false
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	case s.Changed():
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	}
	hot := s.Hovered() || pressed
	thick := float32(4)
	if hot {
		thick = 6
	}
	thick = s.AnimateTo("thick", thick, ui.Snappy)
	knob := float32(0)
	if hot {
		knob = 1
	}
	if st.lens {
		// The lens swells as it is held, and settles with a little spring.
		if pressed {
			knob = 1.25
		}
		knob = s.AnimateTo("knob", knob, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	} else {
		knob = s.AnimateTo("knob", knob, ui.Snappy)
	}
	// The smoke settles away as the music pauses, and while dragging.
	smoking := float32(0)
	if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !st.active {
		smoking = 1
	}
	smoking = s.AnimateTo("smoke", smoking, ui.Animation{Duration: 600 * time.Millisecond})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		drops := false
		if st == &a.npScrub && !st.active && !pressed {
			head, drops = a.stepTogetherDrops(p, st, r, head, dur)
		} else {
			st.drops.set = false
		}
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if st.lamp {
			drawBarGlow(p, played, cy, a.glowColor, a.glowGain())
		}
		if smoking > 0.01 {
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			drawStreak(p, played, head, cy, thick, st.level.group(0, 6), fill, smoke, smoking)
		} else {
			p.Fill(played, fill, thick/2)
		}
		if drops {
			a.drawTogetherDrops(p, st, r, cy, fill, knob)
		} else if st.lens && knob > 0.01 {
			w, h := 30*knob, 18*knob
			k := ui.Rect{X: head - w/2, Y: cy - h/2, W: w, H: h}
			p.Fill(k, white, h/2)
		} else if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		if pressed && dur > 0 {
			drawScrubTime(p, r, head, y, at)
		}
		switch {
		case smoking > 0.01 && (pl.Playing() || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.After(time.Second / 30)
		case pl.Playing() && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.After(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

func (a *app) npTransport(c *ui.Context, color ui.Color, size float32) {
	pl := a.pl
	ui.Row(c).Gap(size * 0.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if iconButton(c.Key("prev"), iconPrev, size*0.85, color, "上一首").Clicked() {
			pl.Prev()
		}
		play := playButton(c.Key("play"), pl.Playing(), size*1.25, color)
		a.playSpot = play.LayoutBounds()
		if a.playFlies != nil {
			a.playFlies(play)
		}
		if play.Clicked() {
			pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, size*0.85, color, "下一首").Clicked() {
			pl.Next()
		}
	})
}

func modeIcon(m player.PlayMode) *ui.SVG {
	switch m {
	case player.ModeLoop:
		return iconRepeat
	case player.ModeOne:
		return iconRepeat1
	case player.ModeShuffle:
		return iconShuffle
	}
	return iconOrder
}

var (
	iconOrder       = strokeIcon(`<path d="M3 6h13"/><path d="M3 12h9"/><path d="M3 18h9"/><path d="M18 8v12"/><path d="m15 17 3 3 3-3"/>`)
	npIconHeart     = strokeIcon(`<path d="M12 20.5c-.35 0-.7-.12-.98-.37C7.1 16.7 2.5 13.05 2.5 8.85 2.5 5.95 4.75 3.75 7.55 3.75c1.8 0 3.35.9 4.45 2.4 1.1-1.5 2.65-2.4 4.45-2.4 2.8 0 5.05 2.2 5.05 5.1 0 4.2-4.6 7.85-8.52 11.28-.28.25-.63.37-.98.37z"/>`)
	npIconHeartFill = roundFillIcon(`<path d="M12 20.5c-.35 0-.7-.12-.98-.37C7.1 16.7 2.5 13.05 2.5 8.85 2.5 5.95 4.75 3.75 7.55 3.75c1.8 0 3.35.9 4.45 2.4 1.1-1.5 2.65-2.4 4.45-2.4 2.8 0 5.05 2.2 5.05 5.1 0 4.2-4.6 7.85-8.52 11.28-.28.25-.63.37-.98.37z"/>`)
)

func roundFillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}
