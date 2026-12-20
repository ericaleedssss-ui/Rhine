package app

import (
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// sidebarWidth is the sidebar's width until the listener drags its edge.
const sidebarWidth = 232

func (a *app) view(c *ui.Context) {
	a.dialogsUp = 0
	a.mk.frame++
	if !a.nowPlaying {
		a.npComments, a.npDrawer = false, 0
	}
	if !a.nowPlaying || a.npPane != paneAnalysis {
		a.anScrub.active, a.anScrub.held = false, false
	}
	player.SetAnalyzing(a.nowPlaying && a.npPane == paneAnalysis && !a.settings.PowerSaver)
	ui.Box(c.Key("search-dismiss-focus")).Absolute().Size(0, 0).FocusRing(false).Bind(&a.searchOutsideFocus)
	if a.route.page != pageHome {
		a.homeSections.fmTitle = homeCopyTransition{}
		a.homeSections.fmLevels = [30]float32{}
		a.homeSections.fmPaintAt = time.Time{}
		a.homeSections.fmNext = homeFMNextNudge{}
	}
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if a.settings.AccentSystem || a.settings.Accent != "" {
		// The color the listener chose: the buttons take it, and the window
		// and the sidebar a breath of it.
		color := c.Preferences().Accent
		if !a.settings.AccentSystem {
			color = ui.Hex(a.settings.Accent)
		}
		if color.A != 0 {
			a.pal = themeAccent(a.pal, color)
		}
	}
	a.motion = a.motionLevel(c)
	a.followCover()
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		a.pal.accent = accent
		a.pal.onAccent = inkOnAccent(accent)
	}
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	if accent, ok := a.coverAccent(); ok && (a.settingsOpen || a.settingsDrawn) {
		// The settings' switches take the color of what plays, a little
		// quieter, not to outshine the rest of the pane.
		t.Accent = accent.Mix(ui.RGB(128, 128, 128), 0.22)
	}
	t.Selection = p.accent.Alpha(0.3)
	t.Font = a.fontFamily()
	c.SetTheme(&t)
	a.revealFrame(c)

	a.shortcuts(c)
	a.syncThumbs()
	// The bar says where its button is, if it shows it this frame.
	a.deskBtn = ui.Rect{}

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	if a.menu.open {
		root.HandleInput(a.dismissMenuOnInput)
	}
	a.animateWindow(c, root)
	npOpen, npSettled := a.npState(c)
	a.npK = a.npProgress(root, npOpen)
	root.Children(func() {
		if !npOpen || !npSettled {
			surface := p.bg
			paintBackdrop := a.pageBackdrop(c)
			if a.route.page == pageHome {
				surface, paintBackdrop = a.homeSurface(), a.homeBackdrop(c)
			}
			main := ui.Box(c.Key("main")).Fill().Background(surface)
			a.updateSidePinLayout(main)
			if a.pageImageOn() {
				a.imagePageBackdrop(main)
				paintBackdrop = nil
			} else if paintBackdrop != nil {
				main.Draw(paintBackdrop)
			}
			main.Children(func() {
				a.content(c)
				a.collectionMagazineDrawer(c)
				a.prepareSidebarNav(c)
				a.pageTop(c)
				if a.settings.BarDocked {
					a.playerBar(c)
				}
				a.batchBar(c)
				a.sidebar(c, surface, paintBackdrop)
				a.paintSidebarNavFlight(c)
				// The floating island sits over the sidebar as it does over
				// the page. A full-height rail shouldn't cut off its cover.
				if !a.settings.BarDocked {
					a.playerBar(c)
				}
			})
		}
		a.coverFlightView(c)
		a.nowPlayingLayer(c, npOpen, npSettled)
		a.splash(c)
	})
	if !npOpen && a.route.page == pageHome && a.homeSections.recommendationIdle && len(a.homeSections.recommendations.items) > 1 {
		// Wake the paused card on the first pointer movement in Home, even
		// when the pointer is still over the same element.
		root.PointerPosition()
	}
	a.musicLinkCapsule(c)
	a.messageDrawer(c)
	a.privateMessagesPanel(c)
	a.collectionSocialDrawer(c)
	a.introDialog(c)
	// Its result-row menu is rendered by the overlay below.
	a.songRecognitionDialog(c)
	a.loginDialog(c)
	a.shellAccountSwitch(c)
	a.stylePickerDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	a.downloadDeleteDialog(c)
	a.downloadConfirmDialog(c)
	a.cloudDeleteDialog(c)
	a.settingsPanel(c)
	a.pluginDialogs(c)
	a.signOutDialog(c)
	a.automixDownloadDialog(c)
	a.fontPickerDialog(c)
	a.accentDialog(c)
	a.updateDialog(c)
	a.shortcutRecording(c)
	a.effectsDialog(c)
	a.menuOverlay(c)
	a.lyricDownloadDialog(c)
	a.togetherDialog(c)
	a.downloadQueueDialog(c)
	a.uploadQueueDialog(c)
	a.paneToasts(c)
	// The controls bind during the build. A closed pane can leave an old
	// focus handle, so only let controls present in this frame consume Space.
	editing := false
	for _, field := range []ui.Handle{
		a.searchBox, a.filterBox, a.downloadBox, a.mineView.box, a.settingsSearchBox, a.fontPick.box,
		a.dm.searchBox, a.dm.composer, a.together.linkBox,
	} {
		if c.Focused(field) && c.Resolve(field).Valid() {
			editing = true
			break
		}
	}
	if !editing {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		a.seekKeys(c)
	}
	if a.toast != "" {
		if a.toastAs != "" {
			c.AddToast(ui.Toast{ID: a.toastAs, Title: a.toast})
		} else {
			c.Toast(a.toast)
		}
		a.toast, a.toastAs = "", ""
	}
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(ui.Alt, ui.KeyLeft, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	c.OnShortcut(ui.Ctrl, ui.KeyB, func() { a.sideTogglePin(c.Now()) })
	// As the global key, for when those are off.
	c.OnShortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		if a.nowPlaying && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	c.OnShortcut(0, ui.KeyF11, func() { a.setNpFull(!a.npFull) })
	if !a.nowPlaying && !a.menu.open {
		if a.ordering(a.route.ref) {
			c.OnShortcut(0, ui.KeyEscape, a.cancelBatch)
		} else if a.npFull {
			c.OnShortcut(0, ui.KeyEscape, func() { a.setNpFull(false) })
		}
	}
	if a.nowPlaying {
		if !a.menu.open {
			c.OnShortcut(0, ui.KeyEscape, func() {
				if a.npPane == paneWall && a.wallState.find.open {
					a.closeWallFind()
				} else if a.npComments {
					a.npComments = false
				} else if a.more.listening.active {
					a.closeListening(a.more.listening.returnPane)
				} else if a.npFull {
					a.setNpFull(false)
				} else {
					a.nowPlaying = false
				}
			})
		}
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	// A link in the dialog opens the page it covers.
	a.closeSongRecognition()
	if r == a.route {
		return
	}
	a.history, a.forward = pushPageHistory(a.history, a.currentVisit()), nil
	a.restoreScroll = pageVisit{}
	a.show(r)
}

func (a *app) currentVisit() pageVisit {
	visit := pageVisit{route: a.route}
	switch {
	case a.scrolled == a.route:
		visit.pageY, visit.listY = a.pageScroll.Y, a.listScroll.Y
	case a.restoreScroll.route == a.route:
		visit.pageY, visit.listY = a.restoreScroll.pageY, a.restoreScroll.listY
	}
	if a.plView.route == a.route {
		visit.listView = a.plView.listViewChoices
	}
	return visit
}

// show shows the page of r.
func (a *app) show(r route) {
	a.musicLinks.stopSearch()
	if a.batch.on {
		keep := false
		switch {
		case a.batch.songs:
			keep = r == a.batch.at
		case a.batch.downloads:
			keep = r.page == pageDownloads
		default:
			keep = r.page == pagePlaylist && r.ref == a.batch.playlist
		}
		if !keep {
			a.batch = batchSelection{}
		}
	}
	a.pageDir = pageLevel(r) - pageLevel(a.route)
	a.route = r
	if r.page != pageHome && a.login.inline && !a.login.finished {
		a.resetLogin(false)
	}
	a.plView = plView{route: r}
	if a.restoreScroll.route == r {
		a.plView.listViewChoices = a.restoreScroll.listView
	}
	if r.page == pageHome {
		a.history, a.forward = nil, nil
		a.cameFrom = cardOrigin{}
	}
	a.seePage(r)
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
	a.trimPageCaches()
	a.scheduleViewMemory(memoryPageDelay)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	// Ref-based pages accept opaque IDs from their source.
	byRef := r.page == pageAlbum || r.page == pageArtist || r.page == pagePlaylist || r.page == pagePodcast || r.page == pageSearch
	if !byRef && !r.ref.IsZero() && r.neteaseID() == 0 {
		return
	}
	switch r.page {
	case pageHome:
		a.freshenHome()
		a.loadHomeWeekly()
	case pageDailyHistory:
		a.loadDailyHistory()
	case pagePlaylist:
		a.loadPlaylist(r.ref, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.ref)
	case pageAlbum:
		a.loadAlbum(r.ref)
		a.loadAlbumCounts(r.ref)
	case pageUser:
		a.loadUser(r.ref)
	case pagePodcast:
		a.loadPodcast(r.ref)
	case pagePodcasts:
		a.loadPodcastTab()
	case pageDownloads:
		a.loadDownloads(false)
	case pageLocalLibrary:
		a.loadLocalLibrary()
	case pageCloud:
		a.loadCloud(false)
	case pageRecent:
		a.recent.sure = false
	case pageWeek:
		a.syncListening(false)
		if a.week.tab == weekTabAll {
			a.loadAllListening()
		}
	case pageStyle:
		if !a.style.loaded {
			a.loadStyle()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		if a.more.listening.active {
			a.closeListening(a.more.listening.returnPane)
			return
		}
		a.nowPlaying = false
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route {
		a.closeAlbum()
		return
	}
	visit := pageVisit{}
	if len(a.history) > 0 {
		visit = popPageHistory(&a.history)
	} else if !a.headerHasBack() {
		return
	}
	if visit.page != pageHome {
		a.forward = pushPageHistory(a.forward, a.currentVisit())
	}
	a.flyBack(visit.route)
	a.restoreScroll = visit
	a.show(visit.route)
	a.pageDir = -1
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = pushPageHistory(a.history, a.currentVisit())
	visit := popPageHistory(&a.forward)
	a.nowPlaying = false
	a.restoreScroll = visit
	a.show(visit.route)
	a.pageDir = 1
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.

func (a *app) insets(c *ui.Context) (top, bottom float32) {
	width, _ := c.Size()
	return max(88*headerScale(width), topBar(c)), max(playerBarHeight, 90*playerIslandScale(width))
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	a.headGone = 0
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
		a.headGone = top + pageGap - b.Y
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, what scrolls under it frosted
// as macOS 26's hard scroll edge does, or, beside a bar of glass that floats,
// fading away from it, as the soft one does, with no line across the window:
// it drags the window, and holds the back button once there is a page to go
// back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	home := a.route.page == pageHome
	coverTint := a.pageWash.tint
	frost := a.pageHeaderFrosted() || home && !a.settings.PowerSaver
	if home || frost || coverTint.A != 0 {
		a.frostedPageTop(c, top, home, frost, coverTint)
	} else if a.settings.LiquidGlass {
		edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top + 24).PassThrough().
			Material(glass.ScrollEdge{Background: a.pal.bg})
		edge.Opacity(edgeShown(edge, a.underTop))
		ui.Box(c.Key("top-drag")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow()
	} else {
		edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
			Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
		edge.Opacity(edgeShown(edge, a.underTop))
	}
	a.shellHeader(c, top, coverTint)
}

// homeNavigationSurface follows the same artwork cache as the home backdrop.
func (a *app) homeNavigationSurface() ui.Color {
	surface := a.homeSurface()
	if !a.homeGlass() {
		return surface
	}
	tr := a.pl.Current()
	if tr == nil || a.art == nil {
		return surface
	}
	if art := a.art.peek(sizedImage(tr.Album.ImageURL, 96) + "#backdrop"); art != nil && !art.failed {
		return surface.Mix(art.tint, .1)
	}
	return surface
}

func (a *app) content(c *ui.Context) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
		a.listScroll, a.listLocate, a.listAim = ui.ScrollState{}, -1, 0
		a.homeEdge = homeEdgeState{}
		if a.restoreScroll.route == a.route {
			a.pageScroll.Y, a.listScroll.Y = a.restoreScroll.pageY, a.restoreScroll.listY
		}
		a.restoreScroll = pageVisit{}
	}
	a.headAt = ui.Rect{}
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Far away, unless its start is built, as it isn't scrolled out of view.
	a.headGone = 1 << 20
	// Keyed by its route, the page before leaves as this one comes.
	w, _ := c.Size()
	page := ui.Box(c.Key(a.route)).Absolute().Top(0).Left(a.sideBodyInset(w)).Right(0).Bottom(0)
	a.pageMotion(page)
	page.Children(func() {
		if msg := a.missingPage(a.route); msg != "" {
			top, bottom := a.insets(c)
			ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
				ui.Text(c, msg).TextColor(a.pal.muted).FontSize(13)
				a.addSourceButton(c)
			})
			return
		}
		switch a.route.page {
		case pageHome:
			a.homePage(c)
		case pageHomeMix:
			a.homeMixPage(c)
		case pageDaily:
			a.dailyPage(c)
		case pageDailyHistory:
			a.dailyHistoryPage(c)
		case pageCharts:
			a.chartsPage(c)
		case pagePlaylists:
			a.playlistsPage(c)
		case pagePlaylist:
			a.playlistPage(c)
		case pageSearch:
			a.searchPage(c)
		case pageFM:
			a.fmPage(c)
		case pageArtist:
			a.artistPage(c)
		case pageAlbum:
			a.albumPage(c)
		case pageUser:
			a.userPage(c)
		case pagePodcast:
			a.podcastPage(c)
		case pagePodcasts:
			a.podcastsPage(c)
		case pageDownloads:
			a.downloadsPage(c)
		case pageLocalLibrary:
			a.localLibraryPage(c)
		case pageCloud:
			a.cloudPage(c)
		case pageStyle:
			a.stylePage(c)
		case pageRecent:
			a.recentPage(c)
		case pageWeek:
			a.weekPage(c)
		}
	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		mascotView(c, 96)
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

// loadPlaylist loads playlist ref, and plays it once it has if thenPlay.
func (a *app) loadPlaylist(ref music.Ref, thenPlay bool) {
	if thenPlay {
		a.playlistPlay = &playlistPlay{ref, a.requestPlay()}
		if a.playlists[ref] != nil {
			a.playWanted(ref)
			return
		}
	}
	a.askPlaylist(ref)
}

// askPlaylist asks for playlist ref, unless it is on its way or came a
// moment ago.
func (a *app) askPlaylist(ref music.Ref) {
	if ref.IsZero() {
		return
	}
	if a.isLikedPlaylist(ref) && (len(a.likeEdits) != 0 || a.likeBatches != 0) && !a.wantsPlaylist(ref) {
		return
	}
	if a.playlists[ref] != nil && time.Since(a.playlistAt[ref]) < personalRefreshGap {
		return
	}
	if a.loadingPl[ref] {
		return
	}
	a.loadingPl[ref] = true
	delete(a.plErr, ref)
	gen := a.accountScope.Current()
	revision, order := a.likeRevision, a.orderRevision
	go func() {
		pl, err := fetchPlaylist(ref)
		a.post(func() {
			if gen == a.accountScope.Current() && a.playlists[ref] != nil && (order != a.orderRevision || a.orderEdits[ref] != nil) {
				// Songs moved meanwhile: what came may be from before.
				delete(a.loadingPl, ref)
				a.playWanted(ref)
				return
			}
			if gen == a.accountScope.Current() && revision != a.likeRevision && a.isLikedPlaylist(ref) {
				delete(a.loadingPl, ref)
				// Keep a local edit on screen; an initial load can ask again.
				if a.playlists[ref] == nil {
					a.askPlaylist(ref)
				} else {
					a.playWanted(ref)
				}
				return
			}
			a.playlistAnswered(gen, ref, pl, err)
		})
	}()
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if !tracks[i].Unavailable {
			return i
		}
	}
	return 0
}

// playlistAnswered applies a reply only to the login that requested it.
func (a *app) playlistAnswered(gen accountscope.Token, ref music.Ref, pl *music.Playlist, err error) {
	if gen != a.accountScope.Current() {
		return
	}
	delete(a.loadingPl, ref)
	if err != nil || pl == nil {
		if a.wantsPlaylist(ref) {
			a.playlistPlay = nil
		}
		a.plErr[ref] = "歌单加载失败"
		if errors.Is(err, music.ErrNoSource) {
			a.plErr[ref] = "音源未安装"
		}
		return
	}
	// What the listener may play of its songs, as asked since.
	pl.Tracks = withPrivileges(pl.Tracks, a.privKnown)
	a.playlists[ref] = pl
	if a.playlistAt == nil {
		a.playlistAt = map[music.Ref]time.Time{}
	}
	a.playlistAt[ref] = time.Now()
	a.playWanted(ref)
}
