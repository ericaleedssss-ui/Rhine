package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Dragging and replacing even the Home tab saves five entries across restart.
func TestHeaderNavPersonalization(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Column(c.Key("editor")).Fill().Gap(6).Children(func() { a.headerNavEditor(c, a.inkOn(false)) })
	}, 390, 340)
	tt.Frame()
	from, ok := tt.Find("拖动 我的")
	if !ok {
		t.Fatal("drag handle unavailable")
	}
	to, ok := tt.Find("拖动 歌单")
	if !ok {
		t.Fatal("drop target unavailable")
	}
	x, y := from.X+from.W/2, from.Y+from.H/2
	dest := to.Y + to.H/2
	tt.Move(x, y)
	tt.Press(x, y)
	tt.Move(x, y-12)
	tt.Frame()
	tt.Move(x, dest)
	tt.Frame()
	tt.Release(x, dest)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	want := [headerSlots]headerTab{headerHome, headerMine, headerPlaylists, headerFM, headerPodcasts}
	if order := a.settings.headerTabOrder(); order != want {
		t.Fatalf("drag saved %v, want %v", order, want)
	}
	if err := tt.Click("更换 首页"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("我的音乐云盘"); err != nil {
		t.Fatal(err)
	}
	want[0] = headerCloud
	b, err := json.Marshal(a.settings)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(b, &restored); err != nil || restored.headerTabOrder() != want {
		t.Fatalf("customization lost across restart: %v", err)
	}
}

// A tab's context menu updates the actual header and allows opening the settings editor.
func TestHeaderNavMenuInShell(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.shellHeader(c, 72, ui.Transparent)
	}, 1200, 150)
	tt.Frame()
	if err := tt.RightClick("首页"); err != nil {
		t.Fatal(err)
	}
	if !a.menu.open || len(a.menu.groups) != 2 || len(a.menu.groups[0]) < 1 || len(a.menu.groups[1]) != 1 {
		t.Fatal("the tab's context menu did not open")
	}
	acts := a.menu.groups[0]
	acts[0].do()
	tt.Frame()
	if _, ok := tt.Find("首页"); ok {
		t.Fatal("hidden tab was still present on the header")
	}
	if _, ok := tt.Find("排行榜"); !ok {
		t.Fatal("the replacement tab is missing")
	}
	a.menu.groups[1][0].do()
	if !a.settingsOpen || a.settingsTab != settingsHome || !a.headerEdit {
		t.Fatal("the context menu did not open the navigation editor")
	}
}

// An old saved layout keeps its visible order and fills the vacated slot.
func TestHeaderNavInsertsFMIntoSavedOrder(t *testing.T) {
	var s settings
	if err := json.Unmarshal([]byte(`{"headerOrder":[0,2,1,3],"headerHidden":[2]}`), &s); err != nil {
		t.Fatal(err)
	}
	want := [headerSlots]headerTab{headerHome, headerPlaylists, headerFM, headerMine, headerCharts}
	if got := s.headerTabOrder(); got != want {
		t.Fatalf("legacy layout migrated to %v with hidden tabs %v", got, s.HeaderHidden)
	}
	s.HeaderOrder = []headerTab{headerHome, headerFM, headerPodcasts, headerPlaylists, headerMine}
	s.HeaderHidden = nil
	if got := s.headerTabOrder(); !slices.Equal(got[:], s.HeaderOrder) {
		t.Fatalf("an explicitly moved FM tab was reordered: %v", got)
	}
}

// A new cache process can reuse encoded covers, and a corrupt file is fetched again.
func TestCoverDiskSurvivesRestartAndRepairs(t *testing.T) {
	var art bytes.Buffer
	if err := png.Encode(&art, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(art.Bytes())
	}))
	defer server.Close()
	dir := t.TempDir()
	url := server.URL + "/cover"
	check := func(d *artDisk, want int32) {
		t.Helper()
		if art, err := loadArtWithDisk(d, url, false, false, false); art == nil || err != nil || hits.Load() != want {
			t.Fatalf("hits=%d want=%d, err=%v", hits.Load(), want, err)
		}
	}
	d := newArtDisk(dir, 1<<20)
	check(d, 1)
	check(newArtDisk(dir, 1<<20), 1)
	if err := os.WriteFile(d.path(url), []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(newArtDisk(dir, 1<<20), 2)
	check(newArtDisk(dir, 1<<20), 2)
}

// Eviction frees the oldest covers, and a fetch in flight cannot refill a cleared cache.
func TestCoverDiskLimitAndClear(t *testing.T) {
	dir := t.TempDir()
	d := newArtDisk(dir, 100)
	for i := byte(0); i < 12; i++ {
		url := "https://example.test/" + string(rune('a'+i))
		_, epoch := d.read(url)
		d.write(url, bytes.Repeat([]byte{i}, 10), epoch)
		when := time.Unix(1000+int64(i), 0)
		if err := os.Chtimes(d.path(url), when, when); err != nil {
			t.Fatal(err)
		}
	}
	if size := d.usage(); size > 100 {
		t.Fatalf("cache used %d bytes over its 100-byte limit", size)
	}
	if b, _ := d.read("https://example.test/a"); b != nil {
		t.Fatal("oldest cached cover survived eviction")
	}
	if b, _ := d.read("https://example.test/l"); len(b) != 10 {
		t.Fatal("newest cached cover lost")
	}
	const pending = "https://example.test/pending"
	_, ticket := d.read(pending)
	other := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.clear()
	d.write(pending, []byte("queued"), ticket)
	if size := d.usage(); size != 0 {
		t.Fatalf("cleared cache filled from a pending request: %d", size)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated file lost: %v", err)
	}
}

// Removing a comment appearing in two sections preserves the in-progress UI snapshot.
func TestCloudy1310DeleteCommentInBothSections(t *testing.T) {
	a := newTestApp()
	original := deleteComment
	called := make(chan string, 1)
	deleteComment = func(_, _, id string) error { called <- id; return nil }
	defer func() { deleteComment = original }()
	both := music.Comment{ID: "42"}
	cs := commentState{hot: []music.Comment{both, {ID: "10"}}, latest: []music.Comment{both, {ID: "11"}}, total: 10}
	hot, latest := cs.hot, cs.latest
	a.removeComment(&cs, "42")
	select {
	case id := <-called:
		if id != "42" {
			t.Fatalf("requested removal of %q", id)
		}
	case <-time.After(time.Second):
		t.Fatal("comment removal not sent")
	}
	if cs.total != 9 || len(cs.hot) != 1 || len(cs.latest) != 1 || cs.hot[0].ID != "10" || cs.latest[0].ID != "11" {
		t.Fatalf("unexpected sections after deletion: %v %v (%d)", cs.hot, cs.latest, cs.total)
	}
	if hot[0].ID != "42" || latest[0].ID != "42" {
		t.Fatal("an active render snapshot changed during deletion")
	}
}

// A downloaded song sends the like for its online ID while an unlinked file sends none.
func TestCloudy1310LikeDownloadedTrack(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	original := likeSong
	called := make(chan music.Ref, 2)
	likeSong = func(ref music.Ref, _ bool) error { called <- ref; return nil }
	defer func() { likeSong = original }()
	local := fixtureTrack(-1, music.Track{LocalPath: "untagged.aiff"})
	download := fixtureTrack(7, music.Track{LocalPath: "rhine-download.flac"})
	online := fixtureSong(7)
	a.toggleLike(&local)
	a.toggleLike(&download)
	select {
	case ref := <-called:
		if ref != neteaseRef(7) {
			t.Fatalf("sent a like for %v", ref)
		}
	case <-time.After(time.Second):
		t.Fatal("like was not sent")
	}
	if a.isLiked(&local) || !a.isLiked(&download) || !a.isLiked(&online) {
		t.Fatal("download and online song do not share a like")
	}
}

// A newer stream privilege makes the matching queue song playable and leaves local items alone.
func TestCloudy1310QueuePrivilegeRefresh(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{
		withRights(fixtureSong(5), 1, nil),
		withRights(fixtureSong(6), 1, nil),
		withRights(fixtureTrack(5, music.Track{LocalPath: "downloaded.flac"}), 1, nil),
	}
	a.pl.Cue(slices.Clone(tracks))
	a.privilegesCame(a.accountScope.Current(), rights(map[int64]fixturePrivilege{5: {Pl: 320000}}), nil)
	q := a.pl.Queue()
	if len(q) != len(tracks) || q[0].Unavailable || !q[1].Unavailable || string(q[2].Extra) != string(tracks[2].Extra) {
		t.Fatalf("privilege refresh changed the wrong queue songs: %#v", q)
	}
}
