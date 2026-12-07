package download

import (
	"os"
	"slices"
	"sort"
	"strings"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

// LoadFolder reads the active view. An absent or unreadable index is rebuilt
// from disk. Call SaveFolder after publishing the recovered view if rebuild
// is true and the scan succeeded.
func (store Store) LoadFolder(dir string, scan bool, artDir string) ([]Item, bool, error) {
	_, statErr := os.Stat(store.Path)
	missing := os.IsNotExist(statErr)
	items, err := store.Load()
	broken := err != nil && !os.IsNotExist(err)
	if broken {
		items = nil
	}
	rebuild := scan || broken || missing || slices.ContainsFunc(items, func(it Item) bool {
		return !it.AlbumTagsRead && !it.ReadOnly && local.PathWithin(dir, it.Path)
	})
	if rebuild {
		items, err = ScanFolder(dir, items, artDir)
	} else {
		items, err = listedDownloads(dir, items), nil
	}
	SortItems(items)
	return items, rebuild, err
}

// ScanFolder reads the songs in dir, taking the details of those the
// index knows and reading the rest from their tags or names.
func ScanFolder(dir string, indexed []Item, artDir string) ([]Item, error) {
	byPath := make(map[string]Item, len(indexed))
	for _, it := range indexed {
		byPath[local.PathKey(it.Path)] = it
	}
	songs, err := local.Scan(dir)
	if err != nil {
		return listedDownloads(dir, indexed), err
	}
	out := make([]Item, 0, len(songs)+len(indexed))
	seen := make(map[string]bool, len(songs))
	for _, s := range songs {
		key := local.PathKey(s.Path)
		seen[key] = true
		it, ok := byPath[key]
		info, statErr := os.Stat(s.Path)
		changed := statErr == nil && !it.ModTime.IsZero() && !it.ModTime.Equal(info.ModTime())
		if !ok || changed && it.Level == "" && !it.ReadOnly {
			it = Item{Track: FileTrack(s, artDir), Path: s.Path, At: it.At}
			// Downloaded by Cloudy, it says which song it is.
			it.Tagged = s.NeteaseID > 0
		} else {
			it.Path = s.Path
			it.Track = downloadDetails(it.Track, s)
		}
		it.AlbumTagsRead = true
		if statErr == nil {
			it.ModTime = info.ModTime()
			if it.Size == 0 || changed {
				it.Size = info.Size()
			}
			if it.At.IsZero() {
				it.At = info.ModTime()
			}
		}
		out = append(out, it)
	}
	// A file the scanner could not read still belongs to the listener if
	// the index knows it: keep it listed, so playback can report the fault.
	for _, it := range indexed {
		key := local.PathKey(it.Path)
		if seen[key] {
			continue
		}
		if _, err := os.Stat(it.Path); err == nil && (it.ReadOnly || local.PathWithin(dir, it.Path)) {
			out = append(out, it)
		}
	}
	return out, nil
}

// downloadDetails fills what an index entry left empty from the file's tags.
func downloadDetails(tr netease.Track, s local.Song) netease.Track {
	if s.Track > 0 {
		tr.No = netease.Num(s.Track)
	}
	if s.Disc > 0 {
		tr.Cd = netease.Num(s.Disc)
	}
	if tr.Name == "" {
		tr.Name = s.Title
	}
	if len(tr.Artists) == 0 {
		artist := strings.TrimSpace(s.Artist)
		if artist == "" {
			artist = "未知歌手"
		}
		tr.Artists = []netease.Artist{{Name: artist}}
	}
	if tr.Album.Name == "" {
		tr.Album.Name = s.Album
	}
	tr.Album.TagArtist = s.AlbumArtist
	if tr.Duration <= 0 {
		tr.Duration = s.Duration.Milliseconds()
	}
	return tr
}

// existingDownloads keeps those of items whose file is still there.
func existingDownloads(items []Item) []Item {
	out := items[:0]
	for _, it := range items {
		if _, err := os.Stat(it.Path); err == nil {
			out = append(out, it)
		}
	}
	return out
}

// SortItems orders the current download list newest first.
func SortItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].At.Equal(items[j].At) {
			return items[i].Path < items[j].Path
		}
		return items[i].At.After(items[j].At)
	})
}

func listedDownloads(dir string, items []Item) []Item {
	return existingDownloads(slices.DeleteFunc(items, func(it Item) bool { return !it.ReadOnly && !local.PathWithin(dir, it.Path) }))
}

// SaveFolder replaces the current view while keeping records from other
// folders. In particular, an unplugged drive is not a deletion.
func (store Store) SaveFolder(dir string, visible []Item) error {
	previous, _ := store.Load()
	items := append([]Item(nil), visible...)
	for _, it := range previous {
		if !it.ReadOnly && !local.PathWithin(dir, it.Path) {
			items = append(items, it)
		}
	}
	return store.Save(items)
}

// Record saves a completed download from outside the current view without
// changing records for other files.
func (store Store) Record(item Item) error {
	items, _ := store.Load()
	key := local.PathKey(item.Path)
	items = slices.DeleteFunc(items, func(old Item) bool { return local.PathKey(old.Path) == key })
	return store.Save(append(items, item))
}
