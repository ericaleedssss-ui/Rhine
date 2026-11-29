//go:build !windows

package app

import "github.com/egoist/mygo"

func floatMonitorID(*mygo.Window) int64 { return 0 }

func (s floatSpot) apply(win *mygo.Window) { win.SetPosition(s.x, s.y) }
