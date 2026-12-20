package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// A weekly quote names a song to browse, independently of the player queue.
type scoreSongComments struct {
	song     music.Track
	comments commentState
	draft    commentDraft
}

func (a *app) openScoreSongComments(top scoreRank) {
	tr := top.Track
	if tr.ID == "" {
		return
	}
	if tr.Source == "" {
		tr.Source = accountSource
	}
	a.closeCollectionSocial()
	a.npPane, a.nowPlaying = paneComments, true
	current := a.pl.Current()
	if current != nil && !current.IsEpisode() && current.Ref() == tr.Ref() && current.Duration > 0 && current.Album.ImageURL != "" {
		a.more.scoreComments = nil
		return
	}
	browse := &scoreSongComments{song: tr}
	a.more.scoreComments = browse
	if tr.Duration > 0 && tr.Album.ImageURL != "" && len(tr.Artists) > 0 {
		return
	}
	go func() {
		tracks, err := sourceDetails(tr.Source, []string{tr.ID})
		if err == nil && len(tracks) > 0 && tracks[0].ID == tr.ID {
			a.post(func() {
				if a.more.scoreComments == browse {
					browse.song = tracks[0]
				}
			})
		}
	}()
}

func (a *app) scoreSongCommentsView(c *ui.Context, browse *scoreSongComments) {
	tr := &browse.song
	cs := a.commentsFor(tr)
	w, h := c.Size()
	pad := npSideX(w)
	side := max(160, min(npSideMax(w), h*.47))
	root := ui.Box(c).Fill().Background(ui.Hex("#0b0b0d")).TextColor(white)
	root.Children(func() {
		art := a.art.get(music.SizedImage(tr.Album.ImageURL, 600), true)
		tint := ui.RGB(120, 120, 130)
		if art != nil && !art.failed {
			tint = art.tint
		}
		a.nowPlayingBackdrop(c, art, tint, 1)
		body := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		if a.npK < 1 {
			body.Opacity(easeRange(a.npK, npTextStart, .95))
		}
		body.Children(func() {
			strip := ui.Row(c).Height(topBar(c)).Justify(ui.Center).AlignItems(ui.Center)
			if !a.npFull {
				strip.DragWindow()
			}
			strip.Children(func() {
				if iconButton(c.Key("close"), iconDown, 22, white.Alpha(.7), "关闭").Clicked() {
					a.nowPlaying = false
				}
			})
			a.npTopButtons(c, true, false)
			ui.Row(c).Grow(1).Padding(12, pad, npRowFoot, pad).Gap(npGapX(w)).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Width(side).Justify(ui.Center).Gap(12).Children(func() {
					a.cover(c, tr.Album.ImageURL, 600, side, 14).Label("专辑封面")
					ui.Text(c, tr.Name).FontSize(22).FontWeight(700).MaxLines(2)
					a.artistLinks(c, tr, white.Alpha(.6), white.Alpha(.85), true).FontSize(15).SingleLine()
					if !tr.Unavailable && pillButton(c.Key("play-song"), iconPlay, "播放这首歌", white.Alpha(.14), white).AlignSelf(ui.Start).Clicked() {
						if a.pl.Current() == nil || a.pl.Current().Ref() != tr.Ref() || a.pl.Current().IsEpisode() {
							a.pl.PlayQueue([]music.Track{*tr}, 0)
						} else if !a.pl.Playing() {
							a.pl.TogglePlay()
						}
						a.more.scoreComments = nil
					}
				})
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					label := "评论"
					if cs.total > 0 {
						label += " " + count(cs.total)
					}
					ui.Text(c, label).FontSize(14).FontWeight(600).Padding(8, 14).Margin(0, 0, 10, 12).
						AlignSelf(ui.Start).Radius(999).Background(white.Alpha(.14))
					a.commentsPane(c, tr)
				})
			})
		})
	})
}
