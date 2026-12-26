package app

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/diag"
	"netease-music-mygo/internal/discord"
	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/playintent"
	"netease-music-mygo/internal/plugin"
	"netease-music-mygo/internal/store"
	"netease-music-mygo/internal/wordlyrics"
)

var (
	isolatedProfile = os.Getenv("RHINE_ISOLATED_PROFILE") != "" || os.Getenv("CLOUDY_ISOLATED_PROFILE") != ""
	appVersion      = func() string { return mygo.App.Version() }
	moreWordsOn     atomic.Bool
	findMoreWords   = wordlyrics.Find
)

const personalRefreshGap = 5 * time.Second

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pageDownloads
	pageRecent
	pageStyle
	pageLocalLibrary
	pageHomeMix
	pagePlaylists
	pageDailyHistory
	pageWeek
	pageCloud
)

type route struct {
	page pageKind
	// ref is the playlist, artist, album, user or podcast the page shows.
	ref music.Ref
	// query and kind are what a search page searched for.
	query string
	kind  music.SearchKind
}

type pageVisit struct {
	route
	pageY, listY float32
	listView     listViewChoices
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	plugins         pluginManager
	pluginUI        pluginView
	scrobbleStart   music.ScrobblePlay
	scrobbleReceipt *scrobbleReceipt
	scrobbleDone    <-chan struct{}

	fontLang           int
	settingsViewTop    float32
	automix            automixState
	lyricClock         lyricClock
	deskClock          lyricClock
	deskLit            float32
	sweepLaid          [4]*sweepLayout
	sweepPosFixed      time.Duration
	dialogsUp          int
	together           togetherState
	resume             resumeState
	homeDrawer         bool
	homePart           homePart
	homeSort           sideSort
	homeModuleMove     homeModuleMove
	presence           *discord.Client
	presenceID         string
	settingsDrawn      bool
	hearts             []store.Heart
	orderEdits         map[music.Ref]*orderEdit
	orderRevision      uint64
	automation         *automationServer
	songRecognition    recognitionView
	recognized         recognizedSongs
	reveal             *themeReveal
	savingCover        bool
	lyricDownload      lyricDownloadState
	more               moreState
	shownLines         shownCache
	npFull             bool
	fullHintAt         time.Time
	queueAdding        bool
	redCounts          map[music.Ref]*redCountState
	searchOutsideFocus ui.Handle
	searchHadFocus     bool
	win                *mygo.Window
	notch              *notch
	tray               *mygo.Tray // the icon in the menu bar or notification area, while it shows
	trayIconAt         int
	trayPopup          trayPopupWindow
	trayPopupDone      chan struct{}
	trayPopupClosed    time.Time
	trayPopupGlass     bool
	trayPopupEnter     bool
	trayPopupOrigin    ui.Point
	trayBackdrop       *ui.Bitmap
	art                *artCache
	pl                 *player.Player
	pal                palette

	// thumbsAt is what the taskbar thumbnail shows (thumbbar.go), and
	// thumbDark whether the taskbar is dark.
	thumbsAt     *thumbState
	altTab       bool
	customCovers map[string]string
	thumbDark    bool

	route    route
	history  []pageVisit
	pageSeen map[route]time.Time
	pageWash pageBackdropState
	mk       motionKit
	forward  []pageVisit // the pages gone back from, the last first to go to

	messages         messageState
	dm               privateMessagesState
	collectionSocial collectionSocialState
	localLibrary     localLibraryState
	cloud            cloudState
	up               uploadState
	listen           listenState
	week             weekState
	homeMemo         homeMemoState
	homeRank         homeRankState
	homeSections     homeSectionState
	radar            radarState
	style            styleState
	profile          *music.Account
	accountScope     accountscope.Scope
	privAsked        map[music.Ref]time.Time
	privKnown        map[music.Ref]playbackHint
	mine, saved      []music.Playlist   // the listener's playlists: made, and saved
	savingPl         map[music.Ref]bool // the playlists whose saving or its end is on its way
	recPlaylists     []music.Playlist   // the day's playlists picked for the listener
	myAlbums         []music.Album
	myAlbumsErr      string
	myAlbumsBusy     bool
	login            loginState
	loginRestoring   bool
	accountOpen      bool                  // the dropdown of the account row shows
	naming           nameDialog            // the name of a playlist asked for
	deleting         deleteDialog          // whether to delete a playlist, asked
	signingOut       bool                  // whether to sign out, asked
	liked            map[music.Ref]bool    // the songs the listener likes
	likeEdits        map[music.Ref]*likeEdit
	likeNext         time.Time
	likeRevision     int
	likeBatches      int
	playlistAt       map[music.Ref]time.Time
	playlistPlay     *playlistPlay
	toast            string // a message to show once
	musicLinks       linkDetection
	toastAs          string   // a replacement key for a pending message
	picked           pickedUp // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms    map[music.Ref]bool
	likePending, programLikePending map[music.Ref]bool

	dailyHistory      dailyHistoryState
	volumeSave        *time.Timer
	viewMemory        viewMemoryState
	daily             []music.Track
	dailySpin         spinState // the record on the daily card
	dailyBars         barState  // the bars on its play button
	featured          []music.Playlist
	playlistFilter    int
	playlistPill      ui.Rect
	filteredPlaylists [len(playlistFilters)]*playlistBrowseData
	playlistSquare    playlistSquareState
	charts            []music.Playlist
	homeErr           string
	homeLoading       bool
	homeAt            time.Time // when what the home page shows was asked for

	playlists map[music.Ref]*music.Playlist
	loadingPl map[music.Ref]bool

	plErr                         map[music.Ref]string
	artists                       map[music.Ref]*artistData
	artistTab                     int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums                        map[music.Ref]*albumData
	users                         map[music.Ref]*userData
	podcasts                      map[music.Ref]*podcastData
	podcastTab                    *podcastTab // the podcasts tab's lists
	listScroll                    ui.ScrollState
	listBox                       ui.Rect
	listLocate, listAim, listWait int
	trackRow, groupRow, listItems []int
	trackList                     ui.ListState
	batch                         batchSelection
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll     ui.ScrollState
	homeEdge       homeEdgeState
	navScroll      ui.ScrollState
	collectionSide collectionSideState
	scrolled       route // the page trackList and pageScroll are of

	mineCollapsed, savedCollapsed bool
	albumsCollapsed               bool
	mineView                      mineView // the search on the listener's page, and the kinds opened on it

	query       string
	searchBox   ui.Handle
	filterBox   ui.Handle             // the search among a playlist's songs
	searches    map[route]*searchData // the results of each search, by its page
	searched    route                 // the search last shown, which the sidebar goes back to
	suggestions suggestState          // what the search field's query may be after

	nowPlaying      bool
	npOpen          bool      // Now Playing as it last showed: open or not
	npChangedAt     time.Time // when it last opened or closed
	islandQueueOpen bool
	accountPanel    shellAccountState

	an                anView
	anScrub           scrubState
	npDrawer          float32
	npComments        bool
	opaqueGlass       bool
	glassPreviewPlace glassLocation
	dialogMaterial    bool
	selectPlain       bool
	npPane            int     // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	npPaneTop         float32 // how far the cover beside the pane starts below its top
	timedLyrics       timedLyricsState
	queueList         ui.ListState
	queueAt           int           // the row of the queue pane last scrolled to, -1 while it is hidden
	loginKnown        *bool         // whether the app starts at login, once asked
	sideDragging      bool          // the sidebar's edge is being dragged
	shownTracks       []music.Track // the songs the page lists now, for choosing among them
	recent            recentState   // the songs played on this computer
	outputList        outputList    // the audio outputs, as last listed
	comments          commentState
	tabCount          rollState // the count on the comments' tab, as it rolls

	fmMode        int // the FM mode chosen, in fmModes
	fmCoversState fmCoverStack
	playIntent    playintent.Pending

	scrub       float64
	scrubbing   bool
	volume      float64
	volumeOpen  bool        // the volume popover of the player bar shows
	volumeHover hoverOpen   // how the pointer opened it, and when it last was over it
	effects     effectsView // the pane of the sound effects
	auto        autoState   // the effects chosen for the song playing
	mutedFrom   float64

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	chorus                chorusState
	pageImg, pageImgOut   pageImageState
	pageGallery           pageGallery
	npPaneChanged         bool
	npPaneAt              time.Time
	glowColor             ui.Color   // the color of Now Playing's glow, from the cover's
	menu                  paneMenu   // the menu open, if one is (ui_pane.go)
	npPill                ui.Rect    // where the tab chosen is, in the row of tabs
	barBox                ui.Rect    // where the player bar is, which Now Playing grows from
	barSpot, npSpot       flightSpot // what stays as it grows, in the bar and in the view
	npK                   float32    // how far Now Playing has opened, from 0 to 1
	npCoverScale          float32    // how its cover stands, which the flight lands at
	motion                int        // how much the app moves, in this frame
	windowMotion          windowMotionState
	playFlies             func(ui.Element) // what hides the play button being built as it flies
	pageDir               int              // the way the page last changed: 1 in, -1 back, 0 across
	feedback              feedbackState    // the message being written, in the settings
	roam                  *roamer          // what deals the songs of styles
	deskStood             []deskStood
	deskSlider            deskSlideState
	desk                  deskState
	deskWin               *mygo.Window      // desktop lyrics
	compatDisplay         bool              // settings.CompatDisplay, as this run started with it
	splashed              bool              // the record has come in, as the app started
	splashAt              time.Time         // when it started to
	keysTaken             map[string]bool   // global keys other apps hold, by action id
	keysHolder            string            // who holds them, when known
	mini                  miniMode          // the player on its way to or from it
	deskBtn               ui.Rect           // the player bar's button of the desktop lyrics, while it shows
	deskLineAt            ui.Rect           // where desktop lyrics laid out their line last
	deskFly               deskFlight        // the desktop lyrics on their way out of it or back
	sleepTimer            *time.Timer       // pauses the music once the time set is up
	sleepAt               time.Time         // when
	sleepMinutes          int               // what the listener chose
	shortcutKeys          map[string]string // the global key registered for each action
	registeredKeys        []string          // the global keys held, to let them go
	keysPaused            bool
	keyItems              []*mygo.MenuItem
	shortcutSetup         shortcutEditor
	spin                  discState  // how far the bar's cover has turned
	npPointer             bool       // the pointer is over Now Playing
	headAt                ui.Rect    // where the cover of the page's header is
	cameFrom              cardOrigin // the card this page was opened from
	restoreScroll         pageVisit  // the scroll position of the visit being restored
	plView                plView     // how the playlist open is searched and sorted
	headGone              float32    // how far the page's header has scrolled away
	rowsRoute             route      // the page whose list last came in
	rowsAt                time.Time  // when it started to
	rowsPending           bool
	rowsWaited            time.Time
	rowsStart, rowsCount  int
	sideColor             ui.Color      // what the sidebar shows, as it eases
	flight                coverFlight   // a cover on its way to the page it opens
	heldRoute             route         // the page opened from a card
	heldURL               string        // and the cover the card gave it
	playSpot              ui.Rect       // where the play button last built is
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState     // the wall of the queue's covers, as it is dragged
	quiet                 quietState    // the quiet parts of the song playing, for its hot comments
	chisu                 *chisuPage
	chisuCam              chisuCam
	cadenza               cadenzaState
	scene                 sceneState
	captions              captionState  // the episode playing's captions, and the model that writes them
	sig                   playerSig
	quitting              bool

	settings             settings
	fontPick             fontPicker
	settingsOpen         bool
	settingsFromNp       bool
	settingsConfirming   string
	settingsConfirmAt    time.Time
	settingsTab          settingsCategory
	settingsScroll       [settingsCategoryCount]ui.ScrollState
	settingsMaterialOpen bool
	settingsLatentOpen   bool
	settingsSceneThumbs  map[string]*sceneThumb
	settingsPreview      npPreview
	settingsView         struct {
		sound       soundNode
		soundSource int
		lyricPlace  lyricPlace
		desk        deskAt
	}
	// settingsQuery is what is searched in the settings, settingsSearchBox
	// its field, and settingsSearchScroll how far what it found is scrolled.
	settingsQuery        string
	settingsSearchBox    ui.Handle
	settingsSearchScroll ui.ScrollState
	settingsDirty        *float64    // slider value waiting to be saved
	accentDraft          accentPick  // the color well open, and the color it shows
	update               updateState // the update pane, and the update it found
	whatsNew             struct{ open, plugin bool }
	cacheUsed            int64 // the bytes the song cache takes, -1 until measured
	otherUsed            int64
	openWith             bool
	headerEdit           bool
	headerDrag           headerDrag
	sideEdit             bool
	sideSort             sideSort

	queueRechecked time.Time
	greyIntent     uint64
	vip            []music.MemberPlan
	vipKnown       bool
	updates        bool            // the update plugin is used (useUpdater)
	fontList       []uiFont        // the fonts on offer here (fontChoices)
	fontsLoaded    map[string]bool // the fonts of files registered, by id (loadFont)

	// The songs saved to disk, the ones on their way there, and where both
	// are kept.
	downloads         []download.Item
	localFiles        atomic.Pointer[localIndex]
	downloadsLoaded   bool
	downloadsErr      string
	downloadQueue     []music.Track
	downloadConfirm   downloadConfirm
	dlLayout          downloadLayoutView
	downloadJob       *downloadJob
	downloadCancel    context.CancelFunc
	downloadGen       int
	downloadFailed    []failedDownload // songs that failed to download, to try again
	downloadsRestored bool             // the queue left at the last quit is picked up
	downloadsFixed    bool             // the downloads without tags were looked at
	downloadArtDir    string           // where covers found in the folder are kept
	downloadIndex     string           // where the index of downloaded songs is kept
	downloadBox       ui.Handle
	downloadPathDraft string // the folder path being typed in the settings
	queueView         downloadQueueView
	downloadDelete    downloadDelete

	restored     bool   // playback picked up where it was left
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.syncThumbs()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.trayPopup != nil {
		a.trayPopup.Invalidate()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}

}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if m := a.mini.flight; m != nil && !m.toMini {
		return
	}
	if a.mini.active {
		a.closeMini()
		return
	}
	a.showMainWindow()
}

func (a *app) showMainWindow() {
	if a.win != nil {
		if automationQuiet() {
			return
		}
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// Run runs the app until it quits.
func Run() error {
	updateChecksDone := make(chan struct{})
	// Portable Windows builds must share the original M11 data and login
	// namespace, even when a candidate executable has a different filename.
	if runtime.GOOS == "windows" && !mygo.App.IsPackaged() {
		mygo.App.SetName("Rhine-M11")
	}
	importDir, downloadDir := legacyImportArgs(os.Args[1:])
	a := &app{
		playlists:   map[music.Ref]*music.Playlist{},
		loadingPl:   map[music.Ref]bool{},
		plErr:       map[music.Ref]string{},
		artists:     map[music.Ref]*artistData{},
		albums:      map[music.Ref]*albumData{},
		users:       map[music.Ref]*userData{},
		podcasts:    map[music.Ref]*podcastData{},
		podcastTab:  &podcastTab{},
		searches:    map[route]*searchData{},
		timedLyrics: timedLyricsState{at: -1},
		queueAt:     -1,
		cacheUsed:   -1,
		otherUsed:   -1,
	}
	// One Rhine at a time: launched again, it shows the window of the one
	// running, from the tray too, and goes. An update starts the new
	// version after the old one let go of the lock.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	startCrashLog()
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		a.showMain()
		for _, arg := range args {
			a.pluginLink(arg)
		}
	})
	mygo.App.OnOpenURL(a.pluginLink)
	mygo.App.OnOpenFile(a.openWithAudio)
	mygo.App.SetLanguages(appLanguage)
	ready := make(chan struct{})
	diag.Start(mygo.App.Version())
	go func() {
		migrateRecords()
		close(ready)
	}()
	mygo.App.WhenReady(func() {
		catchCrashes() // App.Run had them written to the framework's log
		if importDir != "" {
			if path, err := settingsPath(); err != nil {
				log.Print("旧版数据导入：无法打开新版设置目录")
			} else if err := importLegacyRhine(importDir, downloadDir, path); err != nil {
				log.Printf("旧版数据导入：%v", err)
			}
		}
		a.settings = loadSettings()
		a.sideFold()
		if canRegisterOpenWith {
			a.openWith = openWithRegistered()
		}
		ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
		a.refreshGlassOpacity()
		a.useUpdater()
		a.applyOutput()
		a.settings.applyAppearance()
		a.useCompatDisplay()
		a.loadFont()
		loadHomeScoreFont()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.art.disk = defaultArtDisk(a.settings.CacheFolder, a.settings.OtherCacheMB)
		a.measureOtherCache(false)
		a.pl = player.New(a.post)
		a.loadLocalLibrary()
		a.pl.Media = sources
		a.pl.ForPlayback = plugin.ForPlayback
		a.pl.PluginCover = pluginCover
		a.pl.LocalFile = a.localFileFor
		a.useOwnLyrics()
		a.useMoreWords()
		a.pl.PodcastSpeed = a.settings.PodcastSpeed
		a.pl.SetEffects(a.currentEffects(), false)
		a.pl.Quality = a.qualityFor
		a.useMediaCover(false)
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Crossfade = a.togetherCrossfade
		a.pl.Smart = a.togetherSmart
		a.pl.BuildUp = func() bool { return a.settings.BuildUp }
		a.useAutomix()
		a.pl.Cache = newSongCache(a.settings.CacheFolder, a.settings.CacheMB)
		a.pl.ListeningProgress = func(t music.Track, session int, position, elapsed time.Duration, at time.Time) {
			a.recordHomeProgress(t, session, position, elapsed, at)
			a.captureWeekProgress(t, elapsed, at)
		}
		a.pl.Listened = func(t music.Track, played time.Duration, ended bool) {
			a.listened(t, played, ended)
			a.commitWeekProgress()
			a.finishHomeListen(t, ended)
			a.remember(t, played, ended)
			if ended {
				a.together.natural = true
			}
		}
		a.pl.SongStopped = func() {
			a.sleepMinutes = 0
			a.toast = "定时结束，本首播完后已暂停"
		}
		a.pl.Changed = func() {
			a.syncPresence()
			a.togetherNoteLocal()
			a.scrobbleStarted()
			a.followResume()
			a.syncTrayIcon()
			a.noteQueueSource()
			a.keepSession()
			a.autoFollow()
			a.syncCaptions()
			a.syncThumbs()
			a.redraw() // wake the desktop lyrics after playback resumes
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		windowOptions := mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
			// Started at login, as the listener asked: to the tray.
			Hidden: a.startsHidden(),
			// Rhine reveals its own caption buttons on Windows.
			HideWindowButtons: runtime.GOOS == "windows",
		}
		if runtime.GOOS == "windows" {
			setMainWindowedStart(&windowOptions, mygo.Screen.PrimaryDisplay().WorkArea)
		}
		a.win = mygo.NewWindow(windowOptions)
		a.win.OnFocus(a.win.Invalidate)
		a.win.OnBlur(a.win.Invalidate)
		if runtime.GOOS == "windows" {
			a.win.OnBlur(func() {
				if a.menu.stageStyle {
					a.menu.open, a.menu.sub = false, nil
				}
				a.win.Invalidate()
			})
			windowResized := func() {
				a.win.Invalidate()
				a.scheduleViewMemory(memoryPageDelay)
			}
			a.win.OnMaximize(windowResized)
			a.win.OnUnmaximize(windowResized)
		}
		a.setMenu()
		a.installWindowMotion()
		a.startPlugins()
		a.applyGlobalKeys()
		a.startAutomation()
		a.initNotch()
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.art.setHidden(!a.win.IsVisible())
		a.win.OnShow(func() {
			if a.win.IsFocused() {
				a.clipboardLinkFocused()
			}
			a.art.setHidden(false)
			a.syncDock()
			a.listeningSuspend(false)
			a.privateWindowRestored(time.Now())
		})
		a.win.OnHide(func() {
			a.clipboardLinkBlurred()
			a.art.setHidden(true)
			a.syncDock()
			a.privateWindowPaused()
			a.listeningSuspend(true)
			a.scheduleHeavyViewMemory(memoryWindowDelay)
		})
		a.win.OnMinimize(func() {
			a.clipboardLinkBlurred()
			a.privateWindowPaused()
			a.listeningSuspend(true)
			a.scheduleHeavyViewMemory(memoryWindowDelay)
		})
		a.win.OnRestore(func() {
			if a.win.IsFocused() {
				a.clipboardLinkFocused()
			}
			a.listeningSuspend(false)
			a.privateWindowRestored(time.Now())
		})
		a.win.OnBlur(func() {
			a.privateWindowBlur(time.Now())
			a.clipboardLinkBlurred()
			a.scheduleViewMemory(memoryInputQuiet)
		})
		a.watchViewMemory()
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.refreshGlassOpacity()
			a.freshenHome()
			a.privateWindowFocused(time.Now())
			a.clipboardLinkFocused()
			a.recheckQueue(false)
		})
		// The window may already have focused before its handlers were attached.
		if a.win.IsFocused() {
			a.clipboardLinkFocused()
		}
		a.applyDeskLyrics()
		mygo.Screen.OnDisplaysChanged(a.refitFloats)
		// The thumbnail's buttons, and their glyphs as the taskbar turns
		// light or dark.
		a.readTaskbarDark()
		a.watchAltTab()
		a.listenForAudioDrops()
		mygo.Theme.OnUpdated(func() { a.post(func() { a.refreshGlassOpacity(); a.readTaskbarDark(); a.redraw() }) })
		// A version that came out since the app last ran shows soon after
		// it opens, and one a day after that, if the listener asks for it.
		a.npFull = a.win.IsFullScreen()
		if a.updates {
			go a.autoCheckUpdates(updateChecksDone)
		}
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.closePrivateMessages()
			if runtime.GOOS == "darwin" || a.tray != nil {
				a.hideMain()
			} else {
				mygo.App.Quit()
			}
		})
	})
	waitingForScrobble := false
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if waitingForScrobble {
			e.PreventDefault()
			return
		}
		a.quitting = true
		if a.pl != nil && a.scrobbleReceipt != nil {
			a.pl.FinishListening()
		}
		if done := a.scrobbleDone; done != nil {
			e.PreventDefault()
			waitingForScrobble = true
			go func() {
				timer := time.NewTimer(2 * time.Second)
				defer timer.Stop()
				select {
				case <-done:
				case <-timer.C:
				}
				mygo.RunOnMain(func() {
					a.scrobbleDone = nil
					waitingForScrobble = false
					mygo.App.Quit()
				})
			}()
			return
		}
		a.closePrivateMessages()
		a.setNpFull(false)
		a.musicLinks.cancelFocus()
		a.musicLinks.clear()
		a.musicLinks.stopSearch()
		a.viewMemory.stop()
		if a.pl != nil {
			a.pl.ResetListeningSample()
			a.commitWeekProgress()
			ledgerPending.Wait()
			if done := a.persistHomeMemo(); done != nil {
				<-done
			}
		}
		a.flushVolumeSave()
		a.settings.save()
		a.saveSession()
		a.noteSpot()
		a.saveResume()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.plugins.close()
		a.closeTrayPopup()
		if a.notch != nil {
			a.notch.closeIslandOutputs()
		}
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	// Windows session termination reaches OnQuit without OnBeforeQuit.
	mygo.App.OnQuit(func() {
		a.cancelAutomixDownload()
		if finder := a.automix.finder; finder != nil {
			finder.Close()
		}
		a.togetherCloseAccount()
		a.closePresence()
		close(updateChecksDone)
		a.cancelSongRecognition()
		a.stopAutomation()
		a.stopDeskWatch()
		a.closePrivateMessages()
		a.viewMemory.stop()
		if a.volumeSave != nil {
			a.flushVolumeSave()
			a.settings.save()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	// Finish selecting the record paths before starting the event loop.
	<-ready
	return mygo.App.Run()
}

func looksUnplayable(t *music.Track) bool {
	return t != nil && t.Unavailable
}

func historyKey(t *music.Track) string {
	if t == nil {
		return ""
	}
	if k := t.Key().Key(); k != "" {
		return k
	}
	return t.LocalPath
}

func (a *app) useMediaCover(again bool) {
	n := a.settings.MediaCover
	switch {
	case n == 0:
		n = 600
	case n < 0:
		n = 0
	}
	if int(player.CoverSize.Load()) == n {
		return
	}
	player.CoverSize.Store(int32(n))
	if again && a.pl != nil {
		a.pl.RefreshCover()
	}
}

func (a *app) useMoreWords() {
	moreWordsOn.Store(a.settings.MoreWords)
	player.MoreWords = func(played music.Track) []lyrics.Line {
		if !moreWordsOn.Load() {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var artists []string
		for _, ar := range played.Artists {
			artists = append(artists, ar.Name)
		}
		song := wordlyrics.Song{Name: played.Name, Artists: artists, Length: time.Duration(played.Duration) * time.Millisecond}
		if played.Source == music.NetEase {
			song.ID = neteaseNum(played.ID)
		}
		lines, _ := findMoreWords(ctx, song)
		return lines
	}
}
