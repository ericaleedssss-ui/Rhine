package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type sidebarFrost struct {
	blur glass.Blur
	veil float32
	tint ui.Color
}

// The midpoint keeps the original sidebar blur and tint. The search
// controls use the same material over the page as the overlapping rail.
func (a *app) sidebarFrost(u float32) sidebarFrost {
	if !a.homeGlass() || a.opaqueGlass {
		return sidebarFrost{veil: 1}
	}
	k := clamp01(float32(a.settings.SidebarFrost))
	veil := lerp(.44, .76, k)
	if a.pal.dark {
		veil = lerp(.58, .86, k)
	}
	return sidebarFrost{blur: glass.Blur{Radius: lerp(12, 48, k) * u}, veil: veil}
}

func (f sidebarFrost) PaintMaterial(p *ui.Painter, r ui.Rect, radii [4]float32) {
	f.blur.PaintMaterial(p, r, radii)
	p.Fill(r, f.tint.Alpha(f.veil), radii[0])
}
