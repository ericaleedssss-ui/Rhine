package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The system swatch follows the OS and saves without altering the older hex setting.
func TestCloudy141ThemeSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Accent, a.settings.AccentCover = "#D97757", true
	a.settingsOpen, a.settingsTab = true, settingsAppearance
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetScale(0.25)
	desktop := ui.RGB(48, 115, 200)
	tt.SetPreferences(ui.Preferences{Accent: desktop, ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("跟随系统主题色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pal.accent != accentFor(desktop, a.pal.dark) || a.settings.AccentCover {
		t.Fatalf("system accent did not win: %v", a.pal.accent)
	}
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if !s.AccentSystem || s.Accent != "#D97757" {
		t.Fatalf("saved system=%v, accent=%s", s.AccentSystem, s.Accent)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	if a.settings.Appearance != "light" || a.reveal != nil {
		t.Fatalf("reduced-motion switch left appearance=%q, reveal=%v", a.settings.Appearance, a.reveal != nil)
	}
}
