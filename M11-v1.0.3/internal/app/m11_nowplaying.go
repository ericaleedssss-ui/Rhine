package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"time"
)

type moreState struct {
	npPortrait bool
	rowActs    music.TrackKey
	intro      introState
	introCache map[music.Ref]artistIntro
	social     pageSocial
	switchedAt time.Time
	gridCols   int
	capsule    struct {
		from float32
		at   time.Time
	}
	slideX        float32
	scoreComments *scoreSongComments
	listening     listeningState
	npCalm        npCalmState
	queue         struct {
		open bool
		list ui.ListState
		at   int
	}
	draft    commentDraft
	wiki     wikiState
	marquees map[string]*marqueeState
	npPaneW  float32
	volumeAt time.Time
}

var trackDetails = func(source string, ids []string) ([]music.Track, error) {
	if source == "" {
		source = accountSource
	}
	return sourceDetails(source, ids)
}
var fetchPlaylist = sourcePlaylist

func (a *app) say(what, msg string) {
	if msg == "" {
		a.toast = what
	} else {
		a.toast = what + " · " + msg
	}
}

type scrollEdgeFade struct {
	depth, top, bottom float32
}

func (scrollEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f scrollEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X, Y: inset.Y + from*scale, W: box.W * scale, H: (to - from) * scale}
		dst := ui.Rect{X: box.X, Y: box.Y + from, W: box.W, H: to - from}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	edge := min(f.depth, box.H/4)
	top, bottom := float32(0), box.H
	if f.top > 0 {
		top = edge
	}
	if f.bottom > 0 {
		bottom -= edge
	}
	draw(top, bottom, 1)
	const bands = 24
	for i := range bands {
		from, to := edge*float32(i)/bands, edge*float32(i+1)/bands
		alpha := easeRange((from+to)/2, 0, edge)
		if f.top > 0 {
			draw(from, to, lerp(1, alpha, f.top))
		}
		if f.bottom > 0 {
			draw(box.H-to, box.H-from, lerp(1, alpha, f.bottom))
		}
	}
}

func (a *app) winHeight(c *ui.Context) float32 {
	_, h := c.Size()
	return h
}

func drawer(c *ui.Context, key string, open bool, fn func()) {
	box := ui.Column(c.Key(key)).Shrink(0)
	p := box.AnimateTo("open", b2f(open), ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
	if p < 0.001 {
		return
	}
	var inner ui.Element
	box.Children(func() {
		inner = ui.Column(c).Shrink(0)
		inner.Opacity(min(1, p*1.4)).Children(fn)
	})
	if p < 1 {
		box.ClipY().Height(p * inner.Bounds().H)
	}
}
