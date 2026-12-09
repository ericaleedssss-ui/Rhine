//go:build !windows

package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type islandBackdrop struct{}

func (n *notch) watchesIslandFloatingBackdrop() bool    { return false }
func (n *notch) updateIslandFloatingBackdrop(time.Time) {}
func (n *notch) clearIslandFloatingBackdrop()           {}

func (n *notch) captureIslandDockBackdrop(islandDockSlot)                   {}
func (n *notch) captureIslandOpenBackdrop(islandDockSlot, float32, float32) {}
func (n *notch) startIslandDragBackdrop(mygo.Display)                       {}
func (n *notch) clearIslandDragBackdrop()                                   {}
func (n *notch) clearIslandOpenBackdrop()                                   {}
func (n *notch) clearIslandDockBackdrop()                                   {}
func (n *notch) paintIslandBackdrop(*ui.Painter, ui.Rect, float32, float32, float32, float32) bool {
	return false
}
