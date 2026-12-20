package app

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

func magazineFixture(t *testing.T, album bool) *app {
	a := rhineM6Fixture(t, "comments")
	s := &a.collectionSocial
	s.open, s.view = false, magazineHot
	now := time.Now()
	rows := []music.Comment{
		{ID: "21", Text: "这一段鼓点像踩着夜色往前走。", Time: now.AddDate(0, -10, 0).UnixMilli(), Likes: 36},
		{ID: "22", Text: "第一次听是在下雨天。现在每次听还是会想起来。", Time: now.AddDate(0, -7, 0).UnixMilli(), Likes: 20},
		{ID: "23", Text: "吉他进来的时候好喜欢。", Time: now.AddDate(0, -4, 0).UnixMilli(), Likes: 16},
		{ID: "24", Text: "后来再听，才发现散步时记住的其实是这一句。", Time: now.AddDate(0, -1, 0).UnixMilli(), Likes: 3},
		{ID: "25", Text: "好适合在回家的路上听。", Time: now.AddDate(0, -1, -2).UnixMilli(), Likes: 1},
	}
	for i := range rows {
		rows[i].Author = []string{"晚风", "七号唱片", "曲尾的空白", "坐车看海", "月色"}[i]
		rows[i].Location = "广东"
	}
	s.mag.pages[magazineHot] = magazinePage{loaded: true, rows: rows, total: 29, next: 2}
	s.mag.floors = map[string]*magazineFloor{"24": {total: 2}}
	if album {
		ref := accountRef("42")
		a.albums[ref] = &albumData{album: &music.AlbumPage{
			Album:  fixtureAlbum(music.Album{ID: "42", Name: "夜色未央"}),
			Tracks: a.playlists[ref].Tracks[:10],
		}}
		a.route = route{page: pageAlbum, ref: ref}
		s.thread, s.title, s.playlist = "R_AL_3_42", "夜色未央", music.Ref{}
	}
	s.mag.route = a.route
	return a
}

// The collection drawer flips sort, expands reply floors, and can close without navigating the detail page.
func TestCollectionMagazineControls(t *testing.T) {
	for _, album := range []bool{false, true} {
		name, button := "playlist", "歌单评论"
		if album {
			name, button = "album", "专辑评论"
		}
		t.Run(name, func(t *testing.T) {
			oldFloor := collectionReplies
			collectionReplies = func(string, string, int64) (*music.CommentPage, int64, error) { return &music.CommentPage{}, 0, nil }
			t.Cleanup(func() { collectionReplies = oldFloor })
			a := magazineFixture(t, album)
			tt := ui.NewTester(a.view, 1280, 900)
			settle := func() { tt.Advance(1200 * time.Millisecond); tt.Frame() }
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}
			tt.Frame()
			settle()
			route := a.route
			click(button)
			settle()
			if !a.collectionSocial.open || a.collectionSocial.view != magazineHot {
				t.Fatal("collection did not open at heat order")
			}
			gallery, ok := tt.Find("精彩评论横向列表")
			if !ok {
				t.Fatal("featured gallery has no scroll target")
			}
			// The composer used to sit below the comment feed.
			draft, ok := tt.Find("评论草稿")
			if !ok || draft.Y+draft.H > gallery.Y {
				t.Fatalf("composer %v must be above the comment feed %v", draft, gallery)
			}
			tt.Scroll(gallery.X+gallery.W/2, gallery.Y+gallery.H/2, 0, 90)
			settle()
			if a.collectionSocial.mag.gallery.X <= 0 {
				t.Fatal("featured carousel did not scroll")
			}
			heading, ok := tt.Find("全部评论")
			if !ok {
				t.Fatal("comment feed heading is missing")
			}
			tt.Scroll(heading.X+heading.W/2, heading.Y+heading.H/2, 0, 180)
			settle()
			click("展开 2 条回复 ›")
			if f := a.collectionSocial.mag.floors["24"]; f == nil || !f.open || !f.busy {
				t.Fatal("reply floor did not request data")
			}
			click("收起回复")
			if a.collectionSocial.mag.floors["24"].open {
				t.Fatal("reply floor did not collapse")
			}
			click("最新")
			settle()
			if a.collectionSocial.view != magazineLatest {
				t.Fatal("chronological order did not open")
			}
			tt.Key(0, ui.KeyEscape)
			settle()
			if a.collectionSocial.open || a.route != route {
				t.Fatal("Escape left the drawer open or navigated away")
			}
		})
	}
}

// The drawer's own background follows the playing cover, not the collection cover or flat paper.
func TestCollectionMagazineCoverBackground(t *testing.T) {
	a := magazineFixture(t, false)
	s := &a.collectionSocial
	s.open = true
	s.mag.pages[magazineHot] = magazinePage{loaded: true}
	tracks := []music.Track{
		fixtureTrack(101, music.Track{Album: music.Album{ImageURL: "test-red-cover"}}),
		fixtureTrack(102, music.Track{Album: music.Album{ImageURL: "test-blue-cover"}}),
		fixtureSong(103),
	}
	for i, rgb := range []color.RGBA{{R: 240, A: 255}, {B: 240, A: 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		draw.Draw(img, img.Bounds(), image.NewUniform(rgb), image.Point{}, draw.Src)
		bmp := ui.NewBitmap(img)
		art := &artwork{bmp: bmp, backdrop: bmp, tint: ui.RGB(rgb.R, rgb.G, rgb.B)}
		url := tracks[i].Album.ImageURL
		a.art.add(url, art)
		a.art.add(url+"#backdrop", art)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	tt.SetDark(false)
	a.pl.Cue(tracks[2:])
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("评论：" + s.title)
	if !ok {
		t.Fatal("no drawer to sample")
	}
	sample := func() color.RGBA {
		return tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
	}
	plain := sample()
	a.pl.Cue(tracks[:1])
	tt.Frame()
	red := sample()
	a.pl.Cue(tracks[1:2])
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	blue := sample()
	// A trace bleeding through the existing paper is not a background layer.
	if int(red.R)-int(blue.R) < 25 || int(blue.B)-int(red.B) < 25 {
		t.Fatalf("the cover layer does not reach the drawer feed: red %v, blue %v", red, blue)
	}
	a.pl.Cue(tracks[2:])
	tt.Frame()
	if got := sample(); got != plain {
		t.Fatalf("cover layer was left behind without a cover: got %v, want paper %v", got, plain)
	}
}

// Returning from collectors stays on the close button's centerline and goes back to the same drawer.
func TestCollectionMagazineReturnAlignment(t *testing.T) {
	a := magazineFixture(t, false)
	a.collectionSocial.open = true
	a.collectionSocial.view = magazineCollectors
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	back, hasBack := tt.Find("返回评论")
	close, hasClose := tt.Find("关闭评论")
	if !hasBack || !hasClose || back.Y+back.H/2 != close.Y+close.H/2 {
		t.Fatalf("return and close are off their shared centerline: %+v and %+v", back, close)
	}
	if err := tt.Click("返回评论"); err != nil {
		t.Fatal(err)
	}
	if s := a.collectionSocial; !s.open || s.view != magazineHot {
		t.Fatal("return did not switch back to comments in the drawer")
	}
}

// A next-page click on the ranked list uses the collection thread and next ranked page.
func TestCollectionMagazinePagination(t *testing.T) {
	type request struct {
		thread string
		page   int
	}
	requested := make(chan request, 1)
	old := collectionHot
	collectionHot = func(thread string, page, _ int) (*music.CommentPage, error) {
		requested <- request{thread, page}
		return nil, errors.New("offline fixture")
	}
	t.Cleanup(func() { collectionHot = old })
	a := magazineFixture(t, true)
	d := &a.collectionSocial.mag.pages[magazineHot]
	d.more = true
	// Keep the explicit footer in view without an automatic scroll-triggered request.
	a.collectionSocial.open = true
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	// The short fixture can reach the end immediately, causing prefetch.
	if !d.busy {
		if err := tt.Click("加载更多评论"); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case q := <-requested:
		if q.thread != "R_AL_3_42" || q.page != 2 {
			t.Fatalf("wrong ranked request: %+v", q)
		}
	case <-time.After(time.Second):
		t.Fatal("next page was never requested")
	}
}

// The same songs only show the scoring rail on the album page, and a known zero remains distinguishable.
func TestCollectionAlbumHeatScope(t *testing.T) {
	a := magazineFixture(t, true)
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, label := range []string{"热度 74 / 100", "热度 0 / 100", "接口未提供热度"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing score state %q", label)
		}
	}
	a.route = route{page: pagePlaylist, ref: accountRef("42")}
	tt.Frame()
	if _, ok := tt.Find("热度 74 / 100"); ok {
		t.Fatal("album-only score leaked into a playlist")
	}
}

// Export both variant frames without launching a native window.
func TestCollectionMagazineFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, album := range []bool{false, true} {
		a := magazineFixture(t, album)
		name := "playlist"
		if album {
			name = "album"
		}
		tt := ui.NewTester(a.view, 1370, 920)
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if album {
			writeMagazineFrame(t, filepath.Join(dir, "album-heat.png"), tt)
		}
		a.collectionSocial.open = true
		tt.Frame()
		tt.Advance(270 * time.Millisecond)
		tt.Frame()
		writeMagazineFrame(t, filepath.Join(dir, name+"-comments-arriving.png"), tt)
		tt.Advance(time.Second)
		tt.Frame()
		writeMagazineFrame(t, filepath.Join(dir, name+"-comments.png"), tt)
	}
}

func writeMagazineFrame(t *testing.T, path string, tt *ui.Tester) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}

// Hover reveals the Qt share action; expanding uses a separate orange control under the actions.
func TestCollectionMagazineReplyDisclosure(t *testing.T) {
	a := magazineFixture(t, true)
	s := &a.collectionSocial
	s.open, s.view = true, magazineLatest
	for _, cm := range s.mag.pages[magazineHot].rows {
		if cm.ID == "24" {
			s.mag.pages[magazineLatest] = magazinePage{loaded: true, rows: []music.Comment{cm}, total: 1099}
			break
		}
	}
	f := &magazineFloor{loaded: true, total: 2, more: true, rows: []music.Comment{{ID: "31", Text: "楼主的补充。"}}}
	root := &s.mag.pages[magazineLatest].rows[0]
	root.AuthorID = "15"
	f.rows[0].AuthorID, f.rows[0].Author = "15", "坐车看海"
	s.mag.floors = map[string]*magazineFloor{"24": f}
	tt := ui.NewTester(a.view, 1370, 920)
	tt.SetDark(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	reply, toggle := find("回复 2"), find("展开 2 条回复 ›")
	if toggle.Y <= reply.Y+reply.H || toggle.X >= reply.X {
		t.Fatalf("disclosure isn't by the body below the actions: %+v %+v", reply, toggle)
	}
	if _, ok := tt.Find("分享评论"); ok {
		t.Fatal("share shows before hovering")
	}
	tt.Move(reply.X+2, reply.Y+2)
	tt.Frame()
	share := find("分享评论")
	tt.Move(share.X+2, share.Y+2)
	tt.Frame()
	if err := tt.Click("分享评论"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tt.Clipboard(), "https://music.163.com/#/album?id=42") {
		t.Fatal("share didn't copy the album link")
	}
	if err := tt.Click("展开 2 条回复 ›"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !f.open {
		t.Fatal("disclosure didn't expand")
	}
	find("展开更多回复 ›")
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		writeMagazineFrame(t, filepath.Join(dir, "album-replies-expanded.png"), tt)
	}
	if err := tt.Click("收起回复"); err != nil {
		t.Fatal(err)
	}
	if f.open || !f.collapsed {
		t.Fatal("disclosure didn't collapse")
	}
	if err := tt.Click("回复 2"); err != nil {
		t.Fatal(err)
	}
	if s.reply != "24" || f.open {
		t.Fatal("Reply didn't select the root in the composer")
	}
}

// A wide detail rail gives the duration column room by removing heat, then restores both on close.
func TestCollectionMagazineDockMovesTrackColumns(t *testing.T) {
	a := magazineFixture(t, true)
	tt := ui.NewTester(a.view, 1370, 920)
	settle := func() { tt.Advance(time.Second); tt.Frame() }
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return r
	}
	tt.Frame()
	settle()
	before := find("3:18")
	if err := tt.Click("专辑评论"); err != nil {
		t.Fatal(err)
	}
	settle()
	after, rail, sort := find("3:18"), find("评论：夜色未央"), find("默认排序")
	if after.X+after.W >= rail.X || before.X-after.X < 300 || sort.Y-rail.Y > 25 || rail.Y-sort.Y > 15 {
		t.Fatalf("rail isn't aligned with shortened list: before=%+v after=%+v rail=%+v sort=%+v", before, after, rail, sort)
	}
	if _, ok := tt.Find("热度 74 / 100"); ok {
		t.Fatal("heat didn't yield to the rail")
	}
	if err := tt.Click("关闭评论"); err != nil {
		t.Fatal(err)
	}
	settle()
	if got := find("3:18"); got.X != before.X {
		t.Fatalf("duration didn't restore: %+v -> %+v", before, got)
	}
	find("热度 74 / 100")
}

// The heat bar slides right from Batch and disappears behind the left-moving drawer.
func TestCollectionAlbumHeatMeetsDrawer(t *testing.T) {
	a := magazineFixture(t, true)
	tt := ui.NewTester(a.view, 1370, 920)
	tt.SetDark(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	const heatLabel = "热度 74 / 100"
	batch, hasBatch := tt.Find("批量操作")
	start, hasHeat := tt.Find(heatLabel)
	if !hasBatch || !hasHeat || start.X != batch.X {
		t.Fatalf("heat doesn't start at the batch button: heat=%+v, batch=%+v", start, batch)
	}
	if err := tt.Click("专辑评论"); err != nil {
		t.Fatal(err)
	}
	lastX, lastRailX := start.X, float32(1400)
	met := false
	for range 22 {
		tt.Advance(25 * time.Millisecond)
		tt.Frame()
		bar, ok := tt.Find(heatLabel)
		if !ok {
			continue
		}
		rail, found := tt.Find("评论：夜色未央")
		if !found || bar.X < lastX || rail.X > lastRailX {
			t.Fatalf("heat and drawer should move toward each other: heat x=%.1f to %.1f, drawer x=%.1f to %.1f", lastX, bar.X, lastRailX, rail.X)
		}
		lastX, lastRailX = bar.X, rail.X
		if bar.W < start.W-1 {
			gap := rail.X - (bar.X + bar.W)
			if gap < -1 || gap > 1 || bar.X <= start.X {
				t.Fatalf("heat must disappear at the drawer edge: heat=%+v, drawer=%+v", bar, rail)
			}
			met = true
			if dir := os.Getenv("NM_FRAMES"); dir != "" {
				writeMagazineFrame(t, filepath.Join(dir, "album-heat-meets-comments.png"), tt)
			}
		}
	}
	if _, ok := tt.Find(heatLabel); !met || ok {
		t.Fatalf("heat didn't disappear after meeting the drawer: met=%v, still visible=%v", met, ok)
	}
	if err := tt.Click("关闭评论"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if back, ok := tt.Find(heatLabel); !ok || back != start {
		t.Fatalf("heat didn't return to the batch button: start=%+v, back=%+v", start, back)
	}
}

// The editor stays focused while opening the picker and inserts the emoji at the caret.
func TestCollectionMagazineEmojiComposer(t *testing.T) {
	a := magazineFixture(t, true)
	s := &a.collectionSocial
	s.open = true
	tt := ui.NewTester(a.view, 1370, 920)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("评论草稿")
	tt.Type("甲乙")
	tt.Key(0, ui.KeyLeft)
	click("☺")
	click("😊")
	if s.draft != "甲😊乙" || s.mag.picker != 0 {
		t.Fatalf("wrong draft: %q (picker %d)", s.draft, s.mag.picker)
	}
}
