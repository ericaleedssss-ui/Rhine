package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The account menu opens the week report, and its tabs change the active view.
func TestCloudy1311WeekNavigation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	now := weekStartOf(time.Now())
	track := netease.Track{ID: 19, Name: "Crucified", Duration: 200000}
	withPlays(a, playAt(track, now.Add(-time.Hour), 200, ""), playAt(track, now.Add(time.Minute), 200, ""))
	tt := ui.NewTester(a.view, 1180, 880)
	tt.Frame()
	for _, label := range []string{"我的账号", "听歌周报", "往期", "全部", "本周"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		switch label {
		case "听歌周报":
			if a.route.page != pageWeek || a.accountOpen {
				t.Fatalf("account menu did not open the report: route %v, open %v", a.route, a.accountOpen)
			}
		case "往期":
			if a.week.tab != weekTabPast {
				t.Fatal("past week did not become active")
			}
		case "全部":
			if a.week.tab != weekTabAll {
				t.Fatal("all listening did not become active")
			}
		case "本周":
			if a.week.tab != weekTabNow {
				t.Fatal("current week did not become active")
			}
		}
	}
}

// Docking the player pins it flush to the window without changing pane materials.
func TestCloudy1311DockPlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.setGlassChoice(glassMenu, glassFrosted)
	a.settingsOpen, a.settingsTab = true, settingsAppearance
	a.settingsQuery = "圆角悬浮播放栏"
	panel := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.settingsPanel(c)
	}, 1180, 780)
	panel.Frame()
	if err := panel.Click("切换圆角悬浮播放栏"); err != nil {
		t.Fatal(err)
	}
	panel.Frame()
	if !a.settings.BarDocked || a.settings.glassChoice(glassMenu) != glassFrosted {
		t.Fatalf("after docking: docked=%v menu=%d", a.settings.BarDocked, a.settings.glassChoice(glassMenu))
	}
	island := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.playerBar(c)
	}, 1180, 780)
	island.Frame()
	island.Frame()
	if box := a.barBox; box.X != 0 || box.W < 1179 || box.Y+box.H < 779 {
		t.Fatalf("the bar did not dock to the window: %+v", box)
	}
}

// Selecting one pane material keeps the other locations independent.
func TestCloudy1311IndependentMaterials(t *testing.T) {
	s := defaultSettings()
	s.GlassPanels = false
	s.setGlassChoice(glassMenu, glassFrosted)
	s.setGlassChoice(glassAnalysis, glassLiquid)
	if s.glassChoice(glassMenu) != glassFrosted || s.glassChoice(glassDialog) != glassDefault || s.glassChoice(glassAnalysis) != glassLiquid {
		t.Fatal("the pane materials were coupled")
	}
	s.setGlassChoice(glassMenu, glassDefault)
	if s.glassChoice(glassMenu) != glassDefault || s.glassChoice(glassAnalysis) != glassLiquid {
		t.Fatal("resetting a pane changed another")
	}
}
