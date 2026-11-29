package app

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

func (a *app) listenForAudioDrops() {
	a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.playLocalFiles(slices.Clone(e.Paths)) })
}

func (a *app) openWithAudio(path string) {
	if a.pl == nil || !local.Playable(filepath.Ext(path)) {
		return
	}

	a.showMain()
	a.playLocalFiles([]string{path})
}

func (a *app) playLocalFiles(paths []string) {
	req := a.requestPlay()
	artDir := a.downloadArtDir
	go func() {
		converter := app{downloadArtDir: artDir}
		tracks := make([]netease.Track, 0, len(paths))
		for _, path := range paths {
			if !local.Playable(filepath.Ext(path)) {
				continue
			}
			if song, err := local.Read(path); err == nil {
				tracks = append(tracks, converter.downloadFileTrack(*song))
			}
		}
		a.post(func() {
			if a.quitting || !a.acceptPlay(req) {
				return
			}
			if len(tracks) == 0 {
				a.toast = "没有找到支持的音频文件"
				return
			}
			a.restored = true
			a.pl.PlayQueue(tracks, 0)
			if ignored := len(paths) - len(tracks); ignored > 0 {
				a.toast = fmt.Sprintf("已跳过 %d 个无法导入的文件", ignored)
			}
		})
	}()
}
