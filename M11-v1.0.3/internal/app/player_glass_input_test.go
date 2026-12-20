package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
	"testing"
	"time"
)

// The bar opens and closes comments over the current page, and its menu keeps the player material.
func TestPlayerGlassCommentsAndMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := fixtureTrack(7, music.Track{Name: "song", Duration: 200000})
	a.pl.Restore(player.Session{Queue: []music.Track{tr}, Order: []int{0}})
	a.comments = commentState{track: neteaseKey(7), loaded: true, total: 501}
	a.redCounts = map[music.Ref]*redCountState{neteaseRef(7): {known: true, value: music.RedCount{Count: 1001, Description: "999+"}}}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying || !a.collectionSocial.open || a.collectionSocial.thread != tr.Thread {
		t.Fatal("bar comments did not open over the current page")
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	if a.collectionSocial.open {
		t.Fatal("second click did not close bar comments")
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("歌曲详情"); err != nil {
		t.Fatal(err)
	}
	if !a.menu.open || !a.menu.playerGlass {
		t.Fatalf("player menu lost material ownership: open=%v player=%v bar=%+v menu=(%v,%v)", a.menu.open, a.menu.playerGlass, a.barBox, a.menu.x, a.menu.y)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.menu.open {
		t.Fatal("Escape did not dismiss player menu")
	}
}

// A server label overrides the raw count on the heart badge, but may be absent.
func TestRedCountBadge(t *testing.T) {
	value := music.RedCount{Count: 1875, Description: "999+"}
	if got := redCountBadge(value); got != "999+" {
		t.Fatalf("badge with server text = %q", got)
	}
	value.Description = ""
	if got := redCountBadge(value); got != "1875" {
		t.Fatalf("badge without server text = %q", got)
	}
}
