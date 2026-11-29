package player

import (
	"testing"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A local override wins even if an older online lookup returns after the file was chosen.
func TestOwnLyricsReloadWinsOverPendingLookup(t *testing.T) {
	original := lyricsOf
	t.Cleanup(func() { lyricsOf = original })
	requested, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	lyricsOf = func(int64) (netease.LyricTexts, error) {
		select {
		case <-requested:
		default:
			close(requested)
			<-release
		}
		return netease.LyricTexts{LRC: "[00:01.00]online"}, nil
	}
	posts := make(chan func(), 2)
	p := New(func(fn func()) { posts <- fn })
	p.Cue([]netease.Track{{ID: 42}})
	p.ReloadLyrics()
	<-requested
	p.OwnLyrics = func(netease.Track) []lyrics.Line {
		return lyrics.FromText("[00:01.00]local")
	}
	p.ReloadLyrics()
	(<-posts)()
	close(release)
	(<-posts)()
	lines, loaded := p.Lyrics()
	if !loaded || len(lines) != 1 || lines[0].Text != "local" || !p.wordLyrics.own {
		t.Fatalf("pending online result replaced the local lyrics: %+v", lines)
	}
	p.OwnLyrics = nil
	p.ReloadLyrics()
	(<-posts)()
	if lines, _ := p.Lyrics(); len(lines) != 1 || lines[0].Text != "online" || p.wordLyrics.own {
		t.Fatalf("restoring online lyrics kept the local override: %+v", lines)
	}
}
