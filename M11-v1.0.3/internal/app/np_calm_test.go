package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Repeated redraws after a pause preserve calm until the pointer enters or clicks.
func TestNowPlayingCalmSurvivesRedraw(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "Test", Duration: 200000})})
	tt := ui.NewTester(func(c *ui.Context) {
		root := ui.Box(c).Size(200, 160)
		a.npCalmness(c, root, root.Hovered())
		root.Children(func() { a.npCalmCover(c) })
	}, 540, 400)
	calm := func(want bool) {
		t.Helper()
		if got := a.more.npCalm.calm; got != want {
			t.Fatalf("calm = %v, want %v", got, want)
		}
	}
	tt.Move(360, 300)
	tt.Frame()
	for range 2 {
		tt.Advance(2 * npCalmAway)
		tt.Frame()
		calm(true)
		moved := a.more.npCalm.moved
		for range 3 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
			calm(true)
		}
		if a.more.npCalm.moved != moved {
			t.Fatal("redraws reset the pointer idle timer")
		}
		tt.Move(100, 100)
		tt.Frame()
		calm(false)
		tt.Advance(2 * npCalmStill)
		tt.Frame()
		calm(true)
		tt.ClickAt(100, 100)
		tt.Frame()
		calm(false)
		tt.Move(360, 300)
		tt.Frame()
	}
}
