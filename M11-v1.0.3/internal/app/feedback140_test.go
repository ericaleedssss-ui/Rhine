package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// An .lrc chosen for a song is kept as its lyrics; a file of no lyrics is
// refused, and a song of none has none.
func TestOwnLyricsKeptForTheSong(t *testing.T) {
	dir := t.TempDir()
	song := namedSong(42, "宝船")
	good := filepath.Join(dir, "mine.lrc")
	os.WriteFile(good, []byte("[00:01.00]第一句\n[00:05.00]第二句\n"), 0o644)
	bad := filepath.Join(dir, "empty.txt")
	os.WriteFile(bad, []byte("  \n"), 0o644)
	keep := filepath.Join(dir, "own-lyrics")

	if _, ok := keepOwnLyrics(keep, song, bad); ok {
		t.Error("kept a file of no lyrics")
	}
	if lines := readOwnLyrics(keep, song); lines != nil {
		t.Fatalf("lyrics of its own before any was chosen: %v", lines)
	}
	if msg, ok := keepOwnLyrics(keep, song, good); !ok {
		t.Fatalf("not kept: %s", msg)
	}
	os.Remove(good) // the copy is what counts
	lines := readOwnLyrics(keep, song)
	if len(lines) != 2 || lines[0].Text != "第一句" {
		t.Fatalf("own lyrics read back as %+v", lines)
	}
	if other := readOwnLyrics(keep, fixtureSong(43)); other != nil {
		t.Errorf("another song took them: %v", other)
	}
	local := fixtureTrack(0, music.Track{LocalPath: `D:\音乐\a.flac`})
	if ownLyricsKey(local) == "" || ownLyricsKey(fixtureTrack(1, music.Track{EpisodeID: "9"})) != "" {
		t.Error("a file of one's own has no key, or an episode has one")
	}
}

// Under each line on Now Playing shows the one or the other: its
// translation or how it reads, as the segments choose, and the bar's
// translation button turns reading off.
func TestLyricUnderIsOneOrTheOther(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	if a.lyricUnder() != 1 {
		t.Fatalf("by default %d, want the translation", a.lyricUnder())
	}
	a.setLyricUnder(2)
	if !a.settings.LyricRoman || a.settings.LyricTrans {
		t.Fatalf("音译 chosen: trans %v roman %v", a.settings.LyricTrans, a.settings.LyricRoman)
	}
	a.toggleLyricTrans()
	if !a.settings.LyricTrans || a.settings.LyricRoman || a.lyricUnder() != 1 {
		t.Errorf("the bar's button left trans %v roman %v", a.settings.LyricTrans, a.settings.LyricRoman)
	}
	a.setLyricUnder(0)
	if a.settings.LyricTrans || a.settings.LyricRoman {
		t.Error("原文 left something under the lines")
	}
}

// With no background, the desktop's translation is in the color of the
// words: white, it went into the white pages behind it.
func TestPlainDeskTranslationFollowsTheColor(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskColor = "#1e88e5"
	look := a.deskLookOf("plain")
	if look.second.R == look.second.G && look.second.G == look.second.B {
		t.Errorf("the translation stays grey %v while the words are %v", look.second, look.sung)
	}
}

// Standing lyrics by the screen's right edge keep their whole capsule of
// tools on it, the lock at its end with it: beside them, on their left.
func TestStandingDeskKeepsItsWholeTools(t *testing.T) {
	areas := []mygo.Rectangle{{Width: 1920, Height: 1040}}
	body := ui.Rect{X: 100, W: 80, H: 300}
	x, _, p, _ := deskFit(areas, 1920-180, 200, body, deskToolsThick, 230, true, deskToolsLeft)
	if tools := float32(x) + body.X - deskToolsGap - deskToolsThick; p.side != deskToolsLeft || tools < 0 {
		t.Errorf("standing by the right edge, tools %v at %v", p.side, tools)
	}
}

// A song menu opens at the pointer and closes on a second right click or list scroll.
func TestCloudy140ContextMenuInput(t *testing.T) {
	a := editTestApp()
	pl := a.playlists[10]
	for i := 0; i < 80; i++ {
		pl.Tracks = append(pl.Tracks, music.Track{ID: int64(100 + i), Name: fmt.Sprintf("填充%d", i), Duration: 200000})
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	settle := func() {
		for range 14 {
			tt.Advance(28 * time.Millisecond)
			tt.Frame()
		}
	}
	open := func() {
		t.Helper()
		r, ok := tt.Find("宝船")
		if !ok {
			t.Fatal("could not find the song row")
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.RightClickAt(x, y)
		tt.Frame()
		if m := a.menu; !m.open || abs32(m.x-x) > 1 || abs32(m.y-y) > 1 {
			t.Fatalf("right click at (%v, %v) opened=%v at (%v, %v)", x, y, m.open, m.x, m.y)
		}
		settle()
	}
	open()
	if err := tt.RightClick("填充2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.menu.open {
		t.Fatal("right click on another row reopened the open menu")
	}
	settle()
	open()
	menu, ok := tt.Find("菜单")
	if !ok {
		t.Fatal("no menu to dismiss")
	}
	tt.RightClickAt(menu.X+menu.W/2, menu.Y+20)
	tt.Frame()
	if a.menu.open {
		t.Fatal("right click inside the menu left it open")
	}
	settle()
	open()
	r, ok := tt.Find("填充3")
	if !ok {
		t.Fatal("could not find a row under the menu")
	}
	tt.Wheel(r.X+20, r.Y+r.H/2, 0, 240)
	settle()
	if a.menu.open {
		t.Fatal("list scroll left the menu open")
	}
}

// Lyrics display can be selected in the settings and the toolbar saves a new choice.
func TestCloudy140LyricDisplayControls(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsOpen, a.settingsTab = true, settingsLyrics
	tt := ui.NewTester(a.view, 1180, 850)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("音译"); err != nil || a.lyricUnder() != 2 {
		t.Fatalf("settings did not select readings: %v", err)
	}
	toolbar := ui.NewTester(func(c *ui.Context) {
		a.npPointer = true
		a.lyricTools(c, 42, ui.Rect{W: 480, H: 36}, lyricToolsAll)
	}, 480, 80)
	toolbar.SetPreferences(ui.Preferences{ReduceMotion: true})
	toolbar.Frame()
	if err := toolbar.Click("显示原文"); err != nil || a.lyricUnder() != 0 {
		t.Fatalf("toolbar did not select the original lyrics: %v", err)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil || saved.LyricTrans || saved.LyricRoman {
		t.Fatalf("original-only choice was not saved: %v", err)
	}
}
