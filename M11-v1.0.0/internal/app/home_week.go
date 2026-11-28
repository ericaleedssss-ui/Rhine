// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type homeWeeklyState struct {
	report       *netease.WeeklyScore
	loading      bool
	err          string
	fetched      time.Time
	quote        memoScoreQuote
	quoteMeasure scoreQuoteMeasure
	drawingKey   string
	labels       []scoreLabel
	bars         [scoreDays]scoreBar
	hasSnapshot  bool
	cached       scoreWeek
}

const (
	scoreDays                 = 7
	homeWeeklyRefreshInterval = 15 * time.Minute
	homeWeeklyRetryInterval   = 2 * time.Minute
)

func (s *homeWeeklyState) nextRefresh(w scoreWeek) time.Time {
	interval := homeWeeklyRefreshInterval
	if !w.online || s.err != "" {
		interval = homeWeeklyRetryInterval
	}
	return s.fetched.Add(interval)
}

func (a *app) cachedHomeScore(now time.Time) scoreWeek {
	s := &a.homeSections.weekly
	if !s.hasSnapshot || !s.cached.days[scoreDays-1].date.Equal(scoreMidnight(now)) {
		a.publishHomeScore(now)
	}
	return s.cached
}

func (a *app) homeScoreForView(c *ui.Context) scoreWeek {
	now := c.Now()
	w := a.cachedHomeScore(now)
	if a.win != nil {
		c.After(w.days[scoreDays-1].date.AddDate(0, 0, 1).Sub(now))
		state := &a.homeSections.weekly
		if a.profile != nil && !state.loading {
			if remaining := state.nextRefresh(w).Sub(now); remaining > 0 {
				c.After(remaining)
			} else {
				a.loadHomeWeekly()
			}
		}
	}
	return w
}

func (a *app) publishHomeScore(now time.Time) {
	s := &a.homeSections.weekly
	s.cached = a.homeScore(now)
	s.hasSnapshot = true
	s.drawingKey = ""
}

var fetchHomeWeekly = netease.HomeWeeklyScoreProgress
var fetchScoreComments = netease.HomeScoreComments

func (a *app) loadHomeWeekly() {
	s := &a.homeSections.weekly
	if s.loading {
		return
	}
	if a.profile == nil {
		s.fetched = time.Now()
		a.publishHomeScore(s.fetched)
		return
	}
	s.loading, s.err = true, ""
	gen, uid := a.accountGen, a.profile.UserID
	memo := a.homeMemoAccount()
	from := scoreMidnight(time.Now()).AddDate(0, 0, 1-2*scoreDays)
	go func() {
		report, err := fetchHomeWeekly(uid, from, func(initial netease.WeeklyScore) {
			a.post(func() {
				if gen != a.accountGen || !s.loading || s.report != nil {
					return
				}
				s.report = &initial
				a.publishHomeScore(time.Now())
			})
		})
		if err == nil && report != nil {
			fillScoreTopTrack(report)
		}
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s.loading, s.fetched = false, time.Now()
			if err != nil || report == nil {
				s.err = "听歌周报加载失败"
				a.publishHomeScore(s.fetched)
				return
			}
			if s.report != nil {
				cutoff := from.Format(time.DateOnly)
				days := make(map[string]float64)
				for _, rows := range [][]netease.ScoreDay{s.report.Days, report.Days} {
					for _, day := range rows {
						if day.Date >= cutoff {
							days[day.Date] = day.Minutes
						}
					}
				}
				report.Days = make([]netease.ScoreDay, 0, len(days))
				for date, minutes := range days {
					report.Days = append(report.Days, netease.ScoreDay{Date: date, Minutes: minutes})
				}
			}
			top := scoreTop(report.Ranking)
			key := fmt.Sprint(scoreMidnight(s.fetched).Format(time.DateOnly), ":", top.Track.ID)
			s.report, s.quote = report, memo.ScoreQuotes[key]
			a.publishHomeScore(s.fetched)
			if top.Track.ID <= 0 || s.quote.Content != "" {
				return
			}
			go a.loadHomeScoreQuote(gen, uid, top.Track.ID, key, memo, report)
		})
	}()
}

func (a *app) loadHomeScoreQuote(gen int, uid, songID int64, key string, memo *memoAccount, report *netease.WeeklyScore) {
	comments, err := fetchScoreComments(songID)
	if err != nil {
		return
	}
	selected := scoreQuote(comments, fmt.Sprint(uid, ":", key))
	if selected.Content == "" {
		return
	}
	a.post(func() {
		s := &a.homeSections.weekly
		if gen != a.accountGen || s.report != report {
			return
		}
		quote := memoScoreQuote{selected.Content, selected.User.Nickname, selected.ID}
		s.quote = quote
		if memo.ScoreQuotes == nil {
			memo.ScoreQuotes = make(map[string]memoScoreQuote)
		}
		memo.ScoreQuotes[key] = quote
		a.pruneScoreMemo(memo, time.Now())
		a.persistHomeMemo()
	})
}

func scoreTopIndex(rows []netease.ScoreRank) int {
	top, count := -1, 0
	for i, row := range rows {
		if row.PlayCount > count {
			top, count = i, row.PlayCount
		}
	}
	return top
}

func scoreTop(rows []netease.ScoreRank) netease.ScoreRank {
	if i := scoreTopIndex(rows); i >= 0 {
		return rows[i]
	}
	return netease.ScoreRank{}
}

func fillScoreTopTrack(report *netease.WeeklyScore) {
	i := scoreTopIndex(report.Ranking)
	if i < 0 {
		return
	}
	tr := report.Ranking[i].Track
	if tr.Duration > 0 && tr.Album.PicURL != "" && len(tr.Artists) != 0 {
		return
	}
	if tracks, err := trackDetails([]int64{tr.ID}); err == nil && len(tracks) > 0 && tracks[0].ID == tr.ID {
		report.Ranking[i].Track = tracks[0]
	}
}

// Whole, short comments only, following HomePage.cpp. Never shorten a story.
func scoreQuote(rows []netease.Comment, key string) netease.Comment {
	var choices []netease.Comment
	for _, row := range rows {
		text := strings.TrimSpace(row.Content)
		limit := 62
		for _, r := range text {
			if unicode.Is(unicode.Han, r) {
				limit = 24
				break
			}
		}
		n := utf8.RuneCountInString(text)
		lower := strings.ToLower(text)
		if n < 4 || n > limit || strings.ContainsAny(text, "\r\n@") || strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "www.") || strings.Contains(text, "回复") || strings.Contains(text, "转发") {
			continue
		}
		row.Content = text
		choices = append(choices, row)
	}
	if len(choices) == 0 {
		return netease.Comment{}
	}
	slices.SortStableFunc(choices, func(a, b netease.Comment) int { return b.LikedCount - a.LikedCount })
	hash := sha256.Sum256([]byte(key))
	return choices[int(binary.BigEndian.Uint32(hash[:4])%uint32(min(5, len(choices))))]
}

type scoreSession struct {
	track  netease.Track
	at     time.Time
	weight float64
}
type scoreDay struct {
	date     time.Time
	minutes  float64
	sessions []scoreSession
	known    bool
}
type scoreWeek struct {
	days               [scoreDays]scoreDay
	minutes, delta     float64
	comparedDays       int
	online, incomplete bool
	top                netease.ScoreRank
	label              string
	variant            int
}

func (w scoreWeek) longestDay() int {
	longest := -1
	for i, d := range w.days {
		if d.minutes > 0 && (longest < 0 || d.minutes > w.days[longest].minutes) {
			longest = i
		}
	}
	return longest
}

func scoreMidnight(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

func (a *app) homeScore(now time.Time) scoreWeek {
	memo := a.homeMemoAccount()
	report := a.homeSections.weekly.report
	w := scoreWeek{label: "本机循环最多"}
	today := scoreMidnight(now)
	start := today.AddDate(0, 0, 1-scoreDays)
	daily := make(map[string]float64)
	if report != nil {
		for _, day := range report.Days {
			daily[day.Date] = day.Minutes
		}
	}
	for i := range w.days {
		d := &w.days[i]
		d.date = start.AddDate(0, 0, i)
		d.minutes, d.known = daily[d.date.Format(time.DateOnly)]
		w.online = w.online || d.known
		w.incomplete = w.incomplete || !d.known
		previous, known := daily[d.date.AddDate(0, 0, -scoreDays).Format(time.DateOnly)]
		if i < scoreDays-1 && d.known && known {
			w.delta += d.minutes - previous
			w.comparedDays++
		}
	}
	if w.online {
		w.top, w.label = scoreTop(report.Ranking), "近7天循环最多"
	}
	tracks := map[string]netease.Track{}
	for _, b := range memo.Recent {
		tracks[historyKey(&b.Track)] = b.Track
		tracks[fmt.Sprint(b.Track.ID)] = b.Track
	}
	if w.online {
		for _, ob := range report.Recent {
			tracks[fmt.Sprint(ob.Track.ID)] = ob.Track
		}
	}
	for i := range w.days {
		d := &w.days[i]
		end := d.date.AddDate(0, 0, 1)
		d.known = d.known || !w.online
		for _, l := range memo.Listens {
			if l.Start < d.date.UnixMilli() || l.Start >= end.UnixMilli() || l.Milliseconds < 10000 {
				continue
			}
			if !w.online {
				d.minutes += float64(l.Milliseconds) / 60000
			}
			d.sessions = append(d.sessions, scoreSession{tracks[l.ID], time.UnixMilli(l.Start).In(now.Location()), float64(l.Milliseconds) / 60000})
		}
		if w.online {
			for _, ob := range report.Recent {
				at := time.UnixMilli(ob.At).In(now.Location())
				if at.Before(d.date) || !at.Before(end) {
					continue
				}
				duplicate := false
				for _, s := range d.sessions {
					if s.track.ID == ob.Track.ID && math.Abs(float64(s.at.UnixMilli()-ob.At)) < 300000 {
						duplicate = true
						break
					}
				}
				if !duplicate {
					d.sessions = append(d.sessions, scoreSession{ob.Track, at, min(15, max(.25, float64(ob.Track.Duration)/60000))})
				}
			}
		}
		slices.SortFunc(d.sessions, func(a, b scoreSession) int { return a.at.Compare(b.at) })
		w.minutes += d.minutes
	}
	// Local counts are separate from the rolling online ranking and never inferred
	// from the upstream history, which has already been de-duplicated.
	if !w.online {
		counts := map[string]int{}
		first, last := start.UnixMilli(), today.AddDate(0, 0, 1).UnixMilli()
		for _, l := range memo.Listens {
			if l.Start >= first && l.Start < last && l.Milliseconds >= 30000 {
				counts[l.ID]++
			}
		}
		for id, n := range counts {
			if tr := tracks[id]; tr.Name != "" && (n > w.top.PlayCount || n == w.top.PlayCount && tr.ID < w.top.Track.ID) {
				w.top = netease.ScoreRank{Track: tr, PlayCount: n}
			}
		}
	}
	w.variant = a.scoreLayout(memo, start, now, w.online)
	return w
}

// Rhine: keep the first composition picked for this account and report.
func (a *app) scoreLayout(memo *memoAccount, start, now time.Time, online bool) int {
	key := start.Format("2006-01-02")
	if layout, exists := memo.ScoreLayouts[key]; exists && layout >= 0 && layout < 4 {
		return layout
	}
	if !online || a.win == nil {
		hash := sha256.Sum256([]byte(key))
		return int(hash[0] % 4)
	}
	layout := rand.IntN(4)
	if memo.ScoreLayouts == nil {
		memo.ScoreLayouts = make(map[string]int)
	}
	memo.ScoreLayouts[key] = layout
	a.pruneScoreMemo(memo, now)
	a.persistHomeMemo()
	return layout
}

func (a *app) pruneScoreMemo(memo *memoAccount, now time.Time) {
	cutoff := now.AddDate(0, 0, -35).Format("2006-01-02")
	for key := range memo.ScoreLayouts {
		if key < cutoff {
			delete(memo.ScoreLayouts, key)
		}
	}
	for key := range memo.ScoreQuotes {
		if key < cutoff {
			delete(memo.ScoreQuotes, key)
		}
	}
}

// Values are quarter-hour units. Only a single short note can become a pair.
func scoreRhythm(minutes float64, splitShort bool) []int {
	if minutes <= 0 {
		return nil
	}
	units := max(1, int(math.Floor(min(1440, minutes)/15+.5)))
	if splitShort && (units == 2 || units == 4) {
		return []int{units / 2, units / 2}
	}
	var values []int
	for _, value := range []int{16, 12, 8, 6, 4, 3, 2, 1} {
		for units >= value {
			values = append(values, value)
			units -= value
		}
	}
	return values
}
