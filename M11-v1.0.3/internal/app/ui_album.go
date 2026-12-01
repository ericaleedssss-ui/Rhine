package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// albumDetail loads an album from NetEase; tests replace it.
var albumDetail = netease.AlbumDetail
var readAlbumCounts = netease.AlbumCounts

// albumData is what the app has of an album.
type albumData struct {
	album   *netease.AlbumProfile
	loading bool
	err     string
	// An in-flight count refresh applies the delta of local saves made since it started.
	counts      netease.Counts
	counting    bool
	countsDelta int
}

func (a *app) loadAlbum(id int64) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := albumDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
			a.loadAlbumCounts(id, d)
		})
	}()
}

func (a *app) loadAlbumCounts(id int64, d *albumData) {
	if d.counting {
		return
	}
	d.counting = true
	delta := d.countsDelta
	go func() {
		got, err := readAlbumCounts(id)
		a.post(func() {
			d.counting = false
			if a.albums[id] != d || err != nil {
				return
			}
			got.Saved = max(0, got.Saved+d.countsDelta-delta)
			d.counts = got
		})
	}()
}

func (d *albumData) savedCounted(saved bool) {
	if saved {
		d.countsDelta++
		d.counts.Saved++
	} else {
		d.countsDelta--
		d.counts.Saved = max(0, d.counts.Saved-1)
	}
}

func (a *app) albumPage(c *ui.Context) {
	id := a.route.id
	d := a.albums[id]
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadAlbum(id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.toolRows(c, d.album.Songs, false, func(c *ui.Context) { a.albumHeader(c, d.album) })
}

func (a *app) albumHeader(c *ui.Context, al *netease.AlbumProfile) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		a.headCover(c, al.PicURL)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "专辑").FontSize(12).FontWeight(600).TextColor(p.accent)
				if al.Explicit() {
					explicitBadge(c, p.muted, p.bg, 13)
				}
			})
			ui.Text(c, al.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(c).FontSize(13).TextColor(p.muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					a.link(c.Key(i), ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(c, meta)
			})
			a.introLine(c, "专辑简介", al.Description)
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(al.Songs, firstPlayable(al.Songs))
				}
				saved := a.albumSaved(al.ID)
				label, icon := "收藏", iconHeart
				if saved {
					label, icon = "已收藏", iconHeartFill
				}
				if d := a.albums[al.ID]; d != nil && d.counts.Saved > 0 {
					label += " " + count(d.counts.Saved)
				}
				if a.collectionPill(c.Key("save"), icon, label, saved).Clicked() {
					a.toggleAlbum(*al)
				}
				if pillButton(c.Key("download"), iconDownload, "下载", p.hover.Over(p.bg), p.text).Clicked() {
					a.downloadAlbum(al)
				}
				var counts netease.Counts
				if d := a.albums[al.ID]; d != nil {
					counts = d.counts
				}
				a.collectionCommentButton(c, "专辑评论", counts.Comments, netease.AlbumThread(al.ID), al.Name, 0)
				a.collectionShareButton(c, al.Album.URL(), counts.Shares)
			})
		})
	})
}

// downloadAlbum supplies the album metadata that the song listing can omit.
func (a *app) downloadAlbum(al *netease.AlbumProfile) {
	tracks := make([]netease.Track, len(al.Songs))
	copy(tracks, al.Songs)
	for i := range tracks {
		album := &tracks[i].Album
		if album.ID == 0 {
			album.ID = al.ID
		}
		if album.Name == "" {
			album.Name = al.Name
		}
		if album.PicURL == "" {
			album.PicURL = al.PicURL
		}
	}
	a.confirmBatchDownload(tracks, false)
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, albums []netease.AlbumProfile) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.albumCard(c.Key(albums[i].ID), &albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out. It returns the card, for a menu of its own.
func (a *app) albumCard(c *ui.Context, al *netease.AlbumProfile) ui.Element {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(al.Name)
	hovered := card.Hovered()
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, al.PicURL)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() { a.coverFill(c, al.PicURL, 400, 14) })
		ui.Row(c).Gap(4).AlignItems(ui.Start).Children(func() {
			if al.Album.Explicit() {
				explicitBadge(c, p.muted, p.bg, 12)
			}
			ui.Text(c, al.Name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35).Shrink(1).MinWidth(0)
		})
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
	})
	if card.Clicked() {
		a.flyFrom(c, al.PicURL, artAt, 14)
		a.open(route{page: pageAlbum, id: al.ID})
	}
	return card
}

// albumHeatBar uses the song's server score, including a known zero.
func (a *app) albumHeatBar(c *ui.Context, heat float64, known bool, width, visible float32) ui.Element {
	label := "接口未提供热度"
	fraction := float32(0)
	if known {
		fraction = float32(heat / 100)
		label = fmt.Sprintf("热度 %g / 100", heat)
	}
	track := ui.Box(c).Width(visible).Height(22).Label(label).Tooltip(label)
	ink, accent := a.pal.hairline, a.pal.accent
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		r.Y += (r.H - 4) / 2
		r.H = 4
		p.Fill(r, ink, 2)
		if fraction > 0 {
			r.W = min(r.W, width*fraction)
			p.Fill(r, accent, 2)
		}
	})
	return track
}
