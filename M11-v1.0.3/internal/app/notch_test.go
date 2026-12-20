package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// The top edge opens the Windows panel after a dwell and leaving closes it.
func TestNotchWindowsEdgeHover(t *testing.T) {
	a := newTestApp()
	a.settings.Notch = true
	a.pl.Cue([]music.Track{{ID: 7, Name: "Song", Duration: 200000}})
	n := &notch{a: a, edge: true, w0: 200, h0: 32, winW: 480, screenX: 600, screenY: 40 + islandGap}
	now := time.Unix(100, 0)
	for _, pt := range []mygo.Point{{X: 840, Y: 20}, {X: 840, Y: -1}, {X: 700, Y: 0}} {
		if inside, _ := n.updatePointer(pt, now); inside || n.open {
			t.Fatalf("point outside the activation edge was accepted: %+v", pt)
		}
	}
	edge := mygo.Point{X: 840, Y: 0}
	if _, changed := n.updatePointer(edge, now); !changed || n.wakeAt != now || n.open {
		t.Fatal("hover should charge immediately without opening")
	}
	n.updatePointer(edge, now.Add(islandDwell-time.Millisecond))
	if n.open {
		t.Fatal("opened before the delay")
	}
	outside := mygo.Point{X: 300, Y: 500}
	n.updatePointer(outside, now.Add(islandDwell))
	if n.open || !n.wakeAt.IsZero() {
		t.Fatal("leaving early did not cancel")
	}
	now = now.Add(2 * time.Second)
	n.updatePointer(edge, now)
	if _, changed := n.updatePointer(edge, now.Add(islandDwell)); !changed || !n.open {
		t.Fatal("hovering at the center did not open the panel")
	}
	if inside, _ := n.updatePointer(mygo.Point{X: 840, Y: 20}, now.Add(time.Second)); !inside {
		t.Fatal("a top taskbar broke the path into the panel")
	}
	n.scrub.held = true
	n.updatePointer(outside, now.Add(1200*time.Millisecond))
	if !n.open {
		t.Fatal("dragging the progress bar closed the panel")
	}
	n.scrub.held = false
	n.updatePointer(outside, now.Add(1300*time.Millisecond))
	if !n.open {
		t.Fatal("the panel closed before the pointer leave delay")
	}
	if _, changed := n.updatePointer(outside, now.Add(1650*time.Millisecond)); !changed || n.open {
		t.Fatal("the panel stayed open after the pointer left")
	}
}

// The notch, turned off, shows itself as the first song plays, and only
// then; its button keeps it on.
func TestNotchGreetsOnce(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	a.syncWindows()
	if n.hello {
		t.Fatal("greeted before the song played")
	}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	a.syncWindows()
	if !n.hello || !a.settings.NotchGreeted {
		t.Fatal("did not greet as the song played")
	}

	tt := ui.NewTester(n.view, int(n.winW), int(n.winH))
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启迷你模式"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}

	// Turned off again, it does not greet the next song.
	a.settings.Notch = false
	a.pl.Cue([]music.Track{fixtureTrack(8, music.Track{Name: "下一首", Duration: 200000})})
	a.pl.Attach(out)
	a.syncWindows()
	if n.hello {
		t.Error("greeted twice")
	}
}

// The pointer resting on the greeting leaves it as it is, so its button can
// be clicked. It used to open the player, which hid the button, and leaving
// brought it back only to open again as the pointer came back to it.
func TestNotchGreetingKeptUnderPointer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	n.greet()
	if !n.hello {
		t.Fatal("did not greet")
	}

	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	cursorPoint = func() mygo.Point {
		return mygo.Point{X: int(n.screenX + n.winW/2 + 120), Y: int(n.screenY + n.h0 + 28)}
	}
	n.poll()
	n.enteredAt = n.lastInside.Add(-time.Second) // as if it had rested there
	n.poll()
	if n.open {
		t.Fatal("opened the player over the greeting")
	}

	tt := ui.NewTester(n.view, int(n.winW), int(n.winH))
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启迷你模式"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}
}

// With NM_FRAMES set, saves the notch as it greets, growing and grown, and
// the player bar holding a song a login picked up.
func TestFirstUseFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, tt *ui.Tester) {
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "NAINAINAI", Artists: []music.Artist{{Name: "ATARASHII GAKKO!"}}, Duration: 193877})})
	main := ui.NewTester(a.view, 1200, 800) // for the app's colors
	main.Frame()
	tt := ui.NewTester(n.view, int(n.winW), int(n.winH))
	tt.Frame()
	n.greet()
	for _, ms := range []int{120, 600} {
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		save(fmt.Sprintf("notch-hello-%d", ms), tt)
	}

	a.picked = pickedUp{song: neteaseRef(7), heard: "3分钟前在手机上听过"}
	main.Advance(time.Second)
	main.Frame()
	save("pickup-bar", main)
}
