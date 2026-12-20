package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/picture"
)

// The two windows replace each other, even with the old background option
// saved. Both directions travel between the main bar and the compact capsule.
func TestMiniModeNativeRoundTrip(t *testing.T) {
	if os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	art, _ := loadCinemaQA(t)
	a := newTestApp()
	seedCinemaQA(a, art)
	a.pl.SetLyrics([]lyrics.Line{
		{At: 12 * time.Second, End: 18 * time.Second, Text: "落日慢慢经过这座城"},
		{At: 22 * time.Second, End: 30 * time.Second, Text: "黄昏停在屋檐与云层相交的地方", Translation: "Dusk pauses where the eaves meet the clouds"},
		{At: 31 * time.Second, End: 36 * time.Second, Text: "晚风把故事轻声唱给你听"},
	})
	a.art.art[picture.Sized(cinemaQACoverURL, 120)] = art
	a.comments = commentState{track: neteaseKey(9), loaded: true, hot: []music.Comment{{ID: "1", Text: "黄昏的风从屋檐下吹来。", Likes: 318}}}
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.settings.NotchScale, a.settings.NotchPinOpen = 1, true
	a.settings.NotchPosition = &islandPosition{X: .78, Y: .11}
	a.motion = motionFull
	a.opaqueGlass = true
	frames := os.Getenv("RHINE_ISLAND_FRAMES")
	// All state changes and snapshots share the app's UI thread.
	onMain := func(fn func()) {
		done := make(chan struct{})
		mygo.RunOnMain(func() { defer close(done); fn() })
		<-done
	}
	var n *notch
	var pointer = cursorPoint
	onMain(func() {
		d := mygo.Screen.PrimaryDisplay().WorkArea
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Rhine Mini QA", Hidden: true, Width: min(1080, d.Width), Height: min(750, d.Height-80), X: d.X, Y: d.Y + 70, Content: ui.View(a.view)})
		a.win.OnHide(func() { a.scheduleHeavyViewMemory(memoryWindowDelay) })
		a.initNotch()
		n = a.notch
		cursorPoint = func() mygo.Point { return mygo.Point{X: d.X, Y: d.Y} }
		a.win.Show()
	})
	t.Cleanup(func() {
		onMain(func() {
			a.quitting = true
			a.viewMemory.stop()
			cursorPoint = pointer
			a.stopMiniFlight()
			a.closeTrayPopup()
			if n.win != nil {
				n.win.Destroy()
			}
			if a.tray != nil {
				a.tray.Destroy()
			}
			a.win.Destroy()
		})
	})
	wait := func(label string, ready func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(15 * time.Millisecond) {
			ok := false
			onMain(func() { ok = ready() })
			if ok {
				return
			}
		}
		t.Fatalf("timed out waiting for %s", label)
	}
	desktop := func(w *mygo.Window, name string) error {
		if frames == "" {
			return nil
		}
		img := captureBehind(w.NativeHandle())
		if img == nil {
			return fmt.Errorf("no pixels for %s", name)
		}
		return saveNativeCinemaFrame(img, img.Bounds(), name)
	}
	capture := func(fn func() error) {
		t.Helper()
		var err error
		onMain(func() { err = fn() })
		if err != nil {
			t.Fatal(err)
		}
	}
	click := func(w *mygo.Window, label string) {
		t.Helper()
		view, err := w.Automate(mygo.AutomationInput{Action: "inspect"})
		if err != nil {
			t.Fatal(err)
		}
		for _, node := range view.Nodes {
			if node.Label == label && !node.Disabled && !node.Offscreen && node.Role == "button" {
				if _, err := w.Automate(mygo.AutomationInput{Action: "click", Element: node.ID}); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("no usable %q button", label)
	}
	wait("main player bar without a background capsule", func() bool {
		return a.barBox.W > 0 && a.win.IsVisible() && n.win == nil
	})
	capture(func() error { return desktop(a.win, "01-main") })
	click(a.win, "迷你模式")
	wait("visible traveling silhouette with the main window already hidden", func() bool {
		m := a.mini.flight
		return m != nil && m.win.IsVisible() && !a.win.IsVisible() && !m.at.IsZero() && time.Since(m.at) >= 70*time.Millisecond
	})
	capture(func() error {
		if a.mini.flight == nil {
			return fmt.Errorf("mini flight ended before capture")
		}
		return desktop(a.mini.flight.win, "02-flight")
	})
	wait("collapsed mini HWND and hidden main window", func() bool {
		return a.mini.present() && a.mini.flight == nil && !n.open && n.win != nil && n.win.IsVisible() && !a.win.IsVisible()
	})
	var mini *mygo.Window
	onMain(func() { mini = n.win })
	capture(func() error { return desktop(mini, "03-mini-capsule") })
	onMain(func() {
		cursorPoint = func() mygo.Point {
			return mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY + 22)}
		}
	})
	click(mini, "展开迷你播放器")
	wait("click expanded the capsule", func() bool { return n.open })
	time.Sleep(islandMorph + 160*time.Millisecond)
	capture(func() error {
		lines, loaded := a.pl.Lyrics()
		if cm, _ := a.quietComment(a.pl.Current(), lines, loaded, a.pl.Position()); cm != nil {
			return fmt.Errorf("sung fixture unexpectedly covered by a hot comment")
		}
		if frames == "" {
			return nil
		}
		img, panel, err := nativeCinemaCapture(n, n.islandZoom())
		if err != nil {
			return err
		}
		return saveNativeCinemaFrame(img, panel, "03-mini-lyrics")
	})
	onMain(func() { a.pl.Seek(5 * time.Second); n.win.Invalidate() })
	time.Sleep(400 * time.Millisecond)
	capture(func() error {
		if frames == "" {
			return nil
		}
		img, panel, err := nativeCinemaCapture(n, n.islandZoom())
		if err != nil {
			return err
		}
		return saveNativeCinemaFrame(img, panel, "04-mini-comment")
	})
	var compactHWND uintptr
	onMain(func() {
		compactHWND = mini.NativeHandle()
		n.setIslandScale(1.4)
	})
	wait("larger scale resizes the backing surface on the original HWND", func() bool {
		w, h := mini.ContentSize()
		return n.win == mini && n.win.NativeHandle() == compactHWND && w == islandWindowW && h == islandWindowH
	})
	time.Sleep(islandMorph + 100*time.Millisecond)
	capture(func() error {
		if frames == "" {
			return nil
		}
		img, panel, err := nativeCinemaCapture(n, n.islandZoom())
		if err != nil {
			return err
		}
		return saveNativeCinemaFrame(img, panel, "06-mini-140-percent")
	})
	wait("hidden main renderer reclamation", func() bool { return !a.viewMemory.last.IsZero() })
	var capsuleHeight float32
	onMain(func() { capsuleHeight = islandMiniH * n.islandZoom() })
	click(mini, "返回主窗口")
	wait("expanded panel folded to a visible capsule before flight", func() bool {
		fold := a.mini.fold
		return fold != nil && fold.ready && !n.open && n.win == mini && mini.IsVisible() &&
			a.mini.flight == nil && !a.win.IsVisible()
	})
	capture(func() error { return desktop(mini, "05-return-folded") })
	wait("returning capsule with both regular windows hidden", func() bool {
		m := a.mini.flight
		return m != nil && !m.toMini && m.box[1].H == capsuleHeight &&
			m.win.IsVisible() && !m.at.IsZero() && time.Since(m.at) >= 70*time.Millisecond &&
			!a.win.IsVisible() && n.win == nil
	})
	capture(func() error {
		if a.mini.flight == nil {
			return fmt.Errorf("return flight ended before capture")
		}
		return desktop(a.mini.flight.win, "05-return-flight")
	})
	wait("main window appears during the latter part of the flight", func() bool {
		m := a.mini.flight
		return m != nil && m.mainShown && a.win.IsVisible() && n.win == nil
	})
	wait("restored main and closed temporary mini", func() bool {
		return !a.nowPlaying && a.win.IsVisible() && !a.mini.active && a.mini.flight == nil && n.win == nil && a.settings.NotchPinOpen
	})
	capture(func() error { return desktop(a.win, "05-returned") })
	onMain(func() {
		a.settings.Motion = "lite"
		a.motion = motionLite
		cursorPoint = func() mygo.Point { return mygo.Point{} }
	})
	click(a.win, "迷你模式")
	wait("short animation to mini mode", func() bool {
		m := a.mini.flight
		return m != nil && m.win.IsVisible() && !m.at.IsZero() && time.Since(m.at) >= 90*time.Millisecond && m.duration < miniFlightTime &&
			!a.win.IsVisible() && n.win == nil
	})
	capture(func() error {
		if a.mini.flight == nil {
			return fmt.Errorf("short mini flight ended before capture")
		}
		return desktop(a.mini.flight.win, "05-lite-flight")
	})
	wait("second entry starts collapsed", func() bool {
		return a.mini.flight == nil && n.win != nil && n.win.IsVisible() && !a.win.IsVisible() && !n.open
	})
	onMain(a.showMain)
	wait("return from the collapsed capsule also dismisses mini mode", func() bool {
		return a.win.IsVisible() && n.win == nil && !a.mini.active && a.mini.flight == nil
	})
	if frames != "" {
		onMain(func() {
			a.settingsOpen, a.settingsTab, a.settingsQuery = true, settingsSystem, "迷你模式"
			a.redraw()
		})
		time.Sleep(400 * time.Millisecond)
		capture(func() error { return desktop(a.win, "07-settings") })
		// Also keep reproducible control snapshots when desktop overlays obscure a shot.
		png, err := a.win.AutomationCapture()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(frames, "07-settings-content.png"), png, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
