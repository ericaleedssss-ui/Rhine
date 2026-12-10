package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

type islandSheet uint8

const (
	islandNoSheet islandSheet = iota
	islandSettingsSheet
	islandOutputSheet
)

func (n *notch) setIslandPinOpen(on bool) {
	n.a.settings.NotchPinOpen = on
	if on {
		n.open = true
	}
	n.a.changed()
}

func (n *notch) showIslandSheet(sheet islandSheet) {
	if n.a.quitting || n.sheet == sheet {
		return
	}
	prev := n.sheet
	n.sheet = sheet
	n.wakeAt = time.Time{}
	n.lastInside = time.Now()
	if n.win != nil {
		if n.dock.slot.parent != 0 {
			// Switching between already-open sheets must not restart the dock bloom.
			if n.dock.parent != 0 || n.dock.collapsing || prev == islandNoSheet && !n.open {
				if !n.beginDockExpand() {
					n.sheet = prev
					return
				}
			}
			n.win.Invalidate()
		} else {
			n.placeIsland(n.islandDisplay)
			n.win.Invalidate()
		}
		n.poll()
	}
}

func (n *notch) toggleIslandOutputs() {
	if n.sheet == islandOutputSheet {
		n.closeIslandOutputs()
		return
	}
	n.outputDevices = n.a.outputs()
	n.showIslandSheet(islandOutputSheet)
}

func (n *notch) closeIslandOutputs() {
	if n.sheet == islandNoSheet {
		return
	}
	n.flushIslandOptics()
	n.sheet = islandNoSheet
	if n.a.settings.NotchPinOpen {
		n.open = true
	}
	n.dock.request = 0
	n.outputDevices = nil
	n.lastInside = time.Now()
	// If opened from the compact floating island, show that capsule before hiding.
	n.hideAt = n.lastInside.Add(islandMorph)
	if n.win != nil && !n.a.quitting {
		if n.dock.slot.parent != 0 {
			if n.open {
				n.win.Invalidate()
			} else {
				n.beginDockCollapse()
			}
		} else if n.returnMove == nil {
			n.placeIsland(n.islandDisplay)
			n.win.Invalidate()
		}
	}
}

func (n *notch) islandPill(c *ui.Context, label string, w, h float32, selected bool) ui.Element {
	ink := n.islandInk()
	e := ui.ButtonBase(c).Size(w, h).Radius(min(h/2, 10)).Center().FocusRing(false).Label(label)
	alpha := float32(.09)
	if e.Hovered() {
		alpha = .17
	}
	if selected {
		alpha = .24
	}
	e.Background(ink.text.Alpha(alpha))
	return e
}

func (n *notch) islandSegButton(c *ui.Context, label string, w float32, selected bool) ui.Element {
	ink := n.islandInk()
	e := ui.ButtonBase(c).Size(w, 24).Radius(7).Center().FocusRing(false).Label(label)
	switch {
	case selected && ink.dark:
		e.Background(white.Alpha(.22))
	case selected:
		e.Background(white.Alpha(.88))
	case e.Hovered():
		e.Background(ink.text.Alpha(.10))
	}
	return e
}

func (n *notch) islandSheetTitle(c *ui.Context, title, hint, back string, ink palette) {
	ui.Row(c).Height(26).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, title).Shrink(0).SingleLine().FontSize(14).FontWeight(650)
		ui.Text(c, hint).Grow(1).Shrink(1).MinWidth(0).SingleLine().FontSize(11).TextColor(ink.text.Alpha(.60))
		b := n.islandPill(c.Key("back"), back, 54, 26, false).Radius(13)
		b.Children(func() { ui.Text(c, back).FontSize(12).FontWeight(600) })
		if b.Clicked() {
			n.closeIslandOutputs()
		}
	})
}

func (n *notch) islandSheetRow(c *ui.Context, label, hint string, ink palette, controls func()) {
	ui.Row(c).FillWidth().Height(36).Padding(0, 10).Gap(7).Radius(12).Background(ink.text.Alpha(.075)).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, label).FontSize(12).SingleLine().TextColor(ink.text.Alpha(.92))
			if hint != "" {
				ui.Text(c, hint).FontSize(10).SingleLine().TextColor(ink.text.Alpha(.59))
			}
		})
		controls()
	})
}

func (n *notch) islandSheetSegments(c *ui.Context, ink palette, labels []string, width float32, selected int, choose func(int)) {
	ui.Row(c).Shrink(0).Padding(2).Gap(2).Radius(9).Background(ink.text.Alpha(.09)).Children(func() {
		for i, label := range labels {
			on := selected == i
			b := n.islandSegButton(c.Key(label), label, width, on)
			weight, alpha := 400, float32(.74)
			if on {
				weight, alpha = 600, 1
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(11).SingleLine().FontWeight(weight).TextColor(ink.text.Alpha(alpha))
			})
			if b.Clicked() && !on {
				choose(i)
			}
		}
	})
}

func (n *notch) islandOpticsSlider(c *ui.Context, label string, ink palette, value float64, change func(float64)) {
	ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		s := ui.SliderBase(c.Key("slider"), &value, 0, 1).Size(105, 24).Step(.01).FocusRing(false).Label("调节" + label).Cursor(ui.CursorPointer)
		if s.Changed() {
			change(value)
			n.opticsDirty = label
			n.a.redraw()
		}
		if n.opticsDirty == label && !s.Pressed() {
			n.flushIslandOptics()
		}
		at := clamp01(float32(value))
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			track := ui.Rect{X: r.X + 2, Y: r.Y + (r.H-4)/2, W: r.W - 4, H: 4}
			p.Fill(track, ink.text.Alpha(.17), 2)
			track.W *= at
			if track.W > 0 {
				p.Fill(track, islandAccent, 2)
			}
			p.Fill(ui.Rect{X: r.X + (r.W-12)*at, Y: r.Y + (r.H-12)/2, W: 12, H: 12}, white, 6)
		})
		ui.Text(c, fmt.Sprintf("%.0f%%", value*100)).Width(29).TextAlign(ui.End).FontSize(10.5).FontFeatures("tnum").TextColor(ink.text.Alpha(.73))
	})
}

func (n *notch) flushIslandOptics() {
	if n.opticsDirty == "" {
		return
	}
	n.opticsDirty = ""
	if err := n.a.settings.save(); err != nil {
		n.a.toast = "设置保存失败：" + err.Error()
	}
}

// The two sliders share the original settings fields with Appearance → Material.
func (n *notch) islandAdjustView(c *ui.Context) {
	a, ink := n.a, n.islandInk()
	hint := "右键拖动定位 · 拖入任务栏停靠 · 中键归位 · Shift 常驻"
	if n.dock.noGap {
		hint = "任务栏没有可用空位，可试试右键拖入另一处"
	}
	ui.Column(c).Fill().Padding(12, 18, 11, 18).Justify(ui.SpaceBetween).TextColor(ink.text).Children(func() {
		n.islandSheetTitle(c, "迷你模式设置", hint, "完成", ink)
		ui.Row(c.Key("settings-grid")).FillWidth().Gap(9).Children(func() {
			ui.Column(c.Key("geometry")).Width(230).Shrink(0).Gap(7).Children(func() {
				n.islandSheetRow(c.Key("scale"), "岛体缩放", "", ink, func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						percent := int(math.Round(n.islandScale() * 100))
						for _, step := range []struct {
							symbol, label string
							amount        int
						}{{"−", "缩小迷你模式", -5}, {"+", "放大迷你模式", 5}} {
							if step.amount > 0 {
								ui.Text(c, fmt.Sprintf("%d%%", percent)).Width(42).FontFeatures("tnum").TextAlign(ui.Center).FontSize(12.5).FontWeight(600)
							}
							next := max(int(islandMinScale*100), min(int(islandMaxScale*100), percent+step.amount))
							e := n.islandPill(c.Key(step.label), step.label, 26, 24, false).Radius(8).Disabled(next == percent)
							e.Children(func() { ui.Text(c, step.symbol).FontSize(14.5) })
							if e.Clicked() {
								n.setIslandScale(float64(next) / 100)
							}
						}
						b := n.islandPill(c.Key("scale-reset"), "恢复默认尺寸", 44, 24, false).Radius(12)
						b.Children(func() { ui.Text(c, "重置").FontSize(12).FontWeight(600) })
						if b.Clicked() {
							n.setIslandScale(1)
						}
					})
				})
				n.islandSheetRow(c.Key("width"), "岛体宽度", "", ink, func() {
					n.islandSheetSegments(c, ink, islandWidths[:], 36, n.islandWidthPreset(), func(i int) { n.setIslandWidth(islandWidths[i]) })
				})
				n.islandSheetRow(c.Key("hold"), "固定展开", "移开不自动收起", ink, func() {
					on := a.settings.NotchPinOpen
					b := ui.SwitchBase(c.Key("pin"), &on).Label("切换固定展开").Size(34, 18).Radius(9).FocusRing(false)
					pos := b.AnimateTo("thumb", b2f(on), ui.Animation{Duration: 130 * time.Millisecond})
					b.Background(ink.text.Alpha(.18).Mix(islandAccent, pos)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(ui.Rect{X: r.X + 2 + pos*(r.W-r.H), Y: r.Y + 2, W: r.H - 4, H: r.H - 4}, white, (r.H-4)/2)
					})
					if b.Changed() {
						n.setIslandPinOpen(on)
					}
				})
			})
			ui.Column(c.Key("material")).Grow(1).MinWidth(0).Gap(7).Children(func() {
				n.islandSheetRow(c.Key("tone"), "玻璃外观", "", ink, func() {
					modes := [...]string{"dark", "light", "clear"}
					selected := 0
					for i, mode := range modes {
						if mode == a.settings.islandGlassMode() {
							selected = i
						}
					}
					n.islandSheetSegments(c, ink, []string{"暗色玻璃", "亮色玻璃", "透明"}, 53, selected, func(i int) {
						a.settings.NotchGlassMode, a.settings.NotchLightGlass = modes[i], i == 1
						a.changed()
					})
				})
				n.islandSheetRow(c.Key("clear"), "玻璃透明度", "", ink, func() {
					n.islandOpticsSlider(c, "玻璃透明度", ink, *a.glassClearFor(ink.dark, false), func(v float64) { *a.glassClearFor(ink.dark, true) = v })
				})
				n.islandSheetRow(c.Key("bend"), "折射强度", "", ink, func() {
					n.islandOpticsSlider(c, "折射强度", ink, a.settings.GlassBend, func(v float64) { a.settings.GlassBend = v })
				})
			})
		})
		ui.Row(c).Height(32).Gap(8).Children(func() {
			dockLabel := "停靠任务栏"
			if n.dock.slot.parent != 0 {
				dockLabel = "移出任务栏"
			} else if n.dock.request != 0 {
				dockLabel = "正在查找空位…"
			}
			for i, label := range []string{dockLabel, "恢复默认位置", "关闭迷你模式"} {
				danger := i == 2
				b := ui.ButtonBase(c.Key(fmt.Sprint(i))).Grow(1).Height(32).Radius(12).Center().FocusRing(false).Label(label).Disabled(i == 0 && n.dock.request != 0)
				bg := ink.text.Alpha(.08)
				textCol := ink.text.Alpha(.90)
				if danger {
					textCol = islandAccent
					if b.Hovered() {
						bg = islandAccent.Alpha(.20)
					}
				} else if b.Hovered() {
					bg = ink.text.Alpha(.16)
				}
				b.Background(bg)
				b.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(textCol).SingleLine() })
				if !b.Clicked() {
					continue
				}
				switch i {
				case 0:
					if n.dock.slot.parent != 0 {
						n.returnIsland(c.Now())
					} else {
						n.requestIslandDock()
					}
				case 1:
					n.resetIslandPosition(c.Now())
				case 2:
					n.flushIslandOptics()
					if n.a.mini.active {
						n.a.closeMini()
					} else {
						n.a.setNotchEnabled(false)
					}
				}
			}
		})
	})
}

const islandOutputCardW = (islandOpenW - 2*cinemaPadX - 8) / 2

var (
	islandOutputSystem  = strokeIcon(`<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8m-4-4v4"/>`)
	islandOutputDAC     = strokeIcon(`<rect x="3" y="6" width="18" height="12" rx="2"/><circle cx="8" cy="12" r="2"/><path d="M14 10h4m-4 4h4"/>`)
	islandOutputSpeaker = strokeIcon(`<rect x="5" y="2" width="14" height="20" rx="2"/><circle cx="12" cy="14" r="4"/><path d="M12 6h.01"/>`)
)

func (n *notch) islandOutputView(c *ui.Context) {
	ink := n.islandInk()
	devices := n.outputDevices
	defaultDevice := audio.Output{Name: "跟随系统默认"}
	current := defaultDevice.Name
	for _, device := range devices {
		if n.a.settings.OutputDevice != "" && n.a.settings.OutputDevice == device.ID {
			current = device.Name
			break
		}
	}
	ui.Column(c).Fill().Padding(12, 18, 11, 18).Gap(8).TextColor(ink.text).Children(func() {
		n.islandSheetTitle(c, "音频输出设备", "当前："+current, "返回", ink)
		ui.Box(c).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
			ui.Scroll(c.Key("output-list")).FillWidth().Height(float32(min(2, (len(devices)+2)/2)*68 - 8)).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					for i := 0; i <= len(devices); i += 2 {
						ui.Row(c.Key(i)).FillWidth().Gap(8).Children(func() {
							for j := i; j < i+2; j++ {
								if j > len(devices) {
									break
								}
								if j == 0 {
									n.islandOutputCard(c.Key("default"), ink, defaultDevice)
								} else {
									n.islandOutputCard(c.Key(devices[j-1].ID), ink, devices[j-1])
								}
							}
						})
					}
				})
			})
		})
		ui.Text(c, "切换后即时生效 · 支持 Windows 系统音频与 WASAPI 输出").Height(15).FillWidth().TextAlign(ui.Center).FontSize(11).TextColor(ink.text.Alpha(.55))
	})
}

func (n *notch) islandOutputCard(c *ui.Context, ink palette, device audio.Output) {
	a := n.a
	selected := a.settings.OutputDevice == device.ID
	icon, hint := islandOutputSpeaker, "WASAPI 输出设备"
	name := strings.ToLower(device.Name)
	switch {
	case device.ID == "":
		icon, hint = islandOutputSystem, "随 Windows 默认设备切换"
	case strings.Contains(name, "耳机") || strings.Contains(name, "headphone") || strings.Contains(name, "headset") || strings.Contains(name, "airpods"):
		icon, hint = iconHeadphones, "耳机 · WASAPI 输出"
	case strings.Contains(name, "dac") || strings.Contains(name, "topping"):
		icon, hint = islandOutputDAC, "音频接口 · WASAPI 输出"
	}
	if device.ID != "" && device.Default {
		hint = "当前 Windows 默认输出设备"
	}
	row := ui.ButtonBase(c).Size(islandOutputCardW, 60).Shrink(0).Padding(0, 13).Gap(10).Radius(14).
		AlignItems(ui.Center).Label(device.Name).Selected(selected).FocusRing(false).Cursor(ui.CursorPointer)
	bg, iconBG, iconInk := ink.text.Alpha(.08), ink.text.Alpha(.09), ink.text
	if row.Hovered() || row.FocusVisible() {
		bg = ink.text.Alpha(.14)
	}
	if selected {
		bg, iconBG, iconInk = ink.text.Alpha(.16), islandAccent.Alpha(.20), islandAccent
		row.Border(1, islandAccent.Alpha(.42))
	}
	row.Background(bg).InsetShadow(0, 1, 0, 0, white.Alpha(.09)).Children(func() {
		ui.Box(c).Size(32, 32).Shrink(0).Radius(10).Background(iconBG).Center().Children(func() {
			ui.Icon(c, icon).Size(16, 16).TextColor(iconInk)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, device.Name).FontSize(12.5).FontWeight(600).SingleLine()
			ui.Text(c, hint).FontSize(10.5).TextColor(ink.text.Alpha(.65)).SingleLine()
		})
		if selected {
			ui.Box(c).Size(20, 20).Shrink(0).Radius(10).Background(islandAccent).Center().Children(func() {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(white)
			})
		}
	})
	if row.Clicked() {
		n.closeIslandOutputs()
		if !selected {
			a.settings.OutputDevice = device.ID
			a.applyOutput()
			a.changed()
		}
	}
}
