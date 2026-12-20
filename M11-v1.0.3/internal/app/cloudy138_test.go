package app

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Clearing playback immediately invalidates the file a subsequent app would restore.
func TestCloudy138ClearQueueRemovesSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	oldPath, oldAfter := sessionPath, sessionAfter
	t.Cleanup(func() { sessionPath, sessionAfter = oldPath, oldAfter })
	sessionPath = func() (string, error) { return path, nil }
	var pending func()
	sessionAfter = func(_ time.Duration, fn func()) { pending = fn }
	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]music.Track{fixtureTrack(77, music.Track{Name: "旧队列"})})
	a.keepSession()
	if pending == nil {
		t.Fatal("missing scheduled save")
	}
	pending()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	a.pl.Clear()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("old session remains: %v", err)
	}
	a = newTestApp()
	a.restoreSession()
	if a.pl.Current() != nil {
		t.Fatal("cleared song restored")
	}
}

// The override lifts the system restriction while preserving the app-level off setting.
func TestCloudy138MotionOverride(t *testing.T) {
	t.Cleanup(func() { ui.SetIgnoreReduceMotion(false) })
	a := newTestApp()
	var level int
	tt := ui.NewTester(func(c *ui.Context) { level = a.motionLevel(c) }, 400, 250)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if level != motionOff {
		t.Fatalf("system preference ignored: %d", level)
	}
	ui.SetIgnoreReduceMotion(true)
	tt.Frame()
	if level != motionFull {
		t.Fatalf("explicit override ignored: %d", level)
	}
	a.settings.Motion = "off"
	tt.Frame()
	if level != motionOff {
		t.Fatalf("ignored Rhine's own off: %d", level)
	}
}

// A saved explicit frost setting survives an enabled global glass preset.
func TestCloudy138ExplicitFrostSurvivesRestart(t *testing.T) {
	s := settings{GlobalGlass: true}
	if !liquidChosen(s.MenuLiquid, s.GlobalGlass) {
		t.Fatal("global choice did not apply to unset surface")
	}
	s.MenuLiquid, s.DialogLiquid = new(false), new(false)
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if liquidChosen(restored.MenuLiquid, restored.GlobalGlass) || liquidChosen(restored.DialogLiquid, restored.GlobalGlass) {
		t.Fatal("global choice overrode the saved frosted surfaces")
	}
}

// A refreshed track cover keeps the previous image while the replacement loads.
func TestCloudy138TrackCoverHold(t *testing.T) {
	a := newTestApp()
	oldURL, nextURL := "fixture-old", "fixture-next"
	a.art.busy[nextURL] = true
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 24, 24)))
	a.art.add(oldURL, &artwork{bmp: bmp, used: time.Now()})
	url := oldURL
	id := int64(10)
	var shown *ui.Bitmap
	tt := ui.NewTester(func(c *ui.Context) {
		tr := fixtureSong(id)
		box := ui.Box(c.Key(a.trackCoverIdentity(&tr))).Size(24, 24)
		shown = a.coverBitmap(box, true, url, 0, 0)
	}, 100, 80)
	tt.Frame()
	url = nextURL
	tt.Frame()
	if shown != bmp {
		t.Fatal("replacement flashed a placeholder for the same track")
	}
	id++
	tt.Frame()
	if shown != nil {
		t.Fatal("an unrelated track showed the old cover")
	}
}

// The about page thanks nya-owo for Cloudy without exposing donation buttons or payment codes.
func TestAboutPageKeepsSimpleCloudyThanks(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsOpen, a.settingsTab, a.updates = true, settingsAbout, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("支持 Cloudy 作者"); ok {
		t.Fatal("support button should be removed from about page")
	}
	if _, ok := tt.Find("微信收款码"); ok {
		t.Fatal("payment code should not exist on about page")
	}
	if _, ok := tt.Find("检查更新"); !ok {
		t.Fatal("check for updates button missing from about card")
	}
}

// Activating a search result immediately plays it and preserves the prior play order.
func TestCloudy138SearchClickKeepsQueue(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{
		fixtureTrack(77, music.Track{Name: "原先播放"}),
		fixtureTrack(78, music.Track{Name: "原先待播"}),
	})
	r := route{page: pageSearch, query: "fixture", kind: music.SearchTracks}
	a.route = r
	a.searches[r] = &searchData{res: music.SearchResult{Tracks: []music.Track{
		fixtureTrack(79, music.Track{Name: "点中的搜索结果", LocalPath: filepath.Join(t.TempDir(), "fixture.flac")}),
		fixtureTrack(80, music.Track{Name: "另一个搜索结果"}),
	}}}
	a.searches[r].page.loaded = true
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("点中的搜索结果"); err != nil {
		t.Fatal(err)
	}
	if now := a.pl.Current(); now == nil || now.ID != "79" {
		t.Fatalf("playing %v", now)
	}
	tracks, order := a.pl.Queue(), []string{}
	positions, _ := a.pl.PlayOrder()
	for _, i := range positions {
		order = append(order, tracks[i].ID)
	}
	if !slices.Equal(order, []string{"77", "79", "78"}) {
		t.Fatalf("order %v", order)
	}
}
