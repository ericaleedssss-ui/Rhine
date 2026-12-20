package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// From Analysis, the comments button opens the lyrics drawer. Escape closes
// the drawer without leaving Now Playing.
func TestAnalysisOpensLyricsComments(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlassPanels = false
	tr := fixtureTrack(137, music.Track{Name: "示例曲目", Duration: 200000})
	a.pl.Restore(player.Session{Queue: []music.Track{tr}, Order: []int{0}})
	a.comments = commentState{track: tr.Key(), source: tr.Source, thread: tr.Thread, loaded: true, hot: []music.Comment{{ID: "1", Text: "抽屉里的评论"}}}
	a.nowPlaying = true
	t.Cleanup(func() { player.SetAnalyzing(false) })
	tt := ui.NewTester(a.view, 1200, 790)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(600, 140)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("分析"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npPane != paneAnalysis {
		t.Fatalf("analysis tab opened pane %d", a.npPane)
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.npPane != paneLyrics || !a.npCommentsOut() || !tt.HasText("抽屉里的评论") {
		t.Fatalf("lyrics drawer did not open (pane %d, drawer %v)", a.npPane, a.npComments)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.npPane != paneLyrics || a.npComments || !a.nowPlaying {
		t.Fatal("Escape should close only the comments drawer")
	}
}
