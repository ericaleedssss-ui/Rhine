package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

const islandOutputCardW = 268

func islandOutputPosition(anchor ui.Rect, area mygo.Rectangle, height int) mygo.Point {
	const gap = 6
	x := int(math.Round(float64(anchor.X+anchor.W))) - islandOutputCardW
	x = max(area.X, min(x, area.X+area.Width-islandOutputCardW))
	y := int(math.Round(float64(anchor.Y+anchor.H))) + gap
	if y+height > area.Y+area.Height {
		above := int(math.Round(float64(anchor.Y))) - gap - height
		if above >= area.Y || anchor.Y-float32(area.Y) > float32(area.Y+area.Height)-anchor.Y-anchor.H {
			y = above
		}
	}
	y = max(area.Y, min(y, area.Y+area.Height-height))
	return mygo.Point{X: x - trayPopupMargin, Y: y - trayPopupMargin}
}

func (n *notch) toggleIslandOutputs(button ui.Rect) {
	if n.outputMenu != nil && !n.settingsMenu {
		n.closeIslandOutputs()
		return
	}
	a := n.a
	if a.tray == nil || a.quitting {
		return
	}
	bounds := n.win.ContentBounds()
	anchor := n.islandScreenRect(button, float32(bounds.X), float32(bounds.Y))
	n.showIslandMenu(anchor, false, a.outputs())
}

func (n *notch) showIslandMenu(anchor ui.Rect, settings bool, outputs []audio.Output) {
	n.closeIslandOutputs()
	a := n.a
	if a.tray == nil || a.quitting {
		return
	}
	display := n.islandDisplay
	height := 43 + len(outputs)*31
	if len(outputs) > 0 {
		height += 9
	}
	if settings {
		height = 188
	}
	height = max(1, min(height, 255, display.WorkArea.Height))
	spot := islandOutputPosition(anchor, display.WorkArea, height)
	var menu *mygo.Window
	menu = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: a.tray, Hidden: true, Focusable: true,
		Width: islandOutputCardW + 2*trayPopupMargin, Height: height + 2*trayPopupMargin,
		Content: ui.View(func(c *ui.Context) { n.islandMenuView(c, settings, outputs) }),
	})
	menu.OnClose(func(e *mygo.CloseEvent) {
		if n.outputMenu == menu {
			e.PreventDefault()
			n.closeIslandOutputs()
		}
	})
	n.outputMenu = menu
	n.settingsMenu = settings
	done := make(chan struct{})
	n.outputDone = done
	showAtOnce(menu.NativeHandle())
	target := floatSpot{x: spot.X, y: spot.Y, display: display}
	target.apply(menu)
	menu.SetAlwaysOnTop(true)
	menu.Show()
	target.apply(menu)
	watchTrayPopup(menu.NativeHandle(), 0, done, func() {
		mygo.RunOnMain(func() {
			if n.outputMenu == menu {
				n.closeIslandOutputs()
			}
		})
	})
}

func (n *notch) closeIslandOutputs() {
	menu := n.outputMenu
	if menu == nil {
		return
	}
	n.outputMenu = nil
	n.settingsMenu = false
	close(n.outputDone)
	n.outputDone = nil
	menu.Hide()
	menu.Update(menu.Destroy)
	n.lastInside = time.Now()
}

func (n *notch) islandOutputView(c *ui.Context, outputs []audio.Output) {
	n.islandMenuView(c, false, outputs)
}

func (n *notch) islandMenuView(c *ui.Context, settings bool, outputs []audio.Output) {
	n.a.floatTheme(c)
	ink := paletteFor(&ui.Theme{Dark: true})
	c.OnShortcut(0, ui.KeyEscape, n.closeIslandOutputs)
	ui.Box(c).Fill().Children(func() {
		ui.ButtonBase(c.Key("dismiss-output")).Fill().FocusRing(false).Label("关闭输出设备菜单").OnClick(n.closeIslandOutputs)
		bg, edge := ui.Hex(notchEdgeBackground), white.Alpha(.14)
		ui.Column(c.Key("output-card")).Absolute().Top(trayPopupMargin).Left(trayPopupMargin).Right(trayPopupMargin).Bottom(trayPopupMargin).
			Radius(20).Background(bg).Border(.5, edge).Shadow(0, trayShadowY, trayShadowBlur, trayShadowSpread, ui.RGBA(0, 0, 0, .3)).
			TextColor(ink.text).Padding(6).Children(func() {
			if settings {
				n.islandAdjustView(c, ink)
				return
			}
			ui.Scroll(c.Key("output-list")).Fill().Children(func() {
				ui.Column(c).FillWidth().Gap(1).Role(ui.RoleMenu).Label("输出设备").FocusGroup(ui.Vertical).Children(func() {
					n.islandOutputRow(c.Key("default"), ink, "", "跟随系统默认", true)
					if len(outputs) > 0 {
						ui.Box(c).Height(.5).Margin(4, 8).Background(ink.hairline)
					}
					for _, device := range outputs {
						n.islandOutputRow(c.Key(device.ID), ink, device.ID, device.Name, false)
					}
				})
			})
		})
	})
}

func (n *notch) islandOutputRow(c *ui.Context, ink palette, id, label string, system bool) {
	a := n.a
	selected := a.settings.OutputDevice == id
	row := menuItemWithPalette(c, ink, iconVolume, label, "")
	if system {
		row.AutoFocus()
	}
	if selected {
		row.Children(func() { ui.Icon(c, iconCheck).Size(15, 15).Shrink(0).TextColor(ink.text) })
	}
	if row.Clicked() {
		n.closeIslandOutputs()
		if !selected {
			a.settings.OutputDevice = id
			a.applyOutput()
			a.changed()
		}
	}
}
