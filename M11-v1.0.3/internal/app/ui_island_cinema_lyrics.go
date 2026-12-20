package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// Cinema owns its layout and pan state: the compact capsule may still be
// painting during the morph, and uses a different, word-following scroll.
type islandCinemaLyrics struct {
	clock                     lyricClock
	current                   islandLyricLine
	prev, next, title, artist cinemaText
	lineKey                   cinemaLineKey
	lineChanged               time.Time
	pan                       cinemaPan
	entryMask                 *ui.Canvas
}

type cinemaLineKey struct {
	track string
	at    time.Duration
	text  string
}

const (
	cinemaTextInset  = 6
	cinemaTextW      = cinemaStageW - cinemaTextInset
	cinemaSungTrack  = -.15
	cinemaPanStart   = .16
	cinemaPanStop    = .84
	cinemaPanSnap    = .25
	cinemaEntryTime  = 340 * time.Millisecond
	cinemaSubDelay   = 35 * time.Millisecond
	cinemaPaintFloor = 12 * time.Millisecond
)

type cinemaLyricSlot struct {
	top, height, size float32
}

type cinemaLyricSlots struct {
	prev, sung, translation, next cinemaLyricSlot
}

func cinemaSlots(translated bool) cinemaLyricSlots {
	if translated {
		return cinemaLyricSlots{prev: cinemaLyricSlot{5, 16, 11}, sung: cinemaLyricSlot{32, 22, 15.5},
			translation: cinemaLyricSlot{60, 18, 12}, next: cinemaLyricSlot{90, 16, 11}}
	}
	return cinemaLyricSlots{prev: cinemaLyricSlot{14, 17, 11.5}, sung: cinemaLyricSlot{46, 24, 16.5}, next: cinemaLyricSlot{85, 17, 11.5}}
}

// comfortPan holds at each end and joins the holds with zero slope.
func comfortPan(p float64) float32 {
	switch {
	case p <= cinemaPanStart:
		return 0
	case p >= cinemaPanStop:
		return 1
	default:
		return float32(.5 - .5*math.Cos(math.Pi*(p-cinemaPanStart)/(cinemaPanStop-cinemaPanStart)))
	}
}

func cinemaLineDuration(start, next, trackLen time.Duration) time.Duration {
	switch {
	case next > start:
		return next - start
	case trackLen > start:
		return trackLen - start
	default:
		return 5 * time.Second
	}
}

type cinemaPan struct {
	currScrollX, transScrollX float32
	lastFrame                 time.Time
	lastPos                   time.Duration
}

// Follow the same time envelope with both rows. Using time alone keeps a YRC
// word boundary from lurching the viewport and gives LRC exactly the same glide.
func (s *cinemaPan) step(now time.Time, pos, start, duration time.Duration, speed float64, moving bool, curr, trans float32) (again bool, wake time.Duration) {
	dt := now.Sub(s.lastFrame)
	first := s.lastFrame.IsZero()
	frac := float64(pos-start) / float64(duration)
	fraction := comfortPan(frac)
	targetX, targetSub := curr*fraction, trans*fraction
	if !moving {
		// A plain pause freezes the viewport; scrubbing while paused shows the
		// selected part immediately, without scheduling a settling animation.
		if first || (pos-s.lastPos).Abs() > lyricClockJump {
			s.currScrollX, s.transScrollX = targetX, targetSub
		}
	} else if !first && (pos-s.lastPos-time.Duration(float64(max(0, dt))*speed)).Abs() > 250*time.Millisecond {
		s.currScrollX, s.transScrollX = targetX, targetSub // a seek within this line
	} else if !first && dt > 0 {
		alpha := float32(-math.Expm1(-dt.Seconds() * 7.5))
		approach := func(x, target float32) float32 {
			x += (target - x) * alpha
			if abs32(target-x) <= cinemaPanSnap {
				return target
			}
			return x
		}
		s.currScrollX = approach(s.currScrollX, targetX)
		s.transScrollX = approach(s.transScrollX, targetSub)
	}
	s.lastFrame, s.lastPos = now, pos
	s.currScrollX, s.transScrollX = min(curr, s.currScrollX), min(trans, s.transScrollX)
	if !moving || max(curr, trans) <= 1 {
		return false, 0
	}
	if frac < cinemaPanStart && s.currScrollX == 0 && s.transScrollX == 0 {
		return false, max(cinemaPaintFloor, time.Duration((cinemaPanStart-frac)*float64(duration)/speed))
	}
	return frac < cinemaPanStop || s.currScrollX != targetX || s.transScrollX != targetSub, 0
}

func cinemaFeather(overflow, scroll float32) (left, right float32) {
	return 28 * clamp01(scroll/20), 28 * clamp01((overflow-scroll)/20)
}

type cinemaText struct {
	text    string
	font    ui.Font
	spacing float32
	layout  *ui.TextLayout
}

func shapeCinemaText(text string, font ui.Font, spacing float32) *ui.TextLayout {
	return ui.ShapeRichText([]ui.Span{{Text: strings.Join(strings.Fields(text), " "), LetterSpacing: spacing}}, font, 0)
}

func (s *cinemaText) shape(text string, font ui.Font, spacing float32) *ui.TextLayout {
	if s.layout == nil || s.text != text || s.font != font || s.spacing != spacing {
		s.layout = shapeCinemaText(text, font, spacing)
		s.text, s.font, s.spacing = text, font, spacing
	}
	return s.layout
}

func (n *notch) islandCinemaLyricView(c *ui.Context, title, artist string, ink palette, visible bool) {
	a, state := n.a, &n.island.cinemaLyrics
	pl := a.pl
	moving := visible && pl.Playing() && pl.Ready()
	pos := a.lyricNowOn(&state.clock, c.Now(), pl)
	lines, _ := a.shownLyrics()
	var track string
	var prev, next string
	var line lyrics.Line
	var until time.Duration
	if tr := pl.Current(); tr != nil {
		track = tr.ID
		if len(lines) > 0 && !lyrics.IsPlain(lines) {
			i := lyrics.Index(lines, pos)
			if i >= 0 && !lyrics.IsCredit(lines[i].Text) {
				line = lines[i]
			}
			for j := i - 1; j >= 0; j-- {
				if prev = lines[j].Text; prev != "" && !lyrics.IsCredit(prev) {
					break
				}
				prev = ""
			}
			for j := i + 1; j < len(lines); j++ {
				if next = lines[j].Text; next != "" && !lyrics.IsCredit(next) {
					break
				}
				next = ""
			}
			if i+1 < len(lines) {
				until = lines[i+1].At
				if moving {
					c.After(max(cinemaPaintFloor, time.Duration(float64(until-pos)/pl.Speed())))
				}
			}
		}
	}
	useMotion := !a.settings.PowerSaver && a.motion != motionOff
	key := cinemaLineKey{track: track, at: line.At, text: line.Text}
	if key != state.lineKey {
		state.lineChanged = time.Time{}
		if useMotion && moving && key.track == state.lineKey.track && state.lineKey.text != "" && key.text != "" {
			state.lineChanged = c.Now()
		}
		state.lineKey, state.pan = key, cinemaPan{}
	}
	if !moving || !useMotion {
		state.lineChanged = time.Time{}
	}
	if !visible {
		state.pan.lastFrame = time.Time{} // the hot-comment crossfade does not own the lyric clock
	}
	stage := ui.Box(c).Fill().PassThrough()
	if strings.TrimSpace(line.Text) == "" {
		mainSlot := cinemaLyricSlot{46, 24, 16.5}
		if artist != "" {
			mainSlot.top = 36
		}
		family := a.fontFamily()
		main := state.title.shape(title, ui.Font{Family: family, Size: mainSlot.size, Weight: 600}, cinemaSungTrack)
		var sub *ui.TextLayout
		if artist != "" {
			sub = state.artist.shape(artist, ui.Font{Family: family, Size: 12, Weight: 400}, 0)
		}
		stage.Draw(func(p *ui.Painter, r ui.Rect) {
			paintCinemaCue(p, r, mainSlot, main, ink.text.Alpha(.91), 0, 1)
			paintCinemaCue(p, r, cinemaLyricSlot{61, 18, 12}, sub, ink.text.Alpha(.68), 0, 1)
		})
		return
	}

	translation := strings.TrimSpace(line.Translation)
	slots := cinemaSlots(translation != "")
	family := a.lyricFamily()
	font := func(size float32, weight int) ui.Font {
		return ui.Font{Family: family, Size: size, Weight: weight, LineHeight: 1.25}
	}
	curr := &state.current
	oldWords, words := curr.line.Words, line.Words
	if curr.original == nil || curr.family != family || curr.line.At != line.At || curr.line.Text != line.Text || curr.line.Translation != line.Translation ||
		len(oldWords) != len(words) || len(words) > 0 && &oldWords[0] != &words[0] {
		mainFont := font(slots.sung.size, 650)
		*curr = islandLyricLine{line: line, family: family}
		if len(words) > 0 {
			curr.original = layoutSweep(words, mainFont, 0, cinemaSungTrack, false)
		} else {
			layout := shapeCinemaText(line.Text, mainFont, cinemaSungTrack)
			w, h := layout.Size()
			curr.original = &sweepLayout{layout: layout, w: w, h: h}
		}
		if translation != "" {
			curr.translation = shapeCinemaText(translation, font(slots.translation.size, 400), 0)
		}
	}
	var before, after *ui.TextLayout
	if prev != "" {
		before = state.prev.shape(prev, font(slots.prev.size, 400), 0)
	}
	if next != "" {
		after = state.next.shape(next, font(slots.next.size, 400), 0)
	}
	main := *curr // immutable layouts; one draw samples and advances both rows
	currOverflow := max(0, main.original.w-cinemaTextW)
	var transOverflow float32
	if main.translation != nil {
		tw, _ := main.translation.Size()
		transOverflow = max(0, tw-cinemaTextW)
	}
	duration := cinemaLineDuration(line.At, until, pl.Duration())
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		moving := visible && pl.Playing() && pl.Ready()
		pos := a.lyricNowOn(&state.clock, now, pl)
		if visible {
			again, wake := state.pan.step(now, pos, line.At, duration, pl.Speed(), moving, currOverflow, transOverflow)
			if again {
				p.AnimationFrame()
			} else if wake > 0 {
				p.After(wake)
			}
		}
		entrance, subEntrance := float32(1), float32(1)
		if moving && !state.lineChanged.IsZero() {
			age := now.Sub(state.lineChanged)
			entrance = cinemaEntryEase(age)
			subEntrance = cinemaEntryEase(age - cinemaSubDelay)
			if entrance < 1 || main.translation != nil && subEntrance < 1 {
				p.AnimationFrame()
			}
		}
		paintCinemaCue(p, r, slots.prev, before, ink.text.Alpha(.34), 4*(1-entrance), .5+.5*entrance)
		paintCinemaCue(p, r, slots.next, after, ink.text.Alpha(.34), 4*(1-entrance), .5+.5*entrance)
		lightX, dim := main.original.w+4, ink.text.Alpha(.96)
		if len(words) > 0 {
			word, fraction := lyrics.SungAt(words, pos)
			_, lightX = main.original.sweepTo(word, fraction)
			dim = ink.text.Alpha(.59)
			if moving {
				if word >= 0 && fraction < 1 {
					p.AnimationFrame()
				} else if word+1 < len(words) {
					p.After(max(cinemaPaintFloor, time.Duration(float64(words[word+1].Start-pos)/pl.Speed())))
				}
			}
		}
		left, right := cinemaFeather(currOverflow, state.pan.currScrollX)
		paintCinemaRow(p, r, slots.sung, main.original.layout, cinemaRowPaint{
			scroll: state.pan.currScrollX, left: left, right: right, sung: lightX, dim: dim, bright: ink.text.Alpha(.96),
			dy: 11 * (1 - entrance), alpha: .2 + .8*entrance, scale: .985 + .015*entrance, blur: 2.2 * (1 - entrance),
		}, &state.entryMask)
		if main.translation != nil {
			left, right = cinemaFeather(transOverflow, state.pan.transScrollX)
			color := ink.text.Alpha(.72)
			paintCinemaRow(p, r, slots.translation, main.translation, cinemaRowPaint{
				scroll: state.pan.transScrollX, left: left, right: right, dim: color, bright: color,
				dy: 7 * (1 - subEntrance), alpha: .2 + .8*subEntrance, scale: 1,
			}, nil)
		}
	})
}

func cinemaEntryEase(age time.Duration) float32 {
	u := clamp01(float32(age) / float32(cinemaEntryTime))
	v := 1 - u
	return 1 - v*v*v
}
