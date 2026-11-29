package app

import (
	_ "embed"
	"log"
)

//go:embed tray/rhine-light-paused.png
var rhineTrayLightPaused []byte

//go:embed tray/rhine-light-playing.png
var rhineTrayLightPlaying []byte

//go:embed tray/rhine-dark-paused.png
var rhineTrayDarkPaused []byte

//go:embed tray/rhine-dark-playing.png
var rhineTrayDarkPlaying []byte

var rhineTrayIcons = [...][]byte{nil, rhineTrayLightPaused, rhineTrayLightPlaying, rhineTrayDarkPaused, rhineTrayDarkPlaying}

func initialTrayIcon([]byte) []byte { return rhineTrayDarkPaused }

func (a *app) syncTrayIcon() {
	if a.tray == nil || a.pl == nil {
		return
	}
	next := 1
	if a.thumbDark {
		next += 2
	}
	if a.pl.Playing() {
		next++
	}
	if next != a.trayIconAt {
		if err := a.tray.SetIcon(rhineTrayIcons[next], false); err != nil {
			log.Println("tray icon:", err)
			return
		}
		a.trayIconAt = next
	}
}
