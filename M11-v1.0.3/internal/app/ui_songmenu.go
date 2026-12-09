package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/netease"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error {
	if err := mygo.Clipboard.Write(transfer.TextData(text)); err != nil {
		return err
	}
	linkClipboardWrite.sequence = clipboardSequence()
	linkClipboardWrite.hash = sha256.Sum256([]byte(text))
	return nil
}

// songLinkAction is shared by the full song menu and the island toolbar.
func songLinkAction(tr *netease.Track, done func(error)) menuAction {
	return menuAction{label: "复制链接", icon: iconLink, do: func() {
		err := copyText(tr.URL())
		if done != nil {
			done(err)
		}
	}}
}

// songActions lists what can be done with tr, in groups: copying its title,
// its title with its artists, or the link to its page, opening its artists'
// or album's, and, signed in, adding it to a playlist or taking it out of
// pid, the playlist it is listed in, if set.
func (a *app) songActions(tr *netease.Track, pid int64) [][]menuAction {
	return a.trackMenuActions(tr, pid, false)
}

func (a *app) trackMenuActions(tr *netease.Track, pid int64, detail bool) [][]menuAction {
	// A file put in the folder by hand is no NetEase song: only its file
	// can be acted on. A downloaded song is still one, with its file too.
	if tr.LocalPath != "" && tr.ID <= 0 {
		return a.downloadedSongActions(tr)
	}
	// The list can move under the menu; the song it names cannot.
	song := *tr
	next := menuAction{label: "下一首播放", icon: iconNext, do: func() { a.playNext([]netease.Track{song}) }}
	if tr.ProgramID != 0 {
		return append([][]menuAction{{next}}, a.programActions(tr)...)
	}
	a.loadDownloads(false)
	save := menuAction{label: "下载到本机", icon: iconDownload, do: func() { a.startDownload(song) }}
	if tr.LocalPath != "" && (!detail || local.PathWithin(a.downloadFolder(), tr.LocalPath)) || tr.LocalPath == "" && a.downloaded(tr.ID) {
		save = menuAction{label: "从本地删除", icon: iconTrash, do: func() { a.confirmDeleteDownload(song) }}
	}
	if detail && tr.LocalPath != "" && !local.PathWithin(a.downloadFolder(), tr.LocalPath) {
		save.do = func() {
			online := song
			online.LocalPath = ""
			a.startDownload(online)
		}
	}
	playback := []menuAction{a.primaryTrackAction(song, next)}
	if playback[0].label != next.label {
		playback = append(playback, next)
	}
	if cur := a.pl.Current(); cur != nil && cur.ID == song.ID {
		if again, ok := a.playAgainAction(song); ok {
			playback = append(playback, again)
		}
		if marks, _ := a.choruses(time.Now()); len(marks) > 0 && marks[0].Start < a.pl.Duration() {
			start := marks[0].Start
			playback = append(playback, menuAction{label: "跳到副歌", icon: iconNext, do: func() {
				if current := a.pl.Current(); current != nil && current.ID == song.ID {
					a.pl.Seek(start)
				}
			}})
		}
	}
	groups := [][]menuAction{
		a.withComments(playback, song),
		{
			{label: "复制歌名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制歌名和歌手", icon: iconCopy, do: func() { copyText(tr.Name + " - " + tr.ArtistNames()) }},
			songLinkAction(tr, nil),
		},
	}
	if tr.LocalPath != "" {
		groups = append(groups, a.coverActions(songCoverKey(song.LocalPath), song.LocalPath))
		groups = append(groups, []menuAction{
			{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(song.LocalPath) }},
			{label: "复制文件路径", icon: iconCopy, do: func() { copyText(song.LocalPath) }},
		})
	}
	files := []menuAction{save}
	if commentable(&song) {
		files = append(files, menuAction{label: "下载歌词", icon: iconLyrics, do: func() { a.openLyricDownload(song) }})
	}
	files = append(files, a.ownLyricsActions(song)...)
	if song.Album.PicURL != "" {
		files = append(files, a.coverAction(tr))
	}
	groups = append(groups, files)
	// Its artists' and album's pages, those NetEase has.
	var pages []menuAction
	for _, ar := range tr.Artists {
		if ar.ID != 0 {
			pages = append(pages, menuAction{label: "查看歌手：" + ar.Name, title: ar.Name, note: "歌手", icon: iconUser,
				do: func() { a.openArtist(ar.ID) }})
		}
	}
	if tr.Album.ID != 0 {
		pages = append(pages, menuAction{label: "查看专辑：" + tr.Album.Name, title: tr.Album.Name, note: "专辑", icon: iconAlbum,
			do: func() { a.openPage(route{page: pageAlbum, id: tr.Album.ID}) }})
	}
	if len(pages) > 0 {
		groups = append(groups, pages)
	}
	if lists := a.playlistActions(tr, pid); len(lists) > 0 {
		groups = append(groups, lists)
	}
	if label, do := a.dislikeKind(tr); do != nil {
		groups = append(groups, []menuAction{{label: label, icon: iconTrash, do: do}})
	}
	if a.route.page == pageCloud && a.cloudHasTrack(song) {
		groups = append(groups, []menuAction{{label: "从云盘删除", icon: iconTrash, do: func() {
			a.confirmCloudDelete([]netease.Track{song})
		}}})
	}
	return groups
}

// playNext puts tracks right after the song playing, and says so.
func (a *app) primaryTrackAction(song netease.Track, fallback menuAction) menuAction {
	if !shareable(&song) {
		return fallback
	}
	return a.togetherAction(song)
}

func (a *app) togetherAction(song netease.Track) menuAction {
	label, note := "一起听…", ""
	if a.inTogether() {
		label = "一起听"
		if a.together.room.Connected {
			note = a.togetherPartnerName()
		}
	}
	return menuAction{label: label, note: note, icon: iconTogether, do: func() { a.openTogether(&song) }}
}

func (a *app) playNext(tracks []netease.Track) {
	n := a.pl.PlayNext(tracks)
	switch {
	case n == 0:
		a.toast = "已经是下一首了"
	case n == 1:
		a.toast = "下一首播放：" + tracks[0].Name
	default:
		a.toast = fmt.Sprintf("已安排 %d 首在下一首播放", n)
	}
	a.redraw()
}

// programActions lists what can be done with an episode: copying its title
// or the link to its page, or opening its podcast's.
func (a *app) programActions(tr *netease.Track) [][]menuAction {
	return [][]menuAction{
		{
			{label: "复制节目名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			songLinkAction(tr, nil),
		},
		{{label: "查看播客", icon: iconPodcast, do: func() { a.openPage(route{page: pagePodcast, id: tr.PodcastID}) }}},
	}
}

// songHead heads the menu of tr with what it is about.
func (a *app) songHead(tr *netease.Track) func(c *ui.Context, ink paneInk) {
	return func(c *ui.Context, ink paneInk) {
		ui.Row(c).Height(58).Padding(0, 8, 0, 8).Gap(11).AlignItems(ui.Center).Children(func() {
			a.cover(c, a.trackCover(tr), 96, 40, 8).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
				ui.Text(c, tr.ArtistNames()).FontSize(12).TextColor(ink.muted).SingleLine()
			})
		})
	}
}

// songMenu is three dots that open the menu of tr, over Now Playing.
func (a *app) songMenu(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	return a.songMenuLabeled(c, tr, size, color, "更多")
}

// songMenuLabeled is songMenu with the name its button is known by: the
// player bar calls it details.
func (a *app) songMenuLabeled(c *ui.Context, tr *netease.Track, size float32, color ui.Color, label string) ui.Element {
	var accent []ui.Color
	if !a.nowPlaying {
		accent = []ui.Color{a.pal.accent}
	}
	b := iconButton(c, crisp(iconMore), size, color, label, accent...)
	if b.Clicked() {
		// The details of what plays, which the sound effects shape too.
		fx := menuAction{label: "音效", icon: iconWave, note: a.effectsNote(), do: a.openEffects}
		a.menuBelow(b, a.nowPlaying || a.pal.dark, append([][]menuAction{{fx, a.qualityAction(tr)}}, a.songActions(tr, 0)...), a.songHead(tr))
		if a.menu.open {
			a.menu.songMenu = true
		}
	}
	return b
}

// songContext opens the menu of tr, listed in pid if set, on a right click
// on el, what shows it.
func (a *app) songContext(el ui.Element, tr *netease.Track, pid int64) {
	a.contextMenu(el, a.nowPlaying, func() [][]menuAction { return a.songActions(tr, pid) }, a.songHead(tr))
	if a.menu.open && a.menu.sourceID == el.ID() {
		a.menu.songMenu = true
	}
}

func (a *app) npSongMenu(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, "更多").Cursor(ui.CursorPointer)
	if b.Clicked() {
		fx := menuAction{label: "音效", icon: iconWave, note: a.effectsNote(), do: a.openEffects}
		groups := append([][]menuAction{{fx, a.qualityAction(tr)}}, a.trackMenuActions(tr, 0, true)...)
		a.menuBelow(b, a.pal.dark, groups, a.songHead(tr))
		if a.menu.open {
			a.menu.nowPlaying = true
		}
	}
	return b
}

// qualityAction exposes online stream levels from either player menu.
func (a *app) qualityAction(tr *netease.Track) menuAction {
	if tr != nil && (tr.LocalPath != "" || tr.ProgramID != 0) {
		return menuAction{label: "音质", icon: iconHeadset, locked: "当前音源使用原有音质"}
	}
	levels := make([]menuAction, 0, len(qualityLevels))
	note := ""
	for _, q := range qualityLevels {
		on := q.level == a.settings.Quality
		if on {
			note = qualityShort(q.label)
		}
		levels = append(levels, menuAction{label: q.label, checked: on, tag: levelNeeds(q.level),
			locked: a.trackLevelLocked(tr, q.level), do: func() { a.setQuality(q.level) }})
	}
	return menuAction{label: "音质", icon: iconHeadset, note: note, sub: [][]menuAction{levels}}
}

func (a *app) trackLevelLocked(tr *netease.Track, level string) string {
	if tr != nil && a.cloudHasTrack(*tr) {
		return ""
	}
	return a.levelLocked(level)
}

func qualityShort(label string) string {
	short, _, _ := strings.Cut(label, "（")
	return short
}

func (a *app) setQuality(level string) {
	if level == a.settings.Quality {
		return
	}
	if why := a.trackLevelLocked(a.pl.Current(), level); why != "" {
		a.say("quality", why)
		return
	}
	for _, q := range qualityLevels {
		if q.level == level {
			a.settings.Quality = level
			a.changed()
			a.pl.Requality()
			a.say("quality", "已选择"+qualityShort(q.label)+"音质")
			return
		}
	}
}

// playAgainAction schedules one more play of the current song.
func (a *app) playAgainAction(song netease.Track) (menuAction, bool) {
	current := func() bool {
		tr := a.pl.Current()
		return tr != nil && tr.ID == song.ID && tr.LocalPath == song.LocalPath &&
			tr.ProgramID == song.ProgramID && !a.inTogether()
	}
	if !current() {
		return menuAction{}, false
	}
	label := "再听一遍"
	if a.pl.Again() {
		label = "取消再听一遍"
	}
	return menuAction{label: label, icon: iconRepeat, do: func() {
		if current() {
			a.pl.SetAgain(!a.pl.Again())
		}
	}}, true
}
