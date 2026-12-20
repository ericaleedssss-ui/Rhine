package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// The order mode of the listener's own playlist, from its three dots: its
// rows are there to be dragged, a press on one chooses it rather than plays
// it, and those chosen are dragged together. Each move is kept as it is made;
// 完成 or Escape only leaves.

// startOrder enters the order mode of playlist ref, its songs in view.
func (a *app) startOrder(ref music.Ref) {
	a.batch = batchSelection{on: true, order: true, playlist: ref, selected: map[music.TrackKey]bool{}}
	// In the playlist's own order, all of it.
	v := &a.plView
	v.sort, v.query, v.album = 0, "", ""
	a.redraw()
}

// ordering reports whether the order of playlist ref is being changed.
func (a *app) ordering(ref music.Ref) bool { return a.batch.order && a.batchActive(ref) }

// songGrip is what a row is dragged by, as it shows: two columns of dots.
func songGrip(c *ui.Context, p palette, held bool) {
	ink := p.faint
	if held {
		ink = p.muted
	}
	grip := ui.Box(c.Key("grip")).Size(16, 20).Shrink(0)
	ink = grip.AnimateColor("ink", ink, motionFade)
	grip.Draw(func(pt *ui.Painter, b ui.Rect) {
		for x := range 2 {
			for y := range 3 {
				pt.Fill(ui.Rect{X: b.X + 4 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink, 1.25)
			}
		}
	})
}

// orderBar is the row over the player bar in the order mode: what to do, or
// how many are chosen, and 完成.
func (a *app) orderBar(c *ui.Context, pl *music.Playlist, foreground float32) {
	pal := a.pal
	n := a.batchCount(pl)
	bar := a.floatBar(c.Key("order-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconHeaderGrip).Size(16, 16).Shrink(0).TextColor(pal.accent)
		words := "拖动歌曲调整顺序，松手即保存"
		if n > 0 {
			words = "拖动其中一首，选中的会一起移动"
		}
		if n > 0 {
			ui.Textf(c, "已选 %d 首", n).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(0)
		}
		ui.Text(c, words).FontSize(12.5).TextColor(pal.muted).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if n > 0 && pillButton(c.Key("order-none"), nil, "取消选择", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.batch.selected = map[music.TrackKey]bool{}
		}
		if pillButton(c.Key("order-done"), iconCheck, "完成", pal.accent, pal.onAccent).Clicked() {
			a.cancelBatch()
		}
	})
}
