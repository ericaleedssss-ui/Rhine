package app

import "netease-music-mygo/internal/playintent"

func (a *app) requestPlay() playintent.Request {
	return a.playIntent.Begin(a.pl.Choice(), a.accountScope.Current())
}

func (a *app) acceptPlay(req playintent.Request) bool {
	return a.playIntent.Accept(req, a.pl.Choice(), a.accountScope.Current())
}

// playWanted applies the pending intent to the playlist cache on the UI thread.
func (a *app) playWanted(id int64) {
	if a.playIntent.FinishPlaylist(id, a.pl.Choice(), a.accountScope.Current()) {
		if pl := a.playlists[id]; pl != nil {
			a.playPlaylistQueue(pl, pl.Tracks, firstPlayable(pl.Tracks))
		}
	}
}
