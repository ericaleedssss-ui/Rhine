package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// Radar and number previews leave playback alone; the active number and cover toggle the same queue.
func TestHomeDiscoveryControls(t *testing.T) {
	a := homeFixture(t)
	a.route = route{page: pageHome}
	a.motion = motionFull
	a.pl.Cue(a.daily)
	for i := range 7 {
		id := int64(i + 700)
		title := fmt.Sprintf("推荐唱片 %d", i+1)
		a.playlists[id] = &netease.Playlist{ID: id, Name: title, Tracks: []netease.Track{
			{ID: -id, Name: title, LocalPath: filepath.Join(t.TempDir(), "fixture.mp3")},
		}}
		cover := fmt.Sprintf("https://fixture.invalid/pick/%d", id)
		a.homeSections.recommendations.items = append(a.homeSections.recommendations.items, netease.HomeRecommendation{
			ID: id, Key: fmt.Sprint("list:", id), Title: title, Cover: cover,
		})
		tint := color.RGBA{R: 222, G: 38, B: 48, A: 255}
		if i == 3 {
			tint = color.RGBA{R: 30, G: 100, B: 212, A: 255}
		}
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		draw.Draw(img, img.Bounds(), image.NewUniform(tint), image.Point{}, draw.Src)
		a.art.add(netease.Sized(cover, 256), &artwork{bmp: ui.NewBitmap(img)})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineDiscoveryRow(c, 780, 1)
	}, 1000, 550)
	tt.Frame()
	song := a.pl.Current().ID
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(700 * time.Millisecond)
		tt.Frame()
	}
	click("时光雷达 · D.C.")
	if a.homeSections.radarSelection != 1 || a.pl.Current().ID != song || a.pl.Playing() {
		t.Fatal("a radar selection changed the current playback")
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if a.homeSections.radarSelection != 2 || a.pl.Current().ID != song {
		t.Fatal("the focused radar tab did not move independently of playback")
	}
	hover := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal("number button not found")
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
	}
	checkSleeve := func(label string, leftRed, rightRed bool) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal("selected recommendation sleeve not found")
		}
		img := tt.Image()
		for _, sample := range []struct {
			x   float32
			red bool
		}{{r.X + 10, leftRed}, {r.X + r.W - 10, rightRed}} {
			pixel := img.RGBAAt(int(sample.x), int(r.Y+r.H/2))
			if (sample.red && pixel.R < 160) || (!sample.red && pixel.B < 160) {
				t.Fatalf("incorrect cover at x=%v: %v", sample.x, pixel)
			}
		}
	}
	hover("推荐 02 · 推荐唱片 2")
	tt.Advance(100 * time.Millisecond)
	hover("推荐 04 · 推荐唱片 4")
	tt.Advance(100 * time.Millisecond)
	if a.homeSections.recommendationPick != 0 {
		t.Fatal("brushing across the numbers triggered a preview")
	}
	tt.Move(900, 400)
	tt.Advance(70 * time.Millisecond)
	if a.homeSections.recommendationPick != 0 {
		t.Fatal("leaving the index did not cancel its preview")
	}
	hover("推荐 04 · 推荐唱片 4")
	tt.Advance(185 * time.Millisecond)
	if s := &a.homeSections; s.recommendationPick != 3 || s.recommendationText == 3 || a.pl.Current().ID != song {
		t.Fatal("settled hover did not preview the cover independently while the old text leaves")
	}
	checkSleeve("打开封面 · 推荐唱片 4", true, false)
	tt.Advance(800 * time.Millisecond)
	if s := &a.homeSections; s.recommendationText != 3 || s.radarSelection != 2 || a.route.page != pageHome {
		t.Fatal("preview did not finish independently of the radar")
	}
	if err := tt.Click("推荐 01 · 推荐唱片 1"); err != nil {
		t.Fatal(err)
	}
	if a.homeSections.recommendationPick != 0 || a.pl.Current().ID != song || a.pl.Playing() {
		t.Fatal("clicking another number did not immediately preview without playing")
	}
	tt.Advance(35 * time.Millisecond)
	checkSleeve("打开封面 · 推荐唱片 1", true, false)
	click("推荐 04 · 推荐唱片 4")
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		writeMagazineFrame(t, filepath.Join(dir, "discovery.png"), tt)
	}
	click("推荐 04 · 推荐唱片 4")
	if a.route.page != pageHome || a.pl.Current().ID != -703 || !a.pl.Playing() {
		t.Fatalf("the current recommendation did not start playback in place: %+v", a.route)
	}
	click("暂停推荐唱片 4")
	if a.pl.Playing() || a.pl.Current().ID != -703 {
		t.Fatal("clicking the playing recommendation did not pause the same queue")
	}
	for i := range a.homeSections.modes.items {
		item := &a.homeSections.modes.items[i]
		if item.Title == "乐迷雷达" {
			item.Tracks = []netease.Track{{ID: -903, Name: "雷达试听", LocalPath: filepath.Join(t.TempDir(), "radar.mp3")}}
		}
	}
	tt.Move(24, homeRadarTop+28)
	tt.Advance(discoveryPlayHoverDelay + discoveryPlayEnter + time.Millisecond)
	click("播放乐迷雷达")
	if a.route.page != pageHome || !a.pl.Playing() || a.pl.Current().ID != -903 {
		t.Fatal("the radar play button did not start its queue in place")
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		writeMagazineFrame(t, filepath.Join(dir, "discovery-radar-playing.png"), tt)
	}
	click("暂停乐迷雷达")
	if a.pl.Playing() || a.pl.Current().ID != -903 {
		t.Fatal("the radar waveform button did not pause its queue")
	}
	tt.Move(900, 30)
	tt.Advance(discoveryPlayExit + time.Millisecond)
	if _, ok := tt.Find("播放乐迷雷达"); ok {
		t.Fatal("the mouse-focused play button stayed visible after leaving the card")
	}
}

// The poster surface opens details, and the playback target only appears after a sustained hover.
func TestHomeDiscoveryRadarPointer(t *testing.T) {
	a := homeFixture(t)
	a.route = route{page: pageHome}
	a.motion = motionFull
	item := a.homeSections.modes.items[0]
	a.playlists[item.ID] = &netease.Playlist{ID: item.ID, Name: item.Title}
	const width = 220
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineRadarSwitcher(c, width, 1)
	}, 360, 260)
	tt.Frame()
	playLabel := "播放" + item.Title
	absent := func() {
		t.Helper()
		if _, ok := tt.Find(playLabel); ok {
			t.Fatal("the play button is active before the hover delay or after leaving the card")
		}
	}
	tt.Move(width+10, 30)
	absent()
	tt.Move(20, 33)
	tt.Advance(discoveryPlayHoverDelay - 20*time.Millisecond)
	absent()
	tt.Move(width+10, 30)
	tt.Advance(discoveryPlayHoverDelay + discoveryPlayEnter)
	absent()

	tt.Move(20, 33)
	tt.Advance(discoveryPlayHoverDelay - 20*time.Millisecond)
	absent()
	tt.Advance(20*time.Millisecond + discoveryPlayEnter + time.Millisecond)
	button, ok := tt.Find(playLabel)
	if !ok || button.X+button.W/2 <= width/2 || button.Y+button.H/2 <= discoveryHeight/2 {
		t.Fatalf("play button should appear in the lower-right of the card, got %+v", button)
	}
	tt.Move(width+10, 30)
	tt.Advance(discoveryPlayExit / 2)
	if _, ok := tt.Find(playLabel); !ok {
		t.Fatal("leaving the card skipped the play button's exit transition")
	}
	tt.Advance(discoveryPlayExit/2 + time.Millisecond)
	absent()
	// Even the future play-button spot opens the radar before the control appears.
	tt.ClickAt(button.X+button.W/2, button.Y+button.H/2)
	if a.route != (route{page: pagePlaylist, id: item.ID}) || a.pl.Playing() {
		t.Fatalf("clicking the empty surface routed to %+v or played music", a.route)
	}

	tt.Move(width+10, 30)
	tt.Key(0, ui.KeyTab)
	if _, ok := tt.Find(playLabel); !ok {
		t.Fatal("keyboard focus did not expose the play button")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused(playLabel) {
		t.Fatal("the revealed play button did not take keyboard focus")
	}
}

// Hover over the recommendation text reveals playback without changing what a cover click does.
func TestHomeDiscoveryRecommendationPlayHover(t *testing.T) {
	a := homeFixture(t)
	a.route = route{page: pageHome}
	a.motion = motionFull
	const title = "唱片"
	const width = 460
	item := netease.HomeRecommendation{ID: 701, Key: "list:701", Title: title}
	a.playlists[item.ID] = &netease.Playlist{ID: item.ID, Name: title}
	a.homeSections.recommendations.items = []netease.HomeRecommendation{item}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineRecommendationPick(c, width, 1)
	}, width+60, 240)
	tt.Frame()
	playLabel := "播放 " + title
	absent := func() {
		t.Helper()
		if _, ok := tt.Find(playLabel); ok {
			t.Fatal("the recommendation play button appeared outside a sustained hover")
		}
	}
	tt.Move(width+10, 30)
	absent()
	tt.Move(30, 68)
	tt.Advance(discoveryPlayHoverDelay - time.Millisecond)
	absent()
	tt.Advance(discoveryPlayEnter + 2*time.Millisecond)
	play, ok := tt.Find(playLabel)
	if !ok {
		t.Fatal("hovering the recommendation title did not reveal the cover's play button")
	}
	tt.Move(width+10, 30)
	tt.Advance(discoveryPlayExit + time.Millisecond)
	absent()
	tt.ClickAt(play.X+play.W/2, play.Y+play.H/2)
	if a.route != (route{page: pagePlaylist, id: item.ID}) || a.pl.Playing() {
		t.Fatalf("clicking the cover before revealing playback routed to %+v or played music", a.route)
	}
}

// Hover freezes the countdown over the index and the card, then rotation resumes without changing playback.
func TestHomeDiscoveryRotation(t *testing.T) {
	a := homeFixture(t)
	a.motion = motionFull
	s := &a.homeSections
	for i := range 3 {
		id := int64(800 + i)
		s.recommendations.items = append(s.recommendations.items, netease.HomeRecommendation{
			ID: id, Key: fmt.Sprint("list:", id), Title: fmt.Sprintf("推荐唱片 %d", i+1),
			Tracks: []netease.Track{{ID: -id, Name: "试听", LocalPath: filepath.Join(t.TempDir(), "fixture.mp3")}},
		})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineRecommendationPick(c, 460, 1)
	}, 480, 220)
	tt.Frame()
	if err := tt.Click("推荐 01 · 推荐唱片 1"); err != nil {
		t.Fatal(err)
	}
	original := s.recommendations.items[0]
	generation := a.pl.RadioGeneration()
	check := func(index int) {
		t.Helper()
		if s.recommendationPick != index {
			t.Fatalf("recommendation number = %02d, want %02d", s.recommendationPick+1, index+1)
		}
		if !a.discoveryOwns(original) || !a.pl.Playing() || a.pl.RadioGeneration() != generation {
			t.Fatal("rotation changed the playing queue")
		}
	}
	tt.Advance(pickRotation + 300*time.Millisecond)
	check(0)
	tt.Move(470, 210)
	tt.Advance(2 * time.Second)
	tt.Move(12, 150)
	tt.Frame()
	remaining := s.recommendationNextAt.Sub(s.recommendationPausedAt)
	if remaining < 2800*time.Millisecond || remaining > 3200*time.Millisecond {
		t.Fatalf("elapsed countdown did not freeze over the card: remaining %v", remaining)
	}
	tt.Advance(2 * pickRotation)
	check(0)
	tt.Move(470, 210)
	tt.Advance(remaining - 100*time.Millisecond)
	check(0)
	tt.Advance(140 * time.Millisecond)
	check(1)
	if s.recommendationText != 0 {
		t.Fatal("auto rotation skipped the outgoing text animation")
	}

	tt.Advance(pickRotation)
	check(2)
	tt.Advance(pickRotation)
	check(0)
	if !s.recommendationForward {
		t.Fatal("wraparound reversed the cover animation")
	}
}

// The unattended carousel stops requesting frames and the first pointer move
// on Home restarts its countdown without changing the playing queue.
func TestHomeDiscoveryRotationSleepsAndWakes(t *testing.T) {
	a := homeFixture(t)
	a.settings.Motion = "full"
	a.pl.Cue(a.daily)
	s := &a.homeSections
	s.recommendations.items = []netease.HomeRecommendation{
		{ID: 801, Key: "list:801", Title: "唱片一"},
		{ID: 802, Key: "list:802", Title: "唱片二"},
		{ID: 803, Key: "list:803", Title: "唱片三"},
	}
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.view(c)
	}, 1280, 820)
	lastInput := tt.Now()
	idle := desktopInputIdle
	desktopInputIdle = func() time.Duration { return tt.Now().Sub(lastInput) }
	t.Cleanup(func() { desktopInputIdle = idle })
	tt.Move(3, 40)
	tt.Frame()
	original := a.pl.Current().ID
	tt.Advance(pickRotation + time.Second)
	if s.recommendationPick != 1 {
		t.Fatalf("first rotation showed %d", s.recommendationPick)
	}

	tt.Advance(pickIdleAfter)
	if !s.recommendationIdle || s.recommendationPausedAt.IsZero() {
		t.Fatal("recommendations did not pause after the desktop became idle")
	}
	parkedBuilds, parkedPick := builds, s.recommendationPick
	tt.Advance(2 * time.Hour)
	if builds != parkedBuilds || s.recommendationPick != parkedPick {
		t.Fatalf("idle Home rendered %d times, recommendation %d → %d", builds-parkedBuilds, parkedPick, s.recommendationPick)
	}

	lastInput = tt.Now()
	tt.Move(4, 40)
	tt.Advance(100 * time.Millisecond)
	if s.recommendationIdle || s.recommendationPick != parkedPick {
		t.Fatal("first pointer move did not wake the countdown in place")
	}
	tt.Advance(s.recommendationNextAt.Sub(tt.Now()) - 100*time.Millisecond)
	if s.recommendationPick != parkedPick {
		t.Fatal("recommendation changed before the fresh countdown ended")
	}
	tt.Advance(200 * time.Millisecond)
	if s.recommendationPick != (parkedPick+1)%len(s.recommendations.items) {
		t.Fatal("recommendation did not rotate again after wake")
	}
	if a.pl.Current().ID != original || a.pl.Playing() {
		t.Fatal("sleep or wake changed playback")
	}
}

// Recommendation art, titles and artist credits open their own pages without starting a new queue.
func TestHomeDiscoveryDetails(t *testing.T) {
	a := homeFixture(t)
	a.pl.Cue(a.daily)
	original := a.pl.Current().ID
	album := netease.HomeRecommendation{
		ID: 71, Album: true, Title: "Daughter from Hell (Deluxe)", Key: "album:71", Description: "新歌新碟",
	}
	kempff := netease.Artist{ID: 91, Name: "Wilhelm Kempff"}
	composer := netease.Artist{ID: 92, Name: "作曲家 A"}
	performer := netease.Artist{ID: 93, Name: "演奏家 B"}
	a.albums[album.ID] = &albumData{album: &netease.AlbumProfile{
		Artists: []netease.Artist{
			{Name: "Wilhelm Kempff"}, {Name: "Robert Schumann"}, {Name: "Franz Schubert"},
			{Name: "Ludwig van Beethoven"}, kempff,
		},
	}}
	list := netease.HomeRecommendation{ID: 72, Title: "精选歌单", Key: "list:72"}
	a.playlists[list.ID] = &netease.Playlist{ID: list.ID}
	a.playlists[list.ID].Creator.Nickname = "歌单作者"
	mix := netease.HomeRecommendation{Title: "推荐歌曲", Key: "home:mix", Tracks: []netease.Track{
		{ID: 73, Name: "单曲", Artists: []netease.Artist{composer, performer}},
	}}
	for _, tc := range []struct {
		item        netease.HomeRecommendation
		label, note string
		artists     []netease.Artist
		want        route
	}{
		{album, "打开封面 · " + album.Title, " 等 4 位", []netease.Artist{kempff}, route{page: pageAlbum, id: album.ID}},
		{list, "打开详情 · 精选歌单", "歌单作者", nil, route{page: pagePlaylist, id: list.ID}},
		{mix, "打开详情 · 推荐歌曲", "", []netease.Artist{composer, performer}, route{page: pageHomeMix, query: mix.Key}},
	} {
		a.route = route{page: pageHome}
		a.homeSections.recommendations.items = []netease.HomeRecommendation{tc.item}
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			a.rhineRecommendationPick(c, 670, 1)
		}, 690, 220)
		tt.Frame()
		if dir := os.Getenv("NM_FRAMES"); dir != "" && tc.item.Album {
			tt.SetScale(2)
			writeMagazineFrame(t, filepath.Join(dir, "discovery-credit.png"), tt)
			for _, w := range []int{880, 1180} {
				window := ui.NewTester(func(c *ui.Context) {
					a.pal = paletteFor(c.Theme())
					_, u, _ := homeMeasures(c)
					a.rhineHomeLead(c, float32(w)-80*u, u)
				}, w, 500)
				window.Frame()
				writeMagazineFrame(t, filepath.Join(dir, fmt.Sprintf("discovery-credit-%d.png", w)), window)
			}
		}
		if artists, note := a.discoveryPickCredit(tc.item); !slices.Equal(artists, tc.artists) || note != tc.note {
			t.Fatalf("credit for %q = %v %q, want %v %q", tc.item.Title, artists, note, tc.artists, tc.note)
		}
		for _, artist := range tc.artists {
			a.artists[artist.ID] = &artistData{loading: true}
			if err := tt.Click(artist.Name); err != nil {
				t.Fatal(err)
			}
			if a.route != (route{page: pageArtist, id: artist.ID}) || a.pl.Playing() || a.pl.Current().ID != original {
				t.Fatalf("opening credit %q routed to %+v or changed playback", artist.Name, a.route)
			}
			a.route = route{page: pageHome}
		}
		if err := tt.Click(tc.label); err != nil {
			t.Fatal(err)
		}
		if a.route != tc.want || a.pl.Playing() || a.pl.Current().ID != original {
			t.Fatalf("opening %q routed to %+v or changed playback", tc.item.Title, a.route)
		}
	}
	if artists, note := a.discoveryPickCredit(netease.HomeRecommendation{}); len(artists) != 0 || note != "Rhine 编辑" {
		t.Fatalf("uncredited recommendation = %v %q", artists, note)
	}
}

// The poster paints no square backing into the cutout corners while radar content changes.
func TestHomeDiscoveryCornerCoverage(t *testing.T) {
	a := homeFixture(t)
	a.motion = motionFull
	const width = 780
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.rhineDiscoveryRow(c, width, 1)
	}, 1000, 550)
	tt.Frame()
	check := func() {
		t.Helper()
		img := tt.Image()
		y := homeRadarTop
		bottom := homeRadarTop + discoveryHeight - 1
		radarRight := (width - 16) * 2 / 5
		pickLeft := radarRight + 16
		for _, p := range [][2]int{
			{2, y + 2}, {2, bottom - 2}, {radarRight - 3, y + 2}, {radarRight - 3, bottom - 2},
			{pickLeft + 2, y + 2}, {pickLeft + 2, bottom - 2}, {width - 3, y + 2}, {width - 3, bottom - 2},
		} {
			outside := img.RGBAAt(width+13, p[1])
			pixel := img.RGBAAt(p[0], p[1])
			delta := int(pixel.R) - int(outside.R)
			if delta < -12 || delta > 12 {
				t.Fatalf("card backing painted outside the rounded chassis at %v: %v against %v", p, pixel, outside)
			}
		}
	}
	check()
	for _, label := range []string{"时光雷达 · D.C.", "宝藏雷达 · Rubato", "私人雷达 · Tutti"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(40 * time.Millisecond)
		check()
	}
	for _, label := range []string{"时光雷达 · D.C.", "私人雷达 · Tutti"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		for _, step := range []time.Duration{30, 125, 25, 70, 500} {
			tt.Advance(step * time.Millisecond)
			tt.Frame()
			check()
		}
	}
}
