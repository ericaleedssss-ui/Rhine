package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// listViewChoices is the part of a track list that follows a history visit.
type listViewChoices struct {
	query      string
	sort       int
	album      string
	indexOpen  bool
	indexQuery string
}

// plView holds the listener's choices and the list derived from them.
type plView struct {
	route route
	listViewChoices
	// What these gave last, sorting and searching a thousand songs being more
	// than a frame should do each time.
	of      *netease.Track
	n       int
	asked   string
	sorted  int
	tracks  []netease.Track
	whole   []netease.Track
	matched bool
	opened  albumGroup
	only    string // the album the songs shown were kept to
	// groups are the albums the songs shown fall in, sorted by album; all,
	// those of every song matched, for the album index.
	groups, all []albumGroup
	// backRow is the row the albums showed at the top as one opened, to go
	// back to (ui_album_open.go).
	backRow int
	// move is an album to open or close as the list builds next.
	move *albumMove
}

// albumGroup is an album's songs, together in a list sorted by album: from
// start, n of them.
type albumGroup struct {
	key                 string // albumKey of its songs
	name, artist, cover string
	id                  int64 // the album's, when NetEase knows it
	artistID            int64 // the artist's, for a group of an artist's songs
	start, n            int
	length              time.Duration
}

// Where 按歌手 and 按专辑 are among plSorts: those whose songs show under
// a title for each artist or album.
const (
	sortArtist = 2
	sortAlbum  = 4
)

var plSorts = []string{"默认排序", "按歌名", "按歌手", "按时长", "按专辑"}

// albumArtist tells apart albums of one name that NetEase does not know,
// as files of the listener's: by their artist. NetEase's own albums are
// told apart by their ID, and keep their songs of several artists together.
func albumArtist(t *netease.Track) string {
	if t.Album.ID != 0 {
		return ""
	}
	return strings.ToLower(albumDisplayArtist(t))
}

func albumDisplayArtist(t *netease.Track) string {
	if artist := strings.TrimSpace(t.Album.TagArtist); artist != "" {
		return artist
	}
	if t.LocalPath != "" && len(t.Artists) > 0 && t.Artists[0].ID == 0 {
		return leadArtist(firstArtist(t))
	}
	return firstArtist(t)
}

// artistSeparators part the artists a file names in one: the first of them
// leads.
var artistSeparators = []string{" feat. ", " feat ", " ft. ", " ft ", " Feat. ", " Ft. ", " FEAT. ", "(feat.", "(ft.", " / ", ";", "；", "、", ",", "，"}

// leadArtist is the first of the artists names says in one.
func leadArtist(names string) string {
	lead := names
	for _, sep := range artistSeparators {
		if i := strings.Index(lead, sep); i > 0 {
			lead = lead[:i]
		}
	}
	if lead = strings.TrimSpace(lead); lead != "" {
		return lead
	}
	return strings.TrimSpace(names)
}

// joinKnownAlbums gives the files of tracks that NetEase knows no album of
// the album of songs of tracks it does know, of their name and artist: one
// album's songs found on NetEase and those not were two albums (#347).
func joinKnownAlbums(tracks []netease.Track) {
	type known struct {
		id      int64
		name    string
		pic     string
		artists map[string]bool
	}
	albums := map[string][]*known{}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID == 0 || t.Album.Name == "" {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Album.Name))
		var k *known
		for _, c := range albums[name] {
			if c.id == t.Album.ID {
				k = c
			}
		}
		if k == nil {
			k = &known{id: t.Album.ID, name: t.Album.Name, pic: t.Album.PicURL, artists: map[string]bool{}}
			albums[name] = append(albums[name], k)
		}
		k.artists[strings.ToLower(albumDisplayArtist(t))] = true
		for _, ar := range t.Artists {
			k.artists[strings.ToLower(ar.Name)] = true
		}
	}
	if len(albums) == 0 {
		return
	}
	for i := range tracks {
		t := &tracks[i]
		if t.LocalPath == "" || t.Album.ID != 0 || t.Album.Name == "" {
			continue
		}
		cands := albums[strings.ToLower(strings.TrimSpace(t.Album.Name))]
		lead := strings.ToLower(albumDisplayArtist(t))
		var to *known
		for _, c := range cands {
			if c.artists[lead] {
				to = c
				break
			}
		}
		if to == nil && len(cands) == 1 && (lead == "" || lead == "未知歌手") {
			to = cands[0]
		}
		if to != nil {
			t.Album.ID, t.Album.Name = to.id, to.name
			if t.Album.PicURL == "" {
				t.Album.PicURL = to.pic
			}
		}
	}
}

// byAlbum orders songs so that each album's keep together: by the album's
// name, then which album of that name it is, and within it as the album
// originally supplies them. Songs of no album come last.
func byAlbum(x, y netease.Track) int {
	if (x.Album.Name == "") != (y.Album.Name == "") {
		if x.Album.Name == "" {
			return 1
		}
		return -1
	}
	if c := strings.Compare(x.Album.Name, y.Album.Name); c != 0 {
		return c
	}
	if x.Album.ID != y.Album.ID {
		if x.Album.ID < y.Album.ID {
			return -1
		}
		return 1
	}
	if c := strings.Compare(albumArtist(&x), albumArtist(&y)); c != 0 {
		return c
	}
	return 0
}

// albumGroups finds the albums of tracks, sorted by byAlbum.
func albumGroups(tracks []netease.Track) []albumGroup {
	var groups []albumGroup
	for i := range tracks {
		t := &tracks[i]
		if n := len(groups); n > 0 && byAlbumOnly(&tracks[groups[n-1].start], t) {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.PicURL
			}
			if g.artist != albumDisplayArtist(t) {
				g.artist = "多位歌手"
			}
			continue
		}
		name := t.Album.Name
		if name == "" {
			name = "未知专辑"
		}
		groups = append(groups, albumGroup{key: albumKey(t), name: name, artist: albumDisplayArtist(t), cover: t.Album.PicURL, id: t.Album.ID,
			start: i, n: 1, length: t.Length()})
	}
	return groups
}

// byAlbumOnly reports whether x and y are of one album.
func byAlbumOnly(x, y *netease.Track) bool {
	return albumKey(x) == albumKey(y)
}

// albumKey names the album of t, as byAlbum tells albums apart.
func albumKey(t *netease.Track) string {
	return fmt.Sprintf("%s\x1f%d\x1f%s", t.Album.Name, t.Album.ID, albumArtist(t))
}

// listShown returns the songs of tracks that show, in the order they show.
func (a *app) listShown(tracks []netease.Track) []netease.Track {
	v := &a.plView
	if v.route != a.route {
		*v = plView{route: a.route}
	}
	q := strings.ToLower(strings.TrimSpace(v.query))
	if len(tracks) == 0 || q == "" && v.sort == 0 {
		// What was sorted before goes with its groups: sorted by album
		// again, it was found here without them, and the switch and the
		// album index were gone (the user, 1.3.2-test.4).
		v.groups, v.all, v.whole, v.matched = nil, nil, nil, false
		return tracks
	}
	if v.matched && v.of == &tracks[0] && v.n == len(tracks) && v.asked == q && v.sorted == v.sort && v.only == v.album {
		return v.tracks
	}
	var out []netease.Track
	for _, tr := range tracks {
		if q == "" || strings.Contains(trackWords(&tr), q) {
			out = append(out, tr)
		}
	}
	a.sortShown(out)
	v.groups, v.all = nil, nil
	switch {
	case v.sort == sortAlbum && a.route.page != pageAlbum:
		v.all = albumGroups(out)
	}
	v.groups = v.all
	if v.album != "" {
		v.groups = nil
		// Kept to the album chosen in the index, if the songs matched have it.
		if k := slices.IndexFunc(v.all, func(g albumGroup) bool { return g.key == v.album }); k >= 0 {
			g := v.all[k]
			out = out[g.start : g.start+g.n]
			g.start = 0
			v.groups = []albumGroup{g}
		} else {
			out = nil
		}
	}
	v.of, v.n, v.asked, v.sorted, v.tracks, v.matched, v.only = &tracks[0], len(tracks), q, v.sort, out, true, v.album
	v.whole = tracks
	return out
}

// queueShown retains the whole ordered list when its inline search found a song.
func (a *app) queueShown(shown []netease.Track, at int) ([]netease.Track, int) {
	v := &a.plView
	if at < 0 || at >= len(shown) || v.route != a.route || v.asked == "" || !v.matched || len(v.tracks) == 0 || &shown[0] != &v.tracks[0] {
		return shown, at
	}
	all := slices.Clone(v.whole)
	if v.album != "" {
		all = slices.DeleteFunc(all, func(t netease.Track) bool { return albumKey(&t) != v.album })
	}
	a.sortShown(all)
	id := shown[at].ID
	occurrence := 0
	for i := range at {
		if shown[i].ID == id && shown[i].LocalPath == shown[at].LocalPath && shown[i].ProgramID == shown[at].ProgramID {
			occurrence++
		}
	}
	for i := range all {
		if all[i].ID == id && all[i].LocalPath == shown[at].LocalPath && all[i].ProgramID == shown[at].ProgramID {
			if occurrence == 0 {
				all[i] = shown[at]
				return all, i
			}
			occurrence--
		}
	}
	return shown, at
}

func (a *app) playPicked(tracks []netease.Track, i int) {
	if i < 0 || i >= len(tracks) {
		return
	}
	if a.heartPick(&tracks[i]) {
		a.heartFrom(tracks[i])
		return
	}
	if a.route.page == pageSearch || a.settings.ClickAdds {
		a.pl.PlayNow(tracks[i])
		return
	}
	queue, at := a.queueShown(tracks, i)
	a.playPlaylistQueue(a.playlistsForCurrentRoute(), queue, at)
}

// sortShown sorts tracks as the list is sorted.
func (a *app) sortShown(tracks []netease.Track) {
	switch a.plView.sort {
	case 1:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return strings.Compare(x.Name, y.Name) })
	case 2:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return strings.Compare(firstArtist(&x), firstArtist(&y)) })
	case 3:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return int(y.Length() - x.Length()) })
	case sortAlbum:
		joinKnownAlbums(tracks)
		slices.SortStableFunc(tracks, byAlbum)
	}
}

// toolRows lists tracks as trackRows does, with listTools under the header,
// and footer, if any, after them.
func (a *app) toolRows(c *ui.Context, tracks []netease.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	if a.plView.route == a.route {
		a.albumMoved(c.Now())
	}
	shown := a.listShown(tracks)
	var foot []func(c *ui.Context)
	if len(shown) == 0 && len(tracks) > 0 {
		foot = append(foot, func(c *ui.Context) { a.empty(c, "没有匹配的歌曲") })
	}
	foot = append(foot, footer...)
	groups := a.plView.groups
	g, open := a.albumOpen()
	if open {
		// The album's own head says which it is: no title over its songs.
		groups = nil
	}
	withTools := func(c *ui.Context) {
		if open {
			a.albumHead(c, g, shown)
		} else {
			header(c)
		}
		a.listTools(c, tracks, shown)
	}
	a.trackRowsGrouped(c, shown, groups, covers, withTools, foot...)
}

// Rhine: playlists keep the album column alongside the title's 3:2 split
// at compact widths too. Album pages already show the album in the header.
func (a *app) trackAlbumColumn(w float32) bool {
	switch a.route.page {
	case pagePlaylist:
		_, open := a.albumOpen()
		return !open
	case pageAlbum:
		return false
	default:
		return w > 820
	}
}

// headCover is the cover in a page's header, which a flight lands on and
// leaves from. From the top: the words beside it grow down, or a long name
// would push it from where its skeleton and the flight to it put it.
func (a *app) headCover(c *ui.Context, url string) {
	cover := ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, a.pal.cardShade).AlignSelf(ui.Start)
	a.headAt = cover.LayoutBounds()
	a.landCover(c, cover)
	cover.Children(func() { a.pageCover(c, url) })
}

// trackWords is what a song can be found by, in lower case.
func trackWords(tr *netease.Track) string {
	words := []string{tr.Name, tr.Album.Name}
	words = append(words, tr.Alias...)
	for _, ar := range tr.Artists {
		words = append(words, ar.Name)
	}
	return strings.ToLower(strings.Join(words, "\n"))
}

func firstArtist(tr *netease.Track) string {
	if len(tr.Artists) == 0 {
		return ""
	}
	return tr.Artists[0].Name
}

// longTime says how long a list plays.
func longTime(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", m)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// playList plays tracks from the first that can, shuffled or not.
func (a *app) playList(tracks []netease.Track, shuffled bool) {
	if a.pl.Shuffle() != shuffled {
		a.pl.ToggleShuffle()
	}
	a.pl.PlayQueue(tracks, firstPlayable(tracks))
}

type stackCover struct {
	key any
	url string
}

// coverStack piles the covers of the first songs beside what a playlist says,
// and fans them out under the pointer, as the daily card's. A narrow window
// has no room for it, nor a list of a single album.
func (a *app) coverStack(c *ui.Context, pl *netease.Playlist) {
	var items []stackCover
	for i := range pl.Tracks {
		url := a.trackCover(&pl.Tracks[i])
		if url == "" || slices.ContainsFunc(items, func(it stackCover) bool { return it.url == url }) {
			continue
		}
		items = append(items, stackCover{key: a.trackCoverIdentity(&pl.Tracks[i]), url: url})
		if len(items) == 3 {
			break
		}
	}
	a.coverStackItems(c, items)
}

// coverStackURLs piles the covers of a page's first songs, where there is
// room for three.
func (a *app) coverStackURLs(c *ui.Context, urls []string) {
	items := make([]stackCover, len(urls))
	for i, url := range urls {
		items[i] = stackCover{url: url}
	}
	a.coverStackItems(c, items)
}

func (a *app) coverStackItems(c *ui.Context, items []stackCover) {
	w, _ := c.Size()
	if w < 860 {
		return
	}
	if len(items) < 3 {
		return
	}
	stack := ui.Box(c.Key("stack")).Size(204, 164).Shrink(0).AlignSelf(ui.Center).Label("页面中的封面")
	fanned := stack.Hovered()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.18}}
	stack.Children(func() {
		for i := 2; i >= 0; i-- {
			k := float32(i)
			pose := ui.Pose{Rotate: -6 * k, X: -20 * k}
			if fanned {
				pose = ui.Pose{Rotate: -11 * k, X: -36 * k, Y: -4 * k}
			}
			cov := ui.Box(c.Key(i)).Absolute().Right(0).Top(16).Size(132, 132).Radius(14).
				Opacity(1-0.14*k).Shadow(0, 10, 22, -6, ui.RGBA(0, 0, 0, 0.4))
			cov.AnimatePose(pose, spring)
			cov.Children(func() { a.coverFillBox(c, items[i].key, items[i].url, 240, 96, 14, a.pal.hover) })
		}
	})
}

const (
	listSearchWidth = 210
	listToolsGap    = 10
	albumSortWidth  = 92
	albumBatchWidth = 114
	albumBatchInset = trackRowPadding + albumSortWidth + 2*listToolsGap + listSearchWidth + albumBatchWidth
)

// listTools are over a list of songs: how many there are and how long they
// play, a search among them, and how they are sorted.
func (a *app) listTools(c *ui.Context, tracks, shown []netease.Track) {
	if len(tracks) == 0 {
		return
	}
	p, v := a.pal, &a.plView
	reserve, _, _ := a.collectionDock(c)
	tools := ui.Row(c.Key("tools")).Gap(listToolsGap).AlignItems(ui.Center).Margin(0, trackRowPadding+reserve, 10, trackRowPadding)
	if a.route.page == pageAlbum || a.route.page == pagePlaylist {
		if r := tools.LayoutBounds(); r.H > 0 {
			a.collectionSocial.mag.toolsTop, a.collectionSocial.mag.toolsRoute = r.Y, a.route
		}
	}
	tools.Children(func() {
		var total time.Duration
		_, open := a.albumOpen()
		counted := tracks
		if open {
			counted = shown
		}
		for i := range counted {
			total += counted[i].Length()
		}
		line := fmt.Sprintf("共 %d 首 · %s", len(counted), longTime(total))
		if all, ok := a.artistSongsInAll(tracks); ok && !open {
			// How long they play is known once all are loaded.
			line = fmt.Sprintf("共 %d 首 · 已加载 %d 首", all, len(tracks))
		}
		if strings.TrimSpace(v.query) != "" {
			line = fmt.Sprintf("找到 %d 首", len(shown))
		}
		ui.Text(c, line).FontSize(12.5).TextColor(p.muted).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		// A playlist's and the downloads' own menus start theirs.
		if pg := a.route.page; pg != pagePlaylist && pg != pageDownloads {
			a.batchEntry(c)
		}
		field := ui.Row(c).Width(listSearchWidth).Height(32).PaddingX(12).Gap(7).Radius(999).AlignItems(ui.Center)
		if c.Focused(a.filterBox) {
			field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
		} else {
			field.Background(p.hover).Border(1, p.hairline)
		}
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
			ui.TextInputBase(c.Key("filter"), &v.query).Bind(&a.filterBox).Grow(1).MinWidth(0).
				Placeholder("在列表内搜索").FontSize(12.5).Label("在列表内搜索")
			if v.query != "" && iconButton(c.Key("clear"), iconX, 11, p.muted, "清除搜索").Size(20, 20).Clicked() {
				v.query = ""
			}
		})
		sort := ui.ButtonBase(c.Key("sort")).Height(32).PaddingX(12).Gap(6).Radius(999).AlignItems(ui.Center).FocusRing(false).Label("排序")
		if a.route.page == pageAlbum {
			sort.Width(albumSortWidth).Justify(ui.Center)
		}
		bg := p.hover
		if sort.Hovered() {
			bg = p.press
		}
		sort.Background(sort.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
		sort.Children(func() {
			label := ui.Text(c, plSorts[v.sort]).FontSize(12.5).SingleLine()
			if a.route.page == pageAlbum || a.route.page == pagePlaylist {
				label.FontWeight(600)
			}
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.muted)
		})
		if sort.Clicked() {
			acts := make([]menuAction, len(plSorts))
			for i, label := range plSorts {
				acts[i] = menuAction{label: label, checked: i == v.sort, do: func() {
					if v.sort != i {
						v.sort = i
						v.album = ""
						v.opened = albumGroup{}
						v.move = nil
						a.trackList.ScrollTo(0, ui.Start)
					}
				}}
			}
			a.menuBelow(sort, false, [][]menuAction{acts}, nil)
		}
		if len(v.all) > 1 {
			a.albumIndexButton(c, v)
			if v.sort == sortAlbum && a.albumGridPage() && !open {
				a.albumViewSwitch(c)
			}
		}
	})
}

// How the visible rows of a list come in, one after another, once it opens.
const (
	rowStep   = 24 * time.Millisecond
	rowTime   = 280 * time.Millisecond
	rowSpread = 360 * time.Millisecond
	// rowsWaitMost is how long the rows wait for the list's first layout
	// before showing without their entrance: a list that is built but not
	// laid out, as in a minimized window, would otherwise keep them hidden
	// and ask for frames on end.
	rowsWaitMost = 250 * time.Millisecond
)

// rowsWaitedOut drops the entrance once the rows have waited for the
// list's layout too long.
func (a *app) rowsWaitedOut(c *ui.Context) bool {
	if a.rowsPending && c.Now().Sub(a.rowsWaited) > rowsWaitMost {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return true
	}
	return false
}

// listOpened prepares the one-time entrance for the tracks visible when this
// page's list first lays out: a cover on its way gets a head start, and back
// to a list, it is there already.
func (a *app) listOpened(c *ui.Context, items []int, grid bool) {
	if a.rowsRoute != a.route {
		if len(items) == 0 {
			return
		}
		a.rowsRoute = a.route
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		if grid || a.pageDir < 0 || a.motion != motionFull {
			a.rowsAt = time.Time{}
			return
		}
		a.rowsAt = c.Now()
		if a.flight.url != "" {
			a.rowsAt = a.rowsAt.Add(180 * time.Millisecond)
		}
		// An empty list shown earlier on this route may already have laid out
		// trackList; reset it so Visible waits for these tracks to lay out.
		if first, last := a.trackList.Visible(); last >= first {
			a.trackList = ui.ListState{}
			a.trackList.Visible()
		}
		a.rowsPending, a.rowsWaited = true, c.Now()
		c.AnimationFrame()
		return
	}
	if !a.rowsPending || a.rowsWaitedOut(c) {
		return
	}
	if grid || len(items) == 0 || a.motion != motionFull {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return
	}
	first, last := a.trackList.Visible()
	if last < first {
		c.AnimationFrame()
		return
	}
	a.rowsPending = false
	a.rowsStart, a.rowsCount = visibleTrackRange(items, first, last)
}

// visibleTrackRange maps trackList's visible row range [first, last] to the
// contiguous song indices it covers, skipping the header, group titles, and
// footers.
func visibleTrackRange(items []int, first, last int) (start, count int) {
	if last < first || len(items) == 0 {
		return 0, 0
	}
	lo := max(0, first-1)
	hi := min(len(items)-1, last-1)
	end := -1
	for slot := lo; slot <= hi; slot++ {
		if idx := items[slot]; idx >= 0 {
			if end < 0 {
				start = idx
			}
			end = idx
		}
	}
	if end < 0 {
		return 0, 0
	}
	return start, end - start + 1
}

// rowIn returns how far song i has come in, from 0 to 1.
func (a *app) rowIn(c *ui.Context, i int) float32 {
	if a.motion != motionFull {
		return 1
	}
	if a.rowsPending && !a.rowsWaitedOut(c) {
		c.AnimationFrame()
		return 0
	}
	if a.rowsCount <= 0 || i < a.rowsStart || i >= a.rowsStart+a.rowsCount {
		return 1
	}
	intervals := time.Duration(a.rowsCount - 1)
	step := min(rowStep, rowSpread/max(1, intervals))
	elapsed := c.Now().Sub(a.rowsAt)
	if elapsed >= rowTime+intervals*step {
		a.rowsCount = 0
		return 1
	}
	t := float32(elapsed-time.Duration(i-a.rowsStart)*step) / float32(rowTime)
	if t >= 1 {
		return 1
	}
	c.AnimationFrame()
	t = 1 - clamp01(t)
	return 1 - t*t*t
}

// rowTint is the color of a song's cover for its row under the pointer, if
// the cover is here and has one.
func (a *app) rowTint(url string) (ui.Color, bool) {
	art := a.art.peek(netease.Sized(url, 96))
	if art == nil || art.failed {
		return ui.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.15 {
		return ui.Color{}, false
	}
	v := 0.55
	if a.pal.dark {
		v = 0.8
	}
	return hsvColor(h, min(s, 0.65), v), true
}
