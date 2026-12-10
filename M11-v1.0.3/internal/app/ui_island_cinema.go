package app

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"netease-music-mygo/internal/netease"
)

const (
	cinemaPadX         = 18
	cinemaPadTop       = 10
	cinemaPadBottom    = 11
	cinemaTopH         = 30
	cinemaLyricInset   = 158
	cinemaStaveH       = 21 // keep the seven buttons fixed; give five DIPs back to the lyric stage
	cinemaStaveY       = islandControlY - 2 - cinemaStaveH
	cinemaControlPitch = 76
	islandControlY     = islandOpenH - cinemaPadBottom - islandControl
	cinemaCoverSize    = 800
	cinemaRasterW      = 768
	cinemaRasterH      = 319
)

const (
	cinemaCommentButton = -1
	cinemaVolumeButton  = 4
	cinemaLyricButton   = 5
)

// Card-relative geometry, shared by the controls and the lyrics return flight.
// Indices are measured from the original play/previous/next positions.
func islandTransportButton(i int) ui.Rect {
	return ui.Rect{X: (islandOpenW-islandControl)/2 + float32(i-2)*cinemaControlPitch,
		Y: islandControlY, W: islandControl, H: islandControl}
}

// Keep the familiar 词 mark, but center its drawn outline rather than a
// font's line box. The hover circle and flight geometry stay on the button.
var cinemaLyricsMark = strokeIcon(`<path d="m4 3.5 3.2 2.8 M2.5 9.5h4v11l3.2-2.6 M10 3.8h11.3v14.9q0 2-2 2H17 M10.5 8h7.8"/><rect x="11" y="11.4" width="6.1" height="5.4" rx=".5"/>`)

type islandCinemaKey struct {
	trackID     int64
	cover       *ui.Bitmap
	dark, clear bool
}

type islandCinemaCache struct {
	want, ready islandCinemaKey
	bitmap      *ui.Bitmap
	busy        bool
}

func (n *notch) islandPanorama(tr *netease.Track, dark, prepare bool) *ui.Bitmap {
	s := &n.island.cinema
	key := islandCinemaKey{dark: dark, clear: n.islandClearMode()}
	if tr != nil {
		key.trackID = tr.ID
		url := netease.Sized(tr.Album.PicURL, cinemaCoverSize)
		var art *artwork
		if prepare {
			art = n.a.art.get(url, false)
		} else {
			art = n.a.art.peek(url)
		}
		if art != nil {
			key.cover = art.bmp
			s.want = key
			if s.ready == key {
				return s.bitmap
			}
			if prepare && key.cover != nil && len(art.source) > 0 && !s.busy {
				source := art.source
				s.busy = true
				go func() {
					var frame *ui.Bitmap
					if img, err := decodeImage(source); err == nil {
						frame = ui.NewBitmap(composeIslandPanoramaMode(img, dark, key.clear))
					}
					n.a.post(func() {
						s.busy = false
						if s.want == key {
							s.ready, s.bitmap = key, frame
						}
					})
				}()
			}
			return nil
		}
	}
	s.want = key
	return nil
}

// Crop to fill without stretching. Bias wide covers left and tall covers
// slightly up so a non-square source still has a natural left-side focus.
func cinemaCoverCrop(b image.Rectangle, width, height int, yFocus float64) image.Rectangle {
	if b.Empty() {
		return b
	}
	w, h := b.Dx(), b.Dy()
	if w*height > h*width {
		crop := max(1, h*width/height)
		b.Min.X += int(math.Round(float64(w-crop) * .24))
		b.Max.X = b.Min.X + crop
	} else {
		crop := max(1, w*height/width)
		b.Min.Y += int(math.Round(float64(h-crop) * yFocus))
		b.Max.Y = b.Min.Y + crop
	}
	return b
}

func composeIslandPanorama(img image.Image, dark bool) *image.RGBA {
	return composeIslandPanoramaMode(img, dark, false)
}

func composeIslandPanoramaMode(img image.Image, dark, clear bool) *image.RGBA {
	// Give the height-fit art a small full-bleed crop, biased toward the top
	// to keep headroom. The feather stays put rather than entering the lyrics.
	sharp := image.NewRGBA(image.Rect(0, 0, cinemaRasterW, cinemaRasterH))
	const bleed = 26 // ~8% over the height-fit square
	photo := image.Rect(0, 0, cinemaRasterH+bleed, cinemaRasterH+bleed).Sub(image.Pt(bleed/4, bleed/5))
	cover := photo.Intersect(sharp.Bounds())
	const fadeEnd = .40
	// Underlay makes transparent album artwork read as glass, not black holes.
	base, bottom := color.RGBA{10, 12, 16, 255}, color.RGBA{8, 10, 14, 255}
	if !dark {
		base, bottom = color.RGBA{248, 249, 253, 255}, color.RGBA{248, 250, 253, 255}
	}
	underlay := image.NewUniform(base)
	xdraw.Draw(sharp, cover, underlay, image.Point{}, xdraw.Src)
	xdraw.BiLinear.Scale(sharp, photo, img, cinemaCoverCrop(img.Bounds(), photo.Dx(), photo.Dy(), .18), xdraw.Over, nil)
	if clear {
		// Pre-multiply the feather once. The transparent right side is
		// still live glass rather than a second opaque fill.
		for x := range cover.Dx() {
			u := float32(x) / (cinemaRasterW - 1)
			alpha := 1 - islandDockSmooth((u-.20)/(fadeEnd-.20))
			for y := range cinemaRasterH {
				i := y*sharp.Stride + x*4
				for c := range 4 {
					sharp.Pix[i+c] = uint8(float32(sharp.Pix[i+c]) * alpha)
				}
			}
		}
		return sharp
	}
	// Keep the wide sampling only for the low-resolution bloom, under the
	// old frost and scrim. No second full-size photo or per-frame filter.
	frost := image.NewRGBA(image.Rect(0, 0, cinemaRasterW/4, cinemaRasterH/4))
	xdraw.Draw(frost, frost.Bounds(), underlay, image.Point{}, xdraw.Src)
	wide := cinemaCoverCrop(img.Bounds(), cinemaRasterW, cinemaRasterH, .46)
	xdraw.BiLinear.Scale(frost, frost.Bounds(), img, wide, xdraw.Over, nil)
	scratch := image.NewRGBA(frost.Bounds())
	for range 3 {
		cinemaBlurPass(scratch, frost, 8, true)
		cinemaBlurPass(frost, scratch, 8, false)
	}
	soft := image.NewRGBA(sharp.Bounds())
	xdraw.BiLinear.Scale(soft, soft.Bounds(), frost, frost.Bounds(), xdraw.Src, nil)
	var mask, tone [cinemaRasterW]float32
	for x := range cinemaRasterW {
		u := float32(x) / (cinemaRasterW - 1)
		mask[x] = islandDockSmooth((u - .24) / (fadeEnd - .24))
		if dark {
			tone[x] = lerp(.76, .84, clamp01((u-.56)/.44))
		} else {
			tone[x] = lerp(.90, .94, clamp01((u-.54)/.46))
		}
	}
	shade, foot := [3]uint8{base.R, base.G, base.B}, [3]uint8{bottom.R, bottom.G, bottom.B}
	for y := range cinemaRasterH {
		v := float32(y) / (cinemaRasterH - 1)
		scrim := lerp(.14, .08, clamp01(v/.48)) + .66*islandDockSmooth((v-.48)/.52)
		if !dark {
			scrim = lerp(.06, .12, clamp01(v/.48)) + .76*islandDockSmooth((v-.48)/.52)
		}
		for x := range cinemaRasterW {
			i := y*sharp.Stride + x*4
			r, g, b := float32(soft.Pix[i]), float32(soft.Pix[i+1]), float32(soft.Pix[i+2])
			luma := .2126*r + .7152*g + .0722*b
			haze := [3]float32{r, g, b}
			for c := range 3 {
				saturated := min(255, max(0, luma+1.45*(haze[c]-luma)))
				glass := lerp(saturated, float32(shade[c]), tone[x])
				sharp.Pix[i+c] = uint8(lerp(lerp(float32(sharp.Pix[i+c]), glass, mask[x]), float32(foot[c]), scrim) + .5)
			}
			sharp.Pix[i+3] = 255
		}
	}
	return sharp
}

func cinemaBlurPass(dst, src *image.RGBA, radius int, horizontal bool) {
	count, lines, step, pitch := src.Rect.Dy(), src.Rect.Dx(), src.Stride, 4
	if horizontal {
		count, lines, step, pitch = lines, count, pitch, step
	}
	span := 2*radius + 1
	for line := range lines {
		start := line * pitch
		at := func(i int) []byte { return src.Pix[start+min(count-1, max(0, i))*step:] }
		var sums [3]int
		for k := -radius; k <= radius; k++ {
			p := at(k)
			for c := range sums {
				sums[c] += int(p[c])
			}
		}
		for i := range count {
			p := dst.Pix[start+i*step:]
			in, out := at(i+radius+1), at(i-radius)
			for c := range sums {
				p[c] = uint8((sums[c] + radius) / span)
				sums[c] += int(in[c]) - int(out[c])
			}
			p[3] = 255
		}
	}
}

func paintIslandPanorama(p *ui.Painter, r ui.Rect, pano *ui.Bitmap, dark, liveGlass bool, bend, photoAlpha float32) {
	if !liveGlass && (pano == nil || photoAlpha < 1) {
		base := ui.Hex("#101217")
		if !dark {
			base = ui.Hex("#f4f6fb")
		}
		p.Fill(r, base, 0)
	}
	if pano != nil && photoAlpha > 0 {
		p.ImageRegion(pano, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(photoAlpha)})
	}
	if liveGlass {
		return // the glass beneath this artwork already paints the optical rim
	}
	inset := .65 / p.Scale()
	rim := islandGlassPath(p, ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, islandOpenR-inset)
	top, bottom := white.Alpha(.52), white.Alpha(.16+.14*bend)
	if !dark {
		top, bottom = white.Alpha(.9), ui.RGBA(20, 24, 36, .2)
	}
	p.StrokePathGradient(&rim, barGlassRimWide*(.65+.25*bend), ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{At: 0, Color: top}, {At: .3, Color: white.Alpha(.05)}, {At: .68, Color: white.Alpha(.03)}, {At: 1, Color: bottom},
	}})
}

func (n *notch) islandFull(c *ui.Context, tr *netease.Track, cover, panorama *ui.Bitmap) {
	a, ink := n.a, n.islandInk()
	pl := a.pl
	enabled := n.open && n.sheet == islandNoSheet
	title, artist := "Rhine", "未在播放"
	if tr != nil {
		title, artist = tr.Name, tr.ArtistNames()
	}
	if pl.Loading() {
		artist = "正在缓冲…"
	}
	clear, bend := n.islandOptics()
	liveGlass, clearMode := n.islandGlassTransmits(clear), n.islandClearMode()
	background := ui.Box(c.Key("cinema-bg")).Absolute().Left(0).Top(0).Size(islandOpenW, islandOpenH).PassThrough()
	// A late cover never pops onto an already-open card. This envelope is
	// finite; at rest the backdrop is one GPU image and one rim, with no blur.
	photoAlpha := background.AnimateTo("photo", b2f(panorama != nil), ui.Animation{Duration: 165 * time.Millisecond, Ease: ui.EaseOut})
	if liveGlass && !clearMode {
		photoAlpha *= 1 - .24*clear
	}
	background.Draw(func(p *ui.Painter, r ui.Rect) {
		paintIslandPanorama(p, r, panorama, ink.dark, liveGlass, bend, photoAlpha)
	})
	if clearMode {
		// Local contrast only where controls and lyrics need it. The rest of
		// the right-hand side remains clear, including around the glass rim.
		shade := ui.Hex("#f6f7fb").Alpha(.68)
		if ink.dark {
			shade = ui.Hex("#101217").Alpha(.64)
		}
		ui.Box(c.Key("cinema-clear-tools")).Absolute().Right(cinemaPadX-3).Top(cinemaToolsY).Size(cinemaToolsW+6, cinemaToolsH).Radius(14).Background(shade).PassThrough()
		ui.Box(c.Key("cinema-clear-words")).Absolute().Left(cinemaPadX+cinemaLyricInset-5).Top(cinemaStageY).Size(cinemaStageW+10, cinemaStageH).Radius(14).Background(shade).PassThrough()
		ui.Box(c.Key("cinema-clear-transport")).Absolute().Left(cinemaPadX-5).Top(cinemaStaveY).Size(islandOpenW-2*cinemaPadX+10, islandOpenH-cinemaStaveY-7).Radius(16).Background(shade).PassThrough()
	}
	ui.Row(c.Key("cinema-top")).Absolute().Left(cinemaPadX).Top(cinemaPadTop).Size(islandOpenW-2*cinemaPadX, cinemaTopH).
		AlignItems(ui.Center).Children(func() {
		id := ui.ButtonBase(c.Key("island-cover")).Height(30).MaxWidth(390).Radius(15).FocusRing(false).Label("打开正在播放").
			AlignItems(ui.Center).Gap(9).Padding(3, 12, 3, 3).Disabled(!enabled || tr == nil)
		shell := ui.RGBA(12, 14, 20, .48)
		if id.Hovered() {
			shell = shell.Alpha(.64)
		}
		id.Background(shell).InsetShadow(0, 1, 0, 0, white.Alpha(.16)).Children(func() {
			ui.Box(c).Size(24, 24).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, ui.Hex("#2a2b32"), 12)
				if cover != nil {
					p.Clip(r, 12, func() { p.Image(cover, r, ui.Cover) })
				}
			})
			ui.Text(c, title).MaxWidth(206).MinWidth(0).Shrink(1).SingleLine().FontSize(12.5).FontWeight(600).TextColor(white)
			if artist != "" {
				ui.Text(c, artist).MaxWidth(125).MinWidth(0).Shrink(1).SingleLine().FontSize(11.5).TextColor(white.Alpha(.74))
			}
		})
		if id.Clicked() {
			a.nowPlaying = true
			a.showMain()
			a.redraw()
		}
	})
	n.cinemaActions(c.Key("cinema-actions"), tr, ink, enabled)
	ui.Row(c.Key("cinema-stave")).Absolute().Top(cinemaStaveY).Left(cinemaPadX).Size(islandOpenW-2*cinemaPadX, cinemaStaveH).
		Gap(9).AlignItems(ui.Center).Children(func() {
		n.islandTime(c, ink, false)
		n.islandProgress(c.Key("island-scrub"), ink, enabled).Grow(1)
		n.islandTime(c, ink, true)
	})
	button := func(i int, key, label string, enabled bool) ui.Element {
		r := islandTransportButton(i)
		el := ui.ButtonBase(c.Key(key)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(r.W / 2).Center().FocusRing(false).Label(label).Disabled(!enabled)
		if i != 2 && el.Hovered() {
			el.Background(ink.text.Alpha(.15))
		}
		return el
	}
	hot := button(cinemaCommentButton, "cinema-hot", "热评", enabled && tr != nil)
	if hot.Clicked() {
		a.settings.setHotCommentsMode(!a.settings.HotComments)
		a.changed()
	}
	commentInk := ink.text.Alpha(.86)
	if a.settings.HotComments {
		commentInk = islandAccent
	}
	hot.Children(func() { ui.Icon(c, iconComment).Size(18, 18).TextColor(commentInk) })
	// Match the visible silhouettes, not the nominal 24-unit SVG boxes.
	// A filled heart reads heavier, while the skip marks are wider than tall.
	icon, col, label, heartSize := iconHeart, ink.text, "喜欢", float32(18)
	if tr != nil && a.isLiked(tr) {
		icon, col, label, heartSize = iconHeartFill, islandAccent, "取消喜欢", 19
	}
	like := button(0, "island-like", label, enabled && tr != nil && !heartless(tr))
	like.Children(func() { ui.Icon(c, icon).Size(heartSize, heartSize).TextColor(col) })
	if like.Clicked() && tr != nil {
		a.toggleLike(tr)
	}
	prev := button(1, "island-prev", "上一首", enabled && !strings.HasPrefix(pl.Radio(), "fm:"))
	prev.Children(func() { ui.Icon(c, iconPrev).Size(18.5, 18.5).Scale(1, 1.16) })
	if prev.Clicked() {
		pl.Prev()
	}
	playLabel := "播放"
	if pl.Playing() {
		playLabel = "暂停"
	}
	play := button(2, "island-play", playLabel, enabled)
	hover := play.Hovered()
	play.Draw(func(p *ui.Painter, r ui.Rect) { n.paintIslandPlay(p, r, pl.Playing(), hover) })
	if play.Clicked() {
		pl.TogglePlay()
	}
	next := button(3, "island-next", "下一首", enabled)
	next.Children(func() { ui.Icon(c, iconNext).Size(18.5, 18.5).Scale(1, 1.16) })
	if next.Clicked() {
		pl.Next()
	}
	volume := button(cinemaVolumeButton, "cinema-volume", "音量", enabled).Cursor(ui.CursorPointer)
	volume.Children(func() {
		glyph := volumeIcon(a.volume)
		mark := ui.Icon(c, glyph).Size(17.5, 17.5).Scale(1, 1.12)
		if glyph == iconVolumeLow {
			// Without the outer wave, the ink sits left of the viewbox center.
			mark.Translate(1.6, 0)
		}
	})
	lyric := button(cinemaLyricButton, "island-lyrics", "桌面歌词", enabled)
	lyric.Children(func() {
		ui.Icon(c, cinemaLyricsMark).Size(20, 20).TextColor(ink.text.Alpha(1 - .42*b2f(!a.settings.DeskLyrics)))
	})
	if lyric.Clicked() {
		n.toggleIslandDeskLyrics(lyric.Bounds())
	}
	n.cinemaStage(c.Key("cinema-stage"), tr, title, artist, ink, enabled)
	if enabled {
		n.cinemaVolume(c.Key("cinema-volume-panel"), volume, ink)
	}
}
