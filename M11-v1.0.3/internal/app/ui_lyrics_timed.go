package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
)

// timedLyricsState owns the viewport shared by the Now Playing lyrics and
// podcast captions. Desktop lyrics, stage and parsing do not own this scroll.
type timedLyricsState struct {
	track  music.TrackKey
	at     int
	scroll ui.ScrollState
	glide  lyricGlide
	dots   lyricDots
}

// showTrack starts a new viewport only when the displayed track changes.
func (v *timedLyricsState) showTrack(id music.TrackKey) {
	if v.track != id {
		*v = timedLyricsState{track: id}
		v.reanchor()
	}
}

// reanchor lets the next timed render place the active line again without
// resetting the user's scrolling. -1 already means before the first line.
func (v *timedLyricsState) reanchor() { v.at = -2 }

// viewport steps the shared scroll clock before constructing either view.
// The perspective layout needs the pre-step offset to align its arc.
func (v *timedLyricsState) viewport(c *ui.Context, key string, id music.TrackKey, h float32) (scroll ui.Element, beforeY, lag float32) {
	v.showTrack(id)
	beforeY = v.scroll.Y
	lag = v.glide.step(c, &v.scroll)
	scroll = ui.Scroll(c.Key(key)).Grow(1).TrackScroll(&v.scroll).Padding(0, 8, h*0.5, 0)
	return
}

// lyricsPane shows the lyrics of tr, and reports whether it has any, for
// their tools to show with them.
func (a *app) lyricsPane(c *ui.Context, tr *music.Track, h float32) lyricToolSet {
	pl := a.pl
	lines, loaded := a.shownLyrics()
	if len(lines) == 0 {
		col := ui.Column(c).Grow(1)
		if loaded {
			col.Center()
		}
		dim, _ := a.quietShown(c, col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			ui.Text(c, a.noLyricsText()).FontSize(24).FontWeight(700).TextColor(white.Alpha(0.4))
		})
		a.quietCard(c, dim, h*0.18)
		return lyricToolsNone
	}
	if lyrics.IsPlain(lines) {
		a.plainLyrics(c, "plain-lyrics", lines, 24*a.lyricScale(), false)
		return lyricToolsPlain
	}
	shift := a.lyricShift(tr.Ref())
	pos := a.lyricNow(c.Now(), pl)
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	v := &a.timedLyrics
	scroll, beforeY, lag := v.viewport(c, "lyrics", tr.Key(), h)
	a.lyricFace(scroll)
	// The lines dissolve at the pane's edges rather than being cut there:
	// a blurred line cut in half showed as a hard seam. The perspective
	// lyrics fade the pane as a whole, through an image of it; the flat
	// ones fade each line by where it is (linesStyle.edges), which costs
	// nothing: redrawing the image each frame made resizing the window
	// stutter.
	if a.settings.LyricPerspective && !a.more.npPortrait {
		scroll.Effect(scrollEdgeFade{depth: 72, top: easeRange(v.scroll.Y, 0, 16), bottom: 1})
	}
	st := linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW), weight: 800, lineHeight: 1.25, shift: shift,
		center: a.more.npPortrait, edges: !a.settings.LyricPerspective || a.more.npPortrait, scrolled: v.scroll.Y - beforeY}
	if a.settings.LyricPerspective {
		st.tilt = 2 * clamp01(float32(a.settings.LyricTilt))
		if a.motion != motionOff {
			st.bounce = clamp01(float32(a.settings.LyricBounce))
		}
	}
	if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 {
		if st.center {
			st.focusY = box.H * npDrumFocus
			st.arcY = box.Y + st.focusY + lag + v.scroll.Y - beforeY
			st.arcRadius = npDrumRadius(st.size, st.tilt, max(st.focusY, box.H-st.focusY))
			scroll.Padding(st.focusY, 0, box.H-st.focusY, 0)
		} else {
			// The sung line passes through the rightmost point of the arc.
			st.focusY = max(1, min(box.H, h*0.53-box.Y))
			st.arcY = box.Y + st.focusY + lag + v.scroll.Y - beforeY
			st.arcInset, st.arcRadius = min(125, box.W*0.17), box.H*0.82
			scroll.Padding(st.focusY, 8+st.arcInset*st.tilt, max(h*0.5, box.H-st.focusY), 0).
				TransformOrigin(0, st.focusY/box.H).RotateY(-19 * st.tilt).Perspective(max(700, box.W*2.7))
		}
	} else {
		// The glow round the line sung reaches further than the line's
		// own padding: the pane clipped it at its left and top, a hard
		// edge round a line set large or glowing bright (#596). The pane
		// reaches that much further, its lines kept where they were.
		keepGlowRoom(scroll, &st, h*0.5)
	}
	// The perspective lyrics blur as they always did; the regular view
	// as the listener chose. Never to save power.
	st.blurLevel = clamp01(float32(a.settings.LyricBlurLevel))
	st.blur = (st.focusY > 0 || a.settings.LyricBlur) && !a.settings.PowerSaver && st.blurLevel > 0
	dim, quiet := a.quietShown(c, scroll, tr, lines, loaded)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18)
	st.quiet, st.dots = quiet, !quiet
	a.timedLines(c, scroll, lines, pos, cur, lag, st, nil)
	return lyricToolsAll
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	center     bool
	size       float32
	weight     int
	lineHeight float32
	focusY     float32 // active line's anchor in the pane, or 0 in the regular view
	blur       bool    // the lines other than the one sung are blurred
	blurLevel  float32 // how much, 0 to 1, 0.5 as designed
	scrolled   float32 // movement since the previous layout
	edges      bool    // lines fade as they near the pane's top and foot
	arcY       float32 // arc center in the previous layout's coordinates
	arcInset   float32 // horizontal room reserved for the arc's rightmost point
	arcRadius  float32
	tilt       float32 // 1 preserves the original arc, 0 uses the flat layout
	bounce     float32 // the strength of the automatic scroll's overshoot
	quiet      bool
	dots       bool
	shift      time.Duration // how early they run, as a line clicked seeks
	// room is how far the pane reaches left of and above where its lines
	// are, for the glow (lyricGlowRoom).
	room float32
}

// inside returns the pane r less the room it keeps for the glow: where
// the lines show, which they fade and are brought to by.
func (st linesStyle) inside(r ui.Rect) ui.Rect {
	return ui.Rect{X: r.X + st.room, Y: r.Y + st.room, W: r.W - st.room, H: r.H - st.room}
}

// keepGlowRoom makes the lyrics pane scroll, of lines of style st, reach
// as far left and up as the glow round them, its lines kept where they
// were, the foot under them as tall as foot.
func keepGlowRoom(scroll ui.Element, st *linesStyle, foot float32) {
	st.room = lyricGlowRoom(st.size)
	scroll.Margin(-st.room, 0, 0, -st.room).Padding(st.room, 8, foot, st.room)
}

// lyricGlowRoom is how much further than a line's padding the glow round
// it reaches, lines of size set: 3 sigma of its widest blur.
func lyricGlowRoom(size float32) float32 {
	return max(0, float32(math.Ceil(float64(3*lineGlowWide*size)))-10)
}

// lineEdge uses the shown position, including both scroll and the glide.
func lineEdge(b, view ui.Rect, scrolled, lag float32) float32 {
	mid := b.Y + b.H/2 - scrolled - lag - view.Y
	return min(easeRange(mid, 0, npLyricEdge), easeRange(view.H-mid, 0, npLyricEdge))
}

// placeLine sets line where the lyrics show it, as laid out last in view
// and held back by lag: faded by the pane's edges, and round the arc or
// the drum.
func (a *app) placeLine(line ui.Element, st linesStyle, view ui.Rect, lag float32) {
	edge := float32(1)
	if b := line.LayoutBounds(); st.edges && view.H > 0 && b.H > 0 {
		if edge = lineEdge(b, view, st.scrolled, lag); edge < 1 && !st.center {
			line.Opacity(edge)
		}
	}
	if bounds := line.LayoutBounds(); !st.center && st.arcRadius > 0 && bounds.H > 0 {
		// The left end follows a circle; the line turns gently
		// outward with its radius as the lyrics roll past.
		r := st.arcRadius
		dy := bounds.Y + bounds.H/2 - st.arcY
		dy = max(-0.8*r, min(0.8*r, dy))
		dx := float32(math.Sqrt(float64(r*r - dy*dy)))
		angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
		line.Rotate(angle*st.tilt).Translate(max(0, st.arcInset-(r-dx))*st.tilt, 0)
	}
	if bounds := line.LayoutBounds(); st.center && st.arcRadius > 0 && bounds.H > 0 {
		d := npDrumAt(bounds.Y+bounds.H/2-st.arcY, st.arcRadius)
		// Its light follows the drum frame by frame, not on the
		// fade's curve, which would lag behind it turning.
		line.Translate(0, d.shift).Scale(d.scale, d.scale*d.squash).Opacity(d.light * edge)
	}
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	var active ui.Element
	view := st.inside(scroll.LayoutBounds())
	v := &a.timedLyrics
	d := &v.dots
	dotsOn := false
	if st.dots {
		if next, from, to := interludeAfterLine(lines, cur); next >= 0 && pos >= from && pos < to {
			if !d.shown || d.next != next {
				*d = lyricDots{shown: true, fresh: true, next: next}
			}
			d.from, d.to, dotsOn = from, to, true
		} else if next >= 0 && pos < from && pl.Playing() {
			c.After(from - pos + 20*time.Millisecond)
		}
	}
	dotsLaid, dotsWere, dotsNext := d.space, d.shown, d.next
	scroll.Children(func() {
		ui.Column(c).Gap(interludeGap).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				if d.shown && i == d.next {
					if dots := a.interludeDots(c, d, dotsOn, pos, st, view, lag); dotsOn {
						active = dots
					}
				}
				l = a.npLine(l)
				line := ui.ButtonBase(c.Key(i)).Column().AlignItems(ui.Start).Padding(10, 12).Radius(14).Gap(6).FocusRing(false).Label(l.Text)
				on := i == cur && !dotsOn
				hovered := line.Hovered()
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if hovered {
					alpha = 0.55
				}
				blur := float32(0)
				if st.blur && cur >= 0 && !on && !hovered && !line.FocusVisible() {
					distance := abs32(float32(i - cur))
					alpha *= 1 - 0.5*clamp01((distance-1)/4)
					k := 2 * st.blurLevel
					blur = min(4*k, 0.9*distance*k)
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				if b := line.LayoutBounds(); st.edges && view.H > 0 && b.H > 0 {
					// Where it is in the pane, as it shows, held back by lag.
					edge := lineEdge(b, view, st.scrolled, lag)
					if edge < 1 {
						line.Opacity(edge)
					}
				}
				if hovered {
					line.Background(white.Alpha(0.06))
				}
				scale := float32(0.94)
				if on {
					scale = 1
				}
				drum := npDrumPose{scale: 1, squash: 1, light: 1}
				line.TransformOrigin(0, 0.5)
				if st.center {
					line.WidthPercent(100).AlignItems(ui.Center).TransformOrigin(0.5, 0.5)
				}
				if bounds := line.LayoutBounds(); st.arcRadius > 0 && bounds.H > 0 {
					// The left end follows a circle; the line turns gently
					// outward with its radius as the lyrics roll past.
					r := st.arcRadius
					dy := bounds.Y + bounds.H/2 - st.arcY
					if st.center {
						drum = npDrumAt(dy, r)
						line.Translate(0, drum.shift)
						alpha *= drum.light
					} else {
						dy = max(-0.8*r, min(0.8*r, dy))
						dx := float32(math.Sqrt(float64(r*r - dy*dy)))
						angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
						line.Rotate(angle*st.tilt).Translate(max(0, st.arcInset-(r-dx))*st.tilt, 0)
					}
				}
				line.Scale(drum.scale, drum.scale*drum.squash).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				glows := on && a.settings.NpLight && !st.quiet
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column(c).AlignItems(ui.Start).Gap(6)
					if st.center {
						text.WidthPercent(100).AlignItems(ui.Center)
					}
					text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					if st.blur {
						text.Blur(text.AnimateTo("depth", blur, ui.Animation{Duration: 300 * time.Millisecond}))
					}
					text.Children(func() {
						ui.Box(c.Key("sung")).Children(func() {
							base := ui.Text(c.Key("lyric-text"), l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(npLyricSpacing).TextColor(white)
							if st.center {
								base.TextAlign(ui.Center)
							}
							if on && len(l.Words) != 0 {
								base.TextColor(white.Alpha(0))
								ui.Box(c.Key("sweep")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
									a.paintLineSung(p, r, l, st)
								})
							}
							if glows {
								a.lineGlow(c, l, st)
							}
						})
						if l.Translation != "" && a.settings.LyricTrans {
							ui.Text(c, l.Translation).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						} else if l.Roman != "" && a.settings.LyricRoman {
							// How it reads, where the translation goes (1.4.0).
							ui.Text(c.Key("roman"), l.Roman).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						}
					})
				})
				if line.Clicked() {
					pl.Seek(l.At - st.shift)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	box := st.inside(scroll.LayoutBounds())
	focus := lyricFocus{st.focusY, box.W, box.H, st.size, st.tilt, a.lyricFamily(), a.settings.LyricTrans, a.settings.LyricRoman}
	// Wait for layout to take the new padding or type size before measuring the target.
	if focus != v.glide.focus {
		v.glide.focus = focus
		// The new layout may move the offset to keep it in range: not the
		// listener scrolling.
		v.glide.reflowed = true
		v.reanchor()
		c.AnimationFrame()
		return
	}
	// Bring the line sung to the center of the arc, or a third of the way down.
	// Not while the listener looks through the lines.
	at := cur
	if dotsOn {
		at = -3 - d.next
	}
	if at != v.at && !v.glide.holding(c, scroll) {
		if st.focusY == 0 {
			box = st.inside(scroll.Bounds())
		}
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			lb := active.LayoutBounds()
			laid := lb.H > 0
			if dotsOn {
				laid, lb.H = lb.W > 0, interludeHeight(st)
			} else if dotsWere && dotsNext <= cur {
				lb.Y -= dotsLaid
			}
			if laid && box.H > 0 {
				target = lb.Y - box.Y + v.scroll.Y - box.H*0.3
				if st.focusY > 0 {
					target = lb.Y + lb.H/2 - box.Y + v.scroll.Y - st.focusY
				}
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		v.at = at
		v.glide.to(c, &v.scroll, min(max(0, target), v.scroll.MaxY), st.bounce)
		if a.npK < 0.5 {
			// Opening: they are there, rather than scrolling as the view grows.
			v.glide.on = false
		}
	}
}

// lyricFocus records the layout inputs that can move the line relative to the arc.
type lyricFocus struct {
	y, width, height, size, tilt float32
	font                         string
	translation, roman           bool
}

// lyricGlide scrolls the lyrics to the line sung with a damped spring.
// ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on                     bool
	a, b, decay, frequency float64
	start                  time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
	// When the listener last scrolled the lines: they stay where they
	// were taken for a while (lyricHold), to pick a line from.
	took  time.Time
	focus lyricFocus
	// The layout changed last frame: an offset moved with it is no
	// scroll of the listener.
	reflowed bool
}

// lyricHold is how long the lines stay where the listener scrolled them
// before following the song again; lyricHoldOver, while the pointer
// stays over them.
const (
	lyricHold     = 4 * time.Second
	lyricHoldOver = 10 * time.Second
)

// holding reports whether the lines stay where the listener scrolled
// them, rather than following the song.
func (g *lyricGlide) holding(c *ui.Context, scroll ui.Element) bool {
	if g.took.IsZero() {
		return false
	}
	hold := lyricHold
	if scroll.Hovered() {
		hold = lyricHoldOver
	}
	if left := hold - c.Now().Sub(g.took); left > 0 {
		c.After(left + 20*time.Millisecond)
		return true
	}
	g.took = time.Time{}
	return false
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-g.decay * t)
	if g.frequency == 0 {
		lag := g.a + g.b*t
		return lag * e, (g.b - g.decay*lag) * e
	}
	sin, cos := math.Sincos(g.frequency * t)
	lag = g.a*cos + g.b*sin
	return lag * e, (g.frequency*(g.b*cos-g.a*sin) - g.decay*lag) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target, bounce float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	// Long seeks should land gently as well. Limit the bounce of a jump
	// across many lines without changing the speed of ordinary line changes.
	strength := float64(bounce) * 220 / max(220, math.Abs(g.a))
	ratio := 1 - 0.45*strength
	g.decay = lyricOmega * ratio
	g.frequency = lyricOmega * math.Sqrt(1-ratio*ratio)
	g.b = v + g.decay*g.a
	if g.frequency > 0 {
		g.b /= g.frequency
	}
	c.AnimationFrame()
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows, and holds the lines there a while.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	reflowed := g.reflowed
	g.reflowed = false
	lag, v := g.at(c.Now())
	if s.Y != g.set && reflowed {
		g.set = s.Y
	} else if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		if g.on {
			s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		}
		g.set, g.took = s.Y, c.Now()
		return 0
	}
	if !g.on {
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
