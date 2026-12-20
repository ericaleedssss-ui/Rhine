package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/music"
)

// A failed refresh after changing sessions must not keep the previous listener's daily songs.
func TestHomeAccountDropsPriorDaily(t *testing.T) {
	a := newTestApp()
	old := a.accountScope.Current()
	a.daily = []music.Track{fixtureSong(42)}
	a.featured = []music.Playlist{{ID: "43"}}
	a.accountScope.Advance()
	a.resetHomeForAccount()
	a.homeDailyAnswered(old, []music.Track{fixtureSong(99)}, nil)
	a.homeDailyAnswered(a.accountScope.Current(), nil, errors.New("offline"))
	if len(a.daily) != 0 || len(a.featured) != 0 || a.homeSections.dailyErr == "" {
		t.Fatalf("previous recommendations remained: songs=%v, lists=%v", a.daily, a.featured)
	}
	a.homeDailyAnswered(a.accountScope.Current(), []music.Track{fixtureSong(7)}, nil)
	if len(a.daily) != 1 || a.daily[0].ID != "7" {
		t.Fatalf("current recommendations: %v", a.daily)
	}
}

// If the download directory is unavailable, every queued song stays retryable.
func TestDownloadUnavailableKeepsQueue(t *testing.T) {
	a := testDownloadApp(t)
	dir := filepath.Join(t.TempDir(), "not-a-folder")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.settings.DownloadFolder = filepath.Join(dir, "downloads")
	a.downloadQueue = []music.Track{fixtureSong(1), fixtureSong(2)}
	a.pumpDownload()
	if a.downloadJob != nil || len(a.downloadQueue) != 0 || len(a.downloadFailed) != 2 {
		t.Fatalf("failed songs were not kept: %#v", a.downloadFailed)
	}
}

// A job finishing in its old folder is indexed there and does not appear in the new one.
func TestDownloadFinishAfterFolderSwitch(t *testing.T) {
	a := testDownloadApp(t)
	oldDir, newDir := t.TempDir(), t.TempDir()
	a.settings.DownloadFolder = newDir
	item := download.Item{Track: fixtureTrack(7, music.Track{Name: "original metadata"}), Path: filepath.Join(oldDir, "done.mp3")}
	if err := os.WriteFile(item.Path, []byte("ID3"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.finishDownload(item, nil)
	if len(a.downloads) != 0 {
		t.Fatalf("old song in new folder: %v", a.downloads)
	}
	a.downloadsLoaded = false
	a.loadDownloads(false)
	if len(a.downloads) != 0 {
		t.Fatalf("old song loaded again: %v", a.downloads)
	}
	a.setDownloadFolder(oldDir)
	if len(a.downloads) != 1 || a.downloads[0].Track.ID != "7" {
		t.Fatalf("old folder lost its record: %v", a.downloads)
	}
}
