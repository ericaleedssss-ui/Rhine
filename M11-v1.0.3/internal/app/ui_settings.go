package app

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/diag"
	"netease-music-mygo/internal/music"
)

type settingsCategory int

const (
	settingsAccount settingsCategory = iota
	settingsPlayback
	settingsNowPlaying
	settingsLyrics
	settingsAppearance
	settingsHome
	settingsStorage
	settingsSystem
	settingsPlugins
	settingsAbout
	settingsCategoryCount
)

// settingsCategories are the settings' destinations, in the order the
// sidebar lists them, the account first, as a card of its own: gap sets
// one apart from those above it, and blurb says under its name what it
// holds.
var settingsCategories = [...]struct {
	label string
	gap   bool
	icon  *ui.SVG
	blurb string
}{
	{"账号", false, iconUser, "音源账号和听歌记录。"},
	{"播放", false, iconHeadset, "音质、声音和定时关闭。"},
	{"播放页", false, iconSparkles, "背景、光效和歌词排版，改动会立刻出现在下面的预览里。"},
	{"歌词", false, iconLyrics, "歌词显示什么，以及桌面歌词。"},
	{"外观", true, iconSun, "主题、颜色和窗口材质。"},
	{"首页与侧栏", false, iconHome, "首页、顶部导航和侧边栏。"},
	{"下载与缓存", true, iconDownload, "下载、本地音乐和歌曲缓存。"},
	{"快捷键与窗口", false, iconKeyboard, "快捷键、开机启动和窗口行为。"},
	{"插件", false, iconPuzzle, "音源与功能插件。"},
	{"关于", true, iconInfo, "Rhine 版本与反馈。"},
}

var (
	iconThemeMonitor = strokeIcon(`<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8m-4-4v4"/>`)
	iconThemeMoon    = strokeIcon(`<path d="M20.9 13.3A9 9 0 0 1 10.7 3.1 9 9 0 1 0 20.9 13.3Z"/>`)
	iconSparkles     = strokeIcon(`<path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>`)
	iconKeyboard     = strokeIcon(`<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`)
	iconExternal     = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
	iconWarn         = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
)

// warnColor is the color of a word of caution under a setting.
var warnColor = ui.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = ui.Hex("#e5484d")

// openSettings shows the settings over the main window, where its glass has
// the app to show through: a window of its own would have nothing under it.
func (a *app) openSettings() {
	a.closePrivateMessages()
	a.measureCache()
	a.measureOtherCache(false)
	a.downloadPathDraft = a.downloadFolder()
	a.settingsQuery = ""
	a.mk.sourceAt = time.Time{}
	a.headerEdit, a.sideEdit = false, false
	a.headerDrag, a.sideSort = headerDrag{}, sideSort{}
	a.settingsOpen = true
	a.settingsFromNp = false
	a.showMain()
	a.redraw()
}

// openSettingsAt shows the settings at a category.
func (a *app) openSettingsAt(category settingsCategory) {
	a.settingsTab = category
	a.openSettings()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
	if err := a.settings.save(); err != nil {
		a.toast = "设置保存失败：" + err.Error()
	}
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
	}
	if a.notch != nil {
		a.notch.setEnabled(a.notch.enabled())
	}
	a.redraw()
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel(c *ui.Context) {
	if a.settingsOpen && a.settingsTab == settingsAccount && !installedSource(accountSource) {
		a.settingsTab = settingsPlayback
	}
	if !a.settingsOpen || (a.settingsTab != settingsNowPlaying && strings.TrimSpace(a.settingsQuery) == "") {
		a.settingsSceneThumbs = nil
	}
	if !a.settingsOpen || a.settingsTab != settingsNowPlaying || strings.TrimSpace(a.settingsQuery) != "" {
		a.settingsPreview = npPreview{}
	}
	if !a.settingsOpen && a.settingsDirty != nil {
		a.settingsDirty = nil
		if err := a.settings.save(); err != nil {
			a.toast = "设置保存失败：" + err.Error()
		}
	}
	w, h := c.Size()
	ink := a.inkOn(false)
	a.settingsDrawn = a.dialogProgress(c, "settings", 0.3, &a.settingsOpen, func(panel ui.Element, _ float32, _ bool) {
		panel.Width(min(940, w-48)).Height(max(h-72, 320)).TextColor(ink.text).Label("设置")
		a.settingsPane(panel, 26, false)
		panel.Children(func() {
			ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				a.settingsSidebar(c)
				a.settingsBody(c)
			})
			ui.Box(c).Absolute().Top(16).Right(16).Children(func() {
				if iconButton(c.Key("close"), iconX, 14, ink.muted, "关闭").Background(ink.hover).Clicked() {
					a.settingsOpen = false
				}
			})
		})
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar(c *ui.Context) {
	ink := a.inkOn(false)
	searching := strings.TrimSpace(a.settingsQuery) != ""
	line := ink.line
	ui.Column(c.Key("settings-nav")).Width(224).Shrink(0).Padding(22, 12, 16, 14).Gap(2).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row(c.Key("settings-search")).Height(34).PaddingX(10).Gap(8).Radius(8).AlignItems(ui.Center).
			Background(ink.hover).Margin(0, 0, 12, 0)
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(15, 15).Shrink(0).TextColor(ink.muted)
			in := ui.TextInputBase(c.Key("settings-query"), &a.settingsQuery).Bind(&a.settingsSearchBox).Grow(1).MinWidth(0).
				FontSize(13).Label("搜索设置").Placeholder("搜索")
			if in.Changed() {
				a.settingsSearchScroll = ui.ScrollState{}
			}
			if a.settingsQuery != "" {
				if iconButton(c.Key("settings-clear"), iconX, 11, ink.muted, "清除搜索").Size(22, 22).Clicked() {
					a.settingsQuery = ""
				}
			}
		})
		ui.Scroll(c.Key("settings-nav-list")).Grow(1).MinHeight(0).Gap(2).Margin(0, -6, 0, -6).Padding(0, 6).Children(func() { a.settingsNavItems(c, ink, searching) })
	})
}

// settingsNavItems are the categories: who listens first, as a card,
// then the rest, each with its icon on a small square, the accent's
// where it is the one chosen.
func (a *app) settingsNavItems(c *ui.Context, ink paneInk, searching bool) {
	for i, category := range settingsCategories {
		selected := a.settingsTab == settingsCategory(i) && !searching
		account := settingsCategory(i) == settingsAccount
		if account && !installedSource(accountSource) {
			continue
		}
		button := ui.ButtonBase(c.Key(category.label)).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
			FocusRing(false).Label("设置分类：" + category.label).Selected(selected)
		if account {
			button.Padding(8, 10).Radius(14).Margin(0, 0, 12, 0)
		} else {
			button.Height(36).PaddingX(8).Radius(8)
			if category.gap {
				button.Margin(12, 0, 0, 0)
			}
		}
		bg, weight := ui.Transparent, 400
		if selected {
			bg, weight = ink.press, 600
		} else if button.Hovered() {
			bg = ink.hover.Alpha(0.6)
		}
		if a.motion != motionOff {
			bg = button.AnimateColor("category-fill", bg, motionFade)
		}
		button.Background(bg).TextColor(ink.text)
		a.pressPose(button, .98)
		button.Children(func() {
			if account {
				name, sub := "未登录", "登录"+accountSourceName()+"账号"
				if a.profile != nil {
					name, sub = a.profile.Name, accountSourceName()+"账号"
					a.avatar(c, a.profile.ImageURL, 42, ink.press)
				} else {
					ui.Box(c).Size(42, 42).Radius(999).Center().Shrink(0).Background(ink.press).Children(func() {
						ui.Icon(c, iconUser).Size(20, 20).TextColor(ink.muted)
					})
				}
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, name).FontSize(15).FontWeight(600).SingleLine()
					ui.Text(c, sub).FontSize(12).TextColor(ink.muted).SingleLine()
				})
				return
			}
			// One color in the whole list: the accent, on the one chosen.
			tile, glyph := ink.hover, ink.muted
			if selected {
				tile, glyph = a.pal.accent, white
			}
			ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(tile).Children(func() {
				ui.Icon(c, category.icon).Size(15, 15).TextColor(glyph)
			})
			ui.Text(c, category.label).FontSize(14).FontWeight(weight)
		})
		if button.Clicked() {
			a.pluginUI.detail = ""
			a.settingsTab = settingsCategory(i)
			a.keepNpGear(a.settingsTab)
			a.settingsQuery = ""
		}
	}
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
type settingsKit struct {
	a     *app
	c     *ui.Context
	ink   paneInk
	query string // what is searched, lowered; empty while not searching
	// searching is whether the listener searches, while a group whose
	// title matched shows all its rows, query emptied.
	searching bool
	probe     bool // counting the rows that match, building nothing
	// plain is the settings' own way with rows: a row is its name and
	// its control, on one line; what more there is to say of it is said
	// under its card (foot), or as the pointer rests on it, unless it
	// is a caution, or says how things stand (settingRow.keep).
	plain bool
	hits  int // rows that matched in a probe
	rows  int // rows on the card being built
}

// A settingRow is a row of a setting, as it says it.
type settingRow struct {
	label, desc string
	tip         string // said in full as the pointer is over the ⓘ
	warn        bool   // its desc is a word of caution
	badge       string // a word on a capsule beside its label, as 未开放
	sub         bool   // it belongs to the row above it
	keep        bool   // its desc says how things stand: shown whatever the kit
	opens       *rowOpens
}

// rowOpens is a row that opens what is under it, all of it a button, as
// a disclosure's row in System Settings: its chevron turns as it opens.
type rowOpens struct {
	key, name string
	open      bool
	toggle    func()
	hovered   bool
	lit       ui.Color
	at        ui.Rect
}

func (k *settingsKit) match(texts ...string) bool {
	if k.query == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), k.query) {
			return true
		}
	}
	return false
}

// count runs rows as a probe, saying how many match.
func (k *settingsKit) count(rows func()) int {
	probe, hits := k.probe, k.hits
	k.probe, k.hits = true, 0
	rows()
	n := k.hits
	k.probe, k.hits = probe, hits
	return n
}

// group is a titled card of rows. A search matching its title shows all of
// them.
func (k *settingsKit) group(title string, rows func()) {
	q := k.query
	defer func() { k.query = q }()
	if q != "" && k.match(title) {
		k.query = ""
	}
	if k.probe {
		if q != "" && k.query == "" {
			k.hits++
			return
		}
		rows()
		return
	}
	if k.query != "" && k.count(rows) == 0 {
		return
	}
	top := float32(18)
	if k.plain {
		top = 24
	}
	if title == "" {
		ui.Box(k.c).Height(top - 10)
	} else {
		ui.Text(k.c, title).FontSize(12.5).FontWeight(600).TextColor(k.ink.muted).Margin(top, 0, 8, 16)
	}
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge ui.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), ui.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill, edge := k.a.cardColors()
	card := ui.Column(k.c).Background(fill)
	if k.plain {
		card.Radius(14)
	} else {
		card.Radius(20).Border(0.5, edge)
	}
	card.Children(rows)
	k.rows = n
}

// foot says under the card above it what its rows leave unsaid: a line
// or two for all of them. Not while searching, where each row says its
// own.
func (k *settingsKit) foot(text string) {
	if k.probe || k.searching || !k.plain {
		return
	}
	ui.Text(k.c, text).FontSize(12).LineHeight(1.45).TextColor(k.ink.muted.Alpha(0.85)).Margin(8, 16, 0, 16)
}

// stateRow is a row whose desc says how things stand, not what it is.
func (k *settingsKit) stateRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, keep: true}, control)
}

// row is a setting and its control.
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc}, control)
}

// sub is a setting of the one above it, shown while that one is on.
func (k *settingsKit) sub(label, desc string, on bool, control func()) {
	if !on && !k.searching {
		return
	}
	k.rowOf(settingRow{label: label, desc: desc, sub: true}, control)
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if r.sub {
		left = 48
	}
	line := ink.line.Alpha(0.75)
	sub := r.sub
	if k.plain {
		k.plainRow(r, first, control)
		return
	}
	row := k.rowOpening(r.opens)
	row.Padding(11, 20, 11, left).Gap(20).AlignItems(ui.Center).MinHeight(62).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
			}
			if sub {
				p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.label).FontSize(14).FontWeight(500).Shrink(1).MinWidth(0)
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Border(0.5, ink.line).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
					if r.tip != "" {
						infoTip(c, r.tip, ink)
					}
				})
				if r.desc != "" {
					if r.warn {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconWarn).Size(13, 13).Shrink(0).TextColor(warnColor)
							ui.Text(c, r.desc).FontSize(12.5).TextColor(warnColor).LineHeight(1.4).Shrink(1).MinWidth(0)
						})
					} else {
						ui.Text(c, r.desc).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
		})
}

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution or while searching, where it may be what
// was found. Status text (keep) sits muted on the right beside the control.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	c, ink := k.c, k.ink
	line := ink.line.Alpha(0.75)
	said := r.desc != "" && (r.warn || k.searching)
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	row.Padding(4, 12, 4, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					label := ui.Text(c, r.label).FontSize(14).Shrink(1).MinWidth(0)
					if r.sub {
						label.TextColor(ink.muted)
					}
					tip := r.tip
					if r.desc != "" && !said && !state {
						tip = strings.TrimSpace(r.desc + "\n" + r.tip)
					}
					if tip != "" {
						label.Tooltip(tip)
					}
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
				})
				if said {
					color := ink.muted
					if r.warn {
						color = warnColor
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(color).LineHeight(1.4)
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if state {
					ui.Text(c, r.desc).FontSize(14).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Tooltip(r.desc)
				}
				control()
			})
		})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(c *ui.Context, tip string, ink paneInk) {
	ui.Box(c.Key("tip")).Size(16, 16).Center().Shrink(0).Tooltip(tip).Label(tip).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(ink.faint)
	})
}

// block is a part of a card that is not a row, found by words.
func (k *settingsKit) block(words string, fn func()) {
	if !k.match(words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	k.rows++
	fn()
}

// button is an action of the settings: its words, with no capsule round
// them, in the accent; grey, red under the pointer, for one that takes
// something away (danger).
func (k *settingsKit) button(key any, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := settingAction(k.c.Key(key), k.ink, k.a.pal.accent, label, icon, disabled, danger)
	if b.Clicked() {
		k.a.rememberDialogTrigger(b)
	}
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button).
func settingAction(c *ui.Context, ink paneInk, accent ui.Color, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(8).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	bg, fg := ui.Transparent, accent
	if danger {
		fg = ink.muted
		if hot {
			fg = dangerColor
		}
	}
	if hot {
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).
		TextColor(b.AnimateColor("fg", fg, ui.Animation{Duration: 120 * time.Millisecond}))
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
	})
	return b
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label, value string, actions []string, run func(i int)) {
	shown := value
	if k.a.valueSelect(k.c.Key(key), label, &shown, actions) {
		for i, act := range actions {
			if act == shown {
				run(i)
			}
		}
	}
}

// confirm is an action that takes something away for good, as 清除: asked
// once, it asks again, red, for a few seconds, and does it only then.
func (k *settingsKit) confirm(key, label string, disabled bool, run func()) {
	a := k.a
	asking := a.settingsConfirming == key && time.Since(a.settingsConfirmAt) < 4*time.Second
	words, ink := label, k.ink
	if asking {
		words = "确认" + label
		ink.muted = dangerColor
	}
	b := settingAction(k.c.Key(key), ink, a.pal.accent, words, nil, disabled, true)
	if !b.Clicked() {
		return
	}
	if asking {
		a.settingsConfirming = ""
		run()
		return
	}
	a.settingsConfirming, a.settingsConfirmAt = key, time.Now()
	time.AfterFunc(4*time.Second, func() { a.post(a.redraw) })
}

// addRow is a row that adds to the list over it, all of it a button: a +
// and its words in the accent, at the start of the line.
func (k *settingsKit) addRow(key, label string, run func()) {
	if !k.match(label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink, accent := k.c, k.ink, k.a.pal.accent
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := ui.ButtonBase(c.Key(key)).Padding(4, 12, 4, 16).Gap(8).MinHeight(48).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	hot := b.Hovered()
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if hot {
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, ink.hover, 8)
		}
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).TextColor(accent).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(500)
	})
	if b.Clicked() {
		run()
	}
}

func settingButton(c *ui.Context, ink paneInk, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(16).Gap(6).Radius(999).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	bg, fg := ink.hover, ink.text
	if danger {
		fg = dangerColor
	}
	if b.Hovered() && !disabled {
		bg = ink.press
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).Border(0.5, ink.line).TextColor(fg)
	if disabled {
		b.Opacity(0.45)
	}
	pose := ui.Pose{}
	if b.Pressed() && !disabled {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).SingleLine()
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label, chosen string, labels []string, pick func(i int)) {
	if k.plain && len(labels) >= 2 && len(labels) <= 3 {
		widest, selected := float32(0), -1
		for i, text := range labels {
			w, _ := k.c.MeasureText(0, ui.Span{Text: text, Size: 13})
			widest = max(widest, w)
			if text == chosen {
				selected = i
			}
		}
		if selected >= 0 && (widest+26)*float32(len(labels)) <= 236 {
			if k.a.segmented(k.c.Key(key), &selected, labels...) {
				pick(selected)
			}
			return
		}
	}
	if k.a.valueSelect(k.c.Key(key), label, &chosen, labels) {
		for i, l := range labels {
			if l == chosen {
				pick(i)
			}
		}
	}
}

// toggle is the switch of a setting, calling then as it changes.
func (k *settingsKit) toggle(key, label string, on *bool, disabled bool, then func()) {
	if settingSwitch(k.c.Key(key), on).Label(label).Disabled(disabled).Changed() {
		if then != nil {
			then()
		}
		k.a.changed()
	}
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody(c *ui.Context) {
	k := &settingsKit{a: a, c: c, ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsQuery))}
	k.searching = k.query != ""
	key, scroll, label := any(a.settingsTab), &a.settingsScroll[a.settingsTab], settingsCategories[a.settingsTab].label
	if a.settingsTab == settingsPlugins && a.pluginUI.detail != "" {
		key = a.pluginUI.detail
		scroll = &a.pluginUI.scroll
	}
	if k.query != "" {
		key, scroll, label = "search", &a.settingsSearchScroll, "搜索"
	}
	// Clear of the pane's round corners, above and below, where its
	// scroll bar would stand out past them.
	viewport := ui.Box(c.Key("settings-viewport")).Grow(1).Shrink(1).MinWidth(0).Margin(22, 0, 22, 0)
	viewport.Draw(func(p *ui.Painter, r ui.Rect) { a.settingsViewTop = r.Y })
	// Keep settings text on the final target. An edge Effect resamples the
	// entire viewport, softening even the text well outside its fade band.
	viewport.Children(func() {
		page := ui.Scroll(c.Key(key)).Label(label+"设置项").TrackScroll(scroll).Fill().Padding(4, 30, 12, 26)
		body := func() {
			if k.query == "" {
				cat := settingsCategories[a.settingsTab]
				section := ui.Column(c.Key(a.settingsTab))
				if a.motion != motionOff {
					entrance := ui.Motion{}
					if a.motion == motionFull && !a.settings.PowerSaver {
						entrance.Y = 5
					}
					section.Transition(ui.ElementTransition{Animation: &motionFade, Enter: &entrance})
				}
				section.Children(func() {
					ui.Text(c, cat.label).FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
					a.settingsPage(k, a.settingsTab)
				})
				return
			}
			ui.Text(c, "搜索结果").FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
			found := false
			for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
				if k.count(func() { a.settingsPage(k, cat) }) == 0 {
					continue
				}
				found = true
				ui.Column(c.Key(cat)).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(22, 0, -10, 4).Children(func() {
						ui.Box(c).Size(22, 22).Radius(8).Center().Shrink(0).Background(k.ink.hover).Children(func() {
							ui.Icon(c, settingsCategories[cat].icon).Size(14, 14).TextColor(k.ink.muted)
						})
						ui.Text(c, settingsCategories[cat].label).FontSize(16).FontWeight(700)
					})
					a.settingsPage(k, cat)
				})
			}
			if !found {
				ui.Column(c).Padding(80, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSearch).Size(28, 28).TextColor(k.ink.faint)
					ui.Text(c, "没有找到「"+strings.TrimSpace(a.settingsQuery)+"」相关的设置").FontSize(14).TextColor(k.ink.muted)
				})
			}
		}
		page.Children(func() {
			body()
			if a.previewPinned() {
				// Scrolled past, Now Playing in small stays at the top of
				// the view, where it stood as it reached it, over the
				// settings passing under it: a scroll's absolute child
				// stays where it is in it. In the scroll, not over it, so
				// that the wheel over it scrolls the page.
				ui.Column(c.Key("np-preview-pin")).Absolute().Top(0).Left(26).Right(30).Children(func() { a.nowPlayingPreview(c, true) })
			}
		})
	})
}

// settingsPage is the groups of a category.
func (a *app) settingsPage(k *settingsKit, category settingsCategory) {
	switch category {
	case settingsAccount:
		if installedSource(accountSource) {
			a.settingsAccountPage(k)
		}
	case settingsPlayback:
		a.settingsPlaybackPage(k)
		k.group("播客", func() {
			a.podcastSpeedRow(k.c, k.row)
			if a.captionsShown() {
				a.captionSettings(k)
			}
		})
	case settingsNowPlaying:
		a.settingsNowPlayingPage(k)
	case settingsLyrics:
		a.settingsLyricsPage(k)
	case settingsAppearance:
		a.settingsAppearancePage(k)
	case settingsHome:
		a.settingsHomePage(k)
	case settingsStorage:
		a.settingsStoragePage(k)
	case settingsSystem:
		a.settingsSystemPage(k)
	case settingsPlugins:
		a.settingsPluginsPage(k)
	case settingsAbout:
		a.settingsAboutPage(k)
	}
	a.pluginSettingsOn(k, category)
}

func (a *app) settingsAccountPage(k *settingsKit) {
	c, ink, s := k.c, k.ink, &a.settings
	k.group(accountSourceName()+"账号", func() {
		if a.profile == nil {
			k.stateRow("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
				if ui.PrimaryButton(c.Key("login"), "扫码登录").Clicked() {
					a.settingsOpen = false
					a.openLogin()
				}
			})
			return
		}
		prof := a.profile
		k.block("账号 登录 头像 昵称 退出登录 "+prof.Name, func() {
			ui.Row(c).Padding(16, 20).Gap(14).AlignItems(ui.Center).Children(func() {
				a.avatar(c, prof.ImageURL, 52, ink.press)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, prof.Name).FontSize(16).FontWeight(700).SingleLine()
					if len(a.vip) == 0 {
						ui.Text(c, "已登录"+accountSourceName()).FontSize(12.5).TextColor(ink.muted)
					}
					for i, member := range a.vip {
						ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Center).Children(func() {
							memberTag(c, member, false)
							ui.Text(c, time.UnixMilli(member.Expires).In(beijing).Format("2006.01.02")+" 到期").
								FontSize(12).TextColor(ink.muted).SingleLine()
						})
					}
				})
				if k.button("logout", "退出登录", iconSignOut, false, true).Clicked() {
					a.signOut()
				}
			})
		})
	})
	if accountExtensions().Scrobble != nil {
		k.group("听歌记录", func() {
			if !scrobbleWorks {
				// Shown, but not to be turned on, while NetEase counts none of
				// the plays told it: off whatever 1.2.0 kept.
				k.rowOf(settingRow{label: "计入" + accountSourceName() + "听歌记录", badge: "未开放", desc: accountSourceName() + "目前不会计入第三方客户端发来的听歌记录，修好后再开放",
					tip: "把听完或听满 30 秒的歌计入账号的听歌时长和排行"}, func() {
					off := false
					ui.Switch(c.Key("scrobble"), &off).Label("计入" + accountSourceName() + "听歌记录（未开放）").Disabled(true)
				})
				return
			}
			row := settingRow{label: "计入" + accountSourceName() + "听歌记录", desc: "使用" + accountSourceName() + " Windows 客户端的播放日志格式，默认关闭", warn: true,
				tip: "开启后向" + accountSourceName() + "发送歌曲开始和结束的播放日志。平台可能延迟处理，也可能更改或关闭此接口。"}
			k.rowOf(row, func() {
				k.toggle("scrobble", "计入"+accountSourceName()+"听歌记录", &s.Scrobble, a.profile == nil, nil)
			})
		})
	}
}

func (a *app) settingsPlaybackPage(k *settingsKit) {
	c, s := k.c, &a.settings
	k.group("音质", func() {
		if installedSource(accountSource) {
			k.rowOf(settingRow{label: "播放音质", desc: "无损与 Hi-Res 需要黑胶 VIP，超清母带需要黑胶 SVIP。在线歌曲切换后从当前位置继续",
				tip: "没有黑胶 VIP 时，播放所能播放的最高音质"}, func() {
				labels := make([]string, len(qualityLevels))
				chosen := qualityLevels[2].label
				for i, q := range qualityLevels {
					labels[i] = q.label
					if need := levelNeeds(q.level); need != "" {
						labels[i] += " · " + need
					}
					if q.level == s.Quality {
						chosen = labels[i]
					}
				}
				k.choose("quality", "播放音质", chosen, labels, func(i int) {
					a.setQuality(qualityLevels[i].level)
				})
			})
		}
		for _, src := range sources.All() {
			if info := src.Info(); info.ID != accountSource && len(info.Qualities) > 0 && src.Can("stream") {
				a.sourceQualityRow(k, info)
			}
		}
	})
	k.group("声音", func() {
		k.row("音量均衡", "按音源提供的响度调整音量，让每首歌听起来一样响", func() {
			k.toggle("normalize", "音量均衡", &s.Normalize, false, func() { a.pl.SetVolume(a.volume) })
		})
		desc := "均衡器与预设音效，对所有歌曲生效"
		if s.Effects.On {
			desc = "当前：" + a.presetLabel()
		}
		k.stateRow("音效", desc, func() {
			if k.button("effects-open", "调节…", nil, false, false).Clicked() {
				a.openEffects()
			}
			if ui.Switch(c.Key("effects-on"), &s.Effects.On).Label("开启音效").Changed() {
				a.effectsChanged()
			}
		})
		a.outputRow(c, k.row)
		a.exclusiveRow(k)
		labels := []string{"关闭", "淡入淡出", "智能混音"}
		k.row("歌曲过渡", "自动衔接歌曲，一起听时暂停过渡", func() {
			k.choose("song-transition", "歌曲过渡", labels[s.transition()], labels, func(i int) {
				s.setTransition(i)
				a.useAutomix()
				a.pl.RefreshTransitions()
				a.changed()
			})
		})
		if s.transition() == transitionFade {
			values := make([]string, len(crossfadeChoices))
			for i, seconds := range crossfadeChoices {
				values[i] = fmt.Sprintf("%d 秒", seconds)
			}
			k.row("过渡时长", "", func() {
				k.choose("crossfade-duration", "过渡时长", fmt.Sprintf("%d 秒", a.crossfadeSec()), values, func(i int) {
					s.CrossfadeSec = crossfadeChoices[i]
					a.pl.RefreshTransitions()
					a.changed()
				})
			})
		}
		a.automixRow(k, s.transition() == transitionSmart)
	})
	k.group("进度条", func() {
		k.row("标出副歌", "在播放进度条标记副歌。网易云没有标记时，尝试从歌词的重复段落识别。", func() {
			k.toggle("chorus-marks", "标出副歌", &s.ChorusMarks, false, nil)
		})
	})
	k.group("播放列表", func() {
		k.row("单击歌曲时", "加入模式立即播放选中的歌曲，并保留原队列。搜索结果也沿用加入模式", func() {
			labels := []string{"替换为整个列表", "加入播放列表"}
			chosen := labels[0]
			if s.ClickAdds {
				chosen = labels[1]
			}
			k.choose("click-adds", "单击歌曲时", chosen, labels, func(i int) {
				s.ClickAdds = i == 1
				a.changed()
			})
		})
	})
	k.group("Discord", func() {
		k.row("Discord 动态", "在 Discord 中展示当前播放的歌曲，默认关闭", func() { k.toggle("discord-presence", "Discord 动态", &s.DiscordPresence, false, a.syncPresence) })
		k.row("Discord 应用 ID", "填写 Rhine 对应的 Discord Application ID；留空则使用发行版配置", func() {
			input := ui.TextInput(c.Key("discord-app-id"), &s.DiscordAppID).Label("Discord 应用 ID").Width(182)
			if input.Changed() {
				a.syncPresence()
				a.changed()
			}
		})
	})
	k.group("定时", func() { a.sleepRow(c, k.row) })
}

// scaleChoices are sizes of lyrics, from small to large, in tenths.
func scaleChoices(from, to int) (labels []string, values []float64) {
	for v := from; v <= to; v += 10 {
		labels = append(labels, fmt.Sprintf("%d%%", v))
		values = append(values, float64(v)/100)
	}
	return labels, values
}

// scaleLabel names a size of scaleChoices, 0 being 1.
func scaleLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(v*10))*10)
}

func (a *app) settingsLyricsPage(k *settingsKit) {
	s := &a.settings
	k.group("歌词内容", func() {
		k.row("歌词显示", "原文只显示歌词，意译显示翻译，音译显示读音。也可在播放页歌词调整栏切换。", func() {
			under := a.lyricUnder()
			a.segmentedControl(k.c.Key("lyric-under"), &under, lyricUnderLabels, true, a.setLyricUnder)
		})
		k.row("整行亮起", "关闭时，逐字歌词随演唱连续亮起", func() {
			k.toggle("np-words", "整行亮起", &s.NpWholeLines, false, nil)
		})
		k.row("其他来源逐字歌词", "网易云只有逐行歌词时，尝试从 AMLL 歌词库或酷狗查找逐字歌词", func() {
			k.toggle("more-words", "其他来源逐字歌词", &s.MoreWords, false, func() { moreWordsOn.Store(s.MoreWords) })
		})
		k.row("隐藏制作信息", "不显示作词、作曲、编曲、制作人等行，播放页与桌面歌词都生效", func() {
			k.toggle("hide-credits", "隐藏制作信息", &s.HideCredits, false, nil)
		})
		k.row("热评模式", "在播放页和刘海播放器展开态的歌词区轮换这首歌的热门评论", func() {
			on := true
			k.toggle("hot-comments", "热评模式", &on, true, nil)
		})
		k.sub("仅在间奏时显示热评", "前奏、间奏和尾奏显示热评，有演唱时恢复歌词", true, func() {
			on := true
			k.toggle("hot-quiet", "仅在间奏时显示热评", &on, true, nil)
		})
	})
	k.foot("开启其他来源后，网易云只有逐行歌词时会尝试从 AMLL 或酷狗匹配逐字歌词。")
	k.group("律动歌词", func() {
		k.row("高清动态文字", "提高流光和云阶歌词在缩放旋转时的清晰度，会增加字形缓存占用", func() {
			k.toggle("stage-hi-res", "高清动态文字", &s.StageHiRes, false, nil)
		})
	})
	k.group("桌面歌词", func() {
		k.row("桌面歌词", "在其他窗口之上显示当前歌词", func() {
			k.toggle("desk-lyrics", "桌面歌词", &s.DeskLyrics, false, a.applyDeskLyrics)
		})
		k.sub("样式", "也可以把鼠标移到歌词上点“样式”切换", s.DeskLyrics, func() {
			labels := make([]string, len(deskStyles))
			chosen := deskStyles[0].label
			for i, d := range deskStyles {
				labels[i] = d.label
				if d.id == s.DeskStyle {
					chosen = labels[i]
				}
			}
			k.choose("desk-style", "桌面歌词样式", chosen, labels, func(i int) {
				s.DeskStyle = deskStyles[i].id
				a.changed()
			})
		})
		k.sub("字号", "桌面歌词的大小", s.DeskLyrics, func() {
			labels, values := scaleChoices(50, 150)
			k.choose("desk-scale", "桌面歌词字号", scaleLabel(s.DeskScale), labels, func(i int) {
				s.DeskScale = values[i]
				a.changed()
			})
		})
		k.sub("锁定", "锁定后鼠标会穿过歌词，不会挡住下面的内容", s.DeskLyrics, func() {
			k.toggle("desk-lock", "锁定桌面歌词", &s.DeskLock, false, a.applyDeskLyrics)
		})
		k.sub("桌面歌词整行亮起", "关闭时，逐字歌词随演唱连续亮起", s.DeskLyrics, func() {
			k.toggle("desk-words", "桌面歌词整行亮起", &s.DeskWholeLines, !s.DeskLyrics, nil)
		})
		k.sub("竖排", "将桌面歌词竖着显示", s.DeskLyrics, func() {
			vertical := s.DeskVertical
			k.toggle("desk-vertical", "竖排桌面歌词", &vertical, !s.DeskLyrics, func() { a.setDeskVertical(vertical) })
		})
		k.sub("停止播放时隐藏", "继续播放时自动出现", s.DeskLyrics, func() {
			k.toggle("desk-hide", "停止播放时隐藏桌面歌词", &s.DeskHideStopped, !s.DeskLyrics, nil)
		})
		if runtime.GOOS == "windows" {
			k.sub("全屏时也显示", "关闭时，全屏游戏或视频会让桌面歌词暂时隐藏", s.DeskLyrics, func() {
				k.toggle("desk-over-fullscreen", "全屏时也显示桌面歌词", &s.DeskOverFullscreen, !s.DeskLyrics, nil)
			})
		}
	})
}

func (a *app) settingsThemeGroup(k *settingsKit) {
	c, ink, s := k.c, k.ink, &a.settings
	k.group("主题", func() {
		k.row("外观", "浅色、深色，或跟着系统切换", func() {
			modes := []string{"system", "light", "dark"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			var origin ui.Rect
			if a.segmentedWithIcons(c.Key("appearance"), &i, []string{"跟随系统", "浅色", "深色"},
				[]*ui.SVG{iconThemeMonitor, iconSun, iconThemeMoon}, true, nil, &origin) {
				mode := modes[i]
				a.revealTheme(origin, func() {
					s.Appearance = mode
					a.changed()
				})
			}
		})
		k.row("主题色", "窗口和侧栏的底色、按钮和高亮。也可以跟随系统主题色或封面。", func() {
			dark := c.Theme().Dark
			base := paletteFor(c.Theme())
			for _, ac := range accentColors {
				dot := ui.ButtonBase(c.Key("accent-"+ac.id)).Size(24, 24).Radius(999).
					FocusRing(false).Label("背景色：" + ac.label).Tooltip(ac.label)
				fill := base.accent
				if ac.hex != "" {
					fill = accentFor(ui.Hex(ac.hex), dark)
				}
				dot.Background(fill)
				if !s.AccentCover && !s.AccentSystem && s.Accent == ac.hex {
					dot.Border(2, ink.text)
				} else {
					dot.Border(1, ink.line)
				}
				if dot.Clicked() {
					s.Accent, s.AccentCover, s.AccentSystem = ac.hex, false, false
					a.changed()
				}
			}
			desktop := c.Preferences().Accent
			if desktop.A == 0 {
				desktop = base.accent
			}
			swatch := func(key, label string, color ui.Color, selected bool, icon *ui.SVG) ui.Element {
				dot := ui.ButtonBase(c.Key(key)).Size(24, 24).Radius(999).Center().
					FocusRing(false).Label(label).Tooltip(label).Background(color)
				if selected {
					dot.Border(2, ink.text)
				} else {
					dot.Border(1, ink.line)
				}
				if icon != nil {
					dot.Children(func() { ui.Icon(c, icon).Size(12, 12).TextColor(inkOnAccent(color)) })
				}
				return dot
			}
			if swatch("accent-system", "跟随系统主题色", accentFor(desktop, dark), !s.AccentCover && s.AccentSystem, iconThemeMonitor).Clicked() {
				s.AccentSystem, s.AccentCover = true, false
				a.changed()
			}
			cover, ok := a.coverAccent()
			if !ok {
				cover = base.accent
			}
			if swatch("accent-cover", "主题色跟随封面", cover, s.AccentCover, iconDisc).Clicked() {
				s.AccentCover, s.AccentSystem = true, false
				a.changed()
			}
			own := !s.AccentCover && !s.AccentSystem && s.Accent != ""
			for _, ac := range accentColors {
				if ac.hex == s.Accent {
					own = false
				}
			}
			wheel := swatch("accent-custom", "自定义主题色", ui.Transparent, own, nil)
			wheel.Draw(func(pt *ui.Painter, r ui.Rect) {
				colorWheel(pt, r)
				if own {
					pt.Stroke(r, ink.text, 999, 2)
				}
			})
			if wheel.Clicked() {
				draft := base.accent
				if s.AccentSystem {
					draft = desktop
				} else if s.Accent != "" {
					draft = ui.Hex(s.Accent)
				}
				a.accentDraft = accentPick{open: true, color: draft}
				a.redraw()
			}
		})

	})
}

func (a *app) settingsStoragePage(k *settingsKit) {
	s := &a.settings
	k.group("下载", func() {
		if accountExtensions().Download != nil {
			k.row("下载音质", "可以和播放音质不同；无损与 Hi-Res 占用的空间大得多", func() {
				labels := make([]string, len(downloadLevels))
				chosen := downloadLevels[0].label
				for i, d := range downloadLevels {
					labels[i] = d.label
					if need := levelNeeds(d.level); need != "" {
						labels[i] += " · " + need
					}
					if d.level == s.DownloadQuality {
						chosen = labels[i]
					}
				}
				k.choose("download-quality", "下载音质", chosen, labels, func(i int) {
					if why := a.levelLocked(downloadLevels[i].level); why != "" {
						a.say("quality", why)
						return
					}
					s.DownloadQuality = downloadLevels[i].level
					a.changed()
				})
			})
		}
		folder := a.downloadFolder()
		k.row("存放位置", "下载文件夹："+folder+"\n歌曲会写入歌名、歌手、封面和歌词", func() {
			k.menu("download-folder", "下载文件夹", shortPath(folder), []string{"在资源管理器中打开", "更改位置…"}, func(i int) {
				if i == 0 {
					a.openDownloadFolder()
				} else {
					a.pickDownloadFolder()
				}
			})
		})
		a.downloadLayoutRows(k)
	})
	k.group("本地音乐", func() {
		for _, root := range a.localLibrary.roots {
			dir := root.Path
			k.row(filepath.Base(dir), dir, func() {
				k.menu("local-"+dir, filepath.Base(dir), shortPath(dir), []string{"在资源管理器中打开", "从本地音乐移除"}, func(i int) {
					if i == 0 {
						a.revealLocalFolder(dir)
					} else {
						a.removeLocalFolder(dir)
					}
				})
			})
		}
		k.addRow("local-add", "添加文件夹", a.pickLocalFolder)
		k.row("优先播放本地同名歌曲", "曲库或下载文件夹内的歌曲会按歌名、歌手和时长匹配", func() {
			k.toggle("prefer-local", "优先播放本地同名歌曲", &s.PreferLocal, false, a.noteLocalFiles)
		})
		if canRegisterOpenWith {
			k.row("用 Rhine 打开音乐文件", "加入 MP3、FLAC 的「打开方式」；要设为默认播放器，请在系统的默认应用设置里选择 Rhine", func() {
				value, first := "未加入", "加入打开方式"
				if a.openWith {
					value, first = "已加入", "从打开方式移除"
				}
				k.menu("open-with", "用 Rhine 打开音乐文件", value, []string{first, "系统默认应用设置"}, func(i int) {
					switch {
					case i == 1:
						openLink("ms-settings:defaultapps")
						return
					case a.openWith:
						if err := unregisterOpenWith(); err != nil {
							a.say("open-with", "移除失败："+err.Error())
						} else {
							a.say("open-with", "已移除；如果 Rhine 是默认播放器，请在系统的默认应用设置里换一个")
						}
					default:
						if err := registerOpenWith(); err != nil {
							a.say("open-with", "添加失败："+err.Error())
						} else {
							a.say("open-with", "已添加：在音乐文件上右键「打开方式」就能选择 Rhine")
						}
					}
					a.openWith = openWithRegistered()
				})
			})
		}
	})
	k.group("缓存", func() {
		k.cacheMeter("song-cache", "歌曲", a.cacheUsed, s.CacheMB, k.a.pal.accent, a.clearCache)
		if a.art != nil && a.art.disk != nil {
			k.cacheMeter("other-cache", "图片", a.otherUsed, s.OtherCacheMB, k.ink.muted, a.clearOtherCache)
		}
		k.row("歌曲缓存上限", "听过的歌保存在本机，再听不用等也不耗流量；满了先删最久没听的，下载的歌不算在里面", func() {
			labels := make([]string, len(cacheLimits))
			chosen := cacheLimits[2].label
			for i, l := range cacheLimits {
				labels[i] = l.label
				if l.mb == s.CacheMB {
					chosen = l.label
				}
			}
			k.choose("cache", "歌曲缓存上限", chosen, labels, func(i int) {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			})
		})
		if a.art != nil && a.art.disk != nil {
			k.row("图片缓存上限", "专辑封面、头像等图片保存在本机，翻页和下次启动时不用重新下载", func() {
				labels := make([]string, len(otherCacheLimits))
				chosen := otherCacheLimits[2].label
				for i, limit := range otherCacheLimits {
					labels[i] = limit.label
					if limit.mb == s.OtherCacheMB {
						chosen = limit.label
					}
				}
				k.choose("art-cache-limit", "图片缓存上限", chosen, labels, func(i int) {
					s.OtherCacheMB = otherCacheLimits[i].mb
					a.changed()
					a.applyOtherCacheLimit()
				})
			})
		}
		where := songCacheDir(s.CacheFolder)
		k.row("存放位置", "缓存文件夹："+where+"；换位置时原来的缓存会被清除", func() {
			actions := []string{"在资源管理器中打开", "更改位置…"}
			if s.CacheFolder != "" {
				actions = append(actions, "恢复默认位置")
			}
			k.menu("cache-folder", "缓存文件夹", shortPath(where), actions, func(i int) {
				switch i {
				case 0:
					a.openCacheFolder()
				case 1:
					a.pickCacheFolder()
				case 2:
					a.setCacheFolder("")
				}
			})
		})
	})
}

// shortPath is a folder as a row's value says it: its last two names.
func shortPath(dir string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(filepath.Clean(dir), func(r rune) bool { return r == '\\' || r == '/' }) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if n := len(parts); n > 2 {
		parts = parts[n-2:]
	}
	return strings.Join(parts, " › ")
}

// cacheMeter is a cache's row: how much of its room it takes, lit as the
// segments of a level meter, what that comes to, and 清除, which asks again.
func (k *settingsKit) cacheMeter(key, label string, used int64, limitMB int, lit ui.Color, clear func()) {
	if !k.match(label+"缓存", "已用", "清除") {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	words := cacheAmount(used) + " / " + cacheAmount(int64(limitMB)<<20)
	switch {
	case used < 0:
		words = "正在计算…"
	case limitMB == 0:
		words = cacheAmount(used) + "，已关闭"
	}
	ui.Row(c.Key(key)).Padding(4, 12, 4, 16).Gap(16).MinHeight(52).AlignItems(ui.Center).
		Draw(func(p *ui.Painter, b ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Text(c, label).FontSize(14).Width(44).Shrink(0)
			ui.Box(c.Key("meter")).Grow(1).Shrink(1).MinWidth(96).Height(14).Label(label + "缓存 " + words).
				Draw(func(p *ui.Painter, r ui.Rect) {
					const n, gap = 48, 2
					w := (r.W - gap*(n-1)) / n
					on := 0
					if used > 0 && limitMB > 0 {
						on = int(math.Ceil(float64(used) / float64(int64(limitMB)<<20) * n))
						on = max(1, min(on, n))
					}
					for i := range n {
						col := ink.press
						if i < on {
							col = lit
						}
						p.Fill(ui.Rect{X: r.X + float32(i)*(w+gap), Y: r.Y, W: w, H: r.H}, col, w/2)
					}
				})
			ui.Row(c).Width(128).Shrink(0).Justify(ui.End).Children(func() {
				ui.Text(c, words).FontSize(13).FontFeatures("tnum").TextColor(ink.muted).SingleLine()
			})
			k.confirm(key+"-clear", "清除", used <= 0, clear)
		})
}

// cacheAmount says n bytes as the cache rows do: 76 MB, 1.2 GB, 2 GB.
func cacheAmount(n int64) string {
	if n >= 1<<30 {
		g := float64(n) / (1 << 30)
		if g == math.Trunc(g) {
			return fmt.Sprintf("%d GB", int(g))
		}
		return fmt.Sprintf("%.1f GB", g)
	}
	return fmt.Sprintf("%d MB", max(n, 0)>>20)
}

func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
	if clipboardLinkSupported {
		k.group("剪贴板", func() {
			const label = "自动识别剪贴板中的音乐链接"
			k.row(label, "返回 Rhine 时，自动识别剪贴板中的音乐分享链接。", func() {
				k.toggle("clipboard-music-links", label, &s.ClipboardMusicLinks, false, func() {
					if !s.ClipboardMusicLinks {
						a.musicLinks.cancelFocus()
						a.musicLinks.clear()
					}
				})
			})
		})
	}
	a.shortcutsGroup(k)
	k.group("启动", func() {
		login := a.openAtLogin()
		k.row("开机时启动", "登录 Windows 后自动打开 RHINE", func() {
			on := login
			if ui.Switch(k.c.Key("open-at-login"), &on).Label("开机时启动").Changed() {
				a.setOpenAtLogin(on)
			}
		})
		k.sub("隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", login, func() {
			k.toggle("start-hidden", "开机启动时隐藏到托盘", &s.StartHidden, false, nil)
		})
	})
	if a.notch != nil {
		k.group("迷你模式", func() {
			if !a.notch.edge {
				k.row("显示迷你模式", "在屏幕顶部展开播放控件", func() {
					k.toggle("notch-player", "显示迷你模式", &s.Notch, false, nil)
				})
				k.sub("播放时显示封面和波形", "在刘海两侧显示，可能遮挡附近的菜单栏图标", s.Notch, func() {
					k.toggle("notch-activity", "播放时显示封面和波形", &s.NotchActivity, false, nil)
				})
				k.sub("在没有刘海的屏幕上常驻", "关闭时，将鼠标移到屏幕顶部中央可展开播放器", s.Notch, func() {
					k.toggle("notch-virtual", "在没有刘海的屏幕上常驻", &s.NotchVirtual, false, nil)
				})
				return
			}
			k.row("迷你模式", "点击胶囊展开，可在面板内调整大小和位置", func() {
				if k.button("notch-player", "进入迷你模式", iconMiniWin, false, false).Clicked() {
					a.post(a.showMini)
				}
			})
			k.row("收起时显示波形", "在歌词右侧显示音频波形", func() {
				k.toggle("notch-activity", "收起时显示波形", &s.NotchActivity, false, nil)
			})
			k.row("收起宽度", "歌词区域随宽度调整，窄屏上自动收窄", func() {
				selected := s.NotchWidth
				if selected == "" {
					selected = islandWidths[1]
				}
				if a.paneSelect(k.c.Key("island-width"), "收起宽度", &selected, islandWidths[:]) {
					s.NotchWidth = selected
					a.changed()
				}
			})
		})
	}
	k.group("系统媒体", func() {
		labels := []string{"标准 · 600 px", "高清 · 1080 px", "原图"}
		sizes := []int{600, 1080, -1}
		chosen := labels[0]
		for i, size := range sizes {
			if s.MediaCover == size {
				chosen = labels[i]
			}
		}
		k.row("系统媒体封面清晰度", "适用于 Windows 媒体控件及读取它的壁纸和小组件", func() {
			k.choose("media-cover", "系统媒体封面清晰度", chosen, labels, func(i int) {
				s.MediaCover = sizes[i]
				a.useMediaCover(true)
				a.changed()
			})
		})
	})
	k.group("窗口位置", func() {
		k.row("重置窗口位置", "找不到桌面歌词或迷你播放器时，可将它们移回默认位置", func() {
			if k.button("reset-float-spots", "重置", nil, false, false).Clicked() {
				a.resetFloatSpots()
				a.say("reset-float-spots", "已重置桌面歌词和迷你播放器位置")
			}
		})
	})
}

func (a *app) settingsAboutPage(k *settingsKit) {
	s := &a.settings
	k.group("", func() {
		k.block("软件信息 版本 当前版本 检查更新 源码 原项目 开源 "+mygo.App.Version(), func() { a.aboutCard(k) })
	})
	k.group("支持", func() {
		k.block("支持 感谢 nya-owo Cloudy 鸣谢", func() {
			ui.Row(k.c).Padding(14, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(k.c, "感谢 nya-owo 开发 Cloudy。").FontSize(14).TextColor(k.ink.text)
			})
		})
	})
	k.group("反馈", func() {
		f := &a.feedback
		open := f.open
		label := "写反馈"
		if open {
			label = "收起反馈"
		}
		k.opens("feedback-open", label, "问题和建议", "在 GitHub 提交问题或建议，点击按钮后可在浏览器里确认内容", open, func() {
			f.open = !open
		})
		if !k.probe {
			drawer(k.c, "feedback-drawer", open, func() { a.feedbackCard(k.c, k.ink) })
		}
		k.row("诊断日志", "查看请求状态和登录事件。日志保存在本机", func() {
			if path := diag.Path(); k.button("netease-log", "在文件夹中显示", iconFolder, path == "", false).Clicked() {
				mygo.Shell.ShowItemInFolder(path)
			}
		})
	})
	k.group("更新", func() {
		if a.updates {
			checks := settingRow{label: "提醒新版本", desc: "每天检查一次是否有新版本"}
			if s.UpdateChecked > 0 {
				checks = settingRow{label: "提醒新版本", desc: "上次检查：" + commentTime(time.Unix(s.UpdateChecked, 0), time.Now()), keep: true, tip: "每天检查一次是否有新版本"}
			}
			k.rowOf(checks, func() {
				k.toggle("update-checks", "切换提醒新版本", &s.UpdateChecks, false, nil)
			})
			k.sub("自动安装更新", "在后台下载并装好新版本，不弹窗，下次打开软件时生效", s.UpdateChecks, func() {
				k.toggle("update-downloads", "切换自动安装更新", &s.UpdateInstall, false, nil)
			})
		}
		sourceNote := "选择 GitHub 直连、镜像或自动回退"
		if !a.updates {
			sourceNote = "此设置会在支持自动更新的版本中生效"
		}
		k.row("下载源", sourceNote, func() {
			sources := updateSources()
			labels := make([]string, 0, len(sources))
			selected := sources[0].label
			for _, source := range sources {
				labels = append(labels, source.label)
				if source.id == s.UpdateSource {
					selected = source.label
				}
			}
			k.choose("update-source", "更新下载源", selected, labels, func(i int) {
				s.UpdateSource = sources[i].id
				if a.updates {
					a.applyUpdateSource()
				}
				if err := s.save(); err != nil {
					a.say("settings-save", "设置保存失败："+err.Error())
				}
			})
		})
	})
}

// settingSlider is a slider of a setting, from 0 to 1, with how far it is
// said beside it. It keeps the settings as the pointer lets go, rather than
// at each step of a drag.
func (a *app) settingSlider(c *ui.Context, label string, v *float64, on bool, ink paneInk) {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Opacity(opacity).Children(func() {
		s := ui.SliderBase(c.Key("slider"), v, 0, 1).Width(150).Height(22).Step(0.01).FocusRing(false).Label(label).Disabled(!on).Cursor(ui.CursorPointer)
		if s.Changed() {
			a.settingsDirty = v
			a.redraw()
		}
		held := s.Pressed()
		if a.settingsDirty == v && !held {
			a.settingsDirty = nil
			if err := a.settings.save(); err != nil {
				a.toast = "设置保存失败：" + err.Error()
			}
		}
		thick := float32(4)
		if s.Hovered() || held {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		at, accent := float32(*v), a.pal.accent
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.press, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*at), H: thick}, accent, thick/2)
			const knob = 16
			k := ui.Rect{X: r.X + (r.W-knob)*at, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(k, white, knob/2)
		})
		ui.Text(c, fmt.Sprintf("%d%%", int(*v*100+0.5))).FontSize(12).FontFeatures("tnum").TextColor(ink.muted).Width(36).TextAlign(ui.End)
	})
}
// qualityFor is the level to stream source's songs at: the account
// source's as 播放音质 says, another's as its own row says, or the middle
// of the levels it offers until the listener picks one.
func (a *app) qualityFor(source string) string {
	if source == accountSource || source == music.Local || source == "" {
		return a.settings.Quality
	}
	if q := a.settings.SourceQuality[source]; q != "" {
		return q
	}
	src, err := sources.Of(music.Ref{Source: source})
	if err != nil {
		return ""
	}
	qs := src.Info().Qualities
	if len(qs) == 0 {
		return ""
	}
	return qs[len(qs)/2].ID
}

// sourceQualityRow is the level of another source's songs, from the levels
// its plugin names.
func (a *app) sourceQualityRow(k *settingsKit, info music.Info) {
	s := &a.settings
	labels := make([]string, len(info.Qualities))
	now, chosen := a.qualityFor(info.ID), ""
	for i, q := range info.Qualities {
		labels[i] = q.Label
		if q.ID == now {
			chosen = q.Label
		}
	}
	k.row(info.Name+"音质", "来自"+info.Name+"的歌按这个音质播放，选项由插件提供", func() {
		k.choose("quality-"+info.ID, info.Name+"音质", chosen, labels, func(i int) {
			if s.SourceQuality == nil {
				s.SourceQuality = map[string]string{}
			}
			s.SourceQuality[info.ID] = info.Qualities[i].ID
			a.changed()
			if t := a.pl.Current(); t != nil && t.Source == info.ID {
				a.pl.Requality()
			}
		})
	})
}
