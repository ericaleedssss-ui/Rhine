package app

import (
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"os"
	"testing"
	"time"
)

// Dragging the home FM waveform seeks only on release, including outside its bounds.
func TestHomeFMWaveSeek(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "FM", Duration: 200000}})
	a.pl.AttachRadio("fm:DEFAULT", nil)
	a.pl.Hold(10 * time.Second)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineFM(c, 0, 400, 1) }, 400, 240)
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find("私人 FM 播放进度")
	if !ok {
		t.Fatal("waveform unavailable")
	}
	tt.Press(r.X+r.W*.25, r.Y+r.H/2)
	tt.Move(r.X+r.W*.7, r.Y+r.H/2)
	if a.pl.Position() > 11*time.Second {
		t.Fatal("seek happened before release")
	}
	tt.Release(r.X+r.W*.7, r.Y+r.H/2)
	if a.pl.Position() < 130*time.Second || a.pl.Position() > 150*time.Second {
		t.Fatalf("seek position %v", a.pl.Position())
	}
	if a.route.page != pageHome {
		t.Fatal("seeking also opened the FM page")
	}
}

// Empty FM with no playing audio must settle without a synthetic rhythm or continuing redraws.
func TestHomeFMIdleWaveFrames(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineFM(c, 0, 400, 1) }, 400, 240)
	tt.Frame()
	tt.Frame()
	tt.Move(200, 85)
	tt.Frame()
	tt.Move(399, 239)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		if tt.FramePending() {
			t.Fatal("idle waveform requested a frame")
		}
	}
}

// Export idle and paused home FM waveforms, including the island-style hover selection.
func TestHomeFMWaveFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("NM_FRAMES not set")
	}
	for _, has := range []bool{false, true} {
		a := newTestApp()
		name := "fm-idle"
		if has {
			a.pl.Cue([]netease.Track{{ID: 1, Name: "午前の光", Duration: 200000}})
			a.pl.AttachRadio("fm:DEFAULT", nil)
			a.pl.Hold(70 * time.Second)
			name = "fm-hover"
		}
		tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineFM(c, 0, 400, 1) }, 400, 240)
		tt.Frame()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if has {
			tt.Move(220, 85)
			tt.Frame()
		}
		saveHomeAcceptance(t, name, tt.Image())
	}
}
