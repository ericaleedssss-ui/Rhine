package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// Separate layouts from the compact capsule: its outgoing layer can still be
// painting while Cinema crystallizes, with different fonts and line metrics.
type islandCinemaLyrics struct {
	clock                     lyricClock
	current                   islandLyricLine
	prev, next, title, artist cinemaText
}

type cinemaText struct {
	text   string
	font   ui.Font
	layout *ui.TextLayout
}

func (s *cinemaText) shape(text string, font ui.Font) *ui.TextLayout {
	if s.layout == nil || s.text != text || s.font.Family != font.Family || s.font.Size != font.Size || s.font.Weight != font.Weight {
		s.layout = ui.ShapeText(strings.Join(strings.Fields(text), " "), font, 0)
		s.text, s.font = text, font
	}
	return s.layout
}

func (n *notch) islandCinemaLyricView(c *ui.Context, title, artist string, ink palette) {
	const width = islandOpenW - 2*cinemaPadX - cinemaLyricInset
	const stageY = cinemaPadTop + cinemaTopH
	const stageH = cinemaStaveY - stageY
	a, state := n.a, &n.island.cinemaLyrics
	pl := a.pl
	family := a.fontFamily()
	font := func(size float32, weight int) ui.Font { return ui.Font{Family: family, Size: size, Weight: weight} }
	moving := pl.Playing() && pl.Ready()
	pos := a.lyricNowOn(&state.clock, c.Now(), pl)
	lines, _ := a.shownLyrics()
	var prev, next string
	var line lyrics.Line
	if pl.Current() != nil && len(lines) > 0 && !lyrics.IsPlain(lines) {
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
		if moving && i+1 < len(lines) {
			c.After(max(12*time.Millisecond, time.Duration(float64(lines[i+1].At-pos)/pl.Speed())))
		}
	}
	stage := ui.Column(c).Absolute().Left(cinemaPadX+cinemaLyricInset).Top(stageY).
		Size(width, stageH).Justify(ui.Center)
	stage.Children(func() {
		if strings.TrimSpace(line.Text) == "" {
			cinemaLyricRow(c.Key("title"), width, 25, state.title.shape(title, font(16.5, 700)), ink.text.Alpha(.91), nil, nil)
			if artist != "" {
				cinemaLyricRow(c.Key("artist"), width, 18, state.artist.shape(artist, font(12, 400)), ink.text.Alpha(.68), nil, nil)
			}
			return
		}
		curr := &state.current
		words := curr.line.Words
		if curr.original == nil || curr.family != family || curr.line.At != line.At || curr.line.Text != line.Text || curr.line.Translation != line.Translation || len(words) != len(line.Words) || len(words) > 0 && &words[0] != &line.Words[0] {
			words = line.Words
			if len(words) == 0 {
				words = []lyrics.Word{{Text: strings.Join(strings.Fields(line.Text), " ")}}
			}
			*curr = islandLyricLine{line: line, family: family, original: layoutSweep(words, font(16.5, 700), 0, 0, false)}
			if tr := strings.Join(strings.Fields(line.Translation), " "); tr != "" {
				curr.translation = ui.ShapeText(tr, font(12, 400), 0)
			}
		}
		main := *curr // immutable snapshot for paint-only VSync frames
		if prev != "" {
			cinemaLyricRow(c.Key("prev"), width, 18, state.prev.shape(prev, font(12, 500)), ink.text.Alpha(.34), nil, nil)
		} else {
			ui.Box(c.Key("prev-empty")).Height(18)
		}
		var sample struct {
			frame     time.Time
			pos       time.Duration
			word, row int
			fraction  float64
			x         float32
		}
		sungX := func(p *ui.Painter) float32 {
			if now := p.Now(); !now.Equal(sample.frame) {
				sample.frame = now
				sample.pos = a.lyricNowOn(&state.clock, now, pl)
				sample.word, sample.fraction = lyrics.SungAt(main.line.Words, sample.pos)
				sample.row, sample.x = main.original.sweepTo(sample.word, sample.fraction)
			}
			return sample.x
		}
		cinemaLyricRow(c.Key("current"), width, 24, main.original.layout, ink.text.Alpha(.95),
			sungX,
			func(p *ui.Painter, pt ui.Point) {
				words := main.line.Words
				if len(words) == 0 {
					p.TextLayout(main.original.layout, pt.X, pt.Y, ink.text.Alpha(.96))
					return
				}
				word, fraction := sample.word, sample.fraction
				paintSweep(p, main.original, pt, sample.row, sample.x, sweepPaint{dim: ink.text.Alpha(.53), bright: ink.text, feather: 1.2})
				if moving {
					if word >= 0 && fraction < 1 {
						p.AnimationFrame()
					} else if word+1 < len(words) {
						p.After(max(12*time.Millisecond, time.Duration(float64(words[word+1].Start-sample.pos)/pl.Speed())))
					}
				}
			})
		if main.translation != nil {
			tw, _ := main.translation.Size()
			cinemaLyricRow(c.Key("translation"), width, 17, main.translation, ink.text.Alpha(.72), func(p *ui.Painter) float32 {
				return tw * clamp01(sungX(p)/max(1, main.original.w))
			}, nil)
		}
		if next != "" {
			cinemaLyricRow(c.Key("next"), width, 18, state.next.shape(next, font(12, 500)), ink.text.Alpha(.34), nil, nil)
		} else {
			ui.Box(c.Key("next-empty")).Height(18)
		}
	})
}

// The effect is only installed for a line that can overflow. Its direction is
// evaluated in the same paint as glyph placement, including paint-only frames.
func cinemaLyricRow(c *ui.Context, width, height float32, layout *ui.TextLayout, color ui.Color, sung func(*ui.Painter) float32, draw func(*ui.Painter, ui.Point)) {
	w, h := layout.Size()
	box := ui.Box(c).Size(width, height)
	fade := new(islandEdgeFade)
	if w > width+.5 {
		box.Clip().Effect(fade)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		x := float32(0)
		if sung != nil {
			x = sung(p)
		}
		shift := islandLyricX(w, r.W, x)
		fade.left, fade.right = shift < -.5, shift+w > r.W+.5
		at := ui.Point{X: r.X + shift, Y: r.Y + (r.H-h)/2}
		if draw != nil {
			draw(p, at)
		} else {
			p.TextLayout(layout, at.X, at.Y, color)
		}
	})
}
