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
)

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
	if n.edgeAlpha && outline.bottom > 0 {
		// Leave device pixels for the painter’s antialiased edge. GDI
		// clips input just outside that edge, not the edge pixels themselves.
		outline.left -= 2
		outline.right += 2
		outline.bottom += 2
	}
	if outline == n.region {
		return
	}
	var region uintptr
	if outline.bottom == 0 {
		region, _, _ = notchCreateRectRgn.Call(0, 0, 0, 0)
	} else {
		// GDI's rounded region reports the right and bottom one pixel
		// inward. Keep the resulting bounds aligned with the drawn panel.
		region, _, _ = notchCreateRoundRectRgn.Call(uintptr(outline.left), 0, uintptr(outline.right+1), uintptr(outline.bottom+1), uintptr(outline.diameter), uintptr(outline.diameter))
	}
	if region == 0 {
		return
	}
	if ok, _, _ := notchSetWindowRgn.Call(hwnd, region, 1); ok == 0 {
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
