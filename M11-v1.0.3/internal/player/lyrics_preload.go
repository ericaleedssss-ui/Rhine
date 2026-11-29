package player

import (
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

type lyricPreload struct {
	track  netease.Track
	done   chan struct{}
	lines  []lyrics.Line
	chosen bool
	err    error
}

func sameLyricTrack(a, b netease.Track) bool {
	cloud := func(t netease.Track) bool { return t.Privilege != nil && t.Privilege.Cs }
	return a.ID == b.ID && a.LocalPath == b.LocalPath && a.ProgramID == b.ProgramID && cloud(a) == cloud(b)
}

// InvalidateNextLyrics discards the preparation if its selected lyric file
// was changed while the current song was playing.
func (p *Player) InvalidateNextLyrics(changed func(netease.Track) bool) {
	if next := p.lyricsNext; next != nil && changed(next.track) {
		p.lyricsNext = nil
	}
}

func (p *Player) preloadNextLyrics() {
	end := p.Duration()
	if end <= 0 || end-p.Position() > 12*time.Second {
		return
	}
	i := p.NextIndex()
	if i < 0 || i >= len(p.queue) || p.at < 0 || p.at >= len(p.order) || i == p.order[p.at] {
		return
	}
	t := p.queue[i]
	if n := p.lyricsNext; n != nil && sameLyricTrack(n.track, t) {
		return
	}
	n := &lyricPreload{track: t, done: make(chan struct{})}
	p.lyricsNext = n
	own, of := p.OwnLyrics, lyricsOf
	go func() {
		n.lines, n.chosen, n.err = trackLyrics(t, own, of)
		close(n.done)
	}()
}
