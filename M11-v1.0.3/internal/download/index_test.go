package download

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"netease-music-mygo/internal/music"
)

// Saving the current download view must not drop records for an offline
// old folder; reachable read-only imports stay visible alongside this folder.
func TestFolderIndexKeepsOfflineAndImportedEntries(t *testing.T) {
	root := t.TempDir()
	current := filepath.Join(root, "current")
	store := Store{Path: filepath.Join(root, "downloads.json")}
	newSong := Item{AlbumTagsRead: true, Track: music.Track{Source: music.NetEase, ID: "1", Name: "current"}, Path: filepath.Join(current, "now.mp3")}
	oldSong := Item{Track: music.Track{Source: music.NetEase, ID: "2", Name: "offline"}, Path: filepath.Join(root, "unmounted", "old.mp3")}
	imported := Item{Track: music.Track{Source: music.NetEase, ID: "3", Name: "imported"}, Path: filepath.Join(root, "imported.mp3"), ReadOnly: true}
	if err := os.Mkdir(current, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, it := range []Item{newSong, imported} {
		if err := os.WriteFile(it.Path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Save([]Item{oldSong, imported, newSong}); err != nil {
		t.Fatal(err)
	}
	visible, rebuild, err := store.LoadFolder(current, false, "")
	if err != nil || rebuild || len(visible) != 2 || slices.ContainsFunc(visible, func(it Item) bool { return it.Path == oldSong.Path }) {
		t.Fatalf("active view = %+v, rebuild = %v, err = %v", visible, rebuild, err)
	}
	if err := store.SaveFolder(current, visible); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Load()
	if err != nil || len(saved) != 3 || !slices.ContainsFunc(saved, func(it Item) bool { return it.Path == oldSong.Path }) ||
		!slices.ContainsFunc(saved, func(it Item) bool { return it.Path == imported.Path && it.ReadOnly }) {
		t.Fatalf("saved records = %+v, err = %v", saved, err)
	}
}

// A malformed index must be rebuilt from the actual audio on disk without
// requiring the view, player or access to a user's downloads folder.
func TestFolderIndexRecoversFromMalformedFile(t *testing.T) {
	root := t.TempDir()
	store := Store{Path: filepath.Join(root, "downloads.json")}
	if err := os.WriteFile(store.Path, []byte("[broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	mp3, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "local.mp3")
	if err := os.WriteFile(path, mp3, 0o600); err != nil {
		t.Fatal(err)
	}
	visible, rebuild, err := store.LoadFolder(root, false, "")
	if err != nil || !rebuild || len(visible) != 1 || visible[0].Path != path || visible[0].Track.LocalPath != path {
		t.Fatalf("recovered = %+v, rebuild = %v, err = %v", visible, rebuild, err)
	}
	if err := store.SaveFolder(root, visible); err != nil {
		t.Fatal(err)
	}
	readBack, rebuild, err := store.LoadFolder(root, false, "")
	if err != nil || rebuild || len(readBack) != 1 || readBack[0].Track.ID != visible[0].Track.ID {
		t.Fatalf("reopened = %+v, rebuild = %v, err = %v", readBack, rebuild, err)
	}
}
