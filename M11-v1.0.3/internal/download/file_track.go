package download

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
)

// FileTrack turns a song put in the downloads folder by hand into
// one the player queues, with the tags its file carries.
func FileTrack(s local.Song, artDir string) music.Track {
	ref := local.FileRef(s.Path)
	tr := music.Track{
		Source:    ref.Source,
		ID:        ref.ID,
		Name:      s.Title,
		Duration:  s.Duration.Milliseconds(),
		No:        s.Track,
		Disc:      s.Disc,
		LocalPath: s.Path,
	}
	if !s.Ref.IsZero() {
		// Downloaded by the app: the source song, with its lyrics and menu.
		tr.Source = s.Ref.Source
		tr.ID = s.Ref.ID
	}
	if tr.Name == "" {
		tr.Name = strings.TrimSuffix(filepath.Base(s.Path), filepath.Ext(s.Path))
	}
	artist := strings.TrimSpace(s.Artist)
	if artist == "" {
		artist = "未知歌手"
	}
	tr.Artists = []music.Artist{{Name: artist}}
	tr.Album.Name = strings.TrimSpace(s.Album)
	tr.Album.TagArtist = s.AlbumArtist
	if tr.Album.Name == "" {
		tr.Album.Name = "未知专辑"
	}
	if cover := downloadCover(s, artDir); cover != "" {
		tr.Album.ImageURL = cover
	}
	return tr
}

// FileID names a file apart from NetEase's songs: a hash of its
// path, below zero, the same each time the folder is read.
func FileID(path string) int64 {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(filepath.Clean(path))))
	return -int64(h.Sum64()&0x3fffffffffffffff) - 1
}

// downloadCover keeps a song's embedded cover as a file, so that the cover
// cache and the system's now playing read it as they do any other.
func downloadCover(s local.Song, dir string) string {
	if dir == "" || len(s.Picture) == 0 {
		return ""
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	h := fnv.New64a()
	h.Write(s.Picture)
	h.Write([]byte(s.PictureMIME))
	ext := ".jpg"
	switch {
	case strings.Contains(strings.ToLower(s.PictureMIME), "png"):
		ext = ".png"
	case strings.Contains(strings.ToLower(s.PictureMIME), "webp"):
		ext = ".webp"
	}
	path := filepath.Join(dir, fmt.Sprintf("%x%s", h.Sum64(), ext))
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if err := os.WriteFile(path, s.Picture, 0o600); err != nil {
		return ""
	}
	return path
}
