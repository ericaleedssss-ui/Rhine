package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"os"
	"testing"
	"time"
)

// Entrance availability must never move the scrubber, and a positive count overrides the server's hidden flag.
func TestListeningActionStableLayout(t *testing.T) {
	a := listeningFixture()
	a.settings.Motion = "off"
	a.settings.NpCalm = false
	a.comments = commentState{track: 42, loaded: true, total: 501}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	var scrub, cover ui.Rect
	// The cover-size feedback needs layout passes before comparing states.
	for range 12 {
		tt.Frame()
		tt.Advance(time.Second)
	}
	for i, count := range []int64{0, 40, 1, 0} {
		a.more.listening.count = netease.ListeningCount{OnlineUserCnt: count, ShowEntrance: false}
		for range 6 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		if i == 0 {
			scrub, cover = a.npSpot.scrub, a.npSpot.cover
		} else if a.npSpot.scrub != scrub || a.npSpot.cover != cover {
			t.Fatalf("count %d resized the cover or moved the scrubber", count)
		}
		entry, visible := tt.Find("查看在听图谱")
		if visible != (count > 0) {
			t.Fatalf("count %d entrance visible=%v", count, visible)
		}
		if visible {
			title := a.npSpot.title
			if cover.W <= 0 || entry.Y < cover.Y+cover.H-.5 || entry.Y+entry.H > title.Y+.5 || abs32(entry.X-title.X) > .5 {
				t.Fatalf("entry is outside the cover-to-title gap: cover=%+v entry=%+v title=%+v", cover, entry, title)
			}
		}
		if os.Getenv("NM_FRAMES") != "" {
			saveHomeAcceptance(t, fmt.Sprintf("listening-action-%d", count), tt.Image())
		}
	}
	a.more.listening.count.OnlineUserCnt = 1
	// Test the entry input independently of the expensive software graph.
	tt = ui.NewTester(func(c *ui.Context) { a.listeningAction(c, a.pl.Current(), 20) }, 500, 200)
	tt.Frame()
	r, ok := tt.Find("查看在听图谱")
	if !ok {
		t.Fatal("missing action")
	}
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	s := &a.more.listening
	if !s.active || s.quiet || s.tab || s.nodeAt != s.start {
		t.Fatal("normal action did not use direct dot flight")
	}
	if abs32(s.dot.X-(r.X+3)) > .5 || abs32(s.dot.Y-(r.Y+r.H/2)) > .5 {
		t.Fatalf("flight missed source dot: %+v / %+v", s.dot, r)
	}
}

// Closing the normal graph retargets the flight to the current button dot after layout changes.
func TestListeningActionReturnAnchor(t *testing.T) {
	a := listeningFixture()
	s := &a.more.listening
	s.active, s.closing = true, true
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Left(120).Top(80).Children(func() { a.listeningAction(c, a.pl.Current(), 20) })
	}, 500, 240)
	tt.Frame()
	tt.Frame()
	if abs32(s.dot.X-123) > .5 || abs32(s.dot.Y-98) > .5 {
		t.Fatalf("return dot=%+v", s.dot)
	}
}

// Calm listeners stay above the title with their green dot aligned to its left edge.
func TestListeningCalmEntryAlignment(t *testing.T) {
	for _, width := range []float32{960, 1180, 1920} {
		a := listeningFixture()
		a.npK = 1
		a.motion = motionOff
		tt := ui.NewTester(a.nowPlayingView, int(width), 780)
		tt.Move(width+100, 900)
		for range 12 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		for _, count := range []int64{1, 15, 1680} {
			a.more.listening.count.OnlineUserCnt = count
			for range 3 {
				tt.Frame()
			}
			// The folded normal action retains its accessibility label; inspect
			// the calm overlay separately to avoid selecting that zero-sized node.
			overlay := ui.NewTester(a.listeningQuietEntry, int(width), 780)
			overlay.Frame()
			overlay.Frame()
			r, ok := overlay.Find("查看在听图谱")
			if !ok || !a.more.npCalm.calm {
				t.Fatal("missing calm entrance")
			}
			title, slot := a.npSpot.title, a.more.listening.quietSlot
			if abs32(r.X-title.X) > .5 || abs32(r.Y+r.H/2-slot.Y-slot.H/2) > .5 || r.Y+r.H > title.Y+.5 {
				t.Fatalf("width=%v count=%d entrance=%+v title=%+v slot=%+v", width, count, r, title, slot)
			}
			if os.Getenv("NM_FRAMES") != "" && count == 15 {
				saveHomeAcceptance(t, fmt.Sprintf("listening-calm-aligned-%d", int(width)), tt.Image())
			}
		}
	}
}

// A travelling calm entrance must not open a graph from a stale, invisible hit target.
func TestListeningCalmEntryTransitionInput(t *testing.T) {
	a := listeningFixture()
	s := &a.more.listening
	a.more.npCalm.calm = true
	s.quietSlot = ui.Rect{X: 100, Y: 80, W: 300, H: 20}
	s.entrySource, s.entrySourceOK = ui.Point{X: 40, Y: 150}, true
	tt := ui.NewTester(a.listeningQuietEntry, 500, 240)
	tt.Frame()
	if _, ok := tt.Find("查看在听图谱"); ok {
		t.Fatal("calm target flashed before the normal entrance collapsed")
	}
	s.entryCalm = .5
	tt.Frame()
	tt.Frame()
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	if s.active {
		t.Fatal("travelling entrance accepted input")
	}
	s.entryCalm = 1
	tt.Frame()
	tt.Frame()
	r, _ := tt.Find("查看在听图谱")
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	if !s.active || !s.quiet || abs32(s.dot.X-r.X-3) > .5 || abs32(s.dot.Y-r.Y-r.H/2) > .5 {
		t.Fatalf("settled entrance lost its real flight anchor: dot=%+v button=%+v", s.dot, r)
	}
}

// Export the staggered entrance and its reverse without opening a native window.
func TestListeningCalmEntryMotionFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("NM_FRAMES not set")
	}
	a := listeningFixture()
	a.npK = 1
	tt := ui.NewTester(a.nowPlayingView, 1180, 780)
	tt.Move(1300, 900)
	for range 8 {
		tt.Frame()
	}
	tt.Advance(npCalmAway)
	tt.Frame()
	for i, dt := range []time.Duration{0, 100, 130, 170, 220, 480} {
		tt.Advance(dt * time.Millisecond)
		tt.Frame()
		saveHomeAcceptance(t, fmt.Sprintf("calm-entry-in-%d", i), tt.Image())
	}
	tt.Move(600, 700)
	tt.Frame()
	for i, dt := range []time.Duration{0, 100, 130, 170, 400} {
		tt.Advance(dt * time.Millisecond)
		tt.Frame()
		saveHomeAcceptance(t, fmt.Sprintf("calm-entry-out-%d", i), tt.Image())
	}
}
