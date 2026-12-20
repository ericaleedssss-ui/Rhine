package app

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

func sideInputTester(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.HomeGlass = false
	a.settings.Motion = "off"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	return a, tt
}

func sideRowSpot(t *testing.T, tt *ui.Tester, label string) (x, y float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if label == "最近播放" {
		// Home also has a lower section with this heading.
		_, rowsTop := sideHeaderLayout(88)
		return sideIconAxis, rowsTop + 3.5*sideRowHeight
	}
	if !ok {
		t.Fatalf("no sidebar input %q", label)
	}
	return 34, r.Y + r.H/2 // the full row is laid out behind the collapsed clip
}

// Someone crossing three rows to click a playlist can open it without expanding the sidebar.
func TestCollectionSidebarClickThrough(t *testing.T) {
	a, tt := sideInputTester(t)
	pl := music.Playlist{ID: "42", Name: "夜间歌单"}
	a.mine = []music.Playlist{pl}
	a.playlists[neteaseRef(42)] = &pl
	a.settings.SideHidden = []string{"recent", "cloud"}
	tt.Frame()
	for _, label := range []string{"排行榜", "下载歌曲", "本地音乐"} {
		x, y := sideRowSpot(t, tt, label)
		tt.Move(x, y)
		tt.Advance(100 * time.Millisecond)
	}
	x, y := sideRowSpot(t, tt, pl.Name)
	tt.Move(x, y)
	tt.ClickAt(x, y)
	tt.Advance(600 * time.Millisecond)
	if a.route != (route{page: pagePlaylist, ref: neteaseRef(42)}) || a.collectionSide.open || a.collectionSide.quietUntil.IsZero() {
		t.Fatalf("playlist or quiet window was lost: %+v / %+v", a.route, a.collectionSide)
	}
}

// A row shows its tip before opening the board at the one-second hold threshold.
func TestCollectionSidebarHold(t *testing.T) {
	a, tt := sideInputTester(t)
	x, y := sideRowSpot(t, tt, "下载歌曲")
	tt.Move(x, y)
	tt.Advance(109 * time.Millisecond)
	if a.collectionSide.tip {
		t.Fatal("tip appeared before 110 ms")
	}
	tt.Advance(time.Millisecond)
	if !a.collectionSide.tip {
		t.Fatal("tip did not appear")
	}
	tt.Advance(889 * time.Millisecond)
	if a.collectionSide.open {
		t.Fatal("hold opened before one second")
	}
	tt.Advance(time.Millisecond)
	if !a.collectionSide.open || a.collectionSide.tip {
		t.Fatal("hold did not open and dismiss the tip at one second")
	}
}

// Leaving four briefly visited rows opens the board, but stopping to read clears the count.
func TestCollectionSidebarSkim(t *testing.T) {
	for _, slow := range []bool{false, true} {
		t.Run(fmt.Sprint(slow), func(t *testing.T) {
			a, tt := sideInputTester(t)
			for i, label := range []string{"排行榜", "下载歌曲", "本地音乐", "最近播放", "我的音乐云盘"} {
				x, y := sideRowSpot(t, tt, label)
				tt.Move(x, y)
				t.Logf("enter %s at %.1f: row=%v seen=%v since=%v", label, y, a.collectionSide.row, a.collectionSide.seen, a.collectionSide.rowAt)
				if i == 4 {
					break
				}
				d := 100 * time.Millisecond
				if i == 1 && slow {
					d = 500 * time.Millisecond
				}
				tt.Advance(d)
			}
			if a.collectionSide.open == slow {
				t.Fatalf("wrong expansion after scanning: %+v", a.collectionSide)
			}
		})
	}
}

// Dwelling in empty space restarts after a move of more than four pixels.
func TestCollectionSidebarDwell(t *testing.T) {
	a, tt := sideInputTester(t)
	tt.Move(25, 430)
	tt.Advance(200 * time.Millisecond)
	tt.Move(31, 430)
	tt.Advance(419 * time.Millisecond)
	if a.collectionSide.open {
		t.Fatal("moving in the empty area did not restart the dwell")
	}
	tt.Advance(time.Millisecond)
	if !a.collectionSide.open {
		t.Fatal("the stationary pointer did not open the board")
	}
}

// Brand hover and the wheel open the board, and it closes only after the leave grace period.
func TestCollectionSidebarHoverWheelAndLeave(t *testing.T) {
	a, tt := sideInputTester(t)
	tt.Move(34, 38)
	tt.Advance(299 * time.Millisecond)
	if a.collectionSide.open {
		t.Fatal("masthead opened before 300 ms")
	}
	tt.Advance(time.Millisecond)
	if !a.collectionSide.open {
		t.Fatal("masthead did not open; check the shell hit region")
	}
	tt.Move(600, 380)
	tt.Advance(259 * time.Millisecond)
	if !a.collectionSide.open {
		t.Fatal("sidebar closed before the leave delay")
	}
	tt.Advance(time.Millisecond)
	if a.collectionSide.open {
		t.Fatal("unfixed sidebar did not close")
	}
	x, y := sideRowSpot(t, tt, "下载歌曲")
	tt.Wheel(x, y, 0, 40)
	if !a.collectionSide.open {
		t.Fatal("wheel did not open the sidebar")
	}
}

// The masthead performs its four actions and keyboard/right-click pinning saves the preference.
func TestCollectionSidebarBrandAndPin(t *testing.T) {
	a, tt := sideInputTester(t)
	tt.ClickAt(34, 38)
	if !a.collectionSide.open || a.settings.SidebarPinned {
		t.Fatal("first click should only open")
	}
	tt.ClickAt(34, 38)
	if !a.settings.SidebarPinned {
		t.Fatal("second click should pin the board")
	}
	tt.Move(850, 460)
	tt.Advance(time.Second)
	if !a.settings.SidebarPinned || a.sideBodyInset(1280) != sideWide+sideBodyGap {
		t.Fatal("pinned board did not retain its space")
	}
	tt.ClickAt(34, 38)
	if a.settings.SidebarPinned || a.collectionSide.open {
		t.Fatal("click on a pinned masthead should unpin")
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	if !a.settings.SidebarPinned {
		t.Fatal("Ctrl+B did not pin")
	}
	blob, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(blob, &restored); err != nil || !restored.SidebarPinned {
		t.Fatalf("pin not saved: %v", err)
	}
	b := newTestApp()
	b.settings = restored
	bt := ui.NewTester(b.view, 1280, 760)
	bt.Frame()
	if b.collectionSide.railWidth != sideWide || b.sideBodyInset(1280) != sideWide+sideBodyGap {
		t.Fatal("a new view did not restore the pinned sidebar")
	}
	tt.RightClickAt(34, 38)
	if a.settings.SidebarPinned {
		t.Fatal("right click did not unpin")
	}
	a.route = route{page: pageRecent}
	tt.Frame()
	tt.ClickAt(34, 38)
	if a.route.page != pageRecent || !a.collectionSide.open || a.settings.SidebarPinned {
		t.Fatal("the detail masthead did not expand its sidebar in place")
	}
}

// Hovering a detail rail expands over its content and leaving restores the permanent narrow rail.
func TestCollectionSidebarDetailRail(t *testing.T) {
	a, tt := sideInputTester(t)
	a.route = route{page: pageRecent}
	a.settings.Motion = "full"
	tt.Move(600, 400)
	tt.Frame()
	if a.collectionSide.railWidth != sideNarrow || a.sideBodyInset(1280) != sideNarrow+sideBodyGap {
		t.Fatal("the detail page did not reserve its narrow rail")
	}
	tt.Move(34, 38)
	tt.Advance(time.Second)
	if !a.collectionSide.open || a.collectionSide.railWidth != sideWide || a.sideBodyInset(1280) != sideNarrow+sideBodyGap {
		t.Fatal("the detail rail did not expand without shifting the body")
	}
	tt.Move(900, 400)
	tt.Advance(259 * time.Millisecond)
	if !a.collectionSide.open {
		t.Fatal("the detail rail closed before its grace period")
	}
	tt.Advance(sideSubpageSlide + 50*time.Millisecond)
	if a.collectionSide.open || a.collectionSide.railWidth != sideNarrow {
		t.Fatal("the detail rail did not settle at its permanent width")
	}
}

func sideExampleCover(a *app, url string, from, to ui.Color) {
	im := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			k := float32(x+y) / 94
			c := from.Mix(to, k)
			im.SetNRGBA(x, y, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
	}
	bmp := ui.NewBitmap(im)
	art := &artwork{bmp: bmp, backdrop: bmp, tint: from.Mix(to, .5), light: .65}
	a.art.add(url, art)
	a.art.add(url+"#backdrop", art)
}

// Save the normal, floating, fixed, dark, solid and PageCover detail states for review.
func TestCollectionSidebarFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	a := homeFixture(t)
	a.settings = defaultSettings()
	a.settings.HomeGlass = true
	a.profile = &music.Account{ID: "1", Name: "Rhine"}
	covers := [][2]string{{"#cf735a", "#312544"}, {"#7da8a0", "#243643"}, {"#db9f6b", "#4e3248"}, {"#d4b5ba", "#534975"}, {"#a68446", "#61372e"}, {"#e1c0ae", "#684746"}}
	for i, pair := range covers {
		sideExampleCover(a, fmt.Sprintf("side-fixture-%d", i), ui.Hex(pair[0]), ui.Hex(pair[1]))
	}
	a.mine = []music.Playlist{
		fixtureList(music.Playlist{ID: "42", Name: "我喜欢的音乐", Fixed: true, TrackCount: 499, ImageURL: "side-fixture-0"}),
		{ID: "43", Name: "深夜通勤", TrackCount: 48, ImageURL: "side-fixture-1"},
		{ID: "44", Name: "Shoegaze 慢慢听", TrackCount: 112, ImageURL: "side-fixture-2"},
	}
	for i := range 10 {
		a.saved = append(a.saved, music.Playlist{ID: strconv.Itoa(800 + i), Name: []string{"日系独立 · 冬", "Post-rock 长曲", "古典入门", "City Pop 黄昏", "Mitski 全集"}[i%5], TrackCount: 64 + i, ImageURL: fmt.Sprintf("side-fixture-%d", (i+2)%len(covers))})
	}
	for i, name := range []string{"Be the Cowboy", "El Reflejo", "Life is Sweet", "Flower In A Hurricane", "After Hours"} {
		a.myAlbums = append(a.myAlbums, fixtureAlbum(music.Album{
			ID:         strconv.Itoa(91 + i),
			Name:       name,
			ImageURL:   fmt.Sprintf("side-fixture-%d", len(covers)-1-i),
			TrackCount: 14 + i,
			SavedAt:    int64(100 - i),
		}))
	}
	a.downloadQueue = []music.Track{fixtureTrack(89, music.Track{}), fixtureTrack(90, music.Track{}), fixtureTrack(91, music.Track{})}
	a.pl.Cue([]music.Track{fixtureTrack(71, music.Track{Name: "封面取色示例", Album: music.Album{ImageURL: "side-fixture-1"}})})
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	tt.Advance(time.Second)
	save := func(name string) { tt.Frame(); saveHomeAcceptance(t, "sidebar-"+name, tt.Image()) }
	save("collapsed-light")
	x, y := sideRowSpot(t, tt, "下载歌曲")
	tt.Move(x, y)
	tt.Advance(200 * time.Millisecond)
	save("collapsed-tip")
	tt.Move(34, 38)
	tt.Advance(370 * time.Millisecond)
	save("opening-light")
	tt.Move(34, 751)
	tt.Advance(800 * time.Millisecond)
	save("hover-light")
	tt.SetDark(true)
	save("hover-dark")
	tt.SetDark(false)
	a.settings.HomeGlass = false
	save("hover-home-glass-off")
	a.settings.HomeGlass = true
	tt.Move(620, 390)
	tt.Advance(time.Second)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(115 * time.Millisecond)
	save("nav-pin-flight-115ms")
	tt.Advance(155 * time.Millisecond)
	save("nav-pin-flight-270ms")
	tt.Advance(time.Second)
	save("pinned-light")
	tt.SetDark(true)
	save("pinned-dark")
	tt.Scroll(61, 650, 0, 385)
	tt.Advance(time.Second)
	save("pinned-dark-library")
	tt.Scroll(61, 650, 0, -385)
	tt.Advance(time.Second)
	tt.SetDark(false)
	a.settings.HomeGlass = false
	save("pinned-home-glass-off")
	a.settings.HomeGlass = true
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(365 * time.Millisecond)
	save("nav-return-flight")
	tt.Advance(time.Second)
	a.settings.SidebarHoverMerge = true
	tt.Move(34, 38)
	tt.Advance(515 * time.Millisecond)
	save("nav-hover-merge-flight")
	tt.Move(34, 690)
	tt.Advance(time.Second)
	save("nav-hover-merged")
	tt.Move(620, 390)
	tt.Advance(2 * time.Second)
	a.settings.SidebarHoverMerge = false
	detail := playlistDetailFixture()
	a.route = detail.route
	a.playlists[neteaseRef(42)] = detail.playlists[neteaseRef(42)]
	a.playlists[neteaseRef(42)].ImageURL = "side-fixture-0"
	tt.Move(620, 390)
	tt.Advance(time.Second)
	tt.Move(3, 200)
	tt.Advance(400 * time.Millisecond)
	save("detail-edge-pagecover")
	tt.Move(34, 38)
	tt.Advance(440 * time.Millisecond)
	save("detail-yield-mid")
	tt.Advance(time.Second)
	tt.Move(34, 751)
	save("detail-hover-pagecover")
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Move(620, 390)
	tt.Advance(150 * time.Millisecond)
	save("nav-detail-pin-flight")
	tt.Advance(time.Second)
	save("detail-pinned-pagecover")

	a.route = route{page: pageHome}
	a.settings.SidebarPinned = false
	a.collectionSide = collectionSideState{}
	a.settings.Motion = "off"
	wide := ui.NewTester(a.view, 1920, 1032)
	wide.Frame()
	saveHomeAcceptance(t, "sidebar-collapsed-wide", wide.Image())
	wide.Move(34, 38)
	wide.Advance(300 * time.Millisecond)
	wide.Move(34, 956)
	wide.Frame()
	saveHomeAcceptance(t, "sidebar-hover-wide", wide.Image())
}

// Dragging the open rail keeps it open, saves the new width, and only
// reserves that width for the page when the rail is pinned.
func TestCollectionSidebarResize(t *testing.T) {
	a, tt := sideInputTester(t)
	if _, ok := tt.Find("调整侧边栏宽度"); ok {
		t.Fatal("collapsed rail should not offer resizing")
	}
	tt.ClickAt(34, 38)
	tt.Frame()
	edge, ok := tt.Find("调整侧边栏宽度")
	if !ok {
		t.Fatal("no resize edge on the expanded rail")
	}
	x, y := edge.X+edge.W/2, edge.Y+edge.H/2
	tt.Press(x, y)
	for range 4 {
		x += 20
		tt.Move(x, y)
		tt.Advance(20 * time.Millisecond)
	}
	tt.Advance(300 * time.Millisecond)
	if !a.collectionSide.open || a.sideBodyInset(1280) != sideNarrow+sideBodyGap {
		t.Fatal("drag closed the floating rail or moved the page")
	}
	tt.Release(x, y)
	tt.Frame()
	if got := a.settings.CollectionSidebarWidth; got != sideWide+80 {
		t.Fatalf("drag width %d, want %d", got, sideWide+80)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(b, &restored); err != nil || restored.CollectionSidebarWidth != sideWide+80 {
		t.Fatalf("resize not saved: %s, %v", b, err)
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Frame()
	if got := a.sideBodyInset(1280); got != sideWide+80+sideBodyGap {
		t.Fatalf("fixed reserve %g, want %d", got, sideWide+80+sideBodyGap)
	}
	if inset := a.sideBodyInset(900); inset > 900-pageMin {
		t.Fatalf("resize leaves too little page room: %g", inset)
	}
}

// The hidden scroll thumb never takes away wheel access to the rest of a library.
func TestCollectionSidebarWheelWithLongLibrary(t *testing.T) {
	a, tt := sideInputTester(t)
	a.settings.SidebarPinned = true
	tt.SetSize(1280, 900)
	a.myAlbums = savedAlbums()
	for i := range 8 {
		a.mine = append(a.mine, music.Playlist{ID: strconv.Itoa(40 + i), Name: fmt.Sprintf("歌单 %d", i)})
		a.saved = append(a.saved, music.Playlist{ID: strconv.Itoa(70 + i), Name: fmt.Sprintf("收藏 %d", i)})
	}
	tt.Frame()
	tt.Scroll(36, 460, 0, 350)
	if a.navScroll.Y < 120 {
		t.Fatalf("the hidden thumb stopped scrolling: %g", a.navScroll.Y)
	}
}

// A sidebar preview opens the full group even from a different profile tab or filter.
func TestCollectionSidebarPreviewOpensFullGroup(t *testing.T) {
	a := mineApp(t, 6)
	a.settings.SidebarPinned = true
	a.settings.HomeGlass = false
	a.settings.Motion = "off"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.AlbumSort = "name"
	a.saved = append(a.saved, music.Playlist{ID: "901", Name: "收藏二"},
		music.Playlist{ID: "902", Name: "收藏三"}, music.Playlist{ID: "903", Name: "收藏四"}, music.Playlist{ID: "904", Name: "收藏五"})
	a.myAlbums = append(a.myAlbums, music.Album{ID: "4", Name: "Apricot"},
		music.Album{ID: "5", Name: "Longplay"})
	// Even if the API sends liked tracks last, they take the first preview slot.
	liked := a.mine[0]
	a.mine = append(a.mine[1:], liked)
	tt := ui.NewTester(a.view, 1280, 1040)
	for _, group := range []struct {
		kind, label, shown, hidden string
	}{
		{mineMade, "查看全部我的歌单（6）", "我喜欢的音乐", "歌单 6"},
		{mineSaved, "查看全部收藏的歌单（5）", "收藏三", "收藏五"},
		{mineAlbums, "查看全部我的专辑（5）", "Mango", "Zebra"},
	} {
		a.route = route{page: pageHome}
		a.users[neteaseRef(1)].tab = 1
		a.mineView = mineView{only: onlyArtists, query: "existing search"}
		tt.Frame()
		if _, ok := tt.Find(group.shown); !ok {
			t.Fatalf("missing preview %q for %s", group.shown, group.kind)
		}
		if _, ok := tt.Find(group.hidden); ok {
			t.Fatalf("overflow item %q is in the sidebar", group.hidden)
		}
		if group.kind == mineSaved {
			if err := tt.Click("收藏的歌单"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if _, ok := tt.Find(group.shown); ok {
				t.Fatal("folding the group left its preview visible")
			}
		}
		if err := tt.Click(group.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.route != (route{page: pageUser, ref: neteaseRef(1)}) || !a.mineView.open[group.kind] ||
			!a.mineView.shown(group.kind) || a.mineView.query != "" || a.mineView.reveal != "" || a.users[neteaseRef(1)].tab != 0 {
			t.Fatalf("the overflow link didn't open %s: route=%+v view=%+v tab=%d", group.kind, a.route, a.mineView, a.users[neteaseRef(1)].tab)
		}
		if _, ok := tt.Find(group.hidden); !ok {
			t.Fatalf("the full %s group is missing %q", group.kind, group.hidden)
		}
	}
}

// The settings switch persists and lets both rail widths reach and open overflow items.
func TestCollectionSidebarAllSetting(t *testing.T) {
	a, tt := sideInputTester(t)
	a.profile = &music.Account{ID: "1"}
	a.mine, a.saved, a.myAlbums = madePlaylists(24), madePlaylists(18), savedAlbums()
	for i := range a.saved {
		a.saved[i].ID = strconv.FormatInt(neteaseNum(a.saved[i].ID)+200, 10)
		a.saved[i].Name = fmt.Sprintf("收藏 %02d", i+1)
	}
	a.settings.AlbumSort = "name"
	album := a.myAlbums[0]
	a.albums[accountRef(album.ID)] = &albumData{album: fixtureAlbumPage(album)}
	toggle := func(want bool) {
		t.Helper()
		a.openSettingsAt(settingsHome)
		tt.Frame()
		if err := tt.Click("侧边栏列出全部歌单"); err != nil {
			t.Fatal(err)
		}
		var saved settings
		body, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(body, &saved); err != nil {
			t.Fatal(err)
		}
		if a.settings.SidebarAll != want || saved.SidebarAll != want {
			t.Fatalf("sidebar all setting in memory=%t, on disk=%t, want %t", a.settings.SidebarAll, saved.SidebarAll, want)
		}
		a.settingsOpen = false
		tt.Frame()
	}
	toggle(true)
	if _, ok := tt.Find("歌单 24"); ok {
		t.Fatal("full list built rows outside the viewport")
	}
	tt.Scroll(sideIconAxis, 420, 0, 680)
	if a.collectionSide.open || a.navScroll.Y < 600 {
		t.Fatalf("collapsed list failed to scroll: open=%t offset=%g", a.collectionSide.open, a.navScroll.Y)
	}
	if _, ok := tt.Find("歌单 24"); !ok {
		t.Fatal("scrolling did not reveal the end of my playlists")
	}
	tt.ClickAt(sideIconAxis, 44)
	tt.Frame()
	tt.Scroll(sideIconAxis, 420, 0, 2000)
	r, ok := tt.Find("Zebra")
	if !a.collectionSide.open || !ok || r.Y+r.H > 760-sideFoot {
		t.Fatalf("last album not in expanded viewport: open=%t found=%t bounds=%+v", a.collectionSide.open, ok, r)
	}
	tt.ClickAt(sideIconAxis, r.Y+r.H/2)
	if a.route != (route{page: pageAlbum, ref: accountRef(album.ID)}) {
		t.Fatalf("last album did not open: got %+v", a.route)
	}
	a.route = route{page: pageHome}
	toggle(false)
	if a.navScroll.Y != 0 {
		t.Fatalf("preview started scrolled: %g", a.navScroll.Y)
	}
	if _, ok := tt.Find("歌单 6"); ok {
		t.Fatal("preview kept an overflow playlist")
	}
}

// An opened rail leaves the floating player's cover clickable and its HOLD readout clear.
func TestCollectionSidebarFloatingPlayerCover(t *testing.T) {
	a, tt := sideInputTester(t)
	tt.SetSize(1180, 760)
	a.settings.BarDocked = false
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "歌", Duration: 180000})})
	tt.Frame()
	tt.Move(sideIconAxis, 44)
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	cover := a.barSpot.cover
	x, y := cover.X+cover.W/2, cover.Y+cover.H/2
	if !a.collectionSide.open || cover.W <= 0 || cover.X <= sideWide {
		t.Fatalf("floating cover geometry with rail open=%t width=%g: cover=%+v island=%+v", a.collectionSide.open, a.collectionSide.railWidth, cover, a.barBox)
	}
	tt.ClickAt(x, y)
	if !a.nowPlaying {
		t.Fatal("the sidebar took the click meant for the floating cover")
	}
}

// HOLD shifts the content and player from their current positions, including on a quick reversal.
func TestCollectionSidebarPinLayoutMotion(t *testing.T) {
	a, tt := sideInputTester(t)
	a.settings.Motion = "full"
	a.settings.BarDocked = false
	tt.ClickAt(sideIconAxis, 38)
	tt.Advance(time.Second)
	if !a.collectionSide.open {
		t.Fatal("the sidebar did not open over the page")
	}
	positions := func() [2]float32 {
		tt.Frame()
		return [2]float32{a.sideBodyInset(1280), a.barBox.X}
	}
	hold := func() { tt.ClickAt(sideIconAxis, 760-sideFoot/2) }
	start := positions()
	hold()
	if got := positions(); !a.settings.SidebarPinned || got != start {
		t.Fatalf("fixing the sidebar jumped from %v to %v", start, got)
	}
	tt.Advance(100 * time.Millisecond)
	mid := positions()
	hold()
	if got := positions(); a.settings.SidebarPinned || got != mid {
		t.Fatalf("releasing the sidebar jumped from %v to %v", mid, got)
	}
	tt.Advance(100 * time.Millisecond)
	reversed := positions()
	tt.Advance(time.Second)
	collapsed := positions()
	hold()
	tt.Advance(100 * time.Millisecond)
	fromNarrow := positions()
	tt.Advance(time.Second)
	pinned := positions()
	for i, layer := range []string{"content", "player"} {
		if !(start[i] < mid[i] && mid[i] < pinned[i] && collapsed[i] <= reversed[i] && reversed[i] < mid[i] &&
			collapsed[i] < fromNarrow[i] && fromNarrow[i] < pinned[i]) {
			t.Errorf("%s did not slide through intermediate positions: opened %v, pinning %v, releasing %v, collapsed %v, pinning from narrow %v, pinned %v",
				layer, start[i], mid[i], reversed[i], collapsed[i], fromNarrow[i], pinned[i])
		}
	}
	if collapsed[0] != sideNarrow+sideBodyGap || pinned[0] != sideWide+sideBodyGap {
		t.Fatalf("pinning changed the final page margins: %v → %v", collapsed, pinned)
	}
	a.settings.PowerSaver = true
	hold()
	if got := positions()[0]; got != collapsed[0] {
		t.Fatalf("power saver animated the page margin: %v", got)
	}
}

// The home overlay lets the underlying color through but blurs the edge instead of showing it sharply.
func TestCollectionSidebarHomeOverlayCoverage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.HomeGlass = true
	a.motion = motionOff
	sideExampleCover(a, "home-edge-cover", ui.RGB(70, 145, 98), ui.RGB(170, 63, 150))
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Album: music.Album{ImageURL: "home-edge-cover"}})})
	control := false
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		surface, paint := a.homeSurface(), a.homeBackdrop(c)
		if paint == nil {
			t.Fatal("fixture did not load the home cover background")
		}
		ui.Box(c).Fill().Background(surface).Draw(paint)
		if control {
			ui.Box(c).Absolute().Left(126).Top(0).Bottom(0).Width(76).Background(ui.RGB(255, 0, 0))
		}
		a.sidebar(c, surface, paint)
	}, 1280, 760)
	tt.Frame()
	const inside, outside = 181, 209
	ys := [...]int{1, 435, 758}
	var clean, justOutside [len(ys)]color.RGBA
	for i, y := range ys {
		clean[i] = tt.Image().RGBAAt(inside, y)
		justOutside[i] = tt.Image().RGBAAt(outside, y)
	}
	control = true
	tt.Frame()
	raw := tt.Image().RGBAAt(inside, ys[1])
	if raw == clean[1] {
		t.Fatal("fixture control did not enter the rail's path")
	}
	tt.Move(34, 38)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	for i, y := range ys {
		if got := tt.Image().RGBAAt(inside, y); got == clean[i] || got == raw {
			t.Fatalf("the rail hid the control or showed it unfiltered at y=%d: %v", y, got)
		}
		if got := tt.Image().RGBAAt(outside, y); int(justOutside[i].G)-int(got.G) < 12 {
			t.Fatalf("the control's color didn't spread past its edge at y=%d", y)
		}
	}
}

// With glass off, the expanded detail rail masks underlying controls without changing the cover gradient.
func TestCollectionSidebarDetailCoverage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.HomeGlass = false
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	a.motion = motionOff
	sideExampleCover(a, "detail-edge-cover", ui.RGB(160, 180, 220), ui.RGB(235, 185, 150))
	a.pageWash = pageBackdropState{shown: a.art.get("detail-edge-cover", false), tint: ui.RGB(225, 180, 220), mix: 1}
	control := false
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		paint := a.pageWash.paint(1)
		ui.Box(c).Fill().Background(a.pal.bg).Draw(paint)
		if control {
			ui.Box(c).Absolute().Left(100).Top(420).Size(100, 30).Background(ui.RGB(255, 0, 0))
		}
		a.prepareSidebarNav(c)
		a.sidebar(c, a.pal.bg, paint)
	}, 1280, 760)
	tt.Frame()
	before := tt.Image().RGBAAt(120, 435)
	control = true
	tt.Frame()
	if tt.Image().RGBAAt(120, 435) == before {
		t.Fatal("fixture control did not overlap the sidebar area")
	}
	tt.ClickAt(34, 38)
	tt.Frame()
	if got := tt.Image().RGBAAt(120, 435); got != before {
		t.Fatalf("detail rail did not restore the page gradient over the underlying control: %v, want %v", got, before)
	}
}
