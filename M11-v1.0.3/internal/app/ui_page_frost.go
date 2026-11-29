package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func (a *app) pageHeaderFrosted() bool {
	if a.settings.PowerSaver || !a.settings.LiquidGlass && !a.homeGlass() {
		return false
	}
	switch a.route.page {
	case pagePlaylists, pagePodcasts, pageUser,
		pagePlaylist, pageAlbum, pageDaily, pageDailyHistory, pageHomeMix, pageArtist, pagePodcast, pageStyle, pageFM, pageDownloads:
		return true
	}
	return false
}

// Home, library and detail pages share one fading backdrop behind the shell controls.
func (a *app) frostedPageTop(c *ui.Context, top float32, home, blur bool, coverTint ui.Color) {
	width, _ := c.Size()
	scale := headerScale(width)
	key, dragKey, height := "page-navigation-wash", "top-drag", top+24*scale
	surface := a.pal.bg
	topAlpha, midAlpha, fadeAlpha := float32(1), float32(.96), float32(.6)
	if home {
		key, dragKey, height = "home-navigation-wash", "home-top-drag", 112*scale
		surface = a.homeNavigationSurface()
	} else if coverTint.A != 0 {
		surface = coverTint
		if a.pal.dark {
			surface = a.pal.bg.Mix(coverTint, .28)
		}
		// Keep the colors of the full-width background visible through the frost.
		topAlpha, midAlpha, fadeAlpha = .28, .22, .12
		if a.settings.TopVeil {
			topAlpha, midAlpha, fadeAlpha = .68, .52, .20
		}
	}
	wash := ui.Box(c.Key(key)).Absolute().Top(0).Left(0).Right(0).
		Height(height).PassThrough()
	// The tint still gives the header contrast when the sidebar layout changes.
	if a.underTop && blur && !a.sidePinInMotion() {
		wash.Material(glass.Blur{Radius: 10 * scale, Mask: &ui.LinearGradient{
			From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 180,
		}})
	}
	wash.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{At: 0, Color: surface.Alpha(topAlpha)},
			{At: .42, Color: surface.Alpha(midAlpha)},
			{At: .65, Color: surface.Alpha(fadeAlpha)},
			{At: 1, Color: surface.Alpha(0)},
		}}, 0)
	})
	if !home && a.settings.TopVeil && a.pageWash.shown != nil {
		target := float32(.5)
		if a.underTop {
			target = 1
		}
		if a.motion != motionOff {
			target = wash.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
		}
		wash.Opacity(target)
	} else if a.underTop {
		wash.Opacity(edgeShown(wash, true))
	} else {
		// Do not obscure the hero after returning to the top.
		wash.Jump("shown", 0)
		wash.Opacity(0)
	}
	ui.Box(c.Key(dragKey)).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow()
}
