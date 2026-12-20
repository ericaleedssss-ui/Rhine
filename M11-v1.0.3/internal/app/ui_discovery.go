package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

var playlistFilters = [...]struct {
	label, category string
	quality         bool
}{
	{"推荐", "", false},
	{"精品", "", true},
	{"华语", "华语", false},
	{"R&B", "R&B/Soul", false},
	{"轻音乐", "轻音乐", false},
	{"电子", "电子", false},
	{"学习", "学习", false},
	{"运动", "运动", false},
}

// These ask the account's source for playlists of a category and its
// best; tests replace them.
var (
	categoryPlaylists = func(category string, limit int) ([]music.Playlist, error) {
		return discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.Category(ctx, category, limit)
		})
	}
	qualityPlaylists = func(limit int) ([]music.Playlist, error) {
		return discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.HighQuality(ctx, limit)
		})
	}
)

type playlistBrowseData struct {
	lists   []music.Playlist
	loading bool
	err     string
}

// playlistFilterMenu keeps all eight destinations on their own line.
func (a *app) playlistFilterMenu(c *ui.Context, chosen int, pill *ui.Rect, choose func(int)) {
	p := a.pal
	ui.ScrollHorizontal(c.Key("playlist-filters")).Height(38).Shrink(0).Margin(0, 0, 18, 0).Children(func() {
		row := ui.Row(c).Height(34).Gap(8).AlignItems(ui.Center)
		x, width, height := pill.X, pill.W, pill.H
		if a.motion == motionFull {
			move := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
			x = row.AnimateTo("pill-x", x, move)
			width = row.AnimateTo("pill-width", width, move)
		}
		tint, line := ui.RGBA(255, 255, 255, 0.82), ui.RGBA(0, 0, 0, 0.08)
		if p.dark {
			tint, line = ui.RGBA(255, 255, 255, 0.16), ui.RGBA(255, 255, 255, 0.18)
		}
		// Paint the glass under the labels, so it cannot refract the selected word.
		row.Draw(func(painter *ui.Painter, r ui.Rect) {
			if width <= 0 || height <= 0 {
				return
			}
			pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-height)/2, W: width, H: height}
			painter.Shadow(pill, height/2, 0, 2, 6, -2, p.cardShade)
			if a.settings.GlassPanels {
				glass.Paint(painter, pill, height/2, glass.Glass{Style: glass.Clear, Tint: tint})
			} else {
				painter.Fill(pill, tint, height/2)
			}
			painter.Stroke(pill, line, height/2, 0.5)
		})
		row.Children(func() {
			for i, filter := range playlistFilters {
				selected := chosen == i
				button := ui.ButtonBase(c.Key(i)).Height(34).PaddingX(15).Radius(999).
					Center().Label("歌单分类：" + filter.label).Selected(selected)
				bg, fg := ui.Transparent, p.muted
				if selected {
					fg = p.text
				} else if button.Hovered() {
					bg, fg = p.hover, p.text
				}
				button.Background(button.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
				button.Children(func() {
					ui.Text(c, filter.label).FontSize(13.5).FontWeight(600).TextColor(fg).SingleLine()
				})
				if selected {
					b, r := button.LayoutBounds(), row.LayoutBounds()
					if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != *pill && b.W > 0 {
						*pill = at
						c.AnimationFrame()
					}
				}
				if button.Clicked() {
					choose(i)
				}
			}
		})
	})
}

func (a *app) choosePlaylistFilter(filter int) {
	a.playlistFilter = filter
	a.loadPlaylistFilter(filter)
}

// loadPlaylistFilter caches each result separately, including an empty result or error.
func (a *app) loadPlaylistFilter(filter int) {
	if filter == 0 || a.filteredPlaylists[filter] != nil {
		return
	}
	data := &playlistBrowseData{loading: true}
	a.filteredPlaylists[filter] = data
	pick := playlistFilters[filter]
	gen := a.accountScope.Current()
	go func() {
		var lists []music.Playlist
		var err error
		if pick.quality {
			lists, err = qualityPlaylists(30)
		} else {
			lists, err = categoryPlaylists(pick.category, 30)
		}
		a.post(func() { a.playlistFilterAnswered(gen, filter, data, lists, err) })
	}()
}

func (a *app) playlistFilterAnswered(gen accountscope.Token, filter int, data *playlistBrowseData, lists []music.Playlist, err error) {
	if gen != a.accountScope.Current() || a.filteredPlaylists[filter] != data {
		return
	}
	data.loading, data.lists = false, lists
	if err != nil {
		data.err = "歌单加载失败，请重试"
	}
}

// recommendedPlaylists changes only the grid below the category menu.
func (a *app) recommendedPlaylists(c *ui.Context) {
	a.recommendedPlaylistsGrid(c, a.columns(c, 168), 1)
}

func (a *app) recommendedPlaylistsGrid(c *ui.Context, cols int, scale float32) {
	a.section(c, "推荐歌单")
	a.playlistFilterMenu(c, a.playlistFilter, &a.playlistPill, a.choosePlaylistFilter)
	filter := a.playlistFilter
	lists := a.featured
	if filter == 0 && len(lists) == 0 && a.homeLoading {
		a.playlistCardsSkeleton(c.Key("category-loading"), a.pageShimmer(c), cols*2, 168, false)
		return
	}
	if filter != 0 {
		a.loadPlaylistFilter(filter)
		data := a.filteredPlaylists[filter]
		if data.loading {
			a.playlistCardsSkeleton(c.Key("category-loading"), a.pageShimmer(c), cols*2, 168, false)
			return
		}
		if data.err != "" || len(data.lists) == 0 {
			text := data.err
			if text == "" {
				text = "这个分类暂时没有歌单"
			}
			a.playlistBrowseStatus(c, text, func() {
				a.filteredPlaylists[filter] = nil
				a.loadPlaylistFilter(filter)
			})
			return
		}
		lists = data.lists
	}
	a.playlistBrowseGrid(c.Key(filter), lists, cols, scale)
}

func (a *app) playlistBrowseGrid(c *ui.Context, lists []music.Playlist, cols int, scale float32) {
	ui.Grid(c).Columns(cols).GapX(20 * scale).GapY(28 * scale).Children(func() {
		for i := range lists {
			a.playlistCard(c.Key(lists[i].ID), &lists[i])
		}
	})
}

func (a *app) playlistBrowseStatus(c *ui.Context, text string, retry func()) {
	ui.Row(c.Key("category-status")).Gap(14).Padding(18, 0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(13).TextColor(a.pal.muted)
		if retry != nil && ui.Button(c.Key("retry"), "重新加载").Clicked() {
			retry()
		}
	})
}

// The square keeps its place and results separately from the home section.
type playlistSquareState struct {
	filter int
	pill   ui.Rect
	pages  [len(playlistFilters)]*playlistSquarePage
}

type playlistSquarePage struct {
	playlistBrowseData
	offset   int
	lastTime int64
	more     bool
}

const playlistPageSize = 30

func playlistPageRequest(filter int) func() ([]music.Playlist, error) {
	pick := playlistFilters[filter]
	if pick.quality {
		fetch := qualityPlaylists
		return func() ([]music.Playlist, error) { return fetch(playlistPageSize) }
	}
	category := pick.category
	if category == "" {
		category = "全部"
	}
	fetch := categoryPlaylists
	return func() ([]music.Playlist, error) { return fetch(category, playlistPageSize) }
}

func (a *app) loadPlaylistSquare(filter int) {
	data := a.playlistSquare.pages[filter]
	if data == nil {
		data = &playlistSquarePage{more: true}
		a.playlistSquare.pages[filter] = data
	}
	if data.loading || !data.more {
		return
	}
	data.loading, data.err = true, ""
	gen := a.accountScope.Current()
	fetch := playlistPageRequest(filter)
	go func() {
		lists, err := fetch()
		a.post(func() { a.playlistSquareAnswered(gen, filter, data, lists, err) })
	}()
}

func (a *app) playlistSquareAnswered(gen accountscope.Token, filter int, data *playlistSquarePage, lists []music.Playlist, err error) {
	if gen != a.accountScope.Current() || a.playlistSquare.pages[filter] != data {
		return
	}
	data.loading = false
	if err != nil {
		data.err = "歌单加载失败，请重试"
		return
	}
	data.offset += len(lists)
	seen := make(map[string]bool, len(data.lists))
	for _, list := range data.lists {
		seen[list.ID] = true
	}
	for _, list := range lists {
		if !seen[list.ID] {
			seen[list.ID] = true
			data.lists = append(data.lists, list)
		}
	}
	data.more = false
}

func (a *app) playlistsPage(c *ui.Context) {
	square := &a.playlistSquare
	filter := square.filter
	if square.pages[filter] == nil {
		a.loadPlaylistSquare(filter)
	}
	data := square.pages[filter]
	a.scrollPage(c, func() {
		a.heading(c, "歌单", "")
		a.playlistFilterMenu(c, filter, &square.pill, func(i int) {
			if square.filter != i {
				square.filter, a.pageScroll.Y = i, 0
			}
		})
		cols := a.columns(c, 168)
		if len(data.lists) > 0 {
			a.playlistBrowseGrid(c.Key(filter), data.lists, cols, 1)
		}
		switch {
		case data.loading && len(data.lists) == 0:
			a.playlistCardsSkeleton(c.Key("category-loading"), a.pageShimmer(c), cols*2, 168, false)
		case data.loading:
			a.playlistBrowseStatus(c, "正在加载更多…", nil)
		case data.err != "":
			a.playlistBrowseStatus(c, data.err, func() { a.loadPlaylistSquare(filter) })
		case len(data.lists) == 0:
			a.playlistBrowseStatus(c, "这个分类暂时没有歌单", nil)
		case data.more:
			// A new marker is measured after each page; the previous page's
			// scroll extent must not trigger the next request prematurely.
			end := ui.Box(c.Key("playlist-end").Key(filter).Key(data.offset)).Height(1).Bounds()
			_, h := c.Size()
			_, bottom := a.insets(c)
			if end.W == 0 {
				c.AnimationFrame()
			} else if end.Y <= h-bottom {
				a.loadPlaylistSquare(filter)
			}
		}
	})
}
