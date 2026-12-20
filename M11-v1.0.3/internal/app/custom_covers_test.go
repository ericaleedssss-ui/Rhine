package app

import (
	"os"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/music"
)

// Saved display covers survive reopening and can be removed independently of the originals.
func TestLocalCustomCoverRoundTrip(t *testing.T) {
	root := t.TempDir()
	first := &app{}
	first.settings.path = filepath.Join(root, "settings.json")
	list := &music.Playlist{ID: "7", ImageURL: "original-list"}
	track := &music.Track{LocalPath: filepath.Join(root, "song.m4a"), Album: music.Album{ImageURL: "original-song"}}
	keys := []string{first.playlistCoverKey(list.ID), songCoverKey(track.LocalPath)}
	for _, key := range keys {
		if err := first.saveCustomCover(key, []byte("picture"), ".png"); err != nil {
			t.Fatal(err)
		}
	}
	reopened := &app{}
	reopened.settings.path = first.settings.path
	for i, path := range []string{reopened.playlistCover(list), reopened.trackCover(track)} {
		if b, err := os.ReadFile(path); err != nil || string(b) != "picture" {
			t.Fatalf("custom cover %q: %q, %v", path, b, err)
		}
		if err := reopened.saveCustomCover(keys[i], nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	if reopened.playlistCover(list) != list.ImageURL || reopened.trackCover(track) != track.Album.ImageURL {
		t.Fatal("original covers did not return")
	}
}
