package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"os"
	"strconv"
	"testing"
	"time"
)

// Narrow-window keyboard navigation reveals the last card and keeps direct play on the homepage.
func TestRadarNarrowKeyboard(t *testing.T) {
	a := radarFixture(t)
	a.route = route{page: pageHome}
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 655, 1) }, 960, 530)
	tt.Frame()
	tt.Frame()
	for i := 0; i < 20 && !tt.Focused("神秘雷达"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	tt.Key(0, ui.KeyTab)
	tt.Advance(time.Second)
	tt.Frame()
	r, found := tt.Find("播放 神秘雷达")
	if !tt.Focused("播放 神秘雷达") || !found || r.X < 0 || r.X+r.W > 655 {
		t.Fatalf("last radar play is not visible: %+v", r)
	}
	tt.Key(0, ui.KeyEnter)
	if a.route.page != pageHome || a.pl.Current() == nil || a.pl.Current().ID != "1905" {
		t.Fatalf("narrow radar play failed or navigated: route=%+v current=%+v", a.route, a.pl.Current())
	}
}

func radarFixture(t *testing.T) *app {
	a := homeFixture(t)
	a.motion = motionFull
	a.settings.HomeGlass = false
	a.homeSections.modes.items = nil
	for i, name := range radarNames {
		a.homeSections.modes.items = append(a.homeSections.modes.items, homeRecommendation{ID: strconv.Itoa(900 + i), Key: fmt.Sprint("radar:", i), Title: name, Tracks: []music.Track{fixtureTrack(int64(1900+i), music.Track{Name: "测试曲目：很长的名字也不应该覆盖播放按钮", Duration: 200000})}})
	}
	return a
}

// The inner play button plays the playlist without activating the outer navigation card.
func TestHomePlaylistPlayWithoutNavigation(t *testing.T) {
	a := homeFixture(t)
	a.route = route{page: pageHome}
	pl := music.Playlist{ID: "88", Name: "播放测试", Tracks: []music.Track{fixtureTrack(77, music.Track{Name: "song", Duration: 200000})}}
	a.playlists[neteaseRef(88)] = &pl
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Box(c).Width(180).Children(func() { a.playlistCard(c, &pl) })
	}, 300, 300)
	tt.Frame()
	tt.Move(90, 90)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageHome || a.pl.Current() == nil || a.pl.Current().ID != "77" {
		t.Fatalf("play failed or navigated: route=%+v current=%+v", a.route, a.pl.Current())
	}
}

// Radar play replaces the queue while the card body and Enter still open the matching playlist.
func TestRadarPlayAndOpen(t *testing.T) {
	a := radarFixture(t)
	a.route = route{page: pageHome}
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 520)
	tt.Frame()
	tt.Frame()
	if r, ok := tt.Find("私人雷达"); ok {
		tt.Move(r.X+r.W/2, r.Y+20)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("播放 私人雷达"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageHome || a.pl.Current() == nil || a.pl.Current().ID != "1900" {
		t.Fatal("radar play did not preserve the homepage")
	}
	if err := tt.Click("时光雷达"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlaylist || a.route.ref != neteaseRef(901) {
		t.Fatal("radar card opened wrong target")
	}
}

// Recent covers have independent play and navigation targets as well.
func TestRecentPlayWithoutNavigation(t *testing.T) {
	a := homeFixture(t)
	played, opened := 0, 0
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineRecentCover(c, rhineRecentEntry{title: "最近测试", play: func() { played++ }, open: func() { opened++ }}, 160, 1, false)
	}, 300, 300)
	tt.Frame()
	tt.Move(80, 80)
	tt.Frame()
	if err := tt.Click("播放 最近测试"); err != nil {
		t.Fatal(err)
	}
	if played != 1 || opened != 0 {
		t.Fatalf("played=%d opened=%d", played, opened)
	}
}

// Loaded radar views settle after hover transitions instead of continuously rebuilding.
func TestRadarIdleFrames(t *testing.T) {
	a := radarFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1200, 1) }, 1280, 540)
	tt.Frame()
	tt.Move(100, 350)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Move(1250, 20)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	for range 20 {
		tt.Advance(time.Second)
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("radar kept an animation pending while idle")
	}
}

// Export narrow/wide, hover, loading, and failure states for direct visual inspection.
func TestRadarFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("NM_FRAMES not set")
	}
	b, err := os.ReadFile("../../resources/fonts/LibreBodoni-Italic.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err = ui.RegisterFont(b, "Rhine Radar Serif"); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{960, 1280, 1920} {
		a := radarFixture(t)
		tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineHomeLead(c, float32(width-80), 1) }, width, 620)
		tt.Frame()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		saveHomeAcceptance(t, fmt.Sprintf("radar-home-%d", width), tt.Image())
	}
	a := radarFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 530)
	tt.Frame()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Move(420, 380)
	tt.Frame()
	for i := range 4 {
		tt.Advance(80 * time.Millisecond)
		tt.Frame()
		saveHomeAcceptance(t, fmt.Sprintf("radar-hover-transition-%d", i), tt.Image())
	}
	tt.Advance(time.Second)
	tt.Frame()
	saveHomeAcceptance(t, "radar-hover", tt.Image())
	a.homeSections.modes.items = nil
	a.homeSections.modes.loading = true
	tt.Frame()
	tt.Frame()
	saveHomeAcceptance(t, "radar-loading", tt.Image())
	a.homeSections.modes.loading = false
	tt.Frame()
	tt.Frame()
	saveHomeAcceptance(t, "radar-error", tt.Image())
}

// A play requested while a navigation load is pending must survive until that reply arrives.
func TestHomePendingPlaylistPlay(t *testing.T) {
	a := homeFixture(t)
	a.route = route{page: pageHome}
	a.loadingPl[neteaseRef(88)] = true
	a.loadPlaylist(neteaseRef(88), true)
	a.playlistAnswered(a.accountScope.Current(), neteaseRef(88), &music.Playlist{ID: "88", Tracks: []music.Track{fixtureTrack(77, music.Track{Duration: 200000})}}, nil)
	if a.route.page != pageHome || a.pl.Current() == nil || a.pl.Current().ID != "77" {
		t.Fatal("pending play was discarded")
	}
}

// Pale cover accents must retain at least a 3:1 contrast against the paper card.
func TestRadarAccentContrast(t *testing.T) {
	p := radarLuminance(ui.Hex("#efece5"))
	for _, hex := range []string{"#f2d64b", "#ffffff", "#ff6a3d", "#2fa58f", "#6574f2"} {
		l := radarLuminance(radarReadable(ui.Hex(hex)))
		ratio := (p + .05) / (l + .05)
		if ratio < 1 {
			ratio = 1 / ratio
		}
		if ratio < 3 {
			t.Fatalf("%s contrast %.3f", hex, ratio)
		}
	}
}

// Clicking any of the three inline songs starts that queue position without opening the card.
func TestRadarInlineSongPlay(t *testing.T) {
	for _, active := range []int{0, 1} {
		for index := 0; index < 3; index++ {
			a := radarFixture(t)
			a.route = route{page: pageHome}
			a.homeSections.modes.items[active].Tracks = []music.Track{
				fixtureTrack(7001, music.Track{Name: "One", Duration: 200000}),
				fixtureTrack(7002, music.Track{Name: "Two", Duration: 200000}),
				fixtureTrack(7003, music.Track{Name: "Three", Duration: 200000}),
			}
			tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.rhineRadar(c, 1450, 1) }, 1500, 530)
			tt.Frame()
			tt.Frame()
			r, _ := tt.Find(radarNames[active])
			tt.Move(r.X+20, r.Y+20)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			track := a.homeSections.modes.items[active].Tracks[index]
			if err := tt.Click("雷达歌曲 " + radarNames[active] + " " + track.Name); err != nil {
				t.Fatal(err)
			}
			if a.route.page != pageHome || a.pl.Current() == nil || a.pl.Current().ID != track.ID {
				t.Fatalf("card=%d index=%d route=%+v current=%+v", active, index, a.route, a.pl.Current())
			}
		}
	}
}
