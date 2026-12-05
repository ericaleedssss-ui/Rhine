package app

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"netease-music-mygo/internal/netease"
)

const sideCoverCap = 5

var sideCollectionIDs = [...]string{"mine", "saved", "albums"}

type sideAllocation struct {
	counts [len(sideCollectionIDs)]int
	short  bool
}

func sideAllocate(height, top float32, tools, groups int) sideAllocation {
	fixed := top + float32(tools*sideRowHeight+groups*sideGroupHeight+sideFoot+8)
	slots := max(0, int((height-fixed)/sideArtRowHeight))
	per, rem := slots/3, slots%3
	alloc := sideAllocation{counts: [3]int{per, per, per}, short: per == 0}
	order := [3]int{0, 1, 2}
	if per == 3 {
		// Eleven rows at the full-screen reference height read as 3–4–4.
		order = [3]int{1, 2, 0}
	}
	for _, i := range order[:rem] {
		alloc.counts[i]++
	}
	for i, count := range alloc.counts {
		alloc.counts[i] = min(sideCoverCap, count)
	}
	if alloc.short {
		alloc.counts = [3]int{min(slots, 2), 0, 0}
	}
	return alloc
}

func (a *app) sideShown(height, listTop float32) sideAllocation {
	var tools, groups int
	for _, item := range sideItems {
		if !a.settings.sideOn(item.id) {
			continue
		}
		if item.group {
			groups++
		} else if _, ok := sideToolPages[item.id]; ok {
			tools++
		}
	}
	return sideAllocate(height, listTop, tools, groups)
}

type sideCoverState struct {
	ready, moving bool
	height        float32
	groups        [len(sideCollectionIDs)][sideCoverCap + 1]sideRowMotion
}

type sideRowMotion struct {
	from, to float32
	started  time.Time
}

func (m sideRowMotion) value(now time.Time) (float32, bool) {
	if m.started.IsZero() {
		return m.to, false
	}
	duration, ease := 340*time.Millisecond, sideTicketEase
	if m.to == 1 {
		duration, ease = 460*time.Millisecond, sideTicketSpring
	}
	k := sideFraction(now.Sub(m.started), 0, duration)
	return lerp(m.from, m.to, ease(k)), k < 1
}

// The first slot is the group header. A reversal updates the same slot
// from its current height, so dragged window sizes can't queue up exits.
func (s *sideCoverState) apply(now time.Time, group, slot int, row sideRowSpec, visible, animate, reduce bool) (sideRowSpec, bool) {
	motion := &s.groups[group][slot]
	target := float32(0)
	if visible {
		target = 1
	}
	value, moving := motion.value(now)
	switch {
	case reduce || row.key == "":
		*motion = sideRowMotion{to: target}
		value, moving = target, false
	case motion.to != target && (animate || moving):
		*motion = sideRowMotion{from: value, to: target, started: now}
		moving = true
	case motion.to != target || !moving:
		*motion = sideRowMotion{to: target}
		value, moving = target, false
	}
	s.moving = s.moving || moving
	row.sizing, row.sizeFactor, row.exiting = moving, value, !visible
	return row, visible || moving
}

func (a *app) sideList(height, listTop float32, now time.Time, reduce bool) []sideRowSpec {
	mine, saved, albums := a.sideRecentCovers()
	totals := [3]int{len(mine), len(saved), len(albums)}
	expandedGroup := a.collectionSide.showAllGroup
	all := a.settings.SidebarAll || expandedGroup != "" || a.settings.SidebarPlaylistOrder == "manual"
	alloc := sideAllocation{counts: totals}
	if !a.settings.SidebarAll {
		alloc = a.sideShown(height, listTop)
		if i := slices.Index(sideCollectionIDs[:], expandedGroup); i >= 0 {
			alloc.counts[i] = totals[i]
		}
	}
	state := &a.collectionSide.covers
	animate := state.ready && state.height != height
	instant := reduce || !state.ready
	state.ready, state.moving, state.height = !all, false, height
	var rows []sideRowSpec
	order := a.settings.sideOrder()
	for _, id := range order {
		if _, ok := sideToolPages[id]; ok && a.settings.sideOn(id) {
			rows = append(rows, a.sideToolRow(id))
		}
	}

	track := a.pl.Current()
	playing := track != nil && a.pl.Playing()
	var playingPlaylist int64
	if playing {
		queue := a.pl.Queue()
		for i, lists := range [2][]netease.Playlist{mine, saved} {
			id := sideCollectionIDs[i]
			if !a.settings.sideOn(id) || a.settings.sideFolded(id) {
				continue
			}
			for _, pl := range lists[:min(len(lists), alloc.counts[i])] {
				if candidate := a.playlists[pl.ID]; candidate != nil && len(queue) > 0 &&
					slices.EqualFunc(queue, candidate.Tracks, func(x, y netease.Track) bool { return x.ID == y.ID }) {
					playingPlaylist = pl.ID
					break
				}
			}
			if playingPlaylist != 0 {
				break
			}
		}
	}

	for _, id := range order {
		i := slices.Index(sideCollectionIDs[:], id)
		if i < 0 {
			continue
		}
		item, _ := sideItemOf(id)
		kind := [...]string{mineMade, mineSaved, mineAlbums}[i]
		total := totals[i]
		enabled := a.settings.sideOn(id) && total > 0
		show := enabled && (!alloc.short || i == 0 || id == expandedGroup)
		limit := min(total, alloc.counts[i])
		header := sideRowSpec{key: id, group: id, label: item.label}
		if a.profile != nil && limit < total {
			header.count = sideCount(total)
			header.action = func() { a.openSideCollection(kind) }
		}
		folded := a.settings.sideFolded(id)
		rowCount := sideCoverCap
		if all {
			if !show {
				continue
			}
			rows = append(rows, header)
			if folded {
				continue
			}
			rowCount = limit
		} else if row, keep := state.apply(now, i, 0, header, show, animate, instant || !enabled); keep {
			rows = append(rows, row)
		}
		for j := range rowCount {
			var entry sideRowSpec
			if enabled && j < total {
				if i == 2 {
					al := albums[j]
					entry = sideRowSpec{key: "album" + strconv.FormatInt(al.ID, 10), label: al.Name, count: sideCount(al.Size), cover: al.PicURL,
						artwork: true, album: true, route: route{page: pageAlbum, id: al.ID},
						playing: playing && playingPlaylist == 0 && track.Album.ID == al.ID}
				} else {
					pl := [2][]netease.Playlist{mine, saved}[i][j]
					entry = a.sidePlaylistRow(pl, kind, playingPlaylist)
				}
			}
			if all {
				rows = append(rows, entry)
				continue
			}
			visible := show && j < limit && !folded
			if row, keep := state.apply(now, i, j+1, entry, visible, animate, instant); keep {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func (a *app) sidePlaylistRow(pl netease.Playlist, kind string, playing int64) sideRowSpec {
	name := pl.Name
	if kind == mineMade && pl.SpecialType == 5 {
		name = "我喜欢的音乐"
	}
	row := sideRowSpec{key: kind + strconv.FormatInt(pl.ID, 10), label: name, count: sideCount(pl.TrackCount), cover: a.playlistCover(&pl),
		artwork: true, route: route{page: pagePlaylist, id: pl.ID}, playing: playing == pl.ID}
	if kind == mineSaved {
		row.menu = func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", do: func() { a.toggleSaved(pl) }}}}
		}
	} else if pl.SpecialType != 5 {
		row.menu = func() [][]menuAction { return a.playlistMenu(&pl) }
	}
	return row
}

func (a *app) sideRecentCovers() ([]netease.Playlist, []netease.Playlist, []netease.AlbumProfile) {
	if len(a.mine)+len(a.saved)+len(a.myAlbums) == 0 {
		return nil, nil, nil
	}
	memo := a.homeMemoAccount()
	playlists := map[int64]int64{}
	for _, p := range memo.Playlists {
		playlists[p.ID] = max(playlists[p.ID], p.At)
	}
	for _, p := range a.homeSections.recent.items {
		playlists[p.Playlist.ID] = max(playlists[p.Playlist.ID], p.At.UnixMilli())
	}
	sortPlaylists := func(list []netease.Playlist, mine bool) []netease.Playlist {
		list = slices.Clone(list)
		slices.SortStableFunc(list, func(x, y netease.Playlist) int {
			if mine && (x.SpecialType == 5) != (y.SpecialType == 5) {
				if x.SpecialType == 5 {
					return -1
				}
				return 1
			}
			return cmp.Compare(max(playlists[y.ID], memo.PlaylistPlayed[y.ID]), max(playlists[x.ID], memo.PlaylistPlayed[x.ID]))
		})
		if a.settings.SidebarPlaylistOrder == "manual" {
			account := int64(0)
			if a.profile != nil {
				account = a.profile.UserID
			}
			rank := make(map[int64]int)
			for i, id := range a.settings.SidebarManualOrder[account] {
				rank[id] = i + 1
			}
			slices.SortStableFunc(list, func(x, y netease.Playlist) int {
				xr, yr := rank[x.ID], rank[y.ID]
				if xr == 0 {
					xr = math.MaxInt
				}
				if yr == 0 {
					yr = math.MaxInt
				}
				return cmp.Compare(xr, yr)
			})
		}
		return list
	}
	albums := a.sortedAlbums()
	if len(albums) > 1 {
		recent := map[int64]int64{}
		for _, b := range memo.Recent {
			recent[b.Track.Album.ID] = max(recent[b.Track.Album.ID], b.At)
		}
		for _, b := range a.scoreCloud().plays {
			recent[b.Track.Album.ID] = max(recent[b.Track.Album.ID], b.At)
		}
		if playing := a.pl.Current(); playing != nil && playing.Album.ID > 0 && a.pl.Playing() {
			recent[playing.Album.ID] = math.MaxInt64
		}
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			return cmp.Compare(max(recent[y.ID], memo.AlbumPlayed[y.ID]), max(recent[x.ID], memo.AlbumPlayed[x.ID]))
		})
	}
	return sortPlaylists(a.mine, true), sortPlaylists(a.saved, false), albums
}
