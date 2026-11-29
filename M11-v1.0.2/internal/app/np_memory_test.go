package app

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Closing Now Playing used to keep its background canvas for the whole session.
func TestNowPlayingReleasesBackdrop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "song", Duration: 200000}})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 900, 600)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Image()
	if a.backdropCache.canvas == nil {
		t.Fatal("Now Playing did not create its backdrop")
	}
	old := weak.Make(a.backdropCache.canvas)
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Image()
	if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
		t.Fatal("the closed view retained its backdrop")
	}
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("the closed view's canvas is still referenced")
	}
	runtime.KeepAlive(a)
	runtime.KeepAlive(tt)
}

// Turning off the dynamic scene replaces it with the static pass and clears its audio and fade state.
func TestBackdropStopsWhenDisabled(t *testing.T) {
	a := newTestApp()
	a.settings.Fog, a.settings.FogStyle = true, "bokeh"
	tt := ui.NewTester(func(c *ui.Context) {
		a.backdrop(c, nil, ui.RGB(170, 140, 120))
	}, 320, 180)
	tt.Frame()
	bd := &a.backdropCache
	if bd.canvas == nil || !bd.fog {
		t.Fatal("the dynamic backdrop was not initialized")
	}
	bd.before = ui.NewCanvas(1, 1)
	bd.speed, bd.moved = 1, .04
	bd.beat.was = .7
	a.settings.Fog = false
	tt.Frame()
	if bd.canvas == nil || bd.fog || bd.before != nil || bd.moved != 0 || bd.speed != 0 || bd.beat.was != 0 {
		t.Fatal("switching to static kept the dynamic backdrop active")
	}
	at := bd.at
	tt.Advance(time.Second)
	tt.Frame()
	if bd.at != at {
		t.Fatal("the unchanged static backdrop was redrawn")
	}
}
