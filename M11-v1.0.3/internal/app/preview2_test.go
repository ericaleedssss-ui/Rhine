package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Portrait keeps the cover above full-width lyrics and preserves click-to-seek.
func TestPreviewPortraitLyricsSeek(t *testing.T) {
	a := newTestApp()
	a.motion = motionOff
	a.nowPlaying = true
	a.npPane = paneLyrics
	track := netease.Track{ID: 7, Name: "Song", Duration: 180000}
	a.pl.Cue([]netease.Track{track})
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "first line"}, {At: 8 * time.Second, Text: "second line"}})
	tt := ui.NewTester(a.view, 760, 1000)
	for range 4 {
		tt.Frame()
	}
	cover, coverFound := tt.Find("专辑封面")
	line, lineFound := tt.Find("second line")
	if !a.more.npPortrait || !coverFound || !lineFound || cover.Y+cover.H >= line.Y || line.W < 500 {
		t.Fatalf("portrait layout: cover=%+v (%v), line=%+v (%v)", cover, coverFound, line, lineFound)
	}
	if err := tt.Click("second line"); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Position(); got != 8*time.Second {
		t.Fatalf("position after clicking lyric = %v", got)
	}
}

// Guest credits on local tracks share a group with the matched album.
func TestPreviewAlbumArtistGroupsGuests(t *testing.T) {
	makeTrack := func(id int64, credit, tag string) netease.Track {
		return netease.Track{LocalPath: "song.mp3", Album: netease.Album{ID: id, Name: "Album", TagArtist: tag}, Artists: []netease.Artist{{Name: credit}}}
	}
	tracks := []netease.Track{makeTrack(3, "Artist", ""), makeTrack(0, "Artist feat. Guest", ""), makeTrack(0, "Guest", "Artist")}
	joinKnownAlbums(tracks)
	groups := albumGroups(tracks)
	if len(groups) != 1 || groups[0].id != 3 || groups[0].n != len(tracks) {
		t.Fatalf("album groups = %+v", groups)
	}
}
