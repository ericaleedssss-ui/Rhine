package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The pinned capsule expands on click and gives its progress control the pointer.
func TestIslandClickAndSeek(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.pl.Cue([]netease.Track{{ID: 7, Name: "成れの果て", Artists: []netease.Artist{{Name: "Trooper Salute"}}, Duration: 395000}})
	n := &notch{a: a, edge: true, winW: islandWindowW, winH: 240}
	a.pl.SetLyrics([]lyrics.Line{{Text: "自由を知って", Translation: "终于懂得自由", Words: []lyrics.Word{
		{Text: "自由", Start: 0, End: time.Second}, {Text: "を知って", Start: time.Second, End: 3 * time.Second},
	}}})
	a.pl.Seek(time.Second)
	tt := ui.NewTester(n.view, islandWindowW, 240)
	tt.Frame()
	if n.island.lyrics.current.translation == nil {
		t.Fatal("the translated line did not reach the capsule painter")
	}
	saveIslandFrame(t, tt, "island-compact")
	tt.ClickAt(islandWindowW/2, islandMiniH/2)
	tt.Advance(islandMorph + 20*time.Millisecond)
	tt.Frame()
	if !n.open {
		t.Fatal("clicking the compact capsule did not expand it")
	}
	saveIslandFrame(t, tt, "island-expanded")
	r, ok := tt.Find("播放进度")
	if !ok || r.W < 150 {
		t.Fatalf("progress control has no usable width: %+v", r)
	}
	tt.ClickAt(r.X+r.W*.5, r.Y+r.H*.5)
	if pos := a.pl.Position(); pos < 190*time.Second || pos > 205*time.Second {
		t.Fatalf("click at halfway sought to %v", pos)
	}
	if err := tt.Click("桌面歌词"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DeskLyrics {
		t.Fatal("the island button did not enable desktop lyrics")
	}
}

func saveIslandFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// A long line rests at both ends and returns without jumping back to the start.
func TestIslandMarquee(t *testing.T) {
	for _, trial := range []struct {
		at   time.Duration
		want float32
	}{
		{500 * time.Millisecond, 0}, {1500 * time.Millisecond, 14}, {2100 * time.Millisecond, 28}, {2850 * time.Millisecond, 14}, {3400 * time.Millisecond, 0},
	} {
		shift, next := islandMarquee(trial.at, 28)
		if shift < trial.want-.01 || shift > trial.want+.01 || next <= 0 {
			t.Errorf("at %v: shift %v, next frame %v, want %v", trial.at, shift, next, trial.want)
		}
	}
}

// A long lyric follows the sung position and keeps its last words visible.
func TestIslandLyricFollowsSungPosition(t *testing.T) {
	for _, trial := range []struct{ text, view, sung, want float32 }{
		{100, 180, 0, 40}, {300, 180, 60, 0}, {300, 180, 140, -50}, {300, 180, 280, -120},
	} {
		if got := islandLyricX(trial.text, trial.view, trial.sung); got != trial.want {
			t.Errorf("%+v produced %v", trial, got)
		}
	}
}
