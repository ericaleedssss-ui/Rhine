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

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/store/legacy"
)

// The rolling score switches dates at Beijing midnight even on a device in another time zone.
func TestHomeScoreBeijingBoundary(t *testing.T) {
	now := time.Date(2026, 11, 23, 15, 59, 0, 0, time.UTC)
	a := newTestApp()
	if got := a.cachedHomeScore(now); got.online || got.days[0].date.Day() != 17 {
		t.Fatalf("incorrect range before Beijing midnight: %+v", got)
	}
	next := now.Add(time.Minute)
	if got := a.cachedHomeScore(next); got.online || got.days[0].date.Day() != 18 || !got.days[scoreDays-1].date.Equal(next) {
		t.Fatalf("range did not roll over at Beijing midnight: %+v", got)
	}
}

// The rolling score counts today and the preceding six days.
func TestHomeScoreRollingDates(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	cloud := a.scoreCloud()
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, beijing)
	for day := 11; day <= 24; day++ {
		at := time.Date(2026, 11, day, 9, 0, 0, 0, beijing)
		cloud.plays = append(cloud.plays, listenEntry{Track: legacy.Saved{Track: fixtureTrack(52, music.Track{Name: "Morning"})}, At: at.UnixMilli(), Secs: day * 60})
	}
	if got := a.cachedHomeScore(now); !got.online || got.days[0].date.Day() != 18 || got.minutes != 147 {
		t.Fatalf("incorrect dates or totals: %+v", got)
	}
}

// The score notation must preserve both the staff and the orange highlight.
func TestHomeScoreKeepsInks(t *testing.T) {
	w := scoreWeek{top: scoreRank{Track: legacy.Saved{Track: fixtureSong(1)}}}
	w.days[0].minutes = 25
	w.days[0].sessions = []scoreSession{{Track: legacy.Saved{Track: fixtureSong(1)}, weight: 1}}
	bars := layoutScoreBars(w, 1200)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(1200, 174).Draw(func(p *ui.Painter, r ui.Rect) {
			paintScoreNotation(p, r, w, 1, bars, scoreDropSettled, false)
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

// A partial, empty or failed cloud refresh cannot erase saved hours or count local-only playback.
func TestHomeScoreKeepsCloudHistory(t *testing.T) {
	dir := t.TempDir()
	oldListenDir := listenDir
	listenDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { listenDir = oldListenDir })

	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, beijing)
	at := now.AddDate(0, 0, -2)
	song := fixtureTrack(52, music.Track{Name: "晨光", Duration: 180000})
	memo := a.homeMemoAccount()
	memo.Listens = []memoListen{{"52", now.UnixMilli(), now.UnixMilli(), 360000}}
	l := a.ledger()
	l.plays = []listenEntry{
		{Track: legacy.Saved{Track: song}, At: at.UnixMilli(), Secs: 180},
		{Track: legacy.Saved{Track: song}, At: now.AddDate(0, 0, -4).UnixMilli(), Secs: 180, Dev: "iphone"},
	}
	sortPlays(l.plays)
	var recent []music.Play
	for i := range 60 {
		recent = append(recent, music.Play{Track: legacy.Saved{Track: song}, At: at.Add(time.Duration(i) * 3 * time.Minute).UnixMilli(), Device: "android"})
	}
	a.finishListeningSync(recent, nil, now)
	a.finishListeningSync(recent[59:], nil, now.Add(time.Minute))
	a.finishListeningSync(nil, nil, now.Add(2*time.Minute))
	a.finishListeningSync(nil, fmt.Errorf("offline"), now.Add(3*time.Minute))
	ledgerPending.Wait()

	reopened := newTestApp()
	reopened.profile = a.profile
	for _, app := range []*app{a, reopened} {
		got := app.homeScore(now)
		if got.minutes != 183 || len(got.days[4].sessions) != 60 || got.days[6].known {
			t.Fatalf("cloud history was lost, doubled or mixed with local counts: %+v", got)
		}
	}
	reopened.profile = &music.Account{ID: "43"}
	if reopened.homeScore(now).online {
		t.Fatal("the other account saw the first account's cloud records")
	}
}

// Existing score caches still ingest new NetEase play-record entries purely
// from NetEase's effective listens without mixing or double-counting local
// ledger entries, and sync pulls since back when score-recent.json lags behind.
func TestHomeScoreSyncsFromNetEasePlayRecord(t *testing.T) {
	dir := t.TempDir()
	oldListenDir := listenDir
	listenDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { listenDir = oldListenDir })

	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, beijing)
	songOld := fixtureTrack(1, music.Track{Name: "Old", Duration: 180000})
	songNew := fixtureTrack(2, music.Track{Name: "New", Duration: 240000})
	songSkip := fixtureTrack(3, music.Track{Name: "Skipped", Duration: 300000})
	songLocal := fixtureTrack(4, music.Track{Name: "LocalOnly", Duration: 300000})

	// Seed an existing score-recent cache from 4 days ago (len(old) > 0), while
	// the ledger already has a newer other-device entry from 2 days ago.
	oldAt := now.AddDate(0, 0, -4)
	a.keepHomeScorePlays(nil, []music.Play{{Track: legacy.Saved{Track: songOld}, At: oldAt.UnixMilli(), Device: "pc"}}, now)
	a.listen.uid = 42
	a.listen.plays = []listenEntry{
		{Track: legacy.Saved{Track: songOld}, At: now.AddDate(0, 0, -2).UnixMilli(), Secs: 180, Dev: "iphone", DevID: "dev-1"},
		{Track: legacy.Saved{Track: songNew}, At: now.Add(-2*time.Hour - 3*time.Minute).UnixMilli(), Secs: 240, Told: true},
		{Track: legacy.Saved{Track: songLocal}, At: now.Add(-time.Hour).UnixMilli(), Secs: 300},
	}
	sortPlays(a.listen.plays)

	since := listenSyncSince(a.listen.plays, a.scoreCloud().plays, now)
	if want := oldAt.Add(-listensOverlap); !since.Equal(want) {
		t.Fatalf("listenSyncSince = %v, want %v to backfill stale score cache", since, want)
	}

	// NetEase play record returns the effective play (with NetEase's timestamp)
	// and an ineffective skip; local ledger entries must not double-count or leak.
	listens := []music.Listen{
		{Track: legacy.Saved{Track: songNew}, At: now.Add(-2 * time.Hour).UnixMilli(), Kind: "pc", DeviceID: "dev-2", Effective: true},
		{Track: songSkip, At: now.Add(-90 * time.Minute).UnixMilli(), Kind: "pc", DeviceID: "dev-2", Effective: false},
		{Track: legacy.Saved{Track: songNew}, At: now.AddDate(0, 0, -1).UnixMilli(), Kind: "iphone", DeviceID: "dev-1", Effective: true},
	}
	a.mergeListens(listens)
	a.finishListeningSyncWith(listensToPlays(listens), nil, nil, now)
	ledgerPending.Wait()

	got := a.homeScore(now)
	if !got.days[6].known || got.days[6].minutes != 4 {
		t.Fatalf("today score = %+v, want known=true minutes=4 (no double-count or local leak)", got.days[6])
	}
	if !got.days[5].known || got.days[5].minutes != 4 {
		t.Fatalf("yesterday score = %+v, want known=true minutes=4", got.days[5])
	}
}

// A partial recent-play list cannot replace NetEase's weekly leader or count.
func TestHomeScoreUsesOfficialWeekRank(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, beijing)
	a.scoreCloud().plays = []listenEntry{
		{Track: legacy.Saved{Track: fixtureTrack(1, music.Track{Name: "What It Is?"})}, At: now.Add(-time.Hour).UnixMilli(), Secs: 180},
		{Track: legacy.Saved{Track: fixtureTrack(1, music.Track{Name: "What It Is?"})}, At: now.UnixMilli(), Secs: 180},
	}
	if got := a.cachedHomeScore(now); got.top.Track.ID != "" || got.minutes != 6 {
		t.Fatalf("recent plays set the ranking or lost their timeline: %+v", got)
	}
	leader := fixtureTrack(2, music.Track{Name: "Flower In A Hurricane"})
	a.finishHomeScoreRank([]music.Ranked{{Track: leader, Plays: 17}}, nil, now)
	a.finishHomeScoreRank(nil, fmt.Errorf("offline"), now)
	if got := a.cachedHomeScore(now); got.top.Track.ID != leader.ID || got.top.PlayCount != 17 || got.minutes != 6 {
		t.Fatalf("weekly rank or timeline changed after the failed refresh: %+v", got)
	}
	a.finishHomeScoreRank(nil, nil, now)
	if got := a.cachedHomeScore(now); got.top.Track.ID != "" || got.minutes != 6 {
		t.Fatalf("an empty official rank must clear the leader without changing the timeline: %+v", got)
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
	rows := []music.Comment{{Text: "这是完整的一条短评", Likes: 8}, {Text: "http://example.com", Likes: 90}, {Text: "回复 @朋友：你好", Likes: 99}, {Text: "这是一段很长很长的故事我们不能把它截断后冒充为作者写下的短评", Likes: 100}}
	got := scoreQuote(rows, "42:2026-11-09:52")
	if got.Text != rows[0].Text {
		t.Fatalf("quote = %q", got.Text)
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
	details := make(chan string, 1)
	savedComments, savedDetails := threadComments, trackDetails
	defer func() { threadComments, trackDetails = savedComments, savedDetails }()
	threadComments = func(_, thread string, _, _ int) (*music.CommentPage, error) {
		asked <- thread
		return &music.CommentPage{}, nil
	}
	trackDetails = func(_ string, ids []string) ([]music.Track, error) {
		details <- ids[0]
		return nil, nil
	}
	for _, hasCurrent := range []bool{true, false} {
		a := newTestApp()
		a.settings = defaultSettings()
		if hasCurrent {
			a.pl.Cue([]music.Track{namedSong(10, "原来的歌"), namedSong(11, "下一首")})
			a.comments = commentState{track: neteaseKey(10), loaded: true, total: 88}
		}
		current, queued := a.pl.Current(), len(a.pl.Queue())
		now := dayStartOf(time.Now()).AddDate(0, 0, 2).Add(12 * time.Hour)
		a.profile = &music.Account{ID: "42"}
		track := fixtureTrack(42, music.Track{Name: "短评所属的歌", Duration: 180000})
		a.scoreCloud().plays = []listenEntry{{Track: legacy.Saved{Track: track}, At: now.UnixMilli(), Secs: 180}}
		a.homeSections.weekly.rank = scoreRank{Track: legacy.Saved{Track: track}, PlayCount: 1}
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
		if _, ok := tt.Find("发表评论"); !ok {
			t.Fatal("the playback comments composer did not open")
		}
		if got := wait(t, asked, "the quoted song's comments"); got != "R_SO_4_42" {
			t.Fatalf("requested the wrong comments: %s", got)
		}
		if got := wait(t, details, "the quoted song's details"); got != "42" {
			t.Fatalf("requested the wrong song: %s", got)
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
	now := dayStartOf(time.Now()).AddDate(0, 0, 2).Add(12 * time.Hour)
	dir := t.TempDir()
	full := fixtureTrack(-52, music.Track{
		Name: "试听", Duration: 184000, LocalPath: filepath.Join(dir, "song.mp3"),
		Album: music.Album{ImageURL: filepath.Join(dir, "cover.png")}, Artists: []music.Artist{{Name: "样本歌手"}},
	})
	a.profile = &music.Account{ID: "42"}
	a.homeSections.weekly.rank = scoreRank{Track: full, PlayCount: 17}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineWeekly(c, 960, 1)
	}, 960, 540)
	tt.Advance(now.Sub(tt.Now()))
	tt.Frame()
	if err := tt.Click("播放近7天循环最多的歌曲：" + full.Name); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Current(); got == nil || got.ID != full.ID || got.Duration != full.Duration ||
		got.Album.ImageURL != full.Album.ImageURL || got.ArtistNames() != full.ArtistNames() {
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
		a.profile = &music.Account{ID: "42"}
		start := dayStartOf(time.Now()).AddDate(0, 0, 2)
		now := start.AddDate(0, 0, scoreDays-1).Add(12 * time.Hour)
		cloud := a.scoreCloud()
		for day, minutes := range []int{34, 15, 68, 0, 20, 0, 190} {
			date := start.AddDate(0, 0, day).Add(8 * time.Hour)
			track := fixtureTrack(int64(day+1), music.Track{Name: []string{"起风了", "Morning Light", "晴天", "", "First Love", "", "Daybreak"}[day], Duration: 180000})
			cloud.plays = append(cloud.plays, listenEntry{Track: legacy.Saved{Track: track}, At: date.AddDate(0, 0, -scoreDays).UnixMilli(), Secs: (minutes + 15) * 60})
			for remaining, i := minutes, 0; remaining > 0; i++ {
				span := min(remaining, 4)
				cloud.plays = append(cloud.plays, listenEntry{Track: legacy.Saved{Track: track}, At: date.Add(time.Duration(i*4) * time.Minute).UnixMilli(), Secs: span * 60})
				remaining -= span
			}
		}
		sortPlays(cloud.plays)
		a.homeSections.weekly.rank = scoreRank{
			Track: legacy.Saved{Track: fixtureTrack(7, music.Track{Name: "Flower In A Hurricane", Duration: 180000})}, PlayCount: 17,
		}
		a.homeSections.weekly.quote = memoScoreQuote{Content: "夕阳落下的时候，耳机里恰好响起这首歌。", Author: "Rhine"}
		a.homeMemoAccount().ScoreLayouts = map[string]int{start.Format("2006-01-02"): i % 4}
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			ui.Box(c).Fill().Padding(30).Background(ui.Hex("#ECEDF3")).Children(func() { a.rhineWeekly(c, float32(width-60), 1) })
		}, width, 402)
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
		if width == 1280 {
			a.finishListeningSync(nil, fmt.Errorf("offline"), now)
			tt.Frame()
			saveHomeAcceptance(t, "weekly-cached-offline", tt.Image())
			retry, ok := tt.Find("重新读取")
			if !ok {
				t.Fatal("retry action is missing")
			}
			tt.Move(retry.X+retry.W/2, retry.Y+retry.H/2)
			tt.Frame()
			tt.Advance(450 * time.Millisecond)
			tt.Frame()
			saveHomeAcceptance(t, "weekly-cached-offline-hover", tt.Image())
		}
	}
}

// Listening records accumulate without changing the visible score until a refresh.
func TestHomeScoreKeepsSnapshotBetweenRefreshes(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, beijing)
	if score := a.cachedHomeScore(now); score.minutes != 0 {
		t.Fatalf("unexpected initial minutes: %g", score.minutes)
	}
	at := now.Add(-time.Hour)
	a.scoreCloud().plays = []listenEntry{{Track: legacy.Saved{Track: fixtureSong(52)}, At: at.UnixMilli(), Secs: 60}}
	a.homeSections.weekly.drawingKey = "same-width"
	if score := a.cachedHomeScore(now.Add(time.Hour)); score.minutes != 0 || a.homeSections.weekly.drawingKey != "same-width" {
		t.Fatal("a read rebuilt the score after a listen")
	}
	a.publishHomeScore(now.Add(time.Hour))
	if score := a.cachedHomeScore(now); score.minutes != 1 || a.homeSections.weekly.drawingKey != "" {
		t.Fatal("refresh did not publish the new score and invalidate the drawing")
	}
}
