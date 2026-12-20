package app

import (
	"testing"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/music"
)

// Matching a user import fills its NetEase ID without rewriting its media or original tags.
func TestRepairDownloadPreservesImport(t *testing.T) {
	oldSearch, oldTag := searchSongs, tagDownload
	defer func() { searchSongs, tagDownload = oldSearch, oldTag }()
	searchSongs = func(string, int) ([]music.Track, error) {
		return []music.Track{{ID: 42, Name: "song", Artists: []music.Artist{{Name: "Solo"}},
			Album: music.Album{ID: 17, Name: "Online release", ImageURL: "https://cover.test/album.jpg"}}}, nil
	}
	tagCalls := 0
	tagDownload = func(download.Item) bool { tagCalls++; return true }
	item := download.Item{
		Path: "local.flac",
		Track: music.Track{Name: "Song", Artists: []music.Artist{{Name: "Solo & Guests"}}, Duration: 1000,
			Album: music.Album{Name: "My copy", ImageURL: "original.jpg"}},
	}
	fixed, ok := repairDownload(item)
	if !ok || fixed.Track.ID != 42 || fixed.Track.Album.ID != 17 {
		t.Fatalf("import was not identified: %+v", fixed)
	}
	if fixed.Track.Name != item.Track.Name || fixed.Track.ArtistNames() != item.Track.ArtistNames() ||
		fixed.Track.Duration != item.Track.Duration || fixed.Track.Album.Name != item.Track.Album.Name ||
		fixed.Track.Album.ImageURL != item.Track.Album.ImageURL {
		t.Fatalf("original tags were replaced: %+v", fixed.Track)
	}
	repairDownload(fixed)
	if tagCalls != 0 {
		t.Fatalf("tagged the imported file %d times", tagCalls)
	}
	fixed.Level = "exhigh"
	if got, ok := repairDownload(fixed); !ok || !got.Tagged || tagCalls != 1 {
		t.Fatal("tag repair stopped working for downloads made by the app")
	}
}
