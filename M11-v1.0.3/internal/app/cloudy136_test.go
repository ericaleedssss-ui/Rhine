package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Browsing more than the page budget evicts old pages, without discarding a
// current or in-flight response.
func TestCloudy136PageCache(t *testing.T) {
	a := newTestApp()
	a.pageSeen = map[route]time.Time{}
	for id := int64(1); id <= maxCachedPlaylists+2; id++ {
		ref := neteaseRef(id)
		a.playlists[ref] = &music.Playlist{ID: ref.ID}
		a.pageSeen[pageKey(pagePlaylist, ref)] = time.Unix(id, 0)
	}
	a.route = pageKey(pagePlaylist, neteaseRef(1))
	a.loadingPl[neteaseRef(2)] = true
	a.trimPageCaches()
	if len(a.playlists) != maxCachedPlaylists || a.playlists[neteaseRef(1)] == nil || a.playlists[neteaseRef(2)] == nil ||
		a.playlists[neteaseRef(3)] != nil || a.playlists[neteaseRef(4)] != nil || a.playlists[neteaseRef(5)] == nil {
		t.Fatal("eviction did not preserve the visible and in-flight pages or the latest entries")
	}
	if _, ok := a.pageSeen[pageKey(pagePlaylist, neteaseRef(3))]; ok {
		t.Fatal("evicted page left an access timestamp")
	}
}

// The select remains keyboard-operable after the visible opening animation
// and an outgoing pane cannot act on a second option.
func TestCloudy136SelectMotion(t *testing.T) {
	a := newTestApp()
	a.motion, a.settings = motionFull, defaultSettings()
	picked := "第一个"
	tt := ui.NewTester(func(c *ui.Context) {
		a.mk.frame++
		a.paneSelect(c.Key("choice"), "下载源", &picked, []string{"第一个", "第二个"})
	}, 480, 360)
	tt.Frame()
	if err := tt.Click("下载源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if picked != "第二个" {
		t.Fatalf("keyboard selection = %q", picked)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("第一个"); ok {
		t.Fatal("closed dropdown still has an option")
	}
}

// Choosing a mirror in Settings survives a restart, including in a portable
// build where clicking the source never starts a check.
func TestCloudy136UpdateSourcePersists(t *testing.T) {
	original, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, original) })
	a := newTestApp()
	a.settings, a.settingsTab = loadSettings(), settingsAbout
	tt := ui.NewTester(a.settingsBody, 640, 960)
	tt.Frame()
	if err := tt.Click("更新下载源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("镜像源 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.UpdateSource != updateMirrors[1] || loadSettings().UpdateSource != updateMirrors[1] {
		t.Fatalf("source now %q, on disk %q", a.settings.UpdateSource, loadSettings().UpdateSource)
	}
	if a.update.checking || a.update.open {
		t.Fatal("choosing a source started an update")
	}
}
