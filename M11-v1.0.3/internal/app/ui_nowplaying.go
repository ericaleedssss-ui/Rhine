package app

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

var white = ui.RGB(255, 255, 255)

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 640 * time.Millisecond

// npTextStart is when the playback controls and lyrics begin to appear.
const npTextStart = 0.45

// npPageBackground fades out what the transparent view still shows through
// before the page is unmounted, and fades it back after it is built again.
func npPageBackground(progress float32) float32 {
	return 1 - easeRange(progress, 0.52, 1)
}

// How Now Playing opens and closes. They end at rest rather than settling as
// a spring does, for what flies to land with nothing left of its speed, and
// closing starts gently, or it would cross the handover in a couple of frames.
var (
	npOpening = ui.Animation{Duration: 580 * time.Millisecond, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}
	npClosing = ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.12, 1)}
)

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && (a.more.scoreComments != nil || a.pl.Current() != nil)
	if !open {
		s := &a.more.listening
		if s.cancel != nil {
			s.cancel()
			s.cancel = nil
			s.generation++
		}
		s.counting, s.loading = false, false
		if s.active {
			s.active, s.closing = false, false
			a.npPane = s.returnPane
		}
	}
	now := c.Now()
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (Windows).
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	remaining := npSettle - now.Sub(a.npChangedAt)
	if remaining > 0 {
		// Other redraws can replace the timer before the view is released.
		c.After(remaining)
	}
	return open, remaining <= 0
}

// npProgress is shared by the playback view and the page beneath it, so
// their handover stays in sync even if the animation reverses midway.
func (a *app) npProgress(root ui.Element, open bool) float32 {
	to, move := float32(0), npClosing
	if open {
		to, move = 1, npOpening
	}
	if a.motion == motionOff || a.more.scoreComments == nil && a.pl.Current() == nil {
		return to
	}
	return clamp01(root.AnimateTo("now-playing", to, move))
}

// nowPlayingLayer holds Now Playing over the whole window, growing out of
// the player bar as it opens and folding back into it as it closes: the
// bar's shape opens up to the window, showing the view through it, the view
// staying put where it is at full size, so that nothing in it stretches. It
// moves its box, not a transform, as a clip moved by one is drawn on the CPU.
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	w, h := c.Size()
	// The player measures the analysis only while its pane shows.
	player.SetAnalyzing(open && a.npPane == paneAnalysis)
	if !open || a.npPane != paneAnalysis {
		// Shown again, its sleeve is there already, not coming in.
		a.an.sleeveTrack = music.TrackKey{}
	}
	k := a.npK
	dim := 0.4 * k
	if a.settings.GlobalGlass {
		dim *= npPageBackground(k)
	}
	if dim > 0.001 {
		ui.Box(c.Key("now-playing-dim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
			Background(ui.RGB(0, 0, 0)).Opacity(dim)
	}
	layer := ui.Box(c.Key("now-playing-layer")).Absolute()
	if !open && settled || a.more.scoreComments == nil && a.pl.Current() == nil {
		if !a.nowPlaying {
			a.more.scoreComments = nil
		}
		// Closed: nothing to paint or click.
		if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
			a.releaseViewMemory()
		}
		a.backdropCache = backdropCache{}
		layer.Top(0).Left(0).Right(0).Bottom(0).Invisible()
		a.queueAt, a.wallState.track, a.wallState.find = -1, music.TrackKey{}, wallFind{}
		a.npK = 0
		return
	}
	if !open {
		// On its way out, the window under it takes the clicks.
		layer.PassThrough()
	}
	from := a.barBox
	if from.W <= 0 {
		from = ui.Rect{Y: h - playerBarHeight, W: w, H: playerBarHeight}
	}
	r := lerpRect(from, ui.Rect{W: w, H: h}, k)
	layer.Left(r.X).Top(r.Y).Width(r.W).Height(r.H)
	radius := from.H / 2 * (1 - k)
	composite := k < 1 && c.Accelerated() && !(a.settings.GlobalGlass && !a.opaqueGlass && c.Vibrancy())
	if k < 1 {
		if !composite {
			layer.Radius(radius)
		}
		layer.Clip()
	}
	layer.Children(func() {
		full := ui.Box(c.Key("now-playing-full")).Absolute().Left(-r.X).Top(-r.Y).Size(w, h)
		if composite {
			full.Effect(nowPlayingReveal{rect: r, radius: radius})
		}
		full.Children(func() {
			if browse := a.more.scoreComments; browse != nil {
				a.scoreSongCommentsView(c, browse)
				return
			}
			a.nowPlayingView(c)
			// Over the view, not in it: they don't fade with it, for what they
			// take over from in the bar has left.
			a.flights(c, a.pl.Current(), k)
		})
	})
}

// Round the composed view once instead of clipping all its moving children.
type nowPlayingReveal struct {
	rect   ui.Rect
	radius float32
}

func (nowPlayingReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r nowPlayingReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	p.Clip(r.rect, r.radius, func() { p.ImageRegion(content, src, box, ui.ImageOptions{}) })
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView(c *ui.Context) {
	pl := a.pl
	tr := pl.Current()
	a.listeningSync(c, tr)
	if a.npPane == paneComments && a.more.scoreComments == nil {
		a.openNpComments()
		if tr.IsEpisode() {
			a.npPane = paneProgram
		}
	}
	w, h := c.Size()
	a.npDrawer = a.paneProgress(c, "np-comments-drawer", a.npCommentsOut() && commentable(tr) && a.more.scoreComments == nil)
	art := a.art.get(sizedImage(tr.Album.ImageURL, 600), true)
	shown := a.npArt
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	a.glowColor = tint.Mix(white, 0.75)
	a.npScrub.lamp = a.settings.NpLight

	root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.Hex("#0b0b0d")).TextColor(white)
	artOpacity := float32(1)
	if a.settings.GlobalGlass && !a.opaqueGlass && c.Vibrancy() {
		root.Background(ui.Transparent)
		artOpacity = 0.53
	}
	// The pointer is over the view whenever it is in the window.
	pointerIn := root.Hovered()
	a.npPointer = pointerIn
	calm := a.npCalmness(c, root, pointerIn)
	a.more.listening.entryCalm = calm
	// The tabs and the buttons over the view show with the pointer in it,
	// unless it has been still a while.
	// The overlay owns hover while its menu is open; keep its anchor visible.
	controls := (pointerIn || a.menu.open && a.menu.stageStyle || a.more.listening.active) && !a.more.npCalm.calm
	k := a.npK
	if k < 1 {
		// The view comes in through the bar's glass, and what is on it later,
		// once there is room for it.
		root.Opacity(easeRange(k, 0, 0.3))
	}
	root.Children(func() {
		// 换景 draws a set of its own over the whole view.
		if lines, _ := a.shownLyrics(); a.sceneOn(lines) {
			a.sceneStage(c, tr, art, shown, accent)
		} else {
			a.nowPlayingBackdrop(c, shown, tint, artOpacity)
		}

		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		body := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			if a.npPane == paneAnalysis {
				analysisW := w
				if w >= 1100 {
					analysisW -= a.npDrawer * (npDrawerWidth(w) + 14)
				}
				a.analysisPane(c, tr, art, accent, analysisW, h, controls, calm)
				tabs := npFade(npTabsRow(c, w), calm)
				tabs.Children(func() { a.paneTabs(c, tabs) })
				if commentable(tr) && calm < .5 {
					ui.Box(c.Key("analysis-comment")).Absolute().Right(20 + a.npDrawer*npDrawerWidth(w)).Top(topBar(c) + 12).Children(func() { a.commentCountButton(c, tr, 18, white.Alpha(.75)) })
				}
			} else {
				a.nowPlayingBody(c, tr, art, accent, w, h, controls, calm)
			}
		})
		if a.npPaneChanged {
			a.npPaneAt, a.npPaneChanged = c.Now(), false
		}
		opacity := float32(1)
		if a.motion != motionOff && !a.npPaneAt.IsZero() {
			progress := clamp01(float32(c.Now().Sub(a.npPaneAt)) / float32(motionPage.Duration))
			if progress < 1 {
				opacity = lerp(0.76, 1, easeRange(progress, 0, 1))
				c.AnimationFrame()
			}
		}
		if k < 1 {
			opacity *= easeRange(k, npTextStart, 0.95)
		}
		body.Opacity(opacity)
		if r := a.more.listening.quietSlot; calm == 0 && r.H > 0 {
			ui.Box(c.Key("listening-gap-entry")).Absolute().Left(r.X).Top(r.Y).Opacity(opacity).Children(func() {
				a.listeningAction(c, tr, 4)
			})
		}
		a.npCalmCover(c)
		a.listeningQuietEntry(c)
		a.listeningFlightLayer(c)
		a.nowPlayingComments(c, tr, w)
	})
}

func (a *app) nowPlayingBody(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool, calm float32) {
	portrait := a.npPortraitView(w, h)
	a.commentsFor(tr)
	a.npSpot = flightSpot{radius: 14, track: white.Alpha(0.18), fill: white.Alpha(0.9), smoke: accent.Mix(white, 0.35)}
	a.more.listening.quietSlot = ui.Rect{}
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := tr.IsEpisode(); {
	case program && (a.npPane == paneWall || a.npPane == paneWiki || a.npPane == paneAnalysis):
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	case a.npPane == paneWiki && !wikiShown(tr):
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track, a.wallState.find = music.TrackKey{}, wallFind{}
	}
	{
		// The top strip drags the window; the chevron closes the view,
		// showing only while the pointer is in the window, as the pane tabs do.
		// In full screen there is no window to drag.
		strip := ui.Row(c).Height(topBar(c)).Justify(ui.Center).AlignItems(ui.Center)
		if !a.npFull {
			strip.DragWindow()
		}
		groupClose := runtime.GOOS == "linux"
		if !groupClose {
			strip.Children(func() { a.npCloseButton(c, pointerIn) })
		}
		a.npTopButtons(c, pointerIn, groupClose)
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			tabs := npTabsRow(c, w)
			reveal(tabs, pointerIn).Children(func() {
				a.paneTabs(c, tabs)

			})
			a.stage(c, tr, accent)
			a.stageBar(c, tr, art, calm)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(c, tr, art, accent, w, h, pointerIn)
			return
		}

		if portrait {
			a.npPortraitBody(c, tr, art, accent, w, h, pointerIn, calm)
			return
		}

		// The cover's column is laid out for two moments, awake and calm,
		// and goes between the two as Now Playing calms, everything in it
		// moving on one curve: its width holds what both need, for the
		// lyrics beside it not to wrap anew as it goes. Awake, the cover is
		// as large as the room the tabs over it and what goes under it
		// leave; calm, what folds up and the tabs are gone, and it grows
		// into their room. Too short for a cover over the title (under
		// npCardCover), it goes beside it, small, as the mini window's card
		// has it, and from there grows over it as the view calms.
		cs := &a.more.npCalm
		infoH, controlsH := cs.infoH, cs.controlsH
		if infoH <= 0 {
			infoH = 52
		}
		if controlsH <= 0 {
			controlsH = npControlsGuess
		}
		bar := topBar(c)
		big := func(room, under float32) float32 {
			return min(npSideMax(w), room-npTitleGap-infoH-under)
		}
		awakeRoom := h - bar - npRowFoot - 2*(npTabsHeight+npTabsGap)
		// Always try the side-by-side layout first. The height of the
		// stacked action row must not keep the cover below this threshold
		// after opening the page or resizing back from a smaller window.
		under := controlsH + npInlineInfoBottom + max(0, npInlineActionSize+16-infoH)
		coverA := big(awakeRoom, under)
		stacked := coverA < npStackWidth
		if stacked {
			under = controlsH + npStackActionGap + npStackActionSize + 16 + npStackActionBottom
			coverA = big(awakeRoom, under)
		} else {
			delete(cs.folded, "np-actions")
		}
		coverC := coverA
		if a.settings.NpCalm {
			coverC = max(coverA, big(h-bar-npCalmFoot, under-cs.foldedTotal()))
		}
		// With some slack, for a window resized about the threshold not to
		// go between the two at every step.
		card := func(cover float32, was bool) bool {
			if was {
				return cover < npCardCover+npCardSlack
			}
			return cover < npCardCover
		}
		cardA, cardC := card(coverA, cs.cardA), card(coverC, cs.cardC)
		cs.cardA, cs.cardC = cardA, cardC
		cardS := max(72, min(112, (h-bar)*0.2))
		side := float32(npSideLeast)
		if !cardA {
			side = max(side, coverA)
		}
		if !cardC {
			side = max(side, coverC)
		}
		lay := npCalmLay(calm)
		// What is in the column is as wide as the cover as it is now, for the
		// progress and the controls to line up with it; the room the column
		// keeps past it, for the calm cover, stays empty.
		inner := float32(npSideLeast)
		switch {
		case cardA && !cardC:
			inner = max(inner, lerp(cardS, coverC, lay))
		case !cardA:
			inner = max(inner, lerp(coverA, coverC, lay))
		}
		// Calming, the controls first fade (npCalmFade), then the column
		// closes up and the cover grows, on one curve (npCalmLay).
		// Keep clearance below the progress as the cover grows.
		foot := lerp(npRowFoot, npCalmFoot, lay)
		padX := npSideX(w)
		// The drawer overlays the pane so the lyrics keep their width.
		a.more.npPaneW = w - 2*padX - side - npGapX(w)
		tabs := npTabsRow(c, w)
		npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(c, tabs) })
		row := ui.Row(c.Key("np-row")).Grow(1).Padding(0, padX, foot, padX).Gap(npGapX(w)).AlignItems(ui.Stretch)
		row.Children(func() {
			var coverTop float32
			var volume ui.Element
			col := ui.Column(c.Key("np-side")).Width(inner).Justify(ui.Center).Gap(0)
			col.Children(func() {
				coverTop = ui.Box(c.Key("cover-top")).Height(0).LayoutBounds().Y
				// A card going over to a cover over the title: how far.
				k := float32(0)
				if cardA && !cardC {
					k = lay
				}
				titleSize := float32(22)
				if cardA {
					titleSize = lerp(19, 22, k)
				}
				var infoEl ui.Element
				info := func() { a.npInfo(c, tr, titleSize) }
				switch {
				case cardA:
					// The card, and on the way to a cover over the title: the
					// cover and what plays placed by hand, each between where
					// the card has it and where the cover over the title would.
					cover := lerp(cardS, coverC, k)
					if cardC {
						cover = cardS
					}
					cardH := max(cardS, infoH)
					// Room for what plays under the cover is made by the time it
					// fades in there, halfway.
					blockH := max(cardH, cover+(npTitleGap+infoH)*clamp01(k*2))
					ui.Box(c.Key("np-card")).Width(inner).Height(blockH).Children(func() {
						ui.Box(c.Key("np-card-cover")).Absolute().Left(0).Top(lerp((cardH-cardS)/2, 0, k)).Children(func() {
							a.npCover(c, tr, art, cover)
						})
						// What plays cannot slide across the cover growing under
						// it: it fades out beside the cover, and in under it.
						infoEl = ui.Column(c.Key("np-info")).Absolute().Gap(4)
						if k < 0.5 {
							infoEl.Left(cover + 16).Top((max(cover, infoH) - infoH) / 2).Width(max(40, inner-cover-16)).Opacity(1 - k*2)
						} else {
							infoEl.Left(0).Top(cover + npTitleGap).Width(inner).Opacity(k*2 - 1)
						}
						infoEl.Children(info)
					})
				default:
					a.npCover(c, tr, art, lerp(coverA, coverC, lay))
					if stacked {
						infoEl = ui.Column(c.Key("np-info")).Margin(npTitleGap, 0, 0, 0).Gap(4).Children(info)
					}
				}
				if stacked {
					gap := float32(npStackActionGap)
					if cardA {
						gap = lerp(14, npStackActionGap, k)
					}
					// Offset the buttons' inset so the heart aligns with the title.
					// Calm, they fold up on the existing timeline.
					a.npFold(c, "np-actions", calm, func() {
						ui.Row(c.Key("np-actions")).Padding(gap, 0, npStackActionBottom, 0).Margin(0, -8, 0, -8).Gap(6).AlignItems(ui.Center).Children(func() {
							a.npActions(c, tr, npStackActionSize)
							ui.Spacer(c)
							a.npSongMenu(c.Key("more"), tr, npStackActionSize, white.Alpha(0.7))
						})
					})
					// Folded, what plays keeps some room under it.
					ui.Box(c).Height(10 * lay)
				} else {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(npTitleGap+8, 0, npInlineInfoBottom, 0).Children(func() {
						infoEl = ui.Column(c.Key("np-info")).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(info)
						npFade(ui.Row(c.Key("np-actions")).Gap(8).AlignItems(ui.Center).Shrink(0), npCalmFade(calm)).Children(func() {
							a.npActions(c, tr, npInlineActionSize)
							a.npSongMenu(c.Key("more"), tr, npInlineActionSize, white.Alpha(0.7)).Margin(0, -8, 0, 0)
						})
					})
				}
				controlsTop := ui.Box(c.Key("np-controls-top")).Height(0).LayoutBounds().Y
				scrub := a.npScrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				a.npSpot.scrub = scrub.LayoutBounds()
				a.flown(scrub)
				if calm < 1 {
					a.tickTimes(c, true)
				}
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				a.npTimes(c, tr, calm)
				// Calm, the controls fold up, play too: what plays is all
				// there is to see.
				a.npFold(c, "np-transport", calm, func() {
					ui.Box(c).Padding(14, 0, 18, 0).Children(func() {
						a.playFlies = a.flown
						a.npTransport(c, white, 28)
						a.playFlies = nil
						a.npSpot.play = a.playSpot
					})
				})
				a.npFold(c, "np-volume", calm, func() {
					ui.Row(c.Key("np-volume-row")).Justify(ui.Center).Children(func() {
						volume = a.npVolume(c, inner, white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5), white.Alpha(0.45), accent)
					})
				})
				// Measure only the shared controls, independently of the
				// action arrangement or the cover's position.
				end := ui.Box(c.Key("np-end")).Height(0).LayoutBounds().Y
				if ib := infoEl.LayoutBounds(); calm == 0 && ib.H > 0 && controlsTop > 0 && end > controlsTop {
					got := end - controlsTop
					if math.Abs(float64(ib.H-cs.infoH)) > 0.5 || math.Abs(float64(got-cs.controlsH)) > 0.5 {
						cs.infoH, cs.controlsH = ib.H, got
						c.AnimationFrame()
					}
				}
			})
			// The rest of the column's room, for the lyrics to stay put.
			ui.Box(c.Key("np-side-room")).Width(side-inner).Margin(0, -npGapX(w), 0, 0)
			tools := lyricToolsNone

			pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0)
			pane.Children(func() {
				if a.more.listening.active {
					s := &a.more.listening
					el := s.clock.Sub(s.nodeAt)
					k := listeningProgress(el, 0, 450)
					if s.closing {
						k = 1 - listeningProgress(s.clock.Sub(s.closeAt), 330, 450)
					}
					if a.motion == motionOff {
						k = 1
						if s.closing {
							k = 0
						}
					}
					if k < 1 {
						ui.Column(c.Key("listening-lyrics")).Grow(1).Opacity(1-k).Blur(14*k).Translate(-40*k, 0).Scale(1-.04*k, 1-.04*k).PassThrough().Children(func() {
							ui.Box(c).Height(a.npPaneTop)
							a.lyricsPane(c, tr, h)
						})
					}
					a.listeningPane(c, tr)
					return
				}
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				// It stays put as the view calms: the lyrics would slide.
				switch {
				case b.H <= 0 || coverTop <= 0:
					c.AnimationFrame() // not laid out yet: the next frame places it
				case calm == 0:
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						c.AnimationFrame()
					}
				}
				// Calm, it keeps where it was and asks for nothing: it asked
				// for a frame each frame, at the display's rate for as long as
				// the view was calm, and every glass over it blurred anew.
				// Eased: going over to the card or back moves the cover's top,
				// which the lyrics would follow in one jump.
				ui.Box(c).Height(pane.AnimateTo("pane-top", a.npPaneTop, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase}))
				tools = a.npPaneBody(c, tr, h)
			})
			// The lyrics' tools go under the volume, in the room the column
			// leaves at its foot: out of its flow, which moves nothing in it.
			if tools != lyricToolsNone && calm < 0.5 {
				r, v := row.LayoutBounds(), volume.LayoutBounds()
				if v.H == 0 {
					c.AnimationFrame() // not laid out yet: the next frame places them
					return
				}
				a.lyricTools(c, tr.Ref(), ui.Rect{X: v.X - r.X, Y: v.Y + v.H - r.Y + 12, W: v.W}, tools)
			}
		})
	}
}

// Now Playing grows with its window rather than keeping to a column in the
// middle of it: in a wide window the room beside the cover's column, the
// gap after it, the cover and the lyrics' type all grow, so that the
// lyrics, still set from the left, take the width rather than leaving its
// right empty. Past npMaxWidth the two keep together in the middle.

// npMaxWidth is how wide the cover's column and the pane beside it go, at
// most.
const npMaxWidth = 1680

// npSideX is how far in from the sides of a view w wide the cover's column
// and the pane are: a share of the width, at least 72.
func npSideX(w float32) float32 {
	return max(72, w*0.075, (w-npMaxWidth)/2)
}

// npGapX is the room between the cover's column and the pane.
func npGapX(w float32) float32 {
	return max(64, min(136, w*0.055))
}

// npSideMax is how large the cover goes in a view w wide, room allowing.
func npSideMax(w float32) float32 {
	return min(w*0.34, 540)
}

// npLyricGrow is how much larger than at its usual size the lyrics are set
// in a pane paneW wide: none up to 640, at most a quarter more.
func npLyricGrow(paneW float32) float32 {
	return max(1, min(1.25, 1+(paneW-640)/1600))
}

// npLyricEdge is how far from the lyrics pane's top and foot their lines
// fade out.
const npLyricEdge = 72

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

const (
	npTabsGap           = 16  // between the tabs and the cover under them, at least
	npRowFoot           = 44  // under the cover's column, for the lyrics' tools
	npCalmFoot          = 40  // keeps progress clear of the bottom in shorter windows
	npControlsGuess     = 147 // scrubber, times, transport and volume, before measuring
	npInlineInfoBottom  = 18
	npInlineActionSize  = 22
	npStackActionGap    = 6
	npStackActionBottom = 10
	npStackActionSize   = 20
	npCoverLeast        = 96  // the cover's least size, in the shortest window
	npSideLeast         = 280 // how narrow the cover's column goes
	// npStackWidth is the column's width under which the heart, comments
	// and menu go under the title rather than beside it.
	npStackWidth = 380
	// npCardCover is how large the cover must come out over the title;
	// smaller, it goes beside it (the card).
	npCardCover = 150
	npCardSlack = 16 // how much larger it must be to leave the card
	npTitleGap  = 28 // between the cover and the title under it
)

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
func npTabsRow(c *ui.Context, w float32) ui.Element {
	return ui.Row(c.Key("tabs")).Absolute().Top(topBar(c)).Left(npSideX(w)).Height(npTabsHeight).Gap(6).AlignItems(ui.Center)
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
	paneWiki
	paneListening
	paneAnalysis
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if a.more.scoreComments != nil {
		return nil
	}
	if tr := a.pl.Current(); tr != nil && tr.IsEpisode() {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "待播清单"}, npTab{paneAnalysis, "分析"})
	}
	tabs := []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}, {paneAnalysis, "分析"}}
	if wikiShown(a.pl.Current()) {
		tabs = append(tabs, npTab{paneWiki, "百科"})
	}
	tabs = append(tabs, npTab{paneListening, "在听"})
	return tabs
}

// paneTabs fills row with the tabs of Now Playing, a pill sliding under them
// to the one chosen, which it finds laid out in the frame before.
func (a *app) paneTabs(c *ui.Context, row ui.Element) {
	move := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}}
	x, w, h := row.AnimateTo("pill-x", a.npPill.X, move), row.AnimateTo("pill-w", a.npPill.W, move), a.npPill.H
	// Drawn on the row, under the tabs: over them, it would bend their words.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if w <= 0 {
			return
		}
		pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(pill, white.Alpha(0.14), h/2)
	})
	for _, t := range a.npTabs() {
		label := t.label
		if t.pane == paneComments {
			label = a.commentsTab()
		}
		tab := a.paneTab(c, t.pane, label)
		if t.pane == a.npPane {
			b, r := tab.LayoutBounds(), row.LayoutBounds()
			if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != a.npPill && b.W > 0 {
				a.npPill = at
				c.AnimationFrame()
			}
		}
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	if i == paneListening {
		s := &a.more.listening
		a.openListening(s.source, s.dot, a.more.npCalm.calm, true, time.Now())
		return
	}
	if a.more.listening.active {
		a.closeListening(i)
		return
	}
	if a.npPane != i {
		a.npPaneChanged = true
	}
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(c *ui.Context, name string) {
	icon, exit := iconRadio, "退出私人 FM"
	switch {
	case name == heartRadio:
		icon, exit = iconHeartFill, "退出心动模式"
	case isRoam(name):
		exit = "退出风格漫游"
	}
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, -8).Radius(999).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := ui.Transparent, white.Alpha(0.6), float32(0.5)
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	chip.Background(chip.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	chip.Children(func() {
		ui.Icon(c, icon).Size(12, 12)
		ui.Text(c, radioLabel(name)).FontSize(11.5).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, iconX).Size(11, 11).Opacity(cross)
	})
	if chip.Clicked() {
		a.exitRadio()
	}
}

// qualityTier is the quality a stream plays at, as the badge under the
// progress names it, and the badge's color: "" for one under lossless, or a
// lossless one not yet decoded far enough to tell.
func qualityTier(st *player.Stream, rate, bits int) (string, ui.Color) {
	if st == nil {
		return "", ui.Color{}
	}
	switch {
	case st.Level == "jymaster":
		return "超清母带", ui.Hex("#f5d58a")
	case st.Level == "hires" || bits == 1:
		return "Hi-Res", ui.Hex("#ffb86b")
	case !music.Lossless(st.Level) || rate <= 0:
		return "", ui.Color{}
	case bits >= 24 || rate > 48000:
		return "Hi-Res", ui.Hex("#ffb86b")
	default:
		return "无损", ui.Hex("#f5d58a")
	}
}

func qualityBadge(c *ui.Context, st *player.Stream, rate, bits int) {
	label, col := qualityTier(st, rate, bits)
	if label == "" {
		return
	}
	ui.Text(c, label).FontSize(9.5).FontWeight(800).LetterSpacing(0.6).TextColor(col).
		Padding(1, 6).Radius(4).Border(1, col.Alpha(0.55))
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(c *ui.Context, tr *music.Track, art *artwork, calm float32) {
	a.tickTimes(c, false)
	pl := a.pl
	ui.Column(c.Key("stage-bar")).Padding(0, 48, 28, 48).Gap(10).Children(func() {
		a.scrubber(c.Key("stage-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, ui.Color{})
		npFade(ui.Row(c.Key("stage-controls")).Gap(14).AlignItems(ui.Center), npCalmFade(calm)).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := ui.Box(c.Key(tr.ID)).Size(44, 44)
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(c, bmp, 8, in) })
				}
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.Name).FontSize(14).FontWeight(700).SingleLine()
					a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12).SingleLine()
				})
				a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.6))
				a.commentCountButton(c.Key("comment-count"), tr, 17, white.Alpha(0.6))
				a.npAddButton(c, tr, 17, white.Alpha(0.6))
				a.npSongMenu(c.Key("more"), tr, 17, white.Alpha(0.6)).Margin(0, 0, 0, -10)
			})
			a.transport(c, white, white.Alpha(0.45), white, 22)
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Children(func() {
				ui.Text(c, clock(pl.Position())+" / "+clock(pl.Duration())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
		})
	})
}

func (a *app) paneTab(c *ui.Context, i int, label string) ui.Element {
	b := ui.ButtonBase(c.Key(i)).Padding(6, 14).Radius(999).Gap(4).AlignItems(ui.Center).FocusRing(false).Label(label)
	stageSelected := i == paneStage && i == a.npPane
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if a.npPane == i {
		fg = white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		if i == paneListening {
			dot := a.listeningDot(c)
			if a.more.listening.active {
				dot.Opacity(0)
			} else {
				a.more.listening.dot = listeningCenter(dot.LayoutBounds())
				a.more.listening.source = b.LayoutBounds()
			}
			if s := &a.more.listening; s.active && s.closing && s.tab {
				s.dot = listeningCenter(dot.LayoutBounds())
				s.source = b.LayoutBounds()
			}
			ui.Text(c, a.listeningLabel(true)).FontSize(13).FontWeight(600).TextColor(fg)
			return
		}
		if i != paneComments {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
			if stageSelected {
				ui.Icon(c, iconDown).Size(12, 12).TextColor(fg)
			}
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text(c, "评论").FontSize(13).FontWeight(600).TextColor(fg)
		rollCount(c, &a.tabCount, n, text, fg)
	})
	if b.Clicked() {
		if i == paneListening {
			a.openListening(b.LayoutBounds(), a.more.listening.dot, false, true, c.Now())
			return b
		}
		// Rhine: R10 click the selected rhythm tab again to choose its style.
		if stageSelected {
			a.stageStyleMenu(b)
		} else {
			a.choosePane(i)
		}
	}
	return b
}

func (a *app) queuePane(c *ui.Context) {
	a.queueRows(c, &a.queueList, &a.queueAt, queueLook{
		text: white, head: white.Alpha(0.5), artist: white.Alpha(0.55), time: white.Alpha(0.4),
		on: white.Alpha(0.12), hover: white.Alpha(0.08), pill: white.Alpha(0.1), dark: a.nowPlaying,
	}, 58, 42)
}

func (a *app) npPaneBody(c *ui.Context, tr *music.Track, h float32) lyricToolSet {
	switch a.npPane {
	case paneLyrics:
		return a.lyricsPane(c, tr, h)
	case paneComments:
		a.commentsPane(c, tr)
	case paneWiki:
		a.wikiPane(c, tr)
	case paneProgram:
		a.programPane(c, tr)
	case paneCaptions:
		a.captionsPane(c, tr, h)
	default:
		a.queuePane(c)
	}
	return lyricToolsNone
}

func (a *app) npActions(c *ui.Context, tr *music.Track, size float32) {
	if a.inTogether() {
		a.togetherAvatars(c.Key("together"), size+4, white, a.pal.bg)
	}
	a.likeCountButton(c.Key("like"), tr, size, white.Alpha(0.7))
	a.commentCountButton(c.Key("comment-count"), tr, size, white.Alpha(0.7))
	a.npAddButton(c, tr, size, white.Alpha(0.7))
}

func (a *app) npInfo(c *ui.Context, tr *music.Track, titleSize float32) {
	if r := a.pl.Radio(); r != "" {
		a.radioChip(c, r)
	}
	if !tr.IsEpisode() {
		// Use the existing cover-to-title gap, not a row in the
		// information block that would shrink the cover. With a
		// radio badge, leave it unobstructed in the same block.
		slot := ui.Box(c.Key("listening-anchor")).Absolute().Left(0).Top(-24).Size(160, 20).PassThrough()
		a.more.listening.quietSlot = slot.LayoutBounds()
	}
	_, title := a.marqueeLine(c, "np-title", tr.Name, titleSize, 700, -0.3)
	a.npSpot.title = title.LayoutBounds()
	title.Translate(-1e-4, 0)
	if a.npTitleFlying() {
		title.Opacity(0)
	}
	if tr.Explicit {
		ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
			explicitBadge(c, white.Alpha(0.6), ui.RGB(28, 28, 32), 14)
			a.artistLinks(c, tr, white.Alpha(0.6), white.Alpha(0.85), true).FontSize(15).SingleLine().Shrink(1).MinWidth(0)
		})
	} else {
		a.artistLinks(c, tr, white.Alpha(0.6), white.Alpha(0.85), true).FontSize(15).SingleLine()
	}
}

func (a *app) npTimes(c *ui.Context, tr *music.Track, calm float32) {
	pl := a.pl
	a.npFold(c, "np-times", calm, func() {
		ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			ui.Spacer(c)
			if tr.IsEpisode() {
				// An episode's speed, where a song shows its quality.
				a.speedButton(c)
			} else {
				rate, bits := pl.SourceFormat()
				qualityBadge(c, pl.Stream(), rate, bits)
			}
			ui.Spacer(c)
			status := "-" + clock(pl.Duration()-pl.Position())
			if pl.Loading() {
				status = "正在缓冲…"
			}
			ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
		})
	})
}
