package app

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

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
	copiedUntil  time.Time
	comments     bool
	commentIndex int
}

const (
	cinemaToolsY   = 12 // link and lock keep their pre-lyric-stage coordinates
	cinemaToolsH   = 34
	cinemaToolSize = 32
	cinemaToolGap  = 6
	cinemaToolsW   = 2*cinemaToolSize + cinemaToolGap
)

func (n *notch) cinemaActions(c *ui.Context, tr *netease.Track, ink palette, enabled bool) {
	s := &n.island.tools
	// Anchor both tools to the right edge so moving comments to the transport
	// row doesn't shift the copy link or the trailing control.
	ui.Row(c).Absolute().Right(cinemaPadX).Top(cinemaToolsY).Size(cinemaToolsW, cinemaToolsH).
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
	s := &n.island.tools
	on := s.comments && tr != nil
	wrap := ui.Box(c).Absolute().Left(cinemaPadX+cinemaLyricInset).Top(cinemaStageY).Size(cinemaStageW, cinemaStageH).Clip()
	// Fade the old center content before the new one comes into focus. The
	// backdrop, progress strip and transport controls stay in place.
	wrap.Children(func() {
		for _, hot := range []bool{false, true} {
			k := c.Key(hot)
			el := ui.Box(k).Absolute().Fill()
			current := on == hot
			anim := ui.Animation{Duration: 115 * time.Millisecond, Ease: ui.EaseOut}
			if current {
				anim.Duration = 175 * time.Millisecond
				anim.Delay = 82 * time.Millisecond
			}
			alpha := el.AnimateTo("show", b2f(current), anim)
			if alpha <= .002 {
				el.PassThrough()
				continue
			}
			if !current || !enabled {
				el.Disabled(true).PassThrough()
			}
			if alpha < .998 {
				el.Opacity(alpha).Blur(4 * (1 - alpha))
			}
			el.Children(func() {
				if hot && tr != nil {
					n.cinemaHotCard(k, tr, ink, enabled && current)
				} else if !hot {
					n.islandCinemaLyricView(k, title, artist, ink, current)
				}
			})
		}
	})
}

func (n *notch) cinemaHotCard(c *ui.Context, tr *netease.Track, ink palette, active bool) {
	a, s := n.a, &n.island.tools
	cs := &a.comments
	if active {
		cs = a.commentsFor(tr)
	}
	var comments []*netease.Comment
	if cs.track == tr.ID {
		for i := range cs.hot {
			cm := &cs.hot[i]
			if text := strings.TrimSpace(cm.Content); text != "" && utf8.RuneCountInString(text) <= quietRunes {
				comments = append(comments, cm)
			}
		}
	}
	if len(comments) == 0 {
		text := "暂无热评"
		switch {
		case cs.loading:
			text = "正在加载热评…"
		case cs.err != "":
			text = cs.err
		}
		ui.Box(c).Fill().Center().Children(func() { ui.Text(c, text).FontSize(13).TextColor(ink.text.Alpha(.60)) })
		return
	}
	i := s.commentIndex % len(comments)
	cm := comments[i]
	card := ui.ButtonBase(c.Key("hot-card")).Absolute().Top(4).Left(2).Size(cinemaStageW-4, cinemaStageH-8).
		Column().AlignItems(ui.Stretch).Justify(ui.SpaceBetween).Padding(7, 10).Radius(14).FocusRing(false).Label("下一条热评").Disabled(!active || len(comments) == 1)
	bg := ink.text.Alpha(.07)
	if card.Hovered() {
		bg = ink.text.Alpha(.12)
	}
	card.Background(bg)
	// As in the Now Playing interlude, the new comment rises into place.
	seen := ui.Local(card, "comment", func() int64 { return cm.ID })
	if *seen != cm.ID {
		*seen = cm.ID
		card.Jump("in", 0)
	}
	in := card.AnimateTo("in", 1, ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut})
	card.Opacity(in).Translate(0, 6*(1-in))
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).TextColor(ink.text.Alpha(.57)).Children(func() {
			ui.Icon(c, iconComment).Size(13, 13)
			ui.Text(c, "热评").FontSize(11.5).FontWeight(650).Grow(1)
			counter := fmt.Sprintf("%d / %d", i+1, len(comments))
			if len(comments) > 1 {
				counter += " · 点击下一条"
			}
			ui.Text(c, counter).FontSize(11).FontFeatures("tnum")
		})
		ui.Text(c, strings.Join(strings.Fields(cm.Content), " ")).FontSize(13).FontWeight(600).MaxLines(2).Shrink(0)
		ui.Row(c).Height(18).Gap(6).AlignItems(ui.Center).TextColor(ink.text.Alpha(.65)).Children(func() {
			a.avatar(c, cm.User.AvatarURL, 18, ink.text.Alpha(.10))
			ui.Text(c, cm.User.Nickname).FontSize(11.5).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			ui.Icon(c, iconThumb).Size(12, 12)
			ui.Text(c, count(cm.LikedCount)).FontSize(11).FontFeatures("tnum")
		})
	})
	if card.Clicked() {
		s.commentIndex = (i + 1) % len(comments)
	}
}
