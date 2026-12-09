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
	if n.a.quitting || n.sheet == sheet || !n.detachDockWindow() {
		return
	}
	n.sheet = sheet
	n.wakeAt = time.Time{}
	n.lastInside = time.Now()
	if n.win != nil {
		if n.dock.slot.parent != 0 {
			n.animateDock()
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
			n.animateDock()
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
		alpha = .25
	}
	e.Background(ink.text.Alpha(alpha))
	return e
}
func (n *notch) islandSheetTitle(c *ui.Context, title, back string) {
	ui.Row(c).Height(28).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Grow(1).FontSize(15).FontWeight(650)
		b := n.islandPill(c.Key("back"), back, 57, 27, false)
		b.Children(func() { ui.Text(c, back).FontSize(12).FontWeight(600) })
		if b.Clicked() {
			n.closeIslandOutputs()
		}
	})
}
func (n *notch) islandSheetRow(c *ui.Context, label string, controls func()) {
	ui.Row(c).Height(35).Padding(0, 10).Gap(8).Radius(12).Background(n.islandInk().text.Alpha(.06)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Grow(1).FontSize(12.5)
		controls()
	})
}
func (n *notch) islandAdjustView(c *ui.Context) {
	ink := n.islandInk()
	ui.Column(c).Fill().Padding(16, 20).Gap(8).TextColor(ink.text).Children(func() {
		n.islandSheetTitle(c, "灵动岛设置", "完成")
		n.islandSheetRow(c, "岛体缩放", func() {
			percent := int(math.Round(n.islandScale() * 100))
			for _, step := range []struct {
				symbol, label string
				amount        int
			}{{"−", "缩小灵动岛", -5}, {"+", "放大灵动岛", 5}} {
				if step.amount > 0 {
					ui.Text(c, fmt.Sprintf("%d%%", percent)).Width(44).FontFeatures("tnum").TextAlign(ui.Center).FontSize(12)
				}
				next := max(int(islandMinScale*100), min(int(islandMaxScale*100), percent+step.amount))
				e := n.islandPill(c.Key(step.label), step.label, 26, 24, false).Disabled(next == percent)
				e.Children(func() { ui.Text(c, step.symbol).FontSize(15) })
				if e.Clicked() {
					n.setIslandScale(float64(next) / 100)
				}
			}
			b := n.islandPill(c.Key("scale-reset"), "恢复默认尺寸", 46, 24, false)
			b.Children(func() { ui.Text(c, "重置").FontSize(12) })
			if b.Clicked() {
				n.setIslandScale(1)
			}
		})
		n.islandSheetRow(c, "悬浮宽度", func() {
			for i, label := range islandWidths {
				b := n.islandPill(c.Key(label), label, 55, 24, n.a.settings.NotchWidth == label || n.a.settings.NotchWidth == "" && i == 1)
				b.Children(func() { ui.Text(c, label).FontSize(12) })
				if b.Clicked() {
					n.a.settings.NotchWidth = label
					n.a.changed()
				}
			}
		})
		n.islandSheetRow(c, "玻璃外观", func() {
			for i, label := range []string{"暗色玻璃", "亮色玻璃"} {
				light := i == 1
				b := n.islandPill(c.Key(label), label, 72, 24, n.a.settings.NotchLightGlass == light)
				b.Children(func() { ui.Text(c, label).FontSize(12) })
				if b.Clicked() {
					n.a.settings.NotchLightGlass = light
					n.a.changed()
				}
			}
		})
		ui.Row(c).Height(48).Gap(8).Children(func() {
			dockLabel := "停靠任务栏"
			if n.dock.slot.parent != 0 {
				dockLabel = "移出任务栏"
			} else if n.dock.request != 0 {
				dockLabel = "正在查找空位…"
			}
			for i, label := range []string{dockLabel, "恢复默认位置", "关闭灵动岛"} {
				b := n.islandPill(c.Key(fmt.Sprint(i)), label, 122, 48, false).Disabled(i == 0 && n.dock.request != 0)
				b.Children(func() { ui.Text(c, label).FontSize(11.5).SingleLine() })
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
		ui.Text(c, hint).FontSize(10.5).TextColor(ink.text.Alpha(.64)).SingleLine()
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
		row.Children(func() { ui.Icon(c, iconCheck).Size(15, 15).Shrink(0).TextColor(ink.text) })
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
