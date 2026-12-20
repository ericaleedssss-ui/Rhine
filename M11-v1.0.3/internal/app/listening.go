package app

import (
	"context"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

type listeningCount struct {
	ShowEntrance    bool
	OnlineUserCnt   int64
	OnlineUserStr   string
	IntervalSeconds int
}

type listeningReason struct {
	Reason    string
	Highlight string
}

type listeningUser struct {
	User    music.User
	Reasons []listeningReason
}

type listeningPage struct {
	CurrentUser *listeningUser
	Users       []listeningUser
	NextPage    int
	HasMore     bool
}

var fetchListeningCount = func(context.Context, string) (listeningCount, error) {
	return listeningCount{}, music.ErrUnsupported
}
var fetchListeners = func(context.Context, string, int) (listeningPage, error) {
	return listeningPage{}, music.ErrUnsupported
}

const (
	listeningReturnLand   = 970 * time.Millisecond
	listeningReturnReveal = 420 * time.Millisecond
)

// Data, polling and the visual clock are separate: a count response never
// replaces nodes or changes the entrance timeline. All writes run on the UI thread.
type listeningState struct {
	song                               string
	account                            accountscope.Token
	generation                         int
	cancel                             context.CancelFunc
	ctx                                context.Context
	count                              listeningCount
	countOK, counting, loading, loaded bool
	countErr, listErr                  string
	due                                time.Time
	self                               *listeningUser
	users                              []listeningUser
	seen                               map[string]bool
	next                               int
	hasMore                            bool
	offset                             int
	nodes                              []listeningUser
	active, closing, quiet, tab        bool
	returnPane, targetPane             int
	start, closeAt, batchAt            time.Time
	batchPending                       bool
	nodeAt                             time.Time
	source                             ui.Rect
	quietSlot                          ui.Rect
	entryCalm                          float32
	entrySource                        ui.Point
	entrySourceOK                      bool
	dot, center                        ui.Point
	pane                               ui.Rect
	clock                              time.Time
	last                               time.Time
	suspended                          bool
	spin                               [3]float64
	hovered                            int
	nodePositions                      map[string]ui.Point
	pan                                ui.Point
	dragging                           bool
	ripples                            []listeningRipple
	pointer                            ui.Point
	pointerIn                          bool
	pointerAt                          time.Time
}

type listeningRipple struct {
	at       time.Time
	point    ui.Point
	strength float32
}

// A short lived local impulse curves independently of the cursor after emission.
func (s *listeningState) disturbance(pos ui.Point, id string, now time.Time) ui.Point {
	var out ui.Point
	for _, r := range s.ripples {
		age := now.Sub(r.at).Seconds()
		dx, dy := float64(pos.X-r.point.X), float64(pos.Y-r.point.Y)
		distance := math.Hypot(dx, dy)
		t := age - distance/850
		if t < 0 || t > 2.4 || distance > 260 {
			continue
		}
		phase := float64(uint64(neteaseNum(id))*2654435761%1000) / 1000 * math.Pi * 2
		envelope := math.Sin(math.Min(t/.18, 1)*math.Pi/2) * math.Exp(-t*2.7) * (1 - distance/260) * float64(r.strength)
		angle := math.Atan2(dy, dx) + .65*math.Sin(t*3+phase)
		out.X += float32(math.Cos(angle) * envelope * 13)
		out.Y += float32(math.Sin(angle) * envelope * 10)
	}
	out.X = max(-20, min(20, out.X))
	out.Y = max(-16, min(16, out.Y))
	return out
}

func (s *listeningState) tick(now time.Time, moving bool) time.Time {
	if s.clock.IsZero() {
		s.clock = now
	}
	if !s.last.IsZero() && !s.suspended {
		dt := now.Sub(s.last)
		s.clock = s.clock.Add(dt)
		if moving && !s.dragging {
			for i := range s.spin {
				if s.hovered != i {
					s.spin[i] += dt.Seconds()
				}
			}
		}
	}
	s.last = now
	return s.clock
}

func (a *app) listeningSuspend(paused bool) {
	s := &a.more.listening
	s.suspended = paused
	s.last = time.Time{}
	if paused {
		if s.cancel != nil {
			s.cancel()
			s.cancel = nil
		}
		s.generation++
		s.counting = false
		s.loading = false
	} else if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) listeningSync(c *ui.Context, tr *music.Track) {
	s := &a.more.listening
	if s.song != tr.ID || s.account != a.accountScope.Current() {
		if s.cancel != nil {
			s.cancel()
		}
		was := s.active
		gen := s.generation + 1
		*s = listeningState{song: tr.ID, account: a.accountScope.Current(), generation: gen, hovered: -1, suspended: s.suspended}
		if was || a.npPane == paneListening {
			a.npPane = a.lyricsPaneChosen()
		}
	}
	now := s.tick(c.Now(), s.active && !s.closing)
	if s.suspended || !a.nowPlaying || tr.ID == "" || tr.IsEpisode() {
		return
	}
	if s.ctx == nil || s.cancel == nil {
		s.ctx, s.cancel = context.WithCancel(context.Background())
	}
	if a.profile != nil && !s.counting && (s.due.IsZero() || !now.Before(s.due)) {
		a.listeningCount()
	}
	if !s.due.IsZero() && now.Before(s.due) {
		c.After(s.due.Sub(now))
	}
	if a.profile != nil && s.active && !s.loaded && !s.loading && s.listErr == "" {
		a.listeningLoad()
	}
	if s.self == nil && a.profile != nil {
		var u listeningUser
		u.User.ID = a.profile.ID
		u.User.Name = a.profile.Name
		u.User.ImageURL = a.profile.ImageURL
		s.self = &u
	}
	if s.batchPending && now.Sub(s.batchAt) >= 350*time.Millisecond {
		s.batchPending = false
		s.nextBatch()
		s.nodeAt = now.Add(-420 * time.Millisecond)
	}
	returnDuration := 1270 * time.Millisecond
	if !s.tab {
		returnDuration = listeningReturnLand + listeningReturnReveal
	}
	if s.closing && now.Sub(s.closeAt) >= returnDuration {
		s.active, s.closing = false, false
		a.npPane = s.targetPane
		s.hovered = -1
	}
	if s.closing && s.quiet && now.Sub(s.closeAt) >= 330*time.Millisecond {
		a.more.npCalm.moved = c.Now().Add(-npCalmStill - time.Second)
		a.more.npCalm.woke = false
	}
	if s.active && a.motion == motionOff && (s.closing || s.batchPending) {
		c.After(350 * time.Millisecond)
	}
}

func (a *app) listeningCount() {
	s := &a.more.listening
	s.counting = true
	gen, id, ctx := s.generation, s.song, s.ctx
	go func() {
		v, err := fetchListeningCount(ctx, id)
		a.post(func() {
			s := &a.more.listening
			if s.generation != gen || s.song != id || s.account != a.accountScope.Current() {
				return
			}
			s.counting = false
			s.countErr = ""
			interval := 60
			if err != nil {
				s.countErr = err.Error()
			} else {
				s.count = v
				s.countOK = true
				if v.IntervalSeconds > 0 {
					interval = v.IntervalSeconds
				}
			}
			s.due = s.clock.Add(time.Duration(interval) * time.Second)
		})
	}()
}

func (s *listeningState) appendPage(v listeningPage) {
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	if v.CurrentUser != nil {
		s.self = v.CurrentUser
		s.seen[v.CurrentUser.User.ID] = true
	}
	for _, u := range v.Users {
		if u.User.ID != "" && !s.seen[u.User.ID] {
			s.seen[u.User.ID] = true
			s.users = append(s.users, u)
		}
	}
	s.next, s.hasMore = v.NextPage, v.HasMore && v.NextPage > s.next
	s.loaded = true
	if len(s.nodes) == 0 {
		s.nextBatch()
		if s.active && s.clock.Sub(s.nodeAt) > 2*time.Second {
			s.nodeAt = s.clock.Add(-420 * time.Millisecond)
		}
	}
}

func (s *listeningState) nextBatch() {
	s.nodes = nil
	s.nodePositions = nil
	if len(s.users) == 0 {
		return
	}
	for i := 0; i < min(18, len(s.users)); i++ {
		s.nodes = append(s.nodes, s.users[(s.offset+i)%len(s.users)])
	}
	s.offset = (s.offset + len(s.nodes)) % len(s.users)
}

func (a *app) listeningLoad() {
	s := &a.more.listening
	if s.loading || s.ctx == nil {
		return
	}
	s.loading = true
	s.listErr = ""
	gen, id, page, ctx := s.generation, s.song, s.next, s.ctx
	go func() {
		v, err := fetchListeners(ctx, id, page)
		a.post(func() {
			s := &a.more.listening
			if s.generation != gen || s.song != id || s.account != a.accountScope.Current() {
				return
			}
			s.loading = false
			if err != nil {
				s.listErr = err.Error()
				return
			}
			s.appendPage(v)
		})
	}()
}

func (a *app) openListening(source ui.Rect, dot ui.Point, quiet, tab bool, now time.Time) {
	s := &a.more.listening
	if s.active {
		return
	}
	s.active, s.closing, s.quiet, s.tab = true, false, quiet, tab
	s.returnPane, s.targetPane = a.npPane, a.npPane
	s.source, s.dot = source, dot
	s.start = s.tick(now, false)
	s.nodeAt = s.start
	if !tab && quiet {
		s.nodeAt = s.nodeAt.Add(240 * time.Millisecond)
	}
	s.spin = [3]float64{}
	s.pan = ui.Point{}
	s.ripples = nil
	s.pointerIn = false
	s.hovered = -1
	a.npPane = paneListening
	a.more.npCalm.woke = true
}

func (a *app) closeListening(target int) {
	s := &a.more.listening
	if !s.active || s.closing {
		return
	}
	s.closing = true
	s.closeAt = s.clock
	s.targetPane = target
	s.batchPending = false
	s.hovered = -1
}
