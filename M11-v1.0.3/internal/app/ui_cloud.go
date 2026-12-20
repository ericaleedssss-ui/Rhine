package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// cloudState is the listener's music cloud drive, as the 我的音乐云盘 page
// lists it.
type cloudState struct {
	drive    *music.CloudDrive
	loading  bool
	err      string
	stale    bool // read again once the reading under way is done
	cancel   context.CancelFunc
	deletion cloudDelete
}

func (a *app) resetCloudForAccount() {
	if a.cloud.cancel != nil {
		a.cloud.cancel()
	}
	a.cloud = cloudState{}
}

func (a *app) cloudHasTrack(track music.Track) bool {
	_, ok := a.cloud.drive.File(track)
	return ok
}

// fetchCloud reads the drive of the account's source; tests replace it.
var fetchCloud = func(ctx context.Context) (*music.CloudDrive, error) {
	cloud := accountExtensions().Cloud
	if cloud == nil {
		return nil, music.ErrUnsupported
	}
	d, err := cloud.List(ctx)
	if err == nil && d != nil {
		music.FromSource(accountSource, d.Tracks)
	}
	return d, err
}

// loadCloud reads the drive once, or again with again.
func (a *app) loadCloud(again bool) {
	s := &a.cloud
	if s.loading && again {
		s.stale = true
	}
	if a.profile == nil || s.loading || (!again && (s.drive != nil || s.err != "")) {
		return
	}
	s.loading, s.err = true, ""
	gen := a.accountScope.Current()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	fetch := fetchCloud
	go func() {
		defer cancel()
		drive, err := fetch(ctx)
		a.post(func() {
			if a.accountScope.Current() != gen {
				return
			}
			s.loading = false
			s.cancel = nil
			if s.stale {
				s.stale = false
				defer a.loadCloud(true)
			}
			if err != nil {
				s.err = "无法读取音乐云盘，请检查网络后重试"
				return
			}
			s.drive = drive
		})
	}()
}

// cloudUsage says how much of the drive the songs take.
func cloudUsage(d *music.CloudDrive) string {
	if d.Max <= 0 {
		return fmt.Sprintf("%d 首", len(d.Tracks))
	}
	return fmt.Sprintf("%d 首 · 已用 %s / %s", len(d.Tracks), cloudBytes(d.Used), cloudBytes(d.Max))
}

// cloudPage lists the signed-in listener's uploads.
func (a *app) cloudPage(c *ui.Context) {
	s := &a.cloud
	if a.profile == nil {
		a.trackRows(c, nil, false, func(c *ui.Context) {
			p := a.pal
			a.heading(c, "我的音乐云盘", "登录后可播放和上传音乐")
			if pillButton(c.Key("sign-in"), iconUser, "登录"+accountSourceName(), p.accent, p.onAccent).Clicked() {
				a.openLogin()
			}
		})
		return
	}
	a.loadCloud(false)
	if s.drive == nil {
		a.trackRows(c, nil, false, func(c *ui.Context) {
			a.heading(c, "我的音乐云盘", "")
			if s.err == "" {
				a.empty(c, "正在读取音乐云盘…")
			} else {
				a.empty(c, s.err)
				p := a.pal
				if pillButton(c.Key("retry"), iconReload, "重新读取", p.hover.Over(p.bg), p.text).Clicked() {
					a.loadCloud(true)
				}
			}
		})
		return
	}
	tracks := s.drive.Tracks
	header := func(c *ui.Context) {
		covers := listCovers(tracks)
		cover := ""
		if len(covers) > 0 {
			cover = covers[0]
		}
		a.listHeader(c, listHead{kind: "云盘", title: "我的音乐云盘", meta: cloudUsage(s.drive), warn: s.err, cover: cover, covers: covers, tracks: tracks,
			buttons: func(c *ui.Context, _ bool) {
				if accountExtensions().Cloud != nil && a.collectionAction(c.Key("upload"), iconUpload, "上传音乐", false).Clicked() {
					a.pickUploads()
				}
				queueLabel := "上传列表"
				if q := &a.up.queue; q.running != nil && q.size > 0 && q.done > 0 {
					queueLabel = fmt.Sprintf("上传中 %d%%", q.done*100/q.size)
				}
				if a.listQueueButton(c.Key("uploads"), queueLabel, a.uploadQueueCount()).Clicked() {
					a.openUploadQueue()
				}
				a.batchEntry(c)
			}, more: func() [][]menuAction {
				return [][]menuAction{{{label: "刷新", icon: iconReload, do: func() { a.loadCloud(true) }}}}
			},
		})
	}
	if len(tracks) == 0 {
		a.trackRows(c, nil, true, header, func(c *ui.Context) {
			a.empty(c, "云盘里还没有歌曲，点「上传音乐」把电脑里的歌传上来")
		})
		return
	}
	a.toolRows(c, tracks, true, header)
}

