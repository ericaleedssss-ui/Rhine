package app

import (
	"bytes"
	"image"
	"image/draw"
	"math"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type islandBackdrop struct {
	bmp     *ui.Bitmap
	rgba    *image.RGBA
	scratch *image.RGBA     // reused for floating captures while rgba is displayed
	rect    image.Rectangle // physical screen pixels
	scale   float32
	refresh time.Time // floating snapshot throttle; zero for dock and drag
}

// captureScreenRect copies physical screen pixels for rect without hiding any window.
// Callers only sample unobstructed destinations (taskbar slot before docking,
// work-area region above the taskbar before blooming upward, or monitor on drag start).
func captureScreenRect(r image.Rectangle) *image.RGBA {
	if r.Empty() {
		return nil
	}
	return captureScreenRectInto(r, image.NewRGBA(r.Sub(r.Min)), nil)
}

var (
	islandStretchBlt     = gdi32.NewProc("StretchBlt")
	islandStretchMode    = gdi32.NewProc("SetStretchBltMode")
	islandSetBrushOrigin = gdi32.NewProc("SetBrushOrgEx")
)

func captureScreenRectInto(r image.Rectangle, out *image.RGBA, afterBlit func()) *image.RGBA {
	if afterBlit != nil {
		defer func() {
			if afterBlit != nil {
				afterBlit()
			}
		}()
	}
	w, h := out.Rect.Dx(), out.Rect.Dy()
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, screen)
	dc, _, _ := procCreateCompatibleDC.Call(screen)
	if dc == 0 {
		return nil
	}
	defer procDeleteDC.Call(dc)
	var bi struct {
		size                 uint32
		width, height        int32
		planes, bitCount     uint16
		compression, sizeImg uint32
		xppm, yppm           int32
		clrUsed, clrImp      uint32
	}
	bi.size = uint32(unsafe.Sizeof(bi))
	bi.width, bi.height, bi.planes, bi.bitCount = int32(w), int32(-h), 1, 32
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		if bmp != 0 {
			procDeleteObject.Call(bmp)
		}
		return nil
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(dc, bmp)
	if old == 0 || old == ^uintptr(0) {
		return nil
	}
	defer procSelectObject.Call(dc, old)
	const copyScreen = 0x00CC0020 | 0x40000000
	var ok uintptr
	if w == r.Dx() && h == r.Dy() {
		ok, _, _ = procBitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.Min.X), uintptr(r.Min.Y), copyScreen)
	} else {
		const halftone = 4
		islandStretchMode.Call(dc, halftone)
		islandSetBrushOrigin.Call(dc, 0, 0, 0)
		ok, _, _ = islandStretchBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen,
			uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), copyScreen)
	}
	if ok == 0 {
		return nil
	}
	if afterBlit != nil {
		afterBlit()
		afterBlit = nil
	}
	pix := unsafe.Slice((*byte)(bits), len(out.Pix))
	for i := 0; i < len(pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = pix[i+2], pix[i+1], pix[i], 255
	}
	return out
}

var (
	islandSetCaptureAffinity = user32.NewProc("SetWindowDisplayAffinity")
	islandGetCaptureAffinity = user32.NewProc("GetWindowDisplayAffinity")
	islandCanExcludeCapture  = sync.OnceValue(func() bool {
		// Earlier Windows interprets 0x11 as WDA_MONITOR and returns black pixels.
		return windows.RtlGetVersion().BuildNumber >= 19041
	})
)

// captureIslandUnderlay excludes just our top-level flyout from this screen
// read, without hiding, moving, changing the alpha or creating another HWND.
// Keep the exclusion scoped to the native copy, not image conversion/upload.
func captureIslandUnderlay(hwnd uintptr, r image.Rectangle, dst *image.RGBA) *image.RGBA {
	if !islandCanExcludeCapture() || hwnd == 0 {
		return nil
	}
	// A taskbar child is not eligible for display affinity. It already uses
	// the clean snapshot captured before seating in Explorer.
	if parent, _, _ := islandGetParent.Call(hwnd); parent != 0 {
		return nil
	}
	var previous uint32
	if ok, _, _ := islandGetCaptureAffinity.Call(hwnd, uintptr(unsafe.Pointer(&previous))); ok == 0 {
		return nil
	}
	const excludeFromCapture = 0x11
	if previous == excludeFromCapture {
		return captureScreenRectInto(r, dst, nil)
	}
	if ok, _, _ := islandSetCaptureAffinity.Call(hwnd, excludeFromCapture); ok == 0 {
		return nil
	}
	return captureScreenRectInto(r, dst, func() { islandSetCaptureAffinity.Call(hwnd, uintptr(previous)) })
}

func (n *notch) watchesIslandFloatingBackdrop() bool {
	return n.edgeAlpha && !n.a.opaqueGlass && islandCanExcludeCapture() && n.dock.slot.parent == 0
}

// updateIslandFloatingBackdrop samples only the visible card's neighborhood,
// on a modest timer outside paint. A still desktop never invalidates the view.
// Drag/dock retain their existing capture and handoff paths.
func (n *notch) updateIslandFloatingBackdrop(now time.Time) {
	b := &n.floatBackdrop
	if !n.watchesIslandFloatingBackdrop() || n.win == nil || !n.win.IsVisible() ||
		n.dragStart != nil || n.returnMove != nil || n.dock.move != nil || n.dock.landing {
		return
	}
	if now.Before(b.refresh) {
		return
	}
	b.refresh = now.Add(islandFloatingRefresh)
	w, h := n.target()
	if w <= 0 || h <= 0 {
		return
	}
	d := n.islandDisplay
	scale, zoom := max(1, float32(d.ScaleFactor)), n.islandZoom()
	px := func(v float32) int { return int(math.Round(float64(v * scale))) }
	left, top := n.screenX+(n.winW-w*zoom)/2, n.screenY
	// Sample enough for the wake spring; width/height transitions are clipped
	// by the paint-time coverage check rather than stretching the background.
	rect := image.Rect(px(left-14), px(top-4), px(left+w*zoom+14), px(top+h*zoom+14)).Intersect(
		image.Rect(px(float32(d.Bounds.X)), px(float32(d.Bounds.Y)), px(float32(d.Bounds.X+d.Bounds.Width)), px(float32(d.Bounds.Y+d.Bounds.Height))))
	if rect.Empty() {
		return
	}
	if bounds := rect.Sub(rect.Min); b.scratch == nil || b.scratch.Rect != bounds {
		b.scratch = image.NewRGBA(bounds)
	}
	img := captureIslandUnderlay(n.win.NativeHandle(), rect, b.scratch)
	if img == nil {
		if b.bmp != nil {
			*b = islandBackdrop{refresh: b.refresh}
			n.win.Invalidate()
		}
		return
	}
	if b.rect == rect && b.scale == scale && b.rgba != nil && bytes.Equal(img.Pix, b.rgba.Pix) {
		return
	}
	if b.bmp == nil {
		b.bmp = ui.NewBitmap(img)
	} else {
		b.bmp.Update(img)
	}
	b.rgba, b.scratch = img, b.rgba
	b.rect, b.scale = rect, scale
	n.win.Invalidate()
}

func (n *notch) clearIslandFloatingBackdrop() {
	n.floatBackdrop = islandBackdrop{}
}

// captureIslandDockBackdrop captures the unobstructed taskbar strip right before landing.
func (n *notch) captureIslandDockBackdrop(s islandDockSlot) {
	if !n.edgeAlpha || n.a.opaqueGlass || s.box.Empty() {
		n.dockBackdrop = islandBackdrop{}
		return
	}
	z := s.scale()
	pad := int(math.Round(float64(8 * z)))
	halfW := max(s.box.Dx()/2+pad, int(math.Round(float64(340*z))))
	cx := s.box.Min.X + s.box.Dx()/2
	rect := image.Rect(cx-halfW, s.bar.Min.Y, cx+halfW, s.bar.Max.Y)
	if !s.bar.Empty() {
		rect = rect.Intersect(s.bar)
	}
	if rect.Empty() {
		rect = s.box
	}
	if n.dragBackdrop.bmp != nil && rect.In(n.dragBackdrop.rect) && n.dragBackdrop.scale == z {
		n.dockBackdrop = n.dragBackdrop
		return
	}
	if img := captureScreenRect(rect); img != nil {
		n.dockBackdrop = islandBackdrop{bmp: ui.NewBitmap(img), rgba: img, rect: rect, scale: z}
	}
}

// captureIslandOpenBackdrop captures the unobstructed desktop region inside WorkArea
// right before the docked taskbar capsule blooms upward, and seamlessly stitches the
// unobstructed taskbar strip from dockBackdrop so real GPU barGlassShader runs on
// 100% of expand and collapse frames without mid-flight fallback pops.
func (n *notch) captureIslandOpenBackdrop(s islandDockSlot, targetW, targetH float32) {
	if !n.edgeAlpha || n.a.opaqueGlass || s.parent == 0 {
		n.openBackdrop = islandBackdrop{}
		return
	}
	z := s.scale()
	zoom := n.islandZoom()
	w, h := targetW*zoom, targetH*zoom
	area := s.display.WorkArea
	center := float32(s.box.Min.X+s.box.Dx()/2) / z
	center = min(float32(area.X+area.Width)-w/2, max(float32(area.X)+w/2, center))
	var top float32
	if n.dockFromBottom(s) {
		top = float32(area.Y+area.Height-islandGap) - h
	} else {
		top = float32(area.Y + islandGap)
	}
	px := func(v float32) int { return int(math.Round(float64(v * z))) }
	pad := px(16)
	areaPx := image.Rect(px(float32(area.X)), px(float32(area.Y)), px(float32(area.X+area.Width)), px(float32(area.Y+area.Height)))
	workRect := image.Rect(px(center-w/2)-pad, px(top)-pad, px(center+w/2)+pad, px(top+h)+pad)
	workRect = workRect.Union(image.Rect(s.box.Min.X-pad, workRect.Min.Y, s.box.Max.X+pad, workRect.Max.Y))
	if n.dockFromBottom(s) {
		workRect.Max.Y = max(workRect.Max.Y, areaPx.Max.Y)
	} else {
		workRect.Min.Y = min(workRect.Min.Y, areaPx.Min.Y)
	}
	workRect = workRect.Intersect(areaPx)
	if workRect.Empty() {
		return
	}
	workImg := captureScreenRect(workRect)
	if workImg == nil {
		return
	}
	fullRect := workRect
	if n.dockBackdrop.rgba != nil && n.dockBackdrop.scale == z {
		barSlice := image.Rect(fullRect.Min.X, n.dockBackdrop.rect.Min.Y, fullRect.Max.X, n.dockBackdrop.rect.Max.Y).Intersect(n.dockBackdrop.rect)
		if !barSlice.Empty() {
			fullRect = fullRect.Union(barSlice)
			stitched := image.NewRGBA(image.Rect(0, 0, fullRect.Dx(), fullRect.Dy()))
			draw.Draw(stitched, workRect.Sub(fullRect.Min), workImg, image.Point{}, draw.Src)
			draw.Draw(stitched, barSlice.Sub(fullRect.Min), n.dockBackdrop.rgba, barSlice.Min.Sub(n.dockBackdrop.rect.Min), draw.Src)
			// Fill any narrow border strip not covered by dockBackdrop horizontally from edge pixels.
			if barSlice.Min.X > fullRect.Min.X || barSlice.Max.X < fullRect.Max.X {
				for y := barSlice.Min.Y - fullRect.Min.Y; y < barSlice.Max.Y-fullRect.Min.Y; y++ {
					lCol := stitched.RGBAAt(barSlice.Min.X-fullRect.Min.X, y)
					for x := 0; x < barSlice.Min.X-fullRect.Min.X; x++ {
						stitched.SetRGBA(x, y, lCol)
					}
					rCol := stitched.RGBAAt(barSlice.Max.X-fullRect.Min.X-1, y)
					for x := barSlice.Max.X - fullRect.Min.X; x < fullRect.Dx(); x++ {
						stitched.SetRGBA(x, y, rCol)
					}
				}
			}
			n.openBackdrop = islandBackdrop{bmp: ui.NewBitmap(stitched), rect: fullRect, scale: z}
			return
		}
	}
	n.openBackdrop = islandBackdrop{bmp: ui.NewBitmap(workImg), rect: workRect, scale: z}
}

// startIslandDragBackdrop captures the active monitor once asynchronously on drag start,
// giving smooth 60-120 FPS real GPU refraction across desktop & taskbar with zero per-frame BitBlt.
func (n *notch) startIslandDragBackdrop(d mygo.Display) {
	if !n.edgeAlpha || n.a.opaqueGlass || n.win == nil {
		return
	}
	z := max(1, float32(d.ScaleFactor))
	px := func(v int) int { return int(math.Round(float64(v) * float64(z))) }
	rect := image.Rect(px(d.Bounds.X), px(d.Bounds.Y), px(d.Bounds.X+d.Bounds.Width), px(d.Bounds.Y+d.Bounds.Height))
	if rect.Empty() {
		return
	}
	gen := n.backdropGen + 1
	n.backdropGen = gen
	win := n.win
	go func() {
		// Bound the drag-only texture. The glass samples physical coordinates
		// across the same monitor; resting and dock snapshots remain full size.
		const maxDragPixels = 1600 * 900
		shrink := min(1, math.Sqrt(float64(maxDragPixels)/float64(rect.Dx()*rect.Dy())))
		w, h := max(1, int(float64(rect.Dx())*shrink)), max(1, int(float64(rect.Dy())*shrink))
		img := captureScreenRectInto(rect, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
		if img == nil {
			return
		}
		mygo.RunOnMain(func() {
			if n.backdropGen != gen || n.dragStart == nil || n.win != win || n.a.quitting {
				return
			}
			n.dragBackdrop = islandBackdrop{bmp: ui.NewBitmap(img), rect: rect, scale: z}
			n.win.Invalidate()
		})
	}()
}

func (n *notch) clearIslandDragBackdrop() {
	if n.dragBackdrop.bmp != nil {
		n.a.scheduleMiniMemory()
	}
	n.backdropGen++
	n.dragBackdrop = islandBackdrop{}
}

func (n *notch) clearIslandOpenBackdrop() {
	n.openBackdrop = islandBackdrop{}
}

func (n *notch) clearIslandDockBackdrop() {
	n.dockBackdrop = islandBackdrop{}
}

// paintIslandBackdrop paints the real desktop/taskbar backdrop behind panelBox
// (clipped to radius) when a valid unobstructed snapshot covers the panel.
// Returns true if real barGlassShader refraction should run over it.
func (n *notch) paintIslandBackdrop(p *ui.Painter, r ui.Rect, panelLeft, panelTop, radius, zoom float32) bool {
	if !n.edgeAlpha || n.a.opaqueGlass || !p.Accelerated() || r.W < 1 || r.H < 1 {
		return false
	}
	var b islandBackdrop
	switch {
	case (n.dragStart != nil && n.dragStart.moved || n.dock.landing) && n.dragBackdrop.bmp != nil:
		b = n.dragBackdrop
	case n.dock.slot.parent != 0 && (n.open || n.sheet != islandNoSheet || n.dock.collapsing) && n.openBackdrop.bmp != nil:
		b = n.openBackdrop
	case n.dock.slot.parent != 0 && n.dockBackdrop.bmp != nil && !n.open && n.sheet == islandNoSheet && n.dock.parent != 0:
		b = n.dockBackdrop
	case n.dock.slot.parent == 0 && n.dragStart == nil && n.returnMove == nil && !n.dock.landing:
		b = n.floatBackdrop
	default:
		return false
	}
	if b.bmp == nil || b.scale <= 0 {
		return false
	}
	// Panel screen coordinates in DIPs.
	sx := n.screenX + panelLeft*zoom
	sy := n.screenY + panelTop*zoom
	sw := r.W * zoom
	sh := r.H * zoom
	left := sx*b.scale - float32(b.rect.Min.X)
	top := sy*b.scale - float32(b.rect.Min.Y)
	w := sw * b.scale
	h := sh * b.scale
	bw, bh := float32(b.rect.Dx()), float32(b.rect.Dy())
	// Require full coverage (within 6px tolerance) so no black edge leaks into refraction.
	if left < -6 || top < -6 || left+w > bw+6 || top+h > bh+6 {
		return false
	}
	src := ui.Rect{
		X: max(0, min(left, bw-1)),
		Y: max(0, min(top, bh-1)),
		W: max(1, min(w, bw-max(0, left))),
		H: max(1, min(h, bh-max(0, top))),
	}
	tw, th := b.bmp.Size()
	scaleX, scaleY := float32(tw)/bw, float32(th)/bh
	src.X, src.Y, src.W, src.H = src.X*scaleX, src.Y*scaleY, src.W*scaleX, src.H*scaleY
	p.Clip(r, radius, func() {
		p.ImageRegion(b.bmp, src, r, ui.ImageOptions{})
	})
	return true
}
