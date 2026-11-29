package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/player"
)

// BenchmarkHoldTransition measures a warmed pair of HOLD toggles with the software renderer.
func BenchmarkHoldTransition(b *testing.B) {
	for _, glass := range []bool{true, false} {
		name := "glass"
		if !glass {
			name = "solid"
		}
		b.Run(name, func(b *testing.B) {
			a := newTestApp()
			accentHome(a)
			a.settings.path = filepath.Join(b.TempDir(), "settings.json")
			a.settings.HomeGlass = glass
			a.settings.LiquidGlass = glass
			a.settings.Motion = "full"
			a.settings.BarSpin = false
			a.pl.Restore(player.Session{Queue: a.daily[:1], Order: []int{0}})
			tt := ui.NewTester(a.view, 1280, 780)
			tt.Move(800, 120)
			tt.Advance(time.Second)
			hold := func() { tt.ClickAt(sideIconAxis, 737); tt.Advance(700 * time.Millisecond) }
			hold()
			hold()
			if a.settings.SidebarPinned {
				b.Fatal("fixture failed to toggle HOLD")
			}
			n := a.mk.frame
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				hold()
				hold()
			}
			b.StopTimer()
			b.ReportMetric(float64(a.mk.frame-n)/float64(b.N), "frames/op")
		})
	}
}
