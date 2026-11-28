package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The side buttons traverse history on the main destinations and dismiss Now Playing first.
func TestBackAndForward(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	fm, list := route{page: pageFM}, route{page: pagePlaylists}
	a.open(fm)
	a.open(list)
	tt.Frame()

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route != fm {
		t.Fatalf("back went to %+v", a.route)
	}
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route != list {
		t.Fatalf("forward went to %+v", a.route)
	}

	// Back closes Now Playing before it leaves the page under it.
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一张相片"}})
	a.nowPlaying = true
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.nowPlaying || a.route != list {
		t.Fatalf("back with Now Playing open: open %v, page %+v", a.nowPlaying, a.route)
	}

	// Clicking Home clears both directions even with a forward entry.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBack)
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route.page != pageHome || len(a.history) != 0 || len(a.forward) != 0 {
		t.Fatalf("home left history behind: page %+v, back %v, forward %v", a.route, a.history, a.forward)
	}
}

// Back from a playlist's artist link returns to the playlist and keeps the artist in forward history.
func TestArtistBackToPlaylist(t *testing.T) {
	a := playlistDetailFixture()
	playlist := a.route
	a.route = route{page: pageHome}
	a.settings.SidebarPinned = true
	artist := netease.Artist{ID: 12, Name: "样本艺人"}
	a.artists[artist.ID] = &artistData{profile: &netease.ArtistProfile{Artist: artist}}
	for i := range a.playlists[playlist.id].Tracks {
		a.playlists[playlist.id].Tracks[i].Artists[0] = netease.Artist{ID: artist.ID, Name: fmt.Sprintf("%s %02d", artist.Name, i+1)}
	}
	a.open(playlist)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.plView.query, a.plView.sort = artist.Name, 2
	tt.Frame()
	tt.Wheel(680, 420, 0, 650)
	tt.Advance(time.Second)
	before := a.listScroll.Y
	first, _ := a.trackList.Visible()
	if before == 0 || first == 0 {
		t.Fatal("the playlist did not scroll")
	}
	if err := tt.Click(fmt.Sprintf("%s %02d", artist.Name, first+2)); err != nil {
		t.Fatal(err)
	}
	artistPage := route{page: pageArtist, id: artist.ID}
	if a.route != artistPage {
		t.Fatalf("the playlist's artist link opened %+v", a.route)
	}
	tt.Advance(time.Second)
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatal(err)
	}
	if a.route != playlist {
		t.Fatalf("back from the artist went to %+v, want %+v", a.route, playlist)
	}
	tt.Advance(time.Second)
	if a.plView.query != artist.Name || a.plView.sort != 2 {
		t.Fatalf("back restored list choices %+v", a.plView.listViewChoices)
	}
	if math.Abs(float64(a.listScroll.Y-before)) > 1 {
		t.Fatalf("back restored scroll at %.1f, want %.1f", a.listScroll.Y, before)
	}
	tt.Key(0, ui.KeyForward)
	if a.route != artistPage {
		t.Fatalf("forward from the playlist went to %+v, want %+v", a.route, artistPage)
	}
	tt.Key(ui.Alt, ui.KeyLeft)
	if a.route != playlist {
		t.Fatalf("Alt+Left from the artist went to %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Key(0, ui.KeyForward)
	if a.route.page != pageHome || len(a.history) != 0 || len(a.forward) != 0 {
		t.Fatalf("back to home left history behind: page %+v, back %v, forward %v", a.route, a.history, a.forward)
	}
}
