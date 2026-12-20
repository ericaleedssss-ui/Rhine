package app

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

var magazineEmoji = [...]string{"😊", "😂", "🥲", "🥰", "😍", "😎", "😭", "🤔", "😴", "🙌", "👏", "👍", "❤️", "💔", "🎶", "🎧", "✨", "🌙", "🌧️", "☀️", "🌸", "🔥", "🎉"}

func (a *app) insertMagazineText(at string) {
	s := &a.collectionSocial
	m := &s.mag
	runes := []rune(s.draft)
	i := min(max(m.caretStart, 0), len(runes))
	j := min(max(m.caretEnd, i), len(runes))
	s.draft = string(runes[:i]) + at + string(runes[j:])
	m.caretStart = i + utf8.RuneCountInString(at)
	m.caretEnd = m.caretStart
	m.picker, m.focusDraft, m.selectDraft = 0, true, true
}

func (a *app) magazinePicker(c *ui.Context) {
	s, p := &a.collectionSocial, a.pal
	m := &s.mag
	paper := ui.Hex("#FAFAFC")
	if p.dark {
		paper = p.sidebar
	}
	box := ui.Column(c).AlignSelf(ui.End).Width(260).Shrink(0).Margin(0, 14, 7, 14).Padding(9, 12).Gap(6).Radius(14).Background(paper).Border(1, p.hairline)
	box.Children(func() {
		ui.Row(c.Key("header")).AlignItems(ui.Center).Children(func() {
			title := "提到用户"
			if m.picker == 2 {
				title = "表情"
			}
			ui.Text(c, title).FontSize(12).FontWeight(600).Grow(1)
			if iconButton(c.Key("close"), iconX, 12, p.muted, "关闭选择器").Clicked() {
				m.picker = 0
				m.focusDraft = true
				c.Invalidate()
			}
		})
		if m.picker == 2 {
			ui.Grid(c).Columns(6).GapX(3).GapY(3).Children(func() {
				for _, e := range magazineEmoji {
					b := ui.ButtonBase(c.Key(e)).Size(32, 29).Center().Radius(8).Label(e)
					if b.Hovered() {
						b.Background(p.hover)
					}
					b.Children(func() { ui.Text(c, e).FontSize(18) })
					if b.Clicked() {
						a.insertMagazineText(e)
						c.Invalidate()
					}
				}
			})
			return
		}
		old := m.mentionQuery
		ui.TextInput(c.Key("query"), &m.mentionQuery).Height(32).FontSize(12).Placeholder("搜索昵称 / 我的关注").Label("搜索昵称 / 我的关注")
		if old != m.mentionQuery {
			m.mentionAt = c.Now().Add(240 * time.Millisecond)
			m.mentionToken++
			m.mentionBusy, m.mentionErr, m.mentionRows = false, "", nil
		}
		if !m.mentionAt.IsZero() {
			if wait := m.mentionAt.Sub(c.Now()); wait > 0 {
				c.After(wait)
			} else {
				m.mentionAt = time.Time{}
				a.searchMagazineMentions()
			}
		}
		switch {
		case m.mentionBusy || !m.mentionAt.IsZero():
			ui.Text(c, "查找中…").FontSize(11).TextColor(p.muted)
		case m.mentionErr != "":
			if a.magazineAction(c.Key("retry"), m.mentionErr+"，重试", magazineOrange, false) {
				a.searchMagazineMentions()
			}
		case len(m.mentionRows) == 0:
			ui.Text(c, "没有找到用户").FontSize(11).TextColor(p.muted)
		default:
			ui.Scroll(c.Key("results")).Height(float32(min(4, len(m.mentionRows))) * 32).Children(func() {
				for _, u := range m.mentionRows {
					b := ui.ButtonBase(c.Key(u.ID)).Height(32).PaddingX(4).Gap(8).Radius(8).AlignItems(ui.Center).Label(u.Name)
					if b.Hovered() {
						b.Background(magazineOrange.Alpha(.07))
					}
					b.Children(func() {
						a.cover(c, u.ImageURL, 54, 24, 12)
						ui.Text(c, u.Name).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
					})
					if b.Clicked() {
						a.insertMagazineText("@" + u.Name + " ")
						c.Invalidate()
					}
				}
			})
		}
	})
}

func (a *app) searchMagazineMentions() {
	if a.profile == nil {
		return
	}
	s := &a.collectionSocial
	m := &s.mag
	query := strings.TrimSpace(m.mentionQuery)
	m.mentionToken++
	m.mentionAsked, m.mentionBusy, m.mentionErr = query, true, ""
	gen, rev, token := a.accountScope.Current(), s.revision, m.mentionToken
	go func() {
		var rows []music.User
		var err error
		if query != "" {
			var src music.Source
			src, err = sources.Of(accountRef(""))
			if err == nil {
				ctx, cancel := sourceContext()
				defer cancel()
				var result *music.SearchResult
				result, err = src.Search(ctx, query, music.SearchUsers, 24, 0)
				if err == nil && result != nil {
					rows = result.Users
				}
			}
		}
		a.post(func() {
			if gen != a.accountScope.Current() || rev != s.revision || token != m.mentionToken {
				return
			}
			m.mentionBusy = false
			if err != nil {
				m.mentionErr = "无法查找用户"
				return
			}
			m.mentionRows = rows
		})
	}()
}
