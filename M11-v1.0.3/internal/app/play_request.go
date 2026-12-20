package app

import (
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/playintent"
)

func (a *app) requestPlay() playintent.Request {
	return a.playIntent.Begin(a.pl.Choice(), a.accountScope.Current())
}

func (a *app) acceptPlay(req playintent.Request) bool {
	return a.playIntent.Accept(req, a.pl.Choice(), a.accountScope.Current())
}

// playlistPlay is a playlist to play once it has loaded.
type playlistPlay struct {
	ref music.Ref
	req playintent.Request
}

// wantsPlaylist reports whether playlist ref is to play once it has loaded.
func (a *app) wantsPlaylist(ref music.Ref) bool {
	return a.playlistPlay != nil && a.playlistPlay.ref == ref
}

// playWanted plays playlist ref, loaded now, if the listener asked to and
// chose nothing else since.
func (a *app) playWanted(ref music.Ref) {
	if !a.wantsPlaylist(ref) {
		return
	}
	req := a.playlistPlay.req
	a.playlistPlay = nil
	if pl := a.playlists[ref]; pl != nil && a.acceptPlay(req) {
		a.playPlaylistQueue(pl, pl.Tracks, firstPlayable(pl.Tracks))
	}
}
