package app

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/store"
	"netease-music-mygo/internal/store/legacy"
)

// 听歌账本: every song the listener plays in Rhine, each time it is
// played, kept per account and per week in the user data directory; and
// what they play on their other devices, from NetEase's full play record,
// filled in as Rhine runs. The weeks are those of NetEase's 听歌足迹:
// Sunday to Saturday by Beijing's clock, its days turning at Beijing's
// midnight.
//
// How long a week was listened to comes from NetEase where it was told of
// every play (listen_netease.go).

// listenEntry is one play of a song.
type listenEntry struct {
	Track legacy.Saved `json:"t"`
	// At is when it started, in Rhine; for other devices, when NetEase
	// says they played it. Unix milliseconds.
	At int64 `json:"at"`
	// Secs is how long it was heard; for other devices, how long it is.
	Secs int `json:"s"`
	// Dev is the device NetEase names (android, iphone, pc, osx…), or ""
	// for Rhine on this computer.
	Dev string `json:"d,omitempty"`
	// DevID is the device's in NetEase's full play record, for the plays
	// filled in from it; and only for them.
	DevID string `json:"di,omitempty"`
	// Src is where Rhine played it from (listenSources), if known.
	Src string `json:"src,omitempty"`
	// Told says NetEase was told of this play of Rhine's, in a way it
	// keeps.
	Told bool `json:"n,omitempty"`
}

func (e *listenEntry) at() time.Time { return time.UnixMilli(e.At) }

// listenState is the signed-in account's ledger, and NetEase's figures of
// all their listening.
type listenState struct {
	pendingTrack   music.Track
	pendingAt      time.Time
	pendingElapsed time.Duration
	pendingSource  string

	uid    int64
	loaded bool
	plays  []listenEntry // all of them, the earliest first
	// since is when Rhine began keeping the account's plays, Unix ms;
	// before it there are only the last play of each song.
	since int64
	gen   int // changes with every play kept, for what is worked out from them

	syncAt    time.Time // when NetEase's play record was last asked for
	syncing   bool
	syncTimer *time.Timer

	// src is where the queue playing came from, and srcGen the player's
	// queue it is of.
	src    string
	srcGen int

	// NetEase's own: the all-time ranking and the listening total.
	all        []music.Ranked
	allList    []music.Track // all's tracks, made once for all
	total      music.ListenTotal
	allAt      time.Time
	allLoading bool
	totalKnown bool

	// NetEase's figures of the weeks, by week start (listen_netease.go).
	netWeeks   map[int64]netWeek
	netLoading bool

	reports map[int64]*weekReport // worked out, by week start, for gen
	repGen  int
}

const (
	// listenAfter is how long a song is heard before it counts, as NetEase
	// counts it.
	listenAfter = 30 * time.Second
	// listenSyncEvery is how often other devices' plays are filled in while
	// Rhine runs.
	listenSyncEvery = 20 * time.Minute
	// listenSame is how close a play NetEase lists comes to one Rhine kept
	// of the same song for both to be the one: Rhine's own, told to it.
	listenSame = 15 * time.Minute
)

// weekStartOf is the Sunday, Beijing's midnight, of the week t is in: the
// week of NetEase's 听歌足迹.
func weekStartOf(t time.Time) time.Time {
	b := t.In(beijing)
	y, m, d := b.Date()
	return time.Date(y, m, d-int(b.Weekday()), 0, 0, 0, 0, beijing)
}

// dayStartOf is Beijing's midnight starting the day t is in.
func dayStartOf(t time.Time) time.Time {
	y, m, d := t.In(beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, beijing)
}

// listenDir is where the accounts' ledgers are kept; tests replace it.
var listenDir = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "listening"), nil
}

// listenAccount is whose ledger the plays go in: the signed-in account's,
// or nobody's (0).
func (a *app) listenAccount() int64 {
	if a.profile == nil {
		return 0
	}
	return a.uid()
}

// ledger is the signed-in account's plays, read from disk the first time.
func (a *app) ledger() *listenState {
	l := &a.listen
	uid := a.listenAccount()
	if l.loaded && l.uid == uid {
		return l
	}
	src, srcGen := l.src, l.srcGen
	*l = listenState{uid: uid, loaded: true, src: src, srcGen: srcGen}
	// Finish earlier writes before reloading an account or moving its weeks.
	ledgerPending.Wait()
	plays, since := readLedger(uid)
	if since == 0 {
		since = time.Now().UnixMilli()
		writeLedgerMeta(uid, since)
	}
	l.plays, l.since = plays, since
	l.netWeeks = readNetWeeks(uid)
	l.gen++
	return l
}

// readLedger reads an account's plays, the earliest first, and when the
// ledger began, 0 if it has not.
func readLedger(uid int64) ([]listenEntry, int64) {
	dir, err := listenDir()
	if err != nil {
		return nil, 0
	}
	dir = filepath.Join(dir, strconv.FormatInt(uid, 10))
	var meta struct {
		Since int64 `json:"since"`
	}
	if b, err := os.ReadFile(store.Path(filepath.Join(dir, "meta.json"))); err == nil {
		if err := json.Unmarshal(b, &meta); err != nil || meta.Since < 0 {
			meta.Since = 0
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "week-*.json"))
	// The rollback copy may have been removed by an older Cloudy.
	for _, name := range store.Weeks(dir) {
		if !slices.Contains(files, name) {
			files = append(files, name)
		}
	}
	var plays []listenEntry
	have := map[playID]int{}
	var old []string
	for _, f := range files {
		week := readWeek(f)
		// A file of the weeks before Sunday began them, or one an older
		// Rhine on the same data wrote since: its plays go into the weeks
		// they are in now.
		if week != nil && !isWeekFile(filepath.Base(f)) && store.Path(f) == f {
			old = append(old, f)
		}
		for i := range week {
			id := idOf(&week[i])
			if j, ok := have[id]; ok {
				plays[j].Told = plays[j].Told || week[i].Told
				continue
			}
			have[id] = len(plays)
			plays = append(plays, week[i])
		}
	}
	sortPlays(plays)
	if len(old) > 0 {
		moveWeeks(dir, plays, old)
	}
	return plays, meta.Since
}

// isWeekFile reports whether name is the file of a week as weeks are now:
// one starting on a Sunday.
func isWeekFile(name string) bool {
	day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(name, "week-"), ".json"), beijing)
	return err == nil && day.Weekday() == time.Sunday
}

// moveWeeks writes plays into the files of the weeks they are in, then
// takes away the old files, of weeks that began on another day. A week
// that fails to write keeps the old files, to try again the next time.
func moveWeeks(dir string, plays []listenEntry, old []string) {
	byWeek := map[time.Time][]listenEntry{}
	for i := range plays {
		w := weekStartOf(plays[i].at())
		byWeek[w] = append(byWeek[w], plays[i])
	}
	for w, week := range byWeek {
		current, previous := weekRecords(week)
		err := store.Save(filepath.Join(dir, weekFile(w)), current, previous)
		if err != nil {
			log.Printf("listening: moving the weeks to Sunday: %v", err)
			return
		}
	}
	for _, f := range old {
		os.Remove(f)
	}
	log.Printf("listening: weeks now begin on Sunday: %d plays moved out of %d files", len(plays), len(old))
}

func sortPlays(plays []listenEntry) {
	slices.SortStableFunc(plays, func(x, y listenEntry) int {
		switch {
		case x.At < y.At:
			return -1
		case x.At > y.At:
			return 1
		}
		return 0
	})
}

// countsAsSong limits the legacy ledger and NetEase imports to songs and files.
func countsAsSong(t *music.Track) bool {
	return !t.IsEpisode() && (t.Source == music.NetEase && t.ID != "" || t.Source == music.Local && t.LocalPath != "")
}

// keptTrack is t as the ledger keeps it, without what changes or is long.
func keptTrack(t music.Track) legacy.Saved {
	return legacy.Saved{Track: legacy.Plain(t)}
}

func weekFile(start time.Time) string {
	return "week-" + start.Format("2006-01-02") + ".json"
}

// weeksOf is the weeks plays are in.
func weeksOf(plays []listenEntry) map[int64]bool {
	weeks := map[int64]bool{}
	for i := range plays {
		weeks[weekStartOf(plays[i].at()).Unix()] = true
	}
	return weeks
}

// ledgerWrites keeps each file to the latest version written, writes
// running off the main thread.
var ledgerPending sync.WaitGroup

var ledgerWrites struct {
	sync.Mutex
	gen  int64
	last map[string]int64
}

// writeLedgerWeeks writes the weeks of plays named, off the main thread.
func writeLedgerWeeks(uid int64, plays []listenEntry, weeks map[int64]bool, dropped map[playID]bool) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, strconv.FormatInt(uid, 10))
	if dropped == nil {
		dropped = map[playID]bool{}
	}
	for w := range weeks {
		start := time.Unix(w, 0).In(beijing)
		path := filepath.Join(dir, weekFile(start))
		writeListeningEntries(path, weekPlays(plays, start, start.AddDate(0, 0, 7)), dropped)
	}
}

func writeListeningEntries(path string, plays []listenEntry, dropped map[playID]bool) {
	entries := slices.Clone(plays)
	ledgerWrites.Lock()
	ledgerWrites.gen++
	gen := ledgerWrites.gen
	ledgerWrites.Unlock()
	ledgerPending.Add(1)
	go func() {
		defer ledgerPending.Done()
		w := &ledgerWrites
		w.Lock()
		defer w.Unlock()
		if w.last == nil {
			w.last = map[string]int64{}
		}
		if gen <= w.last[path] {
			return
		}
		have := make(map[playID]bool, len(entries)+len(dropped))
		for i := range entries {
			have[idOf(&entries[i])] = true
		}
		for id := range dropped {
			have[id] = true
		}
		if dropped != nil {
			if existing := readWeek(path); len(existing) > 0 {
				for _, entry := range existing {
					if id := idOf(&entry); !have[id] {
						entries = append(entries, entry)
						have[id] = true
					}
				}
				sortPlays(entries)
			}
		}
		current, old := weekRecords(entries)
		if err := store.Save(path, current, old); err != nil {
			log.Printf("listening: %v", err)
			return
		}
		w.last[path] = gen
	}()
}

func writeLedgerMeta(uid int64, since int64) {
	dir, err := listenDir()
	if err != nil {
		return
	}
	meta := store.ListeningMeta{Since: since}
	if err := store.Save(filepath.Join(dir, strconv.FormatInt(uid, 10), "meta.json"), meta, meta); err != nil {
		log.Printf("listening: %v", err)
	}
}

// keepPlay adds a play to the ledger, and writes its week.
func (a *app) keepPlay(e listenEntry) {
	l := a.ledger()
	l.plays = append(l.plays, e)
	if n := len(l.plays); n > 1 && l.plays[n-2].At > e.At {
		sortPlays(l.plays)
	}
	l.gen++
	a.saveLedgerWeeks(map[int64]bool{weekStartOf(e.at()).Unix(): true}, nil)
}

// playID tells plays apart: the same song, started at the same moment, on
// the same device, is the one play.
type playID struct {
	song string
	at   int64
	dev  string
}

func idOf(e *listenEntry) playID { return playID{playKey(&e.Track.Track), e.At, e.Dev + "/" + e.DevID} }

func (a *app) saveLedgerWeeks(weeks map[int64]bool, dropped map[playID]bool) {
	l := &a.listen
	writeLedgerWeeks(l.uid, l.plays, weeks, dropped)
}

// captureWeekProgress counts actual output time; seeking does not count.
func (a *app) captureWeekProgress(t music.Track, elapsed time.Duration, at time.Time) {
	if a.listenAccount() == 0 || !countsAsSong(&t) {
		return
	}
	l := &a.listen
	if l.pendingElapsed > 0 && (l.pendingTrack.Key() != t.Key() || l.pendingTrack.LocalPath != t.LocalPath) {
		a.commitWeekProgress()
	}
	if l.pendingElapsed == 0 {
		l.pendingTrack, l.pendingAt, l.pendingSource = t, at.Add(-elapsed), l.src
	}
	l.pendingElapsed += elapsed
}

func (a *app) commitWeekProgress() {
	l := &a.listen
	t, at, elapsed, src := l.pendingTrack, l.pendingAt, l.pendingElapsed, l.pendingSource
	l.pendingTrack, l.pendingAt, l.pendingElapsed, l.pendingSource = music.Track{}, time.Time{}, 0, ""
	if elapsed < listenAfter || a.listenAccount() == 0 {
		return
	}
	a.keepPlay(listenEntry{Track: keptTrack(t), At: at.UnixMilli(), Secs: int(elapsed.Seconds()), Src: src})
}

// Where the queue playing came from, as the ledger keeps it, and what the
// report calls it.
var listenSources = map[string]string{
	"fm":       "私人 FM",
	"heart":    "心动模式",
	"style":    "风格推荐",
	"daily":    "每日推荐",
	"playlist": "歌单",
	"liked":    "我喜欢",
	"album":    "专辑",
	"artist":   "歌手页",
	"search":   "搜索",
	"local":    "本地与云盘",
	"recent":   "最近播放",
	"week":     "听歌周报",
	"home":     "首页",
	"other":    "其他",
}

// noteQueueSource notes where a queue that just took the place of
// another came from: the radio it is, or the page it was played on.
func (a *app) noteQueueSource() {
	if a.pl == nil {
		return
	}
	gen := a.pl.RadioGeneration()
	l := &a.listen
	if gen == l.srcGen && l.src != "" {
		return
	}
	l.srcGen = gen
	l.src = a.queueSource()
}

func (a *app) queueSource() string {
	switch r := a.pl.Radio(); {
	case strings.HasPrefix(r, "fm:"):
		return "fm"
	case r == heartRadio:
		return "heart"
	case isRoam(r):
		return "style"
	case r != "":
		return "other"
	}
	switch a.route.page {
	case pageDaily, pageDailyHistory:
		return "daily"
	case pagePlaylist:
		if pl := a.playlists[a.route.ref]; pl != nil && pl.Fixed {
			return "liked"
		}
		return "playlist"
	case pageAlbum:
		return "album"
	case pageArtist:
		return "artist"
	case pageSearch:
		return "search"
	case pageDownloads, pageLocalLibrary, pageCloud:
		return "local"
	case pageRecent:
		return "recent"
	case pageWeek:
		return "week"
	case pageStyle:
		return "style"
	case pageHome:
		return "home"
	}
	return "other"
}

// recentPlaysFor is the account's recent plays at its source, asked for in
// a sync when its full play record cannot be had; tests replace it.
var recentPlaysFor = func() ([]music.Play, error) { return accountPlays(1000) }

// accountPlays are the listener's latest limit plays, on any device, at the
// account's source.
func accountPlays(limit int) ([]music.Play, error) {
	social := accountExtensions().Social
	if social == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return social.Plays(ctx, limit)
}

// listensFor is a page of the account's full play record at its source;
// tests replace it.
var listensFor = func(cursor string, size int) ([]music.Listen, string, error) {
	l := accountExtensions().Listening
	if l == nil {
		return nil, "", music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return l.Listens(ctx, cursor, size)
}

const (
	// listensPage is how many plays a page of NetEase's play record asks
	// for, and listensPages how many pages a sync goes back at most: the
	// record keeps about three months, some two thousand plays.
	listensPage  = 100
	listensPages = 60
	// listensOverlap is how far back of the latest play already filled in
	// a sync reads again, for the plays NetEase shows late.
	listensOverlap = 24 * time.Hour
)

// fetchListens reads NetEase's play record back from the latest play to
// the first older than since (all of it for 0).
func fetchListens(since time.Time) ([]music.Listen, error) {
	var out []music.Listen
	cursor := ""
	for range listensPages {
		page, next, err := listensFor(cursor, listensPage)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" || next == cursor || len(page) == 0 || time.UnixMilli(page[len(page)-1].At).Before(since) {
			break
		}
		cursor = next
	}
	return out, nil
}

// syncListening drives both the account report and the cloud-only home score.
func (a *app) syncListening(force bool) {
	if a.profile == nil || a.win == nil && !force {
		return
	}
	l := a.ledger()
	now := time.Now()
	if l.syncing || (!force && now.Sub(l.syncAt) < listenSyncEvery) {
		return
	}

	l.syncing, l.syncAt = true, now
	state := &a.homeSections.weekly
	state.loading, state.err = true, ""
	a.keepHomeScorePlays(l.plays, nil, now)
	a.publishHomeScore(now)
	uid, gen := l.uid, a.accountScope.Current()
	a.syncHomeScoreRank(strconv.FormatInt(uid, 10), gen)
	since := listenSyncSince(l.plays, a.scoreCloud().plays, now)
	if l.syncTimer != nil {
		l.syncTimer.Stop()
		l.syncTimer = nil
	}
	go func() {
		listens, err := fetchListens(since)
		plays := listensToPlays(listens)
		var recent []music.Play
		if err != nil || len(plays) == 0 {
			if err != nil {
				log.Printf("listening: play record: %v", err)
			}
			r, rerr := recentPlaysFor()
			if rerr == nil && len(r) > 0 {
				recent, err = r, nil
			} else if err != nil {
				recent, err = r, rerr
			}
		}
		a.post(func() {
			if gen == a.accountScope.Current() && a.listen.uid == uid {
				if err == nil && len(plays) > 0 {
					a.mergeListens(listens)
					a.finishListeningSyncWith(plays, nil, nil, time.Now())
					return
				}
				a.finishListeningSyncWith(recent, recent, err, time.Now())
			}
		})
	}()
}

func listenSyncSince(ledger, score []listenEntry, now time.Time) time.Time {
	at := latestListen(ledger)
	if at == 0 {
		return time.Time{}
	}
	since := time.UnixMilli(at).Add(-listensOverlap)
	cutoff := dayStartOf(now).AddDate(0, 0, 1-2*scoreDays)
	if len(score) == 0 {
		if cutoff.Before(since) {
			return cutoff
		}
		return since
	}
	scoreSince := time.UnixMilli(score[len(score)-1].At).Add(-listensOverlap)
	if scoreSince.Before(cutoff) {
		scoreSince = cutoff
	}
	if scoreSince.Before(since) {
		return scoreSince
	}
	return since
}

func listensToPlays(listens []music.Listen) []music.Play {
	out := make([]music.Play, 0, len(listens))
	for _, r := range listens {
		if r.Effective {
			out = append(out, music.Play{Track: r.Track, At: r.At, Device: listenDev(r)})
		}
	}
	return out
}

func (a *app) finishListeningSync(recent []music.Play, err error, now time.Time) {
	a.finishListeningSyncWith(recent, recent, err, now)
}

func (a *app) finishListeningSyncWith(scoreRecent, ledgerRecent []music.Play, err error, now time.Time) {
	l := &a.listen
	l.syncing = false
	if a.win != nil {
		gen := a.accountScope.Current()
		l.syncTimer = time.AfterFunc(listenSyncEvery, func() {
			a.post(func() {
				if gen == a.accountScope.Current() {
					a.syncListening(false)
				}
			})
		})
	}
	state := &a.homeSections.weekly
	state.loading, state.err = false, ""
	if err != nil {
		log.Printf("listening: recent plays: %v", err)
		state.err = "网易云最近播放同步失败"
		return
	}
	a.keepHomeScorePlays(a.listen.plays, scoreRecent, now)
	if len(ledgerRecent) > 0 {
		a.mergeRecent(ledgerRecent)
	}
	a.publishHomeScore(now)
}

// latestListen is when the latest play filled in from NetEase's play
// record was, Unix ms, or 0.
func latestListen(plays []listenEntry) int64 {
	for i := len(plays) - 1; i >= 0; i-- {
		if plays[i].DevID != "" {
			return plays[i].At
		}
	}
	return 0
}

// mergeListens makes the ledger's plays of other devices NetEase's play
// record, over the time listens (the latest first, read back without a
// gap) covers: those it has not, filled in before from its recent plays
// or since taken off it, go; those it has come in. Rhine's own stay, and
// so do plays older than listens.
func (a *app) mergeListens(listens []music.Listen) {
	l := a.ledger()
	if len(listens) == 0 {
		return
	}
	from := listens[len(listens)-1].At
	added := newListens(l.plays, listens)
	keep := map[playID]bool{}
	for i := range added {
		keep[idOf(&added[i])] = true
	}
	for _, r := range listens {
		if r.Effective {
			e := listenEntry{Track: keptTrack(r.Track), At: r.At, Dev: listenDev(r), DevID: r.DeviceID}
			keep[idOf(&e)] = true
		}
	}
	var dropped []listenEntry
	plays := l.plays[:0:0]
	for _, p := range l.plays {
		if p.Dev != "" && p.At > from && !keep[idOf(&p)] {
			dropped = append(dropped, p)
			continue
		}
		plays = append(plays, p)
	}
	if len(added) == 0 && len(dropped) == 0 {
		return
	}
	l.plays = append(plays, added...)
	sortPlays(l.plays)
	l.gen++
	gone := map[playID]bool{}
	for i := range dropped {
		gone[idOf(&dropped[i])] = true
	}
	weeks := weeksOf(added)
	for w := range weeksOf(dropped) {
		weeks[w] = true
	}
	if len(dropped) > 0 {
		log.Printf("listening: play record: %d plays in, %d filled in before taken out", len(added), len(dropped))
	}
	a.saveLedgerWeeks(weeks, gone)
}

// listenDev is what the ledger calls the device of a play of NetEase's
// play record.
func listenDev(r music.Listen) string {
	if r.Kind == "" {
		return "other"
	}
	return r.Kind
}

// newListens is the plays of listens the ledger should have that plays has
// not: songs heard 30 seconds or more, on another device than Rhine.
func newListens(plays []listenEntry, listens []music.Listen) []listenEntry {
	seen := map[playID]bool{}
	ours := map[music.Ref][]listenEntry{}
	for _, p := range plays {
		if p.Dev != "" {
			seen[idOf(&p)] = true
		} else {
			ours[p.Track.Ref()] = append(ours[p.Track.Ref()], p)
		}
	}
	var out []listenEntry
	for _, r := range listens {
		t := r.Track
		if !r.Effective || !countsAsSong(&t) || t.Source == music.Local {
			continue
		}
		e := listenEntry{Track: keptTrack(t), At: r.At, Secs: int(t.Duration / 1000), Dev: listenDev(r), DevID: r.DeviceID}
		id := idOf(&e)
		if seen[id] || isOurs(ours[t.Ref()], e.At) {
			continue
		}
		seen[id] = true
		out = append(out, e)
	}
	return out
}

// isOurs reports whether NetEase's play of a song at at is one of ours,
// the plays Rhine kept of it, that Rhine told NetEase of.
func isOurs(ours []listenEntry, at int64) bool {
	for _, o := range ours {
		end := o.At + int64(o.Secs)*1000
		if at >= o.At-int64(time.Minute/time.Millisecond) && at <= end+int64(listenSame/time.Millisecond) {
			return true
		}
	}
	return false
}

// mergeRecent adds the plays recent lists that the ledger has not.
func (a *app) mergeRecent(recent []music.Play) {
	l := a.ledger()
	added := newPlays(l.plays, recent)
	if len(added) == 0 {
		return
	}
	l.plays = append(l.plays, added...)
	sortPlays(l.plays)
	l.gen++
	a.saveLedgerWeeks(weeksOf(added), nil)
}

// newPlays is the plays recent lists that are not in plays yet: neither
// filled in before, nor Rhine's own, which it told NetEase of.
func newPlays(plays []listenEntry, recent []music.Play) []listenEntry {
	type key struct {
		song music.Ref
		at   int64
	}
	seen := map[key]bool{}
	ours := map[music.Ref][]listenEntry{}
	for _, p := range plays {
		if p.Dev != "" {
			seen[key{p.Track.Ref(), p.At}] = true
		} else {
			ours[p.Track.Ref()] = append(ours[p.Track.Ref()], p)
		}
	}
	var out []listenEntry
	for _, r := range recent {
		t := r.Track
		if !countsAsSong(&t) || t.Source == music.Local {
			continue
		}
		at := r.At
		if seen[key{t.Ref(), at}] {
			continue
		}
		if isOurs(ours[t.Ref()], at) {
			continue
		}
		dev := strings.ToLower(r.Device)
		if dev == "" {
			dev = "other"
		}
		seen[key{t.Ref(), at}] = true
		out = append(out, listenEntry{Track: keptTrack(t), At: at, Secs: int(t.Duration / 1000), Dev: dev})
	}
	return out
}

// These ask the account's source for its figures of all the listener's
// listening; tests replace them.
var (
	allRanking = func(uid int64) ([]music.Ranked, error) {
		var out []music.Ranked
		err := accountSocial(func(ctx context.Context, s music.Social) (err error) {
			out, err = s.Ranking(ctx, strconv.FormatInt(uid, 10))
			return err
		})
		return out, err
	}
	listenTotals = func(uid int64) (music.ListenTotal, error) {
		var out music.ListenTotal
		err := accountSocial(func(ctx context.Context, s music.Social) error {
			t, err := s.ListenTotal(ctx, strconv.FormatInt(uid, 10))
			if t != nil {
				out = *t
			}
			return err
		})
		return out, err
	}
)

// accountSocial gives f the Social of the account's source, and a while.
func accountSocial(f func(context.Context, music.Social) error) error {
	social := accountExtensions().Social
	if social == nil {
		return music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return f(ctx, social)
}

// loadAllListening asks NetEase for the all-time ranking and the listening
// total, unless asked a little while ago.
func (a *app) loadAllListening() {
	if a.profile == nil || a.win == nil {
		return
	}
	l := a.ledger()
	if l.allLoading || time.Since(l.allAt) < 10*time.Minute {
		return
	}
	l.allLoading, l.allAt = true, time.Now()
	uid, gen := a.uid(), a.accountScope.Current()
	go func() {
		all, err := allRanking(uid)
		total, totalErr := listenTotals(uid)
		a.post(func() {
			l := &a.listen
			if gen != a.accountScope.Current() || l.uid != uid {
				return
			}
			l.allLoading = false
			if err == nil {
				l.all, l.allList = all, nil
			}
			if totalErr == nil {
				l.total, l.totalKnown = total, true
			}
		})
	}()
}

// allTracks are the tracks of NetEase's all-time ranking, made again only
// when it changes.
func (a *app) allTracks() []music.Track {
	l := &a.listen
	if len(l.allList) != len(l.all) || len(l.all) > 0 && l.allList[0].Key() != l.all[0].Track.Key() {
		l.allList = make([]music.Track, len(l.all))
		for i := range l.all {
			l.allList[i] = l.all[i].Track
		}
		l.allList = withPrivileges(l.allList, a.privKnown)
	}
	return l.allList
}

func weekRecords(week []listenEntry) ([]store.ListenEntry, []listenEntry) {
	var current []store.ListenEntry
	var old []listenEntry
	for _, e := range week {
		current = append(current, store.ListenEntry{Track: store.StoredTrack(e.Track), At: e.At, Secs: e.Secs, Dev: e.Dev, DevID: e.DevID, Src: e.Src, Told: e.Told})
		if legacy.Storable(e.Track.Track) {
			old = append(old, e)
		}
	}
	return current, old
}

func readWeek(path string) []listenEntry {
	var week []listenEntry
	if store.Path(path) == path {
		if store.ReadJSON(path, &week) != nil {
			return nil
		}
		return week
	}
	var current []store.ListenEntry
	if store.ReadJSON(store.Path(path), &current) == nil {
		for _, e := range current {
			week = append(week, listenEntry{legacy.Saved(e.Track), e.At, e.Secs, e.Dev, e.DevID, e.Src, e.Told})
		}
	}
	return week
}
