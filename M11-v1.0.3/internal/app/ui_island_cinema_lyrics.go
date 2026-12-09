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

// All anchors are relative to the lyric stage, not to the total height of
// its contents. A translation coming or going must not move the sung line.
const (
	cinemaSungCenter = cinemaStageH/2 - 6
	cinemaSungHeight = 28
	cinemaCueHeight  = 18
	cinemaSungTrack  = -.15
	cinemaCueTrack   = .15
)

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

func (n *notch) islandCinemaLyricView(c *ui.Context, title, artist string, ink palette) {
	a, state := n.a, &n.island.cinemaLyrics
	pl := a.pl
	// Keep Now Playing's font choice (including its optional lyrics override),
	// but give the compact stage its own sizes and tracking.
	family := a.lyricFamily()
	mainFont := ui.Font{Family: family, Size: 17, Weight: 600, LineHeight: 1.25}
	translationFont := ui.Font{Family: family, Size: 12.5, Weight: 400, LineHeight: 1.3}
	cueFont := ui.Font{Family: family, Size: 11.5, Weight: 400, LineHeight: 1.3}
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
	stage := ui.Box(c).Fill()
	stage.Children(func() {
		if strings.TrimSpace(line.Text) == "" {
			center := float32(cinemaStageH / 2.)
			if artist != "" {
				center -= 10
			}
			font := ui.Font{Family: a.fontFamily(), Size: 17, Weight: 600}
			cinemaLyricRow(c.Key("title"), center, cinemaSungHeight, state.title.shape(title, font, cinemaSungTrack), ink.text.Alpha(.91), nil, nil)
			if artist != "" {
				font.Size, font.Weight = 12.5, 400
				cinemaLyricRow(c.Key("artist"), center+24, cinemaCueHeight, state.artist.shape(artist, font, cinemaCueTrack), ink.text.Alpha(.68), nil, nil)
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
			*curr = islandLyricLine{line: line, family: family, original: layoutSweep(words, mainFont, 0, cinemaSungTrack, false)}
			if tr := strings.Join(strings.Fields(line.Translation), " "); tr != "" {
				curr.translation = shapeCinemaText(tr, translationFont, cinemaCueTrack)
			}
		}
		main := *curr // immutable snapshot for paint-only VSync frames
		if prev != "" {
			cinemaLyricRow(c.Key("prev"), cinemaSungCenter-26, cinemaCueHeight, state.prev.shape(prev, cueFont, cinemaCueTrack), ink.text.Alpha(.43), nil, nil)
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
		cinemaLyricRow(c.Key("current"), cinemaSungCenter, cinemaSungHeight, main.original.layout, ink.text.Alpha(.96),
			sungX,
			func(p *ui.Painter, pt ui.Point) {
				words := main.line.Words
				if len(words) == 0 {
					p.TextLayout(main.original.layout, pt.X, pt.Y, ink.text.Alpha(.96))
					return
				}
				word, fraction := sample.word, sample.fraction
				paintSweep(p, main.original, pt, sample.row, sample.x, sweepPaint{dim: ink.text.Alpha(.59), bright: ink.text, feather: 1.2})
				if moving {
					if word >= 0 && fraction < 1 {
						p.AnimationFrame()
					} else if word+1 < len(words) {
						p.After(max(12*time.Millisecond, time.Duration(float64(words[word+1].Start-sample.pos)/pl.Speed())))
					}
				}
			})
		nextCenter := float32(cinemaSungCenter + 26)
		if main.translation != nil {
			tw, _ := main.translation.Size()
			cinemaLyricRow(c.Key("translation"), cinemaSungCenter+23, cinemaCueHeight, main.translation, ink.text.Alpha(.77), func(p *ui.Painter) float32 {
				return tw * clamp01(sungX(p)/max(1, main.original.w))
			}, nil)
			nextCenter = cinemaSungCenter + 43
		}
		if next != "" {
			cinemaLyricRow(c.Key("next"), nextCenter, cinemaCueHeight, state.next.shape(next, cueFont, cinemaCueTrack), ink.text.Alpha(.43), nil, nil)
		}
	})
}

// The effect is only installed for a line that can overflow. Its direction is
// evaluated in the same paint as glyph placement, including paint-only frames.
func cinemaLyricRow(c *ui.Context, center, height float32, layout *ui.TextLayout, color ui.Color, sung func(*ui.Painter) float32, draw func(*ui.Painter, ui.Point)) {
	w, h := layout.Size()
	box := ui.Box(c).Absolute().Left(0).Top(center-height/2).Size(cinemaStageW, height)
	fade := new(islandEdgeFade)
	if w > cinemaStageW+.5 {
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
