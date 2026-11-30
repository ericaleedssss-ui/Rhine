package app

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func newTestApp() *app {
	a := &app{
		playlists: map[int64]*netease.Playlist{}, loadingPl: map[int64]bool{}, plErr: map[int64]string{},
		artists: map[int64]*artistData{}, albums: map[int64]*albumData{}, users: map[int64]*userData{},
		podcasts: map[int64]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		timedLyrics: timedLyricsState{at: -1}, queueAt: -1, splashed: true,
	}
	a.art = newArtCache(func(func()) {})
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	tagDownload = func(download.Item) bool { return true }
	a.downloadsFixed = true
	// The songs played on this computer are none, not the developer's.
	a.recent.loaded = true
	a.homeMemo = homeMemoState{loaded: true, accounts: make(map[string]*memoAccount)}
	a.recognized.loaded = true
	recognizedPath = func() (string, error) { return "", os.ErrNotExist }
	// The system is not asked, as no app runs: starting at login is off,
	// and the outputs are none.
	off := false
	a.loginKnown = &off
	a.outputList.at = time.Now().Add(24 * time.Hour)
	return a
}

// chooseItem clicks through a menu after its previous trigger has exposed
// the rows to pointer input.
func chooseItem(tt *ui.Tester, path ...string) error {
	for _, label := range path {
		tt.Frame()
		if _, menu := tt.Find("菜单"); menu {
			tt.Advance(450 * time.Millisecond)
			tt.Frame()
		}
		if err := tt.Click(label); err != nil {
			return err
		}
	}
	tt.Frame()
	return nil
}

func (a *app) legacySidebarFixture(c *ui.Context) {
	a.pal = paletteFor(c.Theme())
	width, _ := c.Size()
	ui.Row(c).Fill().Children(func() {
		ui.Column(c).Width(a.sideWidth(width)).Children(func() {
			a.legacySidebar(c)
			a.sidebarResizer(c, width)
		})
		ui.Box(c).Grow(1).Children(func() { a.content(c) })
	})
	a.playlistNameDialog(c)
}

func stubAccountWrites(change func(*netease.AccountWrites)) func() {
	previous := bindAccountWrites
	bindAccountWrites = func() netease.AccountWrites {
		w := previous()
		change(&w)
		return w
	}
	return func() { bindAccountWrites = previous }
}
