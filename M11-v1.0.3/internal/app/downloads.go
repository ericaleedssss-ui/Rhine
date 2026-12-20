package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/store/legacy"
)

// fetchDownload saves a song; tests replace it.
var fetchDownload = func(ctx context.Context, tr music.Track, level, dir string, l download.Layout, progress download.Progress) (download.Item, error) {
	src := sourceExtensions(tr.Ref()).Download
	if src == nil {
		return download.Item{}, music.ErrUnsupported
	}
	f, err := download.FetchAs(ctx, src, tr, level, dir, l, progress)
	if err != nil {
		return download.Item{}, err
	}
	return download.Item{Track: tr, Path: f.Path, Level: f.Level, Size: f.Size, At: time.Now()}, nil
}

func (a *app) downloadLayout() download.Layout {
	return download.Layout{Folder: a.settings.DownloadDirs, Name: a.settings.DownloadName}
}

// chooseDownloadFolder asks for the folder downloaded songs are kept in;
// tests replace it.
var chooseDownloadFolder = func(parent *mygo.Window, start string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            parent,
		Title:             "选择下载歌曲文件夹",
		DefaultPath:       start,
		ButtonLabel:       "选择",
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// downloadJob is the song being saved now, and how far it has come.
type downloadJob struct {
	track music.Track
	got   int64
	total int64
}

// defaultDownloadFolder is where songs go until the listener names another
// folder: Cloudy Downloads among their music.
func (a *app) defaultDownloadFolder() string {
	dir, err := mygo.App.Path(mygo.PathMusic)
	if err != nil || dir == "" {
		dir = os.Getenv("USERPROFILE")
	}
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "RHINE Downloads")
}

// downloadFolder is where downloaded songs are kept.
func (a *app) downloadFolder() string {
	if dir := strings.TrimSpace(a.settings.DownloadFolder); dir != "" {
		return dir
	}
	return a.defaultDownloadFolder()
}

// downloadStore is where the index of downloaded songs is kept.
func (a *app) downloadStore() download.Store {
	if a.downloadIndex == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			a.downloadIndex = filepath.Join(dir, "downloads.json")
		}
	}
	return download.Store{Path: a.downloadIndex}
}

// ensureDownloadFolder makes the folder downloaded songs are kept in, and
// returns it.
func (a *app) ensureDownloadFolder() (string, error) {
	dir := a.downloadFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return dir, err
	}
	return dir, nil
}

// setDownloadFolder changes where downloaded songs go. An empty path goes
// back to Cloudy Downloads among the listener's music.
func (a *app) setDownloadFolder(dir string) {
	dir = strings.Trim(strings.TrimSpace(dir), `"`)
	if dir != "" {
		if !filepath.IsAbs(dir) {
			if abs, err := filepath.Abs(dir); err == nil {
				dir = abs
			}
		}
		dir = filepath.Clean(dir)
		if folderRoot(dir) {
			a.toast = "不能把整块磁盘当作下载文件夹"
			a.downloadPathDraft = a.downloadFolder()
			a.redraw()
			return
		}
	}
	settings := a.settings
	settings.DownloadFolder = dir
	if err := settings.save(); err != nil {
		a.toast = "保存下载文件夹失败"
		a.downloadPathDraft = a.downloadFolder()
		a.redraw()
		return
	}
	a.settings.DownloadFolder = dir
	a.downloadPathDraft = a.downloadFolder()
	a.downloadsLoaded, a.downloads, a.downloadsErr = false, nil, ""
	a.loadDownloads(true)
	a.redraw()
}

// loadDownloads reads what was saved, and, when asked, reads the folder too
// for files put there by hand. A missing or broken index is rebuilt from the
// folder rather than taking the songs away.
func (a *app) loadDownloads(scan bool) {
	if a.downloadsLoaded && !scan {
		return
	}
	dir, err := a.ensureDownloadFolder()
	if err != nil {
		a.downloadsLoaded, a.downloadsErr = true, "无法打开下载文件夹"
		return
	}
	if a.downloadArtDir == "" {
		a.downloadArtDir = a.downloadCoverDir()
	}
	a.downloadsErr = ""
	items, rebuild, scanErr := a.downloadStore().LoadFolder(dir, scan, a.downloadArtDir)
	if scanErr != nil {
		a.downloadsErr = "无法读取下载文件夹"
	}
	a.downloads = items
	a.downloadsLoaded = true
	a.noteLocalFiles()
	a.fixDownloads()
	if scanErr == nil && rebuild {
		if err := a.saveDownloads(); err != nil {
			a.downloadsErr = "无法保存下载记录"
		}
	}
}

// saveDownloads also refreshes the app's local playback lookup.
func (a *app) saveDownloads() error {
	a.noteLocalFiles()
	return a.downloadStore().SaveFolder(a.downloadFolder(), a.downloads)
}

// downloadCoverDir resolves the platform path before work leaves the UI thread.
func (a *app) downloadCoverDir() string {
	if a.downloadArtDir != "" {
		return a.downloadArtDir
	}
	if dir, err := mygo.App.Path(mygo.PathCache); err == nil {
		return filepath.Join(dir, "download-covers")
	}
	return ""
}

// downloadTracks are the downloaded songs as the player queues them: each
// one plays from its file, whatever NetEase would say of the song now.
func (a *app) downloadTracks() []music.Track {
	tracks := make([]music.Track, len(a.downloads))
	for i, it := range a.downloads {
		tracks[i] = legacy.FromFile(it.Track, it.Path)
	}
	return tracks
}

// downloadBytes is how much the downloaded songs take.
func (a *app) downloadBytes() int64 {
	var total int64
	for _, it := range a.downloads {
		if it.Size > 0 {
			total += it.Size
			continue
		}
		if info, err := os.Stat(it.Path); err == nil {
			total += info.Size()
		}
	}
	return total
}

// downloaded reports whether the song is already saved.
func (a *app) downloaded(ref music.Ref) bool {
	for _, it := range a.downloads {
		if it.Track.Ref() == ref {
			if _, err := os.Stat(it.Path); err == nil {
				return true
			}
		}
	}
	return false
}

// startDownload adds a song to what is downloaded, or says why it cannot.
func (a *app) startDownload(tr music.Track) {
	if tr.LocalPath != "" || tr.IsEpisode() || tr.Source == music.Local {
		return
	}
	if tr.Unavailable {
		a.toast = "这首歌暂时没有下载权限"
		a.redraw()
		return
	}
	a.loadDownloads(false)
	if a.downloaded(tr.Ref()) {
		a.toast = "这首歌已经下载过了"
		a.redraw()
		return
	}
	if a.downloadJob != nil && a.downloadJob.track.Ref() == tr.Ref() {
		a.toast = "这首歌正在下载"
		a.redraw()
		return
	}
	for _, queued := range a.downloadQueue {
		if queued.Ref() == tr.Ref() {
			a.toast = "这首歌已经在下载队列里"
			a.redraw()
			return
		}
	}
	a.downloadQueue = append(a.downloadQueue, tr)
	// Asked again, a song that failed is tried again, not listed twice.
	a.dropFailedDownloads(tr.Ref())
	a.toast = "已加入下载：" + tr.Name
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// pumpDownload starts the next song queued, unless one is downloading.
func (a *app) pumpDownload() {
	if a.downloadJob != nil || len(a.downloadQueue) == 0 {
		return
	}
	dir, err := a.ensureDownloadFolder()
	if err != nil {
		// A drive not plugged in, as one may be: every song waits among
		// those that failed, to be tried again.
		a.toast = "无法创建下载文件夹"
		for _, tr := range a.downloadQueue {
			a.failDownload(tr, "无法创建下载文件夹")
		}
		a.downloadQueue = nil
		return
	}
	tr := a.downloadQueue[0]
	a.downloadQueue = a.downloadQueue[1:]
	level, layout := a.downloadLevel(), a.downloadLayout()
	job := &downloadJob{track: tr}
	a.downloadJob = job
	a.downloadGen++
	gen := a.downloadGen
	ctx, cancel := context.WithCancel(context.Background())
	a.downloadCancel = cancel
	go func() {
		item, err := fetchDownload(ctx, tr, level, dir, layout, func(got, total int64) {
			a.post(func() {
				if gen != a.downloadGen || a.downloadJob == nil {
					return
				}
				a.downloadJob.got, a.downloadJob.total = got, total
			})
		})
		if err == nil {
			item.Tagged = tagDownload(item)
		}
		a.post(func() {
			if gen != a.downloadGen {
				return
			}
			a.finishDownload(item, err)
		})
	}()
}

// finishDownload lists what arrived, or says why it did not, and starts the
// next one queued.
func (a *app) finishDownload(item download.Item, err error) {
	var tr music.Track
	if a.downloadJob != nil {
		tr = a.downloadJob.track
	}
	a.downloadJob, a.downloadCancel = nil, nil
	defer a.saveDownloadQueue()
	switch {
	case err == nil && !local.PathWithin(a.downloadFolder(), item.Path):
		// The folder was changed meanwhile: the song is in the one before,
		// which the list is not of any more.
		if a.downloadStore().Record(item) != nil {
			a.toast = "已下载到之前的文件夹，但下载记录没有保存"
		} else {
			a.toast = "已下载到之前的文件夹：" + item.Track.Name
		}
	case err == nil:
		a.downloads = slices.DeleteFunc(a.downloads, func(old download.Item) bool {
			if local.PathKey(old.Path) == local.PathKey(item.Path) {
				return true
			}
			if !old.ReadOnly && item.Track.Source != music.Local && old.Track.Ref() == item.Track.Ref() {
				_, err := os.Stat(old.Path)
				return os.IsNotExist(err)
			}
			return false
		})
		a.downloads = append([]download.Item{item}, a.downloads...)
		download.SortItems(a.downloads)
		a.downloadsLoaded = true
		if saveErr := a.saveDownloads(); saveErr != nil {
			a.toast = "已下载：" + item.Track.Name + "，但下载记录没有保存"
		} else {
			a.toast = "已下载：" + item.Track.Name
		}
	case errors.Is(err, context.Canceled):
		a.toast = "已取消下载"
	case errors.Is(err, music.ErrNoCopyright):
		a.toast = "这首歌暂无版权，不能下载"
		a.failDownload(tr, "暂无版权")
	case errors.Is(err, music.ErrUnavailable):
		a.toast = "这首歌暂时不能下载"
		a.failDownload(tr, "没有下载权限")
	default:
		a.toast = "下载失败：" + err.Error()
		a.failDownload(tr, err.Error())
	}
	a.pumpDownload()
	a.redraw()
}

// cancelDownload stops the song being saved and goes on with the queue.
func (a *app) cancelDownload() {
	if a.downloadJob == nil {
		return
	}
	if a.downloadCancel != nil {
		a.downloadCancel()
	}
	a.downloadGen++
	a.downloadJob, a.downloadCancel = nil, nil
	a.toast = "已取消下载"
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// pickDownloadFolder asks for another folder, and reads it once chosen.
func (a *app) pickDownloadFolder() {
	start := a.downloadFolder()
	go func() {
		dir, err := chooseDownloadFolder(a.win, start)
		if err != nil || dir == "" {
			return
		}
		a.post(func() { a.setDownloadFolder(dir) })
	}()
}

func (a *app) openDownloadFolder() {
	dir, err := a.ensureDownloadFolder()
	if err == nil {
		err = mygo.Shell.OpenPath(dir)
	}
	if err != nil {
		a.toast = "无法打开下载文件夹"
	}
}

// folderRoot reports whether dir is a whole volume: reading or filling one
// of those is never what the listener meant.
func folderRoot(dir string) bool {
	if vol := filepath.VolumeName(dir); vol != "" {
		return filepath.Clean(dir) == filepath.Clean(vol+string(filepath.Separator))
	}
	return filepath.Clean(dir) == string(filepath.Separator)
}

// downloadedSongActions lists what can be done with a song whose file is
// here: its title or path copied, and its file shown in the file manager.
func (a *app) downloadedSongActions(tr *music.Track) [][]menuAction {
	groups := [][]menuAction{
		{
			{label: "复制歌名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制文件路径", icon: iconCopy, do: func() { copyText(tr.LocalPath) }},
		},
		a.coverActions(songCoverKey(tr.LocalPath), tr.LocalPath),
		{{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(tr.LocalPath) }}},
		{{label: "从本地删除", icon: iconTrash, do: func() { a.confirmDeleteDownload(*tr) }}},
	}
	if again, ok := a.playAgainAction(*tr); ok {
		groups = append([][]menuAction{{again}}, groups...)
	}
	if actions := a.ownLyricsActions(*tr); len(actions) > 0 {
		groups = append(groups, actions)
	}
	return groups
}
