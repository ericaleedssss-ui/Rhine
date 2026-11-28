// Adapted from Cloudy v1.3.3 (AGPL-3.0).
package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A wide window at its least height keeps the progress in it as Now
// Playing calms and its cover grows (the user, 1.3.3-test.1: it went
// under the window's foot).
func TestNowPlayingCalmKeepsProgressInWideWindow(t *testing.T) {
	for _, size := range [][2]int{{1400, 580}, {2400, 640}, {1180, 580}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			w, h := size[0], size[1]
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LiquidGlass = false
			a.settings.GlassPanels = false
			a.settings.LyricBlur = false
			a.pl.Cue([]netease.Track{{ID: 1, Name: "Copines", Duration: 200000, Artists: []netease.Artist{{Name: "Aya Nakamura"}}, Album: netease.Album{Name: "NAKAMURA (Deluxe Edition)"}}})
			var lines []lyrics.Line
			for i := 0; i < 3; i++ {
				lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: fmt.Sprintf("第 %d 句歌词在这里", i)})
			}
			a.pl.SetLyrics(lines)
			a.nowPlaying = true
			tt := ui.NewTester(a.view, w, h)
			tt.Move(float32(w)/2, float32(h)/2)
			tt.Frame()
			check := func(when string) {
				r, ok := tt.Find("播放进度")
				if !ok || r.Y+r.H > float32(h)-8 || r.Y < 0 {
					t.Fatalf("%s: progress at %+v (found: %v) in the %d-high window", when, r, ok, h)
				}
			}
			tt.Advance(time.Second)
			tt.Frame()
			check("awake")
			tt.Advance(npCalmStill)
			tt.Frame()
			if !a.more.npCalm.calm {
				t.Fatal("now playing did not enter calm mode")
			}
			for _, step := range []time.Duration{350 * time.Millisecond, 400 * time.Millisecond, time.Second} {
				tt.Advance(step)
				tt.Frame()
				check("calm")
			}
		})
	}
}
