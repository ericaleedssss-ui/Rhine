package app

import (
	"slices"
	"time"

	"netease-music-mygo/internal/netease"
)

const recentPlaylistLimit = 18

// Store only what the recent card needs, not the queue or account credentials.
type memoPlaylist struct {
	ID          int64
	Name, Cover string
	At          int64
}

func (a *app) rememberPlaylist(pl *netease.Playlist, at time.Time) {
	if pl == nil || pl.ID <= 0 {
		return
	}
	m := a.homeMemoAccount()
	row := memoPlaylist{pl.ID, pl.Name, pl.Cover(), at.UnixMilli()}
	matches := func(other netease.Playlist) bool { return other.ID == pl.ID }
	if slices.ContainsFunc(a.mine, matches) || slices.ContainsFunc(a.saved, matches) {
		if m.PlaylistPlayed == nil {
			m.PlaylistPlayed = make(map[int64]int64)
		}
		m.PlaylistPlayed[pl.ID] = row.At
	}
	m.Playlists = slices.DeleteFunc(m.Playlists, func(other memoPlaylist) bool { return other.ID == row.ID })
	m.Playlists = append([]memoPlaylist{row}, m.Playlists[:min(len(m.Playlists), recentPlaylistLimit-1)]...)
	a.persistHomeMemo()
}

func mergeRecentPlaylists(local []memoPlaylist, cloud []netease.RecentlyPlayedPlaylist) []memoPlaylist {
	rows := make([]memoPlaylist, 0, len(local)+len(cloud))
	rows = append(rows, local...)
	for _, item := range cloud {
		pl := item.Playlist
		rows = append(rows, memoPlaylist{pl.ID, pl.Name, pl.Cover(), item.At.UnixMilli()})
	}
	slices.SortStableFunc(rows, func(a, b memoPlaylist) int {
		return time.UnixMilli(b.At).Compare(time.UnixMilli(a.At))
	})
	seen := make(map[int64]bool, len(rows))
	return slices.DeleteFunc(rows, func(row memoPlaylist) bool {
		duplicate := row.ID <= 0 || seen[row.ID]
		seen[row.ID] = true
		return duplicate
	})
}

func (a *app) playlistsForCurrentRoute() *netease.Playlist {
	if a.route.page == pagePlaylist {
		return a.playlists[a.route.id]
	}
	return nil
}

func (a *app) playPlaylist(pl *netease.Playlist, shuffled bool) {
	if a.pl.Shuffle() != shuffled {
		a.pl.ToggleShuffle()
	}
	a.playPlaylistQueue(pl, pl.Tracks, firstPlayable(pl.Tracks))
}

func (a *app) playPlaylistQueue(pl *netease.Playlist, tracks []netease.Track, start int) {
	if pl != nil && slices.ContainsFunc(tracks, func(t netease.Track) bool { return t.Playable() }) {
		a.rememberPlaylist(pl, time.Now())
	}
	a.markResumeSource(pl, tracks)
	a.pl.PlayQueue(tracks, start)
}

func (a *app) playRecommendationQueue(item netease.HomeRecommendation, start int) {
	var pl *netease.Playlist
	if item.ID > 0 && !item.Album {
		pl = &netease.Playlist{ID: item.ID, Name: item.Title, CoverURL: item.Cover}
	}
	a.playPlaylistQueue(pl, item.Tracks, start)
}
