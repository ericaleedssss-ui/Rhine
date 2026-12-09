package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

const cinemaQACoverURL = "https://rhine.local/cinema.jpg"

// Seed the real art cache without network. Native QA can supply the prototype's
// actual photograph; the deterministic split-tone cover also works offline.
func loadCinemaQA(t *testing.T) (*artwork, image.Image) {
	t.Helper()
	var data []byte
	if path := os.Getenv("RHINE_ISLAND_QA_COVER"); path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		img := image.NewRGBA(image.Rect(0, 0, 480, 480))
		for y := range 480 {
			for x := range 480 {
				img.SetRGBA(x, y, color.RGBA{R: uint8(120 + x/4), G: uint8(50 + y/4), B: uint8(60 + (x+y)/8), A: 255})
			}
		}
		var enc bytes.Buffer
		if err := png.Encode(&enc, img); err != nil {
			t.Fatal(err)
		}
		data = enc.Bytes()
	}
	art, err := decodeFetchedArt(data, cinemaQACoverURL, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodeImage(art.source)
	if err != nil {
		t.Fatal(err)
	}
	return art, img
}

func seedCinemaQA(a *app, art *artwork) {
	a.art.art[netease.Sized(cinemaQACoverURL, cinemaCoverSize)] = art
	a.art.art[netease.Sized(cinemaQACoverURL, 200)] = art
	a.pl.Cue([]netease.Track{{ID: 9, Name: "阁楼上的广广", Artists: []netease.Artist{{Name: "张醒婵"}}, Album: netease.Album{PicURL: cinemaQACoverURL}, Duration: 174000}})
	a.pl.SetLyrics([]lyrics.Line{
		{At: 12 * time.Second, Text: "落日慢慢经过这座城"},
		{At: 22 * time.Second, Text: "黄昏停在屋檐与云层相交的地方", Translation: "Dusk pauses where the eaves meet the clouds", Words: []lyrics.Word{
			{Text: "黄昏停在", Start: 22 * time.Second, End: 24 * time.Second},
			{Text: "屋檐与云层", Start: 24 * time.Second, End: 27 * time.Second},
			{Text: "相交的地方", Start: 27 * time.Second, End: 31 * time.Second},
		}},
		{At: 31 * time.Second, Text: "晚风把故事轻声唱给你听"},
	})
	a.pl.Seek(25 * time.Second)
}

func presetCinemaQABitmap(n *notch, art *artwork, img image.Image, dark bool) {
	n.island.cinema.ready = islandCinemaKey{trackID: n.a.pl.Current().ID, cover: art.bmp, dark: dark}
	n.island.cinema.bitmap = ui.NewBitmap(composeIslandPanorama(img, dark))
}

// High-frequency cover detail survives on the left but is suppressed by both
// frost variants; the texture stays opaque and carries a contrasting scrim.
func TestIslandCinemaBackdrop(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, cinemaRasterW, cinemaRasterH))
	for y := range cinemaRasterH {
		for x := range cinemaRasterW {
			v := uint8(24 + 200*(x/6%2))
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	for _, dark := range []bool{true, false} {
		composed := composeIslandPanorama(img, dark)
		a, b := composed.RGBAAt(60, 110), composed.RGBAAt(66, 110)
		c, d := composed.RGBAAt(660, 110), composed.RGBAAt(666, 110)
		foot := composed.RGBAAt(66, 310)
		if absInt(int(a.R)-int(b.R)) < 160 || absInt(int(c.R)-int(d.R)) > 4 || c.A != 255 || foot.A != 255 {
			t.Fatalf("dark=%v: expected crisp photo fading into opaque frost, got %v %v / %v %v, foot %v", dark, a, b, c, d, foot)
		}
		if dark && (c.R > 54 || foot.R > 85) || !dark && (c.R < 230 || foot.R < 228) {
			t.Fatalf("dark=%v: insufficient contrast for controls: right %v, foot %v", dark, c, foot)
		}
	}
}
