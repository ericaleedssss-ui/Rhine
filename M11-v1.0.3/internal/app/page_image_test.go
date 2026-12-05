package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// redPicture is a picture w×h, red, to tell it from the window's colors.
func redPicture(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 230, 30, 40, 255
	}
	path := filepath.Join(t.TempDir(), "red.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
	return path
}

// withPageImage has a show the picture at path as its background, loaded
// as loadPageImage would, which posts it to the window there is none of.
func withPageImage(t *testing.T, a *app, path string, blur bool) {
	t.Helper()
	img, err := readPageImage(path, blur)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.PageImage, a.settings.PageImageBlur = path, blur
	b := img.Bounds()
	a.pageImg = pageImageState{path: path, blur: blur, bmp: ui.NewBitmap(img), w: b.Dx(), h: b.Dy()}
}

// The listener's picture shows behind the pages (#222): the page is the
// picture's color under the window's, where it was the window's alone; not
// while saving power.
func TestPageImageShowsBehindPages(t *testing.T) {
	pageAt := func(a *app) color.Color {
		tt := ui.NewTester(a.view, 1200, 780)
		tt.Frame()
		tt.Frame()
		return tt.Image().At(900, 400)
	}
	a := newTestApp()
	a.settings = defaultSettings()
	r0, g0, _, _ := pageAt(a).RGBA()

	a = newTestApp()
	a.settings = defaultSettings()
	withPageImage(t, a, redPicture(t, 64, 48), false)
	if !a.pageImageOn() {
		t.Fatal("the picture is not on")
	}
	r1, g1, _, _ := pageAt(a).RGBA()
	if int(r1>>8)-int(g1>>8) < 60 || int(r0>>8)-int(g0>>8) > 20 {
		t.Errorf("the page is r %d g %d with the picture, r %d g %d without", r1>>8, g1>>8, r0>>8, g0>>8)
	}

	a.settings.PowerSaver = true
	if a.pageImageOn() {
		t.Error("the picture shows while saving power")
	}
}

// A blurred picture keeps its shape, small; a sharp one is no larger than
// pageImageLong across.
func TestPageImageSizes(t *testing.T) {
	wide := image.NewRGBA(image.Rect(0, 0, 4000, 2000))
	if b := blurPageImage(wide).Bounds(); b.Dx() != 160 || b.Dy() != 80 {
		t.Errorf("blurred: %v", b)
	}
	if b := fitImage(wide, pageImageLong).Bounds(); b.Dx() != pageImageLong || b.Dy() != pageImageLong/2 {
		t.Errorf("sharp: %v", b)
	}
	small := image.NewRGBA(image.Rect(0, 0, 300, 200))
	if fitImage(small, pageImageLong) != image.Image(small) {
		t.Error("a small picture was scaled")
	}
}
