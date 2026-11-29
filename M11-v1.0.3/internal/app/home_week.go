// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type homeWeeklyState struct {
	loading      bool
	err          string
	rankLoading  bool
	rankFailed   bool
	rank         netease.ScoreRank
	quoteKey     string
	cloud        homeScoreCloud
	quote        memoScoreQuote
	quoteMeasure scoreQuoteMeasure
	drawingKey   string
	labels       []scoreLabel
	bars         [scoreDays]scoreBar
	hasSnapshot  bool
	cached       scoreWeek
}

const scoreDays = 7

func (a *app) cachedHomeScore(now time.Time) scoreWeek {
	s := &a.homeSections.weekly
	if !s.hasSnapshot || !s.cached.days[scoreDays-1].date.Equal(dayStartOf(now)) {
		a.publishHomeScore(now)
	}
	return s.cached
}

func (a *app) homeScoreForView(c *ui.Context) scoreWeek {
	now := c.Now()
	w := a.cachedHomeScore(now)
	if a.win != nil {
		c.After(w.days[scoreDays-1].date.AddDate(0, 0, 1).Sub(now))
	}
	return w
}

func (a *app) publishHomeScore(now time.Time) {
	s := &a.homeSections.weekly
	s.cached = a.homeScore(now)
	s.hasSnapshot = true
	s.drawingKey = ""
	if a.win != nil && a.profile != nil {
		a.refreshHomeScoreQuote(now)
	}
}

var fetchScoreComments = netease.HomeScoreComments

func (a *app) loadHomeWeekly() {
	a.syncListening(false)
}

var homeWeekRankingFor = netease.WeekRanking

func (a *app) syncHomeScoreRank(uid int64, gen int) {
	s := &a.homeSections.weekly
	if s.rankLoading {
		return
	}
	s.rankLoading, s.rankFailed = true, false
	fetch := homeWeekRankingFor
	go func() {
		rows, err := fetch(uid)
		a.post(func() {
			if gen == a.accountGen {
				a.finishHomeScoreRank(rows, err, time.Now())
			}
		})
	}()
}

func (a *app) finishHomeScoreRank(rows []netease.Ranked, err error, now time.Time) {
	s := &a.homeSections.weekly
	s.rankLoading, s.rankFailed = false, err != nil
	if err != nil {
		log.Printf("listening: weekly ranking: %v", err)
		return
	}
	s.rank = netease.ScoreRank{}
	if len(rows) > 0 && rows[0].Track.ID > 0 && rows[0].Plays > 0 {
		s.rank = netease.ScoreRank{Track: rows[0].Track, PlayCount: rows[0].Plays}
	}
	a.publishHomeScore(now)
}

func (a *app) refreshHomeScoreQuote(now time.Time) {
	s := &a.homeSections.weekly
	songID := s.cached.top.Track.ID
	if songID <= 0 {
		s.quoteKey, s.quote = "", memoScoreQuote{}
		return
	}
	key := fmt.Sprint(dayStartOf(now).Format(time.DateOnly), ":", songID)
	if key == s.quoteKey {
		return
	}
	memo := a.homeMemoAccount()
	s.quoteKey, s.quote = key, memo.ScoreQuotes[key]
	if s.quote.Content != "" {
		return
	}
	gen, uid := a.accountGen, a.profile.UserID
	go func() {
		comments, err := fetchScoreComments(songID)
		selected := scoreQuote(comments, fmt.Sprint(uid, ":", key))
		a.post(func() {
			if gen != a.accountGen || s.quoteKey != key {
				return
			}
			if err != nil {
				s.quoteKey = ""
				return
			}
			if selected.Content == "" {
				return
			}
			quote := memoScoreQuote{selected.Content, selected.User.Nickname, selected.ID}
			s.quote = quote
			if memo.ScoreQuotes == nil {
				memo.ScoreQuotes = make(map[string]memoScoreQuote)
			}
			memo.ScoreQuotes[key] = quote
			a.pruneScoreMemo(memo, now)
			a.persistHomeMemo()
		})
	}()
}

type homeScoreCloud struct {
	uid   int64
	path  string
	plays []listenEntry
}

func (a *app) scoreCloud() *homeScoreCloud {
	cloud := &a.homeSections.weekly.cloud
	uid := a.listenAccount()
	if cloud.uid == uid {
		return cloud
	}
	*cloud = homeScoreCloud{uid: uid}
	if uid == 0 {
		return cloud
	}
	dir, err := listenDir()
	if err != nil {
		return cloud
	}
	cloud.path = filepath.Join(dir, fmt.Sprint(uid), "score-recent.json")
	if data, err := os.ReadFile(cloud.path); err == nil {
		var plays []listenEntry
		if json.Unmarshal(data, &plays) == nil {
			cloud.plays = plays
			sortPlays(cloud.plays)
		}
	}
	return cloud
}

// Save cloud observations even when the separate listening report treats one
// as a duplicate of a local play. The score uses only NetEase observations.
func (a *app) keepHomeScorePlays(ledger []listenEntry, recent []netease.Play, now time.Time) {
	cache := a.scoreCloud()
	old := cache.plays
	cutoff := dayStartOf(now).AddDate(0, 0, 1-2*scoreDays).UnixMilli()
	first := 0
	for first < len(old) && old[first].At < cutoff {
		first++
	}
	plays := old[first:]
	cloud := make([]netease.Play, 0, len(recent))
	for _, p := range recent {
		if p.At.UnixMilli() >= cutoff && !p.At.After(now) && p.Track.Duration >= 1000 {
			cloud = append(cloud, p)
		}
	}
	// Seed the score from cloud entries the account's report already saved.
	if len(old) == 0 {
		for i := len(ledger) - 1; i >= 0 && ledger[i].At >= cutoff; i-- {
			p := ledger[i]
			if p.Dev != "" && p.Secs > 0 && p.At <= now.UnixMilli() {
				cloud = append(cloud, netease.Play{Track: p.Track, At: p.at(), Device: p.Dev})
			}
		}
	}
	added := newPlays(plays, cloud)
	if first == 0 && len(added) == 0 {
		return
	}
	cache.plays = append(slices.Clone(plays), added...)
	sortPlays(cache.plays)
	if cache.path != "" {
		writeListeningEntries(cache.path, cache.plays)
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
	days           [scoreDays]scoreDay
	minutes, delta float64
	comparedDays   int
	online         bool
	top            netease.ScoreRank
	variant        int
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

func (a *app) homeScore(now time.Time) scoreWeek {
	var w scoreWeek
	today := dayStartOf(now)
	start := today.AddDate(0, 0, 1-scoreDays)
	for i := range w.days {
		w.days[i].date = start.AddDate(0, 0, i)
	}
	if a.profile == nil {
		return w
	}
	w.top = a.homeSections.weekly.rank

	memo := a.homeMemoAccount()
	first := start.AddDate(0, 0, -scoreDays)
	var previous [scoreDays]float64
	var compared [scoreDays]bool
	for _, play := range a.scoreCloud().plays {
		at := play.at().In(beijing)
		if at.Before(first) || at.After(now) || play.Secs <= 0 {
			continue
		}
		day := int(at.Sub(first) / (24 * time.Hour))
		minutes := float64(play.Secs) / 60
		if day < scoreDays {
			previous[day] += minutes
			compared[day] = true
			continue
		}
		d := &w.days[day-scoreDays]
		d.known = true
		d.minutes += minutes
		d.sessions = append(d.sessions, scoreSession{play.Track, at, minutes})
	}
	for i, d := range w.days {
		w.online = w.online || d.known
		w.minutes += d.minutes
		if i < scoreDays-1 && d.known && compared[i] {
			w.delta += d.minutes - previous[i]
			w.comparedDays++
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
