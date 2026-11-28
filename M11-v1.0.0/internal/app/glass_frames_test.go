package app

import (
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"os"
	"testing"
	"time"
)

// Save the shared navigation backdrop and both player materials with identical content.
func TestHomePlayerGlassFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	a := homeFixture(t)
	a.settings = defaultSettings()
	a.settings.BarSpin = false
	img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(40 + x*3), uint8(90 + y*2), 220, 255})
		}
	}
	url := "https://example.com/glass-cover"
	a.daily[0].Album.PicURL = url
	a.art.add(netease.Sized(url, 96)+"#backdrop", &artwork{bmp: ui.NewBitmap(img), backdrop: ui.NewBitmap(blurImage(img)), tint: ui.RGB(60, 120, 220)})
	a.pl.Restore(player.Session{Queue: a.daily[:1], Order: []int{0}})
	a.comments = commentState{track: a.daily[0].ID, loaded: true, total: 501}
	a.redCounts = map[int64]*redCountState{a.daily[0].ID: {known: true, value: netease.RedCount{Count: 1001, Description: "999+"}}}
	tt := ui.NewTester(a.view, 1280, 800)
	tt.SetDark(false)
	for _, light := range []bool{false, true} {
		a.settings.LightGlass = light
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		name := "home-dark-glass"
		if light {
			name = "home-light-glass"
		}
		saveHomeAcceptance(t, name, tt.Image())
		a.menu.closedAt = time.Time{}
		if err := tt.Click("歌曲详情"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		saveHomeAcceptance(t, name+"-menu", tt.Image())
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	}
}
