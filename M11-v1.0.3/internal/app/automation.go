package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/recognition"
)

// Automation lets tools on this computer operate Rhine as the listener
// would: Claude Code or Codex, through the rhine-mcp MCP server. They read
// what the app shows and does (automationState, ui_inspect), and act
// through its commands or its controls, with input the windows take as
// they take the mouse's and the keyboard's, out of sight too. It listens
// on a named pipe restricted to the current Windows account,
// always: there is no setting for it.

const automationProtocol = 4

// automationDriving counts the AI control requests being carried out:
// what they do happens in the window as it is, out of sight too, and
// brings no window to the front nor takes the keyboard (showMain), as a
// person's same press would (opening Settings shows the main window).
// The show and restore actions are how the AI brings one back.
var automationDriving atomic.Int32

// automationQuiet keeps a command from raising the main window incidentally.
func automationQuiet() bool { return automationDriving.Load() > 0 }

type automationRequest struct {
	Action     string               `json:"action"`
	Window     string               `json:"window,omitempty"`
	UI         mygo.AutomationInput `json:"ui,omitzero"`
	Page       string               `json:"page,omitempty"`
	ID         int64                `json:"id,omitempty"`
	Query      string               `json:"query,omitempty"`
	PositionMS *int64               `json:"position_ms,omitempty"`
	Volume     *float64             `json:"volume,omitempty"`
	Enabled    *bool                `json:"enabled,omitempty"`
	// Focus brings a window shown or restored to the front, with the
	// keyboard; without it, it shows behind what the listener works in.
	Focus  bool `json:"focus,omitempty"`
	Index  *int `json:"index,omitempty"`
	Width  int            `json:"width,omitempty"`
	Height int            `json:"height,omitempty"`
	Args   map[string]any `json:"args,omitempty"`
}

type automationResponse struct {
	Error    string                 `json:"error,omitempty"`
	Protocol int                    `json:"protocol,omitempty"`
	App      *automationApp         `json:"app,omitempty"`
	State    *automationState       `json:"state,omitempty"`
	UI       *mygo.AutomationResult `json:"ui,omitempty"`
	PNG      []byte                 `json:"png,omitempty"`
}

// automationApp tells the MCP server which Rhine it reached.
type automationApp struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
	Exe     string `json:"exe"`
	// Actions and Pages are the commands and pages this Rhine offers, so
	// that a server built before them can still offer them.
	Actions []automationActionInfo `json:"actions"`
	Pages   []string               `json:"pages"`
}

type automationTrack struct {
	ID       int64  `json:"id,string"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
	Duration int64  `json:"duration_ms"`
	Local    bool   `json:"local"`
}

type automationWindow struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Visible   bool   `json:"visible"`
	Minimized bool   `json:"minimized"`
}

type automationState struct {
	Page       string `json:"page"`
	PageID     int64  `json:"page_id,omitempty"`
	Search     string `json:"search,omitempty"`
	NowPlaying bool   `json:"now_playing"`
	// NowPlayingCalm is Now Playing faded to its calm view after the
	// pointer stood still: the first press only wakes it (np_calm.go).
	NowPlayingCalm bool `json:"now_playing_calm,omitempty"`
	Settings       bool `json:"settings"`
	QueueOpen      bool `json:"queue_open"`
	// SongRecognition is the 听歌识曲 dialog (Windows), Recognizing whether
	// it is capturing or matching now.
	SongRecognition bool               `json:"song_recognition"`
	Recognizing     bool               `json:"recognizing,omitempty"`
	SignedIn        bool               `json:"signed_in"`
	User            string             `json:"user,omitempty"`
	UserID          int64              `json:"user_id,omitempty"`
	Playing         bool               `json:"playing"`
	Loading         bool               `json:"loading"`
	Ready           bool               `json:"ready"`
	PositionMS      int64              `json:"position_ms"`
	DurationMS      int64              `json:"duration_ms"`
	Volume          float64            `json:"volume"`
	PlayMode        string             `json:"play_mode"`
	CanLike         bool               `json:"can_like"`
	Liked           bool               `json:"liked"`
	Track           *automationTrack   `json:"track,omitempty"`
	Queue           []automationTrack  `json:"queue"`
	QueueCount      int                `json:"queue_count"`
	SearchResults   []automationTrack  `json:"search_results,omitempty"`
	Playlist        string             `json:"playlist,omitempty"`
	PlaybackError   string             `json:"playback_error,omitempty"`
	Windows         []automationWindow `json:"windows"`
	// Output is the format the audio output plays in while it is open.
	Output *automationOutput `json:"output,omitempty"`
}

// automationOutput is the audio output's format: exclusive with the
// device to itself, else shared, with why where exclusive was asked for.
type automationOutput struct {
	Rate      int    `json:"rate"`
	Bits      int    `json:"bits"`
	Float     bool   `json:"float,omitempty"`
	Channels  int    `json:"channels"`
	Exclusive bool   `json:"exclusive"`
	Shared    string `json:"shared,omitempty"`
}

var automationPlayModes = [...]string{
	player.ModeOrder: "order", player.ModeLoop: "loop", player.ModeOne: "one", player.ModeShuffle: "shuffle",
}

var automationPages = [...]string{
	pageHome: "home", pageDaily: "daily", pageCharts: "charts", pagePlaylist: "playlist",
	pageSearch: "search", pageFM: "fm", pageArtist: "artist", pageAlbum: "album", pageUser: "user",
	pagePodcast: "podcast", pagePodcasts: "podcasts", pageDownloads: "downloads", pageRecent: "recent",
	pageHomeMix: "home_mix", pagePlaylists: "playlists", pageCloud: "cloud", pageStyle: "style", pageLocalLibrary: "local", pageWeek: "week", pageDailyHistory: "history_daily",
}

// automate answers a request of the MCP server. It runs off the main
// thread: input waits between its presses and releases for frames to draw.
func (a *app) automate(req automationRequest) (resp automationResponse, err error) {
	var tracks []netease.Track
	var found []automationTrack
	var playlist string
	if req.Action == "search" {
		q, limit, err := automationSearchArgs(req.Query, req.Args)
		if err != nil {
			return resp, err
		}
		songs, err := netease.Search(q, limit)
		if err != nil {
			return resp, fmt.Errorf("search failed: %w", err)
		}
		found = make([]automationTrack, 0, len(songs))
		for _, tr := range songs {
			found = append(found, describeAutomationTrack(tr))
		}
	} else if req.Action == "play_song" {
		if req.ID <= 0 {
			return resp, errors.New("play_song requires a positive id")
		}
		songs, err := netease.SongDetails([]int64{req.ID})
		if err != nil {
			return resp, fmt.Errorf("song lookup failed: %w", err)
		}
		if len(songs) == 0 {
			return resp, fmt.Errorf("song %d not found", req.ID)
		}
		tracks = songs[:1]
	} else if req.Action == "play_playlist" {
		if tracks, playlist, err = a.automationPlaylist(req); err != nil {
			return resp, err
		}
	}
	var capture, uiWin *mygo.Window
	err = errors.New("Rhine event loop has stopped")
	mygo.RunOnMain(func() {
		switch req.Action {
		case "hello":
			resp.Protocol = automationProtocol
			exe, _ := os.Executable()
			resp.App = &automationApp{Name: mygo.App.Name(), Version: mygo.App.Version(), PID: os.Getpid(), Exe: exe,
				Actions: automationActions, Pages: automationPageNames()}
			err = nil
		case "state":
			err = nil
		case "play_playlist":
			a.playList(tracks, automationBoolArg(req.Args, "shuffle"))
			err = nil
		case "play_song":
			a.pl.PlayNow(tracks[0])
			err = nil
		case "search":
			err = nil
		case "capture":
			// Drawn off the main thread (below), out of sight too.
			capture, err = a.automationWindow(req.Window)
			return
		case "ui":
			// The input itself goes off the main thread (below): it waits
			// between presses, moves and releases for frames to draw.
			uiWin, err = a.automationWindow(req.Window)
			return
		default:
			automationDriving.Add(1)
			err = a.automationAction(req)
			automationDriving.Add(-1)
		}
		if err == nil {
			state := a.automationState()
			state.SearchResults, state.Playlist = found, playlist
			resp.State = &state
		}
	})
	if uiWin != nil && err == nil {
		var result mygo.AutomationResult
		automationDriving.Add(1)
		result, err = uiWin.Automate(req.UI)
		automationDriving.Add(-1)
		resp.UI = &result
		if err == nil && req.UI.Action != "inspect" {
			mygo.RunOnMain(func() {
				state := a.automationState()
				resp.State = &state
			})
		}
	}
	if capture != nil && err == nil {
		resp.PNG, err = capture.AutomationCapture()
	}
	return
}

func (a *app) automationWindow(name string) (*mygo.Window, error) {
	var w *mygo.Window
	switch name {
	case "", "main":
		w = a.win
	case "mini":
		if a.notch != nil && a.mini.present() {
			w = a.notch.win
		}
	case "lyrics":
		w = a.deskWin
	default:
		return nil, fmt.Errorf("unknown window %q", name)
	}
	if w == nil || w.IsDestroyed() {
		return nil, fmt.Errorf("window %q is not open", name)
	}
	return w, nil
}

// A background heart needs a signed-in account and a NetEase ID to
// check against the caller's track, even for a song played from disk.
func (a *app) automationCanLike(tr *netease.Track) bool {
	return a.profile != nil && tr != nil && tr.ID > 0
}

func (a *app) automationAction(req automationRequest) error {
	switch req.Action {
	case "navigate":
		r, err := automationRoute(req.Page, req.ID, req.Query)
		if err != nil {
			return err
		}
		a.settingsOpen = false
		if r.page == pageSearch {
			a.search(r.query)
		} else {
			a.open(r)
		}
	case "back":
		a.back()
	case "forward":
		a.goForward()
	case "open_settings":
		a.openSettings()
	case "close_settings":
		a.settingsOpen = false
	case "open_now_playing", "open_queue":
		if a.pl.Current() == nil {
			return errors.New("load a track before opening Now Playing")
		}
		a.settingsOpen = false
		a.nowPlaying = true
		if req.Action == "open_queue" {
			a.npPane = paneQueue
		}
	case "open_song_recognition":
		if !recognition.Available {
			return errors.New("song recognition is only on Windows")
		}
		a.settingsOpen = false
		a.openSongRecognition()
	case "close_song_recognition":
		a.closeSongRecognition()
	case "close_now_playing":
		a.nowPlaying = false
	case "open_mini":
		a.showMini()
	case "close_mini":
		a.closeMini()
	case "set_desktop_lyrics":
		if req.Enabled == nil {
			return errors.New("set_desktop_lyrics requires enabled")
		}
		if a.settings.DeskLyrics != *req.Enabled {
			a.toggleDeskLyrics()
		}
	case "pause", "resume":
		if a.pl.Current() == nil {
			return errors.New("there is no current track")
		}
		if a.pl.Playing() != (req.Action == "resume") {
			a.pl.TogglePlay()
		}
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "set_liked":
		tr := a.pl.Current()
		if req.Enabled == nil || req.ID <= 0 {
			return errors.New("set_liked requires enabled and the current track's positive id")
		}
		if !a.automationCanLike(tr) {
			return errors.New("set_liked needs a signed-in account and a current NetEase track")
		}
		if req.ID != tr.ID {
			return errors.New("set_liked id does not match the current track")
		}
		if a.isLiked(tr) != *req.Enabled {
			a.toggleLike(tr)
		}
	case "set_play_mode":
		name, _ := req.Args["mode"].(string)
		mode := slices.Index(automationPlayModes[:], name)
		if mode < 0 {
			return errors.New("set_play_mode requires args.mode: order, loop, one or shuffle")
		}
		a.pl.SetMode(player.PlayMode(mode))
	case "play_queue_item":
		if req.Index == nil || *req.Index < 0 || *req.Index >= len(a.pl.Queue()) {
			return errors.New("queue index is outside the current queue")
		}
		a.pl.Jump(*req.Index)
	case "seek":
		if req.PositionMS == nil || *req.PositionMS < 0 || *req.PositionMS > a.pl.Duration().Milliseconds() || !a.pl.Ready() {
			return errors.New("seek requires a ready track and a position_ms inside it")
		}
		a.pl.Seek(time.Duration(*req.PositionMS) * time.Millisecond)
	case "set_volume":
		if req.Volume == nil || math.IsNaN(*req.Volume) || *req.Volume < 0 || *req.Volume > 1 {
			return errors.New("volume must be from 0 through 1")
		}
		a.nudgeVolume(*req.Volume - a.volume)
	case "show", "hide", "minimize", "restore", "resize":
		w, err := a.automationWindow(req.Window)
		if err != nil {
			return err
		}
		switch req.Action {
		case "show", "restore":
			if req.Focus {
				w.Restore()
				w.Show()
				w.Focus()
			} else {
				// Restored from the tray or the taskbar without taking the
				// listener's keyboard or coming to the front.
				w.ShowInactive()
			}
		case "hide":
			w.Hide()
		case "minimize":
			w.Minimize()
		case "resize":
			if req.Width < 1 || req.Width > 3840 || req.Height < 1 || req.Height > 2160 {
				return errors.New("resize requires width 1–3840 and height 1–2160 in DIPs")
			}
			w.SetContentSize(req.Width, req.Height)
		}
	default:
		return fmt.Errorf("unknown application action %q; this Rhine has: %s", req.Action, automationActionNames())
	}
	a.syncThumbs()
	a.redraw()
	return nil
}

func automationRoute(page string, id int64, query string) (route, error) {
	for i, name := range automationPages {
		if name == "" || name != page {
			continue
		}
		r := route{page: pageKind(i)}
		switch r.page {
		case pagePlaylist, pageAlbum, pageArtist, pageUser, pagePodcast:
			if id <= 0 {
				return route{}, errors.New("this page requires a positive ID")
			}
			r.id = id
		case pageSearch:
			if query = strings.TrimSpace(query); query == "" || len(query) > 512 {
				return route{}, errors.New("search requires a query up to 512 UTF-8 bytes")
			}
			r.query = query
		}
		return r, nil
	}
	return route{}, fmt.Errorf("unknown Rhine page %q", page)
}

func describeAutomationTrack(tr netease.Track) automationTrack {
	var artists []string
	for _, artist := range tr.Artists {
		artists = append(artists, artist.Name)
	}
	return automationTrack{ID: tr.ID, Name: tr.Name, Artist: strings.Join(artists, " / "), Duration: tr.Duration, Local: tr.LocalPath != ""}
}

func (a *app) automationState() automationState {
	page := "unknown"
	if a.route.page >= 0 && int(a.route.page) < len(automationPages) {
		page = automationPages[a.route.page]
	}
	queue := a.pl.Queue()
	out := automationState{
		Page: page, PageID: a.route.id, Search: a.route.query, NowPlaying: a.nowPlaying,
		NowPlayingCalm: a.nowPlaying && a.more.npCalm.calm,
		Settings:       a.settingsOpen, QueueOpen: a.nowPlaying && a.npPane == paneQueue, SignedIn: a.profile != nil,
		SongRecognition: a.songRecognition.open, Recognizing: a.songRecognition.cancel != nil,
		Playing: a.pl.Playing(), Loading: a.pl.Loading(), Ready: a.pl.Ready(),
		PlayMode:   automationPlayModes[a.pl.Mode()],
		PositionMS: a.pl.Position().Milliseconds(), DurationMS: a.pl.Duration().Milliseconds(),
		Volume: a.volume, PlaybackError: a.pl.Err(), QueueCount: len(queue), Queue: make([]automationTrack, 0, min(len(queue), 100)),
	}
	if a.profile != nil {
		out.User, out.UserID = a.profile.Nickname, a.profile.UserID
	}
	if f, open := audio.OutputFormat(); open {
		out.Output = &automationOutput{Rate: f.Rate, Bits: f.Bits, Float: f.Float, Channels: f.Channels, Exclusive: f.Exclusive}
		if f.Shared != nil {
			out.Output.Shared = f.Shared.Error()
		}
	}
	if track := a.pl.Current(); track != nil {
		current := describeAutomationTrack(*track)
		out.Track = &current
		out.CanLike = a.automationCanLike(track)
		out.Liked = out.CanLike && a.isLiked(track)
	}
	for _, track := range queue[:min(len(queue), 100)] {
		out.Queue = append(out.Queue, describeAutomationTrack(track))
	}
	for _, name := range []string{"main", "mini", "lyrics"} {
		if w, err := a.automationWindow(name); err == nil {
			x, y := w.AutomationSize()
			out.Windows = append(out.Windows, automationWindow{Name: name, Title: w.Title(), Width: x, Height: y, Visible: w.IsVisible(), Minimized: w.IsMinimized()})
		}
	}
	return out
}

func automationSearchArgs(query string, args map[string]any) (string, int, error) {
	q := strings.TrimSpace(query)
	if q == "" || len(q) > 512 {
		return "", 0, errors.New("search requires a query up to 512 UTF-8 bytes")
	}
	limit := 10
	if args != nil {
		switch v := args["limit"].(type) {
		case float64:
			if v > 0 {
				limit = int(v)
			}
		case int:
			if v > 0 {
				limit = v
			}
		}
	}
	if limit > 30 {
		limit = 30
	}
	return q, limit, nil
}

func automationBoolArg(args map[string]any, key string) bool {
	if args == nil {
		return false
	}
	v, _ := args[key].(bool)
	return v
}

// automationPlaylist fetches the playlist play_playlist names: by id, or
// by a query that names one of the user's own or saved playlists. A query
// that names none of them, or several, plays nothing: the error lists
// playlists to pass back by id, so a stranger's playlist never replaces
// the queue on a guess.
func (a *app) automationPlaylist(req automationRequest) ([]netease.Track, string, error) {
	id := req.ID
	if id <= 0 {
		q := strings.TrimSpace(req.Query)
		if q == "" || len(q) > 512 {
			return nil, "", errors.New("play_playlist requires a positive id or a query up to 512 UTF-8 bytes")
		}
		var uid int64
		var lists []netease.Playlist
		mygo.RunOnMain(func() {
			if a.profile != nil {
				uid = a.profile.UserID
			}
			lists = append(append(lists, a.mine...), a.saved...)
		})
		if len(lists) == 0 && uid > 0 {
			if made, saved, err := netease.UserPlaylists(uid); err == nil {
				lists = append(append(lists, made...), saved...)
			}
		}
		matches := matchUserPlaylists(lists, q)
		if len(matches) != 1 {
			if len(matches) == 0 {
				sr, err := netease.SearchPage(q, netease.SearchPlaylists, 5, 0)
				if err != nil {
					return nil, "", fmt.Errorf("playlist search failed: %w", err)
				}
				matches = sr.Playlists
			}
			if len(matches) == 0 {
				return nil, "", fmt.Errorf("no playlists found for %q", q)
			}
			var names []string
			for _, pl := range matches[:min(len(matches), 8)] {
				names = append(names, fmt.Sprintf("%d %q", pl.ID, pl.Name))
			}
			return nil, "", fmt.Errorf("%q names no single playlist of the user's; pass one of these as id: %s", q, strings.Join(names, ", "))
		}
		id = matches[0].ID
	}
	detail, err := netease.PlaylistDetail(id)
	if err != nil {
		return nil, "", fmt.Errorf("playlist lookup failed: %w", err)
	}
	if len(detail.Tracks) == 0 {
		return nil, "", fmt.Errorf("playlist %d has no tracks", id)
	}
	return detail.Tracks, detail.Name, nil
}

// matchUserPlaylists returns the playlists named query, ignoring case, or
// if none is, those whose names hold it.
func matchUserPlaylists(lists []netease.Playlist, query string) []netease.Playlist {
	var exact, partial []netease.Playlist
	ql := strings.ToLower(query)
	for _, pl := range lists {
		switch {
		case strings.EqualFold(pl.Name, query):
			exact = append(exact, pl)
		case strings.Contains(strings.ToLower(pl.Name), ql):
			partial = append(partial, pl)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}
