package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

type homeRecommendation struct {
	ID          string
	Key         string
	Title       string
	Description string
	Cover       string
	Category    string
	Creator     string
	Album       bool
	Tracks      []music.Track
}

type recentlyPlayedPlaylist struct {
	Playlist music.Playlist
	At       time.Time
}

var radarNames = [6]string{"私人雷达", "时光雷达", "乐迷雷达", "新歌雷达", "宝藏雷达", "神秘雷达"}

func radarKind(title string) int {
	for i, name := range radarNames {
		if strings.Contains(title, name) {
			return i
		}
	}
	return -1
}

func (a *app) loadHome() {
	a.homeAt = time.Now()
	a.loadStyle()
	a.loadHomeDaily()
	a.loadHomeModes()
	a.loadHomeRecommendations()
	a.loadHomeRecent()
	a.loadHomeFeatured()
	a.loadHomeChartCatalog()
	a.filteredPlaylists = [len(playlistFilters)]*playlistBrowseData{}
}

func (a *app) loadHomeFeatured() {
	if a.homeLoading {
		return
	}
	a.homeLoading, a.homeErr = true, ""
	gen := a.accountScope.Current()
	go func() {
		featured, err := discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.Featured(ctx, 30)
		})
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			a.homeLoading = false
			if err != nil {
				a.homeErr = "推荐歌单加载失败"
				return
			}
			a.featured = featured
		})
	}()
}

func (a *app) loadHomeChartCatalog() {
	s := &a.homeRank
	if s.catalogLoading {
		return
	}
	s.catalogLoading, s.err = true, ""
	gen := a.accountScope.Current()
	go func() {
		charts, err := discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.Charts(ctx)
		})
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			s.catalogLoading = false
			if err != nil {
				s.err = "榜单加载失败"
				return
			}
			a.charts = charts
			a.loadHomeRank(s.id, true)
		})
	}()
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

type homeSection[T any] struct {
	items   []T
	loading bool
	err     string
}

type homeSectionState struct {
	guestScoreAt        time.Time
	admission           homeAdmission
	dailyLoading        bool
	dailyErr            string
	modes               homeSection[homeRecommendation]
	radarDay            string

	discoveryPlayback                            discoveryPlaybackState
	radarSwitchAt, radarEntered                  time.Time
	radarNext                                    int
	radarNextFocus                               bool
	radarSelection                               int
	radarBars                                    barState
	radarFocus                                   bool
	recommendations                              homeSection[homeRecommendation]
	recommendationPick, recommendationText       int
	recommendationPrevious                       int
	recommendationChanged                        time.Time
	recommendationNextAt, recommendationPausedAt time.Time
	recommendationIdleCheckAt                    time.Time
	recommendationIdle                           bool
	recommendationForward                        bool
	recommendationHover                          int // one-based; zero means no pending hover
	recommendationHoverAt                        time.Time
	recommendationScrollPointer                  ui.Point
	recommendationHoverBlocked                   bool
	recommendationCueAt                          time.Time
	recommendationPaper, rankPaper               homeTicketPaths
	recent                                       homeSection[recentlyPlayedPlaylist]
	modeScroll, recentScroll                     ui.ScrollState
	modeHover                                    string
	modeRevealed                                 string
	modeKeyboard                                 string
	modeHoverAt                                  time.Time
	modeRevealAt                                 time.Time
	modeBounds                                   map[string]ui.Rect
	modeActivated                                bool
	modeRestX                                    float32
	modeShifted                                  bool
	backdropCurrent, backdropPrevious            *artwork
	backdropChanged                              time.Time
	dailyTitle, fmTitle                          homeCopyTransition
	weekly                                       homeWeeklyState
	fmLevels                                     [30]float32
	fmPaintAt                                    time.Time
	fmSeek                                       scrubState
	fmWaveStart                                  time.Time
	fmWaveEngaged                                bool
	fmNext                                       homeFMNextNudge
}

const (
	fmNextPush   = 200 * time.Millisecond
	fmNextReturn = 250 * time.Millisecond
)

type homeFMNextNudge struct {
	hovered bool
	start   time.Time
	from    float32
}

func (n *homeFMNextNudge) offset(now time.Time) float32 {
	if n.start.IsZero() {
		return 0
	}
	elapsed := now.Sub(n.start)
	if elapsed < fmNextPush {
		return n.from + (3-n.from)*ui.EaseOut(float32(elapsed)/float32(fmNextPush))
	}
	return 3 * (1 - ui.EaseOut(min(1, float32(elapsed-fmNextPush)/float32(fmNextReturn))))
}

func (n *homeFMNextNudge) frame(c *ui.Context, hovered, reduced bool) float32 {
	if reduced {
		*n = homeFMNextNudge{hovered: hovered}
		return 0
	}
	now := c.Now()
	if hovered && !n.hovered {
		n.from, n.start = n.offset(now), now
	}
	n.hovered = hovered
	if n.start.IsZero() || now.Sub(n.start) >= fmNextPush+fmNextReturn {
		n.start = time.Time{}
		return 0
	}
	c.AnimationFrame()
	return n.offset(now)
}

type homeCopy struct {
	key             string
	title, subtitle string
	index           int
	duration        time.Duration
}

type homeCopyTransition struct {
	current, target homeCopy
	start           time.Time
	fromOpacity     float32
	fromOffset      float32
}

var homeCopyEase = ui.CubicBezier(.22, .8, .24, 1)

func (s *homeCopyTransition) offset(now time.Time, hold time.Duration) float32 {
	if s.start.IsZero() {
		return 0
	}
	at := now.Sub(s.start)
	if at < 220*time.Millisecond {
		return s.fromOffset + (1-s.fromOffset)*homeCopyEase(float32(at)/float32(220*time.Millisecond))
	}
	if at < 220*time.Millisecond+hold {
		return 1
	}
	return 1 - homeCopyEase(min(1, float32(at-220*time.Millisecond-hold)/float32(220*time.Millisecond)))
}

// Rhine: swap the copy while it is invisible. FM holds for another 40 ms.
func (s *homeCopyTransition) frame(c *ui.Context, next homeCopy, reduced bool, hold time.Duration) (homeCopy, float32) {
	const fade = 220 * time.Millisecond
	now := c.Now()
	if reduced || s.current.title == "" {
		*s = homeCopyTransition{current: next, target: next}
		return next, 1
	}
	if next.key != s.target.key {
		previousOpacity := s.fromOpacity
		s.fromOpacity = 1
		s.fromOffset = s.offset(now, hold)
		if !s.start.IsZero() {
			at := now.Sub(s.start)
			switch {
			case at < fade:
				s.fromOpacity = previousOpacity * (1 - float32(at)/float32(fade))
			case at < fade+hold:
				s.fromOpacity = 0
			default:
				s.fromOpacity = min(1, float32(at-fade-hold)/float32(fade))
			}
		}
		s.target = next
		s.start = now
	} else {
		s.target = next
		if s.start.IsZero() {
			s.current = next
		}
	}
	if s.start.IsZero() {
		return s.current, 1
	}
	at := now.Sub(s.start)
	if at >= 2*fade+hold {
		s.current, s.start = s.target, time.Time{}
		return s.current, 1
	}
	// Follow the display's refresh cycle during the transition. A fixed 120 Hz
	// timer can miss a 120 Hz presentation deadline and stutter at half rate.
	c.Invalidate()
	if at < fade {
		return s.current, s.fromOpacity * (1 - float32(at)/float32(fade))
	}
	if at < fade+hold {
		return s.current, 0
	}
	s.current = s.target
	return s.current, float32(at-fade-hold) / float32(fade)
}

// The personalized endpoint also serves guests, so its existing cards
// and results cannot stay visible across a switch.
func (a *app) resetHomeForAccount() {
	a.homeSections = homeSectionState{}
	a.homeRank = homeRankState{}
	a.homeLoading, a.homeErr = false, ""
	a.daily, a.recPlaylists, a.featured = nil, nil, nil
	a.dailyHistory = dailyHistoryState{}
}

var homeDailySongs = func() ([]music.Track, error) {
	d := accountExtensions().Discover
	if d == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	songs, err := d.Daily(ctx)
	music.FromSource(accountSource, songs)
	return songs, err
}

func (a *app) loadHomeDaily() {
	s := &a.homeSections
	if s.dailyLoading {
		return
	}
	s.dailyLoading, s.dailyErr = true, ""
	gen := a.accountScope.Current()
	fetch := homeDailySongs
	go func() {
		songs, err := fetch()
		a.post(func() { a.homeDailyAnswered(gen, songs, err) })
	}()
}

func (a *app) homeDailyAnswered(gen accountscope.Token, songs []music.Track, err error) {
	if gen != a.accountScope.Current() {
		return
	}
	s := &a.homeSections
	s.dailyLoading = false
	if err != nil {
		s.dailyErr = "每日推荐加载失败"
		return
	}
	a.daily = songs
}

func readHomeSection[T any](a *app, section *homeSection[T], fetch func() ([]T, error), failure string) {
	if a.profile == nil || section.loading {
		return
	}
	section.loading, section.err = true, ""
	gen := a.accountScope.Current()
	go func() {
		items, err := fetch()
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			section.loading = false
			if err != nil {
				section.err = failure
				return
			}
			section.items = items
		})
	}()
}

func (a *app) loadHomeModes() {
	s := &a.homeSections
	day := time.Now().Format("2006-01-02")
	if s.radarDay == day && len(s.modes.items) > 0 {
		return
	}
	if a.profile == nil || s.modes.loading {
		return
	}
	s.modes.loading, s.modes.err = true, ""
	gen := a.accountScope.Current()
	go func() {
		lists, err := discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.Recommended(ctx)
		})
		var items []homeRecommendation
		for _, pl := range lists {
			if pl.ID != "" && radarKind(pl.Name) >= 0 {
				items = append(items, homeRecommendation{
					ID: pl.ID, Key: "radar:" + pl.ID, Title: pl.Name, Cover: pl.ImageURL,
					Category: "音乐雷达", Creator: pl.Owner,
				})
			}
		}
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			s.modes.loading = false
			if err != nil {
				s.modes.err = "雷达暂不可用，请重新读取"
				return
			}
			s.modes.items, s.radarDay = items, day
		})
	}()
}

func (a *app) loadHomeRecent() {
	readHomeSection(a, &a.homeSections.recent, func() ([]recentlyPlayedPlaylist, error) {
		return nil, nil
	}, "最近播放加载失败")
}

func (a *app) openHomeRecommendation(entry homeRecommendation, play bool) {
	if radarKind(entry.Title) >= 0 && !play {
		a.open(route{page: pagePlaylist, ref: accountRef(entry.ID)})
		return
	}
	if entry.Album {
		if play {
			a.playHomeAlbum(entry.ID)
		} else {
			a.open(route{page: pageAlbum, ref: accountRef(entry.ID)})
		}
		return
	}
	if len(entry.Tracks) > 0 {
		if play {
			a.playRecommendationQueue(entry, firstPlayable(entry.Tracks))
			return
		}
		a.open(route{page: pageHomeMix, query: entry.Key})
		return
	}
	if play {
		a.loadPlaylist(accountRef(entry.ID), true)
	} else {
		a.open(route{page: pagePlaylist, ref: accountRef(entry.ID)})
	}
}

func (a *app) homeMixPage(c *ui.Context) {
	for _, item := range slices.Concat(a.homeSections.recommendations.items, a.homeSections.modes.items) {
		if a.route.query != item.Key {
			continue
		}
		a.toolRows(c, item.Tracks, false, func(c *ui.Context) {
			a.heading(c, item.Title, item.Category)
			if pillButton(c.Key("play"), iconPlay, "播放全部", a.pal.accent, a.pal.onAccent).Clicked() {
				a.pl.PlayQueue(item.Tracks, firstPlayable(item.Tracks))
			}
		})
		return
	}
	a.centered(c, "这组推荐已更新", func() { a.open(route{page: pageHome}) })
}

func (a *app) playHomeAlbum(id string) {
	ref := accountRef(id)
	if data := a.albums[ref]; data != nil && data.album != nil {
		songs := data.album.Tracks
		a.pl.PlayQueue(songs, firstPlayable(songs))
		return
	}
	req := a.requestPlay()
	go func() {
		album, err := sourceAlbum(ref)
		a.post(func() {
			if !a.acceptPlay(req) {
				return
			}
			if err != nil || album == nil || len(album.Tracks) == 0 {
				a.toast = "专辑暂时无法播放"
				return
			}
			a.albums[ref] = &albumData{album: album}
			a.pl.PlayQueue(album.Tracks, firstPlayable(album.Tracks))
		})
	}()
}
