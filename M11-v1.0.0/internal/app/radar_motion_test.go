package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Rapid hover used to restart a slow entrance, making the rail lag behind input.
func TestRadarHoverResponse(t *testing.T) {
	a := radarFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 530)
	tt.Frame()
	tt.Frame()
	initial, _ := tt.Find("时光雷达")
	tt.Move(initial.X+initial.W/2, initial.Y+20)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	response, _ := tt.Find("时光雷达")
	if response.W-initial.W < initial.W*(radarExpandRatio-1)*.2 {
		t.Fatal("hover has not made visible progress after 80ms")
	}
	for _, index := range []int{4, 2, 5, 1, 3} {
		r, _ := tt.Find(netease.RadarNames[index])
		tt.Move(r.X+r.W/2, r.Y+20)
		tt.Frame()
		for range 9 {
			tt.Advance(time.Second / 120)
			tt.Frame()
			var previous ui.Rect
			for i, name := range netease.RadarNames {
				card, _ := tt.Find(name)
				if card.W <= 0 || (i > 0 && card.X < previous.X+previous.W+11.5) {
					t.Fatalf("cards overlap during interrupted hover: %s %+v after %+v", name, card, previous)
				}
				previous = card
			}
		}
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.homeSections.modeRevealed != "radar:3" {
		t.Fatal("interrupted transition lost the last hovered card")
	}
	if tt.FramePending() {
		t.Fatal("hover did not settle")
	}
}
