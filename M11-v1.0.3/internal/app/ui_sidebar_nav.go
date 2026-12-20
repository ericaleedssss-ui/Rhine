package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	sideNavLeg       = 520 * time.Millisecond
	sideNavDelay     = 28 * time.Millisecond
	sideNavEnd       = sideNavLeg + (headerSlots-1)*sideNavDelay
	sideNavGap       = 13
	sideSubpageFade  = 300 * time.Millisecond
	sideSubpageSlide = 440 * time.Millisecond
)

var sideSubpageOpacityEase = ui.CubicBezier(.25, .1, .25, 1)

type sideNavFrame struct {
	phase                             time.Duration
	group, flight, forward            bool
	interactive, hoverExpanded        bool
	pinTakeover                       bool
	capsule, fade, occluded, pinShift float32
	yielding                          bool
	yieldShift                        float32
}

func (f sideNavFrame) shift() float32 {
	if f.yielding {
		return f.yieldShift
	}
	return sideEase(sideFraction(f.phase, 0, 460*time.Millisecond))
}

func (f sideNavFrame) leg(i int) float32 {
	return sideFraction(f.phase, time.Duration(i)*sideNavDelay, sideNavLeg)
}

type sideNavState struct {
	ready, pinned, pinMotion, hovering bool
	subpage                            bool
	pin                                sideTravel
	yieldFade, yieldSlide              sideTravel
	occluded                           float32
	frame                              sideNavFrame
	copies                             [headerTabCount]sideNavCopy
	ghosts                             [headerSlots]sideNavGhost
}

func (a *app) headerYieldsAsGroup() bool {
	switch a.route.page {
	case pagePlaylist, pageDaily:
		return false
	}
	return a.headerHasBack()
}

// The passive fade and optional hover merge read the rail's existing clock.
// Pin changes can start (or reverse) mid-hover and then own the handoff clock.
func (a *app) prepareSidebarNav(c *ui.Context) {
	s := &a.collectionSide
	n := &s.nav
	now := c.Now()
	pinned := a.settings.SidebarPinned
	reduce := a.motion == motionOff || a.settings.PowerSaver || c.Preferences().ReduceMotion
	open := s.page == a.route && s.open
	if a.headerYieldsAsGroup() {
		expanded := pinned || open
		snap := reduce || !n.ready || pinned && n.pinned && !n.subpage
		fade, fading := n.yieldFade.value(now, expanded, snap, sideSubpageFade)
		slide, sliding := n.yieldSlide.value(now, expanded, snap, sideSubpageSlide)
		active := expanded || slide > 0
		n.frame = sideNavFrame{
			group: active, yielding: active, forward: expanded, interactive: !active,
			hoverExpanded: !pinned && open,
			capsule:       1 - sideSubpageOpacityEase(sideFraction(fade, 0, sideSubpageFade)),
			yieldShift:    sideTicketEase(sideFraction(slide, 0, sideSubpageSlide)),
		}
		n.ready, n.pinned, n.subpage = true, pinned, true
		n.pinMotion, n.hovering, n.occluded = false, false, 0
		if fading || sliding {
			c.AnimationFrame()
		}
		return
	}
	if n.subpage {
		n.subpage = false
		n.yieldFade, n.yieldSlide = sideTravel{}, sideTravel{}
	}

	hoverPhase := time.Duration(0)
	if pinned || s.page != a.route {
		n.hovering = false
	} else if open {
		n.hovering = true
	}
	if n.hovering {
		hoverPhase = s.expand.position(now)
		if !open && hoverPhase == 0 {
			n.hovering = false
		}
	}
	if reduce {
		hoverPhase = 0
		if open {
			hoverPhase = sideNavEnd
		}
	}
	f := sideNavFrame{interactive: true, capsule: 1, hoverExpanded: !pinned && (open || hoverPhase > 0)}
	switch {
	case pinned:
		f.group, f.forward, f.phase = true, true, sideNavEnd
	case a.settings.SidebarHoverMerge:
		f.group, f.forward, f.phase = open || hoverPhase > 0, open, min(hoverPhase, sideNavEnd)
	default:
		f.fade = sideEase(sideFraction(hoverPhase, 0, 460*time.Millisecond))
	}
	if n.ready && n.pinned != pinned && !reduce {
		from := n.frame.phase
		if n.pinMotion {
			from = n.pin.position(now)
		} else if pinned && !n.frame.group {
			n.occluded = n.frame.fade
		}
		to := time.Duration(0)
		if pinned {
			to = sideNavEnd
		}
		n.pin = sideTravel{from: from, to: to, at: now}
		n.pinMotion = from != to
		if n.pinMotion {
			// The frame clock also clamps to the endpoint on a dropped frame.
			// Arm a final wakeup so ownership never depends on a tween callback.
			c.After(absSideTime(to-from) + 60*time.Millisecond)
		}
	}
	n.ready, n.pinned = true, pinned
	if n.pinMotion {
		v := n.pin.position(now)
		if reduce || v == n.pin.to {
			n.pinMotion = false
			n.occluded = 0
		} else {
			f.group, f.forward, f.phase, f.fade = true, pinned, v, 0
			f.occluded = n.occluded
			if !pinned {
				// A quick reversal from fade mode must still return to a visible capsule.
				f.occluded *= sideFraction(v, 0, min(n.pin.from, 150*time.Millisecond))
			}
			c.AnimationFrame()
		}
	}
	if f.group {
		f.flight = f.phase < sideNavEnd
		f.capsule = (1 - sideEase(sideFraction(f.phase, 0, 230*time.Millisecond))) * (1 - f.occluded)
		if pinned || n.pinMotion {
			f.pinTakeover = true
			f.pinShift = sideTicketEase(sideFraction(f.phase, 0, 300*time.Millisecond))
			f.capsule = (1 - f.pinShift) * (1 - f.occluded)
		}
	} else {
		f.capsule = 1 - f.fade
	}
	f.interactive = !pinned && !open && !f.group && f.fade == 0
	n.frame = f
}

var sideNavTool = [headerTabCount]string{
	headerCharts: "charts", headerDownloads: "downloads", headerLocal: "local", headerRecent: "recent", headerCloud: "cloud",
}

func sideNavLabel(id headerTab) string {
	if item, ok := sideItemOf(sideNavTool[id]); ok {
		return item.label
	}
	if id == headerMine {
		return "我的主页"
	}
	return headerTabs[id].title
}

func (a *app) headerTabRoute(id headerTab) route {
	r := route{page: headerTabs[id].page}
	if id == headerMine && a.profile != nil {
		r.ref = accountRef(a.profile.ID)
	}
	return r
}

func (a *app) headerTabSelected(id headerTab) bool {
	switch id {
	case headerMine:
		return a.profile != nil && a.route == a.headerTabRoute(id)
	case headerPodcasts:
		return a.route.page == pagePodcasts || a.route.page == pagePodcast
	default:
		return a.route.page == headerTabs[id].page
	}
}

func (a *app) openHeaderTab(id headerTab) {
	a.accountOpen = false
	if id == headerMine && a.profile == nil {
		a.openLogin()
		return
	}
	a.open(a.headerTabRoute(id))
}

type sideNavEntry struct {
	id   headerTab
	slot int
	row  sideRowSpec
}

// Build the group in capsule order. Only tools represented in the group are
// removed. Keep their old offsets so the rest of the collection doesn't jump.
func (a *app) sideNavRows(rows []sideRowSpec) (entries []sideNavEntry, tools []sideRowSpec) {
	order := a.settings.headerTabOrder()
	for i, id := range order {
		if id == headerHome {
			continue
		}
		r := sideRowSpec{}
		if key := sideNavTool[id]; key != "" {
			r = a.sideToolRow(key)
		} else {
			switch id {
			case headerPlaylists:
				r.icon = iconNote
			case headerFM:
				r.icon = iconRadio
			case headerPodcasts:
				r.icon = iconPodcast
			case headerMine:
				r.icon = iconUser
			}
		}
		r.key, r.label, r.route = "nav-"+strconv.Itoa(int(id)), sideNavLabel(id), a.headerTabRoute(id)
		r.action = func() { a.openHeaderTab(id) }
		r.menu = func() [][]menuAction { return a.headerNavMenu(id) }
		entries = append(entries, sideNavEntry{id, i, r})
	}
	tools = rows[:0]
	var removed float32
	for _, row := range rows {
		skip := false
		for _, e := range entries {
			if key := sideNavTool[e.id]; key != "" && row.key == key {
				skip = true
				break
			}
		}
		if skip {
			removed += sideRowHeight
		} else {
			row.oldOffset = removed
			tools = append(tools, row)
		}
	}
	return
}

func (a *app) sideNavGroup(c *ui.Context, m sideMetrics, f sideNavFrame, entries []sideNavEntry, wide, height float32) {
	if len(entries) == 0 {
		return
	}
	group := ui.Column(c.Key("sidebar-top-nav")).Absolute().Top(0).Left(0).Width(wide).PaddingX(sideRowInset)
	if f.yielding {
		group.Height(height * f.yieldShift).Clip()
	}
	group.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputScroll && ev.DY != 0 && a.navScroll.MaxY > 0 {
			a.navScroll.ScrollTo(0, a.navScroll.Y+ev.DY, ui.Smooth)
			return true
		}
		return false
	}).Children(func() {
		for i, e := range entries {
			landed := f.leg(e.slot) >= 1
			selected := a.headerTabSelected(e.id) && !a.nowPlaying
			if selected && (landed || f.yielding) {
				plate := a.sideSelectionPlate(c.Key("nav-selection"), m).Translate(0, float32(i)*sideRowHeight)
				if f.yielding {
					plate.Opacity(m.text(i))
				}
				a.paintSideSelection(plate)
			}
			fx := sideRowEffect{selected: selected, copy: 0, clickable: f.forward && landed,
				icon: sideEase(sideFraction(f.phase, time.Duration(e.slot)*sideNavDelay+sideNavLeg*35/100, 260*time.Millisecond))}
			if landed {
				fx.copy = 1
			}
			if f.yielding {
				fx.clickable = f.forward && f.yieldShift == 1
				fx.copy, fx.icon = m.text(i), 1
			}
			if a.sideRow(c, m, i, e.row, &fx).Clicked() {
				e.row.action()
			}
		}
		divider := ui.Box(c.Key("nav-divider")).Height(sideNavGap).Shrink(0).PassThrough()
		if !f.yielding {
			divider.Opacity(sideEase(sideFraction(f.phase, 150*time.Millisecond, 220*time.Millisecond)))
		}
		divider.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 12, Y: r.Y + r.H/2, W: r.W - 24, H: 1}, a.sideInk().Alpha(.14), 0)
		})
	})
}

type sideNavCopyKey struct {
	headerFont, sideFont string
	headerSize, sideSize float32
	weight               int
}

type sideNavCopy struct {
	key                sideNavCopyKey
	header, side       *ui.TextLayout
	height, sideHeight float32
}

type sideNavGhost struct {
	copy               sideNavCopy
	from, to           ui.Point
	headerInk, sideInk ui.Color
	progress           float32
	home               bool
}

func (a *app) captureSidebarNav(c *ui.Context, fromX, height, u float32, ink ui.Color) {
	n := &a.collectionSide.nav
	_, rowsTop := sideHeaderLayout(height)
	x, row := fromX+15*u, 0
	font, sideFont := c.Theme().Font, a.sideFont(c)
	for i, id := range a.settings.headerTabOrder() {
		selected, weight, color := a.headerTabSelected(id), 400, ink
		if selected {
			weight, color = 600, sideOrange
		}
		label := headerTabs[id].label
		source := ui.Span{Text: label, Font: font, Size: 13 * u, Weight: weight}
		w, _ := c.MeasureText(0, source)
		if id == headerHome && n.frame.pinTakeover {
			n.ghosts[i] = sideNavGhost{}
			x += w + 26*u
			continue
		}
		key := sideNavCopyKey{font, sideFont, 13 * u, 14, weight}
		copy := &n.copies[id]
		if copy.header == nil || copy.key != key {
			*copy = sideNavCopy{key: key, header: ui.ShapeText(label, ui.Font{Family: font, Size: key.headerSize, Weight: weight}, 0)}
			if id == headerHome {
				// Crossfade a pre-shaped 60% version instead of scaling glyphs every frame.
				copy.side = ui.ShapeText(label, ui.Font{Family: font, Size: .6 * key.headerSize, Weight: weight}, 0)
			} else {
				span := ui.Span{Text: sideNavLabel(id), LetterSpacing: .065}
				copy.side = ui.ShapeRichText([]ui.Span{span}, ui.Font{Family: sideFont, Size: key.sideSize, Weight: 500}, 0)
			}
			_, copy.height = copy.header.Size()
			_, copy.sideHeight = copy.side.Size()
		}
		dest := ui.Point{X: sideTextAxis, Y: rowsTop + (float32(row)+.5)*sideRowHeight}
		if id == headerHome {
			dest = ui.Point{X: sideTicketLeft + sideTicketWidth/2, Y: height / 2}
		} else {
			row++
		}
		n.ghosts[i] = sideNavGhost{*copy, ui.Point{X: x, Y: height / 2}, dest, color, a.sideRowInk(selected, false), n.frame.leg(i), id == headerHome}
		x += w + 26*u
	}
}

func (a *app) paintSidebarNavFlight(c *ui.Context) {
	n := &a.collectionSide.nav
	if !n.frame.flight {
		return
	}
	ghosts, occluded, capsule := n.ghosts, n.frame.occluded, n.frame.capsule
	ui.Box(c.Key("sidebar-nav-flight")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, _ ui.Rect) {
		for _, g := range ghosts {
			if g.progress >= 1 || g.copy.header == nil {
				continue
			}
			k := sideEase(g.progress)
			x, y := lerp(g.from.X, g.to.X, k), lerp(g.from.Y, g.to.Y, k)
			blend := sideEase(clamp01((g.progress - .16) / .68))
			alpha := 1 - occluded*(1-clamp01(g.progress/.28))
			if g.progress == 0 {
				alpha = max(0, alpha-capsule)
			}
			if g.home {
				alpha *= 1 - sideEase(clamp01((g.progress-.48)/.52))
				g.sideInk = g.headerInk
			}
			if blend < 1 && alpha > 0 {
				p.TextLayout(g.copy.header, x, y-g.copy.height/2, g.headerInk.Alpha(alpha*(1-blend)))
			}
			if blend > 0 && alpha > 0 {
				p.TextLayout(g.copy.side, x, y-g.copy.sideHeight/2, g.sideInk.Alpha(alpha*blend))
			}
		}
	})
}
