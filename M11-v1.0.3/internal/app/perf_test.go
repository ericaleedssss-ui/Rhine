package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// playingApp is an app playing a track with lyrics, at a position the test
// sets with pl.Seek, and the number of times its view was built.
func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	// A line every 10 seconds, sung over the first 5 of them.
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Closing settings must finish its animation and leave no continuous redraw requests.
func TestSettingsClosedFrameBudget(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsOpen = true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 120 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	if a.settingsOpen || asked > 2 {
		t.Fatalf("closed settings requested %d frames", asked)
	}
}

// The bar's cover turning asks for a few frames a second, which only paint it:
// the view isn't built for it, as a pose at the display's rate would have the
// window painted, for what doesn't change.
func TestBarDiscFrames(t *testing.T) {
	a, tt, builds := playingApp()
	a.pl.TogglePlay()
	tt.Frame()
	if !a.pl.Playing() {
		t.Skip("the fixture doesn't play")
	}
	tt.Advance(time.Second)
	tt.Frame()
	was := *builds
	if n := framesAt(a, tt, 12*time.Second); n > 16 {
		t.Errorf("it asks for %d frames a second", n)
	}
	if n := *builds - was; n > 4 {
		t.Errorf("it built the view %d times", n)
	}
}

// Now Playing asks for frames only as fast as what it shows changes. The
// Tester runs timers as it settles a frame, so this counts only what does
// not change for a while: a frame log of the app (MYGO_FRAME_STATS) measures
// the rest.
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	a.settings.BarSpin = false
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	// Its rows still, the wall asks for no more than the lyrics beside it
	// do: it moves only as it is moved.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneLyrics
	lyricsFrames := framesAt(a, tt, 12*time.Second)
	a.npPane = paneWall
	if n := framesAt(a, tt, 12*time.Second); n > lyricsFrames+3 {
		t.Errorf("the wall, still: %d frames a second, the lyrics %d", n, lyricsFrames)
	}
	tt.SetPreferences(ui.Preferences{})
	a.npPane = paneStage
	a.settings.StageSparks = true
	for _, s := range stageStyles {
		a.settings.StageStyle = s.id
		if n := framesAt(a, tt, 18*time.Second); n > 12 {
			t.Errorf("the stage between lines, in %s: %d frames a second", s.label, n)
		}
	}
}

// A paused Now Playing tab transition requests frames only while it runs.
func TestNowPlayingTabSettles(t *testing.T) {
	a, tt, _ := playingApp()
	a.settings.NpCalm = false
	a.settings.Fog = false
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.choosePane(paneQueue)
	tt.Frame()
	if a.npPaneAt.IsZero() || !tt.FramePending() {
		t.Fatal("tab content did not start its transition")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("settled tab still requests frames")
	}
}

// Another song's backdrop fades in over the last one's, which is then let
// go, so that the backdrop stops asking for frames.
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[netease.Sized("a", 600)+"#backdrop"] = &artwork{tint: ui.RGB(200, 40, 40)}
	a.art.art[netease.Sized("b", 600)+"#backdrop"] = &artwork{tint: ui.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[1].Album.PicURL, q[2].Album.PicURL = "a", "b"
	tt.Frame()
	a.pl.Next()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// The FM stack stops requesting frames after its covers have changed places.
func TestFMCoverRestFrames(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}})
	a.pl.AttachRadio(fmRadio(netease.FMDefault), func(func([]netease.Track)) {})
	tt := ui.NewTester(func(c *ui.Context) { a.fmCovers(c, a.pl.Current(), 232) }, 360, 300)
	tt.Frame()
	a.pl.Next()
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		if tt.FramePending() {
			t.Fatal("the resting FM stack still asks for frames")
		}
	}
}

// The category capsule asks for no frames once it has reached its selected label.
func TestPlaylistFilterRestFrames(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionFull
	a.featured = []netease.Playlist{{ID: 1}}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.recommendedPlaylists(c)
	}, 1180, 700)
	tt.Frame()
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		if tt.FramePending() {
			t.Fatal("the settled category capsule still asks for frames")
		}
	}
}

// The home cards and listening memo stop requesting frames once settled.
func TestHomeMemoRestFrames(t *testing.T) {
	a := homeFixture(t)
	tt := ui.NewTester(a.view, 1280, 1100)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		if tt.FramePending() {
			t.Fatal("the settled home page asks for another frame")
		}
	}
}

// The recommendation ticket stops painting between rotations when paused.
func TestHomeRecommendationRestFrames(t *testing.T) {
	a := newTestApp()
	a.motion = motionFull
	s := &a.homeSections
	s.recommendations.items = []netease.HomeRecommendation{
		{ID: 101, Title: "第一张"},
		{ID: 102, Title: "第二张"},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineRecommendationPick(c, 550, 1)
	}, 560, 280)
	tt.Frame()
	tt.Advance(time.Second)
	checkRest := func(index int) {
		t.Helper()
		for range 4 {
			tt.Advance(500 * time.Millisecond)
			if tt.FramePending() {
				t.Fatal("settled recommendation still asks for another frame")
			}
		}
		if s.recommendationPick != index {
			t.Fatalf("recommendation index = %d between rotations, want %d", s.recommendationPick, index)
		}
	}
	checkRest(0)
	tt.Advance(s.recommendationNextAt.Sub(tt.Now()) + pickCoverZoom + 100*time.Millisecond)
	if s.recommendationPick != 1 || s.recommendationText != 1 {
		t.Fatal("idle recommendation did not wake and finish switching to the next item")
	}
	checkRest(1)
}

// The playlist's glass requests no frames when the page is still, including
// after scrolling with the current track held in view.
func TestPlaylistDetailRestFrames(t *testing.T) {
	a := playlistDetailFixture()
	a.pl.Cue(a.playlists[42].Tracks[8:])
	tt := ui.NewTester(a.view, 1280, 960)
	tt.Frame()
	for _, scrolled := range []bool{false, true} {
		if scrolled {
			tt.Wheel(700, 500, 0, 315)
		}
		tt.Advance(waveScrollScrollIdle + waveScrollExit + 250*time.Millisecond)
		tt.Frame()
		for range 10 {
			tt.Advance(100 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("settled playlist requests a frame, scrolled = %v", scrolled)
			}
		}
	}
}

// Each M6 screen asks for zero frames over one second after settling.
func TestRhineM6RestFrames(t *testing.T) {
	for _, screen := range []string{"profile", "inbox", "comments", "records", "folders", "folder-tracks"} {
		t.Run(screen, func(t *testing.T) {
			fixture := screen
			if screen == "folder-tracks" {
				fixture = "folders"
			}
			a := rhineM6Fixture(t, fixture)
			if screen == "folder-tracks" {
				a.selectLocalRoot(a.localLibrary.roots[0].Path)
			}
			tt := ui.NewTester(a.view, 1280, 900)
			tt.Frame()
			tt.Advance(3 * time.Second)
			tt.Frame()
			for range 10 {
				tt.Advance(100 * time.Millisecond)
				if tt.FramePending() {
					t.Fatal("the settled screen requested another frame")
				}
			}
		})
	}
}

// A resting collection sidebar needs no frames either collapsed or pinned.
func TestCollectionSidebarRestFrames(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.SidebarPinned = pinned
		tt := ui.NewTester(a.view, 1280, 760)
		tt.Frame()
		tt.Advance(time.Second)
		for range 12 {
			tt.Advance(time.Second)
			if tt.FramePending() {
				t.Fatalf("idle collection sidebar is asking for a frame (pinned=%v)", pinned)
			}
		}
	}
}

// Weather keeps animating across HOLD while its face is visible and motion is enabled.
func TestSidebarTicketWeatherFramesBudget(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.HomeGlass = false
	a.settings.SidebarWeather, a.settings.SidebarWeatherAutoIP = true, true
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.collectionSide.weather.report = sideWeatherReport{sideWeatherSun, "三明", "晴", 14}
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	check := func(state string, want bool) {
		t.Helper()
		tt.Advance(time.Second)
		if got := tt.FramePending(); got != want {
			t.Fatalf("%s: pending frames = %v, want %v", state, got, want)
		}
	}
	check("collapsed with a report", false)
	tt.Move(34, 38)
	check("hover expanded with weather", true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	check("reduced motion with weather", false)
	tt.SetPreferences(ui.Preferences{})
	check("weather resumed", true)
	sceneStart := a.collectionSide.weather.view.ticket.sceneStart
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Move(650, 400)
	check("fixed with weather", true)
	if got := a.collectionSide.weather.view.ticket.sceneStart; got != sceneStart {
		t.Fatalf("pinning changed the running animation's start from %v to %v", sceneStart, got)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	check("fixed with reduced motion", false)
	tt.SetPreferences(ui.Preferences{})
	check("fixed weather resumed", true)
	a.settings.PowerSaver = true
	tt.Frame()
	check("fixed in power saver", false)
	a.settings.PowerSaver = false
	tt.Key(ui.Ctrl, ui.KeyB)
	check("collapsed again", false)
	a.settings.PowerSaver = true
	tt.Move(34, 38)
	check("power saver with weather", false)
	a.settings.PowerSaver = false
	a.collectionSide.weather.report = sideWeatherReport{}
	tt.Frame()
	check("hover expanded without a report", false)
}
