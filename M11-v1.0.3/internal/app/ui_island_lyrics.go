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
	clock             lyricClock
	current, previous islandLyricLine
	changed           time.Time
	previousPos       time.Duration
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
		height = 18
	}
	ui.Box(c).Grow(1).MinWidth(0).Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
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
		p.Clip(r, 0, func() {
			clipped := false
			if progress < 1 {
				clipped = state.previous.paint(p, r, family, state.previousPos, -8*progress, 1-progress, singleLine)
				p.After(time.Second / 45)
			}
			if state.current.paint(p, r, family, now, 8*(1-progress), progress, singleLine) || clipped {
				islandLyricEdges(p, r)
			}
		})
		words := state.current.line.Words
		if moving && len(words) > 0 {
			index, fraction := lyrics.SungAt(words, now)
			if index >= 0 && fraction < 1 {
				p.After(time.Second / 45)
			} else if index+1 < len(words) {
				until := time.Duration(float64(words[index+1].Start-now) / pl.Speed())
				p.After(max(12*time.Millisecond, until))
			}
		}
	})
}

func (l *islandLyricLine) paint(p *ui.Painter, r ui.Rect, family string, pos time.Duration, dy, alpha float32, singleLine bool) (clipped bool) {
	if alpha <= 0 || strings.TrimSpace(l.line.Text) == "" {
		return false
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
	y := r.Y + dy + (r.H-l.original.h)/2
	if !singleLine && l.translation != nil {
		y = r.Y + dy + (17-l.original.h)/2
	}
	at := ui.Point{X: r.X + shift, Y: y}
	if len(l.line.Words) == 0 {
		p.TextLayout(l.original.layout, at.X, at.Y, white.Alpha(.91*alpha))
	} else {
		paintSweep(p, l.original, at, row, sung, sweepPaint{dim: white.Alpha(.53 * alpha), bright: white.Alpha(.99 * alpha), feather: 1})
	}
	clipped = width > r.W+.5
	if !singleLine && l.translation != nil {
		tw, th := l.translation.Size()
		fraction := min(1, max(0, sung/max(1, width)))
		tx := islandLyricX(tw, r.W, tw*fraction)
		p.TextLayout(l.translation, r.X+tx, r.Y+dy+17+(14-th)/2, white.Alpha(.69*alpha))
		clipped = clipped || tw > r.W+.5
	}
	return clipped
}

// Short lines stay centered. For a long line, follow the sung position
// after it reaches the middle, stopping when the last glyph fits.
func islandLyricX(textWidth, viewWidth, sung float32) float32 {
	if textWidth <= viewWidth {
		return (viewWidth - textWidth) / 2
	}
	return -min(textWidth-viewWidth, max(0, sung-viewWidth/2))
}

func islandLyricEdges(p *ui.Painter, r ui.Rect) {
	base := ui.Hex(notchEdgeBackground)
	w := min(7, r.W/4)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, ui.LinearGradient{Angle: 90, From: base, To: base.Alpha(0)}, 0)
	p.FillGradient(ui.Rect{X: r.X + r.W - w, Y: r.Y, W: w, H: r.H}, ui.LinearGradient{Angle: 90, From: base.Alpha(0), To: base}, 0)
}
