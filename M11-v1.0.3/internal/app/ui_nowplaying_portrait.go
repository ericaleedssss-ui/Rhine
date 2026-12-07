package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const (
	npPortraitEnter = 1.2
	npPortraitLeave = 1.1
)

func (a *app) npPortraitView(w, h float32) bool {
	ratio := float32(npPortraitEnter)
	if a.more.npPortrait {
		ratio = npPortraitLeave
	}
	a.more.npPortrait = h > w*ratio
	return a.more.npPortrait
}

func (a *app) npPortraitBody(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool, calm float32) {
	pad := min(42, w*0.07)
	right := pad + a.npDrawer*npDrawerWidth(w)
	cover := min(w*0.28, h*0.23, npSideMax(w))
	a.more.npPaneW = max(1, w-pad-right)
	page := ui.Column(c.Key("np-portrait")).Grow(1).MinHeight(0).Padding(0, right, 34, pad)
	page.Children(func() {
		ui.Row(c.Key("np-head")).Height(max(cover, 188)).Gap(min(24, w*0.04)).AlignItems(ui.Center).Children(func() {
			a.npCover(c, tr, art, cover)
			ui.Column(c.Key("np-head-controls")).Grow(1).MinWidth(0).Gap(9).Children(func() {
				ui.Column(c.Key("np-info")).Gap(4).TextColor(white).Children(func() { a.npInfo(c, tr, 22) })
				a.npFold(c, "np-portrait-song-actions", calm, func() {
					ui.Row(c).Gap(8).Children(func() {
						a.npActions(c, tr, 18)
						a.npSongMenu(c.Key("more"), tr, 18, white.Alpha(0.7))
					})
				})
				scrub := a.npScrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				a.npSpot.scrub = scrub.LayoutBounds()
				a.flown(scrub)
				a.npTimes(c, tr, calm)
				npFade(ui.Row(c.Key("np-portrait-actions")).Gap(12).AlignItems(ui.Center), calm).Children(func() {
					a.npTransport(c, white, 24)
					a.npSpot.play = a.playSpot
				})
				a.npFold(c, "np-portrait-volume", calm, func() {
					a.npVolume(c, max(120, w-cover-pad-right-36), white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5), white.Alpha(0.45), accent)
				})
			})
		})
		tabs := npFade(ui.Row(c.Key("np-portrait-tabs")).Height(npTabsHeight).Gap(10).AlignItems(ui.Center), calm)
		reveal(tabs, pointerIn).Children(func() { a.paneTabs(c, tabs) })
		pane := ui.Column(c.Key("np-portrait-pane")).Grow(1).MinHeight(0).MinWidth(0).Margin(14, 0, 0, 0)
		tools := lyricToolsNone
		pane.Children(func() {
			if a.more.listening.active {
				a.listeningPane(c, tr)
				return
			}
			tools = a.npPaneBody(c, tr, h)
		})
		if tools != lyricToolsNone && calm < 0.5 {
			p, pg := pane.LayoutBounds(), page.LayoutBounds()
			if p.H > 0 {
				a.lyricTools(c, tr.ID, ui.Rect{X: p.X - pg.X, Y: p.Y + p.H - pg.Y + 4, W: p.W}, tools)
			} else {
				c.After(16 * time.Millisecond)
			}
		}
	})
}

// The drum the perspective lyrics go round, laid out tall: the lines are
// laid out flat, down the pane, and each is drawn where it would be on a
// drum whose front is level with the line sung, npDrumFocus of the way down
// the pane, its axis across it. A line a distance s down from the front
// would be an angle s/r round: drawn r·sin of it from the front, turned
// as far away, smaller as far as it went back, fainter the further round
// it is, and gone over the top or under the foot. It turns away as a
// face of the drum seen square on does, squashed to the cosine of its
// angle: each line turned in 3D about its own axis drew elsewhere than
// it was hit.
const (
	npDrumFocus = 0.4  // how far down the pane the line sung is
	npDrumDepth = 1100 // the distance the drum is seen from
	npDrumMost  = 1.45 // the furthest round a line is drawn, in radians
)

// npDrumRadius is the drum's radius for lines size high, the tilt the
// listener set (0 to 2) and room, how far the pane runs over the line
// sung: at the usual tilt each line goes about a tenth of a right angle
// further round than the one before it, at the most about a fifth; at
// none, the drum is flat. A window taller than the drum at the usual tilt
// reaches makes it larger, as much at every tilt, for its lines to fill
// the pane rather than leave it bare over and under them.
func npDrumRadius(size, tilt, room float32) float32 {
	pitch := size*1.25 + 26 // a line and the room about it
	usual := pitch / 0.16
	// Lines are gone a little short of the drum's top (npDrumAt's light).
	grow := max(1, room/(usual*0.95))
	return grow * pitch / max(0.01, 0.16*tilt)
}

// npDrumPose is where a line goes on the drum: shift is how far to move
// it from where it was laid out, scale how much smaller it is for being
// further back, squash how much shorter for turning away, and light how
// much of it shows.
type npDrumPose struct {
	shift, scale, squash, light float32
}

// npDrumAt is the pose of a line laid out s below the drum's front (above
// it, negative), on a drum r in radius.
func npDrumAt(s, r float32) npDrumPose {
	th := max(-npDrumMost, min(npDrumMost, s/r))
	sin, cos := math.Sincos(float64(th))
	y := r * float32(sin)
	back := r * (1 - float32(cos))
	return npDrumPose{
		shift:  y - s,
		scale:  npDrumDepth / (npDrumDepth + back),
		squash: float32(cos),
		light:  clamp01(1 - abs32(th)/npDrumMost*1.15),
	}
}
