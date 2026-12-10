package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	cinemaStageW = islandOpenW - 2*cinemaPadX - cinemaLyricInset
	cinemaStageY = cinemaPadTop + cinemaTopH
	cinemaStageH = cinemaStaveY - cinemaStageY
)

const cinemaCopyFeedback = 1100 * time.Millisecond

type cinemaToolState struct {
	copiedUntil time.Time
}

const (
	cinemaToolsY   = 12
	cinemaToolsH   = 34
	cinemaToolSize = 32
	cinemaToolGap  = 6
)

func (n *notch) cinemaToolsWidth() float32 {
	if n.a.mini.present() {
		return 3*cinemaToolSize + 2*cinemaToolGap
	}
	return 2*cinemaToolSize + cinemaToolGap
}

func (n *notch) cinemaActions(c *ui.Context, tr *netease.Track, ink palette, enabled bool) {
	s := &n.island.tools
	ui.Row(c).Absolute().Right(cinemaPadX).Top(cinemaToolsY).Size(n.cinemaToolsWidth(), cinemaToolsH).
		Gap(cinemaToolGap).AlignItems(ui.Center).Children(func() {
		link := songLinkAction(tr, func(err error) {
			if err != nil {
				c.Announce("复制链接失败")
				s.copiedUntil = time.Time{}
			} else {
				s.copiedUntil = c.Now().Add(cinemaCopyFeedback)
				c.Announce("已复制链接")
			}
		})
		canCopy := enabled && tr != nil
		copyButton := ui.ButtonBase(c.Key("copy-link")).Size(cinemaToolSize, cinemaToolSize).Center().
			FocusRing(false).Label(link.label).Disabled(!canCopy).Cursor(ui.CursorPointer)
		col := ink.text.Alpha(.86)
		switch {
		case !canCopy:
			col = ink.text.Alpha(.32)
		case copyButton.Pressed():
			col = ink.text.Alpha(.66)
		case copyButton.Hovered() || copyButton.FocusVisible():
			col = ink.text
		}
		if canCopy && copyButton.Clicked() {
			link.do()
		}
		if remaining := s.copiedUntil.Sub(c.Now()); canCopy && remaining > 0 {
			c.After(remaining)
			col = islandAccent
		}
		col = copyButton.AnimateColor("copy-ink", col, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
		copyButton.Children(func() { ui.Icon(c, link.icon).Size(17, 17).TextColor(col) })

		locked := n.a.settings.NotchPinOpen
		icon, label := iconUnlock, "锁定展开"
		if locked {
			icon, label = iconLock, "解锁展开"
		}
		ui.Box(c.Key("lock-slot")).Size(cinemaToolSize, cinemaToolSize).Center().Children(func() {
			lock := iconButton(c.Key("lock"), icon, 14, ink.text.Alpha(.86), label).
				Size(26, 26).FocusRing(false).Disabled(!enabled).Cursor(ui.CursorPointer)
			if lock.Clicked() {
				n.setIslandPinOpen(!locked)
			}
		})
		if n.a.mini.present() {
			ui.Box(c.Key("main-window-slot")).Size(cinemaToolSize, cinemaToolSize).Center().Children(func() {
				back := iconButton(c.Key("main-window"), iconMiniWin, 17, ink.text.Alpha(.86), "返回主窗口").
					Size(26, 26).FocusRing(false).Disabled(!enabled).Cursor(ui.CursorPointer)
				if back.Clicked() {
					n.a.post(n.a.closeMini)
				}
			})
		}
	})
}

func (n *notch) cinemaVolume(c *ui.Context, speaker ui.Element, ink palette) {
	a := n.a
	open := &n.island.volumeOpen
	if speaker.Clicked() {
		*open = !*open
	}
	speaker.HandleInput(a.scrollVolume)
	ui.PopoverBase(c.Key("volume-panel"), speaker, open, func(panel ui.Element) {
		pop := popoverColors(ink.dark)
		// Keep the panel above the stave, inside the existing rounded HWND.
		panel.AttachTo(speaker, ui.AnchorTopEnd, ui.AnchorBottomEnd).Margin(0, 0, cinemaStaveH+8, 0).
			Row().Size(160, 36).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			Radius(12).Background(pop.fill).Border(.75, pop.edge).HandleInput(a.scrollVolume)
		const knob = 10
		bar := ui.SliderBase(c.Key("volume-slider"), &a.volume, 0, 1).Grow(1).Height(30).PaddingX(knob / 2).
			Step(.01).Label("调节音量").Cursor(ui.CursorPointer)
		if bar.Changed() {
			a.applyUserVolume()
		}
		v := float32(a.volume)
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			x, cy, w := r.X+knob/2, r.Y+r.H/2, r.W-knob
			p.Fill(ui.Rect{X: x, Y: cy - 2, W: w, H: 4}, pop.track, 2)
			if v > 0 {
				p.Fill(ui.Rect{X: x, Y: cy - 2, W: w * v, H: 4}, islandAccent, 2)
			}
			p.Fill(ui.Rect{X: x + w*v - knob/2, Y: cy - knob/2, W: knob, H: knob}, pop.knob, knob/2)
		})
		ui.Textf(c.Key("volume-percent"), "%d%%", int(a.volume*100+.5)).Width(34).
			FontSize(11).FontFeatures("tnum").TextAlign(ui.End).TextColor(ink.text.Alpha(.78))
	})
}

func (n *notch) cinemaStage(c *ui.Context, tr *netease.Track, title, artist string, ink palette, enabled bool) {
	a := n.a
	var cm *netease.Comment
	if enabled && tr != nil {
		// The Island can be the only open window. Prime the same cache as
		// Now Playing, outside the painter and only while the stage is shown.
		a.commentsFor(tr)
		lines, loaded := a.shownLyrics()
		cm = a.playbackHotComment(c, tr, lines, loaded)
	}
	wrap := ui.Box(c).Absolute().Left(cinemaPadX+cinemaLyricInset).Top(cinemaStageY).Size(cinemaStageW, cinemaStageH).Clip()
	type shownComment struct {
		track int64
		card  *netease.Comment
	}
	last := ui.Local(wrap, "last-comment", func() shownComment { return shownComment{} })
	if tr == nil || last.track != tr.ID {
		*last = shownComment{}
	}
	if cm != nil {
		*last = shownComment{tr.ID, cm}
	}
	motion := !a.settings.PowerSaver && a.motion != motionOff
	wrap.Children(func() {
		for _, hot := range []bool{false, true} {
			k := c.Key(hot)
			el := ui.Box(k).Absolute().Fill()
			current := (cm != nil) == hot
			alpha := b2f(current)
			if motion {
				anim := ui.Animation{Duration: 115 * time.Millisecond, Ease: ui.EaseOut}
				if current {
					anim.Duration, anim.Delay = 175*time.Millisecond, 82*time.Millisecond
				}
				alpha = el.AnimateTo("show", alpha, anim)
			} else {
				el.Jump("show", alpha)
			}
			if alpha <= .002 || hot && last.card == nil {
				el.PassThrough()
				continue
			}
			if !current || !enabled {
				el.Disabled(true).PassThrough()
			}
			el.Opacity(alpha).Children(func() {
				if hot {
					n.cinemaHotCard(k, last.card, ink, enabled && current, motion)
				} else {
					n.islandCinemaLyricView(k, title, artist, ink, current && enabled)
				}
			})
		}
	})
}

func (n *notch) cinemaHotCard(c *ui.Context, cm *netease.Comment, ink palette, active, motion bool) {
	a := n.a
	card := ui.ButtonBase(c.Key("hot-card")).Absolute().Top(4).Left(2).Size(cinemaStageW-4, cinemaStageH-8).
		Column().AlignItems(ui.Stretch).Justify(ui.SpaceBetween).Padding(8, 10).Radius(14).FocusRing(false).Label("查看评论").Disabled(!active)
	if card.Hovered() {
		card.Background(ink.text.Alpha(.09))
	}
	if motion {
		// As in Now Playing, let a new comment settle in without moving the card.
		seen := ui.Local(card, "comment", func() int64 { return cm.ID })
		if *seen != cm.ID {
			*seen = cm.ID
			card.Jump("in", 0)
		}
		in := card.AnimateTo("in", 1, ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut})
		card.Opacity(in).Translate(0, 6*(1-in))
	}
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).TextColor(ink.text.Alpha(.62)).Children(func() {
			ui.Icon(c, iconComment).Size(13, 13)
			ui.Text(c, "热评").FontSize(11.5).FontWeight(650).LetterSpacing(.4)
		})
		ui.Text(c, strings.Join(strings.Fields(cm.Content), " ")).FontSize(15).FontWeight(600).MaxLines(2).Shrink(0).TextColor(ink.text)
		ui.Row(c).Height(18).Gap(6).AlignItems(ui.Center).TextColor(ink.text.Alpha(.68)).Children(func() {
			a.avatar(c, cm.User.AvatarURL, 18, ink.text.Alpha(.10))
			ui.Text(c, cm.User.Nickname).FontSize(11.5).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if cm.LikedCount > 0 {
				ui.Icon(c, iconThumb).Size(12, 12)
				ui.Text(c, count(cm.LikedCount)).FontSize(11).FontFeatures("tnum")
			}
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
		a.openNpComments()
		a.showMain()
		a.redraw()
	}
}
