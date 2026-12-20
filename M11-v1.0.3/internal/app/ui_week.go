package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// 听歌周报: the listener's weeks, Sunday to Saturday by NetEase's (Beijing's)
// clock, from the ledger Rhine keeps (listen_log.go) and NetEase's figures
// of how long (listen_netease.go): this week, the weeks before it, and all
// of it. The calendar has a page of the week, which opens it.

// weekState is what the page shows: which of its tabs, and in 往期 which
// week.
type weekState struct {
	tab  int
	pick int64 // the week 往期 shows, by its start; 0 for last week
}

const (
	weekTabNow = iota
	weekTabPast
	weekTabAll
)

// weekLength says seconds heard as "2 小时 47 分" or "35 分钟".
func weekLength(secs int) string {
	m := secs / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", m/60, m%60)
}

// weekRange names the week starting at start, as "11.23 – 11.29".
func weekRange(start time.Time) string {
	s := start.In(beijing)
	e := s.AddDate(0, 0, 6)
	return fmt.Sprintf("%d.%02d – %d.%02d", s.Month(), s.Day(), e.Month(), e.Day())
}

// weekNumber is the ISO week of the year the week from start is mostly in:
// that of its Monday, the week starting the Sunday before.
func weekNumber(start time.Time) int {
	_, n := start.In(beijing).AddDate(0, 0, 1).ISOWeek()
	return n
}

var weekdays = [7]string{"日", "一", "二", "三", "四", "五", "六"}

// weekdayOf is t's day of the week, 0 for Sunday, by Beijing's clock.
func weekdayOf(t time.Time) int {
	return int(t.In(beijing).Weekday())
}

// topArtists names the singers of r, the most played first, n of them at
// most.
func topArtists(r *weekReport, n int) string {
	var names []string
	for i := range r.artists[:min(n, len(r.artists))] {
		names = append(names, r.artists[i].Name)
	}
	return strings.Join(names, "、")
}

// weekPlayMark is the small round button at the foot of one of the week's
// first covers, its tile's click being its own: play, under the pointer;
// on the song playing, pause, or play while it is paused.
func weekPlayMark(c *ui.Context, hovered, current, playing bool) {
	const size = 26
	shown := ui.Box(c.Key("mark")).Absolute().Right(6).Bottom(6).Size(size, size).Radius(999).Center().PassThrough().
		Background(white).Shadow(0, 4, 10, -2, ui.RGBA(0, 0, 0, 0.35))
	on := shown.AnimateTo("on", b2f(hovered || current), ui.Snappy)
	shown.Opacity(on).AnimatePose(ui.Pose{Scale: 0.7 + 0.3*on}, ui.Snappy)
	icon := iconPlay
	if playing {
		icon = iconPause
	}
	shown.TextColor(ui.Hex("#1d1d1f")).Children(func() {
		// A play icon sits a little right of its middle, as it looks.
		m := ui.Icon(c, icon).Size(11, 11)
		if !playing {
			m.Margin(0, 0, 0, 1)
		}
	})
}

// The page.

// weekPage is 听歌周报: this week, the weeks before, or all of it, each
// over its songs.
func (a *app) weekPage(c *ui.Context) {
	if a.profile == nil {
		a.centered(c, "登录后才能查看听歌报告", nil)
		return
	}
	now := time.Now()
	switch a.week.tab {
	case weekTabPast:
		a.pastWeekPage(c, now)
	case weekTabAll:
		a.allListenPage(c, now)
	default:
		a.thisWeekPage(c, now)
	}
}

// weekInner is how wide the page's content is.
func (a *app) weekInner(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - 2*pagePad
}

// weekHead is the page's title, the line over it, and the tabs at its
// right.
func (a *app) weekHead(c *ui.Context, title, sub string) {
	ui.Row(c.Key("head")).Gap(20).AlignItems(ui.End).Justify(ui.SpaceBetween).Margin(0, 0, 18, 0).Children(func() {
		ui.Column(c).Gap(4).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4).MaxLines(1)
			ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6).MaxLines(1)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			tab := a.week.tab
			if a.segmented(c.Key("tabs"), &tab, "本周", "往期", "全部") && tab != a.week.tab {
				a.week.tab = tab
				if tab == weekTabAll {
					a.loadAllListening()
				}
			}
			l := &a.listen
			if pillButton(c.Key("refresh"), nil, "刷新", a.pal.hover.Over(a.pal.bg), a.pal.text).
				Disabled(l.syncing || l.allLoading).Clicked() {
				a.syncListening(true)
				if a.week.tab == weekTabAll {
					l.allAt = time.Time{}
					a.loadAllListening()
				}
			}
		})
	})
}

// weekCard is a panel of the page.
func (a *app) weekCard(c *ui.Context) ui.Element {
	bg := ui.RGBA(255, 255, 255, 0.55)
	if a.pal.dark {
		bg = ui.RGBA(255, 255, 255, 0.05)
	}
	return ui.Column(c).Padding(18, 20).Radius(20).Background(bg).Border(1, a.pal.hairline).Gap(12).MinWidth(0)
}

// weekCardTitle is a panel's title, with words at its right if any.
func (a *app) weekCardTitle(c *ui.Context, title, aside string) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, title).FontSize(16).FontWeight(700).MaxLines(1)
		if aside != "" {
			ui.Text(c, aside).FontSize(12).TextColor(a.pal.muted).MaxLines(1)
		}
	})
}

// weekTile is a figure of the page: what it is, the figure, and a line
// under it, with more under that if any.
func (a *app) weekTile(c *ui.Context, key, label, value, note string, more func()) {
	a.weekCard(c.Key(key)).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(a.pal.muted).MaxLines(1)
		ui.Text(c, value).FontSize(26).FontWeight(700).LetterSpacing(-0.5).FontFeatures("tnum").MaxLines(1)
		if more != nil {
			more()
		}
		if note != "" {
			ui.Text(c, note).FontSize(12.5).TextColor(a.pal.muted).MaxLines(2)
		}
	})
}

// weekGrid lays out cells in as many columns as fit cells minW wide, most
// at most.
func (a *app) weekGrid(c *ui.Context, key string, minW float32, most int, cells func()) {
	n := max(1, min(most, int((a.weekInner(c)+14)/(minW+14))))
	ui.Grid(c.Key(key)).Columns(n).GapX(14).GapY(14).Margin(0, 0, 14, 0).Children(cells)
}

// weekSection is a title over part of the page.
func (a *app) weekSection(c *ui.Context, title, aside string) {
	ui.Row(c).Gap(10).AlignItems(ui.End).Justify(ui.SpaceBetween).Margin(16, 0, 12, 0).Children(func() {
		ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		if aside != "" {
			ui.Text(c, aside).FontSize(12).TextColor(a.pal.muted)
		}
	})
}

// weekNote is a line saying where the page's figures come from.
func (a *app) weekNote(c *ui.Context, text string) {
	ui.Row(c.Key("note")).Gap(8).AlignItems(ui.Start).Padding(12, 16).Radius(14).Background(a.pal.hover).Margin(4, 0, 22, 0).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).Shrink(0).TextColor(a.pal.muted).Margin(2, 0, 0, 0)
		ui.Text(c, text).FontSize(12.5).LineHeight(1.5).TextColor(a.pal.muted).Grow(1).Shrink(1).MinWidth(0)
	})
}

// weekPlayButtons are the buttons that play the week's songs, in order or
// shuffled.
func (a *app) weekPlayButtons(c *ui.Context, tracks []music.Track) {
	p := a.pal
	ui.Row(c.Key("buttons")).Gap(10).Wrap().Margin(0, 0, 18, 0).Children(func() {
		if pillButton(c.Key("play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
			a.playList(tracks, false)
		}
		if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
			a.playList(tracks, true)
		}
	})
}

// thisWeekPage is the week now is in.
func (a *app) thisWeekPage(c *ui.Context, now time.Time) {
	start := weekStartOf(now)
	r := a.report(start)
	tracks := a.ledgerTracks(a.weekTracks(r))
	today := weekdayOf(now)
	header := func(c *ui.Context) {
		sub := fmt.Sprintf("%s · 第 %d 周", weekRange(start), weekNumber(start))
		if left := 6 - today; left > 0 {
			sub += fmt.Sprintf(" · 还剩 %d 天", left)
		} else {
			sub += " · 今天是最后一天"
		}
		a.weekHead(c, "本周听歌", sub)
		if len(r.songs) == 0 {
			a.empty(c, "这周还没有听歌记录")
			return
		}
		a.weekPlayButtons(c, tracks)
		last := a.report(start.AddDate(0, 0, -7))
		secs, days, ne := a.weekHeard(r)
		_, lastDays, lastNE := a.weekHeard(last)
		a.weekFigures(c, r, secs, ne, sameSpanChange(r, last, days, lastDays, ne, lastNE, today, now))
		a.weekTime(c, r, &days, &lastDays, today)
		a.weekRanks(c, r, tracks)
		a.weekFacts(c, r, now)
		a.weekNote(c, "按北京时间算一周（周日到周六）。这周在 Rhine 听的歌都计入了"+accountSourceName()+"时，时长和每天的分钟数用"+accountSourceName()+"「听歌足迹」的数字，几分钟后更新；否则按 Rhine 记下的算。歌曲、歌手、专辑按逐次播放记录，手机等其他设备从"+accountSourceName()+"补记，满 30 秒才算。")
		a.weekSection(c, "这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
	}
	a.toolRows(c, tracks, true, header)
}

// pastWeekPage is one of the weeks before this one, chosen from a strip of
// them.
func (a *app) pastWeekPage(c *ui.Context, now time.Time) {
	l := a.ledger()
	weeks := listenWeeks(l.plays, now)
	weeks = weeks[:len(weeks)-1] // not this one
	header := func(c *ui.Context) {
		sub := "还没有往期记录"
		if len(weeks) > 0 {
			sub = fmt.Sprintf("记录了 %d 周 · 从 %s 开始", len(weeks), weeks[0].Format("2006.01.02"))
		}
		a.weekHead(c, "往期", sub)
	}
	if len(weeks) == 0 {
		a.toolRows(c, nil, true, func(c *ui.Context) {
			header(c)
			a.empty(c, "上周及以前还没有听歌记录，过完这周就有了")
		})
		return
	}
	pick := weeks[len(weeks)-1]
	for _, w := range weeks {
		if w.Unix() == a.week.pick {
			pick = w
		}
	}
	r := a.report(pick)
	tracks := a.ledgerTracks(a.weekTracks(r))
	before := a.report(pick.AddDate(0, 0, -7))
	a.toolRows(c, tracks, true, func(c *ui.Context) {
		header(c)
		a.weekStrip(c, weeks, pick)
		a.weekPicker(c, weeks, pick, r, tracks)
		if len(r.songs) == 0 {
			a.empty(c, "这一周没有听歌记录")
			return
		}
		secs, days, ne := a.weekHeard(r)
		beforeSecs, beforeDays, beforeNE := a.weekHeard(before)
		change := ""
		if d := percentChange(secs, beforeSecs); d != "" && ne == beforeNE {
			change = "比前一周 " + d
		}
		a.weekFigures(c, r, secs, ne, change)
		a.weekTime(c, r, &days, &beforeDays, -1)
		a.weekRanks(c, r, tracks)
		a.weekFacts(c, r, now)
		a.weekSection(c, "这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
	})
}

// weekStrip is the last weeks, each a bar as long as it was listened to:
// one clicked shows it.
func (a *app) weekStrip(c *ui.Context, weeks []time.Time, pick time.Time) {
	shown := weeks[max(0, len(weeks)-12):]
	most := 1
	for _, w := range shown {
		secs, _, _ := a.weekHeard(a.report(w))
		most = max(most, secs)
	}
	p := a.pal
	a.weekCard(c.Key("strip")).Margin(0, 0, 16, 0).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.End).Height(118).Children(func() {
			for _, w := range shown {
				r := a.report(w)
				secs, _, _ := a.weekHeard(r)
				on := w.Equal(pick)
				b := ui.ButtonBase(c.Key(w.Unix())).Column().Grow(1).Basis(0).MinWidth(0).MaxWidth(64).Height(118).Justify(ui.End).AlignItems(ui.Stretch).Gap(5).
					Label(weekRange(w) + " · " + weekLength(secs))
				hovered := b.Hovered()
				b.Children(func() {
					ui.Text(c, fmt.Sprintf("%.1f", float32(secs)/3600)).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted).TextAlign(ui.Center).SingleLine()
					fill := p.accent.Alpha(0.45)
					if on {
						fill = p.accent
					} else if hovered {
						fill = p.accent.Alpha(0.65)
					}
					bar := ui.Box(c).FillWidth().Height(max(4, 80*float32(secs)/float32(most))).Radius(8).Background(fill)
					if r.partial {
						bar.Background(fill.Alpha(0.25)).Border(1, fill).BorderStyle(ui.BorderDashed)
					}
					label := ui.Text(c, fmt.Sprintf("%d.%02d", w.Month(), w.Day())).FontSize(11).FontFeatures("tnum").TextAlign(ui.Center).SingleLine()
					if on {
						label.FontWeight(700)
					} else {
						label.TextColor(p.muted)
					}
				})
				if b.Clicked() {
					a.week.pick = w.Unix()
				}
			}
		})
		ui.Text(c, "柱子是每周听了几个小时；虚线的周在开始记录之前，只有每首歌的最后一次播放。").FontSize(12).TextColor(p.muted)
	})
}

// weekPicker is the week shown, the buttons to the ones beside it, and
// what can be done with it.
func (a *app) weekPicker(c *ui.Context, weeks []time.Time, pick time.Time, r *weekReport, tracks []music.Track) {
	at := 0
	for i, w := range weeks {
		if w.Equal(pick) {
			at = i
		}
	}
	p := a.pal
	ui.Row(c.Key("picker")).Gap(12).Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(0, 0, 16, 0).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			prev := iconButton(c.Key("prev"), iconBack, 16, p.text, "上一周").Disabled(at == 0)
			if prev.Clicked() && at > 0 {
				a.week.pick = weeks[at-1].Unix()
			}
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, weekRange(pick)).FontSize(22).FontWeight(700).FontFeatures("tnum")
				ui.Textf(c, "第 %d 周", weekNumber(pick)).FontSize(12).TextColor(p.muted)
			})
			next := iconButton(c.Key("next"), iconForward, 16, p.text, "下一周").Disabled(at == len(weeks)-1)
			if next.Clicked() && at < len(weeks)-1 {
				a.week.pick = weeks[at+1].Unix()
			}
			chip := "已结束"
			if r.partial {
				chip = "补记 · 只有每首歌最后一次"
			}
			ui.Text(c, chip).FontSize(12).FontWeight(600).Padding(5, 10).Radius(999).Background(p.accent.Alpha(0.14))
		})
		if len(tracks) == 0 {
			return
		}
		ui.Row(c).Gap(10).Children(func() {
			if pillButton(c.Key("play"), iconPlay, "播放这一周", p.accent, p.onAccent).Clicked() {
				a.playList(tracks, false)
			}
			if pillButton(c.Key("save"), iconListPlus, "存为歌单", p.hover.Over(p.bg), p.text).Clicked() {
				a.newPlaylistOf(tracks)
				if a.naming.open {
					a.naming.name = "听歌周报 " + weekRange(pick)
				}
			}
		})
	})
}

// sameSpanChange says how this week compares with the same part of the one
// before, or "" when it cannot: nothing to compare with, or one week's
// figures NetEase's and the other's the ledger's. NetEase gives whole days,
// so with its figures the same part is the days up to yesterday.
func sameSpanChange(r, last *weekReport, days, lastDays [7]int, ne, lastNE bool, today int, now time.Time) string {
	if ne != lastNE {
		return ""
	}
	cur, before, label := r.secs, last.secsUntil(now.AddDate(0, 0, -7)), "比上周同期 "
	if ne {
		cur, before = 0, 0
		for i := range today {
			cur += days[i]
			before += lastDays[i]
		}
	}
	if d := percentChange(cur, before); d != "" {
		return label + d
	}
	return ""
}

func percentChange(secs, before int) string {
	if before <= 0 {
		return ""
	}
	p := (secs - before) * 100 / before
	if p >= 0 {
		return fmt.Sprintf("+%d%%", p)
	}
	return fmt.Sprintf("%d%%", p)
}

// weekFigures is the week's four figures: how long, how many songs, how
// many new and where they were played. secs is how long, ne whether that is
// NetEase's figure, and change how it compares, if it can.
func (a *app) weekFigures(c *ui.Context, r *weekReport, secs int, ne bool, change string) {
	p := a.pal
	a.weekGrid(c, "figures", 200, 4, func() {
		note := "按实际听的秒数"
		if ne {
			note = accountSourceName()
		}
		if change != "" {
			note += " · " + change
		}
		a.weekTile(c, "time", "听歌时长", weekLength(secs), note, nil)
		a.weekTile(c, "songs", "听过的歌", fmt.Sprintf("%d 首", len(r.songs)), fmt.Sprintf("%d 位歌手 · 共播放 %d 次", len(r.artists), r.count), nil)
		if r.freshKnown {
			a.weekTile(c, "fresh", "新发现", fmt.Sprintf("%d 首", r.fresh), "这周第一次听到的歌", nil)
		} else {
			liked := 0
			for i := range r.songs {
				if a.isLiked(&r.songs[i].Track) {
					liked++
				}
			}
			a.weekTile(c, "liked", "红心的歌", fmt.Sprintf("%d 首", liked), fmt.Sprintf("占这周听过的 %d%%", liked*100/max(1, len(r.songs))), nil)
		}
		n := r.phone + r.computer
		value, note := "—", ""
		if n > 0 {
			pc := (r.computer*100 + n/2) / n
			value, note = fmt.Sprintf("电脑 %d%%", pc), fmt.Sprintf("手机 %d%%", 100-pc)
		}
		a.weekTile(c, "devices", "在哪听", value, note, func() {
			if n == 0 {
				return
			}
			ui.Row(c).Height(8).Radius(999).ClipY().Background(p.hover).Children(func() {
				if r.computer > 0 {
					ui.Box(c).Grow(float32(r.computer)).Basis(0).Height(8).Background(p.accent)
				}
				if r.phone > 0 {
					ui.Box(c).Grow(float32(r.phone)).Basis(0).Height(8).Background(p.accent.Alpha(0.35))
				}
			})
		})
	})
}

// weekTime is how long each day was listened to, beside the week before's
// and, today being in the week (not -1), with the days to come flat; and
// the hours of the day the plays started at.
func (a *app) weekTime(c *ui.Context, r *weekReport, days, last *[7]int, today int) {
	p := a.pal
	a.weekGrid(c, "when", 380, 2, func() {
		a.weekCard(c.Key("days")).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "每天听了多久").FontSize(16).FontWeight(700)
				ui.Row(c).Gap(12).Children(func() {
					weekLegend(c, p.accent, "这周", p.muted)
					weekLegend(c, p.text.Alpha(0.14), "前一周", p.muted)
				})
			})
			most := 1
			for i := range 7 {
				most = max(most, days[i], last[i])
			}
			const tall = 120
			ui.Row(c).Height(tall + 18).Gap(6).AlignItems(ui.End).Children(func() {
				for i := range 7 {
					ui.Column(c.Key(i)).Grow(1).Basis(0).Height(tall + 18).Justify(ui.End).AlignItems(ui.Center).Gap(4).
						Tooltip(fmt.Sprintf("周%s · %s", weekdays[i], weekLength(days[i]))).Children(func() {
						if days[i] > 0 {
							ui.Text(c, fmt.Sprint(days[i]/60)).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted)
						}
						ui.Row(c).Gap(3).AlignItems(ui.End).Height(tall).Children(func() {
							ui.Box(c).Width(8).Height(max(2, tall*float32(last[i])/float32(most))).Radius(3).Background(p.text.Alpha(0.14))
							if today >= 0 && i > today {
								ui.Box(c).Width(14).Height(8).Radius(4).Border(1, p.faint).BorderStyle(ui.BorderDashed)
								return
							}
							fill := p.accent.Alpha(0.6)
							if i == today {
								fill = p.accent
							}
							ui.Box(c).Width(14).Height(max(2, tall*float32(days[i])/float32(most))).Radius(4).Background(fill)
						})
					})
				}
			})
			ui.Row(c).Gap(6).Children(func() {
				for i := range 7 {
					t := ui.Text(c, weekdays[i]).Grow(1).Basis(0).FontSize(12).TextAlign(ui.Center)
					if i == today {
						t.FontWeight(700)
					} else {
						t.TextColor(p.muted)
					}
				}
			})
			ui.Text(c, "柱子上的数字是分钟").FontSize(11.5).TextColor(p.muted)
		})
		a.weekCard(c.Key("hours")).Children(func() {
			ui.Text(c, "一天里什么时候听").FontSize(16).FontWeight(700)
			most := 1
			for _, n := range r.hours {
				most = max(most, n)
			}
			ui.Row(c).Height(64).Gap(3).Children(func() {
				for h, n := range r.hours {
					fill := p.hover
					if n > 0 {
						fill = p.accent.Alpha(0.15 + 0.85*float32(n)/float32(most))
					}
					ui.Box(c.Key(h)).Grow(1).Basis(0).Height(64).Radius(4).Background(fill).Tooltip(fmt.Sprintf("%d 点 · %d 首", h, n))
				}
			})
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for _, h := range []int{0, 6, 12, 18, 24} {
					ui.Textf(c, "%d 点", h).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
				}
			})
			peak, night := 0, 0
			for h, n := range r.hours {
				if n > r.hours[peak] {
					peak = h
				}
				if h >= 22 || h < 5 {
					night += n
				}
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				weekChip(c, p, fmt.Sprintf("最常在 %d 点前后听", peak))
				if r.count > 0 {
					weekChip(c, p, fmt.Sprintf("夜里（22 点到 5 点）听的占 %d%%", night*100/r.count))
				}
			})
			ui.Text(c, "按这台电脑的时间").FontSize(11.5).TextColor(p.muted)
		})
	})
}

func weekLegend(c *ui.Context, fill ui.Color, label string, color ui.Color) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(10, 10).Radius(3).Background(fill)
		ui.Text(c, label).FontSize(12).TextColor(color)
	})
}

func weekChip(c *ui.Context, p palette, text string) {
	ui.Text(c, text).FontSize(12.5).Padding(5, 11).Radius(999).Background(p.accent.Alpha(0.12))
}

// weekRanks is the week's first ten songs as bars as long as they were
// played, each playing the week from it; its singers and its albums.
func (a *app) weekRanks(c *ui.Context, r *weekReport, tracks []music.Track) {
	p := a.pal
	a.weekSection(c, "最常听的歌", "次数 · 听了多久")
	top := max(1, r.songs[0].Plays)
	cols := 1
	if a.weekInner(c) >= 760 {
		cols = 2
	}
	ui.Grid(c.Key("top-ten")).Columns(cols).GapX(32).GapY(6).Margin(0, 0, 18, 0).Children(func() {
		for i := range min(10, len(r.songs)) {
			s := &r.songs[i]
			b := ui.ButtonBase(c.Key(playKey(&s.Track))).Row().Gap(12).AlignItems(ui.Center).Padding(4).Radius(8).MinWidth(0).Label("播放 " + s.Track.Name)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				ui.Text(c, fmt.Sprint(i+1)).Width(20).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(p.muted)
				ui.Box(c).Size(40, 40).Radius(8).Shrink(0).ClipY().Children(func() {
					a.coverFill(c, s.Track.Album.ImageURL, 100, 8)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
					ui.Row(c).Gap(8).Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, s.Track.Name).FontSize(13.5).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
						ui.Textf(c, "%d 次 · %s", s.Plays, weekLength(s.Secs)).FontSize(12).FontFeatures("tnum").TextColor(p.muted).SingleLine().Shrink(0)
					})
					ui.Box(c).Height(4).Radius(999).Background(p.hover).Children(func() {
						ui.Box(c).Absolute().Top(0).Left(0).Bottom(0).WidthPercent(100 * float32(s.Plays) / float32(top)).Radius(999).Background(p.accent)
					})
				})
			})
			if b.Clicked() {
				a.playWeekTrack(tracks, i)
			}
		}
	})
	a.weekGrid(c, "people", 380, 2, func() {
		a.weekCard(c.Key("artists")).Children(func() {
			a.weekCardTitle(c, "最常听的歌手", "")
			for i := range min(5, len(r.artists)) {
				ar := r.artists[i]
				a.weekNameRow(c, &ar, func() {
					if !ar.Ref.IsZero() {
						a.open(route{page: pageArtist, ref: ar.Ref})
					}
				})
			}
		})
		a.weekCard(c.Key("albums")).Children(func() {
			a.weekCardTitle(c, "最常听的专辑", "")
			ui.Grid(c).Columns(4).GapX(12).GapY(12).Children(func() {
				for i := range min(4, len(r.albums)) {
					al := r.albums[i]
					b := ui.ButtonBase(c.Key(al.Name)).Column().Gap(6).MinWidth(0).Label(al.Name)
					up := b.AnimateTo("up", b2f(b.Hovered()), ui.Snappy)
					b.Children(func() {
						ui.Box(c).FillWidth().AspectRatio(1).Radius(14).ClipY().Translate(0, -2*up).Shadow(0, 6, 14, -6, p.cardShade).Children(func() {
							a.coverFill(c, al.Cover, 200, 12)
						})
						ui.Text(c, al.Name).FontSize(12.5).FontWeight(600).SingleLine()
						ui.Textf(c, "%d 次 · %d 首", al.Plays, al.Songs).FontSize(11.5).TextColor(p.muted).SingleLine()
					})
					if b.Clicked() && !al.Ref.IsZero() {
						a.open(route{page: pageAlbum, ref: al.Ref})
					}
				}
			})
		})
	})
}

// nameStatKey keys a row of nameStat.
type nameStatKey struct {
	ref  music.Ref
	name string
}

// weekNameRow is a singer: a cover of theirs, round, their name, their
// songs, and their plays; clicked, open.
func (a *app) weekNameRow(c *ui.Context, n *nameStat, open func()) {
	p := a.pal
	// By ID and name: two singers may share a name, or have no ID.
	b := ui.ButtonBase(c.Key(nameStatKey{n.Ref, n.Name})).Row().Gap(12).AlignItems(ui.Center).Padding(3).Radius(8).Label(n.Name)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Box(c).Size(36, 36).Radius(999).Shrink(0).ClipY().Children(func() {
			a.coverFill(c, n.Cover, 100, 18)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, n.Name).FontSize(13.5).FontWeight(600).SingleLine()
			ui.Textf(c, "%d 首", n.Songs).FontSize(12).TextColor(p.muted)
		})
		ui.Textf(c, "%d 次", n.Plays).FontSize(13).FontFeatures("tnum").TextColor(p.muted)
	})
	if b.Clicked() {
		open()
	}
}

// weekFacts are the small things of the week: the latest play at night,
// the song played most in one day, where Rhine's plays came from, and the
// days in a row.
func (a *app) weekFacts(c *ui.Context, r *weekReport, now time.Time) {
	p := a.pal
	days := listenDays(a.ledger().plays)
	streak, from := streakTo(days, now)
	if r.late == nil && r.loop.Plays < 2 && len(r.sources) == 0 && streak < 2 {
		return
	}
	a.weekSection(c, "这周的小事", "")
	a.weekGrid(c, "facts", 220, 4, func() {
		if r.late != nil {
			t := r.late.at().In(time.Local)
			a.weekFact(c, "late", iconMoonStar, "最晚的一次", fmt.Sprintf("周%s %02d:%02d", weekdays[weekdayOf(t)], t.Hour(), t.Minute()), "还在听《"+r.late.Track.Name+"》")
		}
		if r.loop.Plays >= 2 {
			a.weekFact(c, "loop", iconRepeat, "一天里循环最多", r.loop.Track.Name, fmt.Sprintf("周%s听了 %d 次", weekdays[weekdayOf(r.loopDay)], r.loop.Plays))
		}
		if len(r.sources) > 0 {
			a.weekCard(c.Key("sources")).Gap(10).Children(func() {
				ui.Text(c, "从哪儿点开的").FontSize(12.5).FontWeight(600).TextColor(p.muted)
				total := 0
				for _, s := range r.sources {
					total += s.Plays
				}
				shown := r.sources[:min(4, len(r.sources))]
				rest := total
				for _, s := range shown {
					rest -= s.Plays
				}
				alphas := []float32{1, 0.66, 0.4, 0.22}
				ui.Row(c).Height(10).Radius(999).ClipY().Gap(2).Children(func() {
					for i, s := range shown {
						ui.Box(c).Grow(float32(s.Plays)).Basis(0).Height(10).Background(p.accent.Alpha(alphas[i]))
					}
					if rest > 0 {
						ui.Box(c).Grow(float32(rest)).Basis(0).Height(10).Background(p.text.Alpha(0.12))
					}
				})
				ui.Grid(c).Columns(2).GapX(10).GapY(6).Children(func() {
					for i, s := range shown {
						weekLegend(c, p.accent.Alpha(alphas[i]), fmt.Sprintf("%s %d%%", s.Name, s.Plays*100/total), p.text)
					}
					if rest > 0 {
						weekLegend(c, p.text.Alpha(0.12), fmt.Sprintf("其他 %d%%", rest*100/total), p.text)
					}
				})
				ui.Text(c, "只算在 Rhine 里听的").FontSize(11.5).TextColor(p.muted)
			})
		}
		if streak >= 2 {
			a.weekFact(c, "streak", iconFlame, "连续听歌", fmt.Sprintf("%d 天", streak), fmt.Sprintf("从 %d.%02d 起每天都听", from.Month(), from.Day()))
		}
	})
}

// weekFact is one of the week's small things.
func (a *app) weekFact(c *ui.Context, key string, icon *ui.SVG, label, value, note string) {
	p := a.pal
	a.weekCard(c.Key(key)).Gap(6).Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(p.accent)
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(p.muted)
		ui.Text(c, value).FontSize(20).FontWeight(700).MaxLines(1)
		ui.Text(c, note).FontSize(12.5).TextColor(p.muted).MaxLines(2)
	})
}

// allListenPage is all of the listener's listening: NetEase's total and
// all-time ranking, and what Rhine kept.
func (a *app) allListenPage(c *ui.Context, now time.Time) {
	l := a.ledger()
	a.loadAllListening()
	tracks := a.ledgerTracks(a.allTracks())
	days := listenDays(l.plays)
	a.toolRows(c, tracks, true, func(c *ui.Context) {
		a.weekHead(c, "全部听歌记录", accountSourceName()+"账号的数据 + Rhine 自己记下的")
		a.allFigures(c, l, days, now)
		a.allCalendar(c, days, l.since, now)
		a.allRanks(c, l, tracks)
		a.weekNote(c, "「累计听过」和「历史最常听」来自"+accountSourceName()+"账号，含手机上听的；在 Rhine 里听的，打开「计入"+accountSourceName()+"听歌记录」后才算进去。时长、天数和日历是 Rhine 自己记下的。")
		if len(tracks) > 0 {
			a.weekSection(c, "历史最常听的歌", fmt.Sprintf(accountSourceName()+"「所有时间」排行 · %d 首", len(tracks)))
		}
	})
}

// allFigures is NetEase's total, with the next round number, and the
// ledger's figures.
func (a *app) allFigures(c *ui.Context, l *listenState, days map[int64]int, now time.Time) {
	p := a.pal
	secs, songs := 0, map[string]bool{}
	for i := range l.plays {
		secs += l.plays[i].Secs
		songs[playKey(&l.plays[i].Track.Track)] = true
	}
	var best time.Time
	bestSecs := 0
	var week time.Time
	weekSecs := 0
	for _, play := range l.plays {
		start := weekStartOf(play.at())
		if !start.Equal(week) {
			week, weekSecs = start, 0
		}
		weekSecs += play.Secs
		if weekSecs > bestSecs {
			best, bestSecs = week, weekSecs
		}
	}
	first := now
	if len(l.plays) > 0 {
		first = l.plays[0].at()
	}
	span := int(dayStartOf(now).Sub(dayStartOf(first))/(24*time.Hour)) + 1
	a.weekGrid(c, "all", 300, 2, func() {
		ui.Column(c.Key("hero")).Padding(22, 24).Radius(20).Gap(10).Background(p.accent).TextColor(p.onAccent).Justify(ui.Center).Children(func() {
			ui.Text(c, "这个账号在"+accountSourceName()+"累计听过").FontSize(13).Opacity(0.85)
			total := l.total.Songs
			if !l.totalKnown {
				label := "暂未读到累计数据"
				if l.allLoading {
					label = "正在读取…"
				}
				ui.Text(c, label).FontSize(28).FontWeight(700)
				return
			}
			ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
				ui.Text(c, groupDigits(total)).FontSize(48).FontWeight(800).LetterSpacing(-1).FontFeatures("tnum")
				ui.Text(c, "首").FontSize(18).Margin(0, 0, 8, 0)
			})
			next := (total/1000 + 1) * 1000
			ui.Box(c).Height(8).Radius(999).Background(p.onAccent.Alpha(0.22)).Children(func() {
				ui.Box(c).Absolute().Top(0).Left(0).Bottom(0).WidthPercent(float32(total%1000) / 10).Radius(999).Background(p.onAccent)
			})
			line := fmt.Sprintf("再听 %d 首就到 %s 首", next-total, groupDigits(next))
			if l.total.Days > 0 {
				line += fmt.Sprintf(" · 注册第 %s 天", groupDigits(l.total.Days))
			}
			ui.Text(c, line).FontSize(13).Opacity(0.9)
		})
		ui.Grid(c.Key("mine")).Columns(2).GapX(14).GapY(14).Children(func() {
			since := time.UnixMilli(l.since).In(beijing)
			a.weekTile(c, "secs", "Rhine 记下的时长", weekLength(secs), fmt.Sprintf("%d.%02d.%02d 起逐次记录", since.Year(), since.Month(), since.Day()), nil)
			a.weekTile(c, "count", "播放次数", groupDigits(len(l.plays))+" 次", groupDigits(len(songs))+" 首不同的歌", nil)
			a.weekTile(c, "days", "听歌的天数", fmt.Sprintf("%d / %d 天", len(days), span), fmt.Sprintf("最长连续 %d 天", longestStreak(days)), nil)
			if bestSecs > 0 {
				a.weekTile(c, "best", "听得最多的一周", fmt.Sprintf("%d.%02d 那周", best.Month(), best.Day()), weekLength(bestSecs), nil)
			} else {
				a.weekTile(c, "best", "听得最多的一周", "—", "", nil)
			}
		})
	})
}

// groupDigits writes n with commas, as 10,016.
func groupDigits(n int) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// allCalendar is the last 26 weeks, a column each, a square a day as dark
// as it was listened to; the days before the ledger began are outlined.
func (a *app) allCalendar(c *ui.Context, days map[int64]int, since int64, now time.Time) {
	p := a.pal
	const weeks = 26
	first := weekStartOf(now).AddDate(0, 0, -7*(weeks-1))
	today := dayStartOf(now)
	sinceDay := dayStartOf(time.UnixMilli(since))
	most := 1
	for _, s := range days {
		most = max(most, s)
	}
	a.weekCard(c.Key("calendar")).Margin(0, 0, 14, 0).Children(func() {
		ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "每天听了多少").FontSize(16).FontWeight(700)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "少").FontSize(11.5).TextColor(p.muted)
				for _, k := range []float32{0, 0.25, 0.5, 0.75, 1} {
					fill := p.hover
					if k > 0 {
						fill = p.accent.Alpha(0.15 + 0.85*k)
					}
					ui.Box(c).Size(11, 11).Radius(3).Background(fill)
				}
				ui.Text(c, "多").FontSize(11.5).TextColor(p.muted)
			})
		})
		ui.Row(c).Gap(4).Children(func() {
			for w := range weeks {
				ui.Column(c.Key(w)).Grow(1).Basis(0).Gap(4).MaxWidth(20).Children(func() {
					for d := range 7 {
						day := first.AddDate(0, 0, 7*w+d)
						cell := ui.Box(c.Key(d)).FillWidth().AspectRatio(1).Radius(3)
						s := days[day.Unix()]
						tip := fmt.Sprintf("%d.%02d · %s", day.Month(), day.Day(), weekLength(s))
						switch {
						case day.After(today):
						case day.Before(sinceDay) && s == 0:
							cell.Border(1, p.hairline)
							tip = fmt.Sprintf("%d.%02d · 还没开始记录", day.Month(), day.Day())
						case s == 0:
							cell.Background(p.hover)
						default:
							cell.Background(p.accent.Alpha(0.15 + 0.85*float32(s)/float32(most)))
						}
						cell.Tooltip(tip)
					}
				})
			}
		})
		ui.Text(c, "最近 26 周，一列一周，从上到下是周日到周六（北京时间）。").FontSize(11.5).TextColor(p.muted)
	})
}

// allRanks is NetEase's all-time first eight as bars, and the singers its
// hundred add up to.
func (a *app) allRanks(c *ui.Context, l *listenState, tracks []music.Track) {
	p := a.pal
	if len(l.all) == 0 {
		if l.allLoading {
			a.empty(c, "正在读取"+accountSourceName()+"的历史排行…")
		}
		return
	}
	a.weekGrid(c, "ranks", 380, 2, func() {
		a.weekCard(c.Key("all-top")).Children(func() {
			a.weekCardTitle(c, "历史最常听", accountSourceName()+"「所有时间」排行")
			top := max(1, l.all[0].Plays)
			for i := range min(8, len(l.all)) {
				s := &l.all[i]
				b := ui.ButtonBase(c.Key(s.Track.ID)).Row().Gap(12).AlignItems(ui.Center).Padding(3).Radius(8).Label("播放 " + s.Track.Name)
				if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() {
					ui.Text(c, fmt.Sprint(i+1)).Width(18).FontSize(13).FontWeight(700).FontFeatures("tnum").TextColor(p.muted)
					ui.Box(c).Size(36, 36).Radius(8).Shrink(0).ClipY().Children(func() {
						a.coverFill(c, s.Track.Album.ImageURL, 100, 8)
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
						ui.Row(c).Gap(8).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, s.Track.Name).FontSize(13.5).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
							ui.Textf(c, "%d 次", s.Plays).FontSize(12).FontFeatures("tnum").TextColor(p.muted).Shrink(0)
						})
						ui.Box(c).Height(4).Radius(999).Background(p.hover).Children(func() {
							ui.Box(c).Absolute().Top(0).Left(0).Bottom(0).WidthPercent(100 * float32(s.Plays) / float32(top)).Radius(999).Background(p.accent)
						})
					})
				})
				if b.Clicked() {
					a.playWeekTrack(tracks, i)
				}
			}
		})
		a.weekCard(c.Key("all-artists")).Children(func() {
			a.weekCardTitle(c, "一直在听的歌手", "按历史排行加起来")
			artists := rankedArtists(l.all)
			for i := range min(8, len(artists)) {
				ar := artists[i]
				a.weekNameRow(c, &ar, func() {
					if !ar.Ref.IsZero() {
						a.open(route{page: pageArtist, ref: ar.Ref})
					}
				})
			}
		})
	})
}

// weekdayShort names t's day of the week in one character, 一 to 日.
func weekdayShort(t time.Time) string {
	return [...]string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
}

func (a *app) playWeekTrack(tracks []music.Track, i int) {
	play := func() {
		if a.settings.ClickAdds {
			a.pl.PlayNow(tracks[i])
		} else {
			a.pl.PlayQueue(tracks, i)
		}
	}
	if looksUnplayable(&tracks[i]) {
		a.greyIntent++
		a.playGrey(tracks, i, func(song music.Track) {
			if a.settings.ClickAdds {
				a.pl.PlayNow(song)
			} else {
				tracks[i] = song
				a.pl.PlayQueue(tracks, i)
			}
		})
		return
	}
	play()
}
