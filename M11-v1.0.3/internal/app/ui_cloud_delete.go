package app

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// deleteCloud deletes files from the cloud drive; tests replace it.
var deleteCloud = netease.CloudDelete

// cloudDelete is the dialog that asks before songs leave the cloud drive
// for good (#75): from a song's menu on the drive's page, or its batch.
type cloudDelete struct {
	open   bool
	tracks []netease.Track
	ids    []int64
	size   int64 // the bytes of their files
	busy   bool  // NetEase is deleting them
}

// confirmCloudDelete asks before the files of tracks, those of them in the
// drive, are deleted from it.
func (a *app) confirmCloudDelete(tracks []netease.Track) {
	if a.cloud.deletion.busy || a.profile == nil {
		return
	}
	d := cloudDelete{open: true}
	seen := make(map[int64]bool, len(tracks))
	for _, tr := range tracks {
		if id, size := a.cloud.drive.File(tr); id > 0 && !seen[id] {
			seen[id] = true
			d.ids = append(d.ids, id)
			d.tracks = append(d.tracks, tr)
			d.size += size
		}
	}
	if len(d.tracks) == 0 {
		a.toast = "选中的歌曲不在音乐云盘里"
		a.redraw()
		return
	}
	a.cloud.deletion = d
	a.redraw()
}

// cloudDeleteConfirmed deletes the songs the dialog names. The dialog
// stays, its button busy, until NetEase answers.
func (a *app) cloudDeleteConfirmed() {
	d := &a.cloud.deletion
	if !d.open || d.busy || len(d.ids) == 0 || a.profile == nil {
		return
	}
	ids := d.ids
	ctx := netease.CloudUploadSession()(context.Background())
	remove := deleteCloud
	d.busy = true
	gen := a.accountScope.Current()
	go func() {
		done, err := remove(ctx, ids)
		a.post(func() {
			if a.accountScope.Current() != gen {
				return
			}
			d.busy = false
			if err != nil {
				a.toast = "删除失败，请稍后再试"
				a.redraw()
				return
			}
			d.open = false
			if a.cloud.drive != nil {
				a.cloud.drive.Remove(done)
			}
			if a.batch.songs && a.batch.at.page == pageCloud && len(done) > 0 {
				for _, id := range done {
					delete(a.batch.selected, id)
				}
				if len(a.batch.selected) == 0 {
					a.batch = batchSelection{}
				}
			}
			switch n := len(done); {
			case n == 0:
				a.toast = "云盘没有删除这些歌曲，请稍后再试"
			case n < len(ids):
				a.toast = fmt.Sprintf("已从云盘删除 %d 首，%d 首未删除", n, len(ids)-n)
			default:
				a.toast = fmt.Sprintf("已从云盘删除 %d 首", n)
			}
			// What the drive holds now, its space too, as NetEase counts it.
			a.loadCloud(true)
			a.redraw()
		})
	}()
	a.redraw()
}

func (a *app) cloudDeleteDialog(c *ui.Context) {
	d := &a.cloud.deletion
	open := d.open
	a.dialog(c, "cloud-delete", 0.35, &open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(420).TextColor(ink.text)
		a.pane(panel, 26, false)
		panel.Children(func() {
			body := fmt.Sprintf("确定从音乐云盘删除选中的 %d 首吗？", len(d.tracks))
			if len(d.tracks) == 1 {
				body = fmt.Sprintf("确定从音乐云盘删除“%s”吗？", d.tracks[0].Name)
			}
			body += "云盘里的文件会被永久删除，无法恢复"
			if d.size > 0 {
				body += "，共 " + cloudBytes(d.size)
			}
			body += "。"
			dialogHeader(c, ink, "从云盘删除", body, func() {
				if !d.busy {
					d.open = false
				}
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, d.busy, false).Clicked() && !d.busy {
					d.open = false
				}
				label := "删除"
				if d.busy {
					label = "正在删除…"
				}
				if dangerButton(c.Key("delete"), label, iconTrash, d.busy).Clicked() {
					a.cloudDeleteConfirmed()
				}
			})
		})
	})
	if !open && !d.busy {
		d.open = false
	}
}

// cloudBytes says a size as the drive's usage does.
func cloudBytes(n int64) string {
	if n < 1<<30 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}
