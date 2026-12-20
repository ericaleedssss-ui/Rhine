package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

type dailyHistoryState struct {
	days     music.HistoryDays
	loaded   bool
	busy     bool
	err      error
	selected string
	byDate   map[string]*dailyHistoryDate
}

type dailyHistoryDate struct {
	songs []music.Track
	busy  bool
	err   error
}

func (a *app) loadDailyHistory() {
	h := &a.dailyHistory
	if a.profile == nil || h.busy || h.loaded {
		return
	}
	gen := a.accountScope.Current()
	h.busy, h.err = true, nil
	go func() {
		var days music.HistoryDays
		d := accountExtensions().Discover
		var err error
		if d == nil {
			err = music.ErrUnsupported
		} else {
			ctx, cancel := sourceContext()
			defer cancel()
			var got *music.HistoryDays
			got, err = d.HistoryDates(ctx)
			if got != nil {
				days = *got
			}
		}
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			h.days, h.err, h.busy, h.loaded = days, err, false, err == nil
			if len(days.Dates) > 0 {
				a.selectDailyHistoryDate(days.Dates[0])
			}
		})
	}()
}

func (a *app) selectDailyHistoryDate(date string) {
	h := &a.dailyHistory
	h.selected = date
	if d := h.byDate[date]; d != nil && (d.busy || d.err == nil) {
		return
	}
	if h.byDate == nil {
		h.byDate = make(map[string]*dailyHistoryDate)
	}
	d := &dailyHistoryDate{busy: true}
	h.byDate[date] = d
	gen := a.accountScope.Current()
	go func() {
		var songs []music.Track
		disc := accountExtensions().Discover
		var err error
		if disc == nil {
			err = music.ErrUnsupported
		} else {
			ctx, cancel := sourceContext()
			defer cancel()
			songs, err = disc.HistoryDaily(ctx, date)
			music.FromSource(accountSource, songs)
		}
		a.post(func() {
			if gen == a.accountScope.Current() {
				d.songs, d.err, d.busy = songs, err, false
			}
		})
	}()
}

func (a *app) dailyHistoryPage(c *ui.Context) {
	if a.profile == nil {
		a.centered(c, "登录后可查看历史日推", nil)
		return
	}
	h, p := &a.dailyHistory, a.pal
	var songs []music.Track
	d := h.byDate[h.selected]
	if d != nil {
		songs = d.songs
	}
	header := func(c *ui.Context) {
		ui.Column(c).Gap(12).Padding(0, 12, 24, 12).Children(func() {
			ui.Text(c, "历史日推").FontSize(30).FontWeight(800).LetterSpacing(-0.6)
			if h.days.Note != "" {
				ui.Text(c, h.days.Note).FontSize(13).TextColor(p.muted)
			}
			if len(h.days.Dates) > 0 {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					for _, date := range h.days.Dates {
						bg, fg := p.hover.Over(p.bg), p.text
						if date == h.selected {
							bg, fg = p.accent, p.onAccent
						}
						if pillButton(c.Key(date), nil, date, bg, fg).Clicked() && date != h.selected {
							a.selectDailyHistoryDate(date)
						}
					}
				})
			}
			switch {
			case h.err != nil || (d != nil && d.err != nil):
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "历史日推读取失败").FontSize(13).TextColor(p.muted)
					if pillButton(c.Key("retry"), nil, "重新读取", p.hover.Over(p.bg), p.text).Clicked() {
						if h.err != nil {
							a.loadDailyHistory()
						} else {
							a.selectDailyHistoryDate(h.selected)
						}
					}
				})
			case h.busy || (d != nil && d.busy):
				ui.Text(c, "正在读取…").FontSize(13).TextColor(p.muted)
			case len(songs) == 0:
				if d != nil || h.days.Note == "" {
					ui.Text(c, "暂无历史推荐").FontSize(13).TextColor(p.muted)
				}
			default:
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 首", len(songs))).FontSize(13).TextColor(p.muted)
					if pillButton(c.Key("play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
						playable := make([]music.Track, 0, len(songs))
						for _, song := range songs {
							if !song.Unavailable {
								playable = append(playable, song)
							}
						}
						if len(playable) == 0 {
							a.toast = "这一天的歌曲暂时无法播放"
							return
						}
						if a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(playable, 0)
					}
				})
			}
		})
	}
	a.trackRows(c, songs, true, header)
}
