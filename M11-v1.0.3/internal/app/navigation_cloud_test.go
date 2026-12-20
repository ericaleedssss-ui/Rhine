package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Top and side navigation fold independently, and hiding a side entry leaves the top entry available.
func TestNavigationDisclosures(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.replaceHeaderTab(headerMine, headerCloud)
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Scroll(c.Key("navigation-test")).Fill().Children(func() {
			a.settingsHomePage(&settingsKit{a: a, c: c, ink: a.inkOn(false)})
		})
	}, 820, 1550)
	tt.Frame()
	if _, ok := tt.Find("拖动 首页"); ok {
		t.Fatal("top navigation started expanded")
	}
	if _, ok := tt.Find("隐藏 我的音乐云盘"); ok {
		t.Fatal("sidebar started expanded")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("顶部导航")
	if !a.headerEdit || a.sideEdit {
		t.Fatal("opening the top nav also opened the sidebar")
	}
	click("侧边栏")
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		writeNavigationFrame(t, tt, filepath.Join(dir, "navigation-settings.png"))
	}
	click("隐藏 我的音乐云盘")
	click("默认收起 我的歌单")
	order := a.settings.headerTabOrder()
	if a.settings.sideOn("cloud") || !slices.Contains(order[:], headerCloud) || !a.mineCollapsed {
		t.Fatalf("sidebar edit affected the top nav or did not apply: %v", order)
	}
	click("侧边栏")
	if a.sideEdit || !a.headerEdit {
		t.Fatal("closing the sidebar also closed the top nav")
	}
	click("顶部导航")
	if a.headerEdit || a.sideEdit {
		t.Fatal("navigation groups failed to close")
	}
}

// Choosing cloud drive in the real header opens the account-specific page and its upload queue.
func TestNavigationOpensCloudDrive(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "off"
	a.replaceHeaderTab(headerMine, headerCloud)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("我的音乐云盘"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageCloud || a.cloud.loading {
		t.Fatal("the logged-out cloud drive did not open")
	}
	if _, ok := tt.Find("登录网易云"); !ok {
		t.Fatal("the logged-out cloud drive did not offer login")
	}
	a.profile = &music.Account{ID: "8"}
	a.cloud.drive = &music.CloudDrive{
		Tracks: []music.Track{
			withRights(fixtureTrack(9, music.Track{Name: "Night Radio", Artists: []music.Artist{{Name: "Rhine"}}}), 0, &fixturePrivilege{Cs: true}),
			withRights(fixtureTrack(10, music.Track{Name: "Silver Tone", Artists: []music.Artist{{Name: "Rhine"}}}), 0, &fixturePrivilege{Cs: true}),
		},
		Used: 42 << 20, Max: 50 << 30,
	}
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		writeNavigationFrame(t, tt, filepath.Join(dir, "navigation-cloud.png"))
	}
	if err := tt.Click("上传列表"); err != nil {
		t.Fatal(err)
	}
	if !a.up.view.open {
		t.Fatal("the cloud drive did not open its upload queue")
	}
}

func writeNavigationFrame(t *testing.T, tt *ui.Tester, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
