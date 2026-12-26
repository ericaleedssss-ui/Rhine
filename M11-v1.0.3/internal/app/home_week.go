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

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

type scoreRank struct {
	Track     music.Track
	PlayCount int
}

type homeWeeklyState struct {
	loading      bool
	err          string
	rankLoading  bool
	rankFailed   bool
	rank         scoreRank
	quoteKey     string
	cloud        homeScoreCloud
	quote        memoScoreQuote
	quoteMeasure scoreQuoteMeasure
	drawingKey   string
	notesDrop    scoreDrop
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

var fetchScoreComments = func(songID string) ([]music.Comment, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	ctx, cancel := sourceContext()
	defer cancel()
	page, err := src.Comments(ctx, songID, 0)
	if err != nil || page == nil {
		return nil, err
	}
	if len(page.Hot) > 0 {
		return page.Hot, nil
	}
	return page.Comments, nil
}

func (a *app) loadHomeWeekly() {
	a.syncListening(false)
}

var homeWeekRankingFor = func(uid string) ([]music.Ranked, error) {
	social := accountExtensions().Social
	if social == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	rows, err := social.Ranking(ctx, uid)
	for i := range rows {
		rows[i].Track.Source = accountSource
	}
	return rows, err
}

func (a *app) syncHomeScoreRank(uid string, gen accountscope.Token) {
	// cloudy-netease's social.Ranking queries /api/v1/play/record with type=0
	// (all-time allData), not weekData. The 7-day top track is computed in
	// homeScore directly from NetEase's official 7-day play history (scoreCloud).
}

func (a *app) finishHomeScoreRank(rows []music.Ranked, err error, now time.Time) {
	s := &a.homeSections.weekly
	s.rankLoading, s.rankFailed = false, err != nil
	if err != nil {
		log.Printf("listening: weekly ranking: %v", err)
		return
	}
	s.rank = scoreRank{}
	if len(rows) > 0 && rows[0].Track.ID != "" && rows[0].Plays > 0 {
		s.rank = scoreRank{Track: rows[0].Track, PlayCount: rows[0].Plays}
	}
	a.publishHomeScore(now)
}

func (a *app) refreshHomeScoreQuote(now time.Time) {
	s := &a.homeSections.weekly
	songID := s.cached.top.Track.ID
	if songID == "" {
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
	gen, uid := a.accountScope.Current(), a.profile.ID
	go func() {
		comments, err := fetchScoreComments(songID)
		selected := scoreQuote(comments, fmt.Sprint(uid, ":", key))
		a.post(func() {
			if gen != a.accountScope.Current() || s.quoteKey != key {
				return
			}
			if err != nil {
				s.quoteKey = ""
				return
			}
			if selected.Text == "" {
				return
			}
			quote := memoScoreQuote{selected.Text, selected.Author, selected.ID}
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
func (a *app) keepHomeScorePlays(ledger []listenEntry, recent []music.Play, now time.Time) {
	cache := a.scoreCloud()
	old := cache.plays
	cutoff := dayStartOf(now).AddDate(0, 0, 1-2*scoreDays).UnixMilli()
	first := 0
	for first < len(old) && old[first].At < cutoff {
		first++
	}
	plays := old[first:]
	cloud := make([]music.Play, 0, len(recent))
	nowMs := now.UnixMilli()
	for _, p := range recent {
		if p.At >= cutoff && p.At <= nowMs && p.Track.Duration >= 1000 {
			cloud = append(cloud, p)
		}
	}
	// Seed the score from cloud entries the account's report already saved.
	if len(old) == 0 {
		for i := len(ledger) - 1; i >= 0 && ledger[i].At >= cutoff; i-- {
			p := ledger[i]
			if p.Dev != "" && p.Secs > 0 && p.At <= nowMs {
				cloud = append(cloud, music.Play{Track: p.Track.Track, At: p.At, Device: p.Dev})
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
		writeListeningEntries(cache.path, cache.plays, nil)
	}
}

// Whole, short comments only, following HomePage.cpp. Never shorten a story.
func scoreQuote(rows []music.Comment, key string) music.Comment {
	var choices []music.Comment
	for _, row := range rows {
		text := strings.TrimSpace(row.Text)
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
		row.Text = text
		choices = append(choices, row)
	}
	if len(choices) == 0 {
		return music.Comment{}
	}
	slices.SortStableFunc(choices, func(a, b music.Comment) int { return b.Likes - a.Likes })
	hash := sha256.Sum256([]byte(key))
	return choices[int(binary.BigEndian.Uint32(hash[:4])%uint32(min(5, len(choices))))]
}

type scoreSession struct {
	track  music.Track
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
	days    [scoreDays]scoreDay
	minutes float64
	online  bool
	top     scoreRank
	variant int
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

	type trackTally struct {
		track  music.Track
		plays  int
		lastAt time.Time
	}
	counts := make(map[string]*trackTally)

	memo := a.homeMemoAccount()
	for _, play := range a.scoreCloud().plays {
		at := play.at().In(beijing)
		if at.Before(start) || at.After(now) || play.Secs <= 0 {
			continue
		}
		day := int(at.Sub(start) / (24 * time.Hour))
		minutes := float64(play.Secs) / 60
		d := &w.days[day]
		d.known = true
		d.minutes += minutes
		d.sessions = append(d.sessions, scoreSession{play.Track.Track, at, minutes})
		if id := play.Track.Track.ID; id != "" {
			t := counts[id]
			if t == nil {
				t = &trackTally{track: play.Track.Track}
				counts[id] = t
			}
			t.plays++
			if at.After(t.lastAt) {
				t.lastAt = at
				t.track = play.Track.Track
			}
		}
	}
	var best *trackTally
	for _, t := range counts {
		if best == nil || t.plays > best.plays || (t.plays == best.plays && t.lastAt.After(best.lastAt)) {
			best = t
		}
	}
	if best != nil {
		w.top = scoreRank{Track: best.track, PlayCount: best.plays}
	} else {
		w.top = a.homeSections.weekly.rank
	}
	for _, d := range w.days {
		w.online = w.online || d.known
		w.minutes += d.minutes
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
