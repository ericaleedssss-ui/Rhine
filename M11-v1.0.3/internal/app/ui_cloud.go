package app

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// cloudState is the listener's music cloud drive, as the 我的音乐云盘 page
// lists it.
type cloudState struct {
	drive    *netease.CloudDrive
	loading  bool
	err      string
	stale    bool // read again once the reading under way is done
	cancel   context.CancelFunc
	deletion cloudDelete
}

// fetchCloud reads the drive; tests replace it.
var fetchCloud = netease.CloudSongs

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
func cloudUsage(d *netease.CloudDrive) string {
	if d.Max <= 0 {
		return fmt.Sprintf("%d 首", len(d.Songs))
	}
	return fmt.Sprintf("%d 首 · 已用 %s / %s", len(d.Songs), cloudBytes(d.Used), cloudBytes(d.Max))
}

// cloudPage lists the signed-in listener's uploads.
func (a *app) cloudPage(c *ui.Context) {
	s := &a.cloud
	if a.profile == nil {
		a.trackRows(c, nil, false, func(c *ui.Context) {
			p := a.pal
			a.heading(c, "我的音乐云盘", "登录后可播放和上传音乐")
			if pillButton(c.Key("sign-in"), iconUser, "登录网易云", p.accent, p.onAccent).Clicked() {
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
	tracks := s.drive.Songs
	header := func(c *ui.Context) {
		p := a.pal
		a.heading(c, "我的音乐云盘", cloudUsage(s.drive))
		if s.err != "" {
			ui.Text(c, s.err).FontSize(12).TextColor(p.muted).Margin(0, 0, 8, 0)
		}
		ui.Row(c).Wrap().GapX(10).GapY(8).Margin(0, 0, 18, 0).Children(func() {
			if len(tracks) > 0 {
				if pillButton(c.Key("play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
					a.playList(tracks, false)
				}
				if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
					a.playList(tracks, true)
				}
			}
			if pillButton(c.Key("upload"), iconUpload, "上传音乐", p.hover.Over(p.bg), p.text).Clicked() {
				a.pickUploads()
			}
			queueLabel := "上传列表"
			if n := a.uploadQueueCount(); n > 0 {
				queueLabel = fmt.Sprintf("上传列表 %d", n)
				if q := &a.up.queue; q.running != nil && q.size > 0 && q.done > 0 {
					queueLabel += fmt.Sprintf(" · %d%%", q.done*100/q.size)
				}
			}
			if pillButton(c.Key("uploads"), iconQueue, queueLabel, p.hover.Over(p.bg), p.text).Clicked() {
				a.openUploadQueue()
			}
			a.batchEntry(c)
			label := "刷新"
			if s.loading {
				label = "正在刷新…"
			}
			if pillButton(c.Key("reload"), iconReload, label, p.hover.Over(p.bg), p.text).Clicked() {
				a.loadCloud(true)
			}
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
