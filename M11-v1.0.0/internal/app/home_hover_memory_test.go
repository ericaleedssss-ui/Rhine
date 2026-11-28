package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"os"
	"runtime"
	"testing"
	"time"
)

// Measure warmed hover allocations separately from first-use fonts and artwork.
func TestHomeHoverMemory(t *testing.T) {
	if os.Getenv("NM_HOVER_MEMORY") == "" {
		t.Skip("set NM_HOVER_MEMORY to measure allocations")
	}
	for _, section := range []string{"radar", "rank"} {
		t.Run(section, func(t *testing.T) {
			a := radarFixture(t)
			tt := ui.NewTester(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				if section == "radar" {
					a.rhineRadar(c, 1450, 1)
				} else {
					a.rhineRank(c, 0, 300, 1)
				}
			}, 1500, 540)
			tt.Frame()
			tt.Frame()
			sweep := func() {
				for i := 0; i < 6; i++ {
					label := netease.RadarNames[i]
					if section == "rank" {
						label = fmt.Sprintf("播放第 %d 名：榜单曲目 %d", i+1, i+1)
					}
					r, ok := tt.Find(label)
					if !ok {
						t.Fatal(label)
					}
					tt.Move(r.X+r.W/2, r.Y+15)
					tt.Frame()
					tt.Advance(100 * time.Millisecond)
					tt.Frame()
				}
				tt.Move(1490, 535)
				tt.Advance(time.Second)
				tt.Frame()
			}
			sweep()
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for range 10 {
				sweep()
			}
			runtime.ReadMemStats(&after)
			t.Logf("ten sweeps: allocated %.2f MiB, %d allocations", float64(after.TotalAlloc-before.TotalAlloc)/(1<<20), after.Mallocs-before.Mallocs)
			runtime.GC()
			runtime.ReadMemStats(&after)
			t.Logf("retained delta: %.2f MiB", (float64(after.HeapAlloc)-float64(before.HeapAlloc))/(1<<20))
		})
	}
}
