package app

import (
	"time"

	"github.com/egoist/mygo"
)

// applyUserVolume saves the final slider or wheel position after input settles.
func (a *app) applyUserVolume() {
	a.pl.SetVolume(a.volume)
	if a.settings.Volume == a.volume {
		return
	}
	a.settings.Volume = a.volume
	if a.settings.path == "" {
		return
	}
	if a.volumeSave != nil {
		a.volumeSave.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if a.volumeSave == timer {
				a.volumeSave = nil
				a.settings.save()
			}
		})
	})
	a.volumeSave = timer
}

func (a *app) flushVolumeSave() {
	if a.volumeSave != nil {
		a.volumeSave.Stop()
		a.volumeSave = nil
	}
	a.settings.Volume = a.volume
}
