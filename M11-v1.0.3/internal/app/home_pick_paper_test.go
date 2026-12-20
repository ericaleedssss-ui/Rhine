// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

// Both ticket cutouts reveal the page while the recommendation cover changes.
func TestHomeDiscoveryTicket(t *testing.T) {
	a := homeFixture(t)
	a.motion = motionFull
	a.settings.HomeGlass, a.settings.PowerSaver = true, false
	colors := []struct {
		name  string
		cover color.RGBA
	}{
		{"warm", color.RGBA{R: 201, G: 86, B: 46, A: 255}},
		{"cool", color.RGBA{R: 63, G: 116, B: 196, A: 255}},
	}
	s := &a.homeSections
	for i := range discoveryPickLimit {
		fixture := colors[i%len(colors)]
		cover := "https://fixture.invalid/ticket/" + fixture.name
		if i < len(colors) {
			img := image.NewRGBA(image.Rect(0, 0, 32, 32))
			draw.Draw(img, img.Bounds(), image.NewUniform(fixture.cover), image.Point{}, draw.Src)
			a.art.add(music.SizedImage(cover, 256), &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)})
		}
		s.recommendations.items = append(s.recommendations.items, homeRecommendation{
			ID: fmt.Sprintf("%d", i+1), Key: fmt.Sprintf("ticket:%d", i), Title: "Wilhelm Kempff: The Art of Piano",
			Creator: "Wilhelm Kempff 等 4 位", Description: "专辑上线", Cover: cover,
		})
	}
	back := ui.Hex("#a1abad")
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Box(c).Fill().Padding(12).Background(back).Children(func() {
			a.rhineRecommendationPick(c, 530, 1)
		})
	}, 554, 220)
	tt.Frame()

	checkNotches := func() {
		t.Helper()
		stub, ok := tt.Find("切换推荐")
		if !ok {
			t.Fatal("recommendation index not found")
		}
		img := tt.Image()
		seam := int(stub.X)
		for _, y := range []int{int(stub.Y) + 3, int(stub.Y+stub.H) - 4} {
			through, page := img.RGBAAt(seam, y), img.RGBAAt(2, y)
			if through != page || through == img.RGBAAt(seam-12, y) || through == img.RGBAAt(seam+12, y) {
				t.Fatalf("ticket at y=%d: notch %v, page %v, sides %v and %v", y,
					through, page, img.RGBAAt(seam-12, y), img.RGBAAt(seam+12, y))
			}
		}
	}
	save := func(name string) {
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			writeMagazineFrame(t, filepath.Join(dir, "ticket-"+name+".png"), tt)
		}
	}

	for i, fixture := range colors {
		if i > 0 {
			tt.Advance(s.recommendationNextAt.Sub(tt.Now()) + 130*time.Millisecond)
			checkNotches()
			tt.Advance(time.Second)
		}
		if s.recommendationPick != i {
			t.Fatalf("selected %d, want %d", s.recommendationPick, i)
		}
		save(fixture.name)
		checkNotches()
	}
}
