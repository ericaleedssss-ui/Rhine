// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// The rolling date range moves at local midnight, including a 25-hour day.
func TestHomeScoreDSTBoundary(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 1, 23, 59, 0, 0, loc)
	a := newTestApp()
	if got := a.cachedHomeScore(now); got.online || got.days[0].date.Format(time.DateOnly) != "2026-10-26" {
		t.Fatalf("incorrect local window on DST day: %+v", got)
	}
	next := time.Date(2026, 11, 2, 0, 0, 0, 0, loc)
	if got := a.cachedHomeScore(next); got.online || got.days[0].date.Format(time.DateOnly) != "2026-10-27" || !got.days[scoreDays-1].date.Equal(next) {
		t.Fatalf("local window did not roll over at midnight: %+v", got)
	}
}

// The seven-day score rolls at midnight and compares completed weekdays with matching history.
func TestHomeScoreRollingDates(t *testing.T) {
	loc := time.FixedZone("CST", 8*60*60)
	before := time.Date(2026, 11, 23, 23, 55, 0, 0, loc)
	after := time.Date(2026, 11, 24, 1, 0, 0, 0, loc)
	a := newTestApp()
	report := &netease.WeeklyScore{
		Ranking: []netease.ScoreRank{{Track: netease.Track{ID: 52, Name: "Morning"}, PlayCount: 5}},
	}
	for day := 9; day <= 23; day++ {
		report.Days = append(report.Days, netease.ScoreDay{Date: fmt.Sprintf("2026-11-%02d", day), Minutes: float64(day)})
	}
	a.homeSections.weekly.report = report
	if got := a.cachedHomeScore(before); got.days[0].date.Day() != 17 || got.days[scoreDays-1].date.Day() != 23 ||
		got.comparedDays != 6 || got.delta != 42 {
		t.Fatalf("incorrect range on the 23rd: %+v", got)
	}
	if got := a.cachedHomeScore(after); !got.online || got.days[0].date.Day() != 18 || got.days[scoreDays-1].date.Day() != 24 ||
		got.days[scoreDays-1].known || got.minutes != 123 || got.comparedDays != 6 || got.delta != 42 || got.top.PlayCount != 5 {
		t.Fatalf("missing date or stale bounds on the 24th: %+v", got)
	}
	report.Days = append(report.Days, netease.ScoreDay{Date: "2026-11-24", Minutes: 24})
	a.publishHomeScore(after)
	if got := a.cachedHomeScore(after); got.comparedDays != 6 || got.incomplete || got.minutes != 147 || got.delta != 42 {
		t.Fatalf("today should enter the score but not the same-weekday comparison: %+v", got)
	}
	report.Days = slices.Delete(report.Days, 2, 3) // November 11, paired with November 18.
	if got := a.homeScore(after); got.comparedDays != 5 || got.minutes != 147 || got.delta != 35 {
		t.Fatalf("comparison included a current date with no earlier match: %+v", got)
	}
}

// The score notation must preserve both the staff and the orange highlight.
func TestHomeScoreKeepsInks(t *testing.T) {
	w := scoreWeek{top: netease.ScoreRank{Track: netease.Track{ID: 1}}}
	w.days[0].minutes = 25
	w.days[0].sessions = []scoreSession{{track: netease.Track{ID: 1}, weight: 1}}
	bars := layoutScoreBars(w, 1200)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(1200, 174).Draw(func(p *ui.Painter, r ui.Rect) {
			paintScoreNotation(p, r, w, 1, bars)
		})
	}, 1200, 174)
	tt.Frame()
	img := tt.Image()
	gray, orange := false, false
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			gray = gray || (y >= 63 && y <= 65 && r>>8 >= 195 && r>>8 <= 226 && b > r)
			orange = orange || (r>>8 >= 245 && g>>8 >= 85 && g>>8 <= 128 && b>>8 < 100)
		}
	}
	if !gray || !orange {
		t.Fatalf("notation lost staff or highlight ink: staff=%t highlight=%t", gray, orange)
	}
}

// Online totals must not be inflated by local or de-duplicated upstream history.
func TestHomeScoreCalendarAndTotals(t *testing.T) {
	a := newTestApp()
	now := time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC)
	start := scoreMidnight(now).AddDate(0, 0, 1-scoreDays)
	tr := netease.Track{ID: 52, Name: "晨光", Duration: 180000}
	at := start.Add(2 * time.Hour)
	m := a.homeMemoAccount()
	m.Recent = []memoBookmark{{Track: tr}}
	m.Listens = []memoListen{{"52", at.UnixMilli(), at.Add(time.Minute).UnixMilli(), 60000}}
	a.homeSections.weekly.report = &netease.WeeklyScore{Days: []netease.ScoreDay{{Date: start.Format(time.DateOnly), Minutes: 125}},
		Recent: []netease.ScoreObservation{{Track: tr, At: at.Add(time.Minute).UnixMilli()}}}
	w := a.homeScore(now)
	if !w.online || w.days[0].minutes != 125 || len(w.days[0].sessions) != 1 || w.comparedDays != 0 {
		t.Fatalf("report = %+v", w)
	}
	a.homeSections.weekly.report = nil
	w = a.homeScore(now.AddDate(0, 0, 1))
	if w.online || w.minutes != 0 || w.days[0].date.Format(time.DateOnly) != "2026-11-10" {
		t.Fatalf("local week = %+v", w)
	}
}

// Both rhythms preserve the rounded duration, and sparse splitting leaves longer values intact.
func TestHomeScoreRhythm(t *testing.T) {
	for minutes := 15; minutes <= 1440; minutes += 15 {
		for _, split := range []bool{false, true} {
			sum := 0
			for _, v := range scoreRhythm(float64(minutes), split) {
				sum += v
			}
			if sum != minutes/15 {
				t.Fatalf("%d minutes, split %t became %d units", minutes, split, sum)
			}
		}
	}
	for _, tc := range []struct {
		minutes float64
		split   bool
		want    []int
	}{
		{0, true, nil}, {3, true, []int{1}}, {30, false, []int{2}}, {30, true, []int{1, 1}},
		{45, true, []int{3}}, {60, true, []int{2, 2}}, {120, true, []int{8}},
		{190, true, []int{12, 1}}, {240, true, []int{16}},
	} {
		if got := scoreRhythm(tc.minutes, tc.split); !slices.Equal(got, tc.want) {
			t.Errorf("%g minutes, split %t: got %v, want %v", tc.minutes, tc.split, got, tc.want)
		}
	}
}

// A sparse week can carry two beamed pairs while an already dense run keeps its single notes.
func TestHomeScoreSparseBars(t *testing.T) {
	w := scoreWeek{variant: 2}
	for i, minutes := range []float64{30, 0, 30, 30, 30, 0, 60} {
		w.days[i].minutes = minutes
	}
	bars := layoutScoreBars(w, 1000)
	var grouped []int
	for i, bar := range bars {
		if bar.beamed {
			grouped = append(grouped, i)
		}
	}
	if !slices.Equal(grouped, []int{0, 4}) || !slices.Equal(bars[3].notes, []int{2}) || !slices.Equal(bars[6].notes, []int{4}) {
		t.Fatalf("unexpected beamed bars %v: %+v", grouped, bars)
	}
}

// Quoted comments stay whole and exclude replies, links, and long stories.
func TestHomeScoreQuote(t *testing.T) {
	rows := []netease.Comment{{Content: "这是完整的一条短评", LikedCount: 8}, {Content: "http://example.com", LikedCount: 90}, {Content: "回复 @朋友：你好", LikedCount: 99}, {Content: "这是一段很长很长的故事我们不能把它截断后冒充为作者写下的短评", LikedCount: 100}}
	got := scoreQuote(rows, "42:2026-11-09:52")
	if got.Content != rows[0].Content {
		t.Fatalf("quote = %q", got.Content)
	}
}

// Fast song changes must show the latest target after the invisible swap;
// reducing motion interrupts immediately without scheduling another frame.
func TestHomeCopyInterrupt(t *testing.T) {
	var state homeCopyTransition
	next := homeCopy{key: "a", title: "A"}
	var shown homeCopy
	var opacity float32
	reduced := false
	tt := ui.NewTester(func(c *ui.Context) { shown, opacity = state.frame(c, next, reduced, 40*time.Millisecond) }, 200, 100)
	tt.Frame()
	next = homeCopy{key: "b", title: "B"}
	tt.Frame()
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	if shown.title != "A" || opacity >= 1 {
		t.Fatal(shown, opacity)
	}
	next = homeCopy{key: "c", title: "C"}
	tt.Frame()
	tt.Advance(270 * time.Millisecond)
	tt.Frame()
	if shown.title != "C" {
		t.Fatal(shown)
	}
	reduced = true
	next = homeCopy{key: "d", title: "D"}
	tt.Frame()
	if shown.title != "D" || opacity != 1 || !state.start.IsZero() {
		t.Fatal(shown, opacity, state)
	}
}

// A weekly quote opens the quoted song's playback comments without replacing the current queue.
func TestHomeScoreQuoteOpensPlaybackComments(t *testing.T) {
	asked := make(chan string, 2)
	details := make(chan int64, 1)
	savedComments, savedDetails := threadComments, trackDetails
	defer func() { threadComments, trackDetails = savedComments, savedDetails }()
	threadComments = func(thread string, _, _ int) (*netease.Comments, error) {
		asked <- thread
		return &netease.Comments{}, nil
	}
	trackDetails = func(ids []int64) ([]netease.Track, error) {
		details <- ids[0]
		return nil, nil
	}
	for _, hasCurrent := range []bool{true, false} {
		a := newTestApp()
		a.settings = defaultSettings()
		if hasCurrent {
			a.pl.Cue([]netease.Track{{ID: 10, Name: "原来的歌"}, {ID: 11, Name: "下一首"}})
			a.comments = commentState{track: 10, loaded: true, total: 88}
		}
		current, queued := a.pl.Current(), len(a.pl.Queue())
		now := scoreMidnight(time.Now()).AddDate(0, 0, 2).Add(12 * time.Hour)
		a.homeSections.weekly.report = &netease.WeeklyScore{
			Days:    []netease.ScoreDay{{Date: now.Format("2006-01-02"), Minutes: 60}},
			Ranking: []netease.ScoreRank{{Track: netease.Track{ID: 42, Name: "短评所属的歌"}, PlayCount: 6}},
		}
		a.homeSections.weekly.quote = memoScoreQuote{Content: "窗外刚好落起了雨。"}
		a.publishHomeScore(now)
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			root := ui.Box(c).Fill()
			open, settled := a.npState(c)
			a.npK = a.npProgress(root, open)
			root.Children(func() {
				if !open {
					a.rhineWeekly(c, 1200, 1)
				}
				a.nowPlayingLayer(c, open, settled)
			})
		}, 1200, 800)
		tt.Advance(now.Sub(tt.Now()))
		tt.Frame()
		if err := tt.Click("查看周谱短评"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if !a.npOpen || a.npPane != paneComments || a.collectionSocial.open || !tt.HasText("短评所属的歌") {
			t.Fatal("quote did not open the correct song in the playback view")
		}
		if _, ok := tt.Find("登录后发表评论"); !ok {
			t.Fatal("the playback comments composer did not open")
		}
		if got := wait(t, asked, "the quoted song's comments"); got != "R_SO_4_42" {
			t.Fatalf("requested the wrong comments: %s", got)
		}
		if got := wait(t, details, "the quoted song's details"); got != 42 {
			t.Fatalf("requested the wrong song: %d", got)
		}
		if a.pl.Current() != current || len(a.pl.Queue()) != queued || a.pl.Playing() || hasCurrent && a.comments.total != 88 {
			t.Fatal("browsing the quote changed the playback or its comment cache")
		}
		if err := tt.Click("关闭"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if _, ok := tt.Find("查看周谱短评"); !ok || a.more.scoreComments != nil {
			t.Fatal("closing the comments did not return to the weekly score")
		}
	}
}

// Clicking the top track copies its resolved cover, duration, and artist into the actual playback queue.
func TestHomeScoreTopTrackPlayback(t *testing.T) {
	a := newTestApp()
	now := scoreMidnight(time.Now()).AddDate(0, 0, 2).Add(12 * time.Hour)
	dir := t.TempDir()
	full := netease.Track{
		ID: -52, Name: "试听", Duration: 184000, LocalPath: filepath.Join(dir, "song.mp3"),
		Album: netease.Album{PicURL: filepath.Join(dir, "cover.png")}, Artists: []netease.Artist{{Name: "样本歌手"}},
	}
	oldDetails := trackDetails
	t.Cleanup(func() { trackDetails = oldDetails })
	trackDetails = func(ids []int64) ([]netease.Track, error) {
		if len(ids) != 1 || ids[0] != full.ID {
			t.Fatalf("requested details for %v", ids)
		}
		return []netease.Track{full}, nil
	}
	report := &netease.WeeklyScore{
		Days:    []netease.ScoreDay{{Date: now.Format(time.DateOnly), Minutes: 30}},
		Ranking: []netease.ScoreRank{{Track: netease.Track{ID: full.ID, Name: full.Name}, PlayCount: 4}},
	}
	fillScoreTopTrack(report)
	a.homeSections.weekly.report = report
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineWeekly(c, 960, 1)
	}, 960, 540)
	tt.Advance(now.Sub(tt.Now()))
	tt.Frame()
	if err := tt.Click("播放周谱最多循环：" + full.Name); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Current(); got == nil || got.ID != full.ID || got.Duration != full.Duration ||
		got.Album.PicURL != full.Album.PicURL || got.ArtistNames() != full.ArtistNames() {
		t.Fatalf("playback track lost metadata: %+v", got)
	}
}

// Export the entire score with real font files and deterministic synthetic data.
func TestHomeScoreFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES")
	}
	root := os.Getenv("NM_SCORE_RESOURCES")
	if root == "" {
		root = filepath.Join("..", "..")
	}
	if err := registerHomeScoreFonts(root); err != nil {
		t.Fatal(err)
	}
	for i, width := range []int{960, 1280, 1600, 1920, 2560} {
		a := newTestApp()
		a.profile = &netease.Profile{UserID: 42}
		start := scoreMidnight(time.Now()).AddDate(0, 0, 2)
		now := start.AddDate(0, 0, scoreDays-1).Add(12 * time.Hour)
		report := &netease.WeeklyScore{Ranking: []netease.ScoreRank{{Track: netease.Track{ID: 1, Name: "起风了"}, PlayCount: 12}}}
		for day, minutes := range []float64{34, 15, 68, 0, 20, 0, 190} {
			d := start.AddDate(0, 0, day)
			report.Days = append(report.Days, netease.ScoreDay{Date: d.Format(time.DateOnly), Minutes: minutes})
			report.Days = append(report.Days, netease.ScoreDay{Date: d.AddDate(0, 0, -scoreDays).Format(time.DateOnly), Minutes: minutes + 15})
			if minutes > 0 {
				name := []string{"起风了", "Morning Light", "晴天", "", "First Love", "", "Daybreak"}[day]
				report.Recent = append(report.Recent, netease.ScoreObservation{Track: netease.Track{ID: int64(day + 1), Name: name, Duration: 180000}, At: d.Add(time.Duration(7+day*2) * time.Hour).UnixMilli()})
			}
		}
		a.homeSections.weekly.report = report
		a.homeSections.weekly.quote = memoScoreQuote{Content: "夕阳落下的时候，耳机里恰好响起这首歌。", Author: "Rhine"}
		a.homeMemoAccount().ScoreLayouts = map[string]int{start.Format("2006-01-02"): i % 4}
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			ui.Box(c).Fill().Padding(30).Background(ui.Hex("#ECEDF3")).Children(func() { a.rhineWeekly(c, float32(width-60), 1) })
		}, width, 370)
		tt.Advance(now.Sub(tt.Now()))
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("weekly-%d.png", width)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Listening records accumulate without changing the visible score until a refresh.
func TestHomeScoreKeepsSnapshotBetweenRefreshes(t *testing.T) {
	a := newTestApp()
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.Local)
	if score := a.cachedHomeScore(now); score.minutes != 0 {
		t.Fatalf("unexpected initial minutes: %g", score.minutes)
	}
	at := now.Add(-time.Hour)
	a.homeMemoAccount().Listens = []memoListen{{"52", at.UnixMilli(), at.Add(time.Minute).UnixMilli(), 60000}}
	a.homeSections.weekly.drawingKey = "same-width"
	if score := a.cachedHomeScore(now.Add(time.Hour)); score.minutes != 0 || a.homeSections.weekly.drawingKey != "same-width" {
		t.Fatal("a read rebuilt the score after a listen")
	}
	a.publishHomeScore(now.Add(time.Hour))
	if score := a.cachedHomeScore(now); score.minutes != 1 || a.homeSections.weekly.drawingKey != "" {
		t.Fatal("refresh did not publish the new score and invalidate the drawing")
	}
}
