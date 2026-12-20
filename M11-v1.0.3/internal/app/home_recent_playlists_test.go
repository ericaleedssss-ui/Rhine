package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Local playlist replays survive reopening and share one timeline with cloud playlists and song bookmarks.
func TestHomeRecentPlaylistTimeline(t *testing.T) {
	old := historyPath
	path := filepath.Join(t.TempDir(), "history.json")
	historyPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { historyPath = old })
	a := newTestApp()
	now := time.Unix(1800000000, 0)
	pl := &music.Playlist{ID: "7", Name: "local", ImageURL: "cover"}
	a.rememberPlaylist(pl, now.Add(-time.Hour))
	a.rememberPlaylist(pl, now)
	if got := a.homeMemoAccount().Playlists; len(got) != 1 || got[0].At != now.UnixMilli() {
		t.Fatalf("local replay did not replace the older entry: %+v", got)
	}
	<-a.persistHomeMemo()

	b := newTestApp()
	b.homeMemo = homeMemoState{}
	b.homeMemoAccount().Recent = []memoBookmark{{Track: fixtureTrack(7, music.Track{Name: "song"}), Position: 30000, At: now.Add(-time.Minute).UnixMilli()}}
	b.homeSections.recent.items = []recentlyPlayedPlaylist{
		{Playlist: music.Playlist{ID: "7", Name: "old duplicate"}, At: now.Add(-time.Hour)},
		{Playlist: music.Playlist{ID: "8", Name: "cloud"}, At: now.Add(-2 * time.Minute)},
	}
	got := b.homeRecentEntries()
	if len(got) != 3 || got[0].title != "local" || got[0].cover != "cover" ||
		got[1].title != "song" || got[1].bookmark == nil || got[1].bookmark.Position != 30000 || got[2].title != "cloud" {
		t.Fatalf("recent timeline failed to merge, order, or preserve resume: %+v", got)
	}
	b.homeSections.recent.items[0].At = now.Add(time.Minute)
	got = b.homeRecentEntries()
	if len(got) != 3 || got[0].title != "old duplicate" {
		t.Fatalf("newer cloud event did not replace local: %+v", got)
	}
}

// Recent paging takes clicks on the cover edge and leaves the caption clickable.
func TestHomeRecentPagingLeavesCaptionClickable(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageHome}
	a.homeSections.recent.items = []recentlyPlayedPlaylist{
		{Playlist: music.Playlist{ID: "11", Name: "第一张"}},
		{Playlist: music.Playlist{ID: "12", Name: "第二张"}},
		{Playlist: music.Playlist{ID: "13", Name: "第三张"}},
		{Playlist: music.Playlist{ID: "14", Name: "下一页"}},
	}
	a.playlists[accountRef("13")] = &a.homeSections.recent.items[2].Playlist
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Column(c).PaddingX(40).Children(func() { a.rhineHomeRecent(c, 3, 1) })
	}, 720, 440)
	tt.Frame()
	if err := tt.Click("下一页最近播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if s := a.homeSections.recentScroll; s.X < s.MaxX-1 || s.X <= 1 {
		t.Fatal("the right cover arrow did not advance the rail")
	}
	if err := tt.Click("上一页最近播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	card, ok := tt.Find("第三张")
	if !ok {
		t.Fatal("returning to the first page did not reveal the third card")
	}
	tt.ClickAt(card.X+card.W-12, card.Y+card.W+48)
	if a.route != (route{page: pagePlaylist, ref: accountRef("13")}) {
		t.Fatal("the right edge pager intercepted the caption click")
	}
}
