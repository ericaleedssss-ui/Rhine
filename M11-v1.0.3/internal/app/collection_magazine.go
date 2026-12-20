package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

const (
	magazineHot = iota
	magazineLatest
	magazineCollectors
	magazinePageSize = 20
)

var (
	collectionHot = func(thread string, page, size int) (*music.CommentPage, error) {
		threads := accountExtensions().Threads
		if threads == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		p, err := threads.Comments(ctx, thread, (page-1)*size, size)
		if err != nil || p == nil {
			return nil, err
		}
		if page == 1 && len(p.Hot) > 0 {
			return &music.CommentPage{Comments: p.Hot, Total: p.Total}, nil
		}
		return &music.CommentPage{Comments: p.Comments, Total: p.Total, More: p.More}, nil
	}
	collectionLatest = func(thread string, offset, size int, _ int64) (*music.CommentPage, error) {
		threads := accountExtensions().Threads
		if threads == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return threads.Comments(ctx, thread, offset, size)
	}
	collectionReplies = func(thread, id string, cursor int64) (*music.CommentPage, int64, error) {
		return &music.CommentPage{}, 0, nil
	}
)

type magazinePage struct {
	rows                                    []music.Comment
	roots                                   []int
	previews                                map[string][]int
	total, next, offset, arrivalStart       int
	cursor                                  int64
	busy, loaded, more, refresh, retryReset bool
	err                                     string
	arrival                                 time.Time
}

type magazineFloor struct {
	rows                                                     []music.Comment
	cursor                                                   int64
	total                                                    int
	open, busy, loaded, more, refresh, retryReset, collapsed bool
	err                                                      string
}

type collectionMagazine struct {
	route, toolsRoute          route
	gallery                    ui.ScrollState
	galleryGoal                float32
	featuredThread             string
	sharedUntil                time.Time
	editing                    bool
	picker                     int
	caretStart, caretEnd       int
	selectDraft                bool
	mentionQuery, mentionAsked string
	mentionAt                  time.Time
	mentionToken               uint64
	mentionBusy                bool
	mentionErr                 string
	mentionRows                []music.User
	pages                      [2]magazinePage
	floors                     map[string]*magazineFloor
	arrival, waveAt            time.Time
	visible, focusDraft        bool
	from, toolsTop             float32
	slideAt                    time.Time
}

func (s *collectionSocialState) isMagazine() bool {
	return strings.HasPrefix(s.thread, "A_PL_0_") || s.isAlbumMagazine()
}

func (s *collectionSocialState) isAlbumMagazine() bool {
	return strings.HasPrefix(s.thread, "R_AL_3_")
}

func (a *app) loadMagazine(order int, reset bool) {
	s := &a.collectionSocial
	if order < magazineHot || order > magazineLatest {
		return
	}
	page := &s.mag.pages[order]
	if page.busy {
		page.refresh = page.refresh || reset
		return
	}
	if !reset && page.loaded && !page.more {
		return
	}
	n, offset, cursor := max(1, page.next), page.offset, page.cursor
	if reset {
		n, offset, cursor = 1, 0, 0
	}
	thread, gen, revision := s.thread, a.accountScope.Current(), s.revision
	page.busy, page.err = true, ""
	hot, latest := collectionHot, collectionLatest
	go func() {
		var result *music.CommentPage
		var err error
		if order == magazineHot {
			result, err = hot(thread, n, magazinePageSize)
			if (err != nil || result == nil || len(result.Comments) == 0) && n == 1 {
				legacy, legacyErr := latest(thread, 0, magazinePageSize, 0)
				if legacyErr == nil && legacy != nil && (len(legacy.Hot) > 0 || legacy.Total == 0) {
					result, err = &music.CommentPage{Comments: legacy.Hot, Total: legacy.Total}, nil
				} else if err == nil && result != nil && result.Total > 0 {
					// The ranked service knows there are comments but has no ranked rows.
					result.More = false
				}
			}
		} else {
			if offset >= 5000 && cursor > 0 {
				result, err = latest(thread, 0, magazinePageSize, cursor)
			} else {
				result, err = latest(thread, offset, magazinePageSize, 0)
			}
		}
		a.post(func() {
			if gen != a.accountScope.Current() || revision != s.revision {
				return
			}
			page.busy = false
			if page.refresh {
				page.refresh = false
				a.loadMagazine(order, true)
				return
			}
			if err != nil || result == nil {
				page.err, page.retryReset = "无法读取评论，请重试", reset
				return
			}
			if reset {
				page.rows = nil
			}
			page.arrivalStart = len(page.rows)
			page.rows = appendNewComments(page.rows, result.Comments)
			page.roots, page.previews = nil, nil
			page.next, page.offset = n+1, offset+len(result.Comments)
			page.total = max(result.Total, len(page.rows))
			page.loaded, page.more = true, result.More && len(result.Comments) > 0
			if order == magazineLatest && len(result.Comments) > 0 {
				page.cursor = result.Comments[len(result.Comments)-1].Time
				if page.offset >= 5000 && (page.cursor <= 0 || cursor == page.cursor && offset >= 5000) {
					page.more = false
				}
			}
			page.arrival = time.Time{} // capture the first frame using the new rows
		})
	}()
}

func appendNewComments(rows, next []music.Comment) []music.Comment {
	if len(rows) == 0 {
		return append(rows, next...)
	}
	seen := make(map[string]struct{}, len(rows)+len(next))
	for _, cm := range rows {
		seen[cm.ID] = struct{}{}
	}
	for _, cm := range next {
		if _, ok := seen[cm.ID]; !ok {
			rows = append(rows, cm)
			seen[cm.ID] = struct{}{}
		}
	}
	return rows
}

func (a *app) refreshMagazine(reply string) {
	s := &a.collectionSocial
	order := s.view
	if order == magazineCollectors {
		order = magazineLatest
	}
	if reply == "" {
		s.view, order = magazineLatest, magazineLatest
		s.scroll = ui.ListState{}
	}
	// The other sort will reload when selected, without keeping a stale count.
	other := &s.mag.pages[1-order]
	if other.busy {
		other.refresh = true
	} else {
		*other = magazinePage{}
	}
	a.loadMagazine(order, true)
	if floor := s.mag.floors[reply]; floor != nil {
		a.loadMagazineFloor(reply, floor, true)
	}
}

func (a *app) toggleMagazineFloor(id string) {
	m := &a.collectionSocial.mag
	if m.floors == nil {
		m.floors = make(map[string]*magazineFloor)
	}
	floor := m.floors[id]
	if floor == nil {
		floor = &magazineFloor{}
		m.floors[id] = floor
	}
	floor.open = !floor.open
	floor.collapsed = !floor.open
	if floor.open && !floor.loaded {
		a.loadMagazineFloor(id, floor, false)
	}
}

func (a *app) loadMagazineFloor(id string, floor *magazineFloor, reset bool) {
	s := &a.collectionSocial
	if floor.busy {
		floor.refresh = floor.refresh || reset
		return
	}
	cursor := int64(-1)
	if floor.loaded && !reset {
		cursor = floor.cursor
	}
	thread, gen, revision := s.thread, a.accountScope.Current(), s.revision
	floor.busy, floor.err = true, ""
	replies := collectionReplies
	go func() {
		result, next, err := replies(thread, id, cursor)
		a.post(func() {
			if gen != a.accountScope.Current() || revision != s.revision {
				return
			}
			floor.busy = false
			if floor.refresh {
				floor.refresh = false
				a.loadMagazineFloor(id, floor, true)
				return
			}
			if err != nil || result == nil {
				floor.err, floor.retryReset = "回复读取失败", reset
				return
			}
			if reset {
				floor.rows = nil
			}
			floor.rows = appendNewComments(floor.rows, result.Comments)
			floor.loaded, floor.more = true, result.More && len(result.Comments) > 0 && next != cursor
			floor.total, floor.cursor = max(result.Total, len(floor.rows)), next
		})
	}()
}

// Thread replies supplied in the list are shown inline, with no duplicate
// top-level copy. A parent absent from this page remains a quoted comment.
func (p *magazinePage) indexConversations() {
	if p.roots != nil || len(p.rows) == 0 {
		return
	}
	p.roots = make([]int, len(p.rows))
	for i := range p.rows {
		p.roots[i] = i
	}
	for _, ids := range p.previews {
		slices.SortStableFunc(ids, func(a, b int) int { return cmp.Compare(p.rows[a].Time, p.rows[b].Time) })
	}
}
