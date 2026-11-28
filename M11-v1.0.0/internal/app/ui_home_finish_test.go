package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Leaving the rail retains the last expanded radar until another card is hovered.
func TestRadarRapidHover(t *testing.T) {
	a := radarFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 530)
	tt.Frame()
	tt.Frame()
	initial, _ := tt.Find("时光雷达")
	tt.Move(initial.X+20, initial.Y+20)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	expanded, _ := tt.Find("时光雷达")
	if expanded.W <= initial.W {
		t.Fatal("hover did not promote the selected radar")
	}
	tt.Move(1490, 520)
	tt.Advance(time.Second)
	tt.Frame()
	retained, _ := tt.Find("时光雷达")
	private, _ := tt.Find("私人雷达")
	if retained.W <= private.W*2 || a.homeSections.modeRevealed != "radar:1" {
		t.Fatal("leaving the rail lost the selected radar")
	}
	r, _ := tt.Find("新歌雷达")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.homeSections.modeRevealed != "radar:3" {
		t.Fatal("hovering another card did not switch the selection")
	}
}

// Tab reaches every radar and its play control; Enter opens the chosen playlist.
func TestRadarKeyboard(t *testing.T) {
	a := radarFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 530)
	tt.Frame()
	tt.Frame()
	for i := 0; i < 20 && !tt.Focused("神秘雷达"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("神秘雷达") {
		t.Fatal("last radar unreachable")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("播放 神秘雷达") {
		t.Fatal("radar play unreachable")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	if a.route.id != 905 {
		t.Fatal("Enter did not open the selected radar")
	}
}
