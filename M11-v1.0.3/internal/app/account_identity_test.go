package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// The identity backdrop used to cover the portrait because absolute layers paint after flow content.
func TestAccountPortraitCoverage(t *testing.T) {
	for _, width := range []int{960, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := homeFixture(t)
			a.settings = defaultSettings()
			a.profile = &music.Account{ID: "1", Name: "Rhine", ImageURL: "https://example.com/account-avatar"}
			a.users[accountRef("1")] = &userData{user: &music.User{}}
			a.accountOpen, a.accountPanel.pinned = true, true
			portrait := image.NewRGBA(image.Rect(0, 0, 64, 64))
			draw.Draw(portrait, portrait.Bounds(), image.NewUniform(color.RGBA{240, 60, 20, 255}), image.Point{}, draw.Src)
			u := max(.9, playerIslandScale(float32(width)))
			a.art.add(sizedImage(a.profile.ImageURL, int(70*u*3)), &artwork{bmp: ui.NewBitmap(portrait)})
			a.art.add(sizedImage(a.profile.ImageURL, 96), &artwork{bmp: ui.NewBitmap(portrait)})
			bg := image.NewRGBA(image.Rect(0, 0, 48, 48))
			draw.Draw(bg, bg.Bounds(), image.NewUniform(color.RGBA{80, 140, 90, 255}), image.Point{}, draw.Src)
			a.art.add(sizedImage(a.profile.ImageURL, 48)+"#backdrop", &artwork{backdrop: ui.NewBitmap(bg)})
			a.art.add(music.SizedImage(a.profile.ImageURL, 192), &artwork{bmp: ui.NewBitmap(bg)})
			tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.shellHeader(c, 64, ui.Transparent) }, width, 780)
			tt.Frame()
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			r, ok := tt.Find("账号头像")
			if !ok || r.W < 60 || r.H < 60 {
				t.Fatalf("portrait bounds: %+v, found: %v", r, ok)
			}
			img := tt.Image()
			red, green, _, _ := img.At(int(r.X+r.W/2), int(r.Y+r.H/2)).RGBA()
			if red < 200*257 || green > 90*257 {
				t.Fatalf("portrait covered: red=%d green=%d", red/257, green/257)
			}
			if os.Getenv("NM_FRAMES") != "" {
				saveHomeAcceptance(t, fmt.Sprintf("account-%d", width), img)
			}
		})
	}
}
