package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

const (
	pagePad       = 40
	detailPagePad = pagePad - 12
)

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	w, _ := c.Size()
	inner := w - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// sectionLarge is a section's title where the page turns on it, as the FM
// page does on heart mode and on roaming a style: set larger than the
// sections that only list things.
func (a *app) sectionLarge(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(24).FontWeight(700).LetterSpacing(-0.4).Margin(38, 0, 16, 0)
}

func (a *app) homePage(c *ui.Context) {
	if a.noSource() {
		a.addSourcePage(c)
		return
	}
	width, _ := c.Size()
	_, u, header := homeMeasures(c)
	top, bottom := 88*header, 116*u
	available := width - a.sideBodyInset(width)
	left, right := homeHorizontalPadding(u)
	inner := available - left - right
	cols := homeColumns(width, available, u)
	viewport := ui.Box(c.Key("home-viewport")).Grow(1).Clip()
	viewport.Children(func() {
		scroll := ui.Scroll(c.Key("home")).Fill().Padding(top, right, bottom, left).Children(func() {
			start := ui.Box(c.Key("start-mark")).Height(0).Bounds()
			a.headGone = 0
			if start.W > 0 {
				a.headGone = top - start.Y
			}
			a.underTop = a.headGone > .5
			defer a.endMark(c)
			var banner ui.Element
			custom := a.profile != nil && !a.settings.homeDefault() && a.homeSections.admission.front == nil
			if !custom {
				banner = a.rhineHomeLead(c, inner, u)
			}
			if a.profile != nil {
				admission := &a.homeSections.admission
				gap, alpha := float32(22)*u, float32(1)
				var outgoing float32
				if admission.front != nil {
					ms := float32(c.Now().Sub(admission.at).Seconds() * 1000)
					gap = homeLerp(46*u, gap, ui.EaseOut(homePhase(ms, 260, 640)))
					alpha = ui.EaseOut(homePhase(ms, 240, 480))
					outgoing = 1 - ui.EaseOut(homePhase(ms, 0, 280))
				}
				ui.Box(c.Key("weekly-gap")).Height(gap).Shrink(0)
				ui.Box(c.Key("weekly-seat")).Shrink(0).Children(func() {
					ui.Box(c.Key("week-in")).Opacity(alpha).Disabled(alpha < .75).Children(func() {
						a.rhineWeekly(c.Key("weekly"), inner, u)
					})
					if outgoing > 0 {
						ui.Box(c.Key("week-out")).Absolute().Left(0).Right(0).Top(-gap).Opacity(outgoing).
							PassThrough().Disabled(true).Children(func() {
							a.rhineGuestScore(c.Key("weekly-sample"), inner, u, func() {})
						})
					}
				})
				a.rhineHomeRecent(c, cols, u)
				if custom {
					a.customHomeModules(c, inner, cols, u)
				} else {
					a.rhineHomePlaylists(c, inner, cols, u)
				}
			} else {
				a.rhineGuestScore(c.Key("weekly-sample"), inner, u, func() {
					banner.Focus()
					a.revealGuestLogin(c, viewport.Bounds(), banner.Bounds())
				})
				a.rhineHomePlaylists(c, inner, guestPlaylistColumns(inner, u), u)
			}
		})
		a.waveScrollbar(c, scroll, &a.pageScroll, top, bottom)
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage(c *ui.Context) {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	scroll := ui.Scroll(c.Key("charts")).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.heading(c, "排行榜", "每日更新")
		if loading {
			s := a.pageShimmer(c)
			a.chartCardsSkeleton(c, s)
			a.section(c, "全部榜单")
			a.playlistCardsSkeleton(c, s, a.columns(c, 150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(c, 260)))
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section(c, "全部榜单")
			rest := a.charts[4:]
			ui.Grid(c).Columns(a.columns(c, 150)).GapX(20).GapY(28).Children(func() {
				for i := range rest {
					a.listCard(c.Key(rest[i].ID), music.Ref{Source: publicSource("charts"), ID: rest[i].ID}, &rest[i])
				}
			})
		}
	})
	a.waveScrollbar(c, scroll, &a.pageScroll, top, bottom)
}

// listCard is playlistCard of a playlist at ref.
func (a *app) listCard(c *ui.Context, ref music.Ref, pl *music.Playlist) {
	if a.coverCard(c, pl.Name, a.playlistCover(pl), pl.PlayCount, pl.Updates, func() { a.loadPlaylist(ref, true) }) {
		a.open(route{page: pagePlaylist, ref: ref})
	}
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it. The playlist is one
// the account's source picked.
func (a *app) playlistCard(c *ui.Context, pl *music.Playlist) {
	a.listCard(c, accountRef(pl.ID), pl)
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func()) bool {
	_, clicked := a.coverCardOf(c, name, cover, playCount, sub, play)
	return clicked
}

// coverCardOf is coverCard, with the card itself, for a menu of its own.
func (a *app) coverCardOf(c *ui.Context, name, cover string, playCount float64, sub string, play func()) (ui.Element, bool) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered() || card.FocusVisible()
	var artAt ui.Rect
	played := false
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, cover)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -5, Scale: 1.015}
		}
		a.homeCoverShadow(c, art, hovered, 1)
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			if a.route.page == pageHome {
				a.coverFillOn(c, cover, 400, 14, a.homeCoverPlaceholder())
			} else {
				a.coverFill(c, cover, 400, 14)
			}
			if playCount > 0 {
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(10.5).FontWeight(600)
				})
			}
			a.coverPlayButton(c, hovered, func() { played = true; play() })
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	clicked := !played && card.Clicked()
	if clicked {
		a.flyFrom(c, cover, artAt, 14)
	}
	return card, clicked
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	a.coverFillOn(c, url, px, radius, a.pal.hover)
}

func (a *app) coverFillOn(c *ui.Context, url string, px int, radius float32, placeholder ui.Color) {
	a.coverFillBox(c, nil, url, px, 0, radius, placeholder)
}

func (a *app) coverFillBox(c *ui.Context, key any, url string, px, fallbackPx int, radius float32, placeholder ui.Color) {
	if key != nil {
		c = c.Key(key)
	}
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	bmp := a.coverBitmap(box, key != nil, url, px, fallbackPx)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(placeholder)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayControl reveals the private message play button on keyboard focus.
func (a *app) coverPlayControl(c *ui.Context, shown bool, size float32, label string) ui.Element {
	scale := size / 38
	b := ui.ButtonBase(c).Size(size, size).Radius(999).Center().
		TextColor(ui.RGB(255, 255, 255)).Label(label).FocusRing(false).
		Shadow(0, 4*scale, 12*scale, 0, ui.RGBA(0, 0, 0, 0.3))
	b.Background(a.pal.accent)
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6 * scale}
	if shown || b.Hovered() || b.FocusVisible() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15*scale, 15*scale).Margin(0, 0, 0, 2*scale) })
	return b
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		TextColor(ui.RGB(255, 255, 255)).Label("播放").FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	if a.settings.GlassPanels {
		b.Material(glass.Glass{Tint: a.pal.accent.Alpha(0.72)})
	} else {
		b.Background(a.pal.accent)
	}
	if a.route.page == pageHome {
		a.homePlayFade(c, b, shown || b.FocusVisible())
	} else {
		pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
		if shown || b.Hovered() || b.FocusVisible() {
			pose = ui.Pose{Scale: 1}
			if b.Hovered() {
				pose.Scale = 1.08
			}
		}
		b.AnimatePose(pose, ui.Snappy)
	}
	b.Children(func() { ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2).PassThrough() })
	if b.Clicked() {
		play()
	}
}

// chartCard shows a chart of the account's source with its top three songs
// beside its cover.
func (a *app) chartCard(c *ui.Context, pl *music.Playlist) {
	p := a.pal
	ref := music.Ref{Source: publicSource("charts"), ID: pl.ID}
	cover := a.playlistCover(pl)
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(pl.Name)
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).Size(84, 84).Radius(8).Shadow(0, 3, 10, -2, p.cardShade)
		artAt = art.Bounds()
		a.landBack(c, art, cover)
		art.Children(func() { a.coverFill(c, cover, 200, 8) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, pl.Name).FontSize(14).FontWeight(700).SingleLine()
				ui.Text(c, pl.Updates).FontSize(11).TextColor(p.faint).SingleLine()
			})
			for i, line := range pl.Preview {
				ui.Row(c).Gap(7).Children(func() {
					ui.Textf(c, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.muted)
					ui.RichText(c,
						ui.Span{Text: line.First, Weight: 500},
						ui.Span{Text: "  " + line.Second, Color: p.muted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	if card.Clicked() {
		a.flyFrom(c, cover, artAt, 8)
		a.open(route{page: pagePlaylist, ref: ref})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	ref := a.route.ref
	pl := a.playlists[ref]
	if pl == nil {
		if !a.loadingPl[ref] {
			a.centered(c, a.plErr[ref], func() { a.load(route{page: pagePlaylist, ref: ref}) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.toolRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, ref, pl) })
}

func (a *app) playlistHeader(c *ui.Context, ref music.Ref, pl *music.Playlist) {
	p := a.pal
	head := ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0)
	head.Children(func() {
		a.headCover(c, a.playlistCover(pl))
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			kind := "歌单"
			if pl.Updates != "" {
				kind = "榜单 · " + pl.Updates
			}
			ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Owner != "" {
				meta = append(meta, pl.Owner)
			}
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}
			if !a.savable(ref, pl) && pl.SavedCount > 0 {
				meta = append(meta, savedBy(pl.SavedCount))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			a.introLine(c, "歌单简介", pl.Description, music.Ref{})
			if a.batchActive(ref) {
				hint := "选择歌曲，完成后在下方选择下载、喜欢、下一首播放或加入队列"
				if a.ordering(ref) {
					hint = "拖动歌曲调整顺序，松手即保存"
				} else if pl.Fixed {
					hint = "选择歌曲，完成后在下方选择下载、取消喜欢或加入队列"
				}
				ui.Text(c, hint).FontSize(12.5).TextColor(p.muted).Margin(10, 0, 0, 0)
			} else {
				ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
					i, at, resume := a.resumeAt(ref, pl)
					label := "播放"
					if resume {
						label = "继续播放"
					}
					if pillButton(c.Key("play"), iconPlay, label, p.accent, p.onAccent).Clicked() {
						if resume {
							a.resumeList(pl, i, at)
						} else {
							a.playPlaylist(pl, false)
						}
					}
					if a.collectionAction(c.Key("shuffle"), iconShuffle, "随机播放", false).Clicked() {
						a.playPlaylist(pl, true)
					}
					if a.savable(ref, pl) {
						saved := a.isSaved(ref, pl)
						icon, label := iconPlus, "收藏"
						if saved {
							icon, label = iconCheck, "已收藏"
						}
						if a.collectionAction(c.Key("save"), icon, label, saved, pl.SavedCount).Clicked() {
							a.toggleSaved(ref, *pl)
						}
					}
					switch {
					case !pl.Fixed:
					case a.pl.Radio() == heartRadio:
						if a.collectionAction(c.Key("heart"), iconX, "退出心动模式", true).Clicked() {
							a.exitRadio()
						}
					default:
						label := "心动模式"
						if a.playIntent.Radio() == heartRadio {
							label = "正在开启…"
						}
						if a.collectionAction(c.Key("heart"), iconHeartFill, label, false).Clicked() {
							a.startHeartMode()
						}
					}
					a.playlistCommentsButton(c, ref, pl)
					// One ⋯, with what the listener can do to the playlist and
					// what there is to know of it, rather than two side by side.
					mine := a.editable(ref)
					details := a.savable(ref, pl) || pl.Fixed || mine != nil
					customizable := mine == nil && a.profile != nil && (a.isSaved(ref, pl) || !a.savable(ref, pl))
					if details || customizable {
						label := "歌单详情"
						if mine != nil {
							label = "更多"
						}
						more := a.collectionAction(c.Key("more"), iconMore, label, false)
						if more.Clicked() {
							var groups [][]menuAction
							var head func(*ui.Context, paneInk)
							if customizable {
								groups = append(groups, a.coverActions(a.playlistCoverKey(pl.ID), ""))
							}
							if details {
								groups = append(groups, a.playlistDetailsMenu(ref, pl)...)
								head = a.playlistDetailsHead(ref, pl)
							}
							a.menuBelow(more, false, groups, head)
						}
					}
				})
			}
		})
		a.coverStack(c, pl.Tracks)
	})
}

const (
	trackRowPadding = 12
	trackRowGap     = 14
	trackHeartSize  = 32
	trackTimeWidth  = 44
)

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []music.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	a.trackRowsGrouped(c, tracks, nil, covers, header, footer...)
}

// trackRowsGrouped lists tracks as trackRows does, each of groups, the
// albums of a list sorted by album, under a title of its own.
func (a *app) trackRowsGrouped(c *ui.Context, tracks []music.Track, groups []albumGroup, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	p := a.pal
	// What each row of the list is, after the header: a song, by where it
	// is in tracks, or the title of an album, as -1 - which.
	items := a.listItems[:0]
	a.trackRow = a.trackRow[:0]
	a.groupRow = a.groupRow[:0]
	for g, i := 0, 0; i < len(tracks); i++ {
		if g < len(groups) && groups[g].start == i {
			a.groupRow = append(a.groupRow, len(items)+1)
			items = append(items, -1-g)
			g++
		}
		a.trackRow = append(a.trackRow, len(items)+1)
		items = append(items, i)
	}

	a.listItems = items
	a.shownTracks = tracks
	batch := a.rowsBatchActive()
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	pid := a.openPlaylist()
	w, _ := c.Size()
	wide := a.trackAlbumColumn(w)
	albumHeat := a.route.page == pageAlbum
	var heatScores map[string]float64
	mag := &a.collectionSocial.mag
	reserve, dock, docked := a.collectionDock(c)
	var heatInset, heatWidth, heatVisible float32
	if albumHeat {
		panelWidth := magazineRailWidth(w)
		progress := a.collectionRailProgress(c.Now())
		heatWidth = min(88, max(32, w*.083))
		// Keep the heat bar in window coordinates as the rows give up space.
		// Its right edge passes under the incoming rail first.
		restingInset := float32(pagePad - trackRowPadding + albumBatchInset)
		travel := max(160, restingInset-panelWidth+heatWidth)
		movingInset := restingInset - travel*progress
		heatInset = movingInset - (pagePad - trackRowPadding) - reserve
		panelInset := panelWidth + magazineRailRight(panelWidth, progress)
		heatVisible = min(heatWidth, movingInset-panelInset)
	}
	waveElapsed := c.Now().Sub(mag.waveAt)
	wave := a.motion == motionFull && !mag.waveAt.IsZero() && waveElapsed < time.Second && mag.route == a.route && docked
	waveFirst, _ := a.trackList.Visible()
	if wave {
		c.AnimationFrame()
	}
	top, bottom := a.insets(c)
	listBottom := bottom
	if batch {
		listBottom += 64
	}
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(items) + 1 + len(footer)
	grid := a.albumGridShown() && len(groups) > 1
	a.listOpened(c, items, grid)
	cols, lines := 1, 0
	if grid {
		cols = a.columns(c, 156)
		a.more.gridCols = cols
		lines = (len(groups) + cols - 1) / cols
		rows = 1 + lines + len(footer)
	}
	rowAt := func(i int) {
		if i == 0 {
			head := ui.Column(c.Key(listView{album: a.plView.album}))
			a.albumHeadIn(c, head)
			head.Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(items) {
			footer[i-len(items)-1](c)
			return
		}
		i = items[i-1]
		if i < 0 {
			a.albumTitle(c, groups[-1-i], i == -1)
			return
		}
		tr := &tracks[i]
		id := tr.Key()
		playing := cur != nil && cur.Ref() == tr.Ref()
		selected := batch && a.batch.selected[id]
		heartSlot := !heartless(tr) && !batch
		row := ui.ButtonBase(c.Key(id)).Height(54).PaddingX(trackRowPadding).Gap(trackRowGap).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
		if reserve > 0 {
			row.Margin(0, reserve, 0, 0)
		}
		if !batch {
			a.songContext(row, tr, pid)
		}
		hovered := row.Hovered()
		bg := ui.Transparent
		switch {
		case selected:
			bg = p.accent.Alpha(0.14)
		case playing:
			bg = p.accent.Alpha(0.09)
		case hovered:
			bg = p.hover
			if tint, ok := a.rowTint(tr.Album.ImageURL); ok {
				bg = tint.Alpha(0.16)
			}
		}
		row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
		if playing && !batch {
			a.rowGlow(row)
		}
		shown := a.rowIn(c, i)
		if shown < 1 {
			row.Translate(0, 10*(1-shown))
		}
		if tr.Unavailable {
			shown *= 0.42
		}
		if shown < 1 {
			row.Opacity(shown)
		}
		pose := func(e ui.Element, col int, weight float32) {
			if wave {
				x := collectionRowWave(waveElapsed, min(8, max(0, i+1-waveFirst)), col, mag.visible)
				if x != 0 {
					e.Translate(x*weight, 0)
					if col == 3 {
						e.Rotate(x * 8)
					}
				}
			}
		}
		row.Children(func() {
			index := ui.Box(c).Width(26).Center()
			pose(index, 4, 5)
			index.Children(func() {
				if batch {
					if a.ordering(pid) {
						songGrip(c, p, selected)
						return
					}
					a.batchCheck(c, selected)
					return
				}
				switch {
				case playing:
					a.nowPlayingBars(c)
				case hovered && !tr.Unavailable:
					ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
				default:
					ui.Textf(c, "%d", i+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
				}
			})
			if covers {
				grown := float32(1)
				if hovered {
					grown = 1.08
				}
				pose(a.coverBox(c, a.trackCoverIdentity(tr), a.trackCover(tr), 96, 38, 8).AnimatePose(ui.Pose{Scale: grown}, ui.Snappy), 3, 8)
			}
			title := ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3)
			tail := float32(trackRowPadding + trackTimeWidth)
			if heartSlot {
				tail += trackHeartSize + trackRowGap
			}
			if albumHeat && heatVisible > 0 {
				title.Margin(0, max(0, heatInset-tail), 0, 0)
			}
			pose(title, 2, 12)
			showActs := !batch && rowActsFit(w-reserve)
			title.Children(func() {
				name := p.text
				if playing {
					name = p.accent
				}
				spans := []ui.Span{{Text: tr.Name, Weight: 600, Color: name}}
				if len(tr.Aliases) > 0 {
					spans = append(spans, ui.Span{Text: "（" + tr.Aliases[0] + "）", Color: p.faint})
				}
				ui.Row(c.Key("title-line")).AlignItems(ui.Center).Children(func() {
					text := ui.RichText(c, spans...).Grow(1).MinWidth(0).FontSize(14).SingleLine()
					if showActs {
						text.Margin(0, rowActsW+10, 0, 0)
					}
				})
				credits := ui.Row(c).Gap(6).AlignItems(ui.Center)
				if showActs {
					credits.Margin(0, rowActsW+10, 0, 0)
				}
				credits.Children(func() {
					if tr.Explicit {
						explicitBadge(c, p.muted, p.bg, 13)
					}
					if a.route.page == pageSearch && a.isSearchOriginal(tr) {
						originalBadge(c, p.muted)
					}
					if tr.Unavailable {
						ui.Text(c, "VIP").FontSize(9).FontWeight(800).TextColor(p.accent).Padding(0, 4).Radius(3).Border(1, p.accent.Alpha(0.6))
					}
					compact := clamp01((dock - .55) / .45)
					if !wide || pid.IsZero() {
						compact = 0
					}
					if compact < 1 {
						var artists ui.Element
						if batch {
							artists = ui.Text(c, tr.ArtistNames()).TextColor(p.muted)
						} else {
							artists = a.artistLinks(c, tr, p.muted, p.text)
						}
						artists.FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
						if compact > 0 {
							artists.Opacity(1 - compact)
						}
					}
					if compact > 0 {
						label := tr.ArtistNames()
						if tr.Album.Name != "" {
							if label != "" {
								label += " · "
							}
							label += tr.Album.Name
						}
						e := ui.Text(c.Key("compact-credits"), label).FontSize(12.5).TextColor(p.muted).SingleLine().MinWidth(0)
						if compact < 1 {
							e.Absolute().Left(0).Right(0).Top(0).Opacity(compact)
						}
					}
					if tr.Reason != "" {
						ui.Text(c, tr.Reason).FontSize(10.5).FontWeight(600).TextColor(p.accent).Padding(1, 6).Radius(999).Background(p.accent.Alpha(0.1)).SingleLine()
					}
				})
				// Anchor the actions to the entire two-line title column so
				// they share the vertical center of the track row.
				if showActs && (hovered || a.rowActsHeld(tr)) {
					a.rowActs(c, row, tr, pid, true)
				}
			})
			if wide && dock < 1 {
				// As quiet as the artists under the title, a column of the
				// list rather than a word floating in it; brighter as the row
				// is looked at.
				shade := p.muted.Alpha(0.85)
				if hovered {
					shade = p.text.Alpha(0.85)
				}
				album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(shade).SingleLine()
				if dock > 0 {
					album.Grow(2*(1-dock)).Opacity(1-dock).Translate((120+reserve*.62)*dock, 0).Clip()
				}
				album.Children(func() {
					if batch || tr.Album.ID == "" {
						ui.Text(c, tr.Album.Name)
					} else {
						a.link(c.Key("album"), tr.Album.Name, shade, p.text, route{page: pageAlbum, ref: music.Ref{Source: tr.Source, ID: tr.Album.ID}})
					}
				})
			}
			if albumHeat && heatVisible > 0 {
				heat, known := heatScores[tr.ID]
				// Dip just enough to pass the heart and duration as they slide left.
				cross := min(clamp01((tail-heatInset+heatVisible+14)/24), clamp01((heatInset-trackRowPadding+14)/24))
				a.albumHeatBar(c.Key("album-heat"), heat, known, heatWidth, heatVisible).
					Absolute().Right(heatInset - heatVisible).Top(16 + 14*cross)
			}
			// A liked song's heart shows; the others' as the pointer is on them.
			if heartSlot {
				heart := ui.Box(c).Size(trackHeartSize, trackHeartSize).Center()
				pose(heart, 1, 18)
				heart.Children(func() {
					if a.isLiked(tr) || hovered {
						a.likeButton(c.Key("like"), tr, 15, p.muted)
					}
				})
			}
			pose(ui.Text(c, clock(tr.Length())).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint).Width(trackTimeWidth).TextAlign(ui.End), 0, 22)
		})
		if row.Clicked() {
			a.greyIntent++
			switch {
			case batch:
				a.clickBatch(tracks, i, row.ClickModifiers())
			case !tr.Unavailable && a.route.page == pageSearch:
				// A song searched for joins what plays, after the one
				// playing, rather than the results replacing the queue.
				a.pl.PlayNow(*tr)
			case !tr.Unavailable:
				a.playPicked(tracks, i)
			default:
				search := a.route.page == pageSearch
				a.playGrey(tracks, i, func(now music.Track) {
					if search {
						a.pl.PlayNow(now)
					} else {
						tracks[i] = now
						a.playPicked(tracks, i)
					}
				})
			}
		}
	}
	// In order mode only, MyGo owns the drag gesture, drop indicator and edge scrolling.
	a.trackList.Reorder, a.trackList.Fixed = nil, nil
	if own := a.orderable(tracks); own != nil && a.ordering(listRef(own)) && !grid && len(groups) == 0 {
		ownRef := listRef(own)
		a.trackList.Fixed = func(row int) bool { return row == 0 || row > len(tracks) }
		a.trackList.Reorder = func(indices []int, to int) { a.dropPlaylistRows(ownRef, tracks, indices, to) }
	}
	list := ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			rowAt(0)
			return
		}
		view := ui.Column(c.Key(listView{grid, a.plView.album}))
		a.slideIn(c, view, grid)
		view.Children(func() {
			if !grid {
				rowAt(i)
				return
			}
			if i == rows-1 {
				defer a.endMark(c)
			}
			if i > lines {
				footer[i-lines-1](c)
				return
			}
			a.albumGridLine(c, i-1, cols, groups, tracks)
		})
	}).Grow(1).Padding(top+pageGap, detailPagePad, listBottom+32, detailPagePad)
	a.waveScrollbar(c, list, &a.listScroll, top, listBottom)
	a.listBox = list.LayoutBounds()
	a.listFloats(c, listBottom, grid)
}

// listView keys the rows of a list apart as songs or as a grid of albums,
// and as the songs of an album opened.
type listView struct {
	grid  bool
	album string // the album opened (ui_album_open.go), or ""
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
