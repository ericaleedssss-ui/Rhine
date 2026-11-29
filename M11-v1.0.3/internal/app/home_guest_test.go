package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// A guest can fetch daily songs, start their queue and open a public playlist from home.
func TestGuestHomePlaybackAndDiscovery(t *testing.T) {
	a := homeFixture(t)
	a.profile = nil
	a.playlists[a.featured[0].ID] = &a.featured[0]
	songs := a.daily
	a.daily = nil
	requested := make(chan struct{}, 1)
	fetch := homeDailySongs
	homeDailySongs = func() ([]netease.Track, error) {
		requested <- struct{}{}
		return songs, nil
	}
	defer func() { homeDailySongs = fetch }()

	a.motion = motionOff
	tt := ui.NewTester(a.view, 1580, 850)
	if err := tt.Click("重新读取每日推荐"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-requested:
	case <-time.After(time.Second):
		t.Fatal("guest daily request did not start")
	}
	if a.login.open {
		t.Fatal("retry opened the login dialog")
	}

	a.homeSections.dailyLoading = false
	a.daily = songs
	tt.Frame()
	if err := tt.Click("播放每日推荐"); err != nil {
		t.Fatal(err)
	}
	if tr := a.pl.Current(); tr == nil || tr.ID != songs[0].ID || a.login.open {
		t.Fatalf("guest play did not start the daily queue: %v", tr)
	}
	a.pageScroll.Y = 710
	tt.Frame()
	if err := tt.Click(a.featured[0].Name); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlaylist || a.route.id != a.featured[0].ID || a.login.open {
		t.Fatalf("guest playlist did not open: %+v", a.route)
	}
}

// The weekly sample's login link returns to the inline login from farther down the page.
func TestGuestScoreLoginRevealsBanner(t *testing.T) {
	a := homeFixture(t)
	a.profile = nil
	tt := ui.NewTester(a.view, 960, 850)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.pageScroll.Y = 370
	tt.Frame()
	before := a.pageScroll.Y
	if before <= 200 {
		t.Fatalf("could not reach the weekly sample: scroll %.1f", before)
	}
	if err := tt.Click("登录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	link, found := tt.Find("用 Cookie 登录")
	if a.login.open || a.pageScroll.Y >= before || !found || link.Y < 0 || link.Y+link.H >= 850 {
		t.Fatalf("score login did not reveal the inline banner: scroll %.1f → %.1f, modal %t", before, a.pageScroll.Y, a.login.open)
	}
}

// The sample song starts playback in place, using the track shown on the score.
func TestGuestScoreSongStartsPlayback(t *testing.T) {
	a := homeFixture(t)
	a.profile = nil
	tt := ui.NewTester(a.view, 960, 850)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.pageScroll.Y = 440
	tt.Frame()

	track := guestScoreDays[0].track
	if err := tt.Click("播放 " + track.Name); err != nil {
		t.Fatal(err)
	}
	if current := a.pl.Current(); current == nil || current.ID != track.ID {
		t.Fatalf("guest score did not start the selected song: %v", current)
	}
	if a.route.page != pageHome || a.login.open {
		t.Fatalf("guest score playback left the home page: %+v", a.route)
	}
}
