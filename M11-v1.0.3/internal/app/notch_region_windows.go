package app

import (
	"math"
	"unsafe"
)

var (
	notchGetExStyle         = user32.NewProc("GetWindowLongW")
	notchCreateRectRgn      = gdi32.NewProc("CreateRectRgn")
	notchCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	notchSetWindowRgn       = user32.NewProc("SetWindowRgn")
	notchGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	miniFlightEnableWindow  = user32.NewProc("EnableWindow")
)

// Disable input without WS_EX_LAYERED, which interferes with DirectComposition.
func disableMiniFlightInput(hwnd uintptr) {
	miniFlightEnableWindow.Call(hwnd, 0)
}

// DWM can paint a border and shadow around the whole HWND even after the
// application clips its surface to a much smaller region.
func disableNotchWindowFrame(hwnd uintptr) {
	const (
		ncRenderingPolicy = 2
		ncRenderingOff    = 1
		cornerPreference  = 33
		noRounding        = 1
		borderColor       = 34
		noBorderColor     = 0xFFFFFFFE
	)
	for _, attr := range []struct{ id, value uint32 }{
		{ncRenderingPolicy, ncRenderingOff},
		{cornerPreference, noRounding},
		{borderColor, noBorderColor},
	} {
		procDwmSetWindowAttrFly.Call(hwnd, uintptr(attr.id), uintptr(unsafe.Pointer(&attr.value)), unsafe.Sizeof(attr.value))
	}
}

// Native monitor IDs disambiguate overlapping screen coordinates in mixed DPI.
func islandCursorMonitor() int64 {
	pt := cursorPos()
	packed := uint64(uint32(pt.x)) | uint64(uint32(pt.y))<<32
	monitor, _, _ := procMonitorFromPointTray.Call(uintptr(packed), 2)
	return int64(monitor)
}

func notchUsesAlpha(hwnd uintptr) bool {
	const exStyle = ^uintptr(19) // GWL_EXSTYLE (-20)
	const noRedirectionBitmap = 0x00200000
	style, _, _ := notchGetExStyle.Call(hwnd, exStyle)
	return style&noRedirectionBitmap != 0
}

// clipEdge gives the HWND the same bounds as the visible Windows player.
// The window can be layered for mouse pass-through, and transparent pixels
// in a native surface can otherwise appear black across the entire HWND.
func (n *notch) clipEdge(w, h, radius float32) {
	n.clipEdgeAt(0, 0, w, h, radius, false)
}

func (n *notch) clipEdgeAt(offsetX, offsetY, w, h, radius float32, growOnly bool) {
	if n.win == nil {
		return
	}
	hwnd := n.win.NativeHandle()
	scale := float64(1)
	if notchGetDpiForWindow.Find() == nil {
		if dpi, _, _ := notchGetDpiForWindow.Call(hwnd); dpi > 0 {
			scale = float64(dpi) / 96
		}
	}
	outline := notchRegionPixels(n.winW, w, h, radius, scale)
	if outline.bottom > 0 {
		dx := int32(math.Round(float64(offsetX) * scale))
		dy := int32(math.Round(float64(offsetY) * scale))
		outline.left += dx
		outline.right += dx
		outline.top += dy
		outline.bottom += dy
	}
	if n.edgeAlpha && outline.bottom > outline.top {
		// Rectangular input bounds only. DirectComposition supplies the entire
		// fractional arc; no binary round-region boundary intersects it.
		const margin = 2
		outline.left -= margin
		outline.top -= margin
		outline.right += margin
		outline.bottom += margin
		outline.diameter = 0
		// During in-flight animations, never shrink the region frame-by-frame:
		// grow at most once so SetWindowRgn stays silent across all VSync frames
		// until the morph settles.
		if growOnly && n.region.bottom > n.region.top {
			if outline.left >= n.region.left && outline.top >= n.region.top &&
				outline.right <= n.region.right && outline.bottom <= n.region.bottom {
				return
			}
			outline.left = min(outline.left, n.region.left)
			outline.top = min(outline.top, n.region.top)
			outline.right = max(outline.right, n.region.right)
			outline.bottom = max(outline.bottom, n.region.bottom)
		}
	}
	if outline == n.region {
		return
	}
	var region uintptr
	if outline.bottom <= outline.top {
		region, _, _ = notchCreateRectRgn.Call(0, 0, 0, 0)
	} else if n.edgeAlpha {
		region, _, _ = notchCreateRectRgn.Call(uintptr(outline.left), uintptr(outline.top), uintptr(outline.right), uintptr(outline.bottom))
	} else {
		// GDI's rounded region reports the right and bottom one pixel
		// inward. Keep the resulting bounds aligned with the drawn panel.
		region, _, _ = notchCreateRoundRectRgn.Call(uintptr(outline.left), uintptr(outline.top), uintptr(outline.right+1), uintptr(outline.bottom+1), uintptr(outline.diameter), uintptr(outline.diameter))
	}
	if region == 0 {
		return
	}
	redraw := uintptr(1)
	if n.edgeAlpha {
		// DirectComposition presents through its own swap chain; triggering a
		// synchronous GDI redraw on every region update fights DWM composition.
		redraw = 0
	}
	if ok, _, _ := notchSetWindowRgn.Call(hwnd, region, redraw); ok == 0 {
		procDeleteObject.Call(region)
		return
	}
	// Windows owns the region after SetWindowRgn succeeds.
	n.region = outline
}

func notchRegionPixels(windowW, w, h, radius float32, scale float64) notchOutline {
	if w < 1 || h < 1 {
		return notchOutline{diameter: 1}
	}
	pixels := func(v float32) int32 { return int32(math.Round(float64(v) * scale)) }
	w = min(w, windowW)
	left := pixels((windowW - w) / 2)
	right := pixels((windowW + w) / 2)
	bottom := pixels(h)
	diameter := max(1, min(right-left, bottom, pixels(2*radius)))
	return notchOutline{left: left, right: right, bottom: bottom, diameter: diameter}
}
