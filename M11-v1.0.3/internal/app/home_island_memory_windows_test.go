package app

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Measure real Windows renderer memory at the same window size and DPI.
func TestNativeHomeIslandMemory(t *testing.T) {
	if os.Getenv("RHINE_NATIVE_MEMORY") != "1" || os.Getenv("RHINE_ISLAND_NATIVE") != "1" {
		t.Skip("requires an interactive Windows desktop")
	}
	type counters struct {
		size, faults                                                                             uint32
		peak, working, peakPaged, paged, peakNonpaged, nonpaged, pagefile, peakPagefile, private uintptr
	}
	getInfo := syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	sample := func(label string) {
		p := counters{size: uint32(unsafe.Sizeof(counters{}))}
		ok, _, err := getInfo.Call(^uintptr(0), uintptr(unsafe.Pointer(&p)), uintptr(p.size))
		if ok == 0 {
			t.Fatal(err)
		}
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		t.Logf("%s: working=%.1f private=%.1f heap=%.1f heap-in-use=%.1f heap-unreleased=%.1f MiB", label, float64(p.working)/(1<<20), float64(p.private)/(1<<20), float64(m.HeapAlloc)/(1<<20), float64(m.HeapInuse)/(1<<20), float64(m.HeapSys-m.HeapReleased)/(1<<20))
	}
	main := func(fn func()) {
		done := make(chan struct{})
		mygo.RunOnMain(func() { fn(); close(done) })
		<-done
	}
	a := rhineM6Fixture(t, "comments")
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	main(func() {
		a.settings.Motion = "off"
		a.settings.SidebarWeather = false
		a.settings.NotchGlassMode = "clear"
		a.settings.NotchPinOpen = true
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Rhine memory QA", Width: 1500, Height: 900, Content: ui.View(a.view)})
		a.win.OnHide(func() {
			a.art.setHidden(true)
			a.scheduleHeavyViewMemory(memoryWindowDelay)
		})
		a.win.OnShow(func() { a.art.setHidden(false) })
		a.initNotch()
		b := a.win.ContentBounds()
		t.Logf("window %dx%d logical, scale %.2f", b.Width, b.Height, mygo.Screen.PrimaryDisplay().ScaleFactor)
	})
	defer main(func() {
		a.quitting = true
		a.viewMemory.stop()
		a.win.Destroy()
		if a.notch.win != nil {
			a.notch.win.Destroy()
		}
		a.tray.Destroy()
	})
	var initial *mygo.Window
	main(func() { initial = a.notch.win })
	if initial != nil {
		t.Fatal("a disabled island created a native window at startup")
	}
	stage := func(label string) {
		time.Sleep(500 * time.Millisecond)
		sample(label + " warm")
		time.Sleep(2800 * time.Millisecond)
		sample(label + " settled")
	}
	main(func() {
		const url = "memory-qa-cover"
		cover := coverTestImage()
		art := &artwork{bmp: ui.NewBitmap(cover), backdrop: ui.NewBitmap(blurImage(cover)), tint: ui.RGB(60, 120, 220)}
		for _, size := range []int{48, 96, 128, 200, 256, 400, 600} {
			key := sizedImage(url, size)
			a.art.add(key, art)
			a.art.add(key+"#backdrop", art)
		}
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "Native QA", Album: music.Album{ImageURL: url}, Artists: []music.Artist{{Name: "Rhine"}}})})
		a.comments = commentState{track: neteaseKey(1), loaded: true}
		a.win.Invalidate()
	})
	stage("playlist, island off")
	main(func() { a.open(route{page: pageHome}); a.win.Invalidate() })
	stage("home, island off")
	main(a.toggleMini)
	stage("mini collapsed")
	main(func() {
		n := a.notch
		n.open = true
		n.place()
		n.win.Invalidate()
	})
	stage("mini expanded")
	main(func() {
		n := a.notch
		n.open = false
		n.place()
		n.dragStart = &islandDrag{moved: true, button: 1}
		n.startIslandDragBackdrop(n.islandDisplay)
	})
	for i := range 45 {
		main(func() {
			n := a.notch
			n.moveIslandDrag(n.screenX+float32(1-2*(i%2)), n.screenY, false)
		})
		time.Sleep(time.Second / 60)
	}
	var dragWidth, dragHeight int
	main(func() {
		if bitmap := a.notch.dragBackdrop.bmp; bitmap != nil {
			dragWidth, dragHeight = bitmap.Size()
		}
	})
	if dragWidth == 0 || dragHeight == 0 {
		t.Fatal("drag backdrop was not captured")
	}
	t.Logf("drag backdrop %dx%d", dragWidth, dragHeight)
	sample("mini moving")
	main(func() {
		n := a.notch
		n.dragStart = nil
		n.clearIslandDragBackdrop()
		n.place()
		n.win.Invalidate()
	})
	stage("mini after movement")
	var window *mygo.Window
	main(func() { window = a.notch.win; a.toggleMini() })
	if window == nil || !window.IsDestroyed() {
		t.Fatal("turning off the island did not destroy its window")
	}
	stage("home, island off again")
	main(a.toggleMini)
	var restored bool
	main(func() { restored = a.notch.win != nil && a.notch.win != window && a.notch.edgeAlpha })
	if !restored {
		t.Fatal("turning the island on again did not restore its transparent window")
	}
	main(a.toggleMini)
	// Keep repainting during the sample to exercise the glass renderer under load.
	active := func(label string) {
		for range 90 {
			main(a.win.Invalidate)
			time.Sleep(time.Second / 60)
		}
		sample(label)
		time.Sleep(2800 * time.Millisecond)
		sample(label + " settled")
	}
	active("home during continuous repaint")
	main(func() { a.settings.LiquidGlass = false; a.win.Invalidate() })
	active("home during continuous repaint, player glass off")
}
