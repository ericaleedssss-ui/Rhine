package app

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The pinned capsule expands on click and gives its progress control the pointer.
func TestIslandClickAndSeek(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.pl.Cue([]netease.Track{{ID: 7, Name: "成れの果て", Artists: []netease.Artist{{Name: "Trooper Salute"}}, Duration: 395000}})
	n := &notch{a: a, edge: true, winW: islandWindowW, winH: 240}
	a.pl.SetLyrics([]lyrics.Line{{Text: "自由を知って", Translation: "终于懂得自由", Words: []lyrics.Word{
		{Text: "自由", Start: 0, End: time.Second}, {Text: "を知って", Start: time.Second, End: 3 * time.Second},
	}}})
	a.pl.Seek(time.Second)
	tt := ui.NewTester(n.view, islandWindowW, 240)
	tt.Frame()
	if n.island.lyrics.current.translation == nil {
		t.Fatal("the translated line did not reach the capsule painter")
	}
	saveIslandFrame(t, tt, "island-compact")
	if err := tt.Click("展开迷你播放器"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(islandMorph + 20*time.Millisecond)
	tt.Frame()
	if !n.open {
		t.Fatal("clicking the compact capsule did not expand it")
	}
	saveIslandFrame(t, tt, "island-expanded")
	r, ok := tt.Find("播放进度")
	if !ok || r.W < 150 {
		t.Fatalf("progress control has no usable width: %+v", r)
	}
	tt.ClickAt(r.X+r.W*.5, r.Y+r.H*.5)
	if pos := a.pl.Position(); pos < 190*time.Second || pos > 205*time.Second {
		t.Fatalf("click at halfway sought to %v", pos)
	}
	if err := tt.Click("桌面歌词"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DeskLyrics {
		t.Fatal("the island button did not enable desktop lyrics")
	}
}

func saveIslandFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("RHINE_ISLAND_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// A long line rests at both ends and returns without jumping back to the start.
func TestIslandMarquee(t *testing.T) {
	for _, trial := range []struct {
		at   time.Duration
		want float32
	}{
		{500 * time.Millisecond, 0}, {1450 * time.Millisecond, 14}, {2100 * time.Millisecond, 28}, {3950 * time.Millisecond, 14}, {5 * time.Second, 0},
	} {
		shift, next := islandMarquee(trial.at, 28)
		if shift < trial.want-.01 || shift > trial.want+.01 || (next == 0) != (trial.at >= 5*time.Second) {
			t.Errorf("at %v: shift %v, next frame %v, want %v", trial.at, shift, next, trial.want)
		}
	}
}

// Temporary moves leave the saved home alone; Shift saves the destination.
func TestIslandDirectAdjust(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Notch, a.settings.NotchVirtual = true, true
	display := mygo.Display{WorkArea: mygo.Rectangle{Width: 1200, Height: 800}}
	n := &notch{a: a, edge: true, winW: islandWindowW, winH: 260, islandDisplay: display}
	original := cursorPoint
	defer func() { cursorPoint = original }()
	point := mygo.Point{X: 330, Y: 20}
	cursorPoint = func() mygo.Point { return point }
	now := time.Now()
	for _, open := range []bool{false, true} {
		n.open = open
		for _, mods := range []ui.Modifiers{0, ui.Shift} {
			n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Mods: mods, Time: now})
			point.X += 65
			point.Y += 90
			n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerMove, Button: 1, Mods: mods, Time: now})
			n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1, Mods: mods, Time: now})
			if n.open != open || (mods == 0 && n.currentPos == nil) || (mods == ui.Shift && (a.settings.NotchPosition == nil || n.currentPos != nil)) {
				t.Fatal("drag changed the wrong state")
			}
			if mods == 0 {
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 2, Time: now})
				n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 2, Time: now})
				if n.returnMove == nil || n.currentPos != nil || n.open != open {
					t.Fatal("middle click did not return home")
				}
				n.advanceIslandReturn(now.Add(250 * time.Millisecond))
			}
		}
	}
	n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, Time: now})
	n.islandDragInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1, Time: now})
	if n.sheet != islandSettingsSheet {
		t.Fatal("right click did not open in-place settings")
	}
	tt := ui.NewTester(n.islandAdjustView, islandSettingsW, islandSettingsH)
	tt.Frame()
	if err := tt.Click("亮色玻璃"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err = json.Unmarshal(raw, &saved); err != nil || !saved.NotchLightGlass || n.islandInk().dark {
		t.Fatal("light glass did not apply and persist")
	}
	if err = tt.Click("暗色玻璃"); err != nil {
		t.Fatal(err)
	}
	if a.settings.NotchLightGlass || !n.islandInk().dark {
		t.Fatal("dark glass did not apply")
	}
	if err := tt.Click("放大灵动岛"); err != nil {
		t.Fatal(err)
	}
	if a.settings.NotchScale != 1.05 {
		t.Fatal("scale was not saved")
	}
	home := a.settings.NotchPosition
	if err := tt.Click("恢复默认尺寸"); err != nil {
		t.Fatal(err)
	}
	if a.settings.NotchScale != 1 || a.settings.NotchPosition != home {
		t.Fatal("reset must change scale only")
	}
	if err := tt.Click("放大灵动岛"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("恢复默认位置"); err != nil {
		t.Fatal(err)
	}
	if a.settings.NotchPosition != nil || n.currentPos != nil || a.settings.NotchScale != 1.05 {
		t.Fatal("reset position must clear both offsets and keep scale")
	}
	if n.returnMove == nil {
		t.Fatal("reset position must animate")
	}
	n.advanceIslandReturn(n.returnMove.start.Add(islandReturnDuration))
	if n.screenX != (float32(display.WorkArea.Width)-n.winW)/2 || n.screenY != islandGap {
		t.Fatalf("default position must be centered at the top, got %v, %v", n.screenX, n.screenY)
	}
	saveIslandFrame(t, tt, "settings-menu")
	if err := tt.Click("关闭灵动岛"); err != nil {
		t.Fatal(err)
	}
	if a.settings.Notch {
		t.Fatal("the island menu did not turn the island off")
	}
}

// Selecting the system output returns to the expanded player in the same window.
func TestIslandOutputMenu(t *testing.T) {
	a := newTestApp()
	a.settings.OutputDevice = "second"
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	n.showIslandSheet(islandOutputSheet)
	n.outputDevices = []audio.Output{{ID: "second", Name: "扬声器"}}
	tt := ui.NewTester(n.view, islandWindowW, islandWindowH)
	tt.Frame()
	if err := tt.Click("跟随系统默认"); err != nil {
		t.Fatal(err)
	}
	if a.settings.OutputDevice != "" || n.sheet != islandNoSheet || !n.open {
		t.Fatal("output selection did not return to the player")
	}
}

// A long lyric follows the sung position and keeps its last words visible.
func TestIslandLyricFollowsSungPosition(t *testing.T) {
	for _, trial := range []struct{ text, view, sung, want float32 }{
		{100, 180, 0, 40}, {300, 180, 60, 0}, {300, 180, 140, -50}, {300, 180, 280, -120},
	} {
		if got := islandLyricX(trial.text, trial.view, trial.sung); got != trial.want {
			t.Errorf("%+v produced %v", trial, got)
		}
	}
}

// Renders all visual states (dark/light composed glass, compact/expanded/settings/outputs
// and docked taskbar widths) against a rich wallpaper when RHINE_ISLAND_FRAMES is set.
func TestIslandVisualGallery(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchVirtual, a.settings.NotchActivity = true, true, true
	a.settings.GlassClear, a.settings.GlassBend = .62, .55
	a.pl.Cue([]netease.Track{{ID: 9, Name: "阁楼上的广广", Artists: []netease.Artist{{Name: "张醒婵"}}, Album: netease.Album{PicURL: "https://rhine.local/cover.jpg"}, Duration: 213000}})
	a.pl.SetLyrics([]lyrics.Line{{Text: "黄昏停在屋檐与云层相交的地方", Translation: "Dusk pauses where the eaves meet the clouds", Words: []lyrics.Word{
		{Text: "黄昏停在", Start: 0, End: 80 * time.Second},
		{Text: "屋檐与云层", Start: 80 * time.Second, End: 140 * time.Second},
		{Text: "相交的地方", Start: 140 * time.Second, End: 213 * time.Second},
	}}})
	a.pl.Seek(118 * time.Second)
	n := &notch{a: a, edge: true, edgeAlpha: true, winW: islandWindowW, winH: islandWindowH}
	n.outputDevices = []audio.Output{{ID: "hp", Name: "AirPods Max (立体声)"}, {ID: "dac", Name: "Topping DX3 Pro+"}}
	// Paint a vivid desktop backdrop behind the composed glass card to verify true translucency.
	scene := func(lightBG bool) func(*ui.Context) {
		return func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				stops := []ui.GradientStop{
					{At: 0, Color: ui.Hex("#1e2b4d")},
					{At: .45, Color: ui.Hex("#8c4b3c")},
					{At: 1, Color: ui.Hex("#203a43")},
				}
				if lightBG {
					stops = []ui.GradientStop{
						{At: 0, Color: ui.Hex("#dfe7f5")},
						{At: .5, Color: ui.Hex("#f4d8c6")},
						{At: 1, Color: ui.Hex("#d2e6df")},
					}
				}
				p.FillGradient(r, ui.LinearGradient{Angle: 128, Stops: stops}, 0)
				// Add soft warm orb behind center so translucency & contrast are unmistakable.
				p.Fill(ui.Rect{X: r.W * .25, Y: r.H * .15, W: 140, H: 140}, ui.Hex("#ff8b5e").Alpha(.55), 70)
				p.Fill(ui.Rect{X: r.W * .58, Y: r.H * .22, W: 150, H: 150}, ui.Hex("#5ec2ff").Alpha(.48), 75)
			})
			ui.Box(c).Absolute().Top(24).Left(0).Size(islandWindowW, islandWindowH).Children(func() {
				n.view(c)
			})
		}
	}
	render := func(name string, w, h int, lightBG bool) {
		tt := ui.NewTester(scene(lightBG), w, h)
		tt.Frame()
		tt.Advance(islandMorph + 40*time.Millisecond)
		tt.Frame()
		saveIslandFrame(t, tt, name)
	}
	// Seed a warm cover gradient in art cache for realistic album tint & cover.
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(190 + x), G: uint8(110 + y), B: uint8(95 + (x+y)/2), A: 255})
		}
	}
	a.art.art[netease.Sized("https://rhine.local/cover.jpg", 200)] = &artwork{bmp: ui.NewBitmap(img), tint: ui.RGB(232, 134, 96)}

	// Compact dark & light glass.
	a.settings.NotchLightGlass = false
	n.open, n.sheet = false, islandNoSheet
	render("gallery-compact-dark", islandWindowW, 96, false)
	a.settings.NotchLightGlass = true
	render("gallery-compact-light", islandWindowW, 96, true)

	// Expanded dark & light glass at 55% progress.
	n.open = true
	a.settings.NotchLightGlass = false
	render("gallery-expanded-dark", islandWindowW, 250, false)
	a.settings.NotchLightGlass = true
	render("gallery-expanded-light", islandWindowW, 250, true)

	// Settings dark & light glass.
	n.sheet = islandSettingsSheet
	a.settings.NotchLightGlass = false
	render("gallery-settings-dark", islandWindowW, 320, false)
	a.settings.NotchLightGlass = true
	render("gallery-settings-light", islandWindowW, 320, true)

	// Output devices dark glass.
	n.sheet = islandOutputSheet
	a.settings.NotchLightGlass = false
	render("gallery-outputs-dark", islandWindowW, 265, false)

	// Docked taskbar widths (240 / 316 / 396 DIP) in dark glass.
	n.open, n.sheet = false, islandNoSheet
	d := mygo.Display{ScaleFactor: 1, WorkArea: mygo.Rectangle{Width: 1600, Height: 852}}
	for _, tc := range []struct {
		preset string
		width  int
		name   string
	}{
		{"紧凑", 240, "gallery-dock-240"},
		{"标准", 316, "gallery-dock-316"},
		{"宽阔", 396, "gallery-dock-396"},
	} {
		a.settings.NotchWidth = tc.preset
		n.dock.slot = islandDockSlot{parent: 1, bar: image.Rect(0, 852, 1600, 900), box: image.Rect(200, 857, 200+tc.width, 895), display: d}
		n.dock.parent = 1
		render(tc.name, islandWindowW, 92, false)
	}

	// Render optical immersion landing specular sweep frame right after touchdown.
	a.settings.NotchWidth = "标准"
	n.dock.slot = islandDockSlot{parent: 1, bar: image.Rect(0, 852, 1600, 900), box: image.Rect(200, 857, 516, 895), display: d}
	n.dock.parent = 1
	tt := ui.NewTester(scene(false), islandWindowW, 92)
	tt.Frame()
	n.dock.landed = tt.Now()
	tt.Advance(140 * time.Millisecond)
	tt.Frame()
	saveIslandFrame(t, tt, "gallery-dock-landed")
}

// Verify dark/light composed glass transmits live backdrops (matching
// TestIslandNativeRoundedEdges's >= 50 red-channel delta) while opaque stays solid.
func TestIslandGlassTransmission(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.settings.GlassClear = .6
	n := &notch{a: a, edge: true, edgeAlpha: true, winW: islandWindowW, winH: islandWindowH}
	sample := func(bg ui.Color) int {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(bg)
			ui.Box(c).Absolute().Top(0).Left(0).Size(islandWindowW, 80).Children(func() {
				n.view(c)
			})
		}, islandWindowW, 80)
		tt.Frame()
		tt.Advance(islandMorph + 40*time.Millisecond)
		tt.Frame()
		r, _, _, _ := tt.Image().At(islandWindowW/2, 7).RGBA()
		return int(r >> 8)
	}
	lightBG, darkBG := ui.RGB(242, 227, 171), ui.RGB(80, 87, 100)
	for _, tc := range []struct {
		name   string
		light  bool
		opaque bool
	}{
		{"dark glass", false, false},
		{"light glass", true, false},
		{"opaque", false, true},
	} {
		a.settings.NotchLightGlass = tc.light
		a.opaqueGlass = tc.opaque
		hi, lo := sample(lightBG), sample(darkBG)
		delta := hi - lo
		t.Logf("%s center red light/dark: [%d %d] (delta %d)", tc.name, hi, lo, delta)
		if !tc.opaque && delta < 50 {
			t.Errorf("%s transmission too low: delta %d (< 50)", tc.name, delta)
		}
		if tc.opaque && (delta < -2 || delta > 2) {
			t.Errorf("%s leaked backdrop: delta %d", tc.name, delta)
		}
	}
}
