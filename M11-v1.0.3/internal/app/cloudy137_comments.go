package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func (a *app) commentInk() ui.Color {
	if a.npDrawer > 0 && a.more.scoreComments == nil {
		return a.inkOn(false).text
	}
	return white
}

func npDrawerWidth(w float32) float32 {
	return max(0, min(404, max(300, w*.36), w-30))
}

func (a *app) nowPlayingComments(c *ui.Context, tr *netease.Track, w float32) {
	open := a.npCommentsOut() && commentable(tr) && a.more.scoreComments == nil
	k := a.npDrawer
	if k == 0 || !commentable(tr) {
		return
	}
	width := npDrawerWidth(w)
	ink := a.inkOn(false)
	panel := ui.Column(c.Key("np-comments")).Absolute().Top(topBar(c) + 10).Bottom(16).
		Right(14 - width*(1-k)).Width(width).Padding(16).Gap(8).TextColor(ink.text).Clip()
	a.pane(panel, 20, false)
	if !open {
		panel.PassThrough()
	}
	panel.Children(func() {
		n, label := a.commentCount(), a.commentsTab()
		ui.Row(c).Label(label).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "评论").FontSize(18).FontWeight(700)
			badge := ""
			if n > 0 {
				badge = " " + count(n)
			}
			rollCount(c, &a.tabCount, n, badge, ink.muted)
			ui.Spacer(c)
			if iconButton(c.Key("close"), iconX, 16, ink.muted, "关闭评论").Clicked() {
				a.npComments = false
			}
		})
		a.commentsPane(c, tr)
	})
}
