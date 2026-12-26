package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The settings are sorted by where a setting shows, not by how it is
// made: what Now Playing looks like is one page, whatever of it is the
// backdrop, the lyrics or a glow. What is chosen by its look is chosen
// from cards showing it; the rest are rows, which say in a few words
// only what their names don't.

// choiceCards are cards to choose one of, perRow to a row, each a
// picture thumb builds over its label, with nothing about it but, on
// the one chosen, a ring: chosen is the one chosen now, or none of them
// for -1. It returns the one picked, if one was.
func (a *app) choiceCards(c *ui.Context, key, what string, labels []string, chosen, perRow int, thumb func(i int)) (int, bool) {
	ink := a.inkOn(false)
	picked, ok := 0, false
	accent := a.pal.accent
	ui.Column(c.Key(key)).Padding(16, 16, 10, 16).Gap(12).Children(func() {
		for from := 0; from < len(labels); from += perRow {
			ui.Row(c.Key(from)).Gap(14).AlignItems(ui.Stretch).Children(func() {
				for i := from; i < from+perRow; i++ {
					if i >= len(labels) {
						// The last row's cards are as wide as the others'.
						// Padded as they are, to come out as wide.
						ui.Box(c.Key(i)).Grow(1).Basis(0).MinWidth(0).Padding(4)
						continue
					}
					l, on := labels[i], i == chosen
					card := ui.ButtonBase(c.Key(i)).Grow(1).Basis(0).MinWidth(0).Padding(4).Radius(14).FocusRing(false).
						Label(what + "：" + l).Selected(on).Background(ui.Transparent)
					ring := card.AnimateTo("ring", b2f(on), ui.Snappy)
					pose := ui.Pose{}
					switch {
					case card.Pressed():
						pose.Scale = 0.97
					case card.Hovered():
						pose.Scale = 1.04
					}
					card.AnimatePose(pose, ui.Snappy)
					card.Draw(func(p *ui.Painter, r ui.Rect) {
						if ring > 0.01 {
							// About the picture, a little way off it.
							p.Stroke(ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: thumbHeight + 2}, accent.Alpha(ring), 9, 2)
						}
					})
					card.Children(func() {
						ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(9).Children(func() {
							thumb(i)
							color, weight := ink.muted, 400
							if on {
								color, weight = ink.text, 600
							}
							ui.Text(c, l).FontSize(12.5).FontWeight(weight).TextColor(color).TextAlign(ui.Center).SingleLine()
						})
					})
					if card.Clicked() {
						picked, ok = i, true
					}
				}
			})
		}
	})
	return picked, ok
}

// settingSwitch is the switch of the settings: larger than the theme's,
// its knob springing across.
func settingSwitch(c *ui.Context, on *bool) ui.Element {
	t := c.Theme()
	sw := ui.SwitchBase(c, on).Size(44, 26).Radius(13).Shrink(0).FocusRing(false)
	pos := sw.AnimateTo("knob", b2f(*on), ui.Snappy)
	off := ui.RGBA(120, 120, 128, 0.3)
	if t.Dark {
		off = ui.RGBA(120, 120, 128, 0.42)
	}
	sw.Background(off.Mix(t.Accent, min(max(pos, 0), 1)))
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		const in = 2
		d := r.H - 2*in
		knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
		p.Shadow(knob, d/2, 0, 1.5, 4, 0, ui.RGBA(0, 0, 0, 0.28))
		p.Fill(knob, white, d/2)
	})
	return sw
}

// thumbHeight is how tall the cards' pictures are.
const thumbHeight = 58

// sceneThumb is the picture of a backdrop on its card: painted once for
// a cover's color, by the scene's own shaders, into a small canvas.
type sceneThumb struct {
	canvas *ui.Canvas
	tint   ui.Color
	done   bool
}

// thumbTint is the color the cards' pictures are painted in: that of
// the cover Now Playing last showed, or the accent before any.
func (a *app) thumbTint() ui.Color {
	if t := a.backdropCache.cover; t.A > 0 {
		return t
	}
	if tr := a.pl.Current(); tr != nil {
		if art := a.art.peek(sizedImage(tr.Album.ImageURL, 96)); art != nil {
			return art.tint
		}
	}
	return a.pal.accent
}

// sceneThumbnail is the picture of the backdrop of id on its card, the
// still one for still.
func (a *app) sceneThumbnail(c *ui.Context, id string, still bool) {
	key := "scene-" + id
	if still {
		key = "still"
	}
	if a.settingsSceneThumbs == nil {
		a.settingsSceneThumbs = map[string]*sceneThumb{}
	}
	th := a.settingsSceneThumbs[key]
	if th == nil {
		th = &sceneThumb{}
		a.settingsSceneThumbs[key] = th
	}
	tint := a.settings.tintOf(id, a.thumbTint())
	box := ui.Box(c.Key(key)).Height(thumbHeight).Radius(8).Background(white.Alpha(0.06))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		const w, h = 176, 96
		if th.canvas == nil {
			th.canvas = ui.NewCanvas(w, h)
		}
		if !th.done || th.tint != tint {
			th.canvas.Draw(p, func(cp *ui.Painter) {
				b := ui.Rect{W: w, H: h}
				if still {
					drawBackdrop(cp, b, nil, tint)
				} else {
					drawScene(cp, b, id, tint, 6.4, 0.4)
					drawSceneOver(cp, b, id, tint, 6.4, 0.4, 1, nil, nil)
				}
			})
			th.done, th.tint = true, tint
		}
		p.Clip(r, 8, func() { p.ImageRegion(th.canvas.Bitmap(), ui.Rect{}, r, ui.ImageOptions{}) })
	})
}

// backdropCards choose Now Playing's backdrop: the still one, or a
// scene of the living one.
func (a *app) backdropCards(c *ui.Context) {
	s := &a.settings
	labels := []string{"静态"}
	chosen := 0
	for i, sc := range backdropScenes {
		labels = append(labels, sc.label)
		if s.Fog && backdropSceneOf(s.FogStyle) == &backdropScenes[i] {
			chosen = i + 1
		}
	}
	picked, ok := a.choiceCards(c, "backdrop-cards", "播放页背景", labels, chosen, 5, func(i int) {
		if i == 0 {
			a.sceneThumbnail(c, "", true)
			return
		}
		a.sceneThumbnail(c, backdropScenes[i-1].id, false)
	})
	if !ok {
		return
	}
	s.Fog = picked > 0
	if picked > 0 {
		s.FogStyle = backdropScenes[picked-1].id
		// One of the effects that cost power, turned on, leaves the saver.
		a.leavePowerSaver()
	}
	a.changed()
}

func (a *app) settingsNowPlayingPage(k *settingsKit) {
	c, s := k.c, &a.settings
	effect := func(key, label string, on *bool) {
		k.toggle(key, label, on, false, a.leavePowerSaver)
	}
	slider := func(label string, v *float64, on bool) {
		k.sub(label, "", on, func() { a.settingSlider(c.Key(label), label, v, true, k.ink) })
	}
	if !k.probe && !k.searching {
		if a.previewPinned() {
			// Its place, kept, while it stays at the top of the view.
			ui.Box(c.Key("np-preview-slot")).Height(previewHeight).Margin(18, 0, 0, 0).Draw(func(p *ui.Painter, r ui.Rect) { a.placePreview(r) })
		} else {
			a.nowPlayingPreview(c, false)
		}
	}
	k.group("背景", func() {
		k.block("背景 动态背景 静态 烟雾 光斑 极光 星空 深海 波纹 月夜 丝绸 隐现 像素 封面色", func() { a.backdropCards(c) })
		// Of the scene chosen alone: each keeps its own answer.
		scene := backdropSceneOf(s.FogStyle)
		_, own := sceneTints[scene.id]
		k.sub("颜色跟随封面", "关闭时"+scene.label+"用自己的颜色；打开后用当前歌曲封面的颜色。每种背景各记各的", s.Fog && own, func() {
			on := s.SceneCover[scene.id]
			k.toggle("scene-cover-"+scene.id, scene.label+"颜色跟随封面", &on, false, func() {
				if s.SceneCover == nil {
					s.SceneCover = map[string]bool{}
				}
				if on {
					s.SceneCover[scene.id] = true
				} else {
					delete(s.SceneCover, scene.id)
				}
			})
		})
		a.latentSettings(k, s.Fog && scene.latent)
	})
	k.group("光效", func() {
		k.row("微光", "当前歌词、进度条与音量带一层柔光", func() {
			effect("np-light", "播放页微光", &s.NpLight)
		})
		slider("微光强度", &s.GlowLevel, s.NpLight)
		k.row("进度条烟雾", "进度条化作拖着烟雾的光点", func() {
			effect("smoke", "进度条烟雾特效", &s.Smoke)
		})
	})
	k.foot("微光给当前歌词、进度条和音量加一层柔光；进度条烟雾让进度条拖着一个发光的光点。")
	k.group("歌词", func() {
		k.row("歌词排版", "滚动，或当前句居中、上下沿圆弧排开的透视", func() {
			i := 0
			if s.LyricPerspective {
				i = 1
			}
			if a.segmented(c.Key("lyric-layout"), &i, "滚动", "透视") {
				s.LyricPerspective = i == 1
				a.changed()
			}
		})
		k.sub("倾斜度", "0% 为直上直下", s.LyricPerspective, func() {
			a.settingSlider(c.Key("lyric-tilt"), "倾斜度", &s.LyricTilt, s.LyricPerspective, k.ink)
		})
		k.sub("回弹强度", "0% 为平滑滚动", s.LyricPerspective, func() {
			a.settingSlider(c.Key("lyric-bounce"), "回弹强度", &s.LyricBounce, s.LyricPerspective, k.ink)
		})
		k.row("模糊其余歌词", "离正在唱的一句越远越模糊", func() {
			k.toggle("lyric-blur", "模糊其余歌词", &s.LyricBlur, false, nil)
		})
		// Only while some lyrics blur: the perspective ones always do.
		blurs := s.LyricBlur || s.LyricPerspective
		k.sub("模糊强度", "", blurs, func() {
			a.settingSlider(c.Key("lyric-blur-level"), "模糊强度", &s.LyricBlurLevel, blurs, k.ink)
		})
		k.row("歌词字号", "鼠标移到播放页也能调", func() {
			labels, values := scaleChoices(70, 160)
			k.choose("lyric-scale", "歌词字号", scaleLabel(s.LyricScale), labels, func(i int) {
				s.LyricScale = values[i]
				a.changed()
			})
		})
	})
	k.foot("透视让当前句居中，上下的歌词沿圆弧排开。把鼠标移到播放页上，也能直接调字号。")
	k.group("行为", func() {
		k.row("空闲时隐藏控件", "鼠标静止 3 秒后只留封面、歌名、进度和播放键", func() {
			k.toggle("np-calm", "播放页空闲时隐藏控件", &s.NpCalm, false, nil)
		})
	})
	k.foot("鼠标静止 3 秒后，只留封面、歌名、进度和播放键。")
	k.group("律动", func() {
		k.row("默认显示律动", "打开播放页时显示随歌声跳动的律动歌词，而不是滚动歌词", func() {
			k.toggle("lyrics-stage", "默认显示律动", &s.LyricsStage, false, func() {
				if a.npPane == paneLyrics || a.npPane == paneStage {
					a.npPane = paneLyrics
					if s.LyricsStage {
						a.npPane = paneStage
					}
				}
			})
		})
		k.sub("律动效果", "律动歌词的排版与动画", s.LyricsStage, func() {
			labels := make([]string, len(stageStyles))
			chosen := stageStyles[0].label
			for i, st := range stageStyles {
				labels[i] = st.label
				if st.id == s.StageStyle {
					chosen = st.label
				}
			}
			k.choose("stage-style", "律动效果", chosen, labels, func(i int) {
				s.StageStyle = stageStyles[i].id
				a.changed()
			})
		})
		k.sub("火花", "唱到的字迸出火花", s.LyricsStage, func() {
			k.toggle("stage-sparks", "火花", &s.StageSparks, false, nil)
		})
	})
}

const (
	materialFlat = iota
	materialCover
	materialGlass
)

// material returns the preset the settings are at, or -1 for a mix of
// its own.
func (s *settings) material() int {
	switch {
	case s.LiquidGlass && s.GlassPanels:
		return materialGlass
	case s.HomeGlass && !s.LiquidGlass && !s.GlassPanels:
		return materialCover
	case !s.HomeGlass && !s.LiquidGlass && !s.GlassPanels:
		return materialFlat
	}
	return -1
}

// materialThumb paints the picture of a material: a window, its
// sidebar and its bar.
func materialThumb(p *ui.Painter, r ui.Rect, kind int, tint ui.Color, dark bool) {
	base, bar := ui.RGB(236, 236, 239), ui.RGBA(0, 0, 0, 0.1)
	if dark {
		base, bar = ui.RGB(42, 42, 46), white.Alpha(0.12)
	}
	main, side := base, base.Mix(ui.RGB(128, 128, 128), 0.1)
	switch kind {
	case materialCover:
		main, side = base.Mix(tint, 0.3), base.Mix(tint, 0.42)
	case materialGlass:
		main, side = base.Mix(tint, 0.5), base.Mix(tint, 0.62)
		bar = white.Alpha(0.3)
	}
	p.Fill(r, main, 8)
	sw := r.W * 0.3
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, side, 8)
	line := white.Alpha(0.28)
	if !dark {
		line = ui.RGBA(0, 0, 0, 0.16)
	}
	for i := range 3 {
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 10 + float32(i)*9, W: sw - 16 - float32(i)*5, H: 3}, line, 1.5)
	}
	pill := ui.Rect{X: r.X + sw + 8, Y: r.Y + r.H - 17, W: r.W - sw - 16, H: 10}
	p.Fill(pill, bar, 5)
	if kind == materialGlass {
		p.Stroke(pill, white.Alpha(0.55), 5, 1)
	}
}

// materialGroup presents presets for the materials Rhine actually uses.
func (a *app) materialGroup(k *settingsKit) {
	c, s := k.c, &a.settings
	slider := func(label, desc string, v *float64, on bool) {
		k.sub(label, desc, on, func() { a.settingSlider(c.Key(label), label, v, true, k.ink) })
	}
	k.group("材质", func() {
		k.block("材质 纯色 封面色 液态玻璃 玻璃 背景", func() {
			tint, dark := a.thumbTint(), a.pal.dark
			picked, ok := a.choiceCards(c, "material-cards", "材质", []string{"纯色", "封面色", "液态玻璃"}, s.material(), 3, func(i int) {
				ui.Box(c.Key("material")).Height(thumbHeight).Draw(func(p *ui.Painter, r ui.Rect) { materialThumb(p, r, i, tint, dark) })
			})
			if ok && picked != s.material() {
				s.HomeGlass = picked != materialFlat
				s.LiquidGlass, s.GlassPanels = picked == materialGlass, picked == materialGlass
				if s.GlassPanels {
					s.MenuPlain, s.DialogPlain, s.AnalysisPlain = false, false, false
				}
				a.leavePowerSaver()
				a.changed()
			}
		})
		open := a.settingsMaterialOpen
		k.row("自定义", "分别设置播放栏和弹窗；首页玻璃在「首页与侧栏」中设置", func() {
			if k.disclosure("material-custom", "自定义材质", open).Clicked() {
				a.settingsMaterialOpen = !open
				a.redraw()
			}
		})
		parts := func() {
			k.row("圆角悬浮播放栏", "关闭后贴合窗口底边", func() {
				floating := !s.BarDocked
				k.toggle("bar-floats", "切换圆角悬浮播放栏", &floating, false, func() { s.BarDocked = !floating })
			})
			places := [...]struct {
				label, note string
				place       glassLocation
			}{
				{"播放栏玻璃", "播放岛与贴底播放栏", glassBar},
				{"菜单与浮层玻璃", "包括头像菜单和下拉选项", glassMenu},
				{"对话框与设置玻璃", "包括设置、确认对话框和私信", glassDialog},
				{"分析页卡片玻璃", "播放页里的分析卡片", glassAnalysis},
			}
			labels := []string{"默认", "液态玻璃", "毛玻璃"}
			for _, item := range places {
				k.row(item.label, item.note, func() {
					k.choose(item.label, item.label, labels[s.glassChoice(item.place)], labels, func(i int) {
						if i == s.glassChoice(item.place) {
							return
						}
						s.setGlassChoice(item.place, i)
						if i != glassDefault && s.PowerSaver {
							s.PowerSaver, s.SaverBefore = false, nil
						}
						a.glassPreviewPlace = item.place
						a.changed()
					})
				})
			}
			k.row("暗色玻璃", "开启为 Rhine 暗色，关闭为 Cloudy 浅色玻璃", func() {
				dark := !s.LightGlass
				if ui.Switch(c.Key("dark-glass"), &dark).Label("切换暗色玻璃").Disabled(!s.LiquidGlass).Changed() {
					s.LightGlass = !dark
					a.changed()
				}
			})
			k.row("无视系统透明效果设置", "Windows 关闭透明效果时也按所选材质显示", func() {
				k.toggle("ignore-system-transparency", "无视系统透明效果设置", &s.IgnoreSystemTransparency, false, a.refreshGlassOpacity)
			})
			names := make([]string, len(places))
			refractive := false
			for i, item := range places {
				names[i] = item.label
				refractive = refractive || s.glassChoice(item.place) == glassLiquid
			}
			k.block("玻璃预览", func() { a.materialPreview(c, k, names) })
			slider("玻璃透明度", "浅色和深色模式独立保存", a.glassClearValue(true), refractive)
			slider("折射强度", "控制玻璃边缘弯折背后内容的程度", &s.GlassBend, refractive)
		}

		if k.probe || k.searching {
			parts()
		} else {
			drawer(c, "material-parts", open, parts)
		}
		a.pageImageRows(k)
		k.row("封面上的顶部遮罩", "为有背景封面的页面保留顶部渐隐遮罩", func() {
			k.toggle("top-veil", "封面上的顶部遮罩", &s.TopVeil, false, nil)
		})
		k.row("侧栏与搜索磨砂强度", "同时调节悬停展开的侧栏、搜索框和搜索下拉。向右更模糊、更不透。", func() {
			a.settingSlider(c.Key("sidebar-frost"), "调节侧栏与搜索磨砂强度", &s.SidebarFrost, true, k.ink)
		})
		k.row("省电模式", "一键关闭玻璃、封面旋转、微光和动态背景；再关一次恢复原样", func() {
			on := s.PowerSaver
			if settingSwitch(c.Key("power-saver"), &on).Label("省电模式").Changed() {
				a.setPowerSaver(on)
			}
		})
	})
}

func (a *app) settingsAppearancePage(k *settingsKit) {
	c, s := k.c, &a.settings
	if !k.probe && !k.searching {
		a.lookPicture(k)
	}
	a.settingsThemeGroup(k)
	a.materialGroup(k)
	k.group("动效", func() {
		k.row("界面动画", "精简时只保留淡入淡出", func() {
			modes := []string{"", "lite", "off"}
			i := 0
			for k, m := range modes {
				if m == s.Motion {
					i = k
				}
			}
			if a.segmented(c.Key("motion"), &i, "完整", "精简", "关闭") {
				s.Motion = modes[i]
				a.changed()
			}
		})
		k.row("无视系统动效设置", "系统关闭动画效果时，仍按上面的界面动画设置播放", func() {
			k.toggle("ignore-system-motion", "无视系统动效设置", &s.IgnoreSystemMotion, false, nil)
		})
		k.row("封面旋转", "播放时播放栏里的封面像黑胶一样转动", func() {
			k.toggle("bar-spin", "播放栏封面旋转", &s.BarSpin, false, a.leavePowerSaver)
		})
	})
	k.foot("精简时界面动画只保留淡入淡出。封面旋转是播放栏里的封面像黑胶一样转动。")
	k.group("文字", func() {
		a.fontRows(c, k)
	})
}

func (a *app) settingsHomePage(k *settingsKit) {
	s := &a.settings
	if !k.probe && !k.searching {
		k.lead("", func() { a.homePicture(k) })
	}
	a.headerNavSettings(k)
	a.homeSettings(k)
	const sidebarAllDesc = "开启后可在侧栏滚动浏览全部歌单和专辑。关闭时按窗口高度显示预览。"
	k.group("收藏侧栏", func() {
		k.row("侧栏歌单顺序", "手动排序时可在侧栏拖动歌单", func() {
			order := 0
			if s.SidebarPlaylistOrder == "manual" {
				order = 1
			}
			if a.segmented(k.c.Key("sidebar-playlist-order"), &order, "最近播放", "手动排序") {
				s.SidebarPlaylistOrder = []string{"", "manual"}[order]
				a.changed()
			}
		})
		k.row("列出全部歌单", sidebarAllDesc, func() {
			k.toggle("sidebar-all", "侧边栏列出全部歌单", &s.SidebarAll, false, nil)
		})
	})
	k.foot(sidebarAllDesc)
	a.sideWeatherSettings(k)
	k.group("侧栏导航动画", func() {
		k.row("悬停展开时的顶栏胶囊", "固定侧栏时总是完整合并；这里仅调整悬停展开", func() {
			mode := 0
			if s.SidebarHoverMerge {
				mode = 1
			}
			if a.segmented(k.c.Key("sidebar-hover-nav"), &mode, "淡入玻璃", "完整合并") {
				s.SidebarHoverMerge = mode == 1
				a.changed()
			}
		})
	})
	k.group("Rhine 首页", func() {
		k.row("每日推荐与雷达跟随播放封面取色", "开启后每日推荐卡片与雷达播放按钮随当前播放封面取色；关闭时保持原有配色", func() {
			k.toggle("daily-cover-color", "切换每日推荐与雷达跟随播放封面取色", &s.DailyCoverColor, false, nil)
		})
		k.row("首页玻璃与封面色背景", "首页卡片透明质感与柔和封面色背景；与播放栏独立控制", func() {
			k.toggle("home-glass", "首页玻璃与封面色背景", &s.HomeGlass, false, a.leavePowerSaver)
		})
	})
	k.navDisclosure("side", "侧边栏", "独立调整个人收藏侧栏的入口与分组", "侧边栏内容 下载歌曲 最近播放 排行榜 本地音乐 音乐云盘 我的歌单 收藏的歌单 我的专辑 默认收起", &a.sideEdit, func() {
		ui.Box(k.c.Key("side-manager")).Padding(0, 16, 12, 16).Children(func() { a.sideManager(k.c, k.ink) })
	})
}

func (a *app) sideWeatherSettings(k *settingsKit) {
	const desc = "在展开的侧栏底部显示天气。"
	settings := &a.settings
	wx := &a.collectionSide.weather
	if wx.draftSource != settings.SidebarWeatherCity {
		wx.draft, wx.draftSource = settings.SidebarWeatherCity, settings.SidebarWeatherCity
	}
	k.group("侧栏天气", func() {
		k.row("侧栏显示天气", desc, func() {
			k.toggle("sidebar-weather-toggle", "切换侧栏显示天气", &settings.SidebarWeather, false, func() {
				if !settings.SidebarWeather {
					a.collectionSide.weather.stop()
				}
			})
		})
		k.sub("按 IP 自动识别城市", "根据公网 IP 粗略定位。关闭后使用手动设置的城市。", settings.SidebarWeather, func() {
			k.toggle("sidebar-weather-auto-ip", "切换按 IP 自动识别城市", &settings.SidebarWeatherAutoIP, !settings.SidebarWeather, wx.stop)
		})
		if !settings.SidebarWeatherAutoIP && (settings.SidebarWeather || k.searching) {
			help := "城市可填「福州」或「福州市」。\n省份需搭配地名，区县示例「闽侯县，福建省」。\n乡镇、街道请填所属区县。"
			notice := weatherCityInputNotice(wx.draft)
			if notice != "" {
				help = notice
			}
			k.rowOf(settingRow{label: "天气城市", desc: help, sub: true, keep: true, warn: notice != ""}, func() {
				c := k.c
				ui.Row(c.Key("sidebar-weather-city-controls")).AlignItems(ui.Center).Gap(8).Children(func() {
					input := ui.TextInput(c.Key("sidebar-weather-city"), &wx.draft).Width(155).Height(32).
						FontSize(12).Placeholder("例如：福州").Label("输入天气城市")
					city := strings.TrimSpace(wx.draft)
					canSave := settings.SidebarWeather && city != settings.SidebarWeatherCity && weatherCityInputNotice(city) == ""
					save := k.button("save-weather-city", "保存城市", nil, !canSave, false)
					if (input.Submitted() || save.Clicked()) && canSave {
						settings.SidebarWeatherCity, wx.draftSource, wx.draft = city, city, city
						wx.stop()
						a.changed()
					}
				})
			})
		}
		k.sub("天气来源", "温度取整，天气现象归入五类。", settings.SidebarWeather, func() {
			ui.Row(k.c.Key("sidebar-weather-sources")).Gap(8).Children(func() {
				if k.button("nmc", "中央气象台", nil, false, false).Clicked() {
					_ = openURL("https://www.nmc.cn/")
				}
				if k.button("open-meteo", "Open-Meteo", nil, false, false).Clicked() {
					_ = openURL("https://open-meteo.com/en/licence")
				}
			})
		})
	})
	k.foot(desc)
}

func (k *settingsKit) navDisclosure(key, label, desc, search string, open *bool, body func()) {
	if !k.match(label, desc, search) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c := k.c
	ui.Column(c.Key(key)).Margin(18, 0, 0, 0).Children(func() {
		k.card(func() {
			b := ui.ButtonBase(c.Key("disclosure")).Role(ui.RoleDisclosure).Label(label).Expanded(*open).
				Height(58).PaddingX(20).Gap(14).AlignItems(ui.Center).Justify(ui.Start).Radius(14)
			if b.Hovered() {
				b.Background(k.ink.hover)
			}
			b.Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, label).FontSize(14).FontWeight(600)
					ui.Text(c, desc).FontSize(12).TextColor(k.ink.muted).SingleLine()
				})
				ui.Icon(c, iconDown).Size(15, 15).Rotate(-90 * (1 - b2f(*open))).TextColor(k.ink.muted)
			})
			if b.Clicked() {
				*open = !*open
				k.a.headerDrag, k.a.sideSort = headerDrag{}, sideSort{}
			}
			if *open {
				query := k.query
				k.query = ""
				body()
				k.query = query
			}
		})
	})
}

// disclosure is the arrow at the end of a row that opens what is under
// it: pointing at it while closed, and down once open.
func (k *settingsKit) disclosure(key, label string, open bool) ui.Element {
	c := k.c
	b := ui.ButtonBase(c.Key(key)).Size(30, 30).Radius(999).Center().Shrink(0).FocusRing(false).Role(ui.RoleDisclosure).Label(label)
	b.Expanded(open)
	bg := ui.Color{}
	if b.Hovered() {
		bg = k.ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		ui.Icon(c, iconDown).Size(15, 15).TextColor(k.ink.muted).Rotate(b.AnimateTo("turn", -90*(1-b2f(open)), motionFast))
	})
	return b
}

// npPreview is Now Playing in small, at the head of its settings: its
// backdrop, alive, and a few lines of lyrics set as the settings say.
type npPreview struct {
	top         float32
	placed      bool
	canvas      *ui.Canvas
	start       time.Time
	at          time.Time
	w, h        int
	style       string
	tint        ui.Color
	fog, moving bool
	tune        latentTune // 隐现 as set out, which it shows as it changes
}

// previewDrops are drops as music lets them fall, one after another,
// for a picture that moves, at drift seconds.
func previewDrops(drift float32) []float32 {
	const every = 3.4
	out := make([]float32, 4*sceneDrops)
	for i := range 4 {
		phase := float32(i) * every / 4
		n := float32(math.Floor(float64((drift - phase) / every)))
		x := 0.12 + 0.76*float32(math.Mod(float64(0.37*float32(i)+0.618*n+0.2), 1))
		y := 0.1 + 0.8*float32(math.Mod(float64(0.29*float32(i)+0.414*n+0.5), 1))
		out[4*i], out[4*i+1], out[4*i+2], out[4*i+3] = x, y, n*every+phase, 0.9
	}
	return out
}

// nowPlayingPreview shows Now Playing in small: what the settings under
// it change, as they change it.
func (a *app) nowPlayingPreview(c *ui.Context, pinned bool) {
	s := &a.settings
	pv := &a.settingsPreview
	still := c.Preferences().ReduceMotion || s.Motion == "off" || a.win != nil && !a.win.IsFocused()
	cover := a.thumbTint()
	style := s.FogStyle
	tint := cover
	if s.Fog {
		tint = s.tintOf(backdropSceneOf(style).id, cover)
	}
	fog := s.Fog
	scene := backdropSceneOf(style)
	var tune latentTune
	if scene.latent {
		tune = s.latentTune()
	}
	box := ui.Box(c.Key("np-preview")).Height(previewHeight).Radius(20).Background(a.pal.bg).Label("播放页预览")
	if !pinned {
		box.Margin(18, 0, 0, 0)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !pinned {
			a.placePreview(r)
		}
		w, h := int(r.W/2), int(r.H/2)
		if fog && scene.latent {
			w, h = int(r.W*p.Scale()), int(r.H*p.Scale())
		}
		if w < 2 || h < 2 {
			return
		}
		if pv.canvas == nil || pv.w != w || pv.h != h {
			pv.canvas, pv.w, pv.h = ui.NewCanvas(w, h), w, h
			pv.at = time.Time{}
		}
		now := p.Now()
		if pv.start.IsZero() {
			pv.start = now
		}
		drift := float32(now.Sub(pv.start).Seconds())
		moving := fog && !still && p.Accelerated()
		if !moving {
			drift = 6.4
		}
		if pv.at.IsZero() || pv.tint != tint || pv.style != style || pv.fog != fog || pv.moving != moving || pv.tune != tune || moving && now.Sub(pv.at) >= backdropFrame-2*time.Millisecond {
			pv.at, pv.tint, pv.style, pv.fog, pv.moving, pv.tune = now, tint, style, fog, moving, tune
			pv.canvas.Draw(p, func(cp *ui.Painter) {
				b := ui.Rect{W: float32(w), H: float32(h)}
				if !fog {
					drawBackdrop(cp, b, nil, tint)
					return
				}
				if scene.latent {
					drawLatent(cp, b, tint, latentPicture(drift, 0.3, tune))
					return
				}
				var drops []float32
				if backdropSceneOf(style).drops {
					drops = previewDrops(drift)
				}
				drawSceneDrops(cp, b, style, tint, drift, 0.3, drops, nil, nil)
				drawSceneOver(cp, b, style, tint, drift, 0.3, 1, drops, nil)
			})
		}
		p.Clip(r, 20, func() { p.ImageRegion(pv.canvas.Bitmap(), ui.Rect{}, r, ui.ImageOptions{}) })
		if moving {
			p.After(backdropFrame)
		}
	})
	glow := float32(0)
	if s.NpLight {
		glow = float32(0.35 + 0.65*s.GlowLevel)
	}
	scale := float32(s.LyricScale)
	if scale <= 0 {
		scale = 1
	}
	box.Children(func() {
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, 36).Gap(32).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(132).Shrink(0).Gap(10).Children(func() {
				ui.Box(c).Size(104, 104).Radius(14).Background(cover.Mix(white, 0.3)).Center().
					Shadow(0, 10, 24, 0, ui.RGBA(0, 0, 0, 0.35)).Children(func() {
					ui.Icon(c, iconSparkles).Size(30, 30).TextColor(white.Alpha(0.85))
				})
				// The bar: with the glow, and the smoke's point of light.
				smoke := s.Smoke
				ui.Box(c).Height(12).Draw(func(p *ui.Painter, r ui.Rect) {
					y := r.Y + r.H/2
					p.Fill(ui.Rect{X: r.X, Y: y - 1.5, W: r.W, H: 3}, white.Alpha(0.22), 1.5)
					fill := ui.Rect{X: r.X, Y: y - 1.5, W: r.W * 0.42, H: 3}
					if glow > 0 {
						p.Shadow(fill, 1.5, 0, 0, 3+6*glow, 0, white.Alpha(0.55*glow))
					}
					p.Fill(fill, white, 1.5)
					d := float32(7)
					if smoke {
						d = 9
						tail := ui.Rect{X: fill.X + fill.W - 26, Y: y - 2, W: 26, H: 4}
						p.Shadow(tail, 2, 0, 0, 12, 0, white.Alpha(0.35))
					}
					dot := ui.Rect{X: fill.X + fill.W - d/2, Y: y - d/2, W: d, H: d}
					if smoke {
						p.Shadow(dot, d/2, 0, 0, 9, 1, white.Alpha(0.75))
					}
					p.Fill(dot, white, d/2)
				})
			})
			lines := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).AlignItems(ui.Start)
			if s.LyricPerspective {
				lines.TransformOrigin(0, 0.5).RotateY(-19 * float32(s.LyricTilt)).Perspective(700)
			}
			lines.Children(func() {
				for i, text := range []string{"更早的一句歌词", "上一句歌词", "正在唱的这一句歌词", "下一句歌词", "再下一句歌词"} {
					d := float32(i - 2)
					if d < 0 {
						d = -d
					}
					size, weight, alpha := 13*scale, 500, 0.62-0.26*(d-1)
					if d == 0 {
						size, weight, alpha = 17*scale, 700, 1
					}
					line := ui.Text(c.Key(i), text).FontSize(size).FontWeight(weight).TextColor(white.Alpha(alpha)).SingleLine()
					blur := float32(0)
					if d > 0 && (s.LyricBlur || s.LyricPerspective) {
						blur = d * float32(0.6+2.4*s.LyricBlurLevel)
					}
					line.Blur(line.AnimateTo("blur", blur, ui.Animation{Duration: 220 * time.Millisecond}))
				}
			})
		})
	})
}

// opens is a row, label over desc, that opens what is under it: all of it a
// button called name, its chevron at the end turning down as it opens.
func (k *settingsKit) opens(key, name, label, desc string, open bool, toggle func()) {
	o := &rowOpens{key: key, name: name, open: open, toggle: toggle}
	k.rowOf(settingRow{label: label, desc: desc, opens: o}, func() {
		c := k.c
		bg := ui.Color{}
		if o.hovered {
			bg = k.ink.hover
		}
		chevron := ui.Box(c.Key(key+"-chevron")).Size(30, 30).Radius(999).Center().Shrink(0)
		chevron.Background(chevron.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
		chevron.Children(func() {
			ui.Icon(c, iconDown).Size(15, 15).TextColor(k.ink.muted).Rotate(chevron.AnimateTo("turn", -90*(1-b2f(open)), ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}))
		})
	})
}

// rowOpening is a settings row, a button if it opens what is under it,
// lit as the pointer is over it, and more as it is pressed.
func (k *settingsKit) rowOpening(o *rowOpens) ui.Element {
	if o == nil {
		return ui.Row(k.c)
	}
	row := ui.Row(k.c.Key(o.key)).Role(ui.RoleDisclosure).Label(o.name).Expanded(o.open).FocusRing(false)
	o.hovered, o.at = row.Hovered(), row.Bounds()
	if row.Clicked() {
		o.toggle()
	}
	lit := ui.Color{}
	switch {
	case row.Pressed():
		lit = k.ink.press
	case row.Hovered():
		lit = k.ink.hover
	}
	o.lit = row.AnimateColor("lit", lit, ui.Animation{Duration: 120 * time.Millisecond})
	return row
}

func rowLit(p *ui.Painter, b ui.Rect, o *rowOpens) {
	if o != nil && o.lit.A > 0 {
		p.Fill(ui.Rect{X: b.X + 6, Y: b.Y + 3, W: b.W - 12, H: b.H - 6}, o.lit, 14)
	}
}

// latentSettings set 隐现 out, under its card while it is the backdrop
// (on): a row that opens what it sets, each slider at its middle Folia's
// own. Values kept from before it opened (when it was a switch, turned off)
// go back to Folia's as it is first opened.
func (a *app) latentSettings(k *settingsKit, on bool) {
	c, s := k.c, &a.settings
	if !on && !k.searching {
		return
	}
	if s.Latent == nil {
		d := defaultLatentTune()
		s.Latent = &d
	}
	t := s.Latent
	open := a.settingsLatentOpen
	k.opens("latent-custom", "自定义隐现", "自定义隐现", "图层、像素、流速和网格", open, func() {
		a.settingsLatentOpen = !open
		a.redraw()
	})
	if k.probe || k.searching {
		a.latentRows(k, t, on)
	} else {
		drawer(c, "latent-parts", open, func() { a.latentRows(k, t, on) })
	}
}

// latentRows are the rows latentSettings opens, which set t.
func (a *app) latentRows(k *settingsKit, t *latentTune, shown bool) {
	c, s := k.c, &a.settings
	if !s.LatentTuned {
		*t = defaultLatentTune()
		s.LatentTuned = true
	}
	grain, mesh := t.Layers != 2, t.Layers != 1
	const mid = "。滑块在中间（50%）是默认值"
	// A layer not shown keeps its rows, dimmed.
	slider := func(key, label, desc string, v *float64, lit bool) {
		k.sub(label, desc+mid, shown, func() { a.settingSlider(c.Key("latent-"+key), label, v, lit, k.ink) })
	}
	k.sub("图层", "叠加是像素光带以柔光叠在流动的网格上；也可以只看其中一层", shown, func() {
		labels := []string{"叠加", "只像素", "只网格"}
		k.choose("latent-layers", "图层", labels[min(max(t.Layers, 0), len(labels)-1)], labels, func(i int) {
			t.Layers = i
			a.changed()
		})
	})
	slider("over", "底色遮罩", "盖在最上面的一层底色，越大画面越暗、歌词越清楚", &t.Over, true)
	slider("px", "像素大小", "每个像素方格的大小", &t.Px, grain)
	slider("opacity", "像素浓度", "像素光带有多浓", &t.Opacity, grain)
	k.sub("像素随低音变小", "Folia 的做法：低音越重像素越小，鼓点时整片像素会跟着跳动", shown, func() {
		k.toggle("latent-bass-px", "像素随低音变小", &t.BassPx, !grain, nil)
	})
	k.sub("对齐整像素", "像素方格对齐屏幕的像素，缩放 125%、150% 时不出现一宽一窄的条纹", shown, func() {
		snap := !t.Loose
		k.toggle("latent-snap", "对齐整像素", &snap, !grain, func() { t.Loose = !snap })
	})
	slider("grain-speed", "光带流速", "安静时像素光带流动的速度", &t.GrainSpeed, grain)
	slider("grain-beat", "光带随乐加速", "鼓点时像素光带最快流多快", &t.GrainBeat, grain)
	slider("mesh-speed", "网格流速", "安静时网格颜色流动的速度", &t.MeshSpeed, mesh)
	slider("mesh-beat", "网格随乐加速", "鼓点时网格颜色最快流多快", &t.MeshBeat, mesh)
	slider("distortion", "扭曲", "网格颜色被拉扯、弯曲的程度", &t.Distortion, mesh)
	slider("swirl", "旋涡", "网格绕中心旋转的程度", &t.Swirl, mesh)
	k.sub("恢复默认", "隐现的参数都回到默认值", shown, func() {
		if k.button("latent-reset", "恢复", nil, *t == defaultLatentTune(), false).Clicked() {
			*t = defaultLatentTune()
			a.changed()
		}
	})
}

// previewHeight is the height of Now Playing in small.
const previewHeight = 196

// placePreview notes where the preview, at r, stands in its page.
func (a *app) placePreview(r ui.Rect) {
	pv := &a.settingsPreview
	pv.top = r.Y - a.settingsViewTop + a.settingsScroll[settingsNowPlaying].Y
	pv.placed = true
}

func (a *app) previewPinned() bool {
	pv := &a.settingsPreview
	return a.settingsTab == settingsNowPlaying && strings.TrimSpace(a.settingsQuery) == "" &&
		a.settings.Fog && backdropSceneOf(a.settings.FogStyle).latent && a.settingsLatentOpen &&
		pv.placed && a.settingsScroll[settingsNowPlaying].Y > pv.top
}
