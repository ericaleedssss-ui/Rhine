package app

import (
	"fmt"
	"math"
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
			if !n.beginDockExpand() {
				n.sheet = prev
				return
			}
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
	n.sheet = islandNoSheet
	n.dock.request = 0
	n.outputDevices = nil
	n.lastInside = time.Now()
	// If opened from the compact floating island, show that capsule before hiding.
	n.hideAt = n.lastInside.Add(islandMorph)
	if n.win != nil && !n.a.quitting {
		if n.dock.slot.parent != 0 {
			if n.open {
				n.beginDockExpand()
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

func (n *notch) islandSheetTitle(c *ui.Context, title, back string) {
	ui.Row(c).Height(28).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Grow(1).FontSize(14.5).FontWeight(650)
		b := n.islandPill(c.Key("back"), back, 54, 26, false).Radius(13)
		b.Children(func() { ui.Text(c, back).FontSize(12).FontWeight(600) })
		if b.Clicked() {
			n.closeIslandOutputs()
		}
	})
}

func (n *notch) islandSheetRow(c *ui.Context, label string, controls func()) {
	ink := n.islandInk()
	bg := ink.text.Alpha(.07)
	if !ink.dark {
		bg = ink.text.Alpha(.06)
	}
	ui.Row(c).Height(36).Padding(0, 12).Gap(8).Radius(13).Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Grow(1).FontSize(12.5).TextColor(ink.text.Alpha(.88))
		controls()
	})
}

func (n *notch) islandAdjustView(c *ui.Context) {
	ink := n.islandInk()
	segTrack := ui.RGBA(0, 0, 0, .20)
	if !ink.dark {
		segTrack = ink.text.Alpha(.08)
	}
	ui.Column(c).Fill().Padding(16, 20, 14, 20).Gap(9).TextColor(ink.text).Children(func() {
		n.islandSheetTitle(c, "灵动岛设置", "完成")
		n.islandSheetRow(c, "岛体缩放", func() {
			percent := int(math.Round(n.islandScale() * 100))
			for _, step := range []struct {
				symbol, label string
				amount        int
			}{{"−", "缩小灵动岛", -5}, {"+", "放大灵动岛", 5}} {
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
		n.islandSheetRow(c, "岛体宽度", func() {
			ui.Row(c).Padding(2).Gap(3).Radius(9).Background(segTrack).Children(func() {
				for i, label := range islandWidths {
					selected := n.islandWidthPreset() == i
					b := n.islandSegButton(c.Key(label), label, 50, selected)
					weight, alpha := 400, float32(.68)
					if selected {
						weight, alpha = 600, 1
					}
					b.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(ink.text.Alpha(alpha)) })
					if b.Clicked() {
						n.setIslandWidth(label)
					}
				}
			})
		})
		n.islandSheetRow(c, "玻璃外观", func() {
			ui.Row(c).Padding(2).Gap(3).Radius(9).Background(segTrack).Children(func() {
				for i, label := range []string{"暗色玻璃", "亮色玻璃"} {
					light := i == 1
					selected := n.a.settings.NotchLightGlass == light
					b := n.islandSegButton(c.Key(label), label, 68, selected)
					weight, alpha := 400, float32(.68)
					if selected {
						weight, alpha = 600, 1
					}
					b.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(ink.text.Alpha(alpha)) })
					if b.Clicked() {
						n.a.settings.NotchLightGlass = light
						n.a.changed()
					}
				}
			})
		})
		ui.Row(c).Height(42).Gap(8).Children(func() {
			dockLabel := "停靠任务栏"
			if n.dock.slot.parent != 0 {
				dockLabel = "移出任务栏"
			} else if n.dock.request != 0 {
				dockLabel = "正在查找空位…"
			}
			for i, label := range []string{dockLabel, "恢复默认位置", "关闭灵动岛"} {
				danger := i == 2
				b := ui.ButtonBase(c.Key(fmt.Sprint(i))).Grow(1).Height(42).Radius(13).Center().FocusRing(false).Label(label).Disabled(i == 0 && n.dock.request != 0)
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
					n.a.setNotchEnabled(false)
				}
			}
		})
		hint := "右键拖动定位 · 拖入任务栏停靠 · 中键归位 · Shift 常驻"
		if n.dock.noGap {
			hint = "任务栏没有可用空位，可试试右键拖入另一处"
		}
		ui.Text(c, hint).FillWidth().TextAlign(ui.Center).FontSize(11).TextColor(ink.text.Alpha(.58)).SingleLine()
	})
}

func (n *notch) islandOutputView(c *ui.Context) {
	ink := n.islandInk()
	ui.Column(c).Fill().Padding(16, 18).Gap(8).TextColor(ink.text).Children(func() {
		n.islandSheetTitle(c, "音频输出设备", "返回")
		ui.Scroll(c.Key("output-list")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				n.islandOutputRow(c.Key("default"), ink, audio.Output{Name: "跟随系统默认"})
				for _, device := range n.outputDevices {
					n.islandOutputRow(c.Key(device.ID), ink, device)
				}
			})
		})
	})
}

func (n *notch) islandOutputRow(c *ui.Context, ink palette, device audio.Output) {
	a := n.a
	selected := a.settings.OutputDevice == device.ID
	row := menuItemWithPalette(c, ink, iconVolume, device.Name, "")
	if selected {
		bg := ink.text.Alpha(.09)
		if !ink.dark {
			bg = ink.text.Alpha(.07)
		}
		row.Background(bg).Radius(10)
		row.Children(func() { ui.Icon(c, iconCheck).Size(15, 15).Shrink(0).TextColor(islandAccent) })
	}
	if row.Clicked() {
		n.closeIslandOutputs()
		if !selected {
			a.settings.OutputDevice = device.ID
			a.applyOutput()
			a.changed()
		}
	}
}
