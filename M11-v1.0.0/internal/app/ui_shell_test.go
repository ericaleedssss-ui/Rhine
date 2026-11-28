package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestRhineShellLayout(t *testing.T) {
	for _, width := range []int{960, 1280, 1920} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.homeLoading = false
			tt := ui.NewTester(a.view, width, 720)
			tt.Frame()
			tt.Advance(2 * time.Second)
			tt.Frame()
			for _, label := range []string{"首页", "歌单", "播客", "我的", "搜索", "设置", "我的账号", "待播", "桌面歌词", "音量"} {
				r, ok := tt.Find(label)
				if !ok || r.W == 0 || r.X < 0 || r.X+r.W > float32(width) {
					t.Errorf("%q is outside the shell: %+v", label, r)
				}
			}
			if r, ok := tt.Find("下载歌曲"); ok && r.Y < 60*headerScale(float32(width)) {
				t.Fatal("downloads is still a primary navigation entry")
			}
			for range 15 {
				tt.Advance(time.Second)
				if tt.FramePending() {
					t.Fatal("idle shell requested a frame")
				}
			}
		})
	}
}

// The capsule makes room for the back control at the cover's edge, and the back inputs follow history.
func TestRhineShellSubpageBack(t *testing.T) {
	a := homeFixture(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Motion = "full"
	a.profile = &netease.Profile{UserID: 1, Nickname: "Rhine"}
	detail := playlistDetailFixture()
	playlist := detail.playlists[detail.route.id]
	a.playlists[playlist.ID] = playlist
	a.mine = []netease.Playlist{*playlist}
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	navX := func() float32 {
		t.Helper()
		r, ok := tt.Find("首页")
		if !ok {
			t.Fatal("the capsule is missing")
		}
		return r.X
	}
	save := func(name string) {
		if os.Getenv("NM_FRAMES") != "" {
			saveHomeAcceptance(t, "return-"+name, tt.Image())
		}
	}
	base := navX()
	save("home")
	x, y := sideRowSpot(t, tt, playlist.Name)
	tt.ClickAt(x, y)
	if a.route != detail.route {
		t.Fatalf("clicking the playlist opened %+v", a.route)
	}
	tt.Advance(80 * time.Millisecond)
	entering := navX()
	save("opening")
	tt.Advance(sideSubpageSlide)
	opened := navX()
	if !(base < entering && entering < opened) {
		t.Fatalf("capsule positions while opening: start %g, moving %g, end %g", base, entering, opened)
	}
	back, ok := tt.Find("返回上一页")
	if !ok || a.headAt.W == 0 || back.X+back.W/2 != a.headAt.X {
		t.Fatalf("back control %+v is not centered on the playlist cover's left edge %+v", back, a.headAt)
	}
	save("playlist")
	if r, ok := tt.Find("返回上一页"); ok {
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Advance(270 * time.Millisecond)
		save("arrow-hover")
	}
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(80 * time.Millisecond)
	leaving := navX()
	save("closing")
	tt.Advance(sideSubpageSlide)
	if a.route.page != pageHome || navX() != base || !(base < leaving && leaving < opened) {
		t.Fatalf("click back did not restore the home layout: page %+v, moving %g, end %g", a.route, leaving, navX())
	}
	for _, key := range []struct {
		mod ui.Modifiers
		key ui.Key
	}{{ui.Alt, ui.KeyLeft}, {0, ui.KeyBack}} {
		previous := route{page: pagePlaylists}
		a.open(previous)
		a.open(detail.route)
		tt.Frame()
		tt.Key(key.mod, key.key)
		if a.route != previous {
			t.Fatalf("shortcut %+v did not return to the playlist square: %+v", key, a.route)
		}
	}
	a.open(detail.route)
	tt.Move(34, 38)
	tt.Advance(450 * time.Millisecond)
	if f := a.collectionSide.nav.frame; f.group || f.fade <= 0 || f.capsule >= 1 || f.capsule <= 0 || f.interactive {
		t.Fatalf("the header did not fade while the rail opened: %+v", f)
	}
	save("hover-motion")
	tt.Advance(sideSubpageSlide)
	if _, ok := tt.Find("返回上一页"); ok {
		t.Fatal("the expanded rail left its back control active")
	}
	tt.Move(4, 720)
	tt.Frame()
	save("hover-expanded")
	if err := tt.Click("HOLD · 固定侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if f := a.collectionSide.nav.frame; !f.flight || !f.pinTakeover || f.interactive {
		t.Fatalf("pinning did not hand the tabs to the rail: %+v", f)
	}
	save("pin-motion")
	tt.Advance(sideNavEnd)
	back, ok = tt.Find("返回上一页")
	if !a.settings.SidebarPinned || !ok || a.headAt.W == 0 || math.Abs(float64(back.X+back.W/2-a.headAt.X)) > .5 {
		t.Fatalf("the fixed rail lost the cover-aligned back control: arrow %+v, cover %+v", back, a.headAt)
	}
	save("pinned")
	tt.Move(940, 490)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(sideNavEnd + 50*time.Millisecond)
	if _, ok := tt.Find("返回上一页"); !ok {
		t.Fatalf("unpinning did not restore the back control: pinned %v, navigation %+v",
			a.settings.SidebarPinned, a.collectionSide.nav.frame)
	}
}

// Daily recommendations retain a working back arrow when opened with a pinned sidebar.
func TestDailyPinnedBack(t *testing.T) {
	a := homeFixture(t)
	a.settings.SidebarPinned = true
	a.settings.Motion = "full"
	a.route = route{page: pageDaily}
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	tt.Advance(sideNavEnd)
	if os.Getenv("NM_FRAMES") != "" {
		saveHomeAcceptance(t, "daily-pinned-back", tt.Image())
	}
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageHome || !a.settings.SidebarPinned {
		t.Fatalf("return from the pinned daily page ended at %+v with pin=%v", a.route, a.settings.SidebarPinned)
	}
}

// A pinned recommendation page has a clickable back control above its title.
func TestHomeMixPinnedBack(t *testing.T) {
	a := homeFixture(t)
	a.settings.SidebarPinned = true
	a.settings.Motion = "full"
	item := netease.HomeRecommendation{Key: "followed", Title: "关注艺人的新歌", Category: "为你定制", Tracks: a.daily}
	a.homeSections.recommendations.items = []netease.HomeRecommendation{item}
	a.open(route{page: pageHomeMix, query: item.Key})
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	tt.Advance(sideNavEnd)
	if os.Getenv("NM_FRAMES") != "" {
		saveHomeAcceptance(t, "home-mix-pinned-back", tt.Image())
	}
	if err := tt.Click("返回上一页"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageHome || !a.settings.SidebarPinned {
		t.Fatalf("return from the pinned recommendation ended at %+v with pin=%v", a.route, a.settings.SidebarPinned)
	}
}

// The five main destinations keep the default capsule position even when arriving from a detail page.
func TestRhineShellMainDestinations(t *testing.T) {
	a, tt := sideNavTester(t, false)
	a.profile = &netease.Profile{UserID: 1, Nickname: "Rhine"}
	for _, id := range defaultHeaderTabs {
		a.route = route{page: pageUser, id: 2}
		tt.Frame()
		tt.Advance(sideSubpageSlide)
		if _, ok := tt.Find("返回上一页"); !ok {
			t.Fatal("another user's profile is missing the back control")
		}
		a.route = a.headerTabRoute(id)
		tt.Frame()
		tt.Advance(sideSubpageSlide)
		if _, ok := tt.Find("返回上一页"); ok || a.collectionSide.railWidth != sideNarrow {
			t.Fatalf("%s did not settle into the main layout", headerTabs[id].title)
		}
	}
}

func TestRhineShellCaptionReveal(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("custom caption is only enabled on Windows")
	}
	a := homeFixture(t)
	tt := ui.NewTester(a.view, 1280, 720)
	tt.Frame()
	avatar, ok := tt.Find("我的账号")
	if !ok {
		t.Fatal("account button is missing")
	}
	if _, ok := tt.Find("最大化"); ok {
		t.Fatal("caption controls are visible before hover")
	}
	tt.Move(avatar.X+avatar.W/2, avatar.Y+avatar.H/2)
	tt.Frame()
	tt.Advance(310 * time.Millisecond)
	tt.Frame()
	button, ok := tt.Find("最大化")
	if !ok || button.W == 0 {
		t.Fatal("hovering the avatar did not reveal the window controls")
	}
	tt.Move(button.X+button.W/2, button.Y+button.H/2)
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "caption-hover.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.accountPanel.captionOpen {
		t.Fatal("caption closed while moving from the avatar to the controls")
	}
	tt.Move(20, 120)
	tt.Frame()
	tt.Advance(290 * time.Millisecond)
	tt.Frame()
	if !a.accountPanel.captionOpen {
		t.Fatal("caption closed before its exit delay")
	}
	tt.Advance(340 * time.Millisecond)
	tt.Frame()
	tt.Advance(310 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("最大化"); ok {
		t.Fatal("caption controls are visible after leaving")
	}
}

func TestRhineShellEntries(t *testing.T) {
	a := homeFixture(t)
	a.profile = &netease.Profile{UserID: 1, Nickname: "Rhine"}
	tt := ui.NewTester(a.view, 1280, 720)
	tt.Frame()
	r, ok := tt.Find("我的账号")
	if !ok {
		t.Fatal("account control is missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if a.accountOpen {
		t.Fatal("preview opened before the hover delay")
	}
	if runtime.GOOS == "windows" {
		// The caption opens from the right and moves the avatar to the left.
		tt.Advance(310 * time.Millisecond)
		tt.Frame()
		r, _ = tt.Find("我的账号")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
	}
	tt.Advance(270 * time.Millisecond)
	tt.Frame()
	if !a.accountOpen || a.accountPanel.pinned || !tt.HasText("RHINE / 个人音乐档案") {
		t.Fatal("account hover preview did not open")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	click("我的账号")
	if !a.accountOpen || !a.accountPanel.pinned {
		t.Fatal("account menu did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.accountOpen || a.route.page != pageHome {
		t.Fatal("Escape did not close only the account menu")
	}
	click("我的账号")
	click("设置")
	if a.accountOpen || a.settingsOpen {
		t.Fatal("the first click outside the pinned account menu must only dismiss it")
	}
	click("待播")
	if !a.islandQueueOpen || a.nowPlaying {
		t.Fatal("queue did not open over the current page")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.islandQueueOpen {
		t.Fatal("Escape did not close the queue")
	}
	click("我的")
	if a.route != (route{page: pageUser, id: 1}) {
		t.Fatalf("我的 did not open the listener's profile: %+v", a.route)
	}
	click("首页")
	if a.route.page != pageHome {
		t.Fatal("首页 did not return home")
	}
	click("设置")
	if !a.settingsOpen {
		t.Fatal("settings did not open")
	}
}

func TestRhineShellFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to export offscreen shell images")
	}
	for _, width := range []int{960, 1280, 1920} {
		a := homeFixture(t)
		paintHomeFixture(a)
		tt := ui.NewTester(a.view, width, width*9/16)
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("go-%d.png", width)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}
