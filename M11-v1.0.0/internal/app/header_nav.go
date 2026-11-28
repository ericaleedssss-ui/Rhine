package app

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

type headerTab uint16

const (
	headerHome headerTab = iota
	headerPlaylists
	headerPodcasts
	headerMine
	headerFM // IDs are stored in settings.
	headerCharts
	headerDownloads
	headerLocal
	headerRecent
	headerCloud
	headerTabCount
)

const headerSlots = 5

var headerTabs = [headerTabCount]struct {
	label, title string
	page         pageKind
}{
	headerHome:      {"首页", "首页", pageHome},
	headerPlaylists: {"歌单", "歌单", pagePlaylists},
	headerPodcasts:  {"播客", "播客", pagePodcasts},
	headerMine:      {"我的", "我的", pageUser},
	headerFM:        {"FM", "私人 FM", pageFM},
	headerCharts:    {"排行", "排行榜", pageCharts},
	headerDownloads: {"下载", "下载歌曲", pageDownloads},
	headerLocal:     {"本地", "本地音乐", pageLocalLibrary},
	headerRecent:    {"最近", "最近播放", pageRecent},
	headerCloud:     {"云盘", "我的音乐云盘", pageCloud},
}

var defaultHeaderTabs = [headerSlots]headerTab{headerHome, headerPlaylists, headerFM, headerPodcasts, headerMine}

// headerTabOrder preserves the saved visible order and fills any gaps.
func (s settings) headerTabOrder() [headerSlots]headerTab {
	var order [headerSlots]headerTab
	shown := order[:0]
	add := func(tab headerTab) {
		if len(shown) < headerSlots && tab < headerTabCount && !slices.Contains(shown, tab) &&
			(tab == headerHome || !slices.Contains(s.HeaderHidden, tab)) {
			shown = append(shown, tab)
		}
	}
	for _, tab := range s.HeaderOrder {
		add(tab)
		// Earlier layouts could save four entries, before FM existed.
		if tab == headerPlaylists && len(s.HeaderOrder) < headerSlots && !slices.Contains(s.HeaderOrder, headerFM) {
			add(headerFM)
		}
	}
	for _, tab := range defaultHeaderTabs {
		add(tab)
	}
	for tab := range headerTabCount {
		add(tab)
	}
	for _, tab := range defaultHeaderTabs {
		if len(shown) < headerSlots && !slices.Contains(shown, tab) {
			shown = append(shown, tab)
		}
	}
	return order
}

func (a *app) saveHeaderTabs(tabs []headerTab) {
	a.settings.HeaderOrder = slices.Clone(tabs)
	a.settings.HeaderHidden = nil
	a.changed()
}

func (a *app) replaceHeaderTab(old, next headerTab) {
	order := a.settings.headerTabOrder()
	at := slices.Index(order[:], old)
	if at < 0 || next >= headerTabCount || slices.Contains(order[:], next) {
		return
	}
	order[at] = next
	a.saveHeaderTabs(order[:])
}

func (a *app) headerNavMenu(tab headerTab) [][]menuAction {
	edit := menuAction{label: "编辑顶部导航…", icon: iconSettings, do: func() {
		a.openSettingsAt(settingsHome)
		a.headerEdit = true
	}}
	if tab >= headerTabCount {
		return [][]menuAction{{edit}}
	}
	order := a.settings.headerTabOrder()
	var choices []menuAction
	for next, item := range headerTabs {
		id := headerTab(next)
		if !slices.Contains(order[:], id) {
			choices = append(choices, menuAction{label: "换成「" + item.title + "」", do: func() { a.replaceHeaderTab(tab, id) }})
		}
	}
	return [][]menuAction{choices, {edit}}
}

type headerDrag struct {
	tab headerTab
	on  bool
	dy  float32
}

func (a *app) headerNavSettings(k *settingsKit) {
	k.navDisclosure("header", "顶部导航", "固定 5 个位置，每项都可更换或拖动排序", "首页 歌单 私人 FM 播客 排行榜 下载歌曲 本地音乐 最近播放 我的音乐云盘 我的", &a.headerEdit, func() {
		ui.Column(k.c.Key("header-nav-editor")).Padding(2, 16, 14, 16).Children(func() {
			a.headerNavEditor(k.c, k.ink)
		})
	})
}

func (a *app) headerNavEditor(c *ui.Context, ink paneInk) {
	order := a.settings.headerTabOrder()
	shown := order[:]
	var choices []string
	for tab, item := range headerTabs {
		if !slices.Contains(shown, headerTab(tab)) {
			choices = append(choices, item.title)
		}
	}
	const step, height = float32(46), float32(40)
	d := &a.headerDrag
	from, to := -1, -1
	if d.on {
		from = slices.Index(shown, d.tab)
		if from >= 0 {
			to = max(0, min(len(shown)-1, from+int(math.Round(float64(d.dy/step)))))
		}
	}
	ui.Box(c.Key("shown")).Height(step*float32(len(shown)) - 6).Children(func() {
		row := func(i int, tab headerTab) {
			label := headerTabs[tab].title
			r := ui.Row(c.Key(int(tab))).Absolute().Left(0).Right(0).Top(0).Height(height).PaddingX(8).Gap(12).
				Radius(10).Background(ink.hover).AlignItems(ui.Center).Label("拖动排序 " + label)
			y := float32(i) * step
			switch {
			case d.on && d.tab == tab:
				y = min(max(0, y+d.dy), float32(len(shown)-1)*step)
			case from >= 0 && from < i && i <= to:
				y -= step
			case from >= 0 && to <= i && i < from:
				y += step
			}
			r.AnimatePose(ui.Pose{Y: y}, motionFast)
			r.Children(func() {
				handle := ui.Box(c.Key("drag")).Size(24, height).Center().Cursor(ui.CursorGrab).Label("拖动 " + label)
				handle.Children(func() { ui.Icon(c, iconHeaderGrip).Size(14, 14).TextColor(ink.muted) })
				if _, dy, ok := handle.Dragged(); ok {
					if !d.on || d.tab != tab {
						*d = headerDrag{tab: tab, on: true}
					}
					d.dy += dy
				}
				if _, _, ok := handle.DragEnded(); ok && d.on && d.tab == tab {
					dest := max(0, min(len(shown)-1, i+int(math.Round(float64(d.dy/step)))))
					if dest != i {
						moved := slices.Delete(slices.Clone(shown), i, i+1)
						a.saveHeaderTabs(slices.Insert(moved, dest, tab))
					}
					*d = headerDrag{}
				}
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(ink.text).Grow(1)
				chosen := "更换入口"
				if a.paneSelect(c.Key("replace"), "更换 "+label, &chosen, choices) {
					for next, item := range headerTabs {
						if item.title == chosen {
							a.replaceHeaderTab(tab, headerTab(next))
							break
						}
					}
				}
			})
		}
		for i, tab := range shown {
			if i != from {
				row(i, tab)
			}
		}
		if from >= 0 {
			row(from, shown[from])
		}
	})
}

var iconHeaderGrip = strokeIcon(`<path d="M9 5h.01M15 5h.01M9 12h.01M15 12h.01M9 19h.01M15 19h.01" stroke-width="3" />`)
