// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type guestScoreNote struct {
	value, pitch int
}

// The score is illustrative, but its titles play tracks from a public chart.
var guestScoreDays = [...]struct {
	day, duration, dynamic string
	track                  netease.Track
	notes                  []guestScoreNote
}{
	{"周二", "1h15", "p", netease.Track{
		ID: 3463691189, Name: "Pale Moonlight", Duration: 136793,
		Artists: []netease.Artist{{ID: 131125359, Name: "宋骏宇"}, {ID: 100647665, Name: "S1ent"}},
		Album:   netease.Album{ID: 411032888, Name: "Pale Moonlight（清浅月光）", PicURL: "https://p2.music.126.net/PljGIWHoYG6wZmtlaeg0UQ==/109951174317525441.jpg"},
	}, []guestScoreNote{{4, 2}, {4, 4}, {2, 5}, {2, 6}, {4, 5}}},
	{"周三", "1h48", "", netease.Track{
		ID: 3462453916, Name: "渡铃", Duration: 109500,
		Artists: []netease.Artist{{ID: 12610529, Name: "鬼面P"}, {ID: 906118, Name: "洛天依Official"}},
		Album:   netease.Album{ID: 410387599, Name: "渡铃", PicURL: "https://p2.music.126.net/97feD2NHgIpCeiBP2ceanA==/109951174300109679.jpg"},
	}, []guestScoreNote{{8, 7}, {4, 6}, {4, 4}}},
	{"周四", "0h52", "", netease.Track{
		ID: 3465977477, Name: "ON调", Duration: 181113,
		Artists: []netease.Artist{{ID: 30443363, Name: "吉他张"}, {ID: 12730273, Name: "TOYOKI"}},
		Album:   netease.Album{ID: 412179292, Name: "ON调", PicURL: "https://p2.music.126.net/2V3RFJhaBm0l4WoH_jnYUg==/109951174350198817.jpg"},
	}, []guestScoreNote{{2, 3}, {2, 4}, {2, 5}, {2, 4}, {8, 3}}},
	{"周五", "1h30", "mf", netease.Track{
		ID: 3343666266, Name: "破茧（running to the top）", Duration: 154474,
		Artists: []netease.Artist{{ID: 94827594, Name: "ONE YANG"}},
		Album:   netease.Album{ID: 359892292, Name: "破茧（钢琴版）", PicURL: "https://p2.music.126.net/fUgrhWMAjzjvKXlD2Fjx1Q==/109951172651520858.jpg"},
	}, []guestScoreNote{{0, 4}, {4, 2}, {4, 4}, {4, 6}}},
	{"周六", "2h21", "", netease.Track{
		ID: 3448795260, Name: "Gasolina (Slap House)", Duration: 133130,
		Artists: []netease.Artist{{ID: 128371066, Name: "诅咒之翼·Cursewing"}},
		Album:   netease.Album{ID: 404133120, Name: "Gasolina (Slap House)", PicURL: "https://p2.music.126.net/hXrZfdsZmQxi8GmQuutnPA==/109951174112954691.jpg"},
	}, []guestScoreNote{{12, 7}, {4, 8}}},
	{"周日", "3h05", "f", netease.Track{
		ID: 3453304463, Name: "降温", Duration: 199229,
		Artists: []netease.Artist{{ID: 33914460, Name: "Zzh"}},
		Album:   netease.Album{ID: 405816956, Name: "降温", PicURL: "https://p2.music.126.net/pbHcu5WSuWqOYOMdpkKaPg==/109951174163337450.jpg"},
	}, []guestScoreNote{{16, 9}}},
	{"今天", "1h45", "", netease.Track{
		ID: 3372052257, Name: "学功夫练武术", Duration: 98844,
		Artists: []netease.Artist{{ID: 31165554, Name: "概念黁"}},
		Album:   netease.Album{ID: 371884642, Name: "Kung Fu Jumpstyle", PicURL: "https://p2.music.126.net/KliaeKISrdtzwpIHWjcIuA==/109951173089315216.jpg"},
	}, []guestScoreNote{{4, 7}, {4, 5}, {8, 2}}},
}

const (
	guestStaffTop = 118
	guestStaffGap = 11
	guestStaffEnd = guestStaffTop + 4*guestStaffGap
)

func (a *app) rhineGuestScore(c *ui.Context, width, u float32, reveal func()) {
	ink, muted := a.pal.text, a.pal.muted
	lead := min(150*u, width*.115)
	span := (width - lead - 5*u) / float32(len(guestScoreDays))
	_, windowHeight := c.Size()
	animate := a.motion != motionOff && !c.Preferences().ReduceMotion
	ui.Column(c).Margin(46*u, 0, 0, 0).Children(func() {
		ui.Row(c.Key("heading")).AlignItems(ui.Center).Gap(24 * u).Children(func() {
			ui.Text(c, "这一周的谱子").FontSize(22*u).FontWeight(800).TextColor(ink).Padding(0, 0, 6*u, 0).
				DrawOver(func(p *ui.Painter, r ui.Rect) {
					points := [2][2]float32{{r.X + u, r.Y + r.H - 2*u}, {r.X + r.W + 3*u, r.Y + r.H - 4*u}}
					p.StrokePolyline(points[:], 3*u, loginOrange)
				})
			ui.Text(c, "11.24 — 11.30").FontSize(12.5 * u).TextColor(muted)
			ui.Text(c, "示例").FontSize(10*u).TextColor(muted).LetterSpacing(u).
				Padding(3*u, 8*u).Radius(4*u).Border(u, ink.Alpha(.2))
		})
		ui.Box(c.Key("staff")).Height(270*u).Shrink(0).Margin(6*u, 0, 0, 0).
			Draw(func(p *ui.Painter, r ui.Rect) {
				elapsed := time.Duration(10 * time.Second)
				start := &a.homeSections.guestScoreAt
				if animate && (r.Y+150*u < windowHeight-80*u || !start.IsZero()) {
					if start.IsZero() {
						*start = p.Now()
					}
					elapsed = p.Now().Sub(*start)
				}
				drawGuestScore(p, r, lead, span, u, ink, elapsed)
			}).Children(func() {
			// The bundled music font supplies the clef, rest and fermata.
			clef := min(74*u, lead*.58)
			ui.Text(c.Key("clef"), "𝄞").Absolute().Left(2 * u).Top(140*u - clef*.78).
				Font("Noto Music").FontSize(clef).LineHeight(1).TextColor(ink)
			ui.Column(c.Key("total")).Absolute().Left(min(70*u, lead*.51)).Top(116 * u).
				AlignItems(ui.Start).Gap(0).Children(func() {
				ui.Text(c, "12").FontSize(24 * u).LineHeight(1).FontWeight(800).TextColor(ink)
				ui.Text(c, "36").FontSize(24 * u).LineHeight(1).FontWeight(800).TextColor(ink)
				ui.Text(c, "12H36M").Margin(9*u, 0, 0, 0).Font("Consolas").FontSize(9 * u).LetterSpacing(u).TextColor(muted)
			})
			for i, day := range guestScoreDays {
				x := lead + float32(i)*span
				dayInk := muted
				if i == len(guestScoreDays)-1 {
					dayInk = ink
				}
				ui.Box(c.Key(i)).Absolute().Left(x).Top(0).Size(span, 270*u).Children(func() {
					dayLeft, dayTop := 10*u, 91*u
					if i == 2 {
						dayTop = 79 * u // Clear the rising beam in the Thursday bar.
					}
					if i == 5 {
						dayLeft = span * .57
					}
					ui.Text(c, day.day).Absolute().Left(dayLeft).Top(dayTop).FontSize(12 * u).TextColor(dayInk)
					ui.Text(c, day.duration).Absolute().Left(0).Right(0).Top(209 * u).Font("Consolas").
						FontSize(11 * u).TextColor(muted).TextAlign(ui.Center)
					a.guestScoreSong(c.Key("song"), i, day.track, span, u, ink)
					if day.dynamic != "" {
						ui.Text(c, day.dynamic).Absolute().Left(16 * u).Top(guestStaffEnd*u + 11*u).Font("Georgia").
							Italic().FontSize(17 * u).FontWeight(700).TextColor(ink)
					}
					if i == 3 {
						ui.Text(c, "𝄽").Absolute().Left(scoreSampleNoteX(span, u, 0, 0) - 5*u).Top(106 * u).
							Font("Noto Music").FontSize(32 * u).LineHeight(1).TextColor(ink)
					}
					if i == 5 {
						ui.Row(c.Key("longest")).Absolute().Left(0).Right(0).Top(31 * u).
							AlignItems(ui.Center).Justify(ui.Center).Gap(4 * u).Rotate(-2).Children(func() {
							ui.Icon(c, scoreSpark).Size(11*u, 11*u).TextColor(homeOrange)
							ui.Text(c, "最长").Font("Long Cang").FontSize(20 * u).TextColor(muted)
							ui.Text(c, day.duration).Font("Caveat").FontSize(22 * u).FontWeight(600).TextColor(muted)
						})
						ui.Text(c, "𝄐").Absolute().Left(scoreSampleNoteX(span, u, 0, 16) - 8*u).Top(78 * u).
							Font("Noto Music").FontSize(25 * u).LineHeight(1).TextColor(ink)
					}
				})
			}
		})
		ui.Row(c.Key("footer")).Gap(12 * u).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "这是示例数据。登录后按你每天的播放记录生成。").
				Font("Long Cang").FontSize(17 * u).TextColor(muted).Rotate(-.7)
			link := ui.ButtonBase(c.Key("login")).Label("登录").FocusRing(false).Padding(4*u, 3*u)
			link.Children(func() { ui.Text(c, "登录").FontSize(14 * u).FontWeight(600).TextColor(ink) })
			a.scoreLinkCircle(c, link, .72*u, 8*u)
			if link.Clicked() {
				reveal()
			}
			ui.Box(c).Grow(1)
			ui.Text(c, "一拍约一小时，一小节一天").FontSize(11 * u).TextColor(muted)
		})
	})
}

func (a *app) guestScoreSong(c *ui.Context, day int, track netease.Track, span, u float32, ink ui.Color) {
	top, angle, size, weight := float32(231), float32(0), 13.5*u, 600
	family := ""
	if day == 0 || day == 2 || day == 5 {
		family, _ = scoreHand(track.Name)
		top, angle, size = 57, -2.5, min(22*u, span/5.5)
		if day == 2 {
			top, angle, weight = 39, -3.2, 400
		} else if day == 5 {
			top, angle, weight, ink = 225, -2, 400, homeOrange
		} else {
			textWidth := homeTextWidth(c, ui.Span{Text: track.Name, Font: family, Size: size, Weight: weight})
			if textWidth > span-12*u {
				top = 51
				size *= (span - 12*u) / textWidth
			}
		}
	} else if span >= 145 {
		textWidth := homeTextWidth(c, ui.Span{Text: track.Name, Size: size, Weight: weight})
		size = max(11.5*u, min(size, size*(span-9*u)/textWidth))
	}

	ui.Row(c).Absolute().Left(0).Right(0).Top(top*u - 2*u).Justify(ui.Center).Children(func() {
		link := ui.ButtonBase(c.Key("play")).Label("播放 "+track.Name).FocusRing(false).
			MaxWidth(span-4*u).Padding(2*u, 3*u).Rotate(angle)
		hot := link.Hovered() || link.FocusVisible()
		if hot {
			ink = homeOrange
		}
		link.Children(func() {
			name := ui.Text(c, track.Name).Font(family).FontSize(size).FontWeight(weight).
				TextColor(ink).TextAlign(ui.Center).MaxLines(2).LineHeight(1.18).MinWidth(0).Shrink(1)
			if !hot && day == 0 {
				name.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Icon(scoreWaveIcon, iconRect(p, ui.Rect{X: r.X, Y: r.Y + r.H - 2*u, W: r.W, H: 7 * u}), ink.Alpha(.45))
				})
			} else if !hot && day == 5 {
				scoreUnderline(name, u, ink.Alpha(.68))
			}
		})
		a.scoreLinkCircle(c, link, .6*u, 3*u)
		if link.Clicked() {
			a.pl.PlayQueue([]netease.Track{track}, 0)
		}
	})
}

// Score positions use quarters divided into four ticks, matching the demo melody.
func scoreSampleNoteX(span, u, beat float32, value int) float32 {
	pad := min(30*u, span*.15)
	x := pad + (span-2*pad)*beat/16
	if value != 2 {
		x += 6 * u
	}
	return x
}

func drawGuestScore(p *ui.Painter, r ui.Rect, lead, span, u float32, ink ui.Color, elapsed time.Duration) {
	line := func(x, y, x2, y2, thickness float32, color ui.Color) {
		points := [2][2]float32{{r.X + x, r.Y + y*u}, {r.X + x2, r.Y + y2*u}}
		p.StrokePolyline(points[:], thickness*u, color)
	}
	soft := ink.Alpha(.22)
	end := lead + float32(len(guestScoreDays))*span
	for i := range 5 {
		y := float32(guestStaffTop + i*guestStaffGap)
		line(0, y, end, y, 1, soft)
	}
	line(end-11*u, guestStaffTop, end-11*u, guestStaffEnd, 1, soft)
	line(end-3*u, guestStaffTop, end-3*u, guestStaffEnd, 5, ink)

	noteIndex := 0
	var curve ui.Path
	for i, day := range guestScoreDays {
		x := lead + float32(i)*span
		if i > 0 {
			line(x, guestStaffTop, x, guestStaffEnd, 1, soft)
		}
		var beat, beamX, beamY, beamDirection float32
		for n, note := range day.notes {
			nx := x + scoreSampleNoteX(span, u, beat, note.value)
			beat += float32(note.value)
			if note.value == 0 {
				beat += 4
				noteIndex++
				continue
			}
			t := (elapsed - 300*time.Millisecond - time.Duration(noteIndex)*90*time.Millisecond).Seconds() / .5
			if t < 0 {
				p.After(time.Duration(-t * float64(500*time.Millisecond)))
			} else if t < 1 {
				p.AnimationFrameRate(60)
			}
			noteIndex++
			amount := guestScoreEase(float32(max(0, min(1, t))))
			ny := float32(guestStaffEnd) - float32(note.pitch)*guestStaffGap/2 - 8*(1-amount)
			color := ink.Alpha(amount)
			paintScoreNoteHead(p, &curve, r.X+nx, r.Y+ny*u, u, note.value, color)
			if note.value == 16 {
				continue
			}
			dir := float32(1)
			if note.pitch >= 4 {
				dir = -1
			}
			if note.value == 2 {
				if beamDirection != 0 {
					dir = beamDirection
				} else if n+1 < len(day.notes) && day.notes[n+1].value == 2 {
					dir = 1
					if note.pitch+day.notes[n+1].pitch >= 8 {
						dir = -1
					}
				}
			}
			sx, sy := nx+dir*5.1*u, ny-dir*36
			line(sx, ny, sx, sy, 1.6, color)
			if note.value == 2 {
				if beamDirection != 0 {
					line(beamX, beamY, sx, sy, 3.8, color)
					beamDirection = 0
				} else {
					beamX, beamY, beamDirection = sx, sy, dir
				}
			} else if note.value == 12 {
				p.Fill(ui.Rect{X: r.X + nx + 11*u, Y: r.Y + (ny-3)*u, W: 4 * u, H: 4 * u}, color, 2*u)
			}
		}
		switch i {
		case 2:
			left, right := x+span*.18, x+span*.64
			curve.Reset().MoveTo(r.X+left, r.Y+guestStaffEnd*u).
				QuadTo(r.X+(left+right)/2, r.Y+(guestStaffEnd+22)*u, r.X+right, r.Y+guestStaffEnd*u)
			p.StrokePath(&curve, 1.35*u, ink)
		case 4, 6:
			left, right, mid := x+span*.12, x+span*.84, float32(187)
			if i == 6 {
				left, right = right, left
			}
			line(left, mid, right, mid-6, 1, ink.Alpha(.6))
			line(left, mid, right, mid+6, 1, ink.Alpha(.6))
		case 5:
			left, right := x+10*u, x+span-10*u
			bracket := ink.Alpha(.45)
			middle := (left + right) / 2
			curve.Reset().MoveTo(r.X+left, r.Y+72*u).LineTo(r.X+left, r.Y+67*u).
				QuadTo(r.X+(left+middle)/2, r.Y+65*u, r.X+middle, r.Y+67*u).
				QuadTo(r.X+(middle+right)/2, r.Y+68.5*u, r.X+right, r.Y+66.5*u).
				LineTo(r.X+right, r.Y+72*u)
			p.StrokePath(&curve, 1.1*u, bracket)
		}
	}
}

var guestScoreEase = ui.CubicBezier(.22, 1, .36, 1)
