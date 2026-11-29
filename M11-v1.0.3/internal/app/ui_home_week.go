// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"math"
	"sort"
	"time"

	"unicode"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type scoreLabel struct {
	x, y, width, size, angle float32
	family                   string
	weight                   int
	track                    netease.Track
	highlight                bool
	decoration               int
}

func scoreHand(text string) (string, bool) {
	han := false
	for _, r := range text {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return "", false
		}
		if unicode.Is(unicode.Han, r) {
			han = true
		}
	}
	if han {
		return "Long Cang", true
	}
	return "Caveat", true
}

func scoreTime(minutes float64) string {
	m := int(math.Floor(max(0, minutes) + .5))
	return fmt.Sprintf("%dh%02d", m/60, m%60)
}

func (a *app) rhineWeekly(c *ui.Context, width, u float32) {
	state := &a.homeSections.weekly
	w := a.homeScoreForView(c)
	_, viewport := c.Size()
	drop := a.profile != nil && a.homeMotion(c)
	admission := &a.homeSections.admission
	hasScore := w.online
	quote := state.quote
	hasQuote := w.top.Track.ID > 0 && quote.Content != ""
	syncFailed := state.err != "" || state.rankFailed
	footer := float32(238)
	height := footer + 34
	if hasQuote {
		q := state.quoteMeasure.layout(c, quote.Content, width, u)
		height = footer + 34 + q.height/u + 8
	}
	var statusSpace float32
	if syncFailed {
		statusSpace = 34
		height += statusSpace
	}
	ui.Box(c).Height(height * u).Children(func() {
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(30 * u).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(155 * u).Shrink(0).Children(func() { a.rhineHomeHeading(c, "这一周的谱子", "", u) })
			sub := w.days[0].date.Format("01.02") + " — " + w.days[scoreDays-1].date.Format("01.02") + " · 网易云最近播放估算"
			ui.Text(c, sub).MinWidth(0).Shrink(1).SingleLine().FontSize(11 * u).TextColor(a.pal.muted).
				Tooltip("按网易云最近播放和歌曲全长估算。未听完或反复播放时，估算可能与实际时长不同。北京时间午夜换日。")
		})
		staff := ui.Box(c.Key("staff")).Absolute().Top(59 * u).Left(0).Right(0).Height(174 * u)
		bounds := staff.Bounds()
		width := bounds.W / u
		if state.loading && !hasScore {
			staff.Draw(func(p *ui.Painter, r ui.Rect) {
				for i := range 5 {
					y := r.Y + (7+float32(i)*11)*u
					p.Line(r.X+20*u, y, r.X+r.W-20*u, y, u, a.pal.text.Alpha(.12))
				}
			})
		} else if hasScore && width > 0 {
			key := fmt.Sprintf("%.2f:%.3f", width, u)
			if key != state.drawingKey {
				state.drawingKey = key
				state.bars = layoutScoreBars(w, width)
				state.labels = layoutScoreLabels(c, w, width, u, state.bars)
			}

			staff.Children(func() {
				bars := state.bars
				ui.Box(c.Key("notation")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().
					Draw(func(p *ui.Painter, r ui.Rect) {
						count := 0
						for _, bar := range bars {
							count += len(bar.notes)
						}
						visible := r.Y+112*u < viewport-64*u && r.Y+64*u > 76*u
						ready := admission.front == nil || !admission.at.IsZero() && p.Now().Sub(admission.at) >= (homeMoveEnd-230)*time.Millisecond
						elapsed := state.notesDrop.elapsed(p.Now(), visible, ready, drop, count)
						paintScoreNotation(p, r, w, u, bars, elapsed, visible && ready)
					})
				ui.Text(c, "𝄞").Absolute().Top(23 * u).Left(2 * u).Font("Noto Music").FontSize(40 * u).TextColor(a.pal.text)
				ui.Column(c).Absolute().Left(34 * u).Top(62 * u).Width(36 * u).Gap(-3 * u).Children(func() {
					ui.Textf(c, "%d", int(math.Round(w.minutes))/60).FontSize(21 * u).FontWeight(900).TextAlign(ui.Center)
					ui.Textf(c, "%02d", int(math.Round(w.minutes))%60).FontSize(21 * u).FontWeight(900).TextAlign(ui.Center)
				})

				if longest := w.longestDay(); longest >= 0 {
					bar := state.bars[longest]
					left := max(72, min(width-116, bar.x+bar.span/2-55))
					ui.Row(c).Absolute().Top(6 * u).Left(left * u).Gap(4 * u).AlignItems(ui.Center).Rotate(-2).Children(func() {
						ui.Icon(c, scoreSpark).Size(11*u, 11*u).TextColor(homeOrange)
						ui.Text(c, "最长").Font("Long Cang").FontSize(19 * u).TextColor(a.pal.muted)
						ui.Text(c, scoreTime(w.days[longest].minutes)).Font("Caveat").FontSize(21 * u).FontWeight(600).TextColor(a.pal.muted)
					})
				}
				for i, d := range w.days {
					bar := state.bars[i]
					weekday := "周" + []string{"日", "一", "二", "三", "四", "五", "六"}[d.date.Weekday()]
					tooltip := d.date.Format("01.02") + " " + weekday
					if i == scoreDays-1 {
						weekday = "今天"
						tooltip += " · 截至目前"
					}
					if bar.topTrack {
						tooltip += " · 听过《" + w.top.Track.Name + "》"
					}
					ui.Text(c, weekday).Absolute().Left((bar.x + 8) * u).Top(39 * u).FontSize(11 * u).TextColor(a.pal.muted).Tooltip(tooltip)
					text := scoreTime(d.minutes)
					if !d.known {
						text = "—"
					} else if d.minutes < .5 {
						text = "<1 分钟"
					}
					ui.Text(c, text).Absolute().Left(bar.x * u).Top(112 * u).Width(bar.span * u).TextAlign(ui.Center).FontSize(10 * u).TextColor(a.pal.muted)
				}
				for i, label := range state.labels {
					b := ui.ButtonBase(c.Key(i)).Absolute().Left(label.x*u).Top(label.y*u).Size(label.width*u, (label.size+6)*u).Rotate(label.angle).Label("播放 " + label.track.Name)
					ink := a.pal.text
					if label.highlight || b.Hovered() {
						ink = homeOrange
					}
					b.Children(func() {
						text := ui.Text(c, label.track.Name).Font(label.family).FontSize(label.size * u).FontWeight(label.weight).TextColor(ink).SingleLine()
						if label.decoration != 0 {
							opacity := float32(.75)
							if b.Hovered() {
								opacity = .15
							}
							decorationInk := ui.Hex("#71737F")
							if label.highlight {
								decorationInk = homeOrange
							}
							if label.decoration == 1 {
								scoreUnderline(text, u, decorationInk.Alpha(opacity))
							} else {
								text.Draw(func(p *ui.Painter, r ui.Rect) {
									p.Icon(scoreWaveIcon, iconRect(p, ui.Rect{X: r.X, Y: r.Y + r.H - 2*u, W: r.W, H: 7 * u}), decorationInk.Alpha(opacity))
								})
							}
						}
					})
					a.scoreLinkCircle(c, b, u, 0)
					if b.Clicked() {
						a.pl.PlayQueue([]netease.Track{label.track}, 0)
					}
				}
			})
		}
		if state.loading && !w.online {
			ui.Text(c, "正在同步网易云最近播放…").Absolute().Top(145 * u).Left(80 * u).FontSize(12 * u).TextColor(a.pal.muted)
		}
		if syncFailed {
			ui.Row(c).Absolute().Top(235 * u).Left(0).Gap(14 * u).AlignItems(ui.Center).Children(func() {
				note := state.err
				if note == "" {
					note = "网易云周榜同步失败"
				} else if hasScore {
					note = "同步没赶上，先留着上次的谱"
				}
				ui.Text(c, note).Font("Long Cang").FontSize(19 * u).TextColor(a.pal.muted).Rotate(-2)
				retry := ui.ButtonBase(c.Key("retry")).Label("重新读取").FocusRing(false).
					Height(28 * u).PaddingX(9 * u).AlignItems(ui.Center).Rotate(-3)
				retry.Children(func() {
					ui.Text(c, "重新读取").Font("Long Cang").FontSize(20 * u).TextColor(homeOrange)
				})
				hot := retry.Hovered() || retry.FocusVisible()
				draw, alpha := b2f(hot), b2f(hot)
				if a.motion != motionOff && !c.Preferences().ReduceMotion {
					draw = retry.AnimateTo("hand-draw", draw, ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.EaseInOut})
					alpha = retry.AnimateTo("hand-opacity", alpha, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.Linear})
				}
				if alpha > 0 {
					retry.Draw(func(p *ui.Painter, r ui.Rect) {
						// Keep the handwritten loop clear of the neighboring note.
						r.X, r.W = r.X+17*u, r.W-34*u
						r.Y, r.H = r.Y+10*u, r.H-20*u
						scoreHandCircle(p, r, u, draw, alpha)
					})
				}
				if retry.Clicked() {
					a.syncListening(true)
				}
			})
		}
		if !hasScore && !state.loading && state.err == "" {
			message := "暂无网易云播放记录"
			if a.profile == nil {
				message = "登录网易云后查看听歌记录"
			}
			ui.Text(c, message).Absolute().Top(92 * u).Left(0).Right(0).TextAlign(ui.Center).FontSize(12 * u).TextColor(a.pal.muted)
		}
		footer += statusSpace
		if hasQuote {
			a.drawScoreQuote(c.Key("quote"), quote, state.quoteMeasure, w, u, footer+34)
		}
		if track := w.top.Track; track.Name != "" {
			ui.Row(c).Absolute().Top(footer * u).Left(0).Right(0).Gap(5 * u).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "近7天循环最多").Font("Long Cang").FontSize(20 * u).TextColor(homeOrange).
					Tooltip("歌曲和播放次数来自网易云「最近一周」听歌排行")
				family, supported := scoreHand(track.Name)
				size := float32(21)
				if !supported {
					size = 13
				}
				b := ui.ButtonBase(c.Key("top-song")).Label("播放近7天循环最多的歌曲：" + track.Name).Tooltip(track.Name).
					Height(27 * u).MinWidth(0).MaxWidth(278 * u).Shrink(1).PaddingX(18 * u)
				ink := homeInk
				if b.Hovered() {
					ink = homeOrange
				}
				hot := b2f(b.Hovered() || b.FocusVisible())
				alpha := hot
				if a.motion != motionOff && !c.Preferences().ReduceMotion {
					alpha = b.AnimateTo("ring-alpha", hot, ui.Animation{Duration: 140 * time.Millisecond})
				}
				b.Children(func() {
					ui.Image(c, scoreSongRing).Absolute().Left(2 * u).Right(2 * u).Top(-3 * u).Bottom(-3 * u).
						Fit(ui.FillBox).TextColor(homeOrange.Alpha(.52 + alpha*.40)).PassThrough()
					ui.Text(c, track.Name).Font(family).FontSize(size * u).TextColor(ink).SingleLine()
				})
				if b.Clicked() {
					if track.Duration > 0 || track.LocalPath != "" {
						a.pl.PlayQueue([]netease.Track{track}, 0)
					} else {
						a.toast = "歌曲详情暂未加载"
						a.syncListening(true)
					}
				}
				ui.Textf(c, "×%d", w.top.PlayCount).Font("Caveat").FontSize(24 * u).Rotate(-4).TextColor(homeOrange)
			})
		}
		if hasScore && width >= 590 {
			ui.Text(c, "一拍约一小时，一小节一天").Absolute().Top((footer + 6) * u).Right(0).FontSize(9 * u).TextColor(a.pal.muted)
		}
	})
}

type scoreQuoteMeasure struct {
	text, font                               string
	viewport, unit                           float32
	textSize, textWidth, width, height, left float32
	face                                     bool
}

func (q *scoreQuoteMeasure) layout(c *ui.Context, text string, width, u float32) scoreQuoteMeasure {
	if q.text == text && q.viewport == width && q.unit == u {
		return *q
	}
	font, hand := scoreHand(text)
	size := 15 * u
	if hand {
		size = 22 * u
	}
	face := width > 640*u
	extra := float32(52) * u
	if face {
		extra = 88 * u
	}
	span := ui.Span{Text: text, Font: font, Size: size, Weight: 400}
	left := min(94*u, width*.14)
	textWidth := min(homeTextWidth(c, span)+1, max(1, min(600*u, width-left-12*u)-extra))
	_, textHeight := c.MeasureText(textWidth, span)
	noteWidth := textWidth + extra
	*q = scoreQuoteMeasure{text, font, width, u, size, textWidth, noteWidth, max(32*u, textHeight+10*u), left, face}
	return *q
}

var scoreQuoteStroke = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="12" viewBox="0 0 8 12"><path d="M6 1 C0 2 0 8 2 10 C5 11 6 7 3 7" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round"/></svg>`))
var scoreQuoteFace = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="28" viewBox="0 0 32 28"><ellipse cx="7" cy="7" rx="2.3" ry="3"/><ellipse cx="23" cy="6" rx="2.3" ry="3"/><path d="M12 16 C14 21 18 21 21 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round"/></svg>`))
var scoreSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="0 0 12 12"><path d="M5.8 1.2 C6.2 4.5 7.5 5.7 10.9 6 C7.6 6.3 6.4 7.2 5.8 10.8 C5.4 7.6 4.5 6.7 1.1 6 C4.6 5.5 5.3 4.3 5.8 1.2Z" fill="none" stroke="currentColor" stroke-width="1.05" stroke-linejoin="round"/></svg>`))
var scoreSongRing = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="112" height="34" viewBox="0 0 112 34"><path d="M75 3.5 C55 .5 23 2 9 9 C-3 15 1 24 14 28 C34 34 80 33 101 24 C118 17 108 6 83 3.8 C75 3 67 3 61 3.5" fill="none" stroke="currentColor" stroke-width="1.15" stroke-linecap="round"/></svg>`))

func (a *app) drawScoreQuote(c *ui.Context, quote memoScoreQuote, q scoreQuoteMeasure, w scoreWeek, u, top float32) {
	rotation := [4]float32{-1.4, 1.1, -.6, 1.7}[w.variant]
	author := quote.Author
	if author == "" {
		author = "云村听友"
	}
	note := ui.ButtonBase(c).Label("查看周谱短评").Tooltip("热门短评 · "+author+"\n《"+w.top.Track.Name+"》 · 点击查看评论").
		Absolute().Top(top*u).Left(q.left).Size(q.width, q.height).Rotate(rotation)
	ink := ui.Hex("#8C8E9A")
	if note.Hovered() {
		ink = ui.Hex("#646773")
	}
	note.Children(func() {
		ui.Text(c, quote.Content).Absolute().Left(23 * u).Top(3 * u).Width(q.textWidth).
			Font(q.font).FontSize(q.textSize).FontWeight(400).TextColor(ink)
		for _, x := range []float32{6, 14} {
			ui.Icon(c, scoreQuoteStroke).Absolute().Left(x*u).Top(0).Size(8*u, 12*u).TextColor(ink)
		}
		for i, x := range []float32{36, 43} {
			ui.Icon(c, scoreQuoteStroke).Absolute().Left(q.textWidth+x*u).Bottom(float32(3-i*2)*u).
				Size(8*u, 12*u).Rotate(180).TextColor(ink)
		}
		if q.face {
			tilt := float32(7)
			if w.variant == 2 {
				tilt = -9
			}
			ui.Icon(c, scoreQuoteFace).Absolute().Left(q.textWidth+55*u).Top(q.height/2-12*u).
				Size(32*u, 28*u).Rotate(tilt).TextColor(ui.Hex("#747782"))
		}
	})
	if note.Clicked() {
		a.openScoreSongComments(w.top)
	}
}

func rhythmAdvance(v int) float32 {
	n := 12 + 4*float32(math.Log2(float64(v)))
	if v == 3 || v == 6 || v == 12 {
		n += 6
	}
	if v <= 3 {
		n += 4
	}
	return n
}

type scoreBar struct {
	x, span  float32
	notes    []int
	beamed   bool
	topTrack bool
}

func layoutScoreBars(w scoreWeek, width float32) [scoreDays]scoreBar {
	var bars [scoreDays]scoreBar
	var needs [scoreDays]float32
	var total float32
	splits := 0
	for i, d := range w.days {
		bar := &bars[i]
		sparse := (i == 0 || w.days[i-1].minutes == 0) || (i == scoreDays-1 || w.days[i+1].minutes == 0)
		split := sparse && splits < 2 && (i+w.variant)%3 != 1
		bar.notes = scoreRhythm(d.minutes, split)
		bar.beamed = split && len(bar.notes) == 2 && bar.notes[0] == bar.notes[1] && bar.notes[0] <= 2
		if bar.beamed {
			splits++
		}
		for _, s := range d.sessions {
			if w.top.Track.ID > 0 && s.track.ID == w.top.Track.ID {
				bar.topTrack = true
				break
			}
		}
		needs[i] = 48
		if len(bar.notes) > 0 {
			needs[i] = 30
			for _, value := range bar.notes {
				needs[i] += rhythmAdvance(value)
			}
		}
		total += needs[i]
	}
	x := min(78, width*.18)
	available := max(0, width-x-5)
	compression := min(1, available/(total+85))
	gap := max(0, available-total*compression) / scoreDays
	for i := range bars {
		bars[i].x = x
		bars[i].span = needs[i]*compression + gap
		x += bars[i].span
	}
	return bars
}

// Paint the notation as strokes and small shapes so changing the staff's
// width during the sidebar transition never creates a page-wide bitmap.
func paintScoreNotation(p *ui.Painter, r ui.Rect, w scoreWeek, u float32, bars [scoreDays]scoreBar, elapsed time.Duration, visible bool) {
	p.Clip(r, 0, func() {
		drawScoreNotation(p, r, w, u, bars, elapsed, visible)
	})
}

func drawScoreNotation(p *ui.Painter, r ui.Rect, w scoreWeek, u float32, bars [scoreDays]scoreBar, elapsed time.Duration, visible bool) {
	point := func(x, y float32) [2]float32 { return [2]float32{r.X + x*u, r.Y + y*u} }
	line := func(x, y, endX, endY, stroke float32, ink ui.Color) {
		points := [2][2]float32{point(x, y), point(endX, endY)}
		p.StrokePolyline(points[:], stroke*u, ink)
	}
	fill := func(x, y, width, height, radius float32, ink ui.Color) {
		p.Fill(ui.Rect{X: r.X + x*u, Y: r.Y + y*u, W: width * u, H: height * u}, ink, radius*u)
	}
	staffInk, noteInk := ui.Hex("#C9CBD4"), ui.Hex("#1A1B22")
	for i := range 5 {
		y := float32(64 + i*9)
		line(0, y, r.W/u, y, 1, staffInk)
	}
	longest := w.longestDay()
	noteIndex := 0
	var curve ui.Path
	for i, d := range w.days {
		bar := bars[i]
		x, span := bar.x, bar.span
		end := x + span
		if i == scoreDays-1 {
			line(end, 64, end, 100, 2.6, noteInk)
			line(end-5, 64, end-5, 100, 1, noteInk)
		} else {
			line(end, 64, end, 100, 1, staffInk)
		}
		if d.known && d.minutes == 0 {
			fill(x+span/2-6, 73, 12, 4, 0, ui.Hex("#9699A4"))
		}
		if bar.topTrack {
			fill(x+35-2.25, 45-2.25, 4.5, 4.5, 2.25, homeOrange)
		}
		if len(bar.notes) == 0 {
			continue
		}
		var spacing float32
		for _, v := range bar.notes[:len(bar.notes)-1] {
			spacing += rhythmAdvance(v)
		}
		scale := min(1.5, max(0, span-24)/(spacing+12))
		nx := x + (span-spacing*scale)/2
		base := 77.5 + 9*float32((i+w.variant)%2)
		step := 164 - 2*base
		ink := noteInk
		if len(d.sessions) == 0 {
			ink = ui.Hex("#767985")
		}
		var lastStemX, lastStemY, lastOffset, lastAlpha float32
		for n, v := range bar.notes {
			alpha := scoreDropEase(p, elapsed, noteIndex, visible)
			noteIndex++
			offset := -8 * (1 - alpha)
			noteColor := ink.Alpha(alpha)
			ny := base + float32(n%2)*step
			up := ny > 82
			if bar.beamed {
				up = base > 82
			}
			direction := float32(1)
			if !up {
				direction = -1
			}
			stemX, stemY := nx+direction*5.1, ny-direction*28
			if v < 16 {
				if bar.beamed && n == 1 {
					stemY = lastStemY + step*.45
				}
				line(stemX, ny+offset, stemX, stemY+offset, 1.3, noteColor)
				flags := shortNoteFlags(v)
				if bar.beamed {
					if n == 1 {
						for level := range flags {
							beam := float32(level) * direction * 5
							line(lastStemX, lastStemY+beam+lastOffset, stemX, stemY+beam+offset, 2.75, ink.Alpha(min(lastAlpha, alpha)))
						}
					}
				} else {
					for f := range flags {
						fy := stemY + direction*float32(f)*6.6 + offset
						start := point(stemX, fy)
						ctrl := point(stemX+8.1, fy+direction*8.9)
						end := point(stemX+6.75, fy+direction*18.5)
						curve.Reset().MoveTo(start[0], start[1]).QuadTo(ctrl[0], ctrl[1], end[0], end[1])
						p.StrokePath(&curve, 1.3*u, noteColor)
					}
				}
			}
			lastStemX, lastStemY, lastOffset, lastAlpha = stemX, stemY, offset, alpha
			center := point(nx, ny+offset)
			paintScoreNoteHead(p, &curve, center[0], center[1], u, v, noteColor)
			if v == 3 || v == 6 || v == 12 {
				fill(nx+10.6-1.55, ny+offset-1.55, 3.1, 3.1, 1.55, noteColor)
			}
			nx += rhythmAdvance(v) * scale
		}
		if i == longest {
			points := [][2]float32{point(x+5, 39), point(x+5, 34)}
			seed := 11
			steps := max(4, int(math.Round(float64((span-11)/26))))
			for k := 1; k <= steps; k++ {
				seed = (seed*9301 + 49297) % 233280
				points = append(points, point(x+5+(span-11)*float32(k)/float32(steps), float32(34+(float64(seed)/233280-.5)*2.2)))
			}
			points = append(points, point(x+span-6, 39))
			p.StrokePolyline(points, 1.2*u, ui.Hex("#8C8E9A"))
		}
	}
}

func paintScoreNoteHead(p *ui.Painter, curve *ui.Path, x, y, u float32, value int, ink ui.Color) {
	rx, ry, angle, stroke := float32(5.6), float32(3.4), float32(-21), float32(1.45)
	if value == 16 {
		rx, angle, stroke = 7.3, -4, 2.1
	}
	rx, ry = rx*u, ry*u
	const ellipseControl = .55228475
	dx, dy := rx*ellipseControl, ry*ellipseControl
	curve.Reset().MoveTo(x+rx, y).
		CubeTo(x+rx, y+dy, x+dx, y+ry, x, y+ry).
		CubeTo(x-dx, y+ry, x-rx, y+dy, x-rx, y).
		CubeTo(x-rx, y-dy, x-dx, y-ry, x, y-ry).
		CubeTo(x+dx, y-ry, x+rx, y-dy, x+rx, y).Close()
	p.Transform(ui.Rotation(angle), x, y, func() {
		if value < 8 {
			p.FillPath(curve, ink)
		}
		p.StrokePath(curve, stroke*u, ink)
	})
}

func layoutScoreLabels(c *ui.Context, w scoreWeek, width, u float32, bars [scoreDays]scoreBar) []scoreLabel {
	var labels []scoreLabel
	longest := w.longestDay()
	type box struct{ x, y, w, h float32 }
	var occupied []box
	type candidate struct {
		session    scoreSession
		day, order int
		anchor     float32
		high       bool
	}
	var candidates []candidate
	seen := map[int64]bool{}
	for day, d := range w.days {
		if d.minutes <= 0 {
			continue
		}
		bar := bars[day]
		for order, session := range d.sessions {
			if session.track.Name == "" || seen[session.track.ID] {
				continue
			}
			seen[session.track.ID] = true
			candidates = append(candidates, candidate{session, day, order, bar.x + bar.span*(.15+.7*float32(session.at.Hour())/24), session.track.ID == w.top.Track.ID})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.high != b.high {
			return a.high
		}
		return a.session.weight > b.session.weight
	})
	if longest >= 0 {
		bar := bars[longest]
		left := max(72, min(width-116, bar.x+bar.span/2-55))
		occupied = append(occupied, box{left - 7, 3, 120, 36})
	}
	var perDay [scoreDays]int
	decorated := 0
	for candidateIndex, item := range candidates {
		span := bars[item.day].span
		if len(labels) >= int((width-78)/85)+4 || perDay[item.day] >= min(4, max(2, int(span/75))) {
			continue
		}
		var hash uint32
		for _, r := range fmt.Sprint(item.session.track.ID) {
			hash = hash*31 + uint32(r)
		}
		hand := item.high || (len(labels)+w.variant)%4 == 2
		family := ""
		size := float32(11.5) + float32(hash%3)*.75
		weight := 500
		if hand {
			if f, ok := scoreHand(item.session.track.Name); ok {
				family = f
				size = 18.5
				weight = 600
				if f == "Long Cang" {
					weight = 400
				}
				if item.high {
					size = 21
				}
			}
		}
		if item.high && family == "" {
			size = 14
			weight = 700
		}
		tw, _ := c.MeasureText(0, ui.Span{Text: item.session.track.Name, Font: family, Size: size * u, Weight: weight})
		tw = min(220, tw/u+10)
		upper, lower := []float32{-24, 8}, []float32{130, 151}
		if hash%2 != 0 {
			upper = []float32{8, -24}
		}
		if hash%3 == 0 {
			lower = []float32{151, 130}
		}
		preferAbove := family != ""
		switch w.variant % 4 {
		case 0:
			upper = []float32{-24, 8}
		case 1:
			preferAbove = (item.day+item.order)%2 == 0
		case 2:
			preferAbove = item.anchor < width/2
			upper = []float32{8, -24}
			lower = []float32{151, 130}
		case 3:
			upper, lower = []float32{-24, 8}, []float32{130, 151}
			preferAbove = item.high || candidateIndex%3 == 0
		}
		lanes := append(append([]float32{}, lower...), upper...)
		if preferAbove {
			lanes = append(append([]float32{}, upper...), lower...)
		}
		bestCost := float32(math.MaxFloat32)
		var best scoreLabel
		var bestBox box
		for laneIndex, lane := range lanes {
			for _, shift := range []float32{0, -18, 18, -38, 38} {
				spread := float32(0)
				if w.variant%4 == 2 {
					spread = 18
					if item.anchor < width/2 {
						spread = -18
					}
				}
				x := max(78, min(width-tw-8, item.anchor-tw/2+shift+spread))
				y := lane
				if family != "" {
					y += float32(int(hash%3)-1) * 2
				}
				b := box{x - 5, y - 5, tw + 10, size + 16}
				blocked := false
				for _, o := range occupied {
					if b.x < o.x+o.w && b.x+b.w > o.x && b.y < o.y+o.h && b.y+b.h > o.y {
						blocked = true
						break
					}
				}
				cost := float32(laneIndex)*18 + float32(math.Abs(float64(x+tw/2-item.anchor)))
				if !blocked && cost < bestCost {
					angle := float32(0)
					if family != "" {
						angle = float32(int(hash%7)-3) * 1.1
					}
					bestCost = cost
					bestBox = b
					best = scoreLabel{x, y, tw, size, angle, family, weight, item.session.track, item.high, 0}
				}
			}
		}
		if bestCost < float32(math.MaxFloat32) {
			occupied = append(occupied, bestBox)
			if best.family != "" && decorated < 2 {
				best.decoration = 2
				if best.highlight {
					best.decoration = 1
				}
				decorated++
			}
			labels = append(labels, best)
			perDay[item.day]++
		}
	}

	return labels
}

func shortNoteFlags(value int) int {
	switch value {
	case 1:
		return 2
	case 2, 3:
		return 1
	default:
		return 0
	}
}

func weekDifference(ms int64) string {
	sign := "+"
	if ms < 0 {
		sign, ms = "−", -ms
	}
	return fmt.Sprintf("%s%d 小时 %02d 分钟", sign, ms/3600000, ms/60000%60)
}

func (a *app) scoreLinkCircle(c *ui.Context, link ui.Element, u, insetY float32) {
	draw := b2f(link.Hovered() || link.FocusVisible())
	alpha := draw
	if a.motion != motionOff && !c.Preferences().ReduceMotion {
		draw = link.AnimateTo("hand-draw", draw, ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.EaseInOut})
		alpha = link.AnimateTo("hand-opacity", alpha, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.Linear})
	}
	if alpha > 0 {
		link.Draw(func(p *ui.Painter, r ui.Rect) {
			r.Y += insetY
			r.H -= 2 * insetY
			scoreHandCircle(p, r, u, draw, alpha)
		})
	}
}

// QML HandCircle's wrist wobble, overlap, and variable pen pressure. Segments
// use transformed fills because Painter.Line only supports axis-aligned lines.
func scoreHandCircle(p *ui.Painter, r ui.Rect, u, progress, opacity float32) {
	width, height := r.W+48*u, r.H*1.5+34*u
	left, top := r.X-24*u, r.Y-r.H*.25-17*u
	var px, py float32
	steps := int(math.Ceil(float64(112 * progress)))
	for k := 0; k <= steps; k++ {
		t := math.Min(float64(progress), float64(k)/112)
		a := -2.25 + t*math.Pi*2.34
		rx, ry := float64(width/2-4*u), float64(height/2-4*u)
		lap := math.Max(0, (t-.82)/.18)
		x := left + width/2 + float32(rx*(math.Cos(a)+.035*math.Sin(2*a)+.012*math.Sin(5*a))*(1-.035*lap)+lap*2*float64(u))
		y := top + height/2 + float32(ry*(math.Sin(a)+.075*math.Cos(2*a)+.022*math.Sin(3*a))+math.Cos(a)*1.2*float64(u)+lap*2*float64(u))
		if k > 0 {
			dx, dy := x-px, y-py
			length := float32(math.Hypot(float64(dx), float64(dy)))
			stroke := float32(1.45+.28*math.Sin(a+.8)+.12*math.Sin(3*a)) * u
			p.Transform(ui.Rotation(float32(math.Atan2(float64(dy), float64(dx))*180/math.Pi)), px, py, func() {
				p.Fill(ui.Rect{X: px, Y: py - stroke/2, W: length, H: stroke}, homeOrange.Alpha(opacity), stroke/2)
			})
		}
		px, py = x, y
	}
}

// Cached vector ornament, matching the two loose strokes on QML handwritten labels.
var scoreWaveIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 7" width="100" height="7"><path d="M8 3 Q18 1 28 3 Q38 5 48 3 Q58 1 68 3 Q78 5 88 3" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round"/></svg>`))

var scoreUnderlineIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 7" width="100" height="7"><path d="M4 1 Q45 2 96 1 M4 4 Q45 5 88 4" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round"/></svg>`))

func scoreUnderline(e ui.Element, u float32, ink ui.Color) {
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Icon(scoreUnderlineIcon, iconRect(p, ui.Rect{X: r.X, Y: r.Y + r.H - 2*u, W: r.W, H: 7 * u}), ink)
	})
}

// iconRect puts r on whole device pixels, origin and size each rounded.
// Painter.Icon caches an icon's mask by its size in pixels, which it gets
// by rounding both edges: at a fractional scroll offset that size flips by
// a pixel from frame to frame, and the icon is drawn again each time, for
// the score's staff a mask as wide as the page.
func iconRect(p *ui.Painter, r ui.Rect) ui.Rect {
	s := p.Scale()
	px := func(v float32) float32 { return float32(math.Round(float64(v*s))) / s }
	return ui.Rect{X: px(r.X), Y: px(r.Y), W: px(r.W), H: px(r.H)}
}
