package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Choosing a scene refreshes the still preview immediately and saves its own cover choice.
func TestBackdropSettingsPreviewAndPersistence(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Fog = false
	a.settingsOpen, a.settingsTab = true, settingsNowPlaying
	tt := ui.NewTester(a.view, 1180, 920)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	before := bytes.Clone(tt.Image().Pix)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("播放页背景：极光")
	if a.settings.FogStyle != "aurora" || !a.settings.Fog || a.settingsPreview.style != "aurora" || bytes.Equal(before, tt.Image().Pix) {
		t.Fatal("preview did not change with the chosen scene")
	}
	click("极光颜色跟随封面")
	click("播放页背景：星空")
	if a.settings.SceneCover["stars"] || !a.settings.SceneCover["aurora"] {
		t.Fatal("cover preference leaked across scenes")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	loaded := defaultSettings()
	if err := json.Unmarshal(b, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.FogStyle != "stars" || !loaded.SceneCover["aurora"] {
		t.Fatal("scene selection did not persist")
	}
	click("播放页背景：静态")
	at := a.settingsPreview.at
	tt.Advance(time.Second)
	tt.Frame()
	if a.settings.Fog || a.settingsPreview.at != at || a.settingsPreview.moving {
		t.Fatal("static preview kept repainting")
	}
	click("设置分类：首页与侧栏")
	if a.settingsPreview.canvas != nil || a.settingsSceneThumbs != nil {
		t.Fatal("leaving the page retained its preview canvases")
	}
}

// The volume/quality row can paint above its layout while awake and clips as it folds.
func TestCalmFoldShowsOverflowWhileAwake(t *testing.T) {
	a := newTestApp()
	calm := float32(0)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(100).Padding(30, 0, 0, 0).Children(func() {
			a.npFold(c, "controls", calm, func() {
				ui.Box(c).Size(100, 20).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X + 20, Y: r.Y - 10, W: 20, H: 8}, ui.RGB(255, 0, 0), 0)
				})
			})
		})
	}, 120, 80)
	tt.Frame()
	tt.Frame()
	awake := tt.Image().RGBAAt(28, 24)
	calm = .3
	tt.Frame()
	if awake.R != 255 || awake.G != 0 || tt.Image().RGBAAt(28, 24) == awake {
		t.Fatal("fold did not expose the overflow only while awake")
	}
}
