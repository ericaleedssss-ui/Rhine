package app

import (
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const (
	sideListExtraTop = 10
	sideRowHeight    = 40
	sideArtRowHeight = 44
	sideCoverSize    = 26
	sideGroupHeight  = 46
	sideScrollFade   = 36
)

var sideOrange = ui.Hex("#FF6B3D")
var sideBottomFade = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
var Depth float
func ColorEffect(pos vec2, color vec4) vec4 {
	return color * clamp((rectSize().y - pos.y) / Depth, 0, 1)
}`)
})

type sideRowSpec struct {
	key                              string
	oldOffset                        float32
	sizeFactor                       float32
	label, count, cover              string
	icon, activeIcon                 *ui.SVG
	route                            route
	group                            string
	album, artwork, playing, pending bool
	sizing, exiting                  bool
	action                           func()
	menu                             func() [][]menuAction
}

func (r sideRowSpec) height() float32 {
	height := r.fullHeight()
	if r.sizing {
		height *= max(0, r.sizeFactor)
	}
	return height
}

func (r sideRowSpec) fullHeight() float32 {
	switch {
	case r.group != "":
		return sideGroupHeight
	case r.artwork:
		return sideArtRowHeight
	default:
		return sideRowHeight
	}
}

type sideMetrics struct {
	width, wide, k    float32
	oldOffsetFactor   float32
	coverVeil         ui.Color
	font              string
	phase             time.Duration
	reduce, navFlight bool
	all               bool
}

func (r sideRowSpec) sizeView(v ui.Element, m sideMetrics) {
	if r.sizing {
		scale := lerp(.55, 1, max(0, r.sizeFactor))
		v.TransformOrigin((sideIconAxis-sideRowInset)/(m.wide-2*sideRowInset), .5).
			Scale(scale, scale).Opacity(clamp01(r.sizeFactor)).Clip()
	}
}

func (m sideMetrics) text(i int) float32 {
	if m.all {
		i = min(i, sideCoverCap*len(sideCollectionIDs))
	}
	return sideEase(sideFraction(m.phase, (100+9*time.Duration(i))*time.Millisecond, 320*time.Millisecond))
}

func (a *app) sidebar(c *ui.Context, surface ui.Color, paintBackdrop func(*ui.Painter, ui.Rect)) {
	s := &a.collectionSide
	now := c.Now()
	w, h := c.Size()
	u := headerScale(w)
	reduce := a.motion == motionOff || a.settings.PowerSaver || c.Preferences().ReduceMotion
	pinned := a.settings.SidebarPinned
	if s.page != a.route || !s.started {
		s.open, s.inside, s.leftAt = false, false, time.Time{}
		s.page = a.route
		s.resizing = false
		s.resetHover()
	}
	first := !s.started
	s.started = true
	top, _ := a.insets(c)
	mastTop, rowsTop := sideHeaderLayout(top)
	mastBottom := mastTop + sideTicketHeight
	all := a.settings.SidebarAll || s.showAllGroup != "" || a.settings.SidebarPlaylistOrder == "manual"
	rows := a.sideList(h, rowsTop, now, reduce)
	if s.covers.moving {
		c.AnimationFrame()
	}
	expanded := pinned || s.open
	wx, wxMoving := s.weather.view.update(now, a.sideWeatherRefresh(c, expanded), expanded, reduce)
	if wxMoving {
		c.AnimationFrame()
	}
	if all != s.wasAll || !all && s.wasExpanded && !expanded {
		a.navScroll.ScrollTo(0, 0, ui.Animation{})
	}
	if all && !s.wasAll {
		s.fullList.ScrollTo(0, ui.Start)
	}
	s.wasAll = all
	s.wasExpanded = expanded
	staggered := len(rows)
	if all {
		staggered = sideCoverCap * len(sideCollectionIDs)
	}
	limit := max(520, 420+9*time.Duration(staggered)) * time.Millisecond
	yieldAsGroup := a.headerYieldsAsGroup()
	if a.settings.SidebarHoverMerge && !yieldAsGroup {
		limit = max(limit, sideNavEnd)
	}
	phase, growing := s.expand.value(now, expanded, reduce || first && pinned, limit)
	if growing {
		c.AnimationFrame()
	}
	f := s.nav.frame
	var entries []sideNavEntry
	k := sideEase(sideFraction(phase, 0, 460*time.Millisecond))
	if yieldAsGroup {
		k = f.yieldShift
	}
	if f.group {
		entries, rows = a.sideNavRows(rows)
		k = max(k, f.shift())
	}
	wide := a.collectionSideWidth(w)
	m := sideMetrics{width: lerp(sideNarrow, wide, k), wide: wide,
		font: a.sideFont(c), k: k, phase: phase, reduce: reduce, navFlight: f.flight, all: all}
	s.railWidth = m.width
	if k < 1 {
		m.coverVeil = a.sideCoverTone(c, surface, paintBackdrop != nil).Alpha(.30 * (1 - k))
	}
	groupHeight := float32(0)
	if len(entries) > 0 {
		groupHeight = float32(len(entries))*sideRowHeight + sideNavGap
		m.oldOffsetFactor = 1 - f.shift()
	}
	board := ui.Box(c.Key("collection-sidebar")).Absolute().Left(0).Top(0).Bottom(0).
		Width(m.width).Clip().HandleInput(func(ev ui.InputEvent) bool {
		if all || ev.Kind != ui.InputScroll || ev.DX == 0 && ev.DY == 0 || s.open || pinned {
			return false
		}
		s.wheel = true
		if a.navScroll.MaxY > 0 && ev.DY != 0 {
			a.navScroll.ScrollTo(0, a.navScroll.Y+ev.DY, ui.Smooth)
		}
		return true
	})
	px, py, inside := board.PointerPosition()
	// Only the overlapping rail needs frost. A rail with its own lane
	// directly shows the original page background, with no duplicate blur.
	overlaysPage := m.width > a.sideBodyInset(w)
	veil := float32(1)
	material := a.sidebarFrost(u)
	if material.blur.Radius > 0 {
		frost := b2f(!a.sidePinInMotion())
		if overlaysPage {
			// Fade the old blur into the page tint before dropping its backdrop pass.
			frost = sideFooterTween(board, "pin-frost", frost, reduce, ui.Animation{Duration: 70 * time.Millisecond, Ease: ui.Linear})
			if frost > 0 {
				board.Material(material.blur)
				veil = lerp(1, material.veil, frost)
			}
		} else {
			board.Jump("pin-frost", frost)
		}
	}
	separator := a.sideInk().Alpha(.085)
	board.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if rowsTop < r.H {
			p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + rowsTop, W: 1, H: r.H - rowsTop}, separator, 0)
		}
	})
	var hovered sideHoverRow
	var clicked, brandClick, brandRight, holdClick bool
	board.Children(func() {
		if overlaysPage {
			// Tint with the same base and cover gradient as the page, in
			// the same coordinates, but let the blurred content through.
			tint := ui.Box(c.Key("sidebar-page-tint")).Absolute().Top(0).Bottom(0).Left(0).Right(0).
				PassThrough().Background(surface).Opacity(veil)
			if paintBackdrop != nil {
				tint.Draw(func(p *ui.Painter, _ ui.Rect) { paintBackdrop(p, ui.Rect{W: w, H: h}) })
			}
		}
		sideWeatherGlass(c.Key("sidebar-weather-glass"), wx)
		ui.Column(c.Key("sidebar-fixed-content")).Absolute().Left(0).Top(0).Bottom(0).Width(wide).Shrink(0).
			Padding(mastTop, 0, 0, 0).Children(func() {
			brandClick, brandRight = a.sideBrand(c, expanded, reduce || first && pinned)
			viewport := ui.Box(c.Key("sidebar-rows-viewport")).Margin(rowsTop-mastBottom, 0, 0, 0).
				Width(m.width).Grow(1).MinHeight(0).Clip()
			fade := sideScrollFade * k
			if all {
				fade = lerp(18, sideScrollFade, k)
			}
			if fade > 0 {
				rowsHeight := groupHeight
				for _, row := range rows {
					rowsHeight += row.height()
				}
				if rowsHeight <= h-rowsTop-sideFoot-fade {
					fade = 0
				}
			}
			if fade > 0 {
				viewport.Effect(sideBottomFade().Effect(shader.Options{Uniforms: map[string]any{"Depth": fade}}))
			}
			viewport.Children(func() {
				renderRow := func(c *ui.Context, i int) {
					item := rows[i]
					if item.group != "" {
						clicked = a.sideGroup(c, m, item) || clicked
						return
					}
					b := a.sideRow(c, m, i, item, nil)
					if b.Hovered() {
						r := b.Bounds()
						hovered = sideHoverRow{item.key, item.label, item.count, r.Y + r.H/2}
					}
					if b.Clicked() {
						clicked = true
						if item.action != nil {
							item.action()
						} else {
							a.open(item.route)
						}
					}
				}
				// The outer viewport clips at the footer. Keep the scrolling
				// surface tall enough to cover it throughout the FLIP, with
				// matching trailing padding to retain the final scroll range.
				placeScroll := func(v ui.Element) ui.Element {
					return v.Absolute().Left(0).Width(wide).Top(groupHeight).Bottom(-groupHeight).
						Translate(0, -groupHeight*(1-f.shift())).ScrollbarInsets(0, -24, 0, 0).TrackScroll(&a.navScroll)
				}
				if all {
					a.configureSidePlaylistDrag(rows)
					placeScroll(ui.List(c.Key("sidebar-collection-all"), &s.fullList, len(rows))).
						Padding(0, sideRowInset, groupHeight+fade, sideRowInset).
						ItemKey(func(i int) any { return rows[i].key }).
						Rows(func(row ui.ListRow) { renderRow(row.Context, row.Index) })
				} else {
					placeScroll(ui.Scroll(c.Key("sidebar-collection-scroll"))).Children(func() {
						ui.Column(c.Key("sidebar-collection-rows")).Width(wide).Padding(0, sideRowInset, groupHeight+fade, sideRowInset).Children(func() {
							a.sideSelection(c, m, rows)
							for i := range rows {
								renderRow(c, i)
							}
						})
					})
				}
				a.sideNavGroup(c, m, f, entries, wide, groupHeight)
			})
			holdClick = a.sideFooter(c, m, wx)
		})
		if k == 1 && (pinned || s.open) {
			a.collectionSideResize(c, w)
		}
	})
	// The wheel callback is invoked between frames, against the old tree.
	scrolled := s.wheel
	s.wheel = false
	if brandRight || holdClick {
		a.sideTogglePin(now)
		c.AnimationFrame()
	} else if brandClick {
		a.sideBrandAction(now)
		c.AnimationFrame()
	} else if s.resizing {
		s.inside, s.leftAt = true, time.Time{}
	} else {
		a.sideObserve(c, u, px, py, inside, inside && py >= mastTop && py < mastBottom, hovered, scrolled, clicked)
	}
	if s.tip && !s.open && k == 0 && hovered.key != nil {
		a.sideTip(c, m, hovered)
	}
}

func sideHeaderLayout(headerHeight float32) (mastTop, rowsTop float32) {
	center := headerHeight / 2
	return center - sideTicketHeight/2, max(sideMast+sideListExtraTop, center+sideTicketHeight/2+sideListExtraTop)
}

func (a *app) sideFont(c *ui.Context) string {
	if a.settings.Font == "" && runtime.GOOS == "windows" {
		return "Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI"
	}
	return c.Theme().Font
}

// A midtone drawn from the page works on both ends of a cover's range:
// white comes down, black lifts, and strong colors move toward the room's tint.
// The original bitmap stays cached; only the strength of this veil changes.
func (a *app) sideCoverTone(c *ui.Context, surface ui.Color, hasBackdrop bool) ui.Color {
	if hasBackdrop {
		if a.route.page == pageHome {
			s := &a.homeSections
			if current := s.backdropCurrent; current != nil {
				tint := current.tint
				if previous := s.backdropPrevious; previous != nil {
					k := ui.EaseOut(clamp01(float32(c.Now().Sub(s.backdropChanged)) / float32(homeBackdropFade)))
					tint = previous.tint.Mix(tint, k)
				}
				surface = surface.Mix(tint, .42)
			}
		} else if g := &a.pageWash; g.shown != nil {
			tint := g.shown.tint
			if g.before != nil {
				tint = g.before.tint.Mix(tint, g.mix)
			}
			surface = surface.Mix(tint, .42)
		}
	}
	return surface.Mix(ui.RGB(136, 134, 139), .44)
}

func (a *app) sideInk() ui.Color {
	if a.pal.dark {
		return a.pal.text
	}
	return ui.RGB(23, 23, 24)
}

func (a *app) sideSelection(c *ui.Context, m sideMetrics, rows []sideRowSpec) {
	y, height, selected := float32(0), float32(sideRowHeight), false
	for _, r := range rows {
		if !r.exiting && r.route != (route{}) && r.route == a.route && !a.nowPlaying {
			selected, height = true, r.height()
			y += r.oldOffset * m.oldOffsetFactor
			break
		}
		y += r.height()
	}
	plate := a.sideSelectionPlate(c.Key("sidebar-selection"), m).Height(height)
	if !selected || m.reduce || m.navFlight || a.collectionSide.covers.moving || !a.collectionSide.hasSelection {
		plate.Jump("row", y)
	} else {
		y = plate.AnimateTo("row", y, ui.Animation{Duration: 500 * time.Millisecond, Ease: sideSpring})
	}
	a.collectionSide.hasSelection = selected
	if selected {
		plate.Translate(0, y)
		a.paintSideSelection(plate)
	}
}

func (a *app) sideSelectionPlate(c *ui.Context, m sideMetrics) ui.Element {
	return ui.Box(c).Absolute().Left(sideRowInset).Top(0).Size(m.width-2*sideRowInset, sideRowHeight).Radius(11).PassThrough()
}

func (a *app) paintSideSelection(plate ui.Element) {
	ink := a.sideInk()
	plate.Background(ink.Alpha(.068)).Draw(func(p *ui.Painter, r ui.Rect) { sideTopLine(p, r, 11, .5, ink.Alpha(.06)) })
}

func sideTopLine(p *ui.Painter, r ui.Rect, radius, h float32, ink ui.Color) {
	p.Clip(r, radius, func() { p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: h}, ink, 0) })
}

type sideRowEffect struct {
	selected, clickable bool
	copy, icon          float32
}

func (a *app) sideRowInk(selected, hover bool) ui.Color {
	ink := a.sideInk()
	switch {
	case selected:
		return ink.Alpha(.9)
	case hover:
		return ink.Alpha(.88)
	case a.pal.dark:
		return ink.Alpha(.72)
	default:
		return ink.Alpha(.54)
	}
}

func (a *app) sideRow(c *ui.Context, m sideMetrics, i int, spec sideRowSpec, fx *sideRowEffect) ui.Element {
	height, full := spec.height(), spec.fullHeight()
	top := (height - full) / 2
	selected := spec.route != (route{}) && a.route == spec.route
	ink := a.sideInk()
	b := ui.ButtonBase(c.Key("side-row-" + spec.key)).Height(height).Shrink(0).Label(spec.label).FocusRing(false).
		Disabled(spec.exiting)
	b.Translate(0, spec.oldOffset*m.oldOffsetFactor)
	spec.sizeView(b, m)
	if fx != nil {
		selected = fx.selected
		b.Disabled(!fx.clickable)
	}
	hover := !b.IsDisabled() && (b.Hovered() || b.FocusVisible())
	color := a.sideRowInk(selected, hover)
	if spec.artwork && !selected && !hover && !a.pal.dark {
		color = ink.Alpha(.72)
	}
	b.Children(func() {
		if m.all && selected && fx == nil && !a.nowPlaying {
			plate := ui.Box(c.Key("selection")).Absolute().Left(0).Top(0).
				Size(m.width-2*sideRowInset, height).Radius(11).PassThrough()
			a.paintSideSelection(plate)
		}
		if hover && !selected {
			ui.Box(c.Key("hover")).Absolute().Left(0).Top(0).Size(m.width-2*sideRowInset, height).Radius(11).Background(ink.Alpha(.04)).PassThrough()
		}
		tile := ui.Box(c.Key("tile")).Absolute().Left(sideIconAxis-sideRowInset-18).Top(top).Size(36, full).Center().PassThrough()
		if fx != nil {
			tile.Opacity(fx.icon)
		}
		tile.Children(func() {
			if spec.artwork {
				corner := float32(7)
				if spec.album {
					corner = 4
				}
				ui.Box(c.Key("art-tile")).Size(sideCoverSize, sideCoverSize).PassThrough().Children(func() {
					a.coverBoxToned(c, nil, spec.cover, 96, sideCoverSize, corner, m.coverVeil)
					if spec.playing && m.k < 1 {
						ui.Box(c.Key("playing-dot")).Absolute().Right(-1).Bottom(-1).Size(5, 5).Radius(2.5).Background(sideOrange).Opacity(1 - m.k).PassThrough()
					}
				})
			} else if spec.icon != nil {
				icon := spec.icon
				if selected && spec.activeIcon != nil {
					icon = spec.activeIcon
				}
				ui.Icon(c, icon).Size(19, 19).TextColor(color)
			}
			if spec.pending {
				ui.Box(c.Key("pending-dot")).Absolute().Top(7).Right(5).Size(4, 4).Radius(2).Background(ink.Alpha(.56)).PassThrough()
			}
		})
		k := m.text(i)
		x := -6 * (1 - k)
		if fx != nil {
			x, k = 0, fx.copy
		}
		ui.Row(c.Key("row-copy")).Absolute().Left(sideTextAxis-sideRowInset).Right(18-sideRowInset).Top(top).Height(full).
			AlignItems(ui.Center).Gap(8).Translate(x, 0).Opacity(k).PassThrough().Children(func() {
			ui.Text(c, spec.label).Font(m.font).FontSize(14).FontWeight(500).LetterSpacing(.065).TextColor(color).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			if spec.playing {
				a.sidePlaying(c, m)
			} else if spec.count != "" && (hover || spec.pending) {
				ui.Text(c, spec.count).Font(homeFigureFont).FontSize(11).TextColor(ink.Alpha(.36)).SingleLine().Shrink(0)
			}
		})
	})
	if spec.menu != nil && !b.IsDisabled() {
		a.contextMenu(b, false, spec.menu, nil)
	}
	return b
}

func (a *app) sidePlaying(c *ui.Context, m sideMetrics) {
	ui.Box(c).Size(10, 10).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		meter := &a.collectionSide.meter
		if !m.reduce {
			levels, live := a.pl.Levels()
			meter.step(p.Now(), levels, live)
			if live {
				p.AnimationFrameRate(24)
			}
		}
		for i := range 3 {
			gain := float32(0)
			if !m.reduce {
				gain = meter.group(i*4, i*4+4)
			}
			h := 3 + float32(i%2)*2 + 5*clamp01(gain)
			p.Fill(ui.Rect{X: r.X + float32(i)*4, Y: r.Y + r.H - h, W: 2, H: h}, sideOrange, 1)
		}
	})
}

func (a *app) sideGroup(c *ui.Context, m sideMetrics, item sideRowSpec) (clicked bool) {
	ink := a.sideInk()
	folded := a.settings.sideFolded(item.group)
	height := item.height()
	group := ui.Row(c.Key("sidebar-section-"+item.group)).Height(height).Shrink(0).AlignItems(ui.Center).
		Translate(0, item.oldOffset*m.oldOffsetFactor)
	item.sizeView(group, m)
	group.Children(func() {
		b := ui.ButtonBase(c.Key("disclosure")).Height(height).Grow(1).MinWidth(0).
			Label(item.label).Role(ui.RoleDisclosure).Expanded(!folded).FocusRing(false).Disabled(item.exiting)
		color := ink.Alpha(.58)
		if b.Hovered() || b.FocusVisible() {
			color = ink.Alpha(.88)
		}
		b.Children(func() {
			ui.Box(c.Key("group-mark")).Absolute().Left(sideIconAxis-sideRowInset-18).Top(0).Size(36, height).Center().PassThrough().Children(func() {
				ui.Box(c.Key("group-notch")).Absolute().Left(9).Top(height/2).Size(18, 1).
					Background(color.Alpha(.31)).Opacity(1 - m.k).PassThrough()
				chevron := ui.Icon(c, iconDown).Size(14, 14).TextColor(color).Opacity(m.k)
				if folded {
					chevron.Rotate(-90)
				}
			})
			ui.Row(c.Key("group-copy")).Absolute().Left(sideTextAxis - sideRowInset).Right(0).Top(0).Height(height).
				AlignItems(ui.Center).Opacity(m.k).PassThrough().Children(func() {
				ui.Text(c, item.label).Font(m.font).FontSize(14).FontWeight(600).TextColor(color).SingleLine()
			})
		})
		if b.Clicked() {
			a.setSideFolded(item.group, !folded)
			clicked = true
			c.AnimationFrame()
		}
		expanded := a.collectionSide.showAllGroup == item.group
		if m.k == 1 && !item.exiting && !folded && (expanded || item.count != "" && item.group != "albums") {
			label, icon := "在侧栏展开"+item.label, iconDown
			if expanded {
				label = "收起侧栏预览"
			}
			if iconButton(c.Key("inline"), icon, 12, color, label).Size(24, height).Clicked() {
				if expanded {
					a.collectionSide.showAllGroup = ""
				} else {
					a.collectionSide.showAllGroup = item.group
				}
				clicked = true
				c.AnimationFrame()
			}
		}
		if item.action == nil || m.k == 0 {
			return
		}
		label := fmt.Sprintf("查看全部%s（%s）", item.label, item.count)
		all := ui.ButtonBase(c.Key("all")).Height(height).Shrink(0).Padding(0, 18-sideRowInset, 0, 8).Gap(3).
			AlignItems(ui.Center).Opacity(m.k).Disabled(m.k < 1 || item.exiting).Label(label).FocusRing(false)
		linkInk := ink.Alpha(.56)
		if all.Hovered() || all.FocusVisible() {
			linkInk = ink.Alpha(.88)
		}
		all.Children(func() {
			ui.Text(c, "全部").Font(m.font).FontSize(12).TextColor(linkInk).SingleLine()
			ui.Icon(c, iconForward).Size(9, 9).TextColor(linkInk)
		})
		if all.Clicked() {
			item.action()
			clicked = true
			c.AnimationFrame()
		}
	})
	return clicked
}

func (a *app) sideTip(c *ui.Context, m sideMetrics, row sideHoverRow) {
	b := ui.Row(c.Key("sidebar-row-tip")).Absolute().Left(m.width + 8).Top(0).Height(26).PaddingX(9).Gap(7).
		AlignItems(ui.Center).Radius(8).Background(ui.RGB(30, 31, 36).Alpha(.86)).PassThrough()
	y := row.y - 13
	if m.reduce {
		b.Jump("tip-y", y)
	} else {
		y = b.AnimateTo("tip-y", y, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut})
	}
	b.Translate(0, y).Children(func() {
		ui.Text(c, row.label).Font(m.font).FontSize(12).FontWeight(500).TextColor(white).SingleLine()
		if row.count != "" {
			ui.Text(c, row.count).Font(m.font).FontSize(12).FontWeight(500).TextColor(white.Alpha(.55)).SingleLine()
		}
	})
}

func sideCount(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (a *app) sideToolRow(id string) sideRowSpec {
	it, _ := sideItemOf(id)
	p := sideToolPages[id]
	r := sideRowSpec{key: id, label: it.label, icon: it.icon, route: route{page: p}}
	if icons, ok := sideToolIcons[id]; ok {
		r.icon, r.activeIcon = icons[0], icons[1]
	}
	switch p {
	case pageDownloads:
		n := len(a.downloadQueue)
		if a.downloadJob != nil {
			n++
		}
		r.pending = n > 0
		if n == 0 {
			n = len(a.downloads)
		}
		r.count = sideCount(n)
	case pageCloud:
		if d := a.cloud.drive; d != nil {
			r.count = sideCount(len(d.Tracks))
		}
	}
	return r
}

var sideToolPages = map[string]pageKind{
	"charts": pageCharts, "downloads": pageDownloads, "local": pageLocalLibrary, "recent": pageRecent, "cloud": pageCloud,
}

// Shapes come from the glass prototype (v9.js); the two weights are selected
// without rebuilding or scaling the icon's paths during the width animation.
var sideToolIcons = func() map[string][2]*ui.SVG {
	paths := map[string]string{
		"charts":    `<path d="M6 19v-7M12 19V5M18 19v-4"/>`,
		"downloads": `<path d="M12 4.5v10M7.5 10.5L12 15l4.5-4.5M5.5 19.5h13"/>`,
		"local":     `<rect x="4.5" y="4.5" width="15" height="15" rx="4"/><circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r=".6" fill="currentColor"/>`,
		"recent":    `<circle cx="12" cy="12" r="7.5"/><path d="M12 8v4l2.8 1.8"/>`,
		"cloud":     `<path d="M7.5 18h9.5a3.8 3.8 0 0 0 .4-7.6A5.6 5.6 0 0 0 6.6 11a3.5 3.5 0 0 0 .9 7z"/>`,
	}
	out := make(map[string][2]*ui.SVG, len(paths))
	for id, shape := range paths {
		var icons [2]*ui.SVG
		for i, weight := range []string{"1.5", "1.7"} {
			icons[i] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + weight + `" stroke-linecap="round" stroke-linejoin="round">` + shape + `</svg>`))
		}
		out[id] = icons
	}
	return out
}()
