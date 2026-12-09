package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The capsule has its own clock and retained layouts. Moving the singing edge
// only repaints the lyric area, leaving the window and the other controls alone.
type islandLyrics struct {
	clock               lyricClock
	current, previous   islandLyricLine
	changed             time.Time
	previousPos         time.Duration
	fadeLeft, fadeRight bool
}

type islandLyricLine struct {
	line        lyrics.Line
	family      string
	original    *sweepLayout
	translation *ui.TextLayout
}

func (n *notch) islandLyricView(c *ui.Context, tr *netease.Track, singleLine bool) {
	a, pl := n.a, n.a.pl
	state := &n.island.lyrics
	pos := a.lyricNowOn(&state.clock, c.Now(), pl)
	line := lyrics.Line{}
	if tr != nil {
		lines, _ := a.shownLyrics()
		if len(lines) == 0 || lyrics.IsPlain(lines) {
			line.Text = tr.Name
			if artist := tr.ArtistNames(); artist != "" {
				line.Text += " - " + artist
			}
		} else {
			index := lyrics.Index(lines, pos)
			if index >= 0 && !lyrics.IsCredit(lines[index].Text) {
				line = lines[index]
			}
			if pl.Playing() && pl.Ready() && index+1 < len(lines) {
				until := time.Duration(float64(lines[index+1].At-pos) / pl.Speed())
				c.After(max(16*time.Millisecond, until))
			}
		}
	}
	if line.At != state.current.line.At || line.Text != state.current.line.Text || line.Translation != state.current.line.Translation {
		state.previous = state.current
		state.previousPos = pos
		state.current = islandLyricLine{line: line}
		state.changed = c.Now()
	} else if prev := state.current.line.Words; len(prev) != len(line.Words) || len(prev) > 0 && &prev[0] != &line.Words[0] {
		state.current = islandLyricLine{line: line}
	}
	height := float32(32)
	if singleLine {
		height = 16
	}
	box := ui.Box(c).MinWidth(0).Height(height).Clip()
	if state.fadeLeft || state.fadeRight {
		box.Effect(islandEdgeFade{left: state.fadeLeft, right: state.fadeRight})
	}
	if singleLine {
		box.FillWidth()
	} else {
		box.Grow(1)
	}
	ink := n.islandInk()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		moving := pl.Playing() && pl.Ready()
		now := a.lyricNowOn(&state.clock, p.Now(), pl)
		progress := float32(1)
		if state.previous.line.Text != "" {
			elapsed := min(1, max(0, float32(p.Now().Sub(state.changed))/float32(islandLineChange)))
			progress = ui.EaseOut(elapsed)
		}
		family := a.fontFamily()
		var fl, fr bool
		p.Clip(r, 0, func() {
			if progress < 1 {
				l, ri := state.previous.paint(p, r, family, state.previousPos, -8*progress, 1-progress, singleLine, ink.text)
				fl, fr = fl || l, fr || ri
				p.AnimationFrame()
			}
			l, ri := state.current.paint(p, r, family, now, 8*(1-progress), progress, singleLine, ink.text)
			fl, fr = fl || l, fr || ri
		})
		state.fadeLeft, state.fadeRight = fl, fr
		words := state.current.line.Words
		if moving && len(words) > 0 {
			index, fraction := lyrics.SungAt(words, now)
			if index >= 0 && fraction < 1 {
				p.AnimationFrame()
			} else if index+1 < len(words) {
				until := time.Duration(float64(words[index+1].Start-now) / pl.Speed())
				p.After(max(12*time.Millisecond, until))
			}
		}
	})
}

func (l *islandLyricLine) paint(p *ui.Painter, r ui.Rect, family string, pos time.Duration, dy, alpha float32, singleLine bool, ink ui.Color) (fadeLeft, fadeRight bool) {
	if alpha <= 0 || strings.TrimSpace(l.line.Text) == "" {
		return false, false
	}
	if l.original == nil || l.family != family {
		words := l.line.Words
		if len(words) == 0 {
			words = []lyrics.Word{{Text: l.line.Text}}
		}
		l.original = layoutSweep(words, ui.Font{Family: family, Size: 12, Weight: 600}, 0, 0, false)
		l.translation = nil
		if text := strings.Join(strings.Fields(l.line.Translation), " "); text != "" {
			l.translation = ui.ShapeText(text, ui.Font{Family: family, Size: 10}, 0)
		}
		l.family = family
	}
	row, sung := l.original.sweepTo(lyrics.SungAt(l.line.Words, pos))
	width := l.original.w
	shift := islandLyricX(width, r.W, sung)
	if singleLine {
		shift = min(0, shift)
	}
	y := r.Y + dy + (r.H-l.original.h)/2
	if !singleLine && l.translation != nil {
		y = r.Y + dy + (17-l.original.h)/2
	}
	at := ui.Point{X: r.X + shift, Y: y}
	if len(l.line.Words) == 0 {
		p.TextLayout(l.original.layout, at.X, at.Y, ink.Alpha(.92*alpha))
	} else {
		paintSweep(p, l.original, at, row, sung, sweepPaint{dim: ink.Alpha(.48 * alpha), bright: ink.Alpha(.99 * alpha), feather: 1})
	}
	fadeLeft = shift < -.5
	fadeRight = shift+width > r.W+.5
	if !singleLine && l.translation != nil {
		tw, th := l.translation.Size()
		fraction := min(1, max(0, sung/max(1, width)))
		tx := islandLyricX(tw, r.W, tw*fraction)
		p.TextLayout(l.translation, r.X+tx, r.Y+dy+17+(14-th)/2, ink.Alpha(.64*alpha))
		fadeLeft = fadeLeft || tx < -.5
		fadeRight = fadeRight || tx+tw > r.W+.5
	}
	return fadeLeft, fadeRight
}

// Short lines stay centered. For a long line, follow the sung position
// after it reaches the middle, stopping when the last glyph fits.
func islandLyricX(textWidth, viewWidth, sung float32) float32 {
	if textWidth <= viewWidth {
		return (viewWidth - textWidth) / 2
	}
	return -min(textWidth-viewWidth, max(0, sung-viewWidth/2))
}

// Draw premultiplied text bands with alpha, not a colored overlay that hides glass.
type islandEdgeFade struct{ left, right bool }

func (islandEdgeFade) EffectMargin() ui.Point { return ui.Point{} }
func (f islandEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X + from*scale, Y: inset.Y, W: (to - from) * scale, H: box.H * scale}
		dst := ui.Rect{X: box.X + from, Y: box.Y, W: to - from, H: box.H}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	edge := min(14, box.W/4)
	l, r := float32(0), box.W
	if f.left {
		l += edge
	}
	if f.right {
		r -= edge
	}
	draw(l, r, 1)
	const bands = 12
	for i := range bands {
		from, to := edge*float32(i)/bands, edge*float32(i+1)/bands
		alpha := easeRange((from+to)/2, 0, edge)
		if f.left {
			draw(from, to, alpha)
		}
		if f.right {
			draw(box.W-to, box.W-from, alpha)
		}
	}
}
