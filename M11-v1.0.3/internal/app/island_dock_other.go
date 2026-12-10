//go:build !windows

package app

import "github.com/egoist/mygo"

func (n *notch) previewIslandDock(*islandDrag, mygo.Display, mygo.Point, float32, float32, float32, float32, bool) bool {
	return false
}
func (n *notch) finishDock()            {}
func (n *notch) detachDockWindow() bool { return true }
func (n *notch) maintainDock()          {}
func (n *notch) moveDockWindow() bool   { return false }

func (n *notch) requestIslandDock()          {}
func (n *notch) warmDockLayout(mygo.Display) {}
func (n *notch) keepDockOverTaskbar()        {}

func (n *notch) resizeIslandBacking() {}

func (n *notch) positionFloatingIsland(bool) {
	x, y := n.islandWindowOrigin()
	n.win.SetPosition(int(x), int(y))
}
