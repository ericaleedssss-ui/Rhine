package player

import (
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The next song takes its own file, not catalog lyrics loaded behind it.
func TestNextLyricsUseLocalChoice(t *testing.T) {
	old := lyricsOf
	defer func() { lyricsOf = old }()
	catalog := make(chan int64, 1)
	lyricsOf = func(id int64) (netease.LyricTexts, error) {
		catalog <- id
		return netease.LyricTexts{LRC: "[00:01]catalog"}, nil
	}
	posts := make(chan func(), 1)
	p := New(func(fn func()) { posts <- fn })
	tracks := []netease.Track{{ID: 1, Duration: 120000}, {ID: 2, Duration: 120000}}
	p.Cue(tracks)
	p.Hold(115 * time.Second)
	p.OwnLyrics = func(t netease.Track) []lyrics.Line {
		if t.ID == 2 {
			return lyrics.FromText("[00:01]local")
		}
		return nil
	}
	p.preloadNextLyrics()
	if p.lyricsNext == nil {
		t.Fatal("next lyrics were not prepared")
	}
	p.track = &tracks[1]
	p.fetchLyrics(tracks[1], p.gen)
	select {
	case fn := <-posts:
		fn()
	case <-time.After(time.Second):
		t.Fatal("lyrics did not finish")
	}
	lines, loaded := p.Lyrics()
	if !loaded || len(lines) != 1 || lines[0].Text != "local" || len(catalog) != 0 {
		t.Fatalf("loaded=%v lines=%v online=%d", loaded, lines, len(catalog))
	}
}
