// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

// An album's, a playlist's and a podcast's page say how many saved it,
// commented on it and shared it, as NetEase's own apps do, each number on
// the button that does it (#115); the comments come out in the drawer of
// Now Playing's, beside the songs they speak of.

// albumCounts loads how many saved an album, and the like, from the
// threads of its source; tests replace it.
var albumCounts = func(ref music.Ref, thread string) (music.Counts, error) {
	th := sourceExtensions(ref).Threads
	if th == nil || thread == "" {
		return music.Counts{}, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	n, err := th.Counts(ctx, thread)
	if err != nil || n == nil {
		return music.Counts{}, cmp.Or(err, music.ErrUnavailable)
	}
	return *n, nil
}

// pageSocial is the comments' drawer over the pages, and the numbers on the
// buttons of the page shown, as they roll.
type pageSocial struct {
	out     bool
	at      route              // the page the comments are of
	cs      commentState       // the comments, kept as the drawer goes back
	gen     accountscope.Token // the login they were loaded for
	k       float32            // how far out the drawer is, eased, 0 to 1
	lift    float32            // how far up its foot is, over the bar of a batch
	head    rollState          // the count over the comments
	rolls   map[string]*rollState
	rollsOf route // the page rolls are of
	// stackOf is the page whose covers showed beside it, and in which frame.
	stackOf    route
	stackFrame uint64
	// song is the song whose comments are out in place of the page's, from
	// its row's button (#245); songOn, whether they are.
	song   music.Track
	songOn bool
}

// drawerThread names the comments the drawer over the page holds: a
// song's, or those of what the page is about.
func (a *app) drawerThread() string {
	if s := &a.more.social; s.songOn {
		return s.song.Thread
	}
	return a.pageThread()
}

// drawerSource is the source of the comments the drawer holds.
func (a *app) drawerSource() string {
	if s := &a.more.social; s.songOn {
		return s.song.Source
	}
	return a.route.ref.Source
}

// songCommentsOut reports whether the comments of the song k are out over
// the page.
func (a *app) songCommentsOut(k music.TrackKey) bool {
	return a.collectionSocial.open && a.collectionSocial.thread != "" && a.collectionSocial.thread == "R_SO_4_"+k.Ref.ID
}

// toggleSongComments opens Rhine's collection social panel for tr.
func (a *app) toggleSongComments(tr music.Track) {
	thread := tr.Thread
	if thread == "" && tr.Source == music.NetEase {
		thread = "R_SO_4_" + tr.ID
	}
	if thread == "" {
		return
	}
	a.openCollectionSocial(thread, tr.Name, music.Ref{})
}

// loadDrawerComments loads the comments the drawer holds, unless they are
// those loaded, for the login signed in.
func (a *app) loadDrawerComments() {
	s := &a.more.social
	thread := a.drawerThread()
	gen := a.accountScope.Current()
	if s.cs.thread != thread || s.gen != gen {
		s.cs, s.gen = commentState{source: a.drawerSource(), thread: thread}, gen
		a.loadComments(&s.cs)
	}
}

// pageThread names the comments of what the page shown is about, or "" if
// it has none.
func (a *app) pageThread() string {
	ref := a.route.ref
	if ref.Source != music.NetEase {
		return ""
	}
	if sourceExtensions(ref).Threads == nil {
		return ""
	}
	switch a.route.page {
	case pageAlbum:
		return "R_AL_3_" + ref.ID
	case pagePlaylist:
		return "A_PL_0_" + ref.ID
	case pagePodcast:
		return "A_DR_14_" + ref.ID
	}
	return ""
}

// pageCommentsOut reports whether the drawer of comments is out over the
// page shown: its own, or a song's of it.
func (a *app) pageCommentsOut() bool {
	return a.more.social.out && a.more.social.at == a.route && a.drawerThread() != ""
}

// ownCommentsOut reports whether the comments of the page shown are out,
// not a song's.
func (a *app) ownCommentsOut() bool {
	thread := a.pageThread()
	return thread != "" && a.collectionSocial.open && a.collectionSocial.thread == thread
}

func (a *app) pageSocialTarget() (thread, title string, playlist music.Ref) {
	thread = a.pageThread()
	ref := a.route.ref
	switch a.route.page {
	case pageAlbum:
		if d := a.albums[ref]; d != nil && d.album != nil {
			title = d.album.Album.Name
		}
	case pagePlaylist:
		playlist = ref
		if pl := a.playlists[ref]; pl != nil {
			title = pl.Name
		}
	case pagePodcast:
		if d := a.podcasts[ref]; d != nil && d.show != nil {
			title = d.show.Name
		}
	}
	return thread, title, playlist
}

// togglePageComments opens Rhine's collection social panel for the current page.
func (a *app) togglePageComments() {
	thread, title, playlist := a.pageSocialTarget()
	if thread == "" {
		return
	}
	a.openCollectionSocial(thread, title, playlist)
}

// pageCommentCount is how many comments the page shown has: as many as
// NetEase said with the page, or as its comments said since.
func (a *app) pageCommentCount(n int) int {
	if cs := &a.more.social.cs; cs.loaded && cs.thread == a.pageThread() && a.more.social.gen == a.accountScope.Current() {
		return cs.total
	}
	return n
}

// socialWide is how wide a page is, at least, for the buttons of its header
// to have all their room; playlistStack, for a playlist's to leave room for
// its covers beside.
const (
	socialWide    = 760
	playlistStack = 960
)

// headFit is how close the buttons of a header are set, and their words in
// them.
type headFit struct{ pad, gap float32 }

// headFitFor is how close they are on a page w wide: in the narrowest
// windows, all in a line still.
func headFitFor(w float32, tight bool) headFit {
	switch {
	case w < 700:
		return headFit{pad: 7, gap: 5}
	case tight:
		return headFit{pad: 12, gap: 8}
	}
	return headFit{pad: 15, gap: 10}
}

var socialDrawerMove = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond}}

const socialDrawerMaxW float32 = 380

func pillBase(c *ui.Context, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(36).PaddingX(16).Gap(7).Radius(999).AlignItems(ui.Center).TextColor(fg).FocusRing(false)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	return b
}

func pillIcon(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := pillBase(c, bg, fg).Width(36).PaddingX(0).Justify(ui.Center).Shrink(0).Label(label).Tooltip(label)
	b.Children(func() { ui.Icon(c, icon).Size(15, 15) })
	return b
}

func countBadgeWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return max(18, float32(len(strconv.Itoa(n)))*7+10) + 6
}

// eased is fit as the buttons of row come to it.
func (fit headFit) eased(a *app, row ui.Element) headFit {
	if a.motion == motionFull {
		fit.pad, fit.gap = row.AnimateTo("pad", fit.pad, socialDrawerMove), row.AnimateTo("gap", fit.gap, socialDrawerMove)
	}
	return fit
}

// headRow is the row of a header's buttons on a page w wide, in a line
// where they fit in one.
func (a *app) headRow(c *ui.Context, w float32, tight bool) (ui.Element, headFit) {
	row := ui.Row(c.Key("head-buttons"))
	fit := headFitFor(w, tight).eased(a, row)
	if w < 860 {
		row.Wrap()
	}
	return row.GapX(fit.gap).GapY(8).Margin(10, 0, 0, 0), fit
}

// playlistTight reports whether the buttons of a playlist's page w wide do
// without what words they can: the covers beside them take room too.
func playlistTight(w float32) bool {
	return w < 860 || w >= playlistStack && w < 1080
}

// wordPill is a pillButton that closes up round its icon, its words going,
// where there is no room for them.
func (a *app) wordPill(c *ui.Context, icon *ui.SVG, label string, words bool) ui.Element {
	return a.countPill(c, icon, label, 0, words)
}

// countPill is a wordPill with how many things wait in what it opens (下载队列,
// 上传列表) as a badge: after its words, or on the corner of its icon once
// they go. A plain number after the words read as which queue it was.
func (a *app) countPill(c *ui.Context, icon *ui.SVG, label string, n int, words bool) ui.Element {
	p := a.pal
	name := label
	if n > 0 {
		name = fmt.Sprintf("%s，%d 首", label, n)
	}
	b := pillBase(c, p.hover.Over(p.bg), p.text).Gap(0).Label(name)
	k := b2f(words)
	if a.motion == motionFull {
		k = b.AnimateTo("words", k, socialDrawerMove)
	}
	b.PaddingX(lerp(11, 18, k))
	if !words {
		b.Tooltip(name)
	}
	b.Children(func() {
		ui.Box(c.Key("icon")).Size(14, 14).Shrink(0).Children(func() {
			ui.Icon(c, icon).Size(14, 14)
			if n > 0 && k < 0.5 {
				countBadge(c.Key("corner"), n, p.accent, p.onAccent).Absolute().Top(-7).Left(9)
			}
		})
		if k <= 0.01 {
			return
		}
		// The words stay whole, cut off by the pill as it closes.
		room := max(0, (wordPillText(label)+8+countBadgeWidth(n))*k)
		row := ui.Row(c.Key("words")).Width(room).Height(20).Shrink(0).Clip().AlignItems(ui.Center).Opacity(easeRange(k, 0.2, 0.9))
		if k < 0.99 {
			row.Effect(sideEdgeFade{depth: 22 * clamp01((1-k)*5)})
		}
		row.Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(600).SingleLine().Width(wordPillText(label)).Shrink(0).Margin(0, 0, 0, 8)
			if n > 0 && k >= 0.5 {
				countBadge(c.Key("after"), n, p.accent, p.onAccent).Margin(0, 0, 0, 6)
			}
		})
	})
	return b
}

// sideEdgeFade fades the right end of what it is on, depth DIPs of it.
type sideEdgeFade struct{ depth float32 }

func (sideEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f sideEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X + from*scale, Y: inset.Y, W: (to - from) * scale, H: box.H * scale}
		dst := ui.Rect{X: box.X + from, Y: box.Y, W: to - from, H: box.H}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	depth := min(f.depth, box.W)
	solid := box.W - depth
	if solid > 0 {
		draw(0, solid, 1)
	}
	const steps = 12
	for i := range steps {
		t := float32(i) / steps
		draw(solid+depth*t, solid+depth*(t+1.0/steps), 1-(t+0.5/steps))
	}
}

// wordPillText is how wide the words of a wordPill are, full-width
// characters all.
func wordPillText(label string) float32 { return float32(utf8.RuneCountInString(label))*14 + 1 }

// pageDrawerFrom is how wide a page is, at least, to make room for the
// drawer: in a narrower one it goes over the songs.
const pageDrawerFrom = 1200

// pageDrawerWidth is how wide the drawer is over a page w wide.
func pageDrawerWidth(w float32) float32 { return min(socialDrawerMaxW, w-32) }

// pageDrawerGap is between the page, its scroll bar at its edge, and the
// drawer, which is 16 from the window's.
const pageDrawerGap = 8

// pageRoom is how much of a page w wide the drawer takes from its right, k
// of the way out.
func pageRoom(w, k float32) float32 {
	if w < pageDrawerFrom {
		return 0
	}
	return k * (pageDrawerWidth(w) + 16 + pageDrawerGap)
}

// pageRoomNow is the room the drawer takes as it moves: none from another
// page than its own, which it leaves over.
func (a *app) pageRoomNow(w float32) float32 {
	if a.more.social.at != a.route {
		return 0
	}
	if a.motion == motionLite {
		// It only fades: the songs make room at once.
		return pageRoom(w, b2f(a.pageCommentsOut()))
	}
	return pageRoom(w, a.more.social.k)
}

// pageWidth is how wide the page is, beside the sidebar and the drawer, as
// it will be once the drawer has come to rest: what shows for a width
// changes as the drawer starts, not somewhere on its way.
func (a *app) pageWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	w -= a.sideWidth(w)
	return w - pageRoom(w, b2f(a.pageCommentsOut()))
}

// stackFits reports whether the covers beside a playlist have room: those
// showing stay while the drawer moves, others come once it made room.
func (a *app) stackFits(c *ui.Context) bool {
	s := &a.more.social
	to := a.pageWidth(c)
	if to < playlistStack {
		return false
	}
	w, _ := c.Size()
	w -= a.sideWidth(w)
	kept := s.stackOf == a.route && s.stackFrame+1 >= a.mk.frame
	if !kept && w-a.pageRoomNow(w) < to-60 {
		return false
	}
	s.stackOf, s.stackFrame = a.route, a.mk.frame
	return true
}

// pageDrawerStep moves the drawer, on main, the box of the page.
func (a *app) pageDrawerStep(main ui.Element) {
	s := &a.more.social
	to := b2f(a.pageCommentsOut())
	switch a.motion {
	case motionOff:
		s.k = to
	case motionLite:
		s.k = main.AnimateTo("page-comments", to, motionFade)
	default:
		s.k = main.AnimateTo("page-comments", to, socialDrawerMove)
	}
	if to == 0 && s.k < 0.001 {
		s.k = 0
	}
	// Above the bar of a batch, too.
	s.lift = b2f(a.batch.on) * 60
	if a.motion == motionFull {
		s.lift = main.AnimateTo("page-comments-lift", s.lift, motionPane)
	}
}

// pageDrawer is a no-op in Rhine, which renders comments via collectionSocialDrawer.
func (a *app) pageDrawer(c *ui.Context, foreground float32) {}

// socialPill is a button of a page's header with how many did what it does:
// the label where none did, or NetEase has not said, or its icon alone
// where bare. what is said of the number as the pointer rests on it, as
// 人收藏.
func (a *app) socialPill(c *ui.Context, key string, icon *ui.SVG, label string, bare bool, n int, what string, fg ui.Color, on bool, fit headFit) ui.Element {
	p := a.pal
	bg := p.hover.Over(p.bg)
	if on {
		bg = p.press.Over(p.bg)
	}
	b := pillBase(c.Key(key), bg, fg).Label(label)
	if bare && n == 0 {
		// A round button, as wide as it is high.
		b.Width(36).PaddingX(0).Justify(ui.Center).Shrink(0)
		b.Children(func() { ui.Icon(c, icon).Size(15, 15) })
		return b.Tooltip(label)
	}
	b.PaddingX(fit.pad)
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15)
		text := label
		if n > 0 {
			text = count(n)
		}
		ui.Text(c, text).FontSize(14).FontWeight(600).FontFeatures("tnum").SingleLine()
	})
	if n > 0 {
		b.Tooltip(grouped(n) + " " + what)
	} else {
		b.Tooltip(label)
	}
	return b
}

// grouped writes n with its thousands apart, as 15,381.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// commentPill brings out the comments of the page, n of them.
func (a *app) commentPill(c *ui.Context, n int, fit headFit) {
	if a.socialPill(c, "comments", iconComment, "评论", false, a.pageCommentCount(n), "条评论", a.pal.text, a.ownCommentsOut(), fit).Clicked() {
		a.togglePageComments()
	}
}

// sharePill offers the link of a page, of kind, named name, shared n times.
func (a *app) sharePill(c *ui.Context, kind, name, url string, n int, fit headFit) {
	b := a.socialPill(c, "share", iconShare, "分享", true, n, "次分享", a.pal.text, false, fit)
	if b.Clicked() {
		a.menuBelow(b, false, [][]menuAction{a.linkActions(kind, name, url)}, nil)
	}
}

// savePill saves what the page shows or unsaves it, saved by n listeners.
func (a *app) savePill(c *ui.Context, saved bool, n int, fit headFit) ui.Element {
	label, icon, color, what := "收藏", iconHeart, a.pal.text, "人收藏"
	if saved {
		label, icon, color, what = "已收藏", iconHeartFill, a.pal.accent, "人收藏，你已收藏"
	}
	return a.socialPill(c, "save", icon, label, false, n, what, color, false, fit)
}

// linkActions are what there is to do with the link of a kind of page, as
// 歌单, named name.
func (a *app) linkActions(kind, name, url string) []menuAction {
	return []menuAction{
		{label: "复制" + kind + "链接", icon: iconCopy, do: func() { copyText(url) }},
		{label: "复制" + kind + "名和链接", icon: iconCopy, do: func() { copyText(name + "\n" + url) }},
		{label: "在浏览器中打开", icon: iconLink, do: func() {
			if err := mygo.Shell.OpenExternal(url); err != nil {
				a.toast = "无法打开浏览器"
			}
		}},
	}
}

// savedBy says how many saved a playlist of the listener's own, who cannot
// save it themselves and so has no button that says it.
func savedBy(n int) string { return fmt.Sprintf("%s 人收藏", count(n)) }

// loadAlbumCounts asks how many saved the album ref and the like, anew
// each time its page shows: at once for NetEase's, whose thread its ID
// names, once the page came for another source's.
func (a *app) loadAlbumCounts(ref music.Ref) {
	d := a.albums[ref]
	if d == nil || d.counting {
		return
	}
	thread := ""
	switch {
	case d.album != nil:
		thread = d.album.Album.Thread
	case ref.Source == music.NetEase:
		thread = "R_AL_3_" + ref.ID
	}
	if thread == "" {
		return
	}
	d.counting = true
	rev := d.countsRev
	go func() {
		n, err := albumCounts(ref, thread)
		a.post(func() { d.countsCame(n, rev, err) })
	}()
}

// countsCame takes n, the numbers asked for at rev: not those from before
// the listener saved the album, or unsaved it.
func (d *albumData) countsCame(n music.Counts, rev int, err error) {
	d.counting = false
	if err == nil && rev == d.countsRev {
		d.counts = n
	}
}

// savedCounted counts the listener in among those who saved the album, or
// out.
func (d *albumData) savedCounted(saved bool) {
	d.countsRev++
	if d.counts.Saved == 0 && !saved {
		return
	}
	if saved {
		d.counts.Saved++
	} else {
		d.counts.Saved--
	}
}

// refreshPodcastCounts asks for the numbers of a podcast already loaded
// anew, as its page shows again.
func (a *app) refreshPodcastCounts(d *podcastData, ref music.Ref) {
	if d.counting || time.Since(d.countedAt) < personalRefreshGap {
		return
	}
	d.counting = true
	go func() {
		page, err := sourceShow(ref)
		a.post(func() {
			d.counting, d.countedAt = false, time.Now()
			if err != nil || d.show == nil || d.subscribing || page.Show.Subscribed != d.show.Subscribed {
				return
			}
			fresh := page.Show
			d.show.Subscribers, d.show.Comments, d.show.Shares = fresh.Subscribers, fresh.Comments, fresh.Shares
		})
	}()
}

// drawerAbout is the song the drawer's comments are of, under its title,
// or "" for the page's own.
func (a *app) drawerAbout() string {
	s := &a.more.social
	if !s.songOn {
		return ""
	}
	if artists := s.song.ArtistNames(); artists != "" {
		return s.song.Name + " · " + artists
	}
	return s.song.Name
}

// Rhine collection social / magazine hooks.

type connectionPage struct {
	rows                  []music.User
	loaded, loading, more bool
	err                   string
}

type collectionSocialState struct {
	open               bool
	thread, title      string
	playlist           music.Ref
	revision           uint64
	view               int
	loaded, busy, more bool
	latest, hot        []music.Comment
	collectors         connectionPage
	pending            map[string]bool
	draft, err         string
	reply              string
	replyName          string
	posting            bool
	scroll             ui.ListState
	mag                collectionMagazine
}

var collectionComments = func(thread string, offset, limit int) (*music.CommentPage, error) {
	th := accountExtensions().Threads
	if th == nil || thread == "" {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return th.Comments(ctx, thread, offset, limit)
}

func (a *app) resetCollectionSocialForAccount() {
	a.collectionSocial = collectionSocialState{}
}

// closeCollectionSocial hides the panel without changing its thread or draft.
func (a *app) closeCollectionSocial() {
	a.collectionSocial.open = false
}

func (a *app) openCollectionSocial(thread, title string, playlist music.Ref) {
	s := &a.collectionSocial
	a.closeMessages()
	if s.thread == thread && s.isMagazine() && s.open {
		s.open = false
		return
	}
	if s.thread != thread {
		toolsTop, toolsRoute := s.mag.toolsTop, s.mag.toolsRoute
		a.collectionSocial = collectionSocialState{thread: thread, title: title, playlist: playlist, revision: s.revision + 1, pending: make(map[string]bool)}
		s.mag.toolsTop, s.mag.toolsRoute = toolsTop, toolsRoute
	}
	s.open = true
	if s.isMagazine() {
		s.mag.route = a.route
		if s.view != magazineCollectors && !s.mag.pages[s.view].loaded {
			a.loadMagazine(s.view, false)
		}
		return
	}
	if !s.loaded {
		a.loadCollectionComments(true)
	}
}

func (a *app) loadCollectionComments(reset bool) {
	s := &a.collectionSocial
	if s.busy || !reset && !s.more {
		return
	}
	offset := len(s.latest)
	if reset {
		offset = 0
	}
	thread, gen, revision := s.thread, a.accountScope.Current(), s.revision
	s.busy, s.err = true, ""
	go func() {
		result, err := collectionComments(thread, offset, 30)
		a.post(func() {
			if gen != a.accountScope.Current() || revision != s.revision {
				return
			}
			s.busy = false
			if err != nil || result == nil {
				s.err = "无法读取评论"
				return
			}
			if reset {
				s.latest = nil
				s.hot = result.Hot
			}
			s.latest = append(s.latest, result.Comments...)
			s.loaded, s.more = true, result.More && len(result.Comments) > 0
		})
	}()
}

func (a *app) loadCollectors() {
	s := &a.collectionSocial
	d := &s.collectors
	if s.playlist.IsZero() || d.loading || d.loaded && !d.more {
		return
	}
	d.loaded, d.more = true, false
}

func (a *app) collectionLike(cm music.Comment) {
	s := &a.collectionSocial
	if a.profile == nil || s.pending[cm.ID] {
		return
	}
	if s.pending == nil {
		s.pending = make(map[string]bool)
	}
	s.pending[cm.ID] = true
	thread, gen, revision := s.thread, a.accountScope.Current(), s.revision
	go func() {
		err := likeComment(accountSource, thread, cm.ID, !cm.Liked)
		a.post(func() {
			if gen != a.accountScope.Current() || revision != s.revision {
				return
			}
			delete(s.pending, cm.ID)
			if err != nil {
				s.err = "点赞未成功，请重试"
				return
			}
			lists := [][]music.Comment{s.latest, s.hot}
			for i := range s.mag.pages {
				lists = append(lists, s.mag.pages[i].rows)
			}
			for _, floor := range s.mag.floors {
				lists = append(lists, floor.rows)
			}
			for _, list := range lists {
				for i := range list {
					if list[i].ID == cm.ID {
						list[i].Liked = !cm.Liked
						if cm.Liked {
							list[i].Likes = max(0, cm.Likes-1)
						} else {
							list[i].Likes = cm.Likes + 1
						}
					}
				}
			}
		})
	}()
}

func (a *app) postCollectionComment() {
	s := &a.collectionSocial
	draft := s.draft
	body := strings.TrimSpace(draft)
	limit := 500
	if s.isMagazine() {
		limit = 140
	}
	if a.profile == nil || s.posting || body == "" || utf8.RuneCountInString(body) > limit {
		return
	}
	thread, gen, revision, reply := s.thread, a.accountScope.Current(), s.revision, s.reply
	s.posting, s.err = true, ""
	go func() {
		th := accountExtensions().Threads
		var err error
		if th == nil {
			err = music.ErrUnsupported
		} else {
			ctx, cancel := sourceContext()
			_, err = th.Post(ctx, thread, body)
			cancel()
		}
		a.post(func() {
			if gen != a.accountScope.Current() || revision != s.revision {
				return
			}
			s.posting = false
			if err != nil {
				s.err = "发布未确认，草稿已保留，请刷新后检查"
				return
			}
			if s.draft == draft {
				s.draft = ""
				s.reply = ""
				s.replyName = ""
			}
			if s.isMagazine() {
				a.refreshMagazine(reply)
			} else {
				a.loadCollectionComments(true)
			}
		})
	}()
}

func (a *app) collectionSocialDrawer(c *ui.Context) {
	s := &a.collectionSocial
	if s.isMagazine() {
		if s.mag.route != a.route {
			s.open = false
		}
		return
	}
	if !s.open {
		return
	}
	a.sideDrawer(c, "collection-social", "歌单社交", &s.open, func() {
		p := a.pal
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, s.title).FontSize(19).FontWeight(700).Grow(1).Basis(0).MinWidth(0).SingleLine()
			if iconButton(c.Key("close"), iconX, 16, p.muted, "关闭评论").Clicked() {
				s.open = false
			}
		})
		labels := []string{"最新评论", "热门评论"}
		if !s.playlist.IsZero() {
			labels = append(labels, "收藏者")
		}
		a.segmentedControl(c.Key("sort"), &s.view, labels, true, func(i int) {
			s.view = i
			s.scroll = ui.ListState{}
			if i == 2 && !s.collectors.loaded {
				a.loadCollectors()
			}
		})
		if s.view == 2 {
			d := &s.collectors
			if d.err != "" {
				ui.Text(c, d.err).FontSize(13).TextColor(p.muted)
			}
			if d.loading && len(d.rows) == 0 {
				a.empty(c, "正在读取…")
			}
			if d.loaded && len(d.rows) == 0 {
				a.empty(c, "暂无收藏者")
			}
			ui.Scroll(c.Key("collectors")).Grow(1).Children(func() {
				for i := range d.rows {
					u := &d.rows[i]
					if ui.Button(c.Key(u.ID), "查看 "+u.Name).Clicked() {
						s.open = false
						a.open(route{page: pageUser, ref: accountRef(u.ID)})
					}
				}
				if d.more || d.err != "" {
					if ui.Button(c.Key("more"), "加载更多收藏者").Disabled(d.loading).Clicked() {
						a.loadCollectors()
					}
				}
			})
			return
		}
		if s.err != "" {
			ui.Text(c, s.err).FontSize(13).TextColor(p.muted)
			if ui.Button(c.Key("retry"), "重新加载评论").Disabled(s.busy).Clicked() {
				a.loadCollectionComments(true)
			}
		}
		rows := s.latest
		if s.view == 1 {
			rows = s.hot
		}
		if len(rows) == 0 {
			label := "暂无评论"
			if s.busy {
				label = "正在读取评论…"
			}
			a.empty(c, label)
		}
		more := s.view == 0 && s.more
		n := len(rows)
		if more {
			n++
		}
		ui.List(c.Key("comments"), &s.scroll, n, func(i int) {
			if i >= len(rows) {
				if ui.Button(c.Key("more"), "加载更多评论").Disabled(s.busy).Clicked() {
					a.loadCollectionComments(false)
				}
				return
			}
			a.collectionCommentRow(c.Key(rows[i].ID), rows[i])
		}).Grow(1).MinHeight(0)
		if a.profile != nil {
			if s.reply != "" && ui.Button(c.Key("clear-reply"), "取消回复 "+s.replyName).Clicked() {
				s.reply = ""
				s.replyName = ""
			}
			ui.TextArea(c.Key("draft"), &s.draft).Placeholder("写评论").Label("评论草稿").Height(72)
			if ui.Button(c.Key("post"), "发布评论").Disabled(s.posting || strings.TrimSpace(s.draft) == "" || utf8.RuneCountInString(s.draft) > 500).Clicked() {
				a.postCollectionComment()
			}
		}
	})
}

func (a *app) collectionCommentRow(c *ui.Context, cm music.Comment) {
	p, s := a.pal, &a.collectionSocial
	ui.Row(c).Padding(10).Gap(10).AlignItems(ui.Start).Radius(14).Background(p.hover).Children(func() {
		a.cover(c, cm.AvatarURL, 120, 32, 16)
		content := cm.Text
		words := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Selectable().SelectionColor(a.pal.accent.Alpha(0.32))
		words.ContextMenu(func(m *ui.Menu) {
			m.EditItems()
			m.Separator()
			if m.Item("复制评论").Chosen() {
				_ = copyText(content)
			}
		})
		words.Children(func() {
			ui.Text(c, cm.Author).FontSize(13).FontWeight(650)
			ui.Text(c, cm.Text).FontSize(14).LineHeight(1.45)
			if len(cm.Replied) > 0 {
				r := cm.Replied[0]
				ui.Text(c, "@"+r.Author+"："+r.Text).FontSize(12).TextColor(p.muted)
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if cm.Time > 0 {
					ui.Text(c, commentTime(time.UnixMilli(cm.Time), c.Now())).Grow(1).FontSize(11).TextColor(p.muted)
				}
				label := "赞"
				if cm.Liked {
					label = "取消赞"
				}
				if ui.Button(c.Key("like"), fmt.Sprintf("%s %d", label, cm.Likes)).Disabled(a.profile == nil || s.pending[cm.ID]).Clicked() {
					a.collectionLike(cm)
				}
				if a.profile != nil && ui.Button(c.Key("reply"), "回复").Clicked() {
					s.reply, s.replyName = cm.ID, cm.Author
				}
			})
		})
	})
}

func (a *app) copyCollectionLink(url string) {
	if copyText(url) == nil {
		a.toast = "已复制链接"
	} else {
		a.toast = "复制链接失败"
	}
}

func (a *app) collectionCommentButton(c *ui.Context, label string, n int, thread, title string, id music.Ref) {
	if a.collectionAction(c.Key("collection-comments"), iconComment, label, false, n).Clicked() {
		a.openCollectionSocial(thread, title, id)
	}
}

func (a *app) collectionShareButton(c *ui.Context, url string, n int) {
	if a.collectionAction(c.Key("collection-share"), iconShare, "分享链接", false, n).Clicked() {
		a.copyCollectionLink(url)
	}
}

func (a *app) playlistCommentsButton(c *ui.Context, ref music.Ref, pl *music.Playlist) {
	thread := pl.Thread
	if thread == "" && ref.Source == music.NetEase {
		thread = "A_PL_0_" + ref.ID
	}
	a.collectionCommentButton(c, "歌单评论", pl.Comments, thread, pl.Name, ref)
	a.collectionShareButton(c, pl.URL, pl.Shares)
}
