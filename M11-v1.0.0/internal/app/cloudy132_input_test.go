package app

import (
	"github.com/egoist/mygo/ui"
	"math"
	"netease-music-mygo/internal/netease"
	"testing"
)

// The mini cover is an independent button, not a drag handle for the mini window.
func TestMiniCoverReturns(t *testing.T) {
	a := newTestApp()
	old := restoreFromMini
	defer func() { restoreFromMini = old }()
	calls := 0
	restoreFromMini = func(got *app) {
		if got != a {
			t.Fatal("wrong app")
		}
		calls++
	}
	tt := ui.NewTester(a.miniView, miniW, miniH)
	tt.Frame()
	tt.Click("迷你窗口封面")
	if calls != 1 {
		t.Fatalf("cover returned %d times", calls)
	}
}

// The bar gives the title space without pushing play off center.
func TestRhineIslandCenteredActions(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "歌", Duration: 180000}})
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.playerBar(c) }, 1280, 800)
	tt.Frame()
	center := func(label string) float64 {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		return float64(r.X + r.W/2)
	}
	if p := center("播放/暂停"); math.Abs(p-640) > 2 {
		t.Fatalf("play center %.1f", p)
	}
	h, c := center("喜欢"), center("评论")
	if h >= c || c >= center("顺序播放") || c-h > 52 {
		t.Fatalf("the song actions separated or crossed transport: %.1f %.1f", h, c)
	}
	if a.barSpot.title.W < 140 {
		t.Fatalf("title fell back to a narrow slot: %.1f", a.barSpot.title.W)
	}
}
