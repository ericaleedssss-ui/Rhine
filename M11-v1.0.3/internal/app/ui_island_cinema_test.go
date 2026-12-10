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
	"github.com/egoist/mygo/audio"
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
	img := image.NewRGBA(image.Rect(0, 0, cinemaRasterH, cinemaRasterH))
	for y := range cinemaRasterH {
		for x := range cinemaRasterH {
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

// A square cover used to be enlarged to the width of the card, cropping out
// subjects near the top. A modest bleed must still show the upper and lower bands.
func TestIslandCinemaBackdropRetainsVerticalFraming(t *testing.T) {
	img := image.NewRGBA(image.Rect(15, 27, 315, 327))
	for y := 0; y < 300; y++ {
		for x := 0; x < 300; x++ {
			col := color.RGBA{R: 50, G: 50, B: 50, A: 255}
			if y < 50 {
				col.R = 230
			} else if y >= 250 {
				col.B = 230
			}
			img.SetRGBA(15+x, 27+y, col)
		}
	}
	for _, clear := range []bool{false, true} {
		composed := composeIslandPanoramaMode(img, true, clear)
		top := composed.RGBAAt(90, 32)
		bottom := composed.RGBAAt(90, 284)
		if top.R <= top.B+100 || bottom.B <= bottom.R+50 {
			t.Fatalf("clear=%v: artwork lost its vertical framing: top %v, bottom %v", clear, top, bottom)
		}
		if clear {
			if near, far := composed.RGBAAt(230, 32), composed.RGBAAt(320, 32); top.A != 255 || near.A == 0 || near.A == 255 || far != (color.RGBA{}) {
				t.Fatalf("clear art must feather into live glass before the square edge: %v, %v, %v", top, near, far)
			}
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

// The Island follows the same song-time rotation as Now Playing, restores
// lyrics during vocals in interval mode and can open the shared drawer.
func TestIslandCinemaHotCommentsStayInSync(t *testing.T) {
	a, _, _ := quietApp(5 * time.Second)
	a.settings.Notch, a.settings.NotchVirtual = true, true
	a.motion = motionOff
	n := &notch{a: a, edge: true, open: true, winW: islandWindowW, winH: islandWindowH}
	a.notch = n
	a.nowPlaying, a.npPane = true, paneLyrics
	a.comments.hot = append([]netease.Comment{{ID: 3, Content: " \n "}}, a.comments.hot...)
	island, main := ui.NewTester(n.view, islandWindowW, islandWindowH), ui.NewTester(a.view, 1000, 640)
	views := []struct {
		name string
		tt   *ui.Tester
	}{{"island", island}, {"now playing", main}}
	for _, view := range views {
		view.tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	}
	first, second := a.comments.hot[1].Content, a.comments.hot[2].Content
	check := func(pos time.Duration, want string) {
		t.Helper()
		a.pl.Hold(pos)
		for _, view := range views {
			tt := view.tt
			tt.Frame()
			tt.Advance(time.Second)
			_, card := tt.Find("查看评论")
			if card != (want != "") || tt.HasText(first) != (want == first) || tt.HasText(second) != (want == second) {
				t.Fatalf("%s at %v: want card %q, got %q", view.name, pos, want, tt.Texts())
			}
		}
	}
	check(5*time.Second, first)
	check(12*time.Second, second)
	check(22*time.Second, "")
	a.settings.HotAll = true
	check(22*time.Second, first)
	a.settings.HotAll = false
	check(22*time.Second, "")
	if err := island.Click("热评"); err != nil {
		t.Fatal(err)
	}
	if a.settings.HotComments || !n.open || n.sheet != islandNoSheet {
		t.Fatal("the shortcut did not turn off the shared mode in place")
	}
	check(5*time.Second, "")
	if err := island.Click("热评"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.HotComments || !a.settings.HotAll {
		t.Fatal("the shortcut did not apply the same defaults as the main switch")
	}
	check(22*time.Second, first)
	if err := island.Click("查看评论"); err != nil {
		t.Fatal(err)
	}
	if !a.nowPlaying || !a.npComments || a.npPane != paneLyrics {
		t.Fatal("comment card did not open the Now Playing drawer")
	}
	a.npComments = false
	// A track without a usable hot comment must not hide its lyrics or
	// show a cached comment from the previous track.
	a.pl.Cue([]netease.Track{{ID: 18, Name: "下一首", Duration: 60000}})
	a.pl.SetLyrics([]lyrics.Line{{At: 20 * time.Second, End: 30 * time.Second, Text: "下一首的歌词"}})
	a.comments = commentState{track: 18, loaded: true, hot: []netease.Comment{{ID: 9, Content: strings.Repeat("长", quietRunes+1)}}}
	check(22*time.Second, "")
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

// Both lyric modes fit between the identity row and the unchanged transport.
func TestIslandCinemaLyricSlots(t *testing.T) {
	if cinemaStageY != 40 || cinemaStageH != 114 || cinemaPadX+cinemaLyricInset != 176 || cinemaStageW != 350 {
		t.Fatalf("stage is %d,%d %dx%d", cinemaPadX+cinemaLyricInset, cinemaStageY, cinemaStageW, cinemaStageH)
	}
	both, original := cinemaSlots(true), cinemaSlots(false)
	check := func(mode string, slots []cinemaLyricSlot, tops, gaps []float32) {
		t.Helper()
		for i, s := range slots {
			if s.top != tops[i] || s.height <= 0 || s.top+s.height > cinemaStageH {
				t.Fatalf("%s slot %d is out of layout: %+v", mode, i, s)
			}
			if i > 0 && s.top-(slots[i-1].top+slots[i-1].height) < gaps[i-1] {
				t.Fatalf("%s slot %d crowds its predecessor: %+v", mode, i, slots)
			}
		}
	}
	check("bilingual", []cinemaLyricSlot{both.prev, both.sung, both.translation, both.next}, []float32{5, 32, 60, 90}, []float32{11, 5, 10})
	check("original-only", []cinemaLyricSlot{original.prev, original.sung, original.next}, []float32{14, 46, 85}, []float32{15, 15})
}

// The pan reads at the head, glides monotonically and comes to a soft tail rest.
func TestIslandCinemaComfortPan(t *testing.T) {
	last := float32(0)
	for i := 0; i <= 1000; i++ {
		p := float64(i) / 1000
		x := comfortPan(p)
		if x < last || x > 1 || p <= .16 && x != 0 || p >= .84 && x != 1 {
			t.Fatalf("invalid pan at %.3f: %f (previous %f)", p, x, last)
		}
		last = x
	}
	if mid := comfortPan(.50); abs32(mid-.5) > .001 || comfortPan(.161) > .001 || comfortPan(.839) < .999 {
		t.Fatalf("glide must center between flat joins; midpoint %f", mid)
	}
	if d := cinemaLineDuration(12*time.Second, 0, 0); d != 5*time.Second {
		t.Fatalf("unknown last-line duration = %v", d)
	}
	if d := cinemaLineDuration(12*time.Second, 0, 15*time.Second); d != 3*time.Second {
		t.Fatalf("last line did not use track end: %v", d)
	}
}

// There is no dim strip on the end that is completely in view.
func TestIslandCinemaDynamicFeather(t *testing.T) {
	for _, v := range []struct{ scroll, left, right float32 }{{0, 0, 28}, {10, 14, 28}, {50, 28, 14}, {60, 28, 0}} {
		l, r := cinemaFeather(60, v.scroll)
		if l != v.left || r != v.right {
			t.Fatalf("scroll %f: widths (%f,%f), want (%f,%f)", v.scroll, l, r, v.left, v.right)
		}
	}
	// Compile both GPU paths even when native frames are not enabled.
	cinemaGlyphShader()
	cinemaEntryShader()
}

// Long LRC lines used to stay glued to the left until the next timestamp.
// Both formats now move with the audio clock; the translation follows the
// same eased fraction instead of following the highlighted word edges.
func TestIslandCinemaLyricPanBothFormats(t *testing.T) {
	const lineDur = 6 * time.Second
	for _, timed := range []bool{false, true} {
		t.Run(fmt.Sprintf("word-timed_%t", timed), func(t *testing.T) {
			a := newTestApp()
			a.pl.Cue([]netease.Track{{ID: 8, Duration: 30_000}})
			first, second := strings.Repeat("天际线", 10), strings.Repeat("夜风", 14)
			line := lyrics.Line{Text: first + second, Translation: strings.Repeat("Distant lights under the evening sky ", 6), Timed: timed}
			if timed {
				line.Words = []lyrics.Word{{Text: first, Start: 0, End: time.Second}, {Text: second, Start: 4 * time.Second, End: lineDur}}
			}
			a.pl.SetLyrics([]lyrics.Line{line, {At: lineDur, Text: "Last line"}})
			out := audio.NewPlayer(&silence{})
			defer out.Close()
			// Run the real view, stepping both clocks without an output device.
			a.pl.Attach(out)
			n := &notch{a: a}
			tt := ui.NewTester(func(c *ui.Context) { n.islandCinemaLyricView(c, "", "", n.islandInk(), true) }, cinemaStageW, cinemaStageH)
			state := &n.island.cinemaLyrics
			ow := state.current.original.w - cinemaTextW
			tw, _ := state.current.translation.Size()
			tw -= cinemaTextW
			if min(ow, tw) < 40 {
				t.Fatalf("fixture does not overflow: original %f translation %f", ow, tw)
			}
			last := float32(0)
			for i := 1; i <= 355; i++ {
				pos := time.Duration(i) * time.Second / 60
				out.Seek(pos)
				tt.Advance(time.Second / 60)
				tt.Frame()
				x, sub := state.pan.currScrollX, state.pan.transScrollX
				if x+.1 < last || abs32(x/ow-sub/tw) > .004 {
					t.Fatalf("at %s: unstable or mismatched pan: original %f/%f translation %f/%f (previous %f)", pos, x, ow, sub, tw, last)
				}
				if i == 45 && x != 0 || i == 180 && (x < ow*.32 || x > ow*.52) || i == 355 && x != ow {
					t.Fatalf("at %s: pan %f out of expected phase (overflow %f)", pos, x, ow)
				}
				last = x
			}
			a.pl.TogglePlay()
			tt.Frame()
			if tt.FramePending() {
				t.Fatal("paused long lines must not request paint frames")
			}
		})
	}
}

// A short line wakes the painter only for the entrance, not while it sits
// still. Power Saver and Motion Off must skip even that animation.
func TestIslandCinemaLineEntranceRespectsMotion(t *testing.T) {
	for _, v := range []struct {
		name            string
		motion          int
		saver, animated bool
	}{{"full", motionFull, false, true}, {"off", motionOff, false, false}, {"power-saver", motionFull, true, false}} {
		t.Run(v.name, func(t *testing.T) {
			a := newTestApp()
			a.motion, a.settings.PowerSaver = v.motion, v.saver
			a.pl.Cue([]netease.Track{{ID: 8, Duration: 30_000}})
			a.pl.SetLyrics([]lyrics.Line{{Text: "First line"}, {At: time.Second, Text: "Second line", Translation: "第二句"}})
			out := audio.NewPlayer(&silence{})
			defer out.Close()
			a.pl.Attach(out)
			n := &notch{a: a}
			tt := ui.NewTester(func(c *ui.Context) { n.islandCinemaLyricView(c, "", "", n.islandInk(), true) }, cinemaStageW, cinemaStageH)
			if tt.FramePending() {
				t.Fatal("short steady line asked for animation frames")
			}
			out.Seek(time.Second + 30*time.Millisecond)
			tt.Advance(20 * time.Millisecond)
			tt.Frame()
			if n.island.cinemaLyrics.current.line.At != time.Second || tt.FramePending() != v.animated {
				t.Fatalf("line change should animate=%v", v.animated)
			}
			tt.Advance(cinemaEntryTime + cinemaSubDelay + time.Second/60)
			if tt.FramePending() {
				t.Fatal("settled entrance kept drawing")
			}
		})
	}
}
