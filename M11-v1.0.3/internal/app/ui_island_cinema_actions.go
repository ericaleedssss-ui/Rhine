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

func (n *notch) cinemaActions(c *ui.Context, tr *netease.Track, ink palette, enabled bool) {
	s := &n.island.tools
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		// A generous hit target with no visible disc, outline, or hover fill.
		action := func(key, label string, enabled, active bool) (ui.Element, ui.Color) {
			b := ui.ButtonBase(c.Key(key)).Size(32, 32).Center().FocusRing(false).Label(label).Disabled(!enabled).Cursor(ui.CursorPointer)
			col := ink.text.Alpha(.86)
			switch {
			case !enabled:
				col = ink.text.Alpha(.32)
			case active:
				col = islandAccent
			case b.Pressed():
				col = ink.text.Alpha(.66)
			case b.Hovered() || b.FocusVisible():
				col = ink.text
			}
			return b, col
		}
		comment, col := action("hot", "热评", enabled && tr != nil, s.comments)
		comment.Children(func() { ui.Icon(c, iconComment).Size(17, 17).TextColor(col) })
		if comment.Clicked() {
			s.comments = !s.comments
		}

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
		copyButton, col := action("copy-link", link.label, canCopy, false)
		if canCopy && copyButton.Clicked() {
			link.do()
		}
		if remaining := s.copiedUntil.Sub(c.Now()); canCopy && remaining > 0 {
			c.After(remaining)
			col = islandAccent
		}
		col = copyButton.AnimateColor("copy-ink", col, ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
		copyButton.Children(func() { ui.Icon(c, link.icon).Size(17, 17).TextColor(col) })

		output, col := action("output", "输出设备", enabled, false)
		output.Children(func() {
			ui.Box(c).Size(22, 22).Draw(func(p *ui.Painter, r ui.Rect) { paintIslandSpeaker(p, r, col) })
		})
		if output.Clicked() {
			n.toggleIslandOutputs()
		}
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
					n.islandCinemaLyricView(k, title, artist, ink)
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
