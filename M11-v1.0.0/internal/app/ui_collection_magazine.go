package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

var (
	magazineOrange    = ui.Hex("#FF6A3D")
	magazineCard      = ui.Hex("#1A1B22")
	magazineCardText  = ui.Hex("#FAFAFC")
	magazineCardMuted = ui.Hex("#B4B5C1")
	magazineSlide     = ui.CubicBezier(.65, 0, .35, 1)
	magazineWheelEase = ui.CubicBezier(.3, .7, .4, 1)
	magazineShare     = strokeIcon(`<path d="M12 15V3m-4 4 4-4 4 4M5 12v8h14v-8"/>`)
)

func (m *collectionMagazine) progress(now time.Time) float32 {
	to := float32(0)
	if m.visible {
		to = 1
	}
	if m.slideAt.IsZero() {
		return to
	}
	t := clamp01(float32(now.Sub(m.slideAt)) / float32(550*time.Millisecond))
	return m.from + (to-m.from)*magazineSlide(t)
}

func magazineRailWidth(w float32) float32 { return min(380, max(0, w-2*pagePad)) }

func magazineRailRight(width, progress float32) float32 { return -(width + 12) * (1 - progress) }

func (a *app) collectionRailProgress(now time.Time) float32 {
	s := &a.collectionSocial
	if !s.isMagazine() || s.mag.route != a.route {
		return 0
	}
	if a.motion == motionFull {
		return s.mag.progress(now)
	}
	if s.open {
		return 1
	}
	return 0
}

// The track and comment columns share one progress value. At narrow widths
// Qt falls back to an overlay and leaves the rows and their columns alone.
func (a *app) collectionDock(c *ui.Context) (reserve, progress float32, docked bool) {
	s := &a.collectionSocial
	w, _ := c.Size()
	m := &s.mag
	if !s.isMagazine() || m.route != a.route || w-2*pagePad-magazineRailWidth(w) < 530 {
		return
	}
	progress = a.collectionRailProgress(c.Now())
	return (magazineRailWidth(w) + 16 - (pagePad - 12)) * progress, progress, true
}

func (a *app) collectionMagazineDrawer(c *ui.Context) {
	s, now := &a.collectionSocial, c.Now()
	m := &s.mag
	if !s.isMagazine() || m.route != a.route {
		return
	}
	if m.visible != s.open {
		m.from = m.progress(now)
		m.visible, m.slideAt, m.waveAt = s.open, now, now
		if s.open {
			m.arrival = now.Add(100 * time.Millisecond)
		} else {
			m.picker = 0
			m.editing = false
		}
	}
	k := a.collectionRailProgress(now)
	if a.motion == motionFull && now.Sub(m.slideAt) < 550*time.Millisecond {
		c.AnimationFrame()
	}
	if !s.open && k <= 0 {
		return
	}
	if now.Sub(m.waveAt) < time.Second && a.motion == motionFull {
		if _, _, docked := a.collectionDock(c); docked {
			c.AnimationFrame()
		}
	}
	p := a.pal
	top, _ := a.insets(c)
	w, h := c.Size()
	width := magazineRailWidth(w)
	anchor := m.toolsTop
	if first, _ := a.trackList.Visible(); first > 0 || m.toolsRoute != a.route {
		anchor = 0
	}
	y := max(top+8, anchor-7)
	y = min(y, max(top+8, h-215))
	paper := ui.RGBA(255, 255, 255, .92)
	if p.dark {
		paper = p.bg
	}
	panel := ui.Column(c.Key(s.thread)).Absolute().Top(y).Right(magazineRailRight(width, k)).Bottom(12).Width(width).
		Radius(22, 0, 0, 22).Clip().Background(paper).TextColor(p.text).Label("评论：" + s.title)
	if k < 1 {
		panel.Opacity(min(1, k*3))
	}
	panel.Children(func() {
		// Draw inside the rounded clip and below the content. A softer wash
		// than the full page keeps long comments readable in both themes.
		content := ui.Column(c.Key("content")).Grow(1).MinHeight(0)
		if g := a.pageWash; g.shown != nil {
			content.Draw(g.paint(.65))
		}
		content.Children(func() {
			a.magazineHeader(c, width)
			if s.view == magazineCollectors {
				a.magazineCollectorList(c)
				return
			}
			a.magazineFeed(c, width)
			a.magazineComposer(c, w-width, h-12, width)
		})
	})
	if s.open && c.Shortcut(0, ui.KeyEscape) {
		if m.picker != 0 {
			m.picker = 0
			m.focusDraft = true
		} else {
			s.open = false
		}
		c.Invalidate()
	}
}

func (a *app) pickMagazineView(c *ui.Context, order int) {
	s := &a.collectionSocial
	s.view, s.scroll, s.mag.arrival = order, ui.ListState{}, c.Now()
	if order == magazineCollectors {
		if !s.collectors.loaded {
			a.loadCollectors()
		}
	} else if !s.mag.pages[order].loaded {
		a.loadMagazine(order, false)
	}
}

func (a *app) magazineHeader(c *ui.Context, width float32) {
	s, p := &a.collectionSocial, a.pal
	d := &s.mag.pages[magazineHot]
	if s.view == magazineLatest || !d.loaded {
		d = &s.mag.pages[magazineLatest]
	}
	ui.Row(c.Key("header")).AlignItems(ui.Center).Gap(5).Padding(10, 18, 6, 16).Children(func() {
		heading := "评论"
		if s.view == magazineCollectors {
			heading = "收藏者"
		}
		ui.Text(c, heading).FontSize(16).FontWeight(600).SingleLine()
		if d.loaded && s.view != magazineCollectors && width >= 260 {
			ui.Text(c, magazineNumber(d.total)).Font("Consolas").FontSize(11).FontFeatures("tnum").TextColor(p.muted).Padding(3, 7).Radius(99).Background(p.hover)
		}
		ui.Box(c).Grow(1).MinWidth(0)
		if s.view == magazineCollectors {
			if a.magazineActionButton(c.Key("return"), "返回评论", p.muted, false).Height(36).AlignSelf(ui.Center).Clicked() {
				a.pickMagazineView(c, magazineHot)
			}
		} else {
			a.magazineSort(c.Key("order"))
			if s.playlist > 0 && iconButton(c.Key("collectors"), iconUser, 13, p.muted, "收藏者").Clicked() {
				a.pickMagazineView(c, magazineCollectors)
			}
		}
		if iconButton(c.Key("close"), iconX, 16, magazineQuiet(p), "关闭评论").Size(36, 36).Clicked() {
			s.open = false
			c.Invalidate()
		}
	})
}

func (a *app) magazineSort(c *ui.Context) {
	p := a.pal
	selected := a.collectionSocial.view
	parts := ui.SegmentedBase(c, &selected, 2)
	parts.Track.OnChange(func() {
		if selected != a.collectionSocial.view {
			a.pickMagazineView(c, selected)
		}
	})
	at := float32(selected)
	if a.motion == motionFull {
		at = parts.Track.AnimateTo("pill", at, ui.Animation{Duration: 240 * time.Millisecond})
	}
	track, pill := ui.RGBA(26, 27, 34, .032), white
	if p.dark {
		track, pill = p.hover, p.press
	}
	parts.Track.Size(110, 28).Padding(3).Radius(14).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + 3 + at*52, Y: r.Y + 3, W: 52, H: 22}, pill, 11)
	}).Children(func() {
		for i, label := range [2]string{"最热", "最新"} {
			segment := parts.Segment(i).Size(52, 22).Center().Radius(11).Label(label)
			segment.OnClick(func() {
				if i != a.collectionSocial.view {
					a.pickMagazineView(c, i)
				}
			})
			segment.Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(magazineQuiet(p)).SingleLine()
			})
		}
	})
}

func (a *app) magazineCollectorList(c *ui.Context) {
	s, p := &a.collectionSocial, a.pal
	d := &s.collectors
	ui.Scroll(c.Key("collectors")).Grow(1).MinHeight(0).Padding(8, 14).Children(func() {
		switch {
		case d.err != "":
			ui.Text(c, d.err).TextColor(p.muted)
		case d.loading && len(d.rows) == 0:
			a.empty(c, "正在读取…")
		case d.loaded && len(d.rows) == 0:
			a.empty(c, "暂无收藏者")
		}
		for _, u := range d.rows {
			b := ui.ButtonBase(c.Key(u.UserID)).AlignItems(ui.Center).Gap(10).Padding(6).Radius(9).Label(u.Nickname)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				a.cover(c, u.AvatarURL, 96, 32, 16)
				ui.Text(c, u.Nickname).SingleLine().Grow(1).MinWidth(0)
			})
			if b.Clicked() {
				s.open = false
				a.open(route{page: pageUser, id: u.UserID})
			}
		}
		if d.more || d.err != "" {
			if ui.Button(c.Key("more"), "加载更多收藏者").Disabled(d.loading).Clicked() {
				a.loadCollectors()
			}
		}
	})
}

func (a *app) magazineFeed(c *ui.Context, width float32) {
	s, p := &a.collectionSocial, a.pal
	order := s.view
	d := &s.mag.pages[order]
	if d.arrival.IsZero() {
		d.arrival = c.Now()
	}
	d.indexConversations()
	rows := d.roots
	var cards [3]netease.Comment
	featured := 0
	if order == magazineHot {
		featured = min(3, len(rows))
		for i := range featured {
			cards[i] = d.rows[rows[i]]
		}
	}
	heading := 0
	if featured > 0 {
		heading++
	}
	body := heading + 1
	extra := 0
	if d.more || d.busy || d.err != "" || len(rows) == featured {
		extra = 1
	}
	_, last := s.scroll.Visible()
	arrival := s.mag.arrival
	ui.List(c.Key(order), &s.scroll, body+len(rows)-featured+extra, func(i int) {
		switch {
		case i < heading:
			a.magazineFeatured(c.Key("featured"), cards[:featured], d.total, width)
			for _, cm := range cards[:featured] {
				if cm.ID == s.mag.featuredThread {
					a.magazineFloor(c.Key("featured-replies"), cm, d, true)
					break
				}
			}
		case i == heading:
			label := "全部评论"
			if order == magazineLatest {
				label = "全部评论 · 按时间"
			}
			a.magazineHeading(c.Key("all"), label, arrival)
		case i-body+featured < len(rows):
			index := i - body + featured
			at, entry := arrival, i-body
			raw := rows[index]
			if d.arrival.After(at) && raw >= d.arrivalStart {
				at, entry = d.arrival, raw-d.arrivalStart
			}
			cm := d.rows[raw]
			row := ui.Column(c.Key(cm.ID))
			a.magazineFloat(c, row, at, entry, false)
			row.Children(func() { a.magazineConversation(c, cm, d) })
		default:
			ui.Column(c.Key("status")).Gap(5).Padding(8, 0).Children(func() {
				switch {
				case d.err != "":
					ui.Text(c, d.err).FontSize(12).TextColor(p.muted)
					if a.magazineAction(c.Key("retry"), "重试", p.text, false) {
						a.loadMagazine(order, d.retryReset)
					}
				case d.busy, !d.loaded:
					ui.Text(c, "正在读取评论…").FontSize(12).TextColor(p.muted)
				case d.more:
					if a.magazineAction(c.Key("more"), "加载更多评论", p.muted, false) {
						a.loadMagazine(order, false)
					}
				case len(rows) == 0 && d.total > 0 && order == magazineHot:
					if a.magazineAction(c.Key("latest"), "暂无热评，查看最新评论", p.muted, false) {
						a.pickMagazineView(c, magazineLatest)
					}
				case len(rows) == 0:
					ui.Text(c, "还没有评论，说第一句吧。").FontSize(12).TextColor(p.muted)
				}
			})
		}
	}).Grow(1).MinHeight(0).Padding(0, 14).ScrollbarInsets(0, 3)
	// The end is reached by scrolling, or explicitly with the footer button.
	if last >= body+len(rows)-featured && s.scroll.AtEnd() && d.more && !d.busy && d.err == "" {
		a.loadMagazine(order, false)
	}
}

func (a *app) magazineHeading(c *ui.Context, title string, at time.Time) {
	k := float32(1)
	if a.motion == motionFull && !at.IsZero() {
		k = magazineArrival(c, at, 340*time.Millisecond)
	}
	ui.Column(c).Gap(5).Padding(8, 0, 2, 0).Children(func() {
		ui.Text(c, title).FontSize(17).FontWeight(750).SingleLine()
		ui.Box(c).Size(46, 2).Draw(func(p *ui.Painter, r ui.Rect) {
			r.W *= k
			p.Fill(r, magazineOrange, 1)
		})
	})
}

func (a *app) magazineFeatured(c *ui.Context, rows []netease.Comment, total int, width float32) {
	p, s := a.pal, &a.collectionSocial
	scroll := &s.mag.gallery
	cardW := min(236, (width-28)*.78)
	ui.Column(c).Gap(6).Padding(4, 0, 8, 0).Children(func() {
		ui.Row(c.Key("caption")).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "精彩评论").FontSize(17).FontWeight(750).SingleLine()
			if width > 320 {
				ui.Text(c, "接着大家说过的").FontSize(11).TextColor(p.faint).SingleLine()
			}
			ui.Box(c).Grow(1).MinWidth(0)
			ui.Textf(c, "01–%02d / %s", len(rows), magazineNumber(total)).Font("Consolas").FontSize(11).FontFeatures("tnum").TextColor(p.muted).SingleLine()

		})
		ui.Box(c).Size(68, 2).Radius(1).Background(magazineOrange)
		ui.ScrollHorizontal(c.Key("carousel")).Height(174).Label("精彩评论横向列表").TrackScroll(scroll).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll || scroll.MaxX <= 0 {
				return false
			}
			delta := ev.DX
			if delta == 0 {
				delta = ev.DY
			}
			if delta == 0 {
				return false
			}
			if ev.Precise || a.motion != motionFull {
				scroll.X = min(scroll.MaxX, max(0, scroll.X+delta))
				return true
			}
			start := scroll.X
			if scroll.Scrolling() {
				start = s.mag.galleryGoal
			}
			step := cardW + 10
			if delta < 0 {
				step = -step
			}
			s.mag.galleryGoal = min(scroll.MaxX, max(0, start+step))
			scroll.ScrollTo(s.mag.galleryGoal, 0, ui.Animation{Duration: 350 * time.Millisecond, Ease: magazineWheelEase})
			return true
		}).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				for i, cm := range rows {
					a.magazineCard(c.Key(cm.ID), cm, cardW, i)
				}
			})
		})
	})
}

func (a *app) magazineCard(c *ui.Context, cm netease.Comment, width float32, index int) {
	s := &a.collectionSocial
	card := ui.Column(c).Width(width).Shrink(0).Gap(5)
	at := s.mag.arrival
	if page := &s.mag.pages[magazineHot]; page.arrivalStart == 0 && page.arrival.After(at) {
		at = page.arrival
	}
	a.magazineFloat(c, card, at, index, true)
	card.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Text(c, magazineCardAge(cm.Time, c.Now())).Font("Consolas").FontSize(10).TextColor(magazineOrange).SingleLine()
			ui.Box(c).Grow(1).Height(1).Background(a.pal.hairline)
		})
		ui.Column(c).Height(147).Padding(13).Gap(4).Radius(18).Background(magazineCard).TextColor(magazineCardText).Children(func() {
			ui.Text(c, cm.Content).FontSize(15).FontWeight(700).LineHeight(1.28).MaxLines(4).AlignSelf(ui.Stretch)
			ui.Box(c).Grow(1).MinHeight(0)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				a.cover(c, cm.User.AvatarURL, 48, 21, 10.5)
				ui.Text(c, cm.User.Nickname).FontSize(12).TextColor(magazineCardMuted).SingleLine().Grow(1).Basis(0).MinWidth(0)
				a.magazineLike(c.Key("like"), cm, magazineOrange)
				if iconButton(c.Key("reply"), iconComment, 12, magazineCardMuted, "精彩评论的回复").Clicked() {
					if s.mag.featuredThread != cm.ID {
						if old := s.mag.floors[s.mag.featuredThread]; old != nil {
							old.open = false
						}
					}
					s.mag.featuredThread = cm.ID
					a.toggleMagazineFloor(cm.ID)
				}
			})
		})
	})
}

func (a *app) magazineConversation(c *ui.Context, cm netease.Comment, d *magazinePage) {
	p, s := a.pal, &a.collectionSocial
	count := max(cm.ReplyCount, cm.Floor.ReplyCount, len(d.previews[cm.ID]))
	if f := s.mag.floors[cm.ID]; f != nil {
		count = max(count, f.total)
	}
	ui.Column(c).Children(func() {
		row := ui.Row(c.Key("root")).Gap(10).Padding(10, 0, 7, 0).AlignItems(ui.Start)
		hover := row.Hovered()
		row.Children(func() {
			avatar := ui.ButtonBase(c.Key("avatar")).Size(30, 30).Radius(15).FocusRing(false).Label("查看 " + cm.User.Nickname + " 的主页").Disabled(cm.User.ID <= 0)
			avatar.Children(func() { a.cover(c, cm.User.AvatarURL, 72, 30, 15) })
			if avatar.Clicked() {
				s.open = false
				a.open(route{page: pageUser, id: cm.User.ID})
			}
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Height(19).Gap(6).AlignItems(ui.Center).Children(func() {
					name := cm.User.Nickname
					if name == "" {
						name = "匿名用户"
					}
					nameButton := ui.ButtonBase(c.Key("author")).Grow(1).Basis(0).MinWidth(0).Justify(ui.Start).FocusRing(false).Label(name).Disabled(cm.User.ID <= 0)
					ink := p.text
					if nameButton.Hovered() && cm.User.ID > 0 {
						ink = magazineOrange
					}
					nameButton.Children(func() { ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().MinWidth(0).TextColor(ink) })
					if nameButton.Clicked() {
						s.open = false
						a.open(route{page: pageUser, id: cm.User.ID})
					}
					location, stamp := strings.TrimSpace(cm.IPLocation.Location), magazineAge(cm.Time, c.Now())
					meta := location + stamp
					if location != "" && stamp != "" {
						meta = location + " · " + stamp
					}
					ui.Text(c, meta).Font("Consolas").FontSize(10.5).TextColor(magazineQuiet(p)).SingleLine().Shrink(1).MinWidth(0)
				})
				ui.RichText(c, magazineBody(cm.Content)...).FontSize(13.5).LineHeight(1.3).AlignSelf(ui.Stretch)
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					a.magazineLike(c.Key("like"), cm, magazineQuiet(p))
					label := "回复"
					if count > 0 {
						label += " " + magazineNumber(count)
					}
					if a.magazineAction(c.Key("reply"), label, magazineQuiet(p), false) {
						a.magazineReplyTo(cm)
					}
					if hover {
						share := ui.ButtonBase(c.Key("share")).Height(24).PaddingX(5).Radius(7).AlignItems(ui.Center).Label("分享评论")
						ink := magazineQuiet(p)
						if share.Hovered() || share.FocusVisible() {
							ink = magazineOrange
							share.Background(magazineOrange.Alpha(.06))
						}
						if share.Pressed() {
							share.Background(magazineOrange.Alpha(.10))
						}
						share.Children(func() {
							ui.Icon(c, magazineShare).Size(15, 15).TextColor(ink)
						})
						if share.Clicked() {
							kind := "playlist"
							if s.isAlbumMagazine() {
								kind = "album"
							}
							c.WriteClipboard(fmt.Sprintf("%s：%s\nhttps://music.163.com/#/%s?id=%d", cm.User.Nickname, cm.Content, kind, a.route.id))
							s.mag.sharedUntil = c.Now().Add(2 * time.Second)
						}
					}
				})
			})
		})
		a.magazineFloor(c.Key("floor"), cm, d, false)
		ui.Box(c).Height(1).Background(p.hairline)
	})
}

// The compact Qt rows tint mentions while keeping literal text and newlines.
func magazineBody(text string) []ui.Span {
	if !strings.ContainsRune(text, '@') {
		return []ui.Span{{Text: text}}
	}
	var spans []ui.Span
	for len(text) > 0 {
		i := strings.IndexByte(text, '@')
		if i < 0 {
			return append(spans, ui.Span{Text: text})
		}
		end := strings.IndexFunc(text[i+1:], func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("，：。>", r) })
		if end < 0 {
			end = len(text) - i - 1
		}
		if end == 0 {
			spans = append(spans, ui.Span{Text: text[:i+1]})
			text = text[i+1:]
			continue
		}
		if i > 0 {
			spans = append(spans, ui.Span{Text: text[:i]})
		}
		end += i + 1
		spans = append(spans, ui.Span{Text: text[i:end], Color: ui.Hex("#D94B24")})
		text = text[end:]
	}
	return spans
}

func magazineQuiet(p palette) ui.Color {
	if p.dark {
		return p.muted
	}
	return ui.Hex("#858793")
}

func (a *app) magazineFloor(c *ui.Context, root netease.Comment, d *magazinePage, featured bool) {
	p, s := a.pal, &a.collectionSocial
	f := s.mag.floors[root.ID]
	preview := d.previews[root.ID]
	count := max(root.ReplyCount, root.Floor.ReplyCount, len(preview))
	expanded := f != nil && f.open
	if f != nil {
		count = max(count, f.total)
	}
	if featured && !expanded {
		return
	}
	if !expanded && f != nil && f.collapsed {
		preview = nil
	}
	if !expanded {
		preview = preview[:min(len(preview), 2)]
	}
	loaded := expanded && f.loaded
	shown := len(preview)
	if loaded {
		shown = len(f.rows)
	}
	if shown == 0 && count == 0 && !expanded {
		return
	}
	left := float32(40)
	if featured {
		left = 0
	}
	pad := ui.Column(c).Margin(0, 0, 6, left).Padding(8, 11).Gap(3).Radius(12)
	if shown > 0 {
		bg := ui.Hex("#F2F2F5")
		if p.dark {
			bg = p.hover
		}
		if expanded {
			bg = bg.Alpha(.55)
		}
		pad.Background(bg)
	}
	pad.Children(func() {
		if loaded {
			for _, cm := range f.rows {
				a.magazineInlineReply(c.Key(cm.ID), root, cm)
			}
		} else {
			for _, i := range preview {
				cm := d.rows[i]
				a.magazineInlineReply(c.Key(cm.ID), root, cm)
			}
		}
		if expanded {
			if a.magazineAction(c.Key("toggle"), "收起回复", magazineOrange, false) {
				a.toggleMagazineFloor(root.ID)
			}
			if featured && a.magazineAction(c.Key("root-reply"), "回复精彩评论", magazineQuiet(p), false) {
				a.magazineReplyTo(root)
			}
			if f.busy {
				ui.Text(c, "正在读取回复…").FontSize(12).TextColor(magazineQuiet(p))
			} else if f.err != "" || f.more {
				label := "展开更多回复 ›"
				if f.err != "" {
					label = "重试 ›"
				}
				if a.magazineAction(c.Key("more"), label, magazineOrange, false) {
					a.loadMagazineFloor(root.ID, f, f.retryReset)
				}
			}
		} else if left := count - shown; left > 0 {
			if a.magazineAction(c.Key("toggle"), fmt.Sprintf("展开 %d 条回复 ›", left), magazineOrange, false) {
				a.toggleMagazineFloor(root.ID)
			}
		}
	})
}

func (a *app) magazineInlineReply(c *ui.Context, root, cm netease.Comment) {
	p := a.pal
	name := cm.User.Nickname
	if name == "" {
		name = "匿名用户"
	}
	spans := []ui.Span{{Text: name, Weight: 700}}
	if cm.User.ID > 0 && cm.User.ID == root.User.ID {
		spans = append(spans, ui.Span{Text: " 〔楼主〕", Color: magazineQuiet(p)})
	}
	if len(cm.BeReplied) > 0 && cm.BeReplied[0].ID > 0 && cm.BeReplied[0].ID != root.ID {
		spans = append(spans, ui.Span{Text: " 回复 @" + cm.BeReplied[0].User.Nickname, Color: magazineQuiet(p)})
	}
	spans = append(spans, ui.Span{Text: "："})
	spans = append(spans, magazineBody(cm.Content)...)
	b := ui.ButtonBase(c).MinWidth(0).Justify(ui.Start).Label("回复 " + name).FocusRing(false)
	b.Children(func() { ui.RichText(c, spans...).FontSize(12.5).LineHeight(1.22).MinWidth(0).Grow(1) })
	if b.Clicked() {
		a.magazineReplyTo(cm)
	}
}

func (a *app) magazineReplyTo(cm netease.Comment) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	s := &a.collectionSocial
	s.reply, s.replyName, s.mag.focusDraft = cm.ID, cm.User.Nickname, true
}

func (a *app) magazineComposer(c *ui.Context, left, bottom, width float32) {
	p, s := a.pal, &a.collectionSocial
	m := &s.mag
	bar := a.barBox
	barRight := bar.X + bar.W - left
	overlap := bar.W > 0 && barRight+8 > 14
	beside := overlap && !m.editing && !m.focusDraft && m.picker == 0 && width-barRight-22 >= 104
	margin := float32(12)
	if beside {
		margin = max(4, bottom-bar.Y-bar.H/2-20)
	} else if overlap {
		margin = max(12, bottom-bar.Y+8)
	}
	if m.picker != 0 {
		a.magazinePicker(c.Key("composer-picker"))
	}
	ui.Box(c).Height(1).Background(p.hairline)
	ui.Column(c.Key("composer")).Shrink(0).Gap(4).Padding(7, 14, margin, 14).Children(func() {
		if s.err != "" {
			ui.Text(c, s.err).FontSize(12).TextColor(magazineQuiet(p))
		}
		if c.Now().Before(m.sharedUntil) {
			ui.Text(c, "评论和链接已复制").FontSize(12).TextColor(magazineOrange)
			c.After(m.sharedUntil.Sub(c.Now()))
		}
		if s.reply != 0 && a.magazineAction(c.Key("clear"), "回复 @"+s.replyName+" ×", magazineQuiet(p), false) {
			s.reply, s.replyName = 0, ""
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if beside {
				ui.Box(c).Width(max(0, barRight+8-14)).Shrink(0)
			} else if a.profile != nil && a.profile.AvatarURL != "" {
				a.cover(c, a.profile.AvatarURL, 72, 28, 14)
			} else {
				ui.Box(c).Size(28, 28).Radius(14).Background(magazineOrange)
			}
			bg := ui.Hex("#F2F2F5")
			if p.dark {
				bg = p.hover
			}
			if m.editing && !p.dark {
				bg = white
			}
			composer := ui.Column(c.Key("editor-shell")).Gap(2).Grow(1).Basis(0).MinWidth(0).Padding(3, 5).Radius(16).Background(bg)
			if m.editing || m.picker != 0 {
				composer.Border(1, magazineOrange)
			}
			composer.Children(func() {
				placeholder := "这张歌单让你想起了什么？"
				if s.isAlbumMagazine() {
					placeholder = "这张专辑让你想起了什么？"
				}
				if beside {
					placeholder = "写评论"
				}
				if s.reply != 0 {
					placeholder = "回复 @" + s.replyName
				}
				editing := m.editing || m.focusDraft || m.picker != 0
				count := utf8.RuneCountInString(s.draft)
				var input ui.Element
				drawPost := func() {
					label := "发布"
					if s.posting {
						label = "发布中"
					}
					disabled := s.posting || strings.TrimSpace(s.draft) == "" || count > 140
					fg, bg := ui.Hex("#A8AAB5"), ui.RGBA(26, 27, 34, .018)
					if !disabled {
						fg, bg = white, magazineOrange
					}
					b := ui.ButtonBase(c.Key("post")).Height(30).PaddingX(10).Radius(15).Background(bg).Label(label).Disabled(disabled).Center()
					b.Children(func() { ui.Text(c, label).FontSize(12).TextColor(fg) })
					if b.Clicked() {
						a.postCollectionComment()
					}
				}
				ui.Row(c.Key("input-row")).AlignItems(ui.Center).Gap(4).Children(func() {
					if a.profile == nil {
						if a.magazineAction(c.Key("login"), placeholder, magazineQuiet(p), false) {
							a.openLogin()
						}
						return
					}
					input = ui.TextAreaBase(c.Key("draft"), &s.draft).Placeholder(placeholder).Label("评论草稿").Grow(1).Basis(0).MinWidth(0).Padding(7, 8).FontSize(13)
					height := float32(34)
					if editing {
						height = 62
					}
					input.Height(height).TextColor(p.text)
					focus := input.Focused() || m.focusDraft
					if m.editing != focus && m.picker == 0 {
						c.Invalidate()
					}
					m.editing = focus
					if m.focusDraft {
						input.Focus()
						m.focusDraft = false
					}
					if m.selectDraft {
						input.SetTextSelection(m.caretStart, m.caretEnd)
						m.selectDraft = false
					}
					if !editing {
						drawPost()
					}
				})
				if editing && a.profile != nil {
					ui.Row(c.Key("edit-actions")).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
						for i, label := range [2]string{"@", "☺"} {
							picker := ui.ButtonBase(c.Key(i)).Label(label).Size(26, 26).Radius(8).KeepFocus().Center()
							if picker.Hovered() {
								picker.Background(magazineOrange.Alpha(.06))
							}
							picker.Children(func() { ui.Text(c, label).FontSize(14).TextColor(magazineQuiet(p)) })
							if picker.Clicked() {
								m.caretStart, m.caretEnd = input.TextSelection()
								m.picker = i + 1
								if m.picker == 1 && m.mentionAsked == "" && len(m.mentionRows) == 0 {
									m.mentionAt = c.Now()
								}
								c.Invalidate()
							}
						}
						ui.Box(c).Grow(1)
						ui.Textf(c, "%d / 140", count).Font("Consolas").FontSize(9).TextColor(magazineQuiet(p)).SingleLine()
						drawPost()
					})
				}
			})
		})
	})
}

func (a *app) magazineLike(c *ui.Context, cm netease.Comment, color ui.Color) {
	s := &a.collectionSocial
	icon, label, on := iconHeart, "点赞", float32(0)
	if cm.Liked {
		icon, label, color, on = iconHeartFill, "取消赞", magazineOrange, 1
	}
	b := ui.ButtonBase(c).Label(fmt.Sprintf("%s %d", label, cm.LikedCount)).Disabled(a.profile == nil || s.pending[cm.ID]).Gap(3).Height(22).AlignItems(ui.Center).FocusRing(false)
	bounce := b.AnimateTo("liked", on, ui.Animation{Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: .42}})
	b.Children(func() {
		glyph := ui.Icon(c, icon).Size(14, 14).TextColor(color)
		if bounce > 1 && a.motion == motionFull {
			scale := min(1.22, 1+(bounce-1)*2)
			glyph.Scale(scale, scale)
		}
		ui.Text(c, magazineNumber(cm.LikedCount)).Font("Consolas").FontSize(11).FontFeatures("tnum").TextColor(color)
	})
	if b.Clicked() {
		a.collectionLike(cm)
	}
}

func (a *app) magazineAction(c *ui.Context, label string, ink ui.Color, disabled bool) bool {
	return a.magazineActionButton(c, label, ink, disabled).Clicked()
}

func (a *app) magazineActionButton(c *ui.Context, label string, ink ui.Color, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Label(label).Height(24).AlignSelf(ui.Start).AlignItems(ui.Center).Radius(6).Disabled(disabled)
	if b.Hovered() {
		b.Background(a.pal.hover)
	}
	if disabled {
		ink = a.pal.faint
	}
	b.Children(func() { ui.Text(c, label).FontSize(12).TextColor(ink).SingleLine() })
	return b
}

func magazineNumber(n int) string {
	s := strconv.Itoa(n)
	if n < 1000 {
		return s
	}
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

func magazineAge(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}
	d := max(0, now.Sub(time.UnixMilli(ms)))
	days := int(d / (24 * time.Hour))
	switch {
	case d < 10*time.Minute:
		return "JUST NOW"
	case days == 0:
		return fmt.Sprintf("%dH AGO", max(1, int(d/time.Hour)))
	case days == 1:
		return "YESTERDAY"
	case days < 7:
		return fmt.Sprintf("%dD AGO", days)
	case days < 30:
		return fmt.Sprintf("%dW AGO", days/7)
	default:
		return fmt.Sprintf("%dMO AGO", days/30)
	}
}

func magazineCardAge(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}
	days := max(0, int(now.Sub(time.UnixMilli(ms))/(24*time.Hour)))
	if days >= 30 {
		return fmt.Sprintf("♩ %dMO AGO", days/30)
	}
	if days > 0 {
		return fmt.Sprintf("♩ %dD AGO", days)
	}
	return "♩ TODAY"
}

func magazineArrival(c *ui.Context, at time.Time, duration time.Duration) float32 {
	t := clamp01(float32(c.Now().Sub(at)) / float32(duration))
	if t < 1 {
		c.AnimationFrame()
	}
	u := 1 - t
	return 1 - u*u*u
}

func (a *app) magazineFloat(c *ui.Context, row ui.Element, at time.Time, index int, card bool) {
	if a.motion != motionFull || at.IsZero() {
		return
	}
	delay, x, y := 20*time.Millisecond, float32(0), float32(-6)
	if card {
		delay, x, y = 36*time.Millisecond, 10, -3
	}
	at = at.Add(time.Duration(min(index, 8)) * delay)
	t := magazineArrival(c, at, 500*time.Millisecond)
	if t < 1 {
		row.Translate(x*(1-t), y*(1-t)).Opacity(clamp01(float32(c.Now().Sub(at)) / float32(500*time.Millisecond)))
	}
}

// One horizontal wave runs from the time and heart through the title, cover, and index.
func collectionRowWave(elapsed time.Duration, i, column int, opening bool) float32 {
	step, lag := 22, 45
	if !opening {
		step, lag = 18, 40
	}
	t := float64(elapsed-time.Duration(i*step+column*lag)*time.Millisecond) / float64(620*time.Millisecond)
	if t <= 0 || t >= 1 {
		return 0
	}
	var k float64
	switch {
	case t < .30:
		k = -math.Sin(t / .30 * math.Pi / 2)
	case t < .65:
		k = -1 + 1.25*(1-math.Cos((t-.30)/.35*math.Pi))/2
	default:
		k = .25 * (1 + math.Cos((t-.65)/.35*math.Pi)) / 2
	}
	if !opening {
		k = -k
	}
	return float32(k)
}
