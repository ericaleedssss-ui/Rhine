package app

import (
	"image"
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// The same content under the navigation keeps its frost across the scroll-settle boundary.
func TestHomeNavigationKeepsFrostWhileScrolling(t *testing.T) {
	for _, tc := range []struct {
		name  string
		scale float32
		saver bool
	}{{"100", 1, false}, {"150", 1.5, false}, {"power-saver", 1, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.PowerSaver = tc.saver
			var active bool
			tt := ui.NewTester(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				a.underTop = a.pageScroll.Y > 0
				a.observeHomeScroll(c)
				active = a.homeScrollActive(c)
				offset := a.pageScroll.Y
				ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
					colors := []ui.Color{ui.Hex("#306A9F"), ui.Hex("#F5B57A"), ui.Hex("#954F70"), ui.Hex("#7FA598"), ui.Hex("#ECCAA3"), ui.Hex("#263747")}
					p.Fill(r, ui.Hex("#ABA9B5"), 0)
					for i, ink := range colors {
						x := r.X + 65 + float32(i)*146
						p.Fill(ui.Rect{X: x, Y: r.Y + 115 - offset, W: 130, H: 220}, ink, 6)
						for j := range 12 {
							p.Fill(ui.Rect{X: x + float32(j*11), Y: r.Y + 115 - offset, W: 5, H: 220}, ui.RGBA(0, 0, 0, .5), 0)
						}
					}
				})
				a.pageTop(c)
			}, 960, 190)
			tt.SetScale(tc.scale)
			a.pageScroll.Y = 64
			tt.Frame()
			tt.Advance(time.Second)
			// Offset changes during the active frame and then stays fixed while quietAt expires.
			a.pageScroll.Y = 74
			tt.Frame()
			if !active {
				t.Fatal("expected the active scroll frame")
			}
			moving := tt.Image()
			tt.Advance(homeScrollSettle + time.Millisecond)
			tt.Frame()
			if active || a.pageScroll.Y != 74 {
				t.Fatal("expected the settled frame at the same scroll offset")
			}
			settled := tt.Image()
			if os.Getenv("NM_FRAMES") != "" {
				saveHomeAcceptance(t, "header-"+tc.name+"-scrolling", moving)
				saveHomeAcceptance(t, "header-"+tc.name+"-settled", settled)
			}
			for y := int(48 * tc.scale); y < int(90*tc.scale); y++ {
				for x := int(230 * tc.scale); x < int(750*tc.scale); x++ {
					if moving.RGBAAt(x, y) != settled.RGBAAt(x, y) {
						t.Fatalf("header changed while stopping at the same offset at (%d,%d): %v then %v", x, y, moving.RGBAAt(x, y), settled.RGBAAt(x, y))
					}
				}
			}
		})
	}
}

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
		pl := a.playlists[a.route.ref]
		if playing {
			name = "album-playing-cover"
			a.route.page = pageAlbum
			a.albums[a.route.ref] = &albumData{album: &music.AlbumPage{
				Album:  music.Album{ID: a.route.ref.ID, Name: "封面渐变"},
				Tracks: pl.Tracks,
			}}
			a.pl.Cue([]music.Track{fixtureTrack(700, music.Track{Name: "正在播放", Album: music.Album{ImageURL: url}})})
		} else {
			pl.ImageURL = url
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
	profileRef := neteaseRef(44)
	a.users[profileRef] = &userData{user: &music.User{ID: "44", Name: "Rhine", ImageURL: "profile-avatar"}}
	a.playlistSquare.pages[0] = &playlistSquarePage{playlistBrowseData: playlistBrowseData{lists: []music.Playlist{
		{ID: "1", Name: "歌单示例", ImageURL: "profile-avatar"},
	}}}
	a.podcastTab.hotPage.loaded = true
	a.podcastTab.picks = []music.Show{{ID: "2", Name: "播客示例", ImageURL: "profile-avatar"}}
	a.pl.Cue([]music.Track{fixtureTrack(100, music.Track{Name: "示例曲目", Album: music.Album{ImageURL: songURL}})})
	a.route = route{page: pagePlaylists}
	tt := ui.NewTester(a.view, 1280, 720)
	for _, tc := range []struct {
		at   route
		name string
	}{
		{route{page: pagePlaylists}, "playlists"},
		{route{page: pagePodcasts}, "podcasts"},
		{route{page: pageCloud}, "cloud"},
		{route{page: pageUser, ref: profileRef}, "profile"},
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
	a.pl.Cue([]music.Track{fixtureTrack(101, music.Track{})})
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
	a.pl.Cue([]music.Track{fixtureTrack(100, music.Track{Album: music.Album{ImageURL: songURL}})})
	a.route = route{page: pageHome}
	tt.Frame()
	if a.pageWash.shown != nil {
		t.Fatal("the library backdrop remained on the home page")
	}
}
