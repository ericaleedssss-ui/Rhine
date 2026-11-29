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
	if err := tt.Click(a.featured[0].Name); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlaylist || a.route.id != a.featured[0].ID || a.login.open {
		t.Fatalf("guest playlist did not open: %+v", a.route)
	}
}
