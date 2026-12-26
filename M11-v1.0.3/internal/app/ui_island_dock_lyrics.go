package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/music"
)

const (
	dockTbCover      = 34
	dockTbRadius     = 8
	dockTbGap        = 10
	dockTbPad        = 5
	dockTbMainSize   = 12.5
	dockTbSubSize    = 11
	dockTbButton     = 28
	dockTbButtonGap  = 2
	dockTbRoll       = 12
)

var dockTbGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}

type dockTbShown struct {
	main, sub string
	mainAt    float32
	subAt     float32
	hot       bool // showing a hot comment (热评模式 / 间奏热评)
}

type islandDockLyricsState struct {
	cur, prev     dockTbShown
	swap          time.Time
	mainOff       deskSlideState
	subOff        deskSlideState
	prevMainOff   float32
	prevSubOff    float32
	gpu           bool
	artTrack      string
	artPrev       string
	artAt         time.Time
}

func (n *notch) dockTaskbarInk() ui.Color {
	if n.islandInk().dark {
		return ui.RGB(255, 255, 255)
	}
	return ui.RGB(0, 0, 0)
}

func (n *notch) dockTaskbarLines(c *ui.Context) dockTbShown {
	a := n.a
	tr := a.pl.Current()
	if tr == nil {
		return dockTbShown{main: mygo.App.Name()}
	}
	lines, loaded := a.shownLyrics()
	// Hot comment mode (热评模式): full-time when HotAll is on, or automatically
	// during intro / interlude / outro / pure music via playbackHotComment.
	if cm := a.playbackHotComment(c, tr, lines, loaded); cm != nil {
		text := strings.Join(strings.Fields(cm.Text), " ")
		sub := "热评 · " + cm.Author
		if cm.Likes > 0 {
			sub += " · " + count(cm.Likes) + "赞"
		}
		var at float32
		if a.pl.Playing() {
			// Scroll long hot comments smoothly over the 10-second quietSlot.
			pos := a.lyricNow(c.Now(), a.pl)
			at = clamp01(float32(pos%quietSlot) / float32(quietSlot))
			c.After(60 * time.Millisecond)
		}
		return dockTbShown{main: text, sub: sub, mainAt: at, hot: true}
	}
	if len(lines) == 0 || lyrics.IsPlain(lines) {
		return dockTbShown{main: tr.Name, sub: tr.ArtistNames()}
	}
	pos := a.lyricNow(c.Now(), a.pl)
	cur := lyrics.Index(lines, pos)
	if cur < 0 {
		if a.pl.Playing() {
			c.After(lines[0].At - pos + 20*time.Millisecond)
		}
		return dockTbShown{main: tr.Name, sub: tr.ArtistNames()}
	}
	if a.pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	l := lines[cur]
	sh := dockTbShown{main: l.Text}
	if a.settings.LyricTrans && l.Translation != "" {
		sh.sub = l.Translation
	} else if cur+1 < len(lines) {
		sh.sub = lines[cur+1].Text
	}
	if len(l.Words) > 0 && a.pl.Playing() {
		if end := l.Words[len(l.Words)-1].End; end > l.At {
			sh.mainAt = clamp01(float32(pos-l.At) / float32(end-l.At))
		}
		c.AnimationFrame()
	} else if cur+1 < len(lines) && lines[cur+1].At > l.At && a.pl.Playing() {
		sh.mainAt = clamp01(float32(pos-l.At) / float32(lines[cur+1].At-l.At))
		c.After(60 * time.Millisecond)
	}
	return sh
}

func (n *notch) dockTaskbarMeasure(text string, size float32, weight int) (float32, float32) {
	if text == "" {
		return 0, 0
	}
	return ui.ShapeText(text, ui.Font{Family: n.a.deskFamily(), Size: size, Weight: weight}, 0).Size()
}

func (n *notch) dockTaskbarSlide(c *ui.Context, s *deskSlideState, text string, size float32, weight int, f, room float32) float32 {
	if text == "" || room <= 0 {
		return 0
	}
	w, _ := n.dockTaskbarMeasure(text, size, weight)
	run := w - room
	if run <= 1 {
		return 0
	}
	want := f*w - room/2
	off, moving := n.a.slideOn(s, c, text, want, run, room)
	if moving {
		c.AnimationFrame()
	}
	return off
}

func (n *notch) dockTaskbarText(c *ui.Context, key, text string, size float32, weight int, color ui.Color, room, off float32) {
	if text == "" {
		return
	}
	w, h := n.dockTaskbarMeasure(text, size, weight)
	if w <= room+1 || room <= 0 {
		ui.Text(c.Key(key), text).FontSize(size).FontWeight(weight).TextColor(color).SingleLine().Ellipsis("…")
		return
	}
	box := ui.Box(c.Key(key)).Width(room).Height(h).ClipX().PassThrough()
	box.Draw(func(p *ui.Painter, _ ui.Rect) { n.dock.lyrics.gpu = p.Accelerated() })
	run := w - room
	if n.dock.lyrics.gpu {
		box.Effect(deskScrollEffect(off, run, false, ui.Point{}))
	}
	box.Children(func() {
		ui.Box(c.Key("slide")).Absolute().Left(-off).Top(0).Width(w + 1).Height(h).PassThrough().Children(func() {
			ui.Text(c.Key("t"), text).FontSize(size).FontWeight(weight).TextColor(color).SingleLine()
		})
	})
}

func (n *notch) dockTaskbarWords(c *ui.Context, key, main, sub string, hot bool, ink ui.Color, room, mainOff, subOff float32) ui.Element {
	col := ui.Column(c.Key(key)).Gap(1).MinWidth(0).Justify(ui.Center).AlignItems(ui.Start).PassThrough()
	subColor := ink.Alpha(0.65)
	if hot {
		accent := n.a.pal.accent
		if n.islandInk().dark {
			subColor = accent.Mix(white, 0.35).Alpha(0.92)
		} else {
			subColor = accent.Mix(ui.RGB(0, 0, 0), 0.15).Alpha(0.92)
		}
	}
	col.Children(func() {
		n.dockTaskbarText(c, "main", main, dockTbMainSize, 600, ink.Alpha(0.95), room, mainOff)
		if sub != "" {
			n.dockTaskbarText(c, "sub", sub, dockTbSubSize, 400, subColor, room, subOff)
		}
	})
	return col
}

// dockTaskbarCover draws a static (non-rotating) Windows-style rounded-square
// album cover sized cleanly for the taskbar.
func (n *notch) dockTaskbarCover(c *ui.Context, size float32, cover *ui.Bitmap, ink ui.Color) {
	box := ui.Box(c.Key("dock-art")).Size(size, size).Radius(dockTbRadius).Clip().
		Background(ink.Alpha(0.10)).Border(0.75, ink.Alpha(0.12))
	box.Children(func() {
		if cover != nil {
			ui.Image(c, cover).Fill().Fit(ui.Cover)
			return
		}
		ui.Box(c).Fill().Center().Children(func() {
			ui.Icon(c, iconHeadset).Size(size*0.48, size*0.48).TextColor(ink.Alpha(0.55))
		})
	})
}

func (n *notch) dockTaskbarCapsule(c *ui.Context, tr *music.Track, cover *ui.Bitmap, w, h float32) {
	a := n.a
	ink := n.dockTaskbarInk()
	dl := &n.dock.lyrics
	coverSize := min(float32(dockTbCover), max(1, h-4))

	if w < 100 {
		btn := ui.ButtonBase(c.Key("island-docked")).Fill().Center().FocusRing(false).Label("展开任务栏迷你播放器").
			Disabled(n.open || n.sheet != islandNoSheet || n.dock.parent == 0 || a.mini.fold != nil)
		btn.Children(func() {
			n.dockTaskbarCover(c, coverSize, cover, ink)
		})
		if btn.Clicked() {
			n.openDock()
		}
		return
	}

	sh := n.dockTaskbarLines(c)
	body := ui.Row(c.Key("island-docked-tb")).Fill().Padding(0, dockTbPad).Gap(dockTbGap).AlignItems(ui.Center)
	body.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll && ev.DY != 0 {
			step := 0.05
			if ev.DY > 0 {
				step = -step
			}
			a.nudgeVolume(step)
			return true
		}
		return n.islandDragInput(ev)
	})

	over := body.Hovered()
	shown := body.AnimateTo("over", b2f(over), motionFast)

	// Measure room for lyrics/hot-comment text
	room := max(0, w-2*dockTbPad-coverSize-dockTbGap)
	mainOff := n.dockTaskbarSlide(c, &dl.mainOff, sh.main, dockTbMainSize, 600, sh.mainAt, room)
	subOff := n.dockTaskbarSlide(c, &dl.subOff, sh.sub, dockTbSubSize, 400, sh.subAt, room)

	// Smooth vertical glide when lyric line or hot comment changes
	if sh.main != dl.cur.main || sh.sub != dl.cur.sub {
		dl.prev = dl.cur
		dl.prevMainOff = dl.mainOff.off
		dl.prevSubOff = dl.subOff.off
		dl.cur = sh
		dl.swap = c.Now()
	}
	inK := float32(1)
	if !dl.swap.IsZero() && dl.prev.main != "" {
		elapsed := c.Now().Sub(dl.swap)
		const dur = 260 * time.Millisecond
		if elapsed < dur {
			inK = ui.EaseOut(float32(elapsed) / float32(dur))
			c.AnimationFrame()
		}
	}

	body.Children(func() {
		// Cover button: static rounded-square Windows-style icon, click to expand mini player
		coverBtn := ui.ButtonBase(c.Key("dock-cover")).Size(coverSize, coverSize).Shrink(0).FocusRing(false).
			Cursor(ui.CursorPointer).Label("展开任务栏迷你播放器").
			Disabled(n.open || n.sheet != islandNoSheet || n.dock.parent == 0 || a.mini.fold != nil)
		coverBtn.Children(func() {
			n.dockTaskbarCover(c, coverSize, cover, ink)
		})
		if coverBtn.Clicked() {
			n.openDock()
		}

		// Words + hover controls overlay
		stage := ui.Box(c.Key("dock-words-stage")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Clip()
		stage.Children(func() {
			// Lyrics / hot comment layer (fades out gently when hover controls appear)
			lyricsOpacity := 1 - shown*0.88
			if lyricsOpacity > 0.02 {
				wrap := ui.Box(c.Key("dock-words-wrap")).Fill().Opacity(lyricsOpacity).PassThrough()
				wrap.Children(func() {
					if inK < 1 && dl.prev.main != "" {
						old := n.dockTaskbarWords(c, "prev", dl.prev.main, dl.prev.sub, dl.prev.hot, ink, room, dl.prevMainOff, dl.prevSubOff)
						old.Absolute().Top(0).Bottom(0).Left(0).Right(0).
							Translate(0, -inK*dockTbRoll).Opacity(1 - inK)
					}
					curEl := n.dockTaskbarWords(c, "cur", sh.main, sh.sub, sh.hot, ink, room, mainOff, subOff)
					curEl.Absolute().Top(0).Bottom(0).Left(0).Right(0)
					if inK < 1 {
						curEl.Translate(0, (1-inK)*dockTbRoll).Opacity(inK)
					}
				})
			}

			// Hover playback controls (heart, prev, play/pause, next)
			if shown > 0.02 {
				ctrl := ui.Row(c.Key("dock-controls")).Absolute().Top(0).Bottom(0).Left(0).Right(0).
					AlignItems(ui.Center).Justify(ui.Start).Gap(dockTbButtonGap).Opacity(shown)
				ctrl.Children(func() {
					if tr != nil && !heartless(tr) {
						a.heartButton(c.Key("dock-like"), tr, 15, ink, ui.Hex("#ff3b43"), iconHeart, iconHeartFill).Size(dockTbButton, dockTbButton)
					}
					dockIconBtn := func(key string, icon *ui.SVG, label string, run func()) {
						b := ui.ButtonBase(c.Key(key)).Size(dockTbButton, dockTbButton).Radius(dockTbButton / 2).
							Center().FocusRing(false).Cursor(ui.CursorPointer).Label(label)
						bg := ui.Transparent
						if b.Hovered() {
							bg = ink.Alpha(0.12)
						}
						b.Background(b.AnimateColor("bg", bg, motionFast)).TextColor(ink.Alpha(0.92)).Children(func() {
							ui.Icon(c, icon).Size(15, 15)
						})
						if b.Clicked() {
							run()
						}
					}
					dockIconBtn("dock-prev", iconPrev, "上一首", func() { a.pl.Prev() })
					playIcon, playLabel := iconPlay, "播放"
					if a.pl.Playing() {
						playIcon, playLabel = iconPause, "暂停"
					}
					dockIconBtn("dock-play", playIcon, playLabel, func() { a.pl.TogglePlay() })
					dockIconBtn("dock-next", iconNext, "下一首", func() { a.pl.Next() })
					// Click empty space on the right to expand mini player
					expandArea := ui.ButtonBase(c.Key("dock-expand")).Grow(1).FillHeight().FocusRing(false).
						Cursor(ui.CursorPointer).Label("展开迷你播放器")
					if expandArea.Clicked() {
						n.openDock()
					}
				})
			}
		})
	})
}

var _ = strings.TrimSpace
