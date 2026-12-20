package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

func listeningFixture() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionFull
	a.nowPlaying = true
	a.pl.Cue([]music.Track{fixtureTrack(42, music.Track{Name: "Too Timid", Artists: []music.Artist{{Name: "Holdan Sutton"}}, Duration: 200000})})
	s := &a.more.listening
	s.song = "42"
	s.hovered = -1
	s.countOK = true
	s.count = listeningCount{OnlineUserCnt: 1680, OnlineUserStr: "999+", IntervalSeconds: 60, ShowEntrance: true}
	var page listeningPage
	for i := int64(1); i <= 40; i++ {
		var u listeningUser
		u.User.ID = strconv.FormatInt(i, 10)
		u.User.Name = "听友"
		u.Reasons = []listeningReason{{Reason: "共同关注某位艺人", Highlight: "某位艺人"}}
		page.Users = append(page.Users, u)
	}
	s.appendPage(page)
	return a
}

// Every entry opens the same graph; close restores its pane and quiet origin.
func TestListeningEntriesAndReturn(t *testing.T) {
	for _, origin := range []string{"tab", "chip", "quiet"} {
		t.Run(origin, func(t *testing.T) {
			a := listeningFixture()
			tt := ui.NewTester(func(c *ui.Context) {
				a.listeningSync(c, a.pl.Current())
				if !a.more.listening.active {
					if origin == "tab" {
						a.paneTab(c, paneListening, "在听")
					} else {
						a.listeningEntry(c, origin == "quiet")
					}
				} else {
					ui.Box(c).Fill().Children(func() { a.listeningPane(c, a.pl.Current()) })
				}
			}, 1000, 760)
			tt.Frame()
			tt.Frame()
			label := "查看在听图谱"
			if origin == "tab" {
				label = "在听"
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(3 * time.Second)
			tt.Frame()
			s := &a.more.listening
			if !s.active || a.npPane != paneListening || s.quiet != (origin == "quiet") {
				t.Fatal("entry did not select the graph")
			}
			before := s.nodes[0].User.ID
			if err := tt.Click("换一批"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if s.nodes[0].User.ID == before {
				t.Fatal("batch did not change")
			}
			if err := tt.Click("收起在听"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(1400 * time.Millisecond)
			tt.Frame()
			if s.active || a.npPane != paneLyrics {
				t.Fatal("close did not restore lyrics")
			}
		})
	}
}

// Closing and suspending the graph stop its frame requests and freeze its clock.
func TestListeningFrameLifecycle(t *testing.T) {
	a := listeningFixture()
	tt := ui.NewTester(func(c *ui.Context) {
		a.listeningSync(c, a.pl.Current())
		if a.more.listening.active {
			ui.Box(c).Fill().Children(func() { a.listeningPane(c, a.pl.Current()); a.listeningFlightLayer(c) })
		}
	}, 1000, 760)
	tt.Frame()
	a.openListening(ui.Rect{}, ui.Point{}, false, true, tt.Now())
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("visible graph lost motion")
	}
	a.listeningSuspend(true)
	tt.Frame()
	at := a.more.listening.clock
	tt.Advance(time.Hour)
	tt.Frame()
	if a.more.listening.clock != at || tt.FramePending() {
		t.Fatal("hidden graph continued animation")
	}
	a.listeningSuspend(false)
	tt.Frame()
	a.closeListening(paneLyrics)
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Frame()
	if a.more.listening.active || tt.FramePending() {
		t.Fatal("closed graph requests frames")
	}
}

// Pagination removes duplicate users and keeps count and entrance state intact.
func TestListeningPages(t *testing.T) {
	a := listeningFixture()
	s := &a.more.listening
	s.start = time.Unix(100, 0)
	s.active = true
	var u listeningUser
	u.User.ID = "40"
	s.appendPage(listeningPage{Users: []listeningUser{u, u}, NextPage: 2, HasMore: true})
	if len(s.users) != 40 || s.count.OnlineUserCnt != 1680 || s.start != time.Unix(100, 0) || !s.hasMore {
		t.Fatal("pagination rebuilt graph or duplicated a user")
	}
	now := time.Unix(200, 0)
	s.clock = now
	s.last = now
	s.spin = [3]float64{}
	s.hovered = 1
	s.tick(now.Add(time.Second), true)
	if s.spin != [3]float64{1, 0, 1} {
		t.Fatal("hover did not pause its orbit")
	}
}

// Hover reveals only the inspected listener and pauses its orbit; depth returns on leave.
func TestListeningHoverAndDepth(t *testing.T) {
	a := listeningFixture()
	// A filled bitmap exposes offsets hidden by the transparent fallback icon.
	pic := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			pic.SetRGBA(x, y, color.RGBA{R: 240, G: 180, B: 90, A: 255})
		}
	}
	for i := range a.more.listening.nodes {
		u := &a.more.listening.nodes[i]
		u.User.ImageURL = "test://listening-avatar"
		oi := 0
		if i >= 10 {
			oi = 2
		} else if i >= 4 {
			oi = 1
		}
		seed := float64(uint64(neteaseNum(u.User.ID))*2654435761%10000) / 10000
		size := [3]float32{76, 62, 50}[oi] * float32(.82+.33*seed)
		a.art.add(music.SizedImage(u.User.ImageURL, int(size*3)), &artwork{bmp: ui.NewBitmap(pic), used: time.Now(), size: 1})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.listeningSync(c, a.pl.Current())
		if a.more.listening.active {
			ui.Box(c).Fill().Background(ui.Hex("#213e58")).Children(func() { a.listeningPane(c, a.pl.Current()) })
		}
	}, 1000, 760)
	tt.Frame()
	a.openListening(ui.Rect{}, ui.Point{}, false, true, tt.Now())
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	tt.Frame()
	if tt.HasText("共同关注某位艺人") {
		t.Fatal("reason visible before hover")
	}
	r, ok := tt.Find("在听听友-1")
	if !ok {
		t.Fatal("listener not found")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if first, _ := tt.Find("在听听友-1"); first != r {
		t.Fatalf("entering hover moved avatar: %v -> %v", r, first)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("听友") || a.more.listening.hovered != 0 {
		t.Fatal("hover did not focus listener")
	}
	// Showing the reason used to shrink/reflow the avatar and remove its drift.
	anchored, _ := tt.Find("在听听友-1")
	before := a.more.listening.spin[0]
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if a.more.listening.spin[0] != before {
		t.Fatal("inspected orbit moved")
	}
	if after, _ := tt.Find("在听听友-1"); after != anchored {
		t.Fatalf("hover displaced avatar: %v -> %v", anchored, after)
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "listening-hover.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	tt.Move(950, 300)
	tt.Frame()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Move(900, 340)
	tt.Frame()
	if len(a.more.listening.ripples) == 0 {
		t.Fatal("pointer did not emit local disturbance")
	}
	tt.Move(1100, 800)
	tt.Frame()
	tt.Frame()
	tt.Advance(4 * time.Second)
	tt.Frame()
	if len(a.more.listening.ripples) != 0 {
		t.Fatal("disturbance did not expire")
	}
}

// A compact calm entry returns to the accepted calm layout after its reverse animation.
func TestListeningCalmRoundTrip(t *testing.T) {
	a := listeningFixture()
	a.npK = 1
	tt := ui.NewTester(a.nowPlayingView, 1200, 800)
	tt.Move(1300, 900)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if !a.more.npCalm.calm {
		t.Fatal("fixture did not calm")
	}
	a.openListening(ui.Rect{X: 150, Y: 600, W: 130, H: 24}, ui.Point{X: 164, Y: 612}, true, false, tt.Now())
	tt.Frame()
	tt.Advance(2500 * time.Millisecond)
	tt.Frame()
	if a.more.npCalm.calm {
		t.Fatal("graph stayed in calm layout")
	}
	a.closeListening(paneLyrics)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.more.listening.active || !a.more.npCalm.calm || a.npPane != paneLyrics {
		t.Fatal("quiet return lost calm state")
	}
}

// A song switch cancels the old request generation and clears its listeners.
func TestListeningSongIsolation(t *testing.T) {
	a := listeningFixture()
	s := &a.more.listening
	cancelled := false
	s.cancel = func() { cancelled = true }
	s.active = true
	a.npPane = paneListening
	gen := s.generation
	a.pl.Cue([]music.Track{namedSong(99, "Next")})
	tt := ui.NewTester(func(c *ui.Context) { a.listeningSync(c, a.pl.Current()) }, 200, 100)
	tt.Frame()
	if !cancelled || s.generation <= gen || s.song != "99" || len(s.users) != 0 || s.countOK || s.active || a.npPane == paneListening {
		t.Fatal("song switch retained previous graph")
	}
}

// Optional frames show the native graph at the prototype's stages for visual review.
// A local impulse has a delayed curved response and expires without moving distant nodes.
func TestListeningDisturbance(t *testing.T) {
	at := time.Unix(100, 0)
	s := listeningState{ripples: []listeningRipple{{at: at, point: ui.Point{}, strength: 1}}}
	pos := ui.Point{X: 70, Y: 20}
	first := s.disturbance(pos, 42, at.Add(220*time.Millisecond))
	later := s.disturbance(pos, 42, at.Add(600*time.Millisecond))
	if first == (ui.Point{}) || later == (ui.Point{}) || first == later {
		t.Fatal("impulse did not evolve independently")
	}
	if s.disturbance(ui.Point{X: 500}, 42, at.Add(time.Second)) != (ui.Point{}) || s.disturbance(pos, 42, at.Add(4*time.Second)) != (ui.Point{}) {
		t.Fatal("impulse was not local and finite")
	}
}

// A compact graph can pan instead of crushing the avatars together.
func TestListeningSmallViewDrag(t *testing.T) {
	a := listeningFixture()
	tt := ui.NewTester(func(c *ui.Context) {
		a.listeningSync(c, a.pl.Current())
		if a.more.listening.active {
			ui.Box(c).Fill().Children(func() { a.listeningPane(c, a.pl.Current()) })
		}
	}, 480, 600)
	tt.Frame()
	a.openListening(ui.Rect{}, ui.Point{}, false, true, tt.Now())
	tt.Frame()
	tt.Advance(2500 * time.Millisecond)
	tt.Frame()
	tt.Press(240, 210)
	tt.Move(310, 240)
	tt.Frame()
	tt.Release(310, 240)
	tt.Frame()
	if a.more.listening.pan == (ui.Point{}) {
		t.Fatal("small graph did not pan")
	}
}

// Returning to a moved entry reads its laid-out dot rather than its opening position.
func TestListeningReturnAnchor(t *testing.T) {
	a := listeningFixture()
	left := float32(10)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Left(left).Top(40).Children(func() { a.listeningEntry(c, false) })
	}, 500, 300)
	tt.Frame()
	tt.Frame()
	a.openListening(ui.Rect{X: 10, Y: 40, W: 130, H: 24}, ui.Point{X: 20, Y: 50}, false, false, tt.Now())
	a.closeListening(paneLyrics)
	left = 180
	tt.Frame()
	tt.Frame()
	if a.more.listening.source.X < 170 || a.more.listening.dot.X < 180 {
		t.Fatal("return retained stale entry coordinates")
	}
}

// Optional frames show the native graph at the prototype's stages for visual review.
func TestListeningFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	a := listeningFixture()
	a.npK = 1
	tt := ui.NewTester(a.nowPlayingView, 1920, 1080)
	tt.Frame()
	tt.Frame()
	a.openListening(ui.Rect{X: 150, Y: 780, W: 130, H: 24}, ui.Point{X: 164, Y: 792}, false, false, tt.Now())
	for _, v := range []struct {
		name string
		dt   time.Duration
	}{{"morph", 120 * time.Millisecond}, {"flight", 500 * time.Millisecond}, {"graph", 2400 * time.Millisecond}} {
		tt.Advance(v.dt)
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "listening-"+v.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	tt.SetSize(1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "listening-small.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
}
