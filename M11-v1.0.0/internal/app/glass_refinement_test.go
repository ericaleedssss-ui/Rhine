package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
)

// Switching the real glass control persists light optics without changing home glass or its sliders.
func TestPlayerGlassSwitchPersists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsOpen, a.settingsTab = true, settingsAppearance
	a.settingsQuery = "暗色玻璃"
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.motion = motionOff
		a.settingsPanel(c)
	}, 1180, 1200)
	tt.Frame()
	if err := tt.Click("切换暗色玻璃"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.LightGlass || !a.settings.HomeGlass || a.settings.GlassClear != .6 || a.settings.GlassBend != .3 {
		t.Fatal("glass controls coupled or switch inactive")
	}
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if !s.LightGlass {
		t.Fatal("light glass did not persist")
	}
}
