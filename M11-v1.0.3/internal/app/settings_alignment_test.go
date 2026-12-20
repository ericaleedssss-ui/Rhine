package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/picture"
	"netease-music-mygo/internal/player"
)

// The cover switch persists and controls radar tint independently of home glass.
func TestDailyCoverSettingPersists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tr := fixtureTrack(7, music.Track{Album: music.Album{ImageURL: "https://example.com/setting-cover"}})
	a.pl.Restore(player.Session{Queue: []music.Track{tr}, Order: []int{0}})
	tint := ui.Hex("#4263ad")
	a.art.add(picture.Sized(tr.Album.ImageURL, 96), &artwork{tint: tint})
	if a.homeRadarAccent() != homeOrange {
		t.Fatal("home glass bypassed the disabled cover color switch")
	}
	a.settingsOpen, a.settingsQuery = true, "每日推荐与雷达跟随播放封面取色"
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("切换每日推荐与雷达跟随播放封面取色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.DailyCoverColor || !a.settings.HomeGlass {
		t.Fatal("daily choice did not change independently")
	}
	if a.homeRadarAccent() != tint {
		t.Fatal("enabled switch did not apply the playing cover tint to radar")
	}
	a.settings.HomeGlass = false
	if a.homeRadarAccent() != tint {
		t.Fatal("radar cover tint still depends on home glass")
	}
	a.settings.HomeGlass = true
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err = json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if !restored.DailyCoverColor {
		t.Fatal("daily choice did not persist")
	}
	if err := tt.Click("切换每日推荐与雷达跟随播放封面取色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.DailyCoverColor || a.homeRadarAccent() != homeOrange {
		t.Fatal("disabling cover color did not restore the original radar accent")
	}
}

// The former shared glass preference migrates once without replacing explicit home choices.
func TestSettingsGlassMigration(t *testing.T) {
	for _, input := range []struct {
		json      string
		home, bar bool
	}{
		{"{\"liquidGlass\":false}", false, false},
		{"{\"liquidGlass\":true}", true, true},
		{"{\"liquidGlass\":true,\"homeGlass\":false}", false, true},
	} {
		s := defaultSettings()
		if err := json.Unmarshal([]byte(input.json), &s); err != nil {
			t.Fatal(err)
		}
		s.migrate([]byte(input.json))
		if s.HomeGlass != input.home || s.LiquidGlass != input.bar {
			t.Fatalf("migration %s: %+v", input.json, s)
		}
	}
}

// A setting edited through search survives reopening and disk reload while the home material stays independent.
func TestSettingsEditPersistsAndHomeStaysIndependent(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsOpen, a.settingsQuery = true, "播放岛与贴底播放栏"
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("毛玻璃"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.glassChoice(glassBar) != glassFrosted || !a.homeGlass() {
		t.Fatal("player glass still controls the home")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.openSettingsAt(settingsAppearance)
	tt.Frame()
	if a.settings.glassChoice(glassBar) != glassFrosted || !a.settings.HomeGlass {
		t.Fatal("reopening lost material choices")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	restored := defaultSettings()
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	restored.migrate(b)
	if restored.glassChoice(glassBar) != glassFrosted || !restored.HomeGlass {
		t.Fatal("disk reload lost independent materials")
	}
	a.setPowerSaver(true)
	if a.homeGlass() {
		t.Fatal("power saver left home material enabled")
	}
	a.setPowerSaver(false)
	if !a.homeGlass() || a.settings.glassChoice(glassBar) != glassFrosted {
		t.Fatal("power saver did not restore independent choices")
	}
}

// The sidebar and search frost slider saves on release without changing liquid glass.
func TestSidebarSearchFrostSettingPersists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsOpen, a.settingsQuery = true, "磨砂强度"
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	box, ok := tt.Find("调节侧栏与搜索磨砂强度")
	if !ok {
		t.Fatal("the frost slider was missing in settings search")
	}
	start, clear := a.settings.SidebarFrost, a.settings.GlassClear
	midY := box.Y + box.H/2
	x := box.X + box.W*.95
	tt.Press(x, midY)
	tt.Move(box.X+box.W*.85, midY)
	if a.settings.SidebarFrost <= start || a.settings.GlassClear != clear {
		t.Fatalf("the drag changed frost to %v and liquid glass to %v", a.settings.SidebarFrost, a.settings.GlassClear)
	}
	if _, err := os.Stat(a.settings.path); !os.IsNotExist(err) {
		t.Fatalf("expected no save while dragging, stat error: %v", err)
	}
	tt.Release(box.X+box.W*.85, midY)
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	restored := defaultSettings()
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.SidebarFrost != a.settings.SidebarFrost || restored.GlassClear != clear {
		t.Fatalf("reloading saved frost %v and liquid glass %v", restored.SidebarFrost, restored.GlassClear)
	}
}

// A font selected in the real picker changes only its intended target and persists its system family.
func TestSettingsFontPickerTargetAndPersistence(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.fontPick = fontPicker{open: true, lyric: true, names: []string{"Segoe UI"}}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("Segoe UI"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.LyricFont != "sys:Segoe UI" || a.settings.Font != "" {
		t.Fatal("lyric picker changed the wrong target")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.LyricFont != "sys:Segoe UI" || familyOf(restored.LyricFont) == defaultFontFamily() {
		t.Fatal("custom family did not survive reload")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	tt.Frame()
	if a.fontPick.open {
		t.Fatal("Escape did not close picker")
	}
}

// Recording used to trigger existing global playback shortcuts instead of capturing them.
func TestSettingsRecordingReleasesAndRestoresKeys(t *testing.T) {
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	held := map[string]bool{}
	registerShortcut = func(key string, fn func()) error { held[key] = true; return nil }
	unregisterShortcut = func(key string) { delete(held, key) }
	a := newTestApp()
	a.settings = defaultSettings()
	a.applyGlobalKeys()
	if len(held) == 0 {
		t.Fatal("no initial keys")
	}
	a.settingsOpen, a.settingsTab = true, settingsSystem
	a.recordFor("play")
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if len(held) != 0 {
		t.Fatal("global keys still active during recording")
	}
	a.settingsOpen = false
	tt.Frame()
	if len(held) == 0 || a.shortcutSetup.recording != "" {
		t.Fatal("closing settings did not restore global keys")
	}
}
