package app

import (
	"slices"
	"strings"
	"time"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/netease"
)

// The albums the listener saved, which the sidebar lists under their
// playlists, and which the album's page saves and unsaves. Tests replace
// the two calls.

var (
	subscribedAlbums = netease.SubscribedAlbums
	subscribeAlbum   = netease.SubscribeAlbum
)

// loadMyAlbums loads the albums the listener saved.
func (a *app) loadMyAlbums() {
	gen := a.accountScope.Current()
	a.myAlbumsBusy, a.myAlbumsErr = true, ""
	go func() {
		albums, err := subscribedAlbums()
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			a.myAlbumsBusy = false
			if err != nil {
				a.myAlbumsErr = "专辑加载失败"
				return
			}
			a.myAlbums, a.myAlbumsErr = albums, ""
		})
	}()
}

// albumSorts are the orders the saved albums may be listed in.
var albumSorts = []struct{ id, label string }{
	{"time", "按收藏时间"},
	{"name", "按专辑名"},
	{"artist", "按艺人"},
}

// albumSort returns the order chosen, the time for the settings kept before
// there was one.
func (a *app) albumSort() string {
	switch a.settings.AlbumSort {
	case "name", "artist":
		return a.settings.AlbumSort
	}
	return "time"
}

// sortedAlbums returns the saved albums in the order chosen.
func (a *app) sortedAlbums() []netease.AlbumProfile {
	albums := slices.Clone(a.myAlbums)
	switch a.albumSort() {
	case "name":
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
		})
	case "artist":
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			return strings.Compare(strings.ToLower(x.ArtistNames()), strings.ToLower(y.ArtistNames()))
		})
	default:
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			switch {
			case x.SubTime == y.SubTime:
				return 0
			case x.SubTime > y.SubTime:
				return -1
			}
			return 1
		})
	}
	return albums
}

// albumSaved reports whether the listener saved the album id.
func (a *app) albumSaved(id int64) bool {
	return slices.ContainsFunc(a.myAlbums, func(al netease.AlbumProfile) bool { return al.ID == id })
}

// toggleAlbum saves the album for the listener, or unsaves it.
func (a *app) toggleAlbum(al netease.AlbumProfile) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	saved := a.albumSaved(al.ID)
	gen := a.accountScope.Current()
	go func() {
		err := subscribeAlbum(al.ID, !saved)
		a.post(func() { a.albumToggled(gen, al, saved, err) })
	}()
}

// albumToggled applies what NetEase said of saving al, or of unsaving it.
func (a *app) albumToggled(gen accountscope.Token, al netease.AlbumProfile, saved bool, err error) {
	if gen != a.accountScope.Current() {
		return
	}
	if err != nil {
		a.toast = "操作失败，请稍后再试"
		a.redraw()
		return
	}
	a.setAlbumSaved(al, !saved)
}

// setAlbumSaved adds the album to those saved, at their head, or takes it
// out of them.
func (a *app) setAlbumSaved(al netease.AlbumProfile, saved bool) {
	if saved {
		if a.albumSaved(al.ID) {
			return
		}
		al.SubTime = time.Now().UnixMilli()
		a.myAlbums = slices.Insert(a.myAlbums, 0, al)
	} else {
		if !a.albumSaved(al.ID) {
			return
		}
		a.myAlbums = slices.DeleteFunc(a.myAlbums, func(x netease.AlbumProfile) bool { return x.ID == al.ID })
	}
	if d := a.albums[al.ID]; d != nil {
		d.savedCounted(saved)
	}
	a.redraw()
}

// albumSortMenu is the menu of the orders, and of loading the albums again.
func (a *app) albumSortMenu() [][]menuAction {
	var orders []menuAction
	for _, s := range albumSorts {
		id := s.id
		orders = append(orders, menuAction{
			label:   s.label,
			checked: a.albumSort() == id,
			do: func() {
				a.settings.AlbumSort = id
				a.changed()
			},
		})
	}
	return [][]menuAction{orders, {{label: "重新同步", do: a.loadMyAlbums}}}
}
