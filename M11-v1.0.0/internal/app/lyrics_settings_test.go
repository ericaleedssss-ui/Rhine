package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The lyrics settings apply backup lyrics, whole-song or interval comments,
// and high-resolution text, and save the selected options.
func TestLyricsSettingsApplyAndSave(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsOpen, a.settingsTab = true, settingsLyrics
	tt := ui.NewTester(a.view, 1180, 850)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		row, ok := tt.Find(label)
		pane, paneOK := tt.Find("歌词设置项")
		if !ok || !paneOK {
			t.Fatalf("could not find the %s setting", label)
		}
		tt.ClickAt(pane.X+pane.W-30-14-22, row.Y+row.H/2)
		tt.Frame()
	}
	click("其他来源逐字歌词")
	click("热评模式")
	if !a.settings.MoreWords || !a.settings.HotComments || !a.settings.HotAll {
		t.Fatal("the switches did not enable backup lyrics and full-song comments")
	}
	click("仅在间奏时显示热评")
	click("高清动态文字")
	if a.settings.HotAll || !a.settings.StageHiRes {
		t.Fatal("the switches did not enable interval comments and high-resolution text")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if !saved.MoreWords || !saved.HotComments || saved.HotAll || !saved.StageHiRes {
		t.Fatal("saved settings did not keep the selected lyrics options")
	}
}
