package app

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Panes are what floats over the app: menus, popovers, dialogs, toasts and
// the settings. All take their look from pane, so that they are of one
// material, dark glass or, with settings.GlassPanels off, plain.

// A paneInk holds the colors of what is on a pane.
type paneInk struct {
	text, muted, faint ui.Color
	hover, press, line ui.Color
}

// inkOn returns the colors for a pane, white where it is dark. onDark is for
// a pane over Now Playing, which is dark whatever the theme.
func (a *app) inkOn(onDark bool) paneInk {
	if onDark || a.pal.dark {
		return paneInk{white, white.Alpha(0.6), white.Alpha(0.42), white.Alpha(0.1), white.Alpha(0.16), white.Alpha(0.1)}
	}
	ink := ui.Hex("#1d1d1f")
	return paneInk{ink, ink.Alpha(0.62), ink.Alpha(0.42), ink.Alpha(0.07), ink.Alpha(0.12), ink.Alpha(0.1)}
}

// pane gives e the look of a pane, rounded by radius. Glass lightens what
// shows through in a light theme: a dark pane there takes more of its tint.
func (a *app) pane(e ui.Element, radius float32, onDark bool) ui.Element {
	// Rhine: use a 20 px corner on large panels.
	e.Shadow(0, 18, 44, -12, ui.RGBA(0, 0, 0, 0.45))
	return a.paneSurface(e, radius, onDark)
}

func (a *app) dialogPane(e ui.Element, radius float32, onDark bool) ui.Element {
	return a.pane(e, radius, onDark)
}

func (a *app) paneSurface(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Radius(min(radius, 20))
	dark := onDark || a.pal.dark
	place := glassMenu
	if a.dialogMaterial {
		place = glassDialog
	}
	choice := a.settings.glassChoice(place)
	plain := choice == glassDefault || a.opaqueGlass
	if !plain && choice == glassLiquid {
		g := a.liquidGlass()
		g.dark, g.surface = dark, true
		return e.Material(g).Border(.5, a.inkOn(onDark).line)
	}
	switch {
	// Rhine: dark and light popup backgrounds follow the chosen theme pane color.
	case plain && dark:
		return e.Background(a.paneOverDark()).Border(0.5, white.Alpha(0.12))
	case plain:
		return e.Background(a.pal.pane).Border(0.5, ui.RGBA(0, 0, 0, 0.12))
	case a.pal.dark:
		return e.Material(glass.Glass{Tint: ui.Hex("#232327").Alpha(0.62)}).Border(0.5, white.Alpha(0.14))
	case onDark:
		return e.Material(glass.Glass{Tint: ui.Hex("#232327").Alpha(0.86)}).Border(0.5, white.Alpha(0.14))
	}
	return e.Material(glass.Glass{Tint: ui.Hex("#f6f6f8").Alpha(0.58)}).Border(0.5, ui.RGBA(0, 0, 0, 0.1))
}

// A menuAction is a row of a menu: what it does, or more rows it opens.
type menuAction struct {
	label      string // what it says, in full
	playlistID int64
	pictured   bool
	cover      string
	key        any
	// title and note say it in two parts where there is room for them: the
	// name of what it opens, and what kind of thing that is.
	title, note string
	icon        *ui.SVG
	checked     bool
	danger      bool
	tag, locked string
	do          func()
	sub         [][]menuAction
}

// paneMenu is the menu open, one at a time, in a pane of its own over all:
// behind a button, or where the pointer pressed.
type paneMenu struct {
	open        bool
	from        ui.Rect
	x, y        float32
	up          float32 // what it rises from, where there is no room below y
	onDark      bool
	groups      [][]menuAction
	head        func(c *ui.Context, ink paneInk)
	sub         *menuAction // what shows in place of groups, if anything
	anchor      ui.Handle   // the control it opens under, for a window that changes size
	anchored    bool
	closedAt    time.Time // when a press outside closed it
	native      *mygo.Window
	stageStyle  bool // keep the rhythm menu and its anchor in Now Playing
	width       float32
	sourceID    uint64
	source      ui.Handle
	sourceAt    ui.Rect
	nowPlaying  bool
	songMenu    bool
	query       string
	playerGlass bool
}

// menuWidth is how wide a menu is; the heights are what its rows take, to
// place it before it is built.
const (
	menuWidth      = 268 // Rhine: menu rows use a 39 px pitch and 14 px corners.
	menuRowHeight  = 39
	menuLineHeight = 9
	menuHeadHeight = 66
	menuListHeight = 300
)

// height returns how tall m shows.
func (m *paneMenu) height() float32 {
	rows := func(groups [][]menuAction) float32 {
		h := float32(0)
		for i, g := range groups {
			if i > 0 {
				h += menuLineHeight
			}
			h += float32(len(g)) * menuRowHeight
		}
		return h
	}
	if m.sub != nil {
		return 12 + menuRowHeight + menuLineHeight + min(rows(m.sub.sub), menuListHeight)
	}
	h := 12 + rows(m.groups)
	if m.head != nil {
		h += menuHeadHeight
	}
	return h
}

// openMenu opens a menu at x, y, rising from up where there is no room below.
func (a *app) openMenu(x, y, up float32, onDark bool, groups [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	if a.menu.native != nil {
		a.menu.native.Close()
	}
	a.menu = paneMenu{open: true, from: ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, x: x, y: y, up: up, onDark: onDark, groups: groups, head: head}
	a.redraw()
}

// menuBelow opens a menu under b, a button, unless the press on b just closed
// it: a click on a button of an open menu closes it, as a press outside it.
func (a *app) menuBelow(b ui.Element, onDark bool, groups [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	if time.Since(a.menu.closedAt) < 300*time.Millisecond {
		return
	}
	r := b.Bounds()
	a.openMenu(r.X, r.Y+r.H+8, r.Y-8, onDark, groups, head)
	b.Bind(&a.menu.anchor)
	a.menu.anchored = true
	a.menu.from = r
	a.menu.playerGlass = !a.nowPlaying && a.inPlayerBar(r)
}

// contextMenu opens a menu where the secondary button presses el.
func (a *app) contextMenu(el ui.Element, onDark bool, groups func() [][]menuAction, head func(c *ui.Context, ink paneInk)) {
	if a.menu.open && a.menu.sourceID != 0 && a.menu.sourceID == el.ID() {
		el.Bind(&a.menu.source)
	}
	if !el.RightClicked() {
		return
	}
	if a.menu.open {
		a.menu.open, a.menu.sub = false, nil
		a.redraw()
		return
	}
	// Asked only now: an element asking for the pointer is built each time
	// it moves over it, which over the rows of a list adds up.
	x, y, _ := el.PointerPosition()
	x, y = el.LocalToWindow(x, y)
	a.openMenu(x, y, y, onDark, groups(), head)
	el.Bind(&a.menu.source)
	a.menu.sourceID = el.ID()
	a.menu.sourceAt = el.LayoutBounds()
}

// menuOverlay builds the menu open, if one is.
func (a *app) menuOverlay(c *ui.Context) {
	m := &a.menu
	if m.open && m.sourceAt.H > 0 {
		if source := c.Resolve(m.source); source.Valid() {
			b := source.LayoutBounds()
			if b.H > 0 && (abs32(b.X-m.sourceAt.X) > 2 || abs32(b.Y-m.sourceAt.Y) > 2) {
				m.open, m.sub = false, nil
			}
		}
	}
	const growKey = "context-menu"
	fly := !m.nowPlaying && !m.stageStyle && a.motion != motionOff && m.native == nil
	stage := a.growKeep(growKey)
	stage.ready = true // the menu computes its height before laying out its rows
	k := a.growK(c, growKey, fly && m.open, growOpen)
	if !m.open {
		if m.native != nil {
			m.native.Close()
		}
		if !fly || k <= growGone || stage.full.W == 0 {
			return
		}
	}
	if m.open && m.anchored {
		r := m.anchor.Bounds(c)
		if e := c.Resolve(m.anchor); e.Valid() {
			r = e.LayoutBounds()
		}
		if r.W <= 0 || r.H <= 0 {
			m.open, m.sub = false, nil
			if m.native != nil {
				m.native.Close()
			}
			return
		}
		m.from = r
		m.x, m.y, m.up = r.X, r.Y+r.H+8, r.Y-8
	}
	// Rhine: Windows menus use the DWM backdrop provided by MyGo flyouts.
	if m.open && !fly && !m.nowPlaying && !m.songMenu && !m.playerGlass && runtime.GOOS == "windows" && a.win != nil && a.settings.glassChoice(glassMenu) == glassFrosted && !a.opaqueGlass {
		if m.native == nil {
			_, height := c.Size()
			a.openAcrylicMenu(m, height)
		}
		return
	}
	w, h := c.Size()
	ink := a.inkOn(m.onDark)
	if m.playerGlass && a.settings.LiquidGlass {
		ink = a.playerGlassInk()
	}
	width := m.width
	if width == 0 {
		width = menuWidth
	}
	x, y := min(max(m.x, 8), w-width-8), m.y
	tall := min(m.height(), max(1, h-16))
	if m.nowPlaying || m.songMenu {
		tall = m.detailHeight(h)
	}
	if y+tall > h-8 {
		y = max(m.up-tall, 8)
	}
	full := ui.Rect{X: x, Y: y, W: width, H: tall}
	if fly && m.open {
		stage.full = full
	} else if fly {
		full = stage.full
	}
	ui.Overlay(c, func() {
		if fly {
			a.growingMenu(c, m, ink, full, k)
			return
		}
		// Fixed geometry for the Now Playing menu and reduced-motion system flyouts.
		originY := float32(0)
		if y != m.y {
			originY = 1
		}
		panel := ui.Column(c.Key("pane-menu")).Absolute().Left(x).Top(y).Width(width).Padding(6).Gap(1).TextColor(ink.text).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单").TransformOrigin(clamp01((m.x-x)/width), originY)
		a.paneMotion(panel)
		if m.playerGlass && a.settings.LiquidGlass {
			a.playerPane(panel, 20)
		} else {
			a.pane(panel, 20, m.onDark)
		}
		panel.Children(func() {
			if m.nowPlaying {
				a.npMenuContent(c, m, ink, h)
			} else {
				a.menuContent(c, m, ink, tall)
			}
		})
		dismissMenu(panel, m)
	})
}

// growingMenu keeps the menu's rows at their final coordinates while its
// surface expands out of the trigger. Only the surface is drawn on exit.
func (a *app) growingMenu(c *ui.Context, m *paneMenu, ink paneInk, full ui.Rect, k float32) {
	r, radius := full, float32(20)
	if a.motion == motionFull {
		r = lerpRect(m.from, full, clamp01(k))
		radius = lerp(min(m.from.W, m.from.H)/2, radius, clamp01(k))
	}
	moving := k < .999
	pane := ui.Box(c.Key("pane-menu-shape")).Absolute().Left(r.X).Top(r.Y).Width(r.W)
	if moving {
		pane.Height(r.H).Clip().Opacity(smoothstep(0, .3, k))
	}
	if m.playerGlass && a.settings.LiquidGlass {
		a.playerPane(pane, radius)
	} else {
		a.pane(pane, radius, m.onDark)
	}
	if !m.open {
		pane.PassThrough()
		return
	}
	pane.Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
	pane.Children(func() {
		body := ui.Column(c.Key("pane-menu-content")).Width(full.W).Padding(6).Gap(1).TextColor(ink.text)
		if moving {
			body.Absolute().Left(full.X - r.X).Top(full.Y - r.Y).Opacity(popupContentShown(k, true))
		}
		body.Children(func() { a.menuContent(c, m, ink, full.H) })
	})
	dismissMenu(pane, m)
}

func (a *app) dismissMenuOnInput(ev ui.InputEvent) bool {
	if !a.menu.open || ev.Kind != ui.InputPointerDown || ev.Button != 1 {
		return false
	}
	a.menu.open, a.menu.sub = false, nil
	a.redraw()
	return true
}

func dismissOnRightPress(dismiss func()) func(ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		if ev.Button == 1 && ev.Kind == ui.InputPointerDown {
			dismiss()
			return true
		}
		return false
	}
}

func dismissMenu(panel ui.Element, m *paneMenu) {
	panel.HandleInput(dismissOnRightPress(func() { m.open, m.sub = false, nil }))
	switch {
	case panel.PressedOutside():
		m.open, m.sub, m.closedAt = false, nil, time.Now()
	case panel.OverlayShortcut(0, ui.KeyEscape):
		if m.sub != nil {
			m.sub = nil
			m.query = ""
		} else {
			m.open, m.closedAt = false, time.Now()
		}
	}
}

func (a *app) openAcrylicMenu(m *paneMenu, height float32) {
	maxHeight := max(1, int(height-16))
	menuHeight := func() int { return min(maxHeight, int(m.height())+1) }
	anchor := mygo.Rectangle{X: int(m.x), Y: int(m.up), Height: int(max(0, m.y-m.up))}
	ink := a.inkOn(m.onDark)
	win := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: a.win, Anchor: anchor, Width: int(menuWidth), Height: menuHeight(),
		Focusable: true, Hidden: true, Shadow: true, Vibrancy: mygo.VibrancyAcrylic,
		Content: ui.View(func(c *ui.Context) {
			t := *c.Theme()
			t.Font = a.fontFamily()
			c.SetTheme(&t)
			var tint ui.Color
			if m.onDark || a.pal.dark {
				tint = ui.Hex("#232327")
			} else {
				tint = ui.Hex("#f6f6f8")
			}
			if c.Vibrancy() {
				c.Root().Background(ui.Transparent)
				tint = tint.Alpha(0.72)
			}
			sub := m.sub
			panel := ui.Column(c).Fill().Padding(6).Gap(1).Background(tint).TextColor(ink.text).
				Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
			panel.HandleInput(dismissOnRightPress(func() {
				if m.native != nil {
					m.native.Close()
				}
			}))
			panel.Children(func() {
				_, h := c.Size()
				a.menuContent(c, m, ink, h)
			})
			c.OnShortcut(0, ui.KeyEscape, func() {
				if m.sub != nil {
					m.sub = nil
					m.query = ""
					m.native.SetSize(int(menuWidth), menuHeight())
					m.native.Invalidate()
				} else {
					m.native.Close()
				}
			})
			if m.native != nil {
				switch {
				case !m.open:
					m.native.Close()
				case sub != m.sub:
					m.native.SetSize(int(menuWidth), menuHeight())
				}
			}
		}),
	})
	m.native = win
	win.OnClosed(func() {
		if m.native == win {
			m.open, m.sub, m.native, m.closedAt = false, nil, nil, time.Now()
			a.redraw()
		}
	})
	win.Show()
}

func (a *app) menuContent(c *ui.Context, m *paneMenu, ink paneInk, height float32) {
	if m.songMenu {
		a.npMenuContent(c, m, ink, height)
		return
	}
	if sub := m.sub; sub != nil {
		if a.menuRow(c.Key("back"), menuAction{label: "返回", title: sub.label, icon: iconBack}, false, ink).Clicked() {
			m.sub = nil
			m.query = ""
		}
		menuLine(c.Key("back-line"), ink)
		ui.Scroll(c.Key("menu-list")).MaxHeight(min(menuListHeight, max(1, height-12-menuRowHeight-menuLineHeight))).Gap(1).Children(func() { a.menuGroups(c, sub.sub, ink) })
		return
	}
	if m.head != nil {
		m.head(c, ink)
		menuLine(c.Key("head-line"), ink)
	}
	if height < m.height() {
		room := height - 12
		if m.head != nil {
			room -= menuHeadHeight
		}
		ui.Scroll(c.Key("menu-overflow")).MaxHeight(max(1, room)).Gap(1).Children(func() { a.menuGroups(c, m.groups, ink) })
		return
	}
	a.menuGroups(c, m.groups, ink)
}

// menuGroups lists groups in the menu, a line between them.
func (a *app) menuGroups(c *ui.Context, groups [][]menuAction, ink paneInk) {
	for i, group := range groups {
		if i > 0 {
			menuLine(c.Key(i), ink)
		}
		for _, act := range group {
			row := a.menuRow(c, act, act.sub != nil, ink)
			if row.Clicked() {
				if act.sub != nil {
					a.menu.sub, a.menu.query = &act, ""
				} else {
					a.rememberDialogTrigger(row)
					a.menu.open, a.menu.sub = false, nil
					act.do()
				}
			}
		}
	}
}

// menuRepeat keys the nth row of a label another row of the menu has.
type menuRepeat struct {
	label string
	n     int
}

// menuPlaylist keys a row that names the listener's playlist of that ref.
type menuPlaylist music.Ref

// How wide the icons of a menu's rows are: icons, and covers. A page of
// covers puts the icons of its other rows in the middle of as wide a room,
// for all the words to start in one line.
const (
	menuIcon  = 16
	menuCover = 26
)

// menuSlot is the room the icons of the rows of groups take: none, that of
// an icon, or that of a cover. Rows with none keep the room then, for all
// the words to start in one line. Give every row of a menu an icon, or
// none (TestMenusHaveIconsOrNone).
func menuSlot(groups [][]menuAction) float32 {
	slot := float32(0)
	for _, g := range groups {
		for _, act := range g {
			switch {
			case act.pictured:
				return menuCover
			case act.icon != nil:
				slot = menuIcon
			}
		}
	}
	return slot
}

// menuRow is a row of a menu, its corners concentric with the pane's,
// lighter under the pointer; opens says that it opens more.
func (a *app) menuRow(c *ui.Context, act menuAction, opens bool, ink paneInk) ui.Element {
	if act.key != nil {
		c = c.Key(act.key)
	} else if act.playlistID != 0 {
		c = c.Key(act.playlistID).Key("playlist")
	}
	b := ui.ButtonBase(c.Key(act.label)).Role(ui.RoleMenuItem).Label(act.label).Height(38).PaddingX(10).Gap(11).Radius(14).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case b.Pressed():
		bg = ink.press
	case b.Hovered() || b.FocusVisible():
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
	if !a.menu.nowPlaying {
		a.pressPose(b, .97)
	}
	if act.locked != "" {
		b.Disabled(true).Opacity(.52).Tooltip(act.locked)
	}
	title := act.title
	if title == "" {
		title = act.label
	}
	b.Children(func() {
		if act.cover != "" {
			a.cover(c.Key("playlist-cover"), act.cover, 64, 24, 5).Shrink(0)
		} else if act.icon != nil {
			ui.Icon(c, act.icon).Size(16, 16).Shrink(0).TextColor(ink.muted)
		}
		ui.Text(c, title).FontSize(13.5).FontWeight(500).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if act.note != "" {
			ui.Text(c, act.note).FontSize(12).TextColor(ink.faint).Shrink(0)
		}
		if act.tag != "" {
			vipTag(c, act.tag, act.tag == "SVIP")
		}
		if act.checked {
			ui.Icon(c, iconCheck).Size(15, 15).Shrink(0).TextColor(a.pal.accent)
		}
		if opens {
			ui.Icon(c, iconForward).Size(14, 14).Shrink(0).TextColor(ink.faint)
		}
	})
	return b
}

// menuLine parts groups of a menu.
func menuLine(c *ui.Context, ink paneInk) {
	ui.Box(c).Height(0.5).Margin(4, 10).Background(ink.line)
}

// valueSelect is paneSelect as the settings' rows have it: the value and
// its ⌄, with no capsule round it.
func (a *app) valueSelect(c *ui.Context, label string, selected *string, options []string, family ...func(option string) string) bool {
	a.selectPlain = true
	defer func() { a.selectPlain = false }()
	return a.paneSelect(c, label, selected, options, family...)
}

func selectOpensUp(c *ui.Context, trigger ui.Rect, h int) bool {
	_, win := c.Size()
	const margin = 4
	over := func(y float32) float32 { return max(0, margin-y) + max(0, y+float32(h)-(win-margin)) }
	below, above := over(trigger.Y+trigger.H), over(trigger.Y-float32(h))
	return below > 0 && above < below
}

// paneSelect is a select of options, its list a pane, reporting a change.
// family, if given, is the font each option is shown in.
func (a *app) paneSelect(c *ui.Context, label string, selected *string, options []string, family ...func(option string) string) bool {
	before := *selected
	font := func(e ui.Element, option string) {
		if len(family) > 0 {
			e.Font(family[0](option))
		}
	}
	ink := a.inkOn(false)
	sel := ui.SelectBase(c, selected)
	const rowH, rowGap, pad = 34, 1, 6
	if a.selectPlain {
		turn := float32(0)
		if selectOpensUp(c, sel.Trigger.Bounds(), len(options)*(rowH+rowGap)-rowGap+2*pad+6) {
			turn = 180
		}
		bg := ui.Transparent
		if sel.Trigger.Hovered() {
			bg = ink.hover
		}
		sel.Trigger.MinWidth(0).MaxWidth(320).Height(32).PaddingX(10).Gap(6).Radius(8).AlignItems(ui.Center).FocusRing(false).Label(label).Tooltip(*selected).
			Background(sel.Trigger.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})).Children(func() {
			font(ui.Text(c, *selected).FontSize(14).SingleLine().Shrink(1).MinWidth(0).TextColor(ink.muted), *selected)
			ui.Icon(c, iconDown).Size(12, 12).Shrink(0).TextColor(ink.faint).Rotate(sel.Trigger.AnimateTo("turn", turn, ui.Animation{Duration: 120 * time.Millisecond}))
		})
	} else {
		bg := ink.hover
		if sel.Trigger.Hovered() {
			bg = ink.press
		}
		sel.Trigger.MinWidth(112).MaxWidth(220).Height(32).PaddingX(14).Gap(8).Radius(999).Border(0.5, ink.line).AlignItems(ui.Center).FocusRing(false).Label(label).
			Background(sel.Trigger.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})).Children(func() {
			font(ui.Text(c, *selected).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextColor(ink.text), *selected)
			ui.Icon(c, iconUpDown).Size(13, 13).Shrink(0).TextColor(ink.faint)
		})
	}
	// The list grows out of the button, and goes back into it: the select
	// builds it no more once it closes, so it goes as rows built where it
	// was (growGhost).
	key := "select:" + label
	open := sel.Open()
	grown := a.growK(c, key, open, growOpen)
	from := sel.Trigger.Bounds()
	a.pressPose(sel.Trigger, .97)
	list := func(item func(o string) ui.Element, after func()) func(body ui.Element) {
		return func(body ui.Element) {
			body.Padding(pad).Gap(rowGap)
			body.Children(func() {
				for _, o := range options {
					row := item(o).Height(rowH).PaddingX(10).Gap(8).Radius(14).AlignItems(ui.Center)
					row.Children(func() {
						font(ui.Text(c, o).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0), o)
						if o == *selected {
							ui.Icon(c, iconCheck).Size(14, 14).Shrink(0).TextColor(a.pal.accent)
						}
					})
				}
				if after != nil {
					after()
				}
			})
		}
	}
	sel.Popup(func(panel ui.Element) {
		width := max(float32(190), from.W)
		panel.Width(width).Margin(6, 0, 0, 0).TextColor(ink.text)
		a.growInside(c, panel, key, grown, true, from, 16, 20, width, 0, func(body ui.Element) {
			// The highlight slides from row to row under the pointer,
			// rising into a lens of liquid glass on its way, or as its row
			// is held, and landing as it gets there.
			liquid := a.liquidOK()
			hl, held, i := -1, false, 0
			var pos, lift float32
			if liquid {
				body.Draw(func(p *ui.Painter, b ui.Rect) {
					if hl < 0 || lift >= 0.999 {
						return
					}
					f := ink.hover
					p.Fill(ui.Rect{X: b.X + pad, Y: b.Y + pad + pos*(rowH+rowGap), W: b.W - 2*pad, H: rowH}, f.Alpha(1-lift), 14)
				})
			}
			list(func(o string) ui.Element {
				item := sel.Item(o)
				if item.Highlighted() {
					hl, held = i, item.Pressed()
					if !liquid {
						item.Background(ink.hover)
					}
				}
				i++
				return item
			}, func() {
				if !liquid || hl < 0 {
					return
				}
				pos = body.AnimateTo("hl", float32(hl), lensSlide)
				lift = lensLift(body, pos, float32(hl), held)
				if lift > 0.01 {
					a.liquidLens(c, "hl-lens", ui.Rect{X: pad, Y: pad + pos*(rowH+rowGap), W: width - 2*pad, H: rowH}, lift, 0.04, 0.2)
				}
			})(body)
		})
	})
	if !open {
		a.growGhost(c, key, grown, from, 16, 20, max(float32(190), from.W), 0, func(body ui.Element) {
			body.TextColor(ink.text)
			list(func(o string) ui.Element { return ui.Row(c.Key(o)) }, nil)(body)
		})
	}
	return *selected != before
}

// paneToasts builds the window's toasts as panes, above the player.
func (a *app) paneToasts(c *ui.Context) {
	ink := a.inkOn(a.nowPlaying)
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(0, 0, playerBarHeight+10, 0).AlignItems(ui.Center).Justify(ui.End).Gap(8)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			a.pane(toast.Root, 20, a.nowPlaying)
			toast.Root.Row().Padding(10, 16).TextColor(ink.text).
				Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Y: 8}, Exit: &ui.Motion{}})
			toast.Root.Children(func() { ui.Text(c, t.Title).FontSize(13).FontWeight(500) })
		}
	})
}

func (m *paneMenu) listed() [][]menuAction {
	if m.sub != nil {
		return m.sub.sub
	}
	return m.groups
}

func (m *paneMenu) searchable() bool {
	if m.songMenu && m.sub == nil {
		return true
	}
	n := 0
	for _, g := range m.listed() {
		n += len(g)
	}
	return n >= menuSearchFrom
}

func matching(groups [][]menuAction, q string) [][]menuAction {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return groups
	}
	var out [][]menuAction
	for _, g := range groups {
		var kept []menuAction
		for _, act := range g {
			name := act.title
			if name == "" {
				name = act.label
			}
			if strings.Contains(strings.ToLower(name+" "+act.note), q) {
				kept = append(kept, act)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

func menuRows(groups [][]menuAction) float32 {
	h := float32(0)
	for i, g := range groups {
		if i > 0 {
			h += menuLineHeight
		}
		h += float32(len(g)) * menuRowHeight
	}
	return h
}

func (m *paneMenu) detailHeight(winH float32) float32 {
	search := float32(0)
	if m.searchable() {
		search = menuSearchHeight
	}
	if m.sub != nil {
		return min(max(1, winH-16), 12+menuRowHeight+menuLineHeight+search+min(menuRows(m.sub.sub), menuListHeight))
	}
	return min(max(1, winH-16), m.chrome()+search+min(menuRows(m.groups), m.room(winH)))
}

func (m *paneMenu) chrome() float32 {
	h := float32(12)
	if m.head != nil {
		h += menuHeadHeight
	}
	return h
}

func (m *paneMenu) room(winH float32) float32 {
	room := winH - 16 - m.chrome()
	if m.searchable() {
		room -= menuSearchHeight
	}
	return max(1, min(room, menuTallest))
}

func (a *app) menuSearch(c *ui.Context, ink paneInk) {
	m := &a.menu
	if !m.searchable() {
		return
	}
	field := ui.Row(c.Key("menu-search-row")).Height(32).Margin(0, 2, 6, 2).PaddingX(10).Gap(7).Radius(14).AlignItems(ui.Center).Background(ink.hover)
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(13, 13).TextColor(ink.muted)
		ui.TextInputBase(c.Key("menu-search"), &m.query).AutoFocus().Grow(1).MinWidth(0).
			Placeholder("搜索").FontSize(12.5).Label("搜索")
		if m.query != "" && iconButton(c.Key("menu-search-clear"), iconX, 11, ink.muted, "清除搜索").Size(20, 20).Clicked() {
			m.query = ""
		}
	})
	if len(matching(m.listed(), m.query)) == 0 {
		ui.Text(c.Key("menu-search-none"), "没有找到").FontSize(12.5).TextColor(ink.muted).Padding(10, 12)
	}
}

const menuSearchFrom = 9
const menuSearchHeight = 40
const menuTallest = 520

func (a *app) npMenuContent(c *ui.Context, m *paneMenu, ink paneInk, h float32) {
	if sub := m.sub; sub != nil {
		if a.menuRow(c.Key("back"), menuAction{label: "返回", title: sub.label, icon: iconBack}, false, ink).Clicked() {
			m.sub, m.query = nil, ""
		}
		menuLine(c.Key("back-line"), ink)
		a.menuSearch(c, ink)
		ui.Scroll(c.Key("menu-list")).MaxHeight(min(menuListHeight, max(1, h-12-menuRowHeight-menuLineHeight-menuSearchHeight))).Gap(1).Children(func() { a.menuGroups(c, matching(sub.sub, m.query), ink) })
		return
	}
	if m.head != nil {
		m.head(c, ink)
		menuLine(c.Key("head-line"), ink)
	}
	a.menuSearch(c, ink)
	groups := matching(m.groups, m.query)
	if room := max(1, h-m.chrome()-menuSearchHeight); menuRows(m.groups) > room {
		ui.Scroll(c.Key("menu-groups")).MaxHeight(room).Gap(1).Children(func() { a.menuGroups(c, groups, ink) })
	} else {
		a.menuGroups(c, groups, ink)
	}
}

func (a *app) settingsPane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Radius(radius).Shadow(0, 18, 44, -12, ui.RGBA(0, 0, 0, 0.45))
	dark := onDark || a.pal.dark
	choice := a.settings.glassChoice(glassDialog)
	plain := choice == glassDefault || a.opaqueGlass
	if !plain && choice == glassLiquid {
		g := a.liquidGlass()
		g.dark, g.surface = dark, true
		return e.Material(g).Border(.5, a.inkOn(onDark).line)
	}
	switch {
	case plain && dark:
		return e.Background(a.paneOverDark()).Border(0.5, white.Alpha(0.12))
	case plain:
		return e.Background(a.pal.pane).Border(0.5, ui.RGBA(0, 0, 0, 0.12))
	case a.pal.dark:
		return e.Material(glass.Glass{Tint: ui.RGBA(14, 14, 18, 0.62)}).Border(0.5, white.Alpha(0.14))
	case onDark:
		return e.Material(glass.Glass{Tint: ui.RGBA(14, 14, 18, 0.86)}).Border(0.5, white.Alpha(0.14))
	}
	return e.Material(glass.Glass{Tint: ui.RGBA(250, 250, 252, 0.58)}).Border(0.5, ui.RGBA(0, 0, 0, 0.1))
}

// paneOverDark is a pane's grey where it shows over a dark stage: the
// palette's in the dark, and in the light theme, where Now Playing's toasts
// keep a dark pane, the dark theme's: in the color chosen, as there, and
// neither the cover's nor the default red when none is.
func (a *app) paneOverDark() ui.Color {
	if a.pal.dark {
		return a.pal.pane
	}
	plate := ui.Hex("#232327")
	if a.settings.Accent != "" {
		plate = themeAccent(palette{dark: true, pane: plate}, ui.Hex(a.settings.Accent)).pane
	}
	return plate
}
