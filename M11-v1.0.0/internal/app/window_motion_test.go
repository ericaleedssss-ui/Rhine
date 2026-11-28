package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Window motion shifts controls without scaling their clips, then settles and preserves input.
func TestWindowMotionSettlesInput(t *testing.T) {
	for _, kind := range []int{windowExpand, windowContract} {
		a := newTestApp()
		a.motion = motionFull
		clicked := 0
		tt := ui.NewTester(func(c *ui.Context) {
			if a.windowMotion.at.IsZero() {
				a.windowMotion = windowMotionState{at: c.Now(), kind: kind}
			}
			root := ui.Box(c).Fill()
			a.animateWindow(c, root)
			root.Children(func() {
				if ui.Button(c, "action").Clicked() {
					clicked++
				}
			})
		}, 400, 280)
		tt.Frame()
		if !tt.FramePending() {
			t.Fatal("motion did not request a frame")
		}
		moving, ok := tt.Find("action")
		if !ok {
			t.Fatal("could not find moving action")
		}
		tt.Advance(time.Second)
		tt.Frame()
		tt.Frame()
		if tt.FramePending() || a.windowMotion.kind != 0 {
			t.Fatal("settled motion kept running")
		}
		settled, ok := tt.Find("action")
		if !ok || moving.W != settled.W || moving.H != settled.H || moving.Y == settled.Y {
			t.Fatalf("window motion should translate the action without scaling it: moving %+v, settled %+v", moving, settled)
		}
		if err := tt.Click("action"); err != nil {
			t.Fatal(err)
		}
		if clicked != 1 {
			t.Fatal("settled transform blocked input")
		}
		a.motion = motionOff
		a.windowMotion.kind = kind
		tt.Frame()
		if tt.FramePending() {
			t.Fatal("disabled motion requested frames")
		}
	}
}
