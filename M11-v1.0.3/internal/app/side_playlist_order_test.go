package app

import (
	"slices"
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

// Changing the order in the side rail keeps the setting with the signed-in account.
func TestSidebarManualOrder(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SidebarAll = true
	a.settings.SidebarPlaylistOrder = "manual"
	a.profile = &music.Account{ID: "42"}
	a.mine = []music.Playlist{fixtureList(music.Playlist{ID: "1", Fixed: true}), {ID: "2"}, {ID: "3"}}
	rows := a.sideList(720, 90, time.Now(), true)
	index := func(id int64) int {
		return slices.IndexFunc(rows, func(row sideRowSpec) bool { return row.route.page == pagePlaylist && row.route.ref == neteaseRef(id) })
	}
	a.configureSidePlaylistDrag(rows)
	a.collectionSide.fullList.Reorder([]int{index(3)}, index(2))
	mine, _, _ := a.sideRecentCovers()
	if mine[0].ID != "1" || mine[1].ID != "3" || mine[2].ID != "2" {
		t.Fatalf("reordered playlists: %v", mine)
	}
	a.profile = &music.Account{ID: "43"}
	mine, _, _ = a.sideRecentCovers()
	if mine[1].ID != "2" {
		t.Fatal("the previous account's manual order was applied")
	}
}
