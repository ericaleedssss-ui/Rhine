package app

import (
	"image"
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A scrolled detail header keeps both sides of the background visible,
// whether the page takes its colors from its own cover or the playing cover.
func TestDetailNavigationKeepsCoverGradient(t *testing.T) {
	for _, playing := range []bool{false, true} {
		name := "playlist-cover"
		a := playlistDetailFixture()
		a.settings.Motion = "off"
		art := image.NewNRGBA(image.Rect(0, 0, 48, 48))
		for y := 0; y < 48; y++ {
			for x := 0; x < 48; x++ {
				art.SetNRGBA(x, y, color.NRGBA{R: uint8(235 - x*4), G: 122, B: uint8(49 + x*4), A: 255})
			}
		}
		bmp := ui.NewBitmap(art)
		cover := &artwork{bmp: bmp, backdrop: bmp, tint: ui.RGB(105, 125, 220), light: .66}
		const url = "detail-navigation-fixture"
		a.art.add(url, cover)
		a.art.add(url+"#backdrop", cover)
		pl := a.playlists[a.route.id]
		if playing {
			name = "album-playing-cover"
			a.route.page = pageAlbum
			a.albums[a.route.id] = &albumData{album: &netease.AlbumProfile{
				Album: netease.Album{ID: a.route.id, Name: "封面渐变"},
				Songs: pl.Tracks,
			}}
			a.pl.Cue([]netease.Track{{ID: 700, Name: "正在播放", Album: netease.Album{PicURL: url}}})
		} else {
			pl.CoverURL = url
		}
		t.Run(name, func(t *testing.T) {
			tt := ui.NewTester(a.view, 1280, 720)
			tt.Frame()
			tt.Wheel(680, 520, 0, 1250)
			tt.Advance(time.Second)
			tt.Frame()
			if !a.underTop {
				t.Fatal("detail page did not scroll under the header")
			}
			img := tt.Image()
			left, right := img.RGBAAt(425, 16), img.RGBAAt(795, 16)
			warmth := func(c color.RGBA) int { return int(c.R) - int(c.B) }
			if warmth(left)-warmth(right) < 8 {
				t.Fatalf("the navigation wash covered the horizontal gradient: %v / %v", left, right)
			}
			if os.Getenv("NM_FRAMES") != "" {
				saveHomeAcceptance(t, name+"-frost", img)
				tt.SetDark(true)
				tt.Frame()
				saveHomeAcceptance(t, name+"-frost-dark", tt.Image())
			}
		})
	}
}

// Library pages share the song backdrop through the bottom of the window and
// fall back to their own artwork when the current song has no cover.
func TestLibraryPagesShareCoverBackdrop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "off"
	a.settings.HomeGlass, a.settings.LiquidGlass = false, false
	addCover := func(url string, left, right color.NRGBA) *artwork {
		img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
		for y := 0; y < 48; y++ {
			for x := 0; x < 48; x++ {
				if x < 24 {
					img.SetNRGBA(x, y, left)
				} else {
					img.SetNRGBA(x, y, right)
				}
			}
		}
		bmp := ui.NewBitmap(blurImage(img))
		art := &artwork{bmp: bmp, backdrop: bmp, tint: dominantColor(img), light: meanLight(img)}
		a.art.add(url, art)
		a.art.add(url+"#backdrop", art)
		return art
	}
	const songURL = "shared-song-cover"
	shared := addCover(songURL, color.NRGBA{R: 88, G: 154, B: 205, A: 255}, color.NRGBA{R: 246, G: 206, B: 64, A: 255})
	avatar := addCover("profile-avatar", color.NRGBA{R: 188, G: 120, B: 150, A: 255}, color.NRGBA{R: 235, G: 170, B: 142, A: 255})
	const profileID = 44
	a.users[profileID] = &userData{user: &netease.User{UserID: profileID, Nickname: "Rhine", AvatarURL: "profile-avatar"}}
	a.playlistSquare.pages[0] = &playlistSquarePage{playlistBrowseData: playlistBrowseData{lists: []netease.Playlist{
		{ID: 1, Name: "歌单示例", CoverURL: "profile-avatar"},
	}}}
	a.podcastTab.hotPage.loaded = true
	a.podcastTab.picks = []netease.Podcast{{ID: 2, Name: "播客示例", PicURL: "profile-avatar"}}
	a.pl.Cue([]netease.Track{{ID: 100, Name: "示例曲目", Album: netease.Album{PicURL: songURL}}})
	a.route = route{page: pagePlaylists}
	tt := ui.NewTester(a.view, 1280, 720)
	for _, tc := range []struct {
		at   route
		name string
	}{
		{route{page: pagePlaylists}, "playlists"},
		{route{page: pagePodcasts}, "podcasts"},
		{route{page: pageCloud}, "cloud"},
		{route{page: pageUser, id: profileID}, "profile"},
	} {
		a.route = tc.at
		tt.Frame()
		if a.pageWash.shown != shared {
			t.Fatalf("%s did not take its background from the current song", tc.name)
		}
		img := tt.Image()
		left, right := img.RGBAAt(300, 590), img.RGBAAt(980, 590)
		if int(right.R)-int(left.R) < 20 || int(left.B)-int(right.B) < 20 {
			t.Fatalf("%s loses the cover colors before the bottom: %v / %v", tc.name, left, right)
		}
		if os.Getenv("NM_FRAMES") != "" {
			saveHomeAcceptance(t, tc.name+"-playing-cover", img)
		}
	}
	a.pl.Cue([]netease.Track{{ID: 101}})
	tt.Frame()
	if a.pageWash.shown != avatar || a.pageWash.before != nil {
		t.Fatal("the profile kept the old song instead of switching to its avatar")
	}
	if os.Getenv("NM_FRAMES") != "" {
		saveHomeAcceptance(t, "profile-avatar-cover", tt.Image())
		tt.SetDark(true)
		tt.Frame()
		saveHomeAcceptance(t, "profile-avatar-cover-dark", tt.Image())
	}
	a.pl.Cue([]netease.Track{{ID: 100, Album: netease.Album{PicURL: songURL}}})
	a.route = route{page: pageHome}
	tt.Frame()
	if a.pageWash.shown != nil {
		t.Fatal("the library backdrop remained on the home page")
	}
}
