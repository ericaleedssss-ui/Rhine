// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func nonRadarRecommendations(feed []netease.HomeRecommendation) []netease.HomeRecommendation {
	var out []netease.HomeRecommendation
	for _, item := range feed {
		if strings.Contains(item.Title, "雷达") || strings.Contains(item.Category, "雷达") {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (a *app) loadHomeRecommendations() {
	readHomeSection(a, &a.homeSections.recommendations, func() ([]netease.HomeRecommendation, error) {
		feed, feedErr := netease.HomeRecommendations()
		if items := nonRadarRecommendations(feed); len(items) > 0 {
			return items, nil
		}
		lists, err := netease.RecommendedPlaylists()
		if err != nil {
			if feedErr == nil {
				return nil, nil
			}
			return nil, err
		}
		for _, list := range lists {
			if list.ID > 0 && list.Name != "" {
				feed = append(feed, netease.HomeRecommendation{
					ID: list.ID, Key: fmt.Sprint("list:", list.ID), Title: list.Name, Cover: list.Cover(),
					Category: "推荐歌单", Creator: list.Creator.Nickname,
				})
			}
		}
		return nonRadarRecommendations(feed), nil
	}, "推荐暂未加载")
}

const (
	discoveryCorner = 22
	discoveryHeight = 196
)

var discoveryStrike = ui.CubicBezier(.22, 1, .36, 1)

func homeDiscoverySizes(width, u float32) (radar, pick float32) {
	inner := width - 16*u
	radar = min(max(174*u, inner*.40), inner*.51)
	return radar, inner - radar
}

func (a *app) rhineDiscoveryRow(c *ui.Context, width, u float32) {
	a.rhineDiscoveryAdmission(c, width, u, admissionPose{})
}

func (a *app) rhineDiscoveryAdmission(c *ui.Context, width, u float32, pose admissionPose) {
	if pose.active && pose.ms < homeMoveEnd {
		return // no live radar or recommendation card inside the animated strip
	}
	radar, pick := homeDiscoverySizes(width, u)
	y := float32(homeRadarTop) * u
	for i, w := range [2]float32{radar, pick} {
		right := i == 0 // the small right stub becomes the left radar
		x := float32(0)
		if !right {
			x = radar + 16*u
		}
		card := ui.Box(c.Key(i)).Absolute().Left(x).Top(y).Size(w, discoveryHeight*u)
		alpha := float32(1)
		if pose.active {
			alpha = ui.EaseOut(homePhase(pose.ms, homeMoveEnd+float32(i)*65, 210))
			if alpha < 1 {
				card.Radius(discoveryCorner * u).Clip().Background(admissionBackInk(right)).Disabled(alpha < .75)
			}
		}

		card.Children(func() {
			face := ui.Box(c.Key("face")).Size(w, discoveryHeight*u).Opacity(alpha).Translate(0, 5*u*(1-alpha))
			face.Children(func() {
				if right {
					a.rhineRadarSwitcher(c.Key("radar"), w, u)
				} else {
					a.rhineRecommendationPick(c.Key("pick"), w, u)
				}
			})
		})
	}
}

func (a *app) rhineRadarSwitcher(c *ui.Context, width, u float32) {
	s := &a.homeSections
	var slots [6]netease.HomeRecommendation
	for _, item := range s.modes.items {
		if i := netease.RadarKind(item.Title); i >= 0 {
			slots[i] = item
		}
	}
	reduced := a.motion == motionOff || c.Preferences().ReduceMotion
	if !s.radarSwitchAt.IsZero() {
		if wait := s.radarSwitchAt.Sub(c.Now()); wait > 0 && !reduced {
			c.After(wait)
		} else {
			s.radarSelection, s.radarFocus = s.radarNext, s.radarNextFocus
			s.radarSwitchAt, s.radarEntered = time.Time{}, c.Now()
		}
	}
	selected := s.radarSelection
	if slots[selected].ID <= 0 {
		for i, item := range slots {
			if item.ID > 0 {
				selected = i
				break
			}
		}
	}
	s.radarSelection = selected
	choose := func(next int, keyboard bool) {
		if next == selected {
			s.radarSwitchAt = time.Time{}
		} else if reduced {
			s.radarSelection, s.radarFocus = next, keyboard
		} else {
			s.radarNext, s.radarNextFocus = next, keyboard
			if s.radarSwitchAt.IsZero() {
				s.radarSwitchAt = c.Now().Add(170 * time.Millisecond)
			}
		}
		c.Invalidate()
	}
	item, copy := slots[selected], radarCopies[selected]
	dark := selected%2 == 0
	paper, ink, wm, accent := ui.Hex("#f6f4ef"), homeInk, ui.Hex("#e9e4da"), ui.Hex("#d95b32")
	inactive, activeTab := float32(.52), ui.Hex("#b64123")
	if dark {
		paper, ink, wm, accent = ui.Hex("#1b1c20"), ui.Hex("#f6f4ef"), ui.Hex("#26272c"), ui.Hex("#ff6633")
		inactive, activeTab = .34, accent
	}
	corner := discoveryCorner * u
	leaving := !s.radarSwitchAt.IsZero() && !reduced
	leave := discoveryStrike(clamp01(1 - float32(s.radarSwitchAt.Sub(c.Now()))/float32(170*time.Millisecond)))
	reveal := float32(1)
	if leaving {
		reveal = 1 - leave
	} else if item.ID > 0 && !reduced && !s.radarEntered.IsZero() {
		reveal = discoveryStrike(clamp01(float32(c.Now().Sub(s.radarEntered)) / float32(500*time.Millisecond)))
		if reveal < 1 {
			c.AnimationFrame()
		}
	}
	panel := ui.Box(c).Size(width, discoveryHeight*u).Shrink(0).
		Radius(corner).Background(paper).Shadow(0, 2*u, 14*u, 0, homeInk.Alpha(.08))
	playHovered := panel.Hovered()
	scrolling := a.homeScrollActive(c)
	panel.Draw(func(p *ui.Painter, r ui.Rect) {
		if item.ID > 0 {
			p.Clip(r, corner, func() {
				dst := ui.Rect{X: r.X + r.W - 150*u + 24*u*(1-reveal), Y: r.Y - 40*u, W: 180 * u, H: 280 * u}
				p.Icon(discoveryWatermarks[selected], dst, wm.Alpha(reveal))
			})
		}
		// The stroke is centered on each rectangle, with 3 px of clear space between rules.
		p.Stroke(ui.Rect{X: r.X + 6.5*u, Y: r.Y + 6.5*u, W: r.W - 13*u, H: r.H - 13*u}, ink.Alpha(.07), 18*u, u)
		p.Stroke(ui.Rect{X: r.X + 10.5*u, Y: r.Y + 10.5*u, W: r.W - 21*u, H: r.H - 21*u}, ink.Alpha(.16), 14*u, u)
	})
	stageMotion := func(e ui.Element, delay time.Duration) {
		if reduced {
			return
		}
		if leaving {
			e.Transform(ui.Translation(0, -6*u*leave)).Opacity(1 - leave).PassThrough()
			c.AnimationFrame()
		} else if !s.radarEntered.IsZero() {
			raw := clamp01(float32(c.Now().Sub(s.radarEntered)-delay) / float32(360*time.Millisecond))
			if raw < 1 {
				k := discoveryStrike(raw)
				e.Transform(ui.Translation(0, 8*u*(1-k))).Opacity(k)
				c.AnimationFrame()
			}
		}
	}

	const serif = "Palatino Linotype, Book Antiqua, Georgia"
	const italicSerif = "Rhine Radar Serif, " + serif
	const season = "RHINE RADAR · SEASON 2026"
	padX := min(20*u, max(8*u, (width-160*u)*.25))
	innerWidth := width - 2*(10*u+padX)
	playInset := min(26*u, max(13*u, (width-145*u)*.26))
	panel.Children(func() {
		keyboardPlay := false
		if item.ID > 0 {
			// The card surface, tabs and playback are separate hit targets.
			open := ui.ButtonBase(c.Key("open")).Absolute().Left(0).Right(0).Top(0).Bottom(0).
				Radius(corner).Role(ui.RoleButton).Label("打开" + item.Title).Cursor(ui.CursorPointer).Disabled(leaving)
			keyboardPlay = open.FocusVisible()
			if open.Clicked() {
				a.openHomeRecommendation(item, false)
			}
		}
		poster := ui.Column(c.Key("poster")).Absolute().Left(10*u).Right(10*u).Top(10*u).Bottom(10*u).
			Padding(12*u, 0, 11*u).AlignItems(ui.Center).Justify(ui.SpaceBetween).PassThrough()
		poster.Children(func() {
			seasonSize := 10.5 * u
			seasonWidth, _ := c.MeasureText(0, ui.Span{Text: season, Font: serif, Size: seasonSize, LetterSpacing: .2 * seasonSize})
			seasonSize *= min(1, innerWidth/max(1, seasonWidth))
			top := ui.Text(c.Key("season"), season).Font(serif).FontSize(seasonSize).
				LetterSpacing(.2 * seasonSize).TextColor(ink.Alpha(.5)).SingleLine().PassThrough()
			stageMotion(top, 0)
			if item.ID <= 0 {
				ui.Column(c.Key("empty")).AlignItems(ui.Center).Gap(8 * u).Children(func() {
					label := "音乐雷达"
					if s.modes.loading {
						label = "正在调音…"
					}
					ui.Text(c, label).FontSize(18 * u).FontWeight(700).TextColor(ink)
					if !s.modes.loading {
						action := "重试"
						if a.profile == nil {
							action = "登录"
						}
						b := ui.ButtonBase(c.Key("retry")).Label(action).Padding(5*u, 9*u).Radius(7 * u).Background(ink.Alpha(.1))
						b.Children(func() { ui.Text(c, action).FontSize(12 * u).TextColor(ink) })
						if b.Clicked() {
							if a.profile == nil {
								a.openLogin()
							} else {
								a.loadHomeModes()
							}
						}
					}
				})
			} else {
				termSize := 46 * u
				termWidth, _ := c.MeasureText(0, ui.Span{Text: copy.term, Font: italicSerif, Size: termSize, Weight: 500, Italic: true})
				termSize *= min(1, innerWidth/max(1, termWidth))
				hero := ui.Column(c.Key("hero")).AlignItems(ui.Center).Gap(8*u).
					MaxWidth(innerWidth).Margin(0, 0, 16*u).PassThrough()
				hero.Children(func() {
					termLine := ui.Box(c.Key("term")).Height(46 * u).Center().PassThrough()
					stageMotion(termLine, 40*time.Millisecond)
					termLine.Children(func() {
						ui.Text(c, copy.term).Font(italicSerif).Italic().FontWeight(500).
							FontSize(termSize).LineHeight(1).TextColor(accent).SingleLine().PassThrough()
					})
					detailSize := 12 * u
					detailWidth, _ := c.MeasureText(0, ui.Span{Text: item.Title + "·" + copy.description, Size: detailSize, LetterSpacing: .06 * detailSize})
					detailSize *= min(1, (innerWidth-8*u)/max(1, detailWidth))
					detail := ui.Row(c.Key("detail")).AlignItems(ui.Center).Gap(4 * u).PassThrough()
					stageMotion(detail, 80*time.Millisecond)
					detail.Children(func() {
						ui.Text(c, item.Title).FontSize(detailSize).LetterSpacing(.06 * detailSize).TextColor(ink.Alpha(.85)).SingleLine().PassThrough()
						ui.Text(c, "·").FontSize(detailSize).TextColor(ink.Alpha(.4)).PassThrough()
						ui.Text(c, copy.description).FontSize(detailSize).LetterSpacing(.06 * detailSize).TextColor(ink.Alpha(.85)).SingleLine().PassThrough()
					})
				})
			}

			// Keep every tab visible in one row at compact window sizes.
			tabSize, tabGap := 11.5*u, 7*u
			textWidth, _ := c.MeasureText(0, ui.Span{Text: "·", Size: 10 * u})
			textWidth *= float32(len(slots) - 1)
			for _, copy := range radarCopies {
				w, _ := c.MeasureText(0, ui.Span{Text: copy.term, Font: italicSerif, Size: tabSize, Italic: true})
				textWidth += w
			}
			gapCount := float32(2 * (len(slots) - 1))
			tabRoom := width - 28*u
			tabGap = min(tabGap, max(2*u, (tabRoom-textWidth)/gapCount))
			tabScale := min(1, (tabRoom-gapCount*tabGap)/max(1, textWidth))
			index := ui.Row(c.Key("index")).AlignItems(ui.Center).Gap(tabGap).
				Role(ui.RoleTabList).Label("雷达场次").FocusGroup(ui.Horizontal).PassThrough()
			dir := 0
			if index.Shortcut(0, ui.KeyUp) || index.Shortcut(0, ui.KeyLeft) {
				dir = -1
			} else if index.Shortcut(0, ui.KeyDown) || index.Shortcut(0, ui.KeyRight) {
				dir = 1
			}
			if dir != 0 {
				base := selected
				if !s.radarSwitchAt.IsZero() {
					base = s.radarNext
				}
				for step := 1; step < len(slots); step++ {
					next := (base + step*dir + len(slots)) % len(slots)
					if slots[next].ID > 0 {
						choose(next, true)
						break
					}
				}
			}
			index.Children(func() {
				for i := range slots {
					if i > 0 {
						ui.Text(c.Key(-i), "·").FontSize(10 * u * tabScale).
							TextColor(ink.Alpha(.2)).PassThrough()
					}
					label := netease.RadarNames[i] + " · " + radarCopies[i].term
					tab := ui.ButtonBase(c.Key(i)).Height(20 * u).Shrink(0).Center().Radius(3 * u).
						Role(ui.RoleTab).Selected(i == selected && slots[i].ID > 0).Background(ui.Color{}).
						Label(label).Tooltip(label).Disabled(slots[i].ID <= 0)
					fg := ink.Alpha(inactive)
					switch {
					case slots[i].ID <= 0:
						fg = ink.Alpha(.23)
					case i == selected:
						fg = activeTab
					case tab.Hovered():
						fg = ink.Alpha(.85)
					}
					tab.Children(func() {
						ui.Text(c, radarCopies[i].term).Font(italicSerif).Italic().
							FontSize(tabSize * tabScale).LineHeight(1).TextColor(fg).SingleLine().PassThrough()
					})
					if i == selected && s.radarFocus {
						tab.Focus()
						s.radarFocus = false
					}
					keyboardPlay = keyboardPlay || tab.FocusVisible()
					if tab.Clicked() {
						choose(i, false)
					}
				}
			})
		})
		if item.ID > 0 {
			interaction := discoveryPlayInteraction{hovered: playHovered && !scrolling, keyboard: keyboardPlay, animate: !reduced && !scrolling}
			play := a.discoveryPlayButton(c.Key("play"), item, 34*u, homeInk, accent, leaving, true, interaction).
				Absolute().Bottom(41 * u).Right(playInset)
			if play.Clicked() {
				a.toggleDiscoveryPlayback(item, c.Now())
			}
		}
	})
}
