package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Hovering the rhythm menu used to hide the tabs and move its anchor.
func TestStageMenuKeepsAnchor(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "Test", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Move(600, 100)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("律动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !a.menu.open || !a.menu.nowPlaying || a.menu.native != nil {
		t.Fatal("rhythm menu did not use the detail overlay")
	}
	before := find(t, tt, "菜单")
	tab := find(t, tt, "律动")
	item := find(t, tt, "云阶")
	tt.Move(item.X+item.W/2, item.Y+item.H/2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if after := find(t, tt, "菜单"); after != before {
		t.Fatalf("hover moved menu from %v to %v", before, after)
	}
	if after := find(t, tt, "律动"); after != tab {
		t.Fatalf("hover moved tab from %v to %v", tab, after)
	}
	if err := tt.Click("云阶"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.StageStyle != "partita" || a.menu.open {
		t.Fatal("style selection did not apply and close")
	}
	for _, escape := range []bool{true, false} {
		tt.Advance(time.Second)
		tt.Frame()
		if err := tt.Click("律动"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if escape {
			tt.Key(0, ui.KeyEscape)
		} else {
			tt.ClickAt(1100, 700)
		}
		tt.Frame()
		if a.menu.open {
			t.Fatal("rhythm menu did not dismiss")
		}
	}
}
