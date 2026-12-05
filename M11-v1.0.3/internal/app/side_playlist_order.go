package app

import (
	"netease-music-mygo/internal/netease"
	"slices"
)

// configureSidePlaylistDrag uses the existing virtual list's row motion and
// only moves a playlist within its own section.
func (a *app) configureSidePlaylistDrag(rows []sideRowSpec) {
	list := &a.collectionSide.fullList
	list.Fixed, list.Reorder = nil, nil
	if a.profile == nil || a.settings.SidebarPlaylistOrder != "manual" {
		return
	}
	user := a.profile.UserID
	canMove := func(i int) bool {
		return i >= 0 && i < len(rows) && rows[i].route.page == pagePlaylist &&
			!a.isLikedPlaylist(rows[i].route.id)
	}
	list.Fixed = func(i int) bool { return !canMove(i) }
	list.Reorder = func(from []int, to int) {
		if len(from) != 1 || !canMove(from[0]) || a.profile == nil || a.profile.UserID != user {
			return
		}
		section := func(i int) string {
			for ; i >= 0; i-- {
				if rows[i].group != "" {
					return rows[i].group
				}
			}
			return ""
		}
		i := from[0]
		if to < 0 || to > len(rows) || to == i || to == i+1 || section(i) != section(max(0, to-1)) {
			return
		}
		mine, saved, _ := a.sideRecentCovers()
		pool := mine
		if !slices.ContainsFunc(mine, func(p netease.Playlist) bool { return p.ID == rows[i].route.id }) {
			pool = saved
		}
		var order []int64
		for _, pl := range pool {
			order = append(order, pl.ID)
		}
		id := rows[i].route.id
		var before int64
		if to < len(rows) && canMove(to) && section(to) == section(i) {
			before = rows[to].route.id
		}
		order = slices.DeleteFunc(order, func(x int64) bool { return x == id })
		destination := slices.Index(order, before)
		if destination < 0 {
			destination = len(order)
		}
		order = slices.Insert(order, destination, id)
		if a.settings.SidebarManualOrder == nil {
			a.settings.SidebarManualOrder = map[int64][]int64{}
		}
		all := slices.DeleteFunc(slices.Clone(a.settings.SidebarManualOrder[user]), func(x int64) bool { return slices.Contains(order, x) })
		a.settings.SidebarManualOrder[user] = append(all, order...)
		a.changed()
	}
}
