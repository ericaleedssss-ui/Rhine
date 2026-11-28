package app

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/player"
)

// The relocated mode button cycles modes without changing volume; mute and drag remain independent.
func TestNowPlayingVolumeModeInput(t *testing.T) {
	for _, width := range []float32{280, 336, 500} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.volume = 0.5
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(width).Children(func() {
					a.npTransport(c, white, 28)
					a.npVolume(c, width, white, white.Alpha(.18), white, white.Alpha(.45), white)
				})
			}, int(width), 180)
			tt.Frame()
			for _, want := range []player.PlayMode{player.ModeLoop, player.ModeOne, player.ModeShuffle, player.ModeOrder} {
				if err := tt.Click(a.pl.Mode().Name()); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.pl.Mode() != want || a.volume != .5 {
					t.Fatalf("mode=%v volume=%v", a.pl.Mode(), a.volume)
				}
			}
			for _, want := range []float64{0, .5} {
				if err := tt.Click("静音"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.volume != want || a.pl.Mode() != player.ModeOrder {
					t.Fatalf("mute volume=%v mode=%v", a.volume, a.pl.Mode())
				}
			}
			r, ok := tt.Find("音量")
			if !ok {
				t.Fatal("missing volume slider")
			}
			tt.Press(r.X+r.W/2, r.Y+r.H/2)
			tt.Move(r.X+r.W*.75, r.Y+r.H/2)
			tt.Release(r.X+r.W*.75, r.Y+r.H/2)
			tt.Frame()
			if math.Abs(a.volume-.75) > .02 || a.pl.Mode() != player.ModeOrder {
				t.Fatalf("drag volume=%v mode=%v", a.volume, a.pl.Mode())
			}
		})
	}
}

// Compact lyric tools align under the speaker and mode instead of overflowing the column.
func TestNowPlayingLyricToolsAlignWithVolume(t *testing.T) {
	for _, size := range [][2]int{{960, 580}, {1180, 780}, {1920, 1080}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := listeningFixture()
			a.settings.NpCalm = false
			a.motion, a.npK = motionOff, 1
			a.pl.SetLyrics([]lyrics.Line{{Text: "First"}, {Text: "Next"}})
			tt := ui.NewTester(a.nowPlayingView, size[0], size[1])
			tt.Move(float32(size[0]-80), 100)
			for range 6 {
				tt.Frame()
			}
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing %s", label)
				}
				return r
			}
			mute, mode := find("静音"), find(a.pl.Mode().Name())
			first, last := find("歌词字号减小"), find("更多歌词设置")
			if left, right := first.X-mute.X, mode.X+mode.W-last.X-last.W; math.Abs(float64(left-3)) > 1 || math.Abs(float64(right-3)) > 1 {
				t.Fatalf("tools do not align with volume: left inset %.1f right inset %.1f", left, right)
			}
			if first.Y < mute.Y+mute.H || last.Y+last.H > float32(size[1]) {
				t.Fatalf("tools are not below volume inside the window: mute=%+v first=%+v last=%+v", mute, first, last)
			}
		})
	}
}
