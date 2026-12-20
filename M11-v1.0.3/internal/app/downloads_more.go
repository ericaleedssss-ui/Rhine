package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
)

// downloadLevels are the levels the listener may download at, in the
// settings: the first follows the level songs play at.
var downloadLevels = []struct {
	level string
	label string
}{
	{"", "跟随播放音质"},
	{"standard", "标准"},
	{"higher", "较高"},
	{"exhigh", "极高"},
	{"lossless", "无损"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// downloadLevel is the level songs download at.
func (a *app) downloadLevel() string {
	level := a.settings.DownloadQuality
	if level == "" {
		level = a.settings.Quality
	}
	if level == "" {
		level = "exhigh"
	}
	return level
}

// tagDownload writes into a song just downloaded its title, artists,
// album, cover and lyrics, and its lyrics beside it as a .lrc, for other
// players, and for this one to know it again if its index is lost. It runs
// off the main thread; what it cannot fetch it leaves out. Tests replace it.
var tagDownload = func(item download.Item) bool {
	tr := item.Track
	tags := download.Tags{Title: tr.Name, Artist: tr.ArtistNames(), Album: tr.Album.Name, Track: tr.No, Disc: tr.Disc}
	if tr.Source != music.Local {
		tags.Ref = tr.Ref()
	}
	if tr.Source == music.NetEase {
		// And NETEASE_ID, which Cloudy before sources reads.
		tags.Also = map[string]string{"NETEASE_ID": tags.Ref.ID}
	}
	if pic := tr.Album.ImageURL; pic != "" && strings.HasPrefix(pic, "http") {
		if b, err := fetchPicture(sizedImage(pic, 800)); err == nil {
			tags.Cover = b
		}
	}
	if tr.Source != music.Local {
		if l, err := sourceLyrics(tr.Ref()); err == nil && l.LRC != "" {
			tags.Lyrics = l.LRC
			os.WriteFile(download.LyricsPath(item.Path), []byte(l.LRC), 0o644)
		}
	}
	return download.WriteTags(item.Path, tags) == nil
}

// searchSongs finds songs at the account's source; tests replace it.
var searchSongs = func(query string, limit int) ([]music.Track, error) {
	res, err := sourceSearch(route{ref: accountRef(""), query: query, kind: music.SearchTracks}, limit, 0)
	return res.Tracks, err
}

// matchDownload finds the NetEase song a file put in the folder, or
// downloaded before its tags were written, is: one of the same title, an
// artist in common, and as long, within a few seconds.
func matchDownload(tr music.Track) (music.Track, bool) {
	artist := strings.TrimSpace(tr.ArtistNames())
	if tr.Name == "" || artist == "" || artist == "未知歌手" {
		return music.Track{}, false
	}
	found, err := searchSongs(artist+" "+tr.Name, 10)
	if err != nil {
		return music.Track{}, false
	}
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	for _, f := range found {
		if norm(f.Name) != norm(tr.Name) {
			continue
		}
		if tr.Duration > 0 && f.Duration > 0 && max(tr.Duration-f.Duration, f.Duration-tr.Duration) > 3000 {
			continue
		}
		for _, ar := range f.Artists {
			if ar.Name != "" && strings.Contains(norm(artist), norm(ar.Name)) {
				return f, true
			}
		}
	}
	return music.Track{}, false
}

// fixDownloads repairs old downloads and identifies imported songs in the
// index, preserving the imported media and its embedded tags.
func (a *app) fixDownloads() {
	if a.downloadsFixed {
		return
	}
	a.downloadsFixed = true
	var todo []download.Item
	for _, it := range a.downloads {
		if !it.ReadOnly && !it.Tagged && (it.Track.Source == music.Local || it.Level != "") {
			todo = append(todo, it)
		}
	}
	if len(todo) == 0 {
		return
	}
	go func() {
		for _, it := range todo {
			fixed, changed := repairDownload(it)
			if !changed {
				continue
			}
			a.post(func() {
				for i := range a.downloads {
					current := &a.downloads[i]
					if local.PathKey(current.Path) == local.PathKey(it.Path) &&
						current.Track.Ref() == it.Track.Ref() && current.Level == it.Level && current.At.Equal(it.At) {
						current.Track, current.Tagged = fixed.Track, fixed.Tagged
						a.saveDownloads()
						break
					}
				}
			})
		}
	}()
}

func repairDownload(it download.Item) (download.Item, bool) {
	if it.ReadOnly || it.Tagged {
		return it, false
	}
	if it.Track.Source != music.Local && it.Track.ID != "" {
		// Only the download index's quality marks a file as written by the app.
		if it.Level != "" {
			it.Tagged = tagDownload(it)
		}
		return it, it.Tagged
	}
	remote, ok := matchDownload(it.Track)
	if !ok || remote.ID == "" {
		return it, false
	}
	it.Track.Source, it.Track.ID = remote.Source, remote.ID
	if it.Track.Album.ID == "" {
		it.Track.Album.ID = remote.Album.ID
	}
	if it.Track.Album.Name == "" {
		it.Track.Album.Name = remote.Album.Name
	}
	if it.Track.Album.ImageURL == "" {
		it.Track.Album.ImageURL = remote.Album.ImageURL
	}
	if it.Track.Duration <= 0 {
		it.Track.Duration = remote.Duration
	}
	return it, true
}

// failedDownload is a song whose download failed, and why, kept for the
// listener to try again from the queue's window.
type failedDownload struct {
	Track  music.Track `json:"track"`
	Reason string      `json:"reason"`
}

// queuedDownloads is the download queue as it is kept across launches: the
// song downloading first, then those waiting, and those that failed.
type queuedDownloads struct {
	Queue  []music.Track    `json:"queue"`
	Failed []failedDownload `json:"failed,omitempty"`
}

// downloadQueuePath is where the queue is kept, beside the settings: none
// for settings that were never loaded, as in tests.
func (a *app) downloadQueuePath() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "download-queue.json")
}

// saveDownloadQueue keeps the queue, so that a song waiting, or the one
// downloading as the app quit, is downloaded once it opens again.
func (a *app) saveDownloadQueue() {
	path := a.downloadQueuePath()
	if path == "" {
		return
	}
	q := queuedDownloads{Failed: a.downloadFailed}
	if a.downloadJob != nil {
		q.Queue = append(q.Queue, a.downloadJob.track)
	}
	q.Queue = append(q.Queue, a.downloadQueue...)
	if len(q.Queue) == 0 && len(q.Failed) == 0 {
		os.Remove(path)
		return
	}
	b, err := json.Marshal(q)
	if err != nil {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil {
		os.Rename(path+".part", path)
	}
}

// restoreDownloadQueue picks the queue up where the app left it, once the
// listener's session is back: the songs they may download depend on it.
func (a *app) restoreDownloadQueue() {
	if a.downloadsRestored {
		return
	}
	a.downloadsRestored = true
	path := a.downloadQueuePath()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var q queuedDownloads
	if json.Unmarshal(b, &q) != nil {
		return
	}
	a.downloadFailed = q.Failed
	for _, tr := range q.Queue {
		if !a.downloadPending(tr.Ref()) {
			a.downloadQueue = append(a.downloadQueue, tr)
		}
	}
	if len(q.Queue) > 0 {
		a.toast = "继续下载上次没完成的歌曲"
	}
	a.pumpDownload()
	a.redraw()
}

// failDownload keeps a song that failed to download, for trying again.
func (a *app) failDownload(tr music.Track, reason string) {
	for i, f := range a.downloadFailed {
		if f.Track.Ref() == tr.Ref() {
			a.downloadFailed[i].Reason = reason
			return
		}
	}
	a.downloadFailed = append(a.downloadFailed, failedDownload{Track: tr, Reason: reason})
}

// retryDownloads queues again the failed songs of refs, or all of them for
// none.
func (a *app) retryDownloads(refs ...music.Ref) {
	want := map[music.Ref]bool{}
	for _, ref := range refs {
		want[ref] = true
	}
	keep := a.downloadFailed[:0]
	n := 0
	for _, f := range a.downloadFailed {
		if len(refs) > 0 && !want[f.Track.Ref()] {
			keep = append(keep, f)
			continue
		}
		if !a.downloadPending(f.Track.Ref()) {
			a.downloadQueue = append(a.downloadQueue, f.Track)
			n++
		}
	}
	a.downloadFailed = keep
	if n > 0 {
		a.toast = fmt.Sprintf("重新下载 %d 首", n)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// dropFailedDownloads forgets the failed songs of refs, or all for none.
func (a *app) dropFailedDownloads(refs ...music.Ref) {
	want := map[music.Ref]bool{}
	for _, ref := range refs {
		want[ref] = true
	}
	keep := a.downloadFailed[:0]
	for _, f := range a.downloadFailed {
		if len(refs) > 0 && !want[f.Track.Ref()] {
			keep = append(keep, f)
		}
	}
	a.downloadFailed = keep
	a.saveDownloadQueue()
	a.redraw()
}
// removeDownload deletes a downloaded song, and once it is gone what was
// written beside it: its lyrics. A song in use by another program stays, and
// its lyrics with it.
func removeDownload(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	os.Remove(download.LyricsPath(path))
	return nil
}
