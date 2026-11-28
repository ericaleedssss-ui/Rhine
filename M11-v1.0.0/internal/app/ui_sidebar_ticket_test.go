package app

import (
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"

	"netease-music-mygo/internal/netease"
)

// The collapsed viewport divides its cover slots without borrowing another group's spare slots.
func TestCollectionSidebarAdaptiveAllocation(t *testing.T) {
	for _, tc := range []struct {
		height float32
		want   [3]int
		short  bool
	}{
		{505, [3]int{}, true},
		{610, [3]int{2, 0, 0}, true},
		{760, [3]int{2, 2, 1}, false},
		{900, [3]int{3, 3, 2}, false},
		{960, [3]int{3, 4, 3}, false},
		{1032, [3]int{3, 4, 4}, false},
		{1040, [3]int{3, 4, 4}, false},
		{1600, [3]int{5, 5, 5}, false},
	} {
		got := sideAllocate(tc.height, 94, 5, 3)
		if got.counts != tc.want || got.short != tc.short {
			t.Errorf("height %.0f: got %+v, want %v and short=%t", tc.height, got, tc.want, tc.short)
		}
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.mine = madePlaylists(1)
	a.saved = madePlaylists(5)
	a.myAlbums = savedAlbums()
	for _, pinned := range []bool{false, true} {
		a.settings.SidebarPinned = pinned
		var got [3]int
		i := -1
		for _, row := range a.sideList(760, 94, time.Time{}, true) {
			if row.group != "" {
				i++
			} else if row.artwork {
				got[i]++
			}
		}
		if got != [3]int{1, 2, 1} {
			t.Fatalf("pinned=%t: a group took another's slots: %v", pinned, got)
		}
	}
}

// Shortening and growing the window retargets the same row and removes completed exits.
func TestCollectionSidebarAdaptiveResize(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.mine = madePlaylists(6)
	a.saved = madePlaylists(6)
	a.myAlbums = savedAlbums()
	a.myAlbums[2].Name = "Resize fixture album"
	tt := ui.NewTester(a.view, 1180, 1040)
	tt.Advance(time.Second)
	thirdAlbum := &a.collectionSide.covers.groups[2][3]
	tt.SetSize(1180, 760)
	tt.Advance(90 * time.Millisecond)
	mid, moving := thirdAlbum.value(tt.Now())
	if thirdAlbum.to != 0 || !moving || mid <= 0 || mid >= 1 {
		t.Fatalf("the outgoing cover didn't shrink in place: %+v, %.2f", thirdAlbum, mid)
	}
	tt.SetSize(1180, 1040)
	turned, moving := thirdAlbum.value(tt.Now())
	if thirdAlbum.to != 1 || !moving || turned != mid {
		t.Fatalf("reversing resized a different row or jumped: %+v, %.2f vs %.2f", thirdAlbum, turned, mid)
	}
	tt.Advance(460 * time.Millisecond)
	if v, moving := thirdAlbum.value(tt.Now()); v != 1 || moving {
		t.Fatalf("the interrupted arrival did not settle: %.2f, moving=%t", v, moving)
	}
	tt.SetSize(1180, 610)
	tt.Advance(340 * time.Millisecond)
	tt.Frame()
	if a.collectionSide.covers.moving {
		t.Fatal("completed exits are still tracked")
	}
	if _, ok := tt.Find("我的专辑"); ok {
		t.Fatal("the extremely short rail kept an album group")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetSize(1180, 1040)
	if v, moving := thirdAlbum.value(tt.Now()); v != 1 || moving {
		t.Fatalf("reduced motion did not resize immediately: %.2f, moving=%t", v, moving)
	}
}

// Play times from both sources rank collections, with the liked playlist ahead of every timestamp.
func TestCollectionSidebarRecentOrder(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.mine, a.saved, a.myAlbums = madePlaylists(4), madePlaylists(4), savedAlbums()
	for i := range a.saved {
		a.saved[i].ID += 200
	}
	memo := a.homeMemoAccount()
	memo.PlaylistPlayed = map[int64]int64{102: 180, 103: 140, 301: 110, 303: 160}
	a.homeSections.recent.items = []netease.RecentlyPlayedPlaylist{{Playlist: a.saved[1], At: time.UnixMilli(190)}}
	memo.AlbumPlayed = map[int64]int64{2: 140}
	memo.Recent = []memoBookmark{{Track: netease.Track{Album: netease.Album{ID: 3}}, At: 250}}
	mine, saved, albums := a.sideRecentCovers()
	if mine[0].ID != 100 || mine[1].ID != 102 || saved[0].ID != 301 || saved[1].ID != 303 || albums[0].ID != 3 || albums[1].ID != 2 {
		t.Fatalf("wrong recent order: %v, %v, %d %d", playlistIDs(mine), playlistIDs(saved), albums[0].ID, albums[1].ID)
	}
}

// HOLD, the masthead and the keyboard use the same persisted pin and the full capsule leaves input when pinned.
func TestCollectionSidebarHoldAndIssue(t *testing.T) {
	a, tt := sideInputTester(t)
	now := tt.Now()
	if err := tt.Click("HOLD · 固定侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f := a.collectionSide.nav.frame; !a.settings.SidebarPinned || f.capsule != 0 || f.pinShift != 1 || f.interactive {
		t.Fatalf("HOLD did not take the whole capsule out: %+v", f)
	}
	for _, label := range []string{fmt.Sprintf("Nº%d", dailyIssue(now)), fmt.Sprintf("No.%d", dailyIssue(now)), sideMastDate(now)} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing current mast or daily issue data: %q", label)
		}
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Frame()
	if f := a.collectionSide.nav.frame; a.settings.SidebarPinned || f.capsule != 1 || !f.interactive {
		t.Fatalf("Ctrl+B didn't restore the capsule: %+v", f)
	}
	tt.ClickAt(sideIconAxis, 44)
	tt.ClickAt(sideIconAxis, 44)
	if !a.settings.SidebarPinned {
		t.Fatal("the ticket no longer pins")
	}
	if err := tt.Click("HOLD · 固定侧栏"); err != nil {
		t.Fatal(err)
	}
	if a.settings.SidebarPinned {
		t.Fatal("the switch doesn't turn off a pin set by the ticket")
	}
}

// The dot used to move with the lettering. It stamps only after the label has settled in either direction.
func TestCollectionSidebarTicketMotion(t *testing.T) {
	epoch := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	var state sideTicketState
	state.update(epoch, false, false)
	state.update(epoch, true, false)
	at := func(ms int) sideTicketPose {
		pose, _ := state.pose(epoch.Add(time.Duration(ms) * time.Millisecond))
		return pose
	}
	if p := at(200); p.letters[0] <= 0 || p.letters[1] != 0 || p.line != 0 || p.dotAlpha != 0 {
		t.Fatalf("the first letter didn't start before the date: %+v", p)
	}
	if p := at(510); p.letters[3] <= 0 || p.line <= 0 || p.dateAlpha != 0 || p.dotAlpha != 0 {
		t.Fatalf("the rule didn't arrive between writing and stamping: %+v", p)
	}
	for _, ms := range []int{0, 600, 619, 620} {
		if p := at(ms); p.dotAlpha != 0 {
			t.Fatalf("the dot appeared before the open stamp at %d ms: %+v", ms, p)
		}
	}
	if p := at(650); p.issueAlpha != 0 || p.dateAlpha <= 0 || p.letters != sideTicketRest(true).letters || p.dotAlpha <= 0 || p.dotScale <= 1 {
		t.Fatalf("the stamp and date didn't start before the issue: %+v", p)
	}
	if p := at(790); p.issueAlpha <= 0 || p.issueX == -8 {
		t.Fatalf("the issue didn't follow the date: %+v", p)
	}
	if got := at(1300); got != sideTicketRest(true) {
		t.Fatalf("the open stamp didn't settle: %+v", got)
	}
	state.update(epoch.Add(2*time.Second), false, false)
	for _, ms := range []int{2000, 2090, 2199, 2459, 2460} {
		if p := at(ms); p.dotAlpha != 0 {
			t.Fatalf("the dot appeared before the close stamp at %d ms: %+v", ms-2000, p)
		}
	}
	if p := at(2120); p.line != 0 || p.dateAlpha != 0 || p.dateClip != 0 || p.issueAlpha != 0 || p.lift <= 0 {
		t.Fatalf("the mast details lingered after 120ms: %+v", p)
	}
	if p := at(2490); p.tail != 0 || p.lift != 0 || p.dotAlpha <= 0 || p.dotScale <= 1 {
		t.Fatalf("the close stamp didn't start on the settled label: %+v", p)
	}
	if got := at(3000); got != sideTicketRest(false) {
		t.Fatalf("the close stamp didn't settle: %+v", got)
	}
	state.update(epoch.Add(3*time.Second), true, false)
	if got, active := state.update(epoch.Add(3850*time.Millisecond), false, false); !active || got.dotAlpha != 0 || got.tail != 1 {
		t.Fatalf("reversing during the stamp dragged the dot along: %+v", got)
	}
	if got, active := state.update(epoch.Add(4*time.Second), true, true); active || got != sideTicketRest(true) {
		t.Fatalf("reduced motion did not jump to the full ticket: %+v", got)
	}

	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 91}})
	tt := ui.NewTester(func(c *ui.Context) {
		a.sideTicket(c, 12, sideTicketRest(false), true)
	}, 140, 52)
	dot := image.Rect(35, 19, 59, 39)
	pixels := func() []byte {
		r := image.NewRGBA(dot)
		draw.Copy(r, dot.Min, tt.Image(), dot, draw.Src, nil)
		return r.Pix
	}
	paused := string(pixels())
	a.pl.Hold(0)
	tt.Frame()
	tt.Advance(950 * time.Millisecond)
	tt.Frame()
	if string(pixels()) == paused {
		t.Fatal("playing didn't paint the orange halo")
	}
	a.pl.TogglePlay()
	tt.Frame()
	tt.Advance(950 * time.Millisecond)
	if string(pixels()) != paused {
		t.Fatal("the halo stayed after pause")
	}
}

// A merged rail scrolls its list, then reopens at the first row after collapsing.
func TestCollectionSidebarScrollResets(t *testing.T) {
	a, tt := sideInputTester(t)
	a.settings.SidebarHoverMerge = true
	a.mine, a.saved, a.myAlbums = madePlaylists(6), madePlaylists(6), savedAlbums()
	for i := range a.saved {
		a.saved[i].ID += 200
	}
	tt.ClickAt(sideIconAxis, 44)
	tt.Frame()
	tt.Scroll(sideIconAxis, 420, 0, 200)
	if a.navScroll.Y <= 0 {
		t.Fatal("the merged list couldn't scroll")
	}
	tt.Move(900, 400)
	tt.Advance(sideLeave + time.Second)
	tt.Frame()
	if a.collectionSide.open || a.navScroll.Y != 0 {
		t.Fatalf("closed list left its scroll position at %.1f", a.navScroll.Y)
	}
}

// Save the requested rail states at each window size, plus the ticket and resize transitions.
func TestSidebarTicketFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	if b, err := os.ReadFile("../../resources/fonts/LibreBodoni-Italic.ttf"); err == nil {
		if err = ui.RegisterFont(b, "Rhine Radar Serif"); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range [][2]int{{1180, 760}, {1440, 900}, {1920, 1040}} {
		a := sidebarTicketFixture(t)
		a.settings.Motion = "off"
		w, h := size[0], size[1]
		tt := ui.NewTester(a.view, w, h)
		prefix := fmt.Sprintf("sidebar-%dx%d-", w, h)
		save := func(state string) { tt.Frame(); saveHomeAcceptance(t, prefix+state, tt.Image()) }
		save("collapsed")
		tt.Move(sideIconAxis, 44)
		tt.Advance(320 * time.Millisecond)
		tt.Move(sideIconAxis, float32(h)-22)
		save("hover")
		tt.Key(ui.Ctrl, ui.KeyB)
		tt.Move(float32(w)/2, 110)
		save("pinned")
		if w == 1180 {
			tt.Scroll(sideIconAxis, 410, 0, 480)
			save("pinned-scrolled")
			tt.SetDark(true)
			save("pinned-dark")
		}
	}
	a := sidebarTicketFixture(t)
	tt := ui.NewTester(a.view, 1180, 760)
	tt.Advance(time.Second)
	tt.SetSize(1180, 900)
	tt.Advance(85 * time.Millisecond)
	saveHomeAcceptance(t, "sidebar-resize-enter", tt.Image())
	tt.Advance(460 * time.Millisecond)
	saveHomeAcceptance(t, "sidebar-resize-enter-settled", tt.Image())
	tt.SetSize(1180, 760)
	tt.Advance(65 * time.Millisecond)
	saveHomeAcceptance(t, "sidebar-resize-exit", tt.Image())
	tt.Advance(340 * time.Millisecond)
	saveHomeAcceptance(t, "sidebar-resize-exit-settled", tt.Image())

	expanded := false
	ticket := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(sideWide).Padding(20, 0).Children(func() {
			a.sideBrand(c, expanded, false)
		})
	}, 290, 84)
	a.collectionSide.ticket.ready = false
	ticket.Frame()
	save := func(state string) { ticket.Frame(); saveHomeAcceptance(t, "ticket-"+state, ticket.Image()) }
	save("closed")
	expanded = true
	ticket.Frame()
	ticket.Advance(260 * time.Millisecond)
	save("writing")
	ticket.Advance(275 * time.Millisecond)
	save("rule")
	ticket.Advance(75 * time.Millisecond)
	save("pre-stamp-open")
	ticket.Advance(35 * time.Millisecond)
	save("stamp-open")
	ticket.Advance(145 * time.Millisecond)
	save("issue")
	ticket.Advance(450 * time.Millisecond)
	save("open")
	expanded = false
	ticket.Frame()
	ticket.Advance(90 * time.Millisecond)
	save("closing")
	ticket.Advance(360 * time.Millisecond)
	save("pre-stamp-closed")
	ticket.Advance(35 * time.Millisecond)
	save("stamp-closed")
	ticket.Advance(500 * time.Millisecond)
	save("closed-again")
}

// Capture the full-screen preview, the settings switch, and both ends of the full list.
func TestSidebarAllFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	if b, err := os.ReadFile("../../resources/fonts/LibreBodoni-Italic.ttf"); err == nil {
		if err = ui.RegisterFont(b, "Rhine Radar Serif"); err != nil {
			t.Fatal(err)
		}
	}
	a := sidebarTicketFixture(t)
	a.settings.Motion = "off"
	tt := ui.NewTester(a.view, 1920, 1040)
	save := func(name string) {
		tt.Frame()
		saveHomeAcceptance(t, name, tt.Image())
	}
	save("full-screen-preview")
	a.openSettingsAt(settingsHome)
	tt.Frame()
	save("settings-off")
	if err := tt.Click("侧边栏列出全部歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	save("settings-on")
	a.settingsOpen = false
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Move(800, 120)
	save("full-list-top")
	tt.Scroll(sideIconAxis, 450, 0, 1400)
	tt.Move(800, 120)
	save("full-list-bottom")
}

func sidebarTicketFixture(t *testing.T) *app {
	t.Helper()
	a := homeFixture(t)
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.HomeGlass = true
	a.homeSections.weekly.report = &netease.WeeklyScore{Days: []netease.ScoreDay{{Date: time.Now().Format(time.DateOnly), Minutes: 134}}}
	a.mine = madePlaylists(6)
	playlists := []string{"深夜通勤", "Shoegaze 慢慢听", "独立流行", "电影里的钢琴", "夜航"}
	saved := []string{"飞蚊症", "Post-rock 长曲", "日系独立 · 冬", "古典入门", "City Pop 黄昏", "Mitski 全集"}
	albums := []string{"痛 / 快", "Moda", "Be the Cowboy", "El Reflejo", "Life is Sweet", "After Hours"}
	for i := range 6 {
		a.mine[i].CoverURL = sidebarTicketFixtureCover(t, a, filepath.Join("art", fmt.Sprintf("a%d.jpg", i)), i)
		if i > 0 {
			a.mine[i].Name = playlists[i-1]
		}
		a.saved = append(a.saved, netease.Playlist{ID: int64(800 + i), Name: saved[i],
			CoverURL: sidebarTicketFixtureCover(t, a, filepath.Join("art", fmt.Sprintf("a%d.jpg", i+6)), i+6)})
		a.myAlbums = append(a.myAlbums, netease.AlbumProfile{Album: netease.Album{ID: int64(900 + i), Name: albums[i],
			PicURL: sidebarTicketFixtureCover(t, a, filepath.Join("covers", fmt.Sprintf("c%d.jpg", i)), i+12)}, SubTime: int64(20 - i)})
	}
	return a
}

func sidebarTicketFixtureCover(t *testing.T, a *app, path string, index int) string {
	t.Helper()
	key := fmt.Sprintf("ticket-example-%d", index)
	if dir := os.Getenv("NM_SIDEBAR_ASSETS"); dir != "" {
		file, err := os.Open(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		cover, err := jpeg.Decode(file)
		if err != nil {
			t.Fatal(err)
		}
		thumb := image.NewNRGBA(image.Rect(0, 0, 96, 96))
		draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), cover, cover.Bounds(), draw.Src, nil)
		bmp := ui.NewBitmap(thumb)
		a.art.add(key, &artwork{bmp: bmp, backdrop: bmp, light: .65})
	} else {
		sideExampleCover(a, key, ui.Hex("#c48273"), ui.Hex("#40516a"))
	}
	return key
}
