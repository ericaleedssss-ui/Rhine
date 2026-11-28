package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The right-side tools stay usable at minimum width without taking the queue's place beside Next.
func TestIslandRightTools(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "歌", Duration: 180000}})
	old := onShowMini
	defer func() { onShowMini = old }()
	opens := 0
	onShowMini = func(got *app) {
		if got != a {
			t.Fatal("wrong mini-window owner")
		}
		opens++
	}
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.playerBar(c) }, 880, 600)
	tt.Frame()
	next, ok := tt.Find("下一首")
	if !ok {
		t.Fatal("missing Next")
	}
	right := next.X + next.W
	for _, label := range []string{"待播", "桌面歌词", "迷你窗口", "歌词翻译", "添加当前歌曲到歌单", "音量", "歌曲详情"} {
		r, ok := tt.Find(label)
		if !ok || r.X < right-0.5 || r.X+r.W > a.barBox.X+a.barBox.W {
			t.Fatalf("%s is missing, overlapping or outside the island: %+v", label, r)
		}
		if label == "待播" && r.X-right > 12 {
			t.Fatal("the queue moved away from Next")
		}
		right = r.X + r.W
	}
	if err := tt.Click("迷你窗口"); err != nil || opens != 1 {
		t.Fatalf("mini opens=%d, click=%v", opens, err)
	}
	if err := tt.Click("歌词翻译"); err != nil || a.settings.LyricTrans {
		t.Fatalf("translation did not turn off: %v", err)
	}
	if err := tt.Click("歌词翻译"); err != nil || !a.settings.LyricTrans {
		t.Fatalf("translation did not turn on: %v", err)
	}
	if err := tt.Click("添加当前歌曲到歌单"); err != nil || a.toast != "登录后才能添加到歌单" {
		t.Fatalf("the relocated playlist action did not open sign-in: %v", err)
	}
}

// The cover mask never takes the pointer click away from the Now Playing entry beneath it.
func TestIslandHoveredCoverOpensNowPlaying(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionFull
	a.pl.Cue([]netease.Track{{ID: 7, Name: "歌", Duration: 180000}})
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.playerBar(c) }, 1180, 780)
	tt.Frame()
	cover := a.barSpot.cover
	if cover.W <= 0 {
		t.Fatal("cover was not laid out")
	}
	x, y := cover.X+cover.W/2, cover.Y+cover.H/2
	tt.Move(x, y)
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("hover opened Now Playing before the click")
	}
	tt.ClickAt(x, y)
	if !a.nowPlaying {
		t.Fatal("the hovered cover did not open Now Playing")
	}
}
