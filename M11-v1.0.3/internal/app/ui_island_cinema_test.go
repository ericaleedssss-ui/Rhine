package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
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

// The toolbar icon copies the URL in one click without opening a share popup.
func TestIslandCinemaCopyLink(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	art, photo := loadCinemaQA(t)
	seedCinemaQA(a, art)
	longTitle := strings.Repeat("很长的歌名", 18)
	a.pl.Cue([]netease.Track{{ID: 17, Name: longTitle, Artists: []netease.Artist{{Name: "歌手"}}, Album: netease.Album{PicURL: cinemaQACoverURL}, Duration: 174000}})
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	a.notch = n
	presetCinemaQABitmap(n, art, photo, true)
	var copied []string
	var clipErr error
	old := copyText
	copyText = func(text string) error { copied = append(copied, text); return clipErr }
	t.Cleanup(func() { copyText = old })
	for _, zoom := range []float64{1, 1.4} {
		a.settings.NotchScale = zoom
		if zoom == 1.4 {
			a.settings.NotchLightGlass = true
			presetCinemaQABitmap(n, art, photo, false)
		}
		tt := ui.NewTester(n.view, islandWindowW, islandWindowH)
		tt.Frame()
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatalf("at %.0f%%: %v", zoom*100, err)
			}
		}
		row, ok := tt.Find("复制链接")
		id, idOK := tt.Find("打开正在播放")
		lock, lockOK := tt.Find("锁定展开")
		z := float32(zoom)
		left := (islandWindowW - islandOpenW*z) / 2
		// 456,13 was the chain's card-relative origin before comments moved.
		if !ok || !idOK || !lockOK || id.X+id.W > row.X || row.X+row.W > lock.X ||
			math.Abs(float64(row.X-left-456*z)) > .1 || math.Abs(float64(row.Y-13*z)) > .1 {
			t.Fatalf("chain moved or overlaps a header control at scale %v: %v %v %v", zoom, id, row, lock)
		}
		accentPixels := func() int {
			image := tt.Image()
			var count int
			for y := int(row.Y); y < int(row.Y+row.H); y++ {
				for x := int(row.X); x < int(row.X+row.W); x++ {
					p := image.RGBAAt(x, y)
					if p.R >= 225 && p.G >= 75 && p.G <= 130 && p.B < 100 {
						count++
					}
				}
			}
			return count
		}
		base := accentPixels()
		saveIslandFrame(t, tt, fmt.Sprintf("cinema-link-neutral-%d", int(100*zoom)))
		before := len(copied)
		click("复制链接")
		if len(copied) != before+1 || copied[before] != a.pl.Current().URL() || a.nowPlaying || a.menu.open || n.sheet != islandNoSheet {
			t.Fatalf("one click must directly copy the track URL without opening another view: %v", copied)
		}
		tt.Frame()
		if _, ok := tt.Find("分享菜单"); ok {
			t.Fatal("copying must not open a share menu")
		}
		tt.Advance(180 * time.Millisecond)
		if got := accentPixels(); got <= base+5 {
			t.Fatalf("successful copy did not tint the chain orange: %d → %d", base, got)
		}
		saveIslandFrame(t, tt, fmt.Sprintf("cinema-link-orange-%d", int(100*zoom)))
		tt.Advance(cinemaCopyFeedback + 180*time.Millisecond)
		if got := accentPixels(); got != base || tt.FramePending() {
			t.Fatalf("copy feedback did not return to idle: base=%d got=%d busy=%v", base, got, tt.FramePending())
		}
		clipErr = errors.New("clipboard is busy")
		click("复制链接")
		tt.Advance(180 * time.Millisecond)
		if got := accentPixels(); got != base {
			t.Fatalf("failed copy showed success color: %d → %d", base, got)
		}
		clipErr = nil
	}
}

// The borderless comment action swaps in the current song's card, cycles
// usable hot comments, and returns to lyrics without changing the HWND.
func TestIslandCinemaHotCommentAction(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.pl.Cue([]netease.Track{{ID: 18, Name: "一首歌"}})
	a.comments = commentState{track: 18, loaded: true, hot: []netease.Comment{
		{ID: 1, Content: "\n "}, {ID: 2, Content: strings.Repeat("长", quietRunes+1)},
		{ID: 3, Content: "第一条热评"}, {ID: 4, Content: "第二条热评"},
	}}
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	a.notch = n
	tt := ui.NewTester(n.view, islandWindowW, islandWindowH)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(360 * time.Millisecond)
		tt.Frame()
	}
	click("热评")
	if !tt.HasText("第一条热评") {
		t.Fatal("hot comments did not skip unusable items")
	}
	click("下一条热评")
	if !tt.HasText("第二条热评") {
		t.Fatal("clicking the card did not select the next comment")
	}
	click("下一条热评")
	if !tt.HasText("第一条热评") {
		t.Fatal("hot comments did not wrap to the first item")
	}
	saveIslandFrame(t, tt, "cinema-hot-comment")
	click("热评")
	if n.island.tools.comments || tt.HasText("第一条热评") || !n.open || n.sheet != islandNoSheet {
		t.Fatal("closing hot comments did not return to the expanded lyrics")
	}
}

// The two outer controls fit around the existing transport, and the speaker
// controls playback volume in place without switching to the device sheet.
func TestIslandCinemaVolumeTransport(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual = true, true
	art, photo := loadCinemaQA(t)
	seedCinemaQA(a, art)
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	a.notch = n
	for _, zoom := range []float64{1, 1.4} {
		a.settings.NotchScale, a.settings.NotchLightGlass = zoom, zoom > 1
		presetCinemaQABitmap(n, art, photo, zoom == 1)
		a.volume = .50
		a.applyUserVolume()
		tt := ui.NewTester(n.view, islandWindowW, islandWindowH)
		tt.Frame()
		z := float32(zoom)
		left, bottom := (islandWindowW-islandOpenW*z)/2, islandOpenH*z
		last := left
		for _, label := range []string{"热评", "喜欢", "上一首", "播放", "下一首", "音量", "桌面歌词"} {
			r, ok := tt.Find(label)
			if !ok || r.X < last || r.X+r.W > islandWindowW-left || r.Y+r.H > bottom ||
				math.Abs(float64(r.Y-islandControlY*z)) > .1 {
				t.Fatalf("%.0f%%: %q overlaps or left the transport row: %v", 100*zoom, label, r)
			}
			if label == "播放" && math.Abs(float64(r.X+r.W/2-islandWindowW/2)) > .1 {
				t.Fatalf("play is not centered: %v", r)
			}
			last = r.X + r.W
		}
		saveIslandFrame(t, tt, fmt.Sprintf("cinema-transport-%d", int(100*zoom)))
		speaker, _ := tt.Find("音量")
		tt.Scroll(speaker.X+speaker.W/2, speaker.Y+speaker.H/2, 0, -100*z)
		if math.Abs(a.volume-.51) > .001 || a.settings.Volume != a.volume {
			t.Fatalf("scroll did not increase playback volume: %f, %f", a.volume, a.settings.Volume)
		}
		if err := tt.Click("音量"); err != nil {
			t.Fatal(err)
		}
		bar, ok := tt.Find("调节音量")
		if !ok || n.sheet != islandNoSheet || bar.X < left || bar.X+bar.W > islandWindowW-left || bar.Y+bar.H > cinemaStaveY*z {
			t.Fatalf("volume must open as a slider inside the card, above seek: %v, sheet %v", bar, n.sheet)
		}
		y := bar.Y + bar.H/2
		tt.Press(bar.X+.25*bar.W, y)
		tt.Move(bar.X+.80*bar.W, y)
		tt.Release(bar.X+.80*bar.W, y)
		if a.volume < .78 || a.volume > .85 || a.settings.Volume != a.volume {
			t.Fatalf("drag did not set the shared playback volume: %f, %f", a.volume, a.settings.Volume)
		}
		saveIslandFrame(t, tt, fmt.Sprintf("cinema-volume-%d", int(100*zoom)))
		tt.Key(0, ui.KeyEscape)
		if _, shown := tt.Find("调节音量"); shown || n.island.volumeOpen || !n.open || tt.FramePending() {
			t.Fatal("closing the volume slider should leave the paused player expanded and idle")
		}
		if os.Getenv("RHINE_ISLAND_FRAMES") != "" {
			a.liked = map[int64]bool{a.pl.Current().ID: true}
			a.volume = 0
			tt.Move(0, islandWindowH-1)
			saveIslandFrame(t, tt, fmt.Sprintf("cinema-transport-liked-muted-%d", int(100*zoom)))
			a.liked = nil
		}
	}
}

// The lock and settings act on the same persisted pin instead of MiniLocked.
func TestIslandCinemaPinOpen(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchVirtual, a.settings.MiniLocked = true, true, true
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	a.notch = n
	tt := ui.NewTester(n.view, islandWindowW, islandWindowH)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	checkSaved := func(on bool) {
		t.Helper()
		data, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(data, &saved); err != nil || saved.NotchPinOpen != on || !saved.MiniLocked || !a.settings.MiniLocked {
			t.Fatalf("did not persist pin=%v independently of mini lock: %v, %v", on, saved.NotchPinOpen, err)
		}
	}
	tt.Frame()
	click("锁定展开")
	checkSaved(true)
	outside := mygo.Point{X: -1000, Y: -1000}
	n.updateIslandPointer(outside, n.lastInside.Add(time.Second))
	if !n.open || !a.settings.NotchPinOpen {
		t.Fatal("the top lock did not hold the island open when leaving the card")
	}
	n.beginIslandAdjust()
	tt.Frame()
	tt.Advance(islandMorph)
	click("切换固定展开")
	checkSaved(false)
	click("完成")
	tt.Advance(islandMorph)
	click("锁定展开")
	click("解锁展开")
	checkSaved(false)
	n.updateIslandPointer(outside, n.lastInside.Add(time.Second))
	if n.open {
		t.Fatal("unlocking did not restore automatic collapse")
	}
}
