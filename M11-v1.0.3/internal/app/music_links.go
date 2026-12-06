package app

import (
	"context"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/musiclink"
	"netease-music-mygo/internal/netease"
)

const linkFocusDelay = 150 * time.Millisecond
const linkCapsuleDuration = 5500 * time.Millisecond

// linkDetection belongs to the main window. A sequence identifies a copy
// event, even when the listener copies exactly the same text again.
type linkDetection struct {
	resolver    *musiclink.Resolver
	foreground  bool
	searchIcon  ui.Handle
	flight      linkCoverFlight
	focusTimer  *time.Timer
	focusTicket uint64
	readPending bool
	readAgain   bool
	seen        uint32
	revision    uint64
	autoCancel  context.CancelFunc
	searchRev   uint64
	searchStop  context.CancelFunc
	preview     *musiclink.Result
	capsule     linkCapsule
}

type linkCapsule struct {
	shown       bool
	since       time.Time
	paused      time.Time
	pauseTime   time.Duration
	adding      bool
	actionsOpen bool
}

func (s *linkDetection) accept(sequence uint32, internal bool) bool {
	if sequence == 0 || sequence == s.seen {
		return false
	}
	s.seen = sequence
	return !internal
}

func (s *linkDetection) cancelFocus() {
	s.focusTicket++
	s.readAgain = false
	if s.focusTimer != nil {
		s.focusTimer.Stop()
		s.focusTimer = nil
	}
}

func (s *linkDetection) clear() {
	s.revision++
	if s.autoCancel != nil {
		s.autoCancel()
		s.autoCancel = nil
	}
	s.preview = nil
	s.flight = linkCoverFlight{}
	s.capsule = linkCapsule{}
}

func (s *linkDetection) stopSearch() {
	s.searchRev++
	if s.searchStop != nil {
		s.searchStop()
		s.searchStop = nil
	}
}

// Set from the unified app clipboard writer. MyGo's editable text controls
// also write natively and are covered by the owning process check on Windows.
var linkClipboardWrite struct {
	sequence uint32
	hash     [sha256.Size]byte
}

func (a *app) clipboardLinkFocused() {
	a.musicLinks.foreground = true
	if !clipboardLinkSupported || !a.settings.ClipboardMusicLinks || a.quitting || a.win == nil || a.loginRestoring {
		return
	}
	s := &a.musicLinks
	if s.capsule.shown && clipboardSequence() != s.seen {
		s.clear()
	}
	s.cancelFocus()
	ticket := s.focusTicket
	s.focusTimer = time.AfterFunc(linkFocusDelay, func() {
		a.win.Update(func() {
			if ticket != s.focusTicket {
				return
			}
			s.focusTimer = nil
			a.checkClipboardLink()
		})
	})
}

func (a *app) clipboardLinkBlurred() {
	a.musicLinks.foreground = false
	a.musicLinks.flight = linkCoverFlight{}
	a.musicLinks.cancelFocus()
}

func (a *app) clipboardLinkForeground() bool {
	return a.win != nil && !a.quitting && a.settings.ClipboardMusicLinks && a.win.IsFocused() && !a.win.IsMinimized() && a.win.IsVisible()
}

func (a *app) checkClipboardLink() {
	if !a.clipboardLinkForeground() {
		return
	}
	s := &a.musicLinks
	sequence := clipboardSequence()
	if sequence == 0 || sequence == s.seen {
		return
	}
	if clipboardOwnedByRhine() {
		s.accept(sequence, true)
		s.clear()
		a.win.Invalidate()
		return
	}
	if s.readPending {
		s.readAgain = true
		return
	}
	s.readPending = true
	hwnd := a.win.NativeHandle()
	go func() {
		text, readSequence := readLinkClipboard(hwnd, sequence)
		var hash [sha256.Size]byte
		if text != "" {
			hash = sha256.Sum256([]byte(text))
		}
		link, found := musiclink.Find(text)
		a.win.Update(func() {
			s.readPending = false
			if s.readAgain {
				s.readAgain = false
				defer a.checkClipboardLink()
			}
			if readSequence == 0 || !a.clipboardLinkForeground() || clipboardSequence() != readSequence {
				return
			}
			internal := readSequence == linkClipboardWrite.sequence && hash == linkClipboardWrite.hash
			if !s.accept(readSequence, internal) {
				return
			}
			s.clear()
			a.win.Invalidate()
			if found {
				a.resolveMusicLink(link, false)
			}
		})
	}()
}

func (a *app) resolveMusicLink(link musiclink.Link, manual bool) {
	s := &a.musicLinks
	if s.resolver == nil {
		s.resolver = musiclink.NewResolver()
	}
	resolver := s.resolver
	account := a.accountScope.Current()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	revision := s.revision
	if manual {
		s.stopSearch()
		s.searchStop = cancel
		revision = s.searchRev
		a.dismissSuggestions()
		a.say("正在识别音乐链接", "")
	} else {
		s.autoCancel = cancel
	}
	routeAt, queryAt := a.route, a.query
	go func() {
		defer cancel()
		result, err := resolver.Resolve(ctx, link, uint64(account))
		a.post(func() {
			if a.quitting || account != a.accountScope.Current() {
				return
			}
			if manual {
				if revision == s.searchRev {
					s.searchStop = nil
					if routeAt == a.route && queryAt == a.query {
						a.musicLinkSearchAnswered(result, err)
					}
				}
				return
			}
			if revision != s.revision || !a.settings.ClipboardMusicLinks {
				return
			}
			s.autoCancel = nil
			if err == nil && clipboardSequence() == s.seen {
				s.preview = &result
				s.capsule = linkCapsule{shown: true}
			}
		})
	}()
}

func (a *app) musicLinkSearchAnswered(result musiclink.Result, err error) {
	if err != nil {
		a.say("没能识别这条音乐链接", "请检查链接或网络")
		return
	}
	a.viewMusicLink(result)
}

func (a *app) viewMusicLink(result musiclink.Result) {
	a.musicLinks.clear()
	query := result.Song.Query()
	if result.Exact.ID == 0 {
		if !result.Found {
			a.say("Rhine 暂未找到对应音源", "可查看搜索结果")
		}
		a.dismissSuggestions()
		r := route{page: pageSearch, query: query, kind: netease.SearchSongs}
		if a.route == r {
			a.nowPlaying = false
			a.loadSearch(r, true)
		} else {
			a.open(r)
		}
		return
	}
	r := route{page: pageSearch, query: result.Exact.Name, kind: netease.SearchSongs, id: result.Exact.ID}
	a.putLinkedTrack(r, result.Exact)
	a.dismissSuggestions()
	a.open(r)
}

func (a *app) putLinkedTrack(r route, track netease.Track) {
	if a.searches == nil {
		a.searches = make(map[route]*searchData)
	}
	a.searches[r] = &searchData{
		res:  netease.SearchResult{Songs: []netease.Track{track}, Total: 1},
		page: paged{loaded: true},
	}
}

func linkCredit(song musiclink.Song) string {
	if len(song.Artists) == 0 {
		return string(song.Link.Platform)
	}
	return strings.Join(song.Artists, " / ") + " · " + string(song.Link.Platform)
}
