package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	sideTicketLeft      = 12
	sideTicketWidth     = 48
	sideTicketHeight    = 40
	sideTicketRetract   = 200 * time.Millisecond
	sideTicketStampTime = 500 * time.Millisecond
	sideTicketBreathLag = 80 * time.Millisecond
	sideMastLiftTime    = 460 * time.Millisecond
	sideMastOpenTime    = 1200 * time.Millisecond
	sideMastCloseTime   = sideMastLiftTime + sideTicketStampTime
)

var (
	sideTicketEase   = ui.CubicBezier(.22, .8, .24, 1)
	sideTicketSpring = ui.CubicBezier(.3, 1.4, .5, 1)
	sideDateEase     = ui.CubicBezier(.4, 0, .2, 1)
)

type sideTicketPose struct {
	tail, lift, line, dateClip, dateAlpha, issueAlpha, issueX float32
	letters                                                   [4]float32
	dotScale, dotAlpha                                        float32
}

type sideTicketState struct {
	ready, expanded bool
	at, playingAt   time.Time
	from            sideTicketPose
	letters         [5]*ui.TextLayout
	widths          [5]float32
}

func sideTicketRest(expanded bool) sideTicketPose {
	pose := sideTicketPose{dotScale: 1, dotAlpha: 1, issueX: -8}
	if expanded {
		pose.tail, pose.lift, pose.line, pose.dateClip, pose.dateAlpha = 1, 1, 1, 1, 1
		pose.issueAlpha, pose.issueX = 1, 0
		pose.letters = [4]float32{1, 1, 1, 1}
	}
	return pose
}

func (s *sideTicketState) update(now time.Time, expanded, instant bool) (sideTicketPose, bool) {
	if !s.ready || instant {
		s.ready, s.expanded, s.at = true, expanded, time.Time{}
		return sideTicketRest(expanded), false
	}
	if expanded != s.expanded {
		s.from, _ = s.pose(now)
		s.expanded, s.at = expanded, now
	}
	return s.pose(now)
}

func (s *sideTicketState) stampDelay() time.Duration {
	if s.expanded {
		return 620 * time.Millisecond
	}
	return sideMastLiftTime
}

func (s *sideTicketState) pose(now time.Time) (sideTicketPose, bool) {
	elapsed := now.Sub(s.at)
	duration := sideMastCloseTime
	if s.expanded {
		duration = sideMastOpenTime
	}
	if s.at.IsZero() || elapsed >= duration {
		return sideTicketRest(s.expanded), false
	}
	from := s.from
	var pose sideTicketPose
	lift := sideTicketEase(sideFraction(elapsed, 0, sideMastLiftTime))
	if s.expanded {
		pose.lift, pose.tail = lerp(from.lift, 1, lift), lerp(from.tail, 1, lift)
		for i := range pose.letters {
			pose.letters[i] = lerp(from.letters[i], 1, sideFraction(elapsed, (140+80*time.Duration(i))*time.Millisecond, 200*time.Millisecond))
		}
		pose.line = lerp(from.line, 1, sideTicketEase(sideFraction(elapsed, 480*time.Millisecond, 360*time.Millisecond)))
		pose.dateClip = lerp(from.dateClip, 1, sideDateEase(sideFraction(elapsed, 620*time.Millisecond, 550*time.Millisecond)))
		pose.dateAlpha = lerp(from.dateAlpha, 1, sideFraction(elapsed, 620*time.Millisecond, 200*time.Millisecond))
		pose.issueX = lerp(from.issueX, 0, sideTicketSpring(sideFraction(elapsed, 700*time.Millisecond, 500*time.Millisecond)))
		pose.issueAlpha = lerp(from.issueAlpha, 1, sideFraction(elapsed, 720*time.Millisecond, 300*time.Millisecond))
	} else {
		fade := 1 - sideFraction(elapsed, 0, 120*time.Millisecond)
		tail := 1 - sideTicketEase(sideFraction(elapsed, 0, sideTicketRetract))
		pose.lift, pose.tail = from.lift*(1-lift), from.tail*tail
		pose.line, pose.dateClip, pose.dateAlpha = from.line*fade, from.dateClip*fade, from.dateAlpha*fade
		pose.issueAlpha = from.issueAlpha * fade
		pose.issueX = lerp(from.issueX, -8, 1-tail)
		for i := range pose.letters {
			pose.letters[i] = from.letters[i] * tail
		}
	}
	delay := s.stampDelay()
	if elapsed >= delay {
		stamp := sideFraction(elapsed, delay, sideTicketStampTime)
		if stamp < .55 {
			k := sideTicketSpring(stamp / .55)
			pose.dotScale, pose.dotAlpha = lerp(2.4, .8, k), clamp01(k)
		} else {
			pose.dotScale, pose.dotAlpha = lerp(.8, 1, sideTicketSpring((stamp-.55)/.45)), 1
		}
	}
	return pose, true
}

func (s *sideTicketState) frame(c *ui.Context, expanded, reduce bool) (sideTicketPose, bool) {
	pose, active := s.update(c.Now(), expanded, reduce)
	if active {
		c.AnimationFrame()
	}
	return pose, !reduce && !active
}

func (a *app) sideBrand(c *ui.Context, expanded, reduce bool) (bool, bool) {
	title := "展开"
	switch {
	case a.settings.SidebarPinned:
		title = "取消固定"
	case a.collectionSide.open:
		title = "固定侧栏"
	}
	b := ui.ButtonBase(c.Key("sidebar-brand")).Height(sideTicketHeight).Shrink(0).Label(title).
		Tooltip(title + " · Ctrl+B")
	pose, breathe := a.collectionSide.ticket.frame(c, expanded, reduce)
	b.Children(func() { a.sideTicket(c, sideTicketLeft, pose, breathe) })
	return b.Clicked(), b.RightClicked()
}

func sideMastDate(now time.Time) string {
	return fmt.Sprintf("%d 月 %d 日 · 星期%c", now.Month(), now.Day(), []rune("日一二三四五六")[now.Weekday()])
}

func (a *app) sideTicket(c *ui.Context, left float32, pose sideTicketPose, animate bool) {
	a.loadRadarFont()
	s := &a.collectionSide.ticket
	if s.letters[0] == nil {
		font := ui.Font{Family: "Rhine Radar Serif, Georgia", Size: 40}
		for i, letter := range "Rhine" {
			s.letters[i] = ui.ShapeText(string(letter), font, 0)
			s.widths[i], _ = s.letters[i].Size()
		}
	}
	scale := lerp(.75, 1, pose.lift)
	tailWidth := pose.tail * (s.widths[1] + s.widths[2] + s.widths[3] + s.widths[4])
	start := lerp((sideTicketWidth-s.widths[0]*.75-7.5)/2, 19-sideTicketLeft, pose.lift)
	dotSize := lerp(5.5, 7, pose.lift)
	end := start + (s.widths[0]+tailWidth)*scale
	ink := a.sideInk()
	playing := a.pl.Playing() && !a.pl.Loading()
	if playing && s.playingAt.IsZero() {
		s.playingAt = c.Now()
	} else if !playing {
		s.playingAt = time.Time{}
	}
	breatheAt := s.playingAt
	if readyAt := s.at.Add(s.stampDelay() + sideTicketStampTime + sideTicketBreathLag); readyAt.After(breatheAt) {
		breatheAt = readyAt
	}
	breathe := animate && playing
	letters, widths := s.letters, s.widths
	ui.Box(c.Key("sidebar-ticket")).Absolute().Left(left).Top(0).Size(end+dotSize+4, sideTicketHeight).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			x, center := r.X+start, r.Y+r.H/2-9*pose.lift
			p.Transform(ui.Scaling(scale, scale), x, center, func() {
				_, h := letters[0].Size()
				y := center - h/2 + 2
				p.TextLayout(letters[0], x, y, ink)
				x += widths[0]
				if tailWidth > 0 {
					p.Clip(ui.Rect{X: x, Y: center - h/2, W: tailWidth + 2, H: h + 4}, 0, func() {
						for i, reveal := range pose.letters {
							glyph := i + 1
							if reveal > 0 {
								p.Clip(ui.Rect{X: x, Y: center - h/2, W: (widths[glyph] + 2) * reveal, H: h + 4}, 0, func() {
									p.TextLayout(letters[glyph], x, y, ink)
								})
							}
							x += widths[glyph]
						}
					})
				}
			})
			if pose.dotAlpha <= 0 {
				return
			}
			pulse := float32(0)
			if breathe {
				p.AnimationFrameRate(30)
				pulse = sideTicketPulse(p.Now().Sub(breatheAt))
			}
			d := dotSize * pose.dotScale * (1 + .16*pulse)
			cx, cy := r.X+end+2+dotSize/2, r.Y+lerp(28, 20.5, pose.lift)
			if glow := d/2 + 5*pulse; pulse > 0 {
				p.Fill(ui.Rect{X: cx - glow, Y: cy - glow, W: 2 * glow, H: 2 * glow}, sideOrange.Alpha(.15*pulse), glow)
			}
			p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, sideOrange.Alpha(pose.dotAlpha), d/2)
		}).Children(func() {
		if pose.line <= 0 && pose.issueAlpha <= 0 && pose.dateAlpha <= 0 {
			return
		}
		now := c.Now()
		year, month, day := now.Date()
		c.After(time.Date(year, month, day+1, 0, 0, 0, 0, now.Location()).Sub(now))
		if pose.issueAlpha > 0 {
			ui.Textf(c, "Nº%d", dailyIssue(now)).Absolute().Top(-1 - 9*pose.lift).
				Left(end + dotSize + 9 + pose.issueX).Font(homeFigureFont).FontSize(9).FontWeight(600).
				LetterSpacing(.54).TextColor(ui.Hex("#9C9DA6")).Opacity(pose.issueAlpha).SingleLine().PassThrough()
		}
		x, top := start+2, 40-9*pose.lift
		if pose.line > 0 {
			ui.Box(c.Key("mast-orange-rule")).Absolute().Left(x).Top(top+7).Size(14*pose.line, 1).Background(sideOrange).PassThrough()
		}
		if pose.dateAlpha > 0 {
			font := a.sideFont(c)
			date := sideMastDate(now)
			layout := ui.ShapeText(date, ui.Font{Family: font, Size: 12}, 0)
			width, _ := layout.Size()
			color := ui.Hex("#4A4B53")
			if a.pal.dark {
				color = ink.Alpha(.8)
			}
			ui.Box(c.Key("mast-date-reveal")).Absolute().Left(x + 22).Top(top).Width((width + 2) * pose.dateClip).Height(18).
				Clip().PassThrough().Opacity(pose.dateAlpha).Children(func() {
				ui.Text(c, date).Absolute().Left(0).Top(0).Width(width + 2).Font(font).FontSize(12).TextColor(color).SingleLine().PassThrough()
			})
		}
	})
}

func sideTicketPulse(elapsed time.Duration) float32 {
	return .5 - .5*float32(math.Cos(2*math.Pi*float64(max(0, elapsed)%(1900*time.Millisecond))/float64(1900*time.Millisecond)))
}

var sideFooterEase = ui.CubicBezier(.25, .1, .25, 1)
var sideFooterPunchSpring = ui.CubicBezier(.3, 1.5, .5, 1)

func sideFooterTween(el ui.Element, key string, target float32, reduced bool, anim ui.Animation) float32 {
	if reduced {
		return el.Jump(key, target)
	}
	return el.AnimateTo(key, target, anim)
}

func (a *app) sideFooter(c *ui.Context, m sideMetrics, wx sideWeatherPose) bool {
	pinned := a.settings.SidebarPinned
	expanded := pinned || a.collectionSide.open
	ink, muted := ui.Hex("#17181C"), ui.Hex("#9C9DA6")
	if a.pal.dark {
		ink = a.sideInk()
	}
	var clicked bool
	footer := ui.Box(c.Key("sidebar-footer")).Height(sideFoot).Shrink(0)
	line := sideFooterTween(footer, "rule", b2f(expanded), m.reduce, ui.Animation{Duration: 440 * time.Millisecond, Ease: sideTicketEase})
	perfDelay := time.Duration(0)
	if expanded {
		perfDelay = 50 * time.Millisecond
	}
	perf := sideFooterTween(footer, "perforation", b2f(expanded), m.reduce, ui.Animation{
		Duration: 400 * time.Millisecond, Delay: perfDelay, Ease: sideTicketEase,
	})
	footer.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + 18, Y: r.Y, W: lerp(sideNarrow, m.wide, line) - 36, H: 1}, ink.Alpha(.1), 0)
		if perf > 0 {
			p.Clip(ui.Rect{X: r.X + 71, Y: r.Y + 39 - 27*perf, W: 2, H: 54 * perf}, 0, func() {
				for y := float32(14); y <= sideFoot-12; y += 4 {
					p.Fill(ui.Rect{X: r.X + 71.25, Y: r.Y + y - .75, W: 1.5, H: 1.5}, ink.Alpha(.28), .75)
				}
			})
		}
	}).Children(func() {
		button := ui.ButtonBase(c.Key("hold")).Absolute().Top(0).Left(0).Size(sideNarrow, sideFoot).
			Label("HOLD · 固定侧栏").Role(ui.RoleSwitch).Checked(pinned).Cursor(ui.CursorPointer)
		hot := button.Hovered() || button.FocusVisible()
		outline := sideFooterTween(button, "outline", lerp(.34, .6, b2f(hot)), m.reduce,
			ui.Animation{Duration: 300 * time.Millisecond, Ease: sideFooterEase})
		hint := sideFooterTween(button, "hint", .8*b2f(hot), m.reduce, ui.Animation{Duration: 200 * time.Millisecond, Ease: sideFooterEase})
		// Center the two visible rows at rest, and make room for the shortcut on hover.
		yOffset := 3.5 * (1 - hint/.8)
		fillMotion := ui.Animation{Duration: 200 * time.Millisecond, Ease: sideTicketEase}
		if pinned {
			fillMotion = ui.Animation{Duration: 450 * time.Millisecond, Ease: sideFooterPunchSpring}
		}
		fill := sideFooterTween(button, "fill", b2f(pinned), m.reduce, fillMotion)
		punch := sideFooterTween(button, "punch", b2f(pinned), m.reduce || !pinned,
			ui.Animation{Duration: 450 * time.Millisecond, Ease: ui.Linear})
		scale := lerp(1, .82, sideTicketEase(clamp01(punch/.3)))
		if punch > .3 {
			scale = lerp(.82, 1, sideTicketEase((punch-.3)/.7))
		}
		button.Draw(func(p *ui.Painter, r ui.Rect) {
			radius := 6 * scale
			y := r.Y + 27 + yOffset
			hole := ui.Rect{X: r.X + 36 - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}
			p.Stroke(hole, ink.Alpha(outline), radius, 1.1*scale)
			if fill > 0 {
				p.Clip(hole, radius, func() {
					k := radius * fill
					p.Fill(ui.Rect{X: r.X + 36 - k, Y: y - k, W: 2 * k, H: 2 * k}, ink, k)
				})
			}
		})
		button.Children(func() {
			labelColor := muted
			if pinned {
				labelColor = ink
			}
			if !m.reduce {
				labelColor = button.AnimateColor("hold-ink", labelColor, ui.Animation{Duration: 300 * time.Millisecond, Ease: sideFooterEase})
			}
			ui.Text(c, "HOLD").Absolute().Top(43 + yOffset).Left(1.26).Right(0).TextAlign(ui.Center).
				Font(sideFooterMono).FontSize(7).LineHeight(1).FontWeight(600).LetterSpacing(1.26).
				TextColor(labelColor).SingleLine().PassThrough()
			if hint > 0 {
				ui.Text(c, "CTRL B").Absolute().Top(54).Left(.72).Right(0).TextAlign(ui.Center).
					Font(sideFooterMono).FontSize(6).LineHeight(1).FontWeight(600).LetterSpacing(.72).
					TextColor(labelColor).Opacity(hint).SingleLine().PassThrough()
			}
		})
		clicked = button.Clicked()
		a.sideWeatherFooter(c, footer, m, wx.report, expanded, ink, muted)
	})
	return clicked
}
