package app

import (
	"math"
	"syscall"

	"github.com/egoist/mygo"
)

var (
	floatUser32            = syscall.NewLazyDLL("user32.dll")
	floatMonitorFromWindow = floatUser32.NewProc("MonitorFromWindow")
	floatSetWindowPos      = floatUser32.NewProc("SetWindowPos")
)

func floatMonitorID(win *mygo.Window) int64 {
	monitor, _, _ := floatMonitorFromWindow.Call(win.NativeHandle(), 0)
	if monitor == 0 {
		return -1
	}
	return int64(monitor)
}

func (s floatSpot) apply(win *mygo.Window) {
	scale := s.display.ScaleFactor
	if scale <= 0 {
		win.SetPosition(s.x, s.y)
		return
	}
	// Floating coordinates are in the target display's DIPs. Use that
	// display's scale, even if a tray flyout started on another display.
	x := int32(math.Round(float64(s.x) * scale))
	y := int32(math.Round(float64(s.y) * scale))
	const noSize, noZOrder, noActivate = 0x0001, 0x0004, 0x0010
	floatSetWindowPos.Call(win.NativeHandle(), 0, uintptr(x), uintptr(y), 0, 0, noSize|noZOrder|noActivate)
}
