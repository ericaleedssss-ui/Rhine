package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Adjacent compact heart and comment controls keep independent clicks with small and large badges.
func TestNowPlayingCompactActionsInput(t *testing.T) {
	oldLike := likeSong
	defer func() { likeSong = oldLike }()
	calls := make(chan bool, 8)
	likeSong = func(_ music.Ref, like bool) error { calls <- like; return nil }
	for _, n := range []int{0, 1, 548, 1000000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.profile = &music.Account{ID: "1"}
			tr := fixtureSong(42)
			a.comments = commentState{track: neteaseKey(42), loaded: true, total: n}
			a.redCounts = map[music.Ref]*redCountState{neteaseRef(42): {known: true, value: music.RedCount{Count: n}}}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Row(c).Gap(4).Children(func() {
					a.likeCountButton(c.Key("like"), &tr, 22, white)
					a.commentCountButton(c.Key("comment"), &tr, 22, white)
				})
			}, 300, 100)
			tt.Frame()
			if err := tt.Click("评论"); err != nil {
				t.Fatal(err)
			}
			if !a.npComments || a.isLiked(&tr) {
				t.Fatal("comment click affected the heart")
			}
			if err := tt.Click("喜欢"); err != nil {
				t.Fatal(err)
			}
			if !a.isLiked(&tr) || !a.npComments {
				t.Fatal("heart click affected comments")
			}
			if !wait(t, calls, "like request") {
				t.Fatal("wrong like request")
			}
			a.likeAnswered(a.accountScope.Current(), neteaseRef(42), true, nil)
			tt.Frame()
			if err := tt.Click("评论"); err != nil {
				t.Fatal(err)
			}
			if a.npComments || !a.isLiked(&tr) {
				t.Fatal("comment toggle affected the heart")
			}
		})
	}
}

// Left-aligned small-window actions and the separate right menu keep independent hit targets.
func TestNowPlayingSmallActionsInput(t *testing.T) {
	oldLike := likeSong
	defer func() { likeSong = oldLike }()
	calls := make(chan bool, 4)
	likeSong = func(_ music.Ref, like bool) error { calls <- like; return nil }
	for _, size := range [][2]int{{960, 850}, {1180, 780}, {880, 580}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := listeningFixture()
			a.settings.NpCalm = false
			a.motion, a.npK = motionOff, 1
			a.profile = &music.Account{ID: "1"}
			a.comments = commentState{track: neteaseKey(42), loaded: true, total: 1000000}
			a.redCounts = map[music.Ref]*redCountState{neteaseRef(42): {known: true, value: music.RedCount{Count: 1000000}}}
			// Exercise the extra action shown for a daily recommendation, too.
			if size[0] == 880 {
				a.daily = []music.Track{*a.pl.Current()}
			}
			tt := ui.NewTester(a.nowPlayingView, size[0], size[1])
			tt.Move(float32(size[0]-100), 100)
			for range 12 {
				tt.Frame()
				tt.Advance(time.Second / 10)
			}
			if err := tt.Click("评论"); err != nil {
				t.Fatal(err)
			}
			if !a.npComments || a.isLiked(a.pl.Current()) {
				t.Fatal("comment click affected heart")
			}
			if err := tt.Click("喜欢"); err != nil {
				t.Fatal(err)
			}
			if !a.isLiked(a.pl.Current()) || !a.npComments {
				t.Fatal("heart click affected comments")
			}
			if !wait(t, calls, "like request") {
				t.Fatal("wrong like request")
			}
			a.likeAnswered(a.accountScope.Current(), neteaseRef(42), true, nil)
			tt.Frame()
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
			if !a.menu.open || !a.menu.nowPlaying {
				t.Fatal("more did not open song menu")
			}
		})
	}
}

// A window that fits inline actions must use them on first open and after resizing.
func TestNowPlayingInlineActionsAfterResize(t *testing.T) {
	a := listeningFixture()
	a.settings.NpCalm = false
	a.motion, a.npK = motionOff, 1
	const w, h = 1500, 820
	tt := ui.NewTester(a.nowPlayingView, w, h)
	settle := func() {
		for range 12 {
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
		}
	}
	inline := func() bool {
		menu, ok := tt.Find("更多")
		title := a.npSpot.title
		return ok && menu.Y < title.Y+title.H && menu.Y+menu.H > title.Y
	}
	settle()
	cover := a.npSpot.cover
	if !inline() || cover.W < npStackWidth {
		t.Fatalf("first entry used the stacked layout: cover=%+v", cover)
	}
	for _, size := range [][2]int{{1180, 720}, {1920, 1080}} {
		tt.SetSize(size[0], size[1])
		settle()
		if inline() != (size[0] == 1920) {
			t.Fatalf("unexpected action layout at %v", size)
		}
		tt.SetSize(w, h)
		settle()
		if !inline() || abs32(a.npSpot.cover.W-cover.W) > .5 {
			t.Fatalf("resizing through %v changed the restored layout: cover=%+v, want width %v", size, a.npSpot.cover, cover.W)
		}
	}
}
