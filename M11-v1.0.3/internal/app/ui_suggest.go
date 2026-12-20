package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/musiclink"
)

// searchSuggest asks the source searches go to what a query may be after;
// tests replace it.
var searchSuggest = sourceSuggestions

// sourceSuggestions are the suggestions of the account's source, none
// where it suggests nothing.
func sourceSuggestions(q string) (music.Suggestions, error) {
	d := accountExtensions().Discover
	if d == nil {
		return music.Suggestions{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := d.Suggestions(ctx, q)
	if err != nil || res == nil {
		return music.Suggestions{}, err
	}
	return *res, nil
}

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	gen     uint64 // changes even when the same query is typed again
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	if _, found := musiclink.Find(q); found {
		s.query = q
		return
	}
	s.query, s.loading = q, true
	gen, fetch := s.gen, searchSuggest
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := fetch(q)
		a.post(func() { s.receive(gen, res, err) })
	})
}

func (s *suggestState) receive(gen uint64, res music.Suggestions, err error) {
	if gen != s.gen {
		return
	}
	s.timer, s.loading, s.failed = nil, false, err != nil
	s.items = suggestionList(res)
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{gen: s.gen + 1}
}

// suggestionList is the first ten suggestions, the kinds in the order
// chosen for them. They are of the account's source, where searches go.
func suggestionList(res music.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Tracks {
		byKind["tracks"] = append(byKind["tracks"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: music.SearchTracks}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, ref: accountRef(ar.ID)}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, music.Track{Artists: al.Artists}.ArtistNames(), "专辑",
			route{page: pageAlbum, ref: accountRef(al.ID)}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Owner, "歌单",
			route{page: pagePlaylist, ref: accountRef(pl.ID)}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "tracks", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(c *ui.Context, color ui.Color, on bool) ui.Element {
	b := ui.Row(c).Size(24, 28).Shrink(0).Margin(0, -5, 0, 0).Center().Radius(999).
		Role(ui.RoleButton).Label("提交搜索").TextColor(color).KeepFocus()
	bg, pose := ui.Transparent, ui.Pose{}
	if on && b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	if on && b.Pressed() {
		pose.Scale = 0.88
	}
	b.Background(b.AnimateColor("bg", bg, motionFade)).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconSearch).Size(14, 14) })
	return b
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField(c *ui.Context, coverTint ui.Color, hoverSurface bool) {
	w, _ := c.Size()
	u := headerScale(w)
	ink := a.inkOn(false)
	frost := a.sidebarFrost(u)
	tint := a.pal.bg
	if a.route.page == pageHome {
		tint = a.homeNavigationSurface()
	} else if coverTint.A != 0 {
		tint = tint.Mix(coverTint, .12)
	}
	frost.tint = tint
	field := ui.Row(c).Height(32 * u).PaddingX(12 * u).Gap(8 * u).AlignItems(ui.Center).TextColor(ink.text)
	focused := c.Focused(a.searchBox)
	if !hoverSurface || field.Hovered() || focused {
		field.Radius(16*u).Border(.75, ink.line).Material(frost)
	} else {
		// Leave room for the rim so the icon and input stay put on hover.
		field.Radius(16*u).Border(.75, ui.Transparent)
	}
	if focused {
		field.Border(1, a.pal.accent.Alpha(.7))
	}
	field.Children(func() {
		share := a.musicLinks.preview
		savedShare := share != nil && !a.musicLinks.capsule.shown
		tint := ink.muted
		if savedShare {
			tint = a.pal.accent
		}
		submit := searchButton(c.Key("submit"), tint, strings.TrimSpace(a.query) != "").Bind(&a.musicLinks.searchIcon)
		if savedShare {
			submit.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X + r.W - 6, Y: r.Y + 4, W: 5, H: 5}, a.pal.accent, 2.5)
			})
		}
		if savedShare && !focused {
			submit.Tooltip("已识别音乐链接").Label("已识别音乐链接，打开搜索")
		}
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索歌曲、歌手、播客").FontSize(13 * u).Label("搜索")
		_ = in.Clicked() // Apply this frame's input before deciding outside dismissal.
		if (a.searchHadFocus || in.Focused()) && field.PressedOutside() {
			c.Resolve(a.searchOutsideFocus).Focus()
			cb.SetOpen(false)
		}
		a.searchHadFocus = in.Focused()
		if a.query != "" {
			if iconButton(c.Key("clear-query"), iconX, 13, ink.muted, "清除").Size(24, 24).KeepFocus().Clicked() {
				a.query = ""
			}
		}
		q := strings.TrimSpace(a.query)
		s := &a.suggestions
		if in.Focused() && cb.Open() && q != "" {
			a.suggest(q)
		}
		// Empty, it lists the searches before, if any.
		if savedShare && q == "" && (in.Clicked() || submit.Clicked()) {
			in.Focus()
			cb.SetOpen(true)
		}
		if q == "" && !savedShare && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).
				Width(360).Padding(6).Margin(8, 0, 0, 0).Radius(20).
				Material(frost).Border(.75, ink.line).TextColor(ink.text)
			if a.motion != motionOff {
				// The backdrop only has to follow the popup's translation.
				enter := &ui.Motion{}
				if a.motion == motionFull && !a.settings.PowerSaver {
					enter.Y = -4
				}
				panel.Transition(ui.ElementTransition{Animation: &motionFade, Enter: enter, Exit: enter})
			}
			option := func(key, label string) ui.Element {
				row := cb.Item(key).MinHeight(36).Padding(6, 10).Gap(10).Radius(14).AlignItems(ui.Center).Label(label)
				if row.Highlighted() {
					row.Background(ink.hover)
				}
				return row
			}
			if q == "" {
				panel.Label("搜索历史")
				if savedShare {
					base, highlighted := white.Alpha(.62), white.Alpha(.8)
					if a.pal.dark {
						base, highlighted = white.Alpha(.12), white.Alpha(.2)
					}
					card := ui.Row(c.Key("saved-share")).Margin(2, 0, 6, 0).Padding(0, 4, 0, 0).
						Radius(16).Background(base).AlignItems(ui.Center)
					card.Children(func() {
						row := cb.Item("share-link").Grow(1).MinWidth(0).Padding(13, 4, 13, 12).
							Gap(14).AlignItems(ui.Center).Label("查看识别的歌曲：" + share.Song.Name)
						if row.Highlighted() {
							card.Background(highlighted)
						}
						row.Children(func() {
							a.cover(c.Key("share-cover"), share.Song.Cover, 128, 56, 12).
								Shrink(0).Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, .18))
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, share.Song.Name).FontSize(17).FontWeight(700).SingleLine()
								ui.Text(c, linkCredit(share.Song)).FontSize(13).TextColor(ink.muted).SingleLine()
							})
							ui.Text(c, "前往 →").FontSize(14).FontWeight(600).TextColor(a.pal.accent).Shrink(0)
						})
						if iconButton(c.Key("forget-share"), iconX, 10, ink.muted, "移除识别的链接").KeepFocus().Size(26, 26).Shrink(0).Clicked() {
							a.musicLinks.clear()
						}
					})
					if len(a.settings.SearchHistory) == 0 {
						return
					}
				}
				ui.Row(c).Padding(2, 4, 2, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "搜索历史").FontSize(12).TextColor(ink.muted).Grow(1)
					iconButton(c.Key("clear"), iconTrash, 14, ink.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
				})
				for _, h := range a.settings.SearchHistory {
					option("history:"+h, h).Children(func() {
						ui.Icon(c, iconSearch).Size(13, 13).TextColor(ink.muted)
						ui.Text(c, h).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
					})
				}
				return
			}
			panel.Label("搜索建议")
			// The query first, which Enter searches as typed.
			option("query", "搜索“"+q+"”").Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(ink.muted)
				ui.Text(c, "搜索“"+q+"”").FontSize(13).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			})
			if s.query == q {
				for _, sg := range s.items {
					option(sg.key, sg.kind+"："+sg.name).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, sg.name).FontSize(13).SingleLine()
							if sg.detail != "" {
								ui.Text(c, sg.detail).FontSize(11.5).TextColor(ink.muted).SingleLine()
							}
						})
						ui.Text(c, sg.kind).FontSize(11.5).TextColor(ink.faint)
					})
				}
			}
		})
		if key, ok := cb.Chosen(); ok {
			cb.SetOpen(false)
			a.choose(key, q)
		} else if q != "" && (in.Submitted() || submit.Clicked()) {
			cb.SetOpen(false)
			a.search(q)
		}
		if s.query != "" && (!in.Focused() || !cb.Open() || q == "") {
			a.dismissSuggestions()
		}
		a.songRecognitionButton(c)
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if key == "share-link" {
		if preview := a.musicLinks.preview; preview != nil {
			a.viewMusicLink(*preview)
		}
		return
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
