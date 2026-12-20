package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// The album preview opens its complete text and can scroll to the final paragraph.
func TestAlbumIntroductionShowsFullText(t *testing.T) {
	a := playlistDetailFixture()
	a.settings.Motion = "off"
	a.route.page = pageAlbum
	const last = "简介的最后一段"
	al := &music.AlbumPage{
		Album:  music.Album{ID: a.route.ref.ID, Name: "试音室"},
		Tracks: a.playlists[a.route.ref].Tracks,
	}
	a.albums[a.route.ref] = &albumData{album: al}
	tt := ui.NewTester(a.view, 960, 640)
	tt.Frame()
	if _, ok := tt.Find("专辑简介"); ok {
		t.Fatal("an album without an introduction has a preview button")
	}
	al.Album.Description = strings.Repeat("第一段，回放录音时听到的声音。\n\n", 45) + last
	tt.Frame()
	if os.Getenv("NM_FRAMES") != "" {
		saveHomeAcceptance(t, "album-intro-preview", tt.Image())
	}
	if err := tt.Click("专辑简介"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v := &a.more.intro
	if !v.open || v.title != "专辑简介" || v.text != al.Album.Description || v.scroll.MaxY <= 0 {
		t.Fatal("the modal did not receive the complete scrollable introduction")
	}
	box, ok := tt.Find("专辑简介全文")
	if !ok {
		t.Fatal("could not find the modal's scrolling area")
	}
	tt.Wheel(box.X+box.W/2, box.Y+box.H/2, 0, 100000)
	tt.Advance(time.Second)
	tt.Frame()
	if v.scroll.Y < v.scroll.MaxY-1 {
		t.Fatalf("the end was unreachable: %.1f / %.1f", v.scroll.Y, v.scroll.MaxY)
	}
	if os.Getenv("NM_FRAMES") != "" {
		saveHomeAcceptance(t, "album-intro-full", tt.Image())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.open || a.route.page != pageAlbum {
		t.Fatal("Escape left the modal open or changed the page")
	}
}
