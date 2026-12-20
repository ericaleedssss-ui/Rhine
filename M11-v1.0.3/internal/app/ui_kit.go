package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        ui.Color // the content's background
	sidebar   ui.Color // under the sidebar where no material shows
	text      ui.Color
	muted     ui.Color
	faint     ui.Color
	hairline  ui.Color
	hover     ui.Color
	press     ui.Color
	accent    ui.Color
	onAccent  ui.Color
	cardShade ui.Color
	// pane is a pane with no glass, a drawer's or a menu's: the content's
	// grey, lifted in the dark and dipped in the light, in the color the
	// listener chose (themeAccent).
	pane ui.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        ui.Hex("#141416"),
			sidebar:   ui.Hex("#1c1c1f"),
			text:      ui.Hex("#f5f5f7"),
			muted:     ui.RGBA(235, 235, 245, 0.56),
			faint:     ui.RGBA(235, 235, 245, 0.3),
			hairline:  ui.RGBA(255, 255, 255, 0.07),
			hover:     ui.RGBA(255, 255, 255, 0.06),
			press:     ui.RGBA(255, 255, 255, 0.1),
			accent:    ui.Oklch(0.66, 0.2, 22),
			onAccent:  ui.Hex("#ffffff"),
			cardShade: ui.RGBA(0, 0, 0, 0.45),
			pane:      ui.Hex("#232327"),
		}
	}
	return palette{
		bg:        ui.Hex("#ffffff"),
		sidebar:   ui.Hex("#f4f4f6"),
		text:      ui.Hex("#1d1d1f"),
		muted:     ui.RGBA(60, 60, 67, 0.62),
		faint:     ui.RGBA(60, 60, 67, 0.32),
		hairline:  ui.RGBA(0, 0, 0, 0.07),
		hover:     ui.RGBA(0, 0, 0, 0.04),
		press:     ui.RGBA(0, 0, 0, 0.08),
		accent:    ui.Oklch(0.6, 0.21, 24),
		onAccent:  ui.Hex("#ffffff"),
		cardShade: ui.RGBA(0, 0, 0, 0.16),
		pane:      ui.Hex("#f6f6f8"),
	}
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(c *ui.Context, icon *ui.SVG, size float32, color ui.Color, label string, accent ...ui.Color) ui.Element {
	b := roundButton(c, size, color, label, accent...)
	b.Children(func() { ui.Icon(c, icon).Size(size, size) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(c *ui.Context, playing bool, size float32, color ui.Color, accent ...ui.Color) ui.Element {
	b := roundButton(c, size, color, "播放/暂停", accent...)
	b.Children(func() { playPause(c, b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(c *ui.Context, b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box(c).Size(size, size).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			ui.Icon(c, icon.svg).Absolute().Top(0).Left(0).Size(size, size).Scale(s, s).Opacity(min(icon.shown, 1))
		}
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(c *ui.Context, size float32, color ui.Color, label string, accent ...ui.Color) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(color)
	if len(accent) > 0 {
		if b.Hovered() {
			color = accent[0]
		}
		b.TextColor(b.AnimateColor("ink", color, ui.Animation{Duration: 100 * time.Millisecond}))
		return b
	}
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pillButton is a rounded button with an icon and a label.
func pillButton(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	return paintedPillButton(c, icon, label, pillPaint{
		fill: bg, hover: bg.Mix(ui.RGB(255, 255, 255), 0.12), text: fg,
		transition: ui.Animation{Duration: 120 * time.Millisecond},
	})
}

type pillPaint struct {
	fill, hover, text, rim, glyph ui.Color
	transition                    ui.Animation
}

var collectionPillTransition = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut}

// collectionAction keeps secondary header controls as icons, with a rim only
// on hover or focus. The fixed target does not move when that rim appears.
func (a *app) collectionAction(c *ui.Context, icon *ui.SVG, label string, active bool, total ...int) ui.Element {
	p := a.pal
	ink := p.text
	if active {
		ink = p.accent
	}
	tip := label
	if len(total) != 0 && total[0] > 0 {
		tip += " " + count(total[0])
	}
	b := ui.ButtonBase(c).Size(36, 36).Shrink(0).Center().Radius(999).
		Label(label).Tooltip(tip).TextColor(ink)
	fill, rim := ui.Transparent, ui.Transparent
	if b.Hovered() || b.Focused() {
		fill, rim = p.hover, p.hairline
	}
	pose := ui.Pose{}
	if b.Pressed() {
		fill, pose.Scale = p.press, .96
	}
	b.Background(b.AnimateColor("fill", fill, motionFade)).
		Border(.75, b.AnimateColor("rim", rim, motionFade)).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, icon).Size(16, 16) })
	return b
}

func paintedPillButton(c *ui.Context, icon *ui.SVG, label string, paint pillPaint) ui.Element {
	b := ui.ButtonBase(c).Height(36).PaddingX(18).Gap(8).Radius(999).AlignItems(ui.Center).TextColor(paint.text)
	fill := paint.fill
	if b.Hovered() {
		fill = paint.hover
	}
	b.Background(b.AnimateColor("bg", fill, paint.transition))
	if paint.rim != (ui.Color{}) {
		b.Border(1, b.AnimateColor("pill-rim", paint.rim, paint.transition))
	}
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			glyph := ui.Icon(c, icon).Size(14, 14)
			if paint.glyph != (ui.Color{}) {
				glyph.TextColor(glyph.AnimateColor("pill-glyph", paint.glyph, paint.transition))
			}
		}
		ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine()
	})
	return b
}

type trackCoverKey struct {
	account accountscope.Token
	track   music.TrackKey
	local   string
}

func (a *app) trackCoverIdentity(tr *music.Track) any {
	if tr.ID != "" {
		return trackCoverKey{account: a.accountScope.Current(), track: tr.Key()}
	}
	if tr.LocalPath != "" {
		return trackCoverKey{account: a.accountScope.Current(), local: tr.LocalPath}
	}
	return nil
}

// trackCoverKey keys the cover of tr apart from other songs', so that it
// keeps its last image while a new URL of it loads.
func (a *app) trackCoverKey(tr *music.Track) any {
	key := trackCoverKey{account: a.accountScope.Current(), track: tr.Key()}
	if tr.ID == "" {
		key.local = tr.LocalPath
	}
	return key
}

// coverBitmap fetches url at px and, when hold is true, keeps the element's
// last displayed artwork while a replacement URL loads. If fallbackPx > 0 and
// nothing is held yet, an already-cached copy at fallbackPx fills in while px
// loads.
func (a *app) coverBitmap(box ui.Element, hold bool, url string, px, fallbackPx int) *ui.Bitmap {
	art := a.art.get(sizedImage(url, px), false)
	bmp := bitmap(art)
	if !hold {
		if bmp == nil && fallbackPx > 0 {
			bmp = bitmap(a.art.peek(sizedImage(url, fallbackPx)))
		}
		return bmp
	}
	held := ui.Local(box, "artwork", func() *artwork { return nil })
	switch {
	case url == "":
		*held = nil
	case bmp != nil:
		*held = art
	case bitmap(*held) != nil:
		bmp = bitmap(*held)
	case fallbackPx > 0:
		if small := a.art.peek(sizedImage(url, fallbackPx)); bitmap(small) != nil {
			*held = small
			bmp = small.bmp
		}
	}
	return bmp
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(c *ui.Context, url string, px int, size, radius float32) ui.Element {
	return a.coverBox(c, nil, url, px, size, radius)
}

func (a *app) coverBox(c *ui.Context, key any, url string, px int, size, radius float32) ui.Element {
	return a.coverBoxToned(c, key, url, px, size, radius, ui.Transparent)
}

func (a *app) coverBoxToned(c *ui.Context, key any, url string, px int, size, radius float32, veil ui.Color) ui.Element {
	p := a.pal
	if key != nil {
		c = c.Key(key)
	}
	box := ui.Box(c).Size(size, size).Radius(radius).Center()
	bmp := a.coverBitmap(box, key != nil, url, px, 0)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(p.hover)
	}
	box.Children(func() {
		if in < 1 {
			ui.Icon(c, iconNote).Size(size*0.3, size*0.3).TextColor(p.faint).Opacity(1 - in)
		}
		artImage(c, bmp, radius, in)
		if veil.A != 0 && in > 0 {
			ui.Box(c.Key("cover-veil")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Radius(radius).Background(veil.Alpha(in)).PassThrough()
		}
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(c *ui.Context, bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
	if in < 1 {
		img.Opacity(in)
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// Rhine: R9 bars follow the decoded audio bands and decay to rest on pause.
// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color ui.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes. It reports whether
// the user chose another.
func (a *app) segmented(c *ui.Context, selected *int, labels ...string) bool {
	return a.segmentedControl(c, selected, labels, true, nil)
}

// segmentedControl can hide its selection while another mode plays, and
// handles a click on the already selected segment as well as a new one.
func (a *app) segmentedControl(c *ui.Context, selected *int, labels []string, active bool, pick func(int)) bool {
	return a.segmentedWithIcons(c, selected, labels, nil, active, pick, nil)
}

func (a *app) segmentedWithIcons(c *ui.Context, selected *int, labels []string, icons []*ui.SVG, active bool, pick func(int), origin *ui.Rect) bool {
	t := c.Theme()
	const height, inset, radius = 28, 2, 14
	width := float32(0)
	if len(icons) == 0 {
		for _, l := range labels {
			w, _ := c.MeasureText(0, ui.Span{Text: l, Size: 13})
			width = max(width, w+26)
		}
	} else {
		width = 38
	}
	track, capsule, divider := ui.RGBA(0, 0, 0, 0.06), ui.RGB(255, 255, 255), ui.RGBA(0, 0, 0, 0.13)
	if t.Dark {
		track, capsule, divider = ui.RGBA(255, 255, 255, 0.08), ui.RGBA(255, 255, 255, 0.24), ui.RGBA(255, 255, 255, 0.13)
	}
	before := *selected
	parts := ui.SegmentedBase(c, selected, len(labels))
	if pick != nil {
		parts.Track.OnChange(func() { pick(*selected) })
	}
	target := float32(*selected)
	at, lift := target, float32(0)
	if a.motion == motionOff {
		parts.Track.Jump("at", target)
		parts.Track.Jump("lift", 0)
	} else {
		at = parts.Track.AnimateTo("at", target, lensSlide)
		if active && a.liquidOK() {
			lift = lensLift(parts.Track, at, target, parts.Track.Pressed())
		}
	}
	n := len(labels)
	hasSelection := active && *selected >= 0 && *selected < n
	dark := t.Dark
	parts.Track.Height(height).Padding(inset).Radius(radius).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at; hasSelection && d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !hasSelection {
			return
		}
		if !dark {
			p.Shadow(pill, radius-inset, 0, 0.5, 1, 0, ui.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-inset, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.06))
		}
		if a.settings.GlassPanels {
			glass.Paint(p, pill, radius-inset, glass.Glass{Style: glass.Clear, Tint: capsule.Alpha(float32(capsule.A) / 255 * (1 - .65*lift))})
		} else {
			p.Fill(pill, capsule, radius-inset)
		}
	}).Children(func() {
		if hasSelection && lift > .01 {
			a.liquidLens(c, "segment-lens", ui.Rect{X: inset + at*width, Y: inset, W: width, H: height - 2*inset}, lift, .08, .16)
		}
		for i, l := range labels {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).Center().Radius(radius - inset)
			if pick != nil {
				seg.OnClick(func() { pick(i) })
			}
			if seg.Pressed() && i != *selected {
				seg.Background(divider)
			}
			if origin != nil && i == *selected {
				*origin = seg.Bounds()
			}
			if len(icons) != 0 {
				seg.Label(l).Tooltip(l)
				seg.Children(func() { ui.Icon(c, icons[i]).Size(15, 15).TextColor(t.Text) })
			} else {
				seg.Children(func() { ui.Text(c, l).FontSize(13).TextColor(t.Text).SingleLine() })
			}
		}
	})
	return *selected != before
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(c *ui.Context, pg *paged, next func()) {
	foot := ui.Row(c.Key("foot")).Height(56).Gap(12).Center()
	foot.Children(func() {
		switch {
		case pg.loading:
			ui.Text(c, "正在加载…").FontSize(12.5).TextColor(a.pal.muted)
		case pg.err != "":
			ui.Text(c, pg.err).FontSize(12.5).TextColor(a.pal.muted)
			if ui.Button(c.Key("retry"), "重试").Clicked() {
				next()
			}
		}
	})
	_, h := c.Size()
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}
