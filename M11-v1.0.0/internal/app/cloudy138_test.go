package app

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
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
	a.pl.Cue([]netease.Track{{ID: 77, Name: "旧队列"}})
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

// Old support data and duplicate seat numbers still produce unique, ordered seats.
func TestCloudy138SeatAssignmentsMigrateOldEntries(t *testing.T) {
	wall, err := parseSupport([]byte(`{"supporters":[{"no":3,"name":"new"},{"no":3,"name":"middle"},{"name":"old"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []supporter{{No: 1, Name: "old"}, {No: 2, Name: "middle"}, {No: 3, Name: "new"}}
	if !reflect.DeepEqual(wall.Supporters, want) {
		t.Fatalf("seat order is %+v", wall.Supporters)
	}
	if n, next := supportSeats(wall.Supporters); n != 100 || next != 4 {
		t.Fatalf("hall %d, next %d", n, next)
	}
	bundled := embeddedSupport()
	a := newTestApp()
	if len(bundled.Supporters) == 0 || a.supportAvatar(bundled.Supporters[0]) == nil {
		t.Fatal("bundled avatar did not load offline")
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
		tr := netease.Track{ID: id}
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

// Entering the support page keeps payment codes hidden and opens the chosen seat on click.
func TestCloudy138SupportSeatInput(t *testing.T) {
	a := newTestApp()
	a.settingsTab = settingsAbout
	a.support.page = true
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.supportPage(&settingsKit{a: a, c: c, ink: a.inkOn(false)})
	}, 620, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("微信收款码"); ok {
		t.Fatal("payment code was exposed before a click")
	}
	wall := a.supportWall()
	first := wall.Supporters[0]
	if err := tt.Click("001 · " + first.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.support.selected != 1 {
		t.Fatal("seat click did not select first supporter")
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "cloudy138-support.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// Activating a search result immediately plays it and preserves the prior play order.
func TestCloudy138SearchClickKeepsQueue(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 77, Name: "原先播放"}, {ID: 78, Name: "原先待播"}})
	r := route{page: pageSearch, query: "fixture", kind: netease.SearchSongs}
	a.route = r
	a.searches[r] = &searchData{res: netease.SearchResult{Songs: []netease.Track{
		{ID: 79, Name: "点中的搜索结果", LocalPath: filepath.Join(t.TempDir(), "fixture.flac")},
		{ID: 80, Name: "另一个搜索结果"},
	}}}
	a.searches[r].page.loaded = true
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("点中的搜索结果"); err != nil {
		t.Fatal(err)
	}
	if now := a.pl.Current(); now == nil || now.ID != 79 {
		t.Fatalf("playing %v", now)
	}
	tracks, order := a.pl.Queue(), []int64{}
	positions, _ := a.pl.PlayOrder()
	for _, i := range positions {
		order = append(order, tracks[i].ID)
	}
	if !slices.Equal(order, []int64{77, 79, 78}) {
		t.Fatalf("order %v", order)
	}
}
