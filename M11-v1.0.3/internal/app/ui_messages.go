// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type messagePage struct {
	rows               []netease.Message
	loaded, busy, more bool
	offset             int
	cursor             int64
	error              string
}

type messageState struct {
	open      bool
	tab       int
	counts    [4]int
	countBusy bool
	pages     [3]messagePage
	scroll    ui.ListState
}

var messageTabs = []string{"评论", "@我", "通知"}
var inboxCounts = netease.InboxCounts
var inboxPage = netease.Inbox

func (a *app) openMessages() {
	m := &a.messages
	a.closePrivateMessages()
	a.collectionSocial.open = false
	m.open = true
	a.refreshMessages()
}

func (a *app) refreshMessages() {
	m := &a.messages
	if a.profile == nil {
		return
	}
	if !m.countBusy {
		m.countBusy = true
		gen := a.accountScope.Current()
		readCounts := inboxCounts
		go func() {
			counts, err := readCounts()
			a.post(func() {
				if gen != a.accountScope.Current() {
					return
				}
				m.countBusy = false
				if err == nil {
					m.counts = counts
				}
			})
		}()
	}
	a.loadMessages(true)
}

func (a *app) messageTab(tab int) {
	m := &a.messages
	if tab < 0 || tab >= len(m.pages) {
		return
	}
	m.tab = tab
	m.scroll = ui.ListState{}
	if !m.pages[tab].loaded {
		a.loadMessages(true)
	}
}

func (a *app) loadMessages(reset bool) {
	if a.profile == nil {
		return
	}
	m := &a.messages
	tab, uid, gen := m.tab+1, a.profile.UserID, a.accountScope.Current()
	page := &m.pages[m.tab]
	if page.busy || !reset && !page.more {
		return
	}
	page.busy, page.error = true, ""
	offset, before := page.offset, page.cursor
	if reset {
		offset, before = 0, 0
	}
	loadPage := inboxPage
	go func() {
		data, err := loadPage(tab, uid, offset, before)
		a.post(func() {
			if gen != a.accountScope.Current() {
				return
			}
			page.busy = false
			if err != nil {
				page.error = "无法读取消息，请刷新重试"
				return
			}
			if reset {
				page.rows = nil
			}
			for _, msg := range data.Rows {
				i := slices.IndexFunc(page.rows, func(row netease.Message) bool {
					if msg.ID > 0 {
						return row.ID == msg.ID
					}
					return row.Peer == msg.Peer && row.Time == msg.Time && row.Text == msg.Text && row.ResourceID == msg.ResourceID
				})
				if i >= 0 {
					page.rows[i] = msg
				} else {
					page.rows = append(page.rows, msg)
				}
			}
			page.loaded = true
			page.more = data.More && (tab == 2 || data.Cursor > 0 && data.Cursor != before)
			page.cursor, page.offset = data.Cursor, offset+len(data.Rows)
		})
	}()
}

// Other inbox notifications open in a right-side drawer.
func (a *app) messageDrawer(c *ui.Context) {
	m := &a.messages
	if !m.open {
		return
	}
	a.sideDrawer(c, "messages", "站内通知", &m.open, func() {
		p := a.pal
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "站内通知").FontSize(20).FontWeight(700).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			if a.profile != nil && textLink(c.Key("open-dm"), "私信", p.muted).Clicked() {
				a.openPrivateMessages(nil)
				return
			}
			if a.profile != nil && iconButton(c.Key("refresh"), iconRepeat, 16, p.muted, "刷新消息").Clicked() {
				a.refreshMessages()
			}
			if iconButton(c.Key("close"), iconX, 16, p.muted, "关闭消息").Clicked() {
				m.open = false
			}
		})
		if a.profile == nil {
			a.empty(c, "登录网易云后查看站内通知")
			if ui.Button(c.Key("login"), "登录网易云").Clicked() {
				m.open = false
				a.openLogin()
			}
			return
		}
		page := &m.pages[m.tab]
		tabs := slices.Clone(messageTabs)
		for i, n := range m.counts[1:] {
			if n > 0 {
				tabs[i] += fmt.Sprintf(" %d", n)
			}
		}
		a.segmentedControl(c.Key("tabs"), &m.tab, tabs, true, a.messageTab)
		switch {
		case page.error != "":
			ui.Text(c, page.error).FontSize(13).TextColor(p.muted)
		case page.busy && len(page.rows) == 0:
			ui.Text(c, "正在读取消息…").FontSize(13).TextColor(p.muted)
		case len(page.rows) == 0:
			ui.Text(c, "暂无消息").FontSize(13).TextColor(p.muted)
		}
		count := len(page.rows)
		if page.more {
			count++
		}
		ui.List(c.Key(m.tab), &m.scroll, count, func(i int) {
			if i == len(page.rows) {
				if ui.Button(c.Key("more"), "加载更多").Disabled(page.busy).Clicked() {
					a.loadMessages(false)
				}
				return
			}
			a.messageRow(c.Key(i), page.rows[i])
		}).Grow(1).MinHeight(0)
	})
}

func (a *app) messageRow(c *ui.Context, msg netease.Message) {
	m, p := &a.messages, a.pal
	name := msg.Author.Nickname
	if name == "" {
		name = "平台通知"
	}
	openable := msg.ResourceID > 0
	row := ui.ButtonBase(c).Padding(10).Gap(10).Radius(14).AlignItems(ui.Start).Justify(ui.Start).Label(name).Disabled(!openable)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		a.cover(c, msg.Author.AvatarURL, 120, 32, 16)
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			if msg.Unread > 0 {
				name += fmt.Sprintf(" · %d 条未读", msg.Unread)
			}
			ui.Text(c, name).FontSize(13).FontWeight(650)
			if msg.Text != "" {
				ui.Text(c, msg.Text).FontSize(13).MaxLines(8)
			}
			if openable {
				ui.Text(c, msg.ResourceName).FontSize(13).TextColor(p.accent).SingleLine()
			}
			if msg.Time > 0 {
				ui.Text(c, commentTime(time.UnixMilli(msg.Time), c.Now())).FontSize(11).TextColor(p.muted)
			}
		})
	})
	if row.Clicked() {
		m.open = false
		switch msg.Kind {
		case "playlist":
			a.open(route{page: pagePlaylist, id: msg.ResourceID})
		case "album":
			a.open(route{page: pageAlbum, id: msg.ResourceID})
		case "song":
			a.openCollectionSocial(fmt.Sprintf("R_SO_4_%d", msg.ResourceID), msg.ResourceName, 0)
		}
	}
}

func (a *app) sideDrawer(c *ui.Context, key, label string, open *bool, content func()) {
	ui.Overlay(c, func() {
		w, _ := c.Size()
		panel := ui.Column(c.Key(key)).Absolute().Top(54).Right(14).Bottom(14).Width(min(440, w-28)).
			Padding(16).Gap(12).Label(label).TextColor(a.inkOn(false).text)
		a.pane(panel, 20, false)
		panel.Children(content)
		if panel.PressedOutside() || panel.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
		}
	})
}

func (a *app) messageNav(c *ui.Context) {
	p, d := a.pal, a.side()
	b := ui.ButtonBase(c.Key("message-nav")).Height(d.row).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).
		Justify(ui.Start).FocusRing(false).Label("站内通知")
	if b.Hovered() || a.messages.open {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconComment).Size(d.icon, d.icon).TextColor(p.text)
		ui.Text(c, "站内通知").FontSize(d.navText).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.collectionSocial.open = false
		a.openMessages()
	}
}
