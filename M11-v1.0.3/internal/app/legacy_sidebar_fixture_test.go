package app

import (
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Retained only for existing sidebar/collection fixtures. Production uses
// sidebar in ui_collection_sidebar.go; test new UI behavior against that.
func (a *app) legacySidebarFixture(c *ui.Context) {
	a.pal = paletteFor(c.Theme())
	width, _ := c.Size()
	ui.Row(c).Fill().Children(func() {
		ui.Column(c).Width(a.sideWidth(width)).Children(func() {
			a.legacySidebar(c)
			a.sidebarResizer(c, width)
		})
		ui.Box(c).Grow(1).Children(func() { a.content(c) })
	})
	a.playlistNameDialog(c)
}

func (a *app) legacySidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		a.searchField(c, ui.Transparent, false)

		nav := ui.Box(c.Key("nav-box")).Grow(1).MinHeight(0).Margin(0, -6)
		nav.Children(func() {
			ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Fill().Padding(0, 6).Gap(4).Children(func() {
				a.legacySideList(c)
			})
			a.scrollFades(c, &a.navScroll)
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		// Not with the bar of glass, which says as much, and more, beside it.
		if tr := a.pl.Current(); tr != nil && !a.settings.LiquidGlass {
			a.sidebarNowPlaying(c, tr)
		}
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	d := a.side()
	b := ui.ButtonBase(c.Key(label)).Height(d.row).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	if b.Hovered() && !selected {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		if selected {
			a.navPill(c)
		}
		ui.Icon(c, icon).Size(d.icon, d.icon).TextColor(color)
		ui.Text(c, label).FontSize(d.navText).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

func (a *app) sidebarNowPlaying(c *ui.Context, tr *music.Track) {
	p := a.pal
	card := ui.ButtonBase(c.Key("np-card")).Gap(10).Padding(8).Radius(14).AlignItems(ui.Center).FocusRing(false).Label("正在播放")
	bg := p.hover
	if card.Hovered() {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	card.Children(func() {
		a.cover(c, tr.Album.ImageURL, 96, 40, 8).Shadow(0, 2, 6, 0, p.cardShade)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(12.5).FontWeight(600).SingleLine()
			a.artistLinks(c, tr, p.muted, p.text).FontSize(11.5).SingleLine()
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
	}
}

// legacySideList lists the sidebar's entries and groups as the settings have
// them; the search results, while there are some, after the entries before
// the first group.
func (a *app) legacySideList(c *ui.Context) {
	showOtherEntries := sync.OnceFunc(func() {
		if a.searched.query != "" {
			a.navItem(c, iconSearch, "搜索结果", a.searched)
		}
		a.messageNav(c)
	})
	for _, id := range a.settings.sideOrder() {
		if !a.settings.sideOn(id) {
			continue
		}
		it, _ := sideItemOf(id)
		if it.group {
			showOtherEntries()
		}
		switch id {
		case "charts":
			a.navItem(c, it.icon, it.label, route{page: pageCharts})
		case "downloads":
			a.navItem(c, it.icon, it.label, route{page: pageDownloads})
		case "local":
			a.navItem(c, it.icon, it.label, route{page: pageLocalLibrary})
		case "recent":
			a.navItem(c, it.icon, it.label, route{page: pageRecent})
		case "cloud":
			a.navItem(c, it.icon, it.label, route{page: pageCloud})
		case "mine":
			a.myPlaylists(c, it.label, a.mine, true, &a.mineCollapsed)
		case "saved":
			a.myPlaylists(c, it.label, a.saved, false, &a.savedCollapsed)
		case "albums":
			a.myAlbumsSection(c)
		}
	}
	showOtherEntries()
}

// sideSort is a row of the sidebar's list being dragged to a new place.

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow(c *ui.Context) {
	p := a.pal
	b := ui.ButtonBase(c.Key("account")).Height(40).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || a.accountOpen && a.profile != nil {
		b.Background(p.hover)
	}
	if a.profile == nil {
		a.accountOpen = false
		b.Label("登录").Children(func() {
			ui.Box(c).Size(26, 26).Radius(13).Background(p.press).Center().Children(func() {
				ui.Icon(c, iconUser).Size(14, 14).TextColor(p.muted)
			})
			ui.Text(c, "登录网易云音乐").FontSize(13).FontWeight(500).TextColor(p.muted)
		})
		if b.Clicked() {
			a.openLogin()
		}
		return
	}
	prof := a.profile
	b.Label(prof.Name).Expanded(a.accountOpen).Children(func() {
		a.avatar(c, prof.ImageURL, 26, p.press)
		ui.Text(c, prof.Name).FontSize(13).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Icon(c, iconUpDown).Size(13, 13).TextColor(p.faint)
	})
	if b.Clicked() {
		a.accountOpen = !a.accountOpen
	}
	a.accountMenu(c, b)
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the listener's own page and the settings, then
// signing out.
func (a *app) accountMenu(c *ui.Context, row ui.Element) {
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("account-menu"), row, &a.accountOpen, func(panel ui.Element) {
		a.pane(panel, 20, false)
		panel.AttachTo(row, ui.AnchorTopStart, ui.AnchorBottomStart).Margin(0, 0, 6, 0).Padding(6).Gap(1).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96, Y: 4}, Exit: &ui.Motion{Scale: 0.98}})
		if w := row.Bounds().W; w > 0 {
			panel.Width(w)
		}
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		if a.menuItem(c, iconUser, "我的主页", "").AutoFocus().Clicked() {
			a.accountOpen = false
			a.open(route{page: pageUser, ref: accountRef(a.profile.ID)})
		}
		if a.menuItem(c, iconSettings, "设置…", shortcut).Clicked() {
			a.accountOpen = false
			a.openSettings()
		}
		ui.Box(c).Height(0.5).Margin(4, 8).Background(pop.edge)
		if a.menuItem(c, iconSignOut, "退出登录", "").Clicked() {
			a.accountOpen = false
			a.signOut()
		}
	})
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(c *ui.Context, title string, lists []music.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	ui.Row(c.Key(title)).AlignItems(ui.Center).Margin(18, 0, 6, 0).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(28).PaddingX(10).Gap(6).Radius(8).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label(title)
		if b.Clicked() {
			*collapsed = !*collapsed
		}
		b.Expanded(!*collapsed)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Text(c, title).FontSize(a.side().title).FontWeight(600).TextColor(p.faint).Grow(1)
			turn := float32(0)
			if *collapsed {
				turn = -90
			}
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.faint).Rotate(b.AnimateTo("turn", turn, motionFast))
		})
		if mine && iconButton(c.Key("new"), iconPlus, 13, p.faint, "新建歌单").Size(26, 26).Radius(8).Clicked() {
			a.newPlaylist(nil)
		}
	})
	if !*collapsed {
		rows := ui.Column(c.Key(title + "-rows")).Gap(4)
		if a.motion > motionOff {
			rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
		}
		rows.Children(func() {
			group := 1
			if mine {
				group = 0
			}
			shown := a.legacySideShown(c, len(lists), group)
			a.playlistRows(c, lists[:shown], mine)
			if shown < len(lists) {
				kind := mineSaved
				if mine {
					kind = mineMade
				}
				a.sideMore(c, len(lists), kind)
			}
		})
	}
}

// playlistRows lists playlists in the sidebar.
func (a *app) playlistRows(c *ui.Context, lists []music.Playlist, mine bool) {
	p := a.pal
	for i := range lists {
		pl := &lists[i]
		ref := listRef(pl)
		selected := a.route.page == pagePlaylist && a.route.ref == ref && !a.nowPlaying
		d := a.side()
		b := ui.ButtonBase(c.Key(pl.ID)).Height(d.row).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name)
		if b.Hovered() && !selected {
			b.Background(p.hover)
		}
		b.Children(func() {
			if selected {
				a.navPill(c)
			}
			a.cover(c, a.playlistCover(pl), 96, d.cover, d.coverRadius)
			ui.Text(c, pl.Name).FontSize(d.text).SingleLine().Shrink(1).MinWidth(0)
		})
		switch {
		case mine && !pl.Fixed:
			a.contextMenu(b, false, func() [][]menuAction { return a.playlistMenu(pl) }, nil)
		case !mine:
			a.contextMenu(b, false, func() [][]menuAction {
				return [][]menuAction{{{label: "取消收藏", do: func() { a.toggleSaved(ref, *pl) }}}}
			}, nil)
		}
		if b.Clicked() {
			a.open(route{page: pagePlaylist, ref: ref})
		}
	}
}

// myAlbumsSection lists the albums the listener saved, a row each as their
// playlists, with a menu of how to order them.
func (a *app) myAlbumsSection(c *ui.Context) {
	if a.profile == nil {
		return
	}
	if len(a.myAlbums) == 0 && !a.myAlbumsBusy {
		return
	}
	p := a.pal
	const title = "我的专辑"
	ui.Row(c.Key(title)).AlignItems(ui.Center).Margin(18, 0, 6, 0).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(28).PaddingX(10).Gap(6).Radius(8).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label(title)
		if b.Clicked() {
			a.albumsCollapsed = !a.albumsCollapsed
		}
		b.Expanded(!a.albumsCollapsed)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Text(c, title).FontSize(a.side().title).FontWeight(600).TextColor(p.faint).Grow(1)
			turn := float32(0)
			if a.albumsCollapsed {
				turn = -90
			}
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.faint).Rotate(b.AnimateTo("turn", turn, motionFast))
		})
		more := iconButton(c.Key("album-sort"), iconMore, 13, p.faint, "专辑排序").Size(26, 26).Radius(8)
		if more.Clicked() {
			a.menuBelow(more, false, a.albumSortMenu(), nil)
		}
	})
	if a.albumsCollapsed {
		return
	}
	rows := ui.Column(c.Key(title + "-rows")).Gap(4)
	if a.motion > motionOff {
		rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
	}
	rows.Children(func() {
		albums := a.sortedAlbums()
		shown := a.legacySideShown(c, len(albums), 2)
		a.albumRows(c, albums[:shown])
		if shown < len(albums) {
			a.sideMore(c, len(albums), mineAlbums)
		}
	})
}

// albumRows lists saved albums in the sidebar.
func (a *app) albumRows(c *ui.Context, albums []music.Album) {
	p := a.pal
	if len(albums) == 0 {
		label := "还没有收藏专辑"
		if a.myAlbumsErr != "" {
			label = a.myAlbumsErr
		}
		ui.Text(c, label).FontSize(12).TextColor(p.faint).Padding(6, 10, 6, 10)
		return
	}
	for i := range albums {
		al := &albums[i]
		ref := accountRef(al.ID)
		selected := a.route.page == pageAlbum && a.route.ref == ref && !a.nowPlaying
		d := a.side()
		b := ui.ButtonBase(c.Key(al.ID)).Height(d.row).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(al.Name)
		if b.Hovered() && !selected {
			b.Background(p.hover)
		}
		b.Children(func() {
			if selected {
				a.navPill(c)
			}
			a.cover(c, al.ImageURL, 96, d.cover, d.coverRadius)
			ui.Text(c, al.Name).FontSize(d.text).SingleLine().Shrink(1).MinWidth(0)
		})
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{
				{label: "取消收藏", do: func() { a.toggleAlbum(*al) }},
			}}
		}, nil)
		if b.Clicked() {
			a.open(route{page: pageAlbum, ref: ref})
		}
	}
}

func (a *app) legacySideShown(c *ui.Context, n, group int) int {
	if a.settings.SidebarAll {
		return n
	}
	_, height := c.Size()
	top, _ := a.insets(c)
	_, rowsTop := sideHeaderLayout(top)
	return min(n, a.sideShown(height, rowsTop).counts[group])
}

// sideMore is the sidebar's row under a group it lists only the first few
// of, to the listener's page with them all.
func (a *app) sideMore(c *ui.Context, n int, kind string) {
	p := a.pal
	label := fmt.Sprintf("查看全部 %d 个", n)
	if kind == mineAlbums {
		label = fmt.Sprintf("查看全部 %d 张", n)
	}
	b := ui.ButtonBase(c.Key("more")).Height(30).PaddingX(10).Gap(6).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	color := p.faint
	if b.Hovered() {
		b.Background(p.hover)
		color = p.muted
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(color).Grow(1)
		ui.Icon(c, iconForward).Size(11, 11).TextColor(color)
	})
	if b.Clicked() {
		a.openMine(kind)
	}
}

// navPillMatch is the pill behind the page chosen in the sidebar.
type navPillMatch struct{}

// navPill is that pill, which slides from the page chosen before.
func (a *app) navPill(c *ui.Context) {
	alpha := float32(0.12)
	if a.pal.dark {
		alpha = 0.16
	}
	pill := ui.Box(c.Key("nav-pill")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).PassThrough().Background(a.pal.accent.Alpha(alpha))
	if a.motion == motionFull {
		pill.Transition(ui.ElementTransition{Animation: &motionPane, Match: navPillMatch{}})
	}
}

// scrollFades fades a list under its edges, where there is more of it.
func (a *app) scrollFades(c *ui.Context, s *ui.ScrollState) {
	var color ui.Color
	fade := func(key string, shown bool, from ui.Color, to ui.Color, top bool) {
		if !shown {
			return
		}
		e := ui.Box(c.Key(key)).Absolute().Left(0).Right(0).Height(26).PassThrough()
		if top {
			e.Top(0)
		} else {
			e.Bottom(0)
		}
		e.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, From: from, To: to}, 0)
		})
	}
	fade("nav-top", s.Y > 1, color, color.Alpha(0), true)
	fade("nav-foot", s.Y < s.MaxY-1, color.Alpha(0), color, false)
}

func (a *app) messageNav(c *ui.Context) {
	p, d := a.pal, a.side()
	b := ui.ButtonBase(c.Key("message-nav")).Height(d.row).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).
		Justify(ui.Start).FocusRing(false).Label("站内通知")
	if b.Hovered() || a.messages.open {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconComment).Size(d.icon, d.icon).TextColor(p.text)
		ui.Text(c, "站内通知").FontSize(d.navText).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.collectionSocial.open = false
		a.openMessages()
	}
}
