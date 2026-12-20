package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/musiclink"
	"netease-music-mygo/internal/player"
)

// Closing or switching focus never reprocesses a copy event. Recopying the
// same text externally uses a different sequence, so it can be recognized.
func TestMusicLinkClipboardSequence(t *testing.T) {
	var s linkDetection
	if s.accept(0, false) || s.accept(1, true) || s.accept(1, false) {
		t.Fatal("processed an unavailable or internal clipboard")
	}
	if !s.accept(2, false) || s.accept(2, false) {
		t.Fatal("external copy was not processed exactly once")
	}
	s.clear()
	if s.accept(2, false) || !s.accept(3, false) {
		t.Fatal("closing reset deduplication, or an external recopy was ignored")
	}
}

// The capsule leaves playback alone until its play button is chosen.
func TestMusicLinkCapsulePlay(t *testing.T) {
	a, tt := testMusicLinkCapsule(t, true)
	if a.pl.Current() != nil {
		t.Fatal("showing the capsule started playback")
	}
	if err := tt.Click("播放分享歌曲"); err != nil {
		t.Fatal(err)
	}
	if tr := a.pl.Current(); tr == nil || tr.ID != "71" {
		t.Fatalf("play selected %+v", tr)
	}
	if a.musicLinks.preview != nil {
		t.Fatal("played preview stayed in the search box")
	}
}

// An uncertain match only opens the catalog, even when it has candidates.
func TestMusicLinkCapsuleAmbiguous(t *testing.T) {
	a, tt := testMusicLinkCapsule(t, false)
	for _, label := range []string{"播放分享歌曲", "下一首播放"} {
		b, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		if len(a.pl.Queue()) != 0 || a.musicLinks.preview == nil || !a.musicLinks.capsule.shown {
			t.Fatalf("%s accepted an uncertain match", label)
		}
	}
	if err := tt.Click("前往查看"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Current() != nil || a.route.page != pageSearch || a.route.query != "链接歌曲 歌手" || !a.route.ref.IsZero() {
		t.Fatalf("uncertain match changed playback or opened the wrong page: %+v", a.route)
	}
	if len(a.settings.SearchHistory) != 0 {
		t.Fatal("clipboard-derived query persisted")
	}
}

// View remains available for a confirmed match and opens it without playing it.
func TestMusicLinkCapsuleViewExact(t *testing.T) {
	a, tt := testMusicLinkCapsule(t, true)
	if err := tt.Click("前往查看"); err != nil {
		t.Fatal(err)
	}
	if r := a.route; r.page != pageSearch || r.ref != neteaseRef(71) || a.pl.Current() != nil {
		t.Fatalf("view opened %+v with current track %+v", r, a.pl.Current())
	}
}

// The close action folds the capsule into search without replaying it.
func TestMusicLinkCapsuleClose(t *testing.T) {
	a, tt := testMusicLinkCapsule(t, true)
	if err := tt.Click("关闭链接提示"); err != nil {
		t.Fatal(err)
	}
	if a.musicLinks.capsule.shown || a.musicLinks.preview == nil || a.pl.Current() != nil {
		t.Fatal("close did not park the link in search")
	}
	tt.Advance(2 * linkCapsuleDuration)
	if tt.FramePending() {
		t.Fatal("dismissed capsule continues requesting frames")
	}
}

func testMusicLinkCapsule(t *testing.T, highConfidence bool) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.motion = motionOff
	a.musicLinks.preview = &musiclink.Result{Found: true, Song: musiclink.Song{Name: "链接歌曲", Artists: []string{"歌手"}, Link: musiclink.Link{Platform: musiclink.QQ}}}
	if highConfidence {
		a.musicLinks.preview.Exact = fixtureTrack(71, music.Track{Name: "链接歌曲", LocalPath: t.TempDir() + "/missing.mp3"})
	}
	a.musicLinks.capsule.shown = true
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.musicLinkCapsule(c)
	}, 960, 680)
	return a, tt
}

// Hovering the capsule pauses its deadline, and leaving resumes the same lap.
func TestMusicLinkCapsulePause(t *testing.T) {
	var s linkCapsule
	at := time.Unix(200, 0)
	if elapsed := s.elapsed(at.Add(time.Second), at, true); elapsed != time.Second {
		t.Fatal(elapsed)
	}
	if elapsed := s.elapsed(at.Add(8*time.Second), at, true); elapsed != time.Second {
		t.Fatal(elapsed)
	}
	s.elapsed(at.Add(9*time.Second), at, false)
	if elapsed := s.elapsed(at.Add(10*time.Second), at, false); elapsed != 2*time.Second {
		t.Fatal(elapsed)
	}
}

// Next queues the share without hovering on Play or replacing the current song.
func TestMusicLinkCapsuleNext(t *testing.T) {
	a, tt := testMusicLinkCapsule(t, true)
	a.pl.Restore(player.Session{Queue: []music.Track{fixtureTrack(1, music.Track{Name: "当前歌曲", LocalPath: t.TempDir() + "/paused.mp3"})}, Order: []int{0}, At: 0})
	tt.Frame()
	if err := tt.Click("下一首播放"); err != nil {
		t.Fatal(err)
	}
	q := a.pl.Queue()
	if tr := a.pl.Current(); tr == nil || tr.ID != "1" || len(q) != 2 || q[1].ID != "71" {
		t.Fatalf("current %v, queue %v", tr, q)
	}
}

// A parked link is reachable under the search field and keeps the exact ID.
func TestMusicLinkSearchHandoff(t *testing.T) {
	a, _ := testMusicLinkCapsule(t, true)
	a.musicLinks.capsule = linkCapsule{}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("查看识别的歌曲：链接歌曲"); err != nil {
		t.Fatal(err)
	}
	if r := a.route; r.page != pageSearch || r.ref != neteaseRef(71) || a.searches[r].displayedSongs()[0].ID != "71" || a.pl.Current() != nil {
		t.Fatalf("wrong exact link search: %+v", r)
	}
}

// Turning the automatic feature off leaves the manual submit path usable.
func TestMusicLinkManualSubmit(t *testing.T) {
	a := newTestApp()
	a.settings.ClipboardMusicLinks = false
	tt := ui.NewTester(a.view, 1200, 800)
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("分享歌曲 https://music.163.com/#/song?id=42")
	tt.Key(0, ui.KeyEnter)
	defer a.musicLinks.stopSearch()
	if a.musicLinks.searchStop == nil || len(a.settings.SearchHistory) != 0 {
		t.Fatal("manual search did not choose the share resolver")
	}
}

// A linked result stays first and appears only once as more search results arrive.
func TestMusicLinkSearchPinned(t *testing.T) {
	d := searchData{linked: fixtureSong(71)}
	d.res.Tracks = []music.Track{fixtureSong(22), fixtureSong(71), fixtureSong(54)}
	d.updateSongs()
	got := d.displayedSongs()
	if len(got) != 3 || got[0].ID != "71" || got[1].ID != "22" || got[2].ID != "54" || d.res.Tracks[0].ID != "22" {
		t.Fatalf("wrong pinned order or mutated server results: %+v", got)
	}
}
