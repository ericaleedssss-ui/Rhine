package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The list drop moves the selected block, not the header, and persists it in the current account.
func TestPlaylistDropMovesTheSelection(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.route = route{page: pagePlaylist, id: 7}
	pl := &netease.Playlist{ID: 7, Tracks: []netease.Track{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}}
	a.mine = []netease.Playlist{*pl}
	a.playlists[7] = pl
	old := bindPlaylistMove
	t.Cleanup(func() { bindPlaylistMove = old })
	type edit struct {
		pid    int64
		songs  []int64
		before int64
	}
	sent := make(chan edit, 1)
	bindPlaylistMove = func(_ <-chan struct{}) func(int64, []int64, int64) ([]int64, error) {
		return func(pid int64, ids []int64, before int64) ([]int64, error) {
			sent <- edit{pid, ids, before}
			return []int64{2, 4, 1, 3}, nil
		}
	}
	a.startOrder(pl)
	a.batch.selected[1], a.batch.selected[3] = true, true
	a.dropPlaylistRows(7, pl.Tracks, []int{1}, 5)
	got := wait(t, sent, "the playlist order")
	if got.pid != 7 || !slices.Equal(got.songs, []int64{1, 3}) || got.before != netease.AtEnd {
		t.Fatalf("edit: %+v", got)
	}
	var order []int64
	for _, track := range pl.Tracks {
		order = append(order, track.ID)
	}
	if !slices.Equal(order, []int64{2, 4, 1, 3}) {
		t.Fatalf("local order: %v", order)
	}
}

func TestPlaylistOrderEscape(t *testing.T) {
	a := newTestApp()
	pl := &netease.Playlist{ID: 7, Tracks: []netease.Track{{ID: 1}}}
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, id: pl.ID}
	a.startOrder(pl)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.batch.on || a.route.id != pl.ID {
		t.Fatalf("Escape did not leave order mode on the same playlist: batch %+v, route %+v", a.batch, a.route)
	}
}

// The last header action opens the real reorder menu for a self-created playlist.
func TestOwnPlaylistMoreStartsOrder(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	pl := &netease.Playlist{ID: 7, Name: "我的歌单", Tracks: []netease.Track{{ID: 1}, {ID: 2}}}
	pl.Creator.UserID = a.profile.UserID
	a.mine = []netease.Playlist{*pl}
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, id: pl.ID}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	share, hasShare := tt.Find("分享链接")
	more, hasMore := tt.Find("更多")
	if !hasShare || !hasMore || more.X <= share.X {
		t.Fatal("the playlist menu must come after Share")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := chooseItem(tt, "调整顺序"); err != nil {
		t.Fatal(err)
	}
	if !a.ordering(pl.ID) {
		t.Fatal("the menu did not enter order mode")
	}
}
