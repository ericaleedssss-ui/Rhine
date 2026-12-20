package app

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/accountscope"
	"netease-music-mygo/internal/music"
)

// The header and player have separate width responses in RhineTheme.qml.
func headerScale(width float32) float32 {
	if width < 1280 {
		return max(0.85, width/1280)
	}
	return 1 + min(0.24, (width-1280)/2400)
}

func playerIslandScale(width float32) float32 {
	if width < 1280 {
		return max(0.85, width/1280)
	}
	return 1 + min(0.06, (width-1280)/4000)
}

const (
	headerNavHeight = 32
	headerBackWidth = 34
)

var headerBackArrow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M14.5 6l-6 6 6 6"/></svg>`))

func (a *app) headerHasBack() bool {
	switch a.route.page {
	case pageHome, pagePlaylists, pageFM, pagePodcasts:
		return false
	case pageUser:
		return a.profile == nil || a.route != a.headerTabRoute(headerMine)
	default:
		return true
	}
}

func (a *app) shellHeader(c *ui.Context, height float32, coverTint ui.Color) {
	width, _ := c.Size()
	u := headerScale(width)
	chrome := c.TitleBar()
	_, contentScale, _ := homeMeasures(c)
	leftPad, rightPad := homeHorizontalPadding(contentScale)
	right := max(rightPad, chrome.Right)
	customCaption := runtime.GOOS == "windows"
	var caption ui.Element
	if customCaption {
		caption = ui.Box(c.Key("caption-hot-zone")).Absolute().Right(right-5*u).Top(0).
			Size(176*u, height+6*u).PassThrough()
	}
	f := a.collectionSide.nav.frame
	if !a.collectionSide.nav.ready {
		f.capsule, f.interactive = 1, true
	}
	subpage := a.headerHasBack()
	reduce := a.motion == motionOff || a.settings.PowerSaver || c.Preferences().ReduceMotion
	inset := a.sideBodyInset(width)
	if f.flight && !subpage {
		inset = sideNarrow + sideBodyGap
	}
	bar := ui.Row(c.Key("rhine-header")).Absolute().Right(right).Top(0).Height(height).AlignItems(ui.Center)
	back := a.shellBackPose(bar, f, subpage, reduce, leftPad)
	left := max(inset+back.padding, chrome.Left)
	bar.Left(left).Children(func() {
		a.shellNavigation(c, f, back, reduce, left, height, width, u)
		spacer := ui.Box(c).Grow(1).MinWidth(0)
		if customCaption {
			spacer.Height(height).DragWindow()
		}
		searchWidth := (230 + min(40, max(0, width-1280)*0.05)) * u
		ui.Box(c).Width(searchWidth).Shrink(1).MinWidth(100).Children(func() {
			a.searchField(c, coverTint, true)
		})
		if iconButton(c.Key("rhine-mini"), iconMiniWin, 17*u, a.pal.text, "迷你模式").Margin(0, 0, 0, 6*u).Size(32*u, 36*u).Shrink(0).Clicked() {
			a.accountOpen = false
			a.showMini()
		}
		gear := iconButton(c.Key("rhine-settings"), iconSettings, 19*u, a.pal.text, "设置").Margin(0, 10*u).Size(32*u, 36*u)
		if gear.Clicked() {
			a.accountOpen = false
			a.openSettings()
		}
		ui.Row(c.Key("account-and-caption")).Shrink(0).AlignItems(ui.Center).Children(func() {
			avatar := a.shellAccount(c, 32*u)
			if customCaption {
				a.shellWindowControls(c, caption, avatar, u)
			}
		})
	})
}

func (a *app) shellNavigation(c *ui.Context, f sideNavFrame, back headerBackPose, reduce bool, left, height, width, u float32) {
	// Keep the yielding header out of the rail's backdrop.
	clip := float32(0)
	if f.yielding {
		clip = max(0, lerp(sideNarrow, a.collectionSideWidth(width), f.yieldShift)-left)
	}
	ui.Box(c.Key("rhine-nav-viewport")).Margin(0, 0, 0, clip).Shrink(0).Clip().PassThrough().Children(func() {
		band := ui.Row(c.Key("rhine-nav-band")).Margin(0, -clip, 0, 0).Translate(-clip, 0).AlignItems(ui.Center)
		band.Children(func() {
			backSpace := a.shellBackControl(c, back, reduce)
			navInk := a.inkOn(false)
			if f.flight {
				a.captureSidebarNav(c, left+backSpace, height, u, navInk.text)
			}
			if f.capsule <= 0 {
				return
			}
			// Keep the tab positions when removing the shared 0.75 DIP rim.
			nav := ui.Row(c.Key("rhine-nav")).Padding(3*u + .75).Gap(2 * u).Height(headerNavHeight * u).
				Shrink(0).AlignItems(ui.Center).Disabled(!f.interactive).Opacity(f.capsule)
			if f.yielding {
				nav.Translate(-24*f.yieldShift, 0)
			} else if f.pinTakeover {
				nav.Translate(-24*f.pinShift, 0)
			} else if f.fade > 0 {
				nav.TransformOrigin(0, .5).Translate(-28*u*f.fade, 0).Scale(1-.03*f.fade, 1-.03*f.fade)
			}
			if f.interactive {
				a.contextMenu(nav, false, func() [][]menuAction { return a.headerNavMenu(headerTabCount) }, nil)
			}
			nav.Children(func() {
				for i, id := range a.settings.headerTabOrder() {
					tab := headerTabs[id]
					button := ui.ButtonBase(c.Key(int(id))).Label(tab.title).Height(26 * u).PaddingX(12 * u).
						Radius(13 * u).AlignItems(ui.Center).Justify(ui.Center)
					if id == headerFM {
						button.Label(tab.label)
					}
					if f.interactive {
						a.contextMenu(button, false, func() [][]menuAction { return a.headerNavMenu(id) }, nil)
					}
					color, weight := navInk.text, 400
					if a.headerTabSelected(id) {
						button.Background(ui.RGB(26, 27, 34))
						if a.pal.dark {
							button.Border(.75, white.Alpha(.12))
						}
						color, weight = ui.RGB(255, 106, 61), 600
					} else if f.interactive && button.Hovered() {
						button.Background(navInk.hover)
					}
					button.Children(func() {
						copy := ui.Text(c, tab.label).FontSize(13 * u).FontWeight(weight).TextColor(color).SingleLine()
						if f.flight && f.leg(i) > 0 && !(id == headerHome && f.pinTakeover) {
							copy.Opacity(0)
						}
					})
					if f.interactive && button.Clicked() {
						a.openHeaderTab(id)
					}
				}
			})
		})
	})
}

type headerBackPose struct {
	progress, alpha, padding, shift float32
	interactive                     bool
}

func (a *app) shellBackPose(bar ui.Element, f sideNavFrame, subpage, reduce bool, mainPad float32) headerBackPose {
	visible := !f.hoverExpanded
	interactive := visible && (!f.yielding || a.settings.SidebarPinned)
	progress, alpha := b2f(subpage), b2f(subpage && visible)
	extraPad := (pagePad - detailPagePad) * b2f(a.route.page == pageCharts)
	if reduce {
		bar.Jump("back-width", progress)
		bar.Jump("back-opacity", alpha)
		bar.Jump("back-extra-pad", extraPad)
	} else {
		slide := ui.Animation{Duration: sideSubpageSlide, Ease: sideTicketEase}
		progress = bar.AnimateTo("back-width", progress, slide)
		extraPad = bar.AnimateTo("back-extra-pad", extraPad, slide)
		alpha = bar.AnimateTo("back-opacity", alpha, ui.Animation{Duration: 280 * time.Millisecond, Ease: sideSubpageOpacityEase})
	}
	// Center the arrow on the content edge, easing the band into place as the slot grows.
	return headerBackPose{
		progress:    progress,
		alpha:       alpha,
		padding:     lerp(mainPad, detailPagePad-headerBackWidth/2, progress) + extraPad,
		shift:       max(0, progress-alpha),
		interactive: subpage && interactive,
	}
}

func (a *app) shellBackControl(c *ui.Context, back headerBackPose, reduce bool) float32 {
	progress, alpha := back.progress, back.alpha
	// The prototype grows the button to 34px and leaves 8px between it and the capsule.
	space := (headerBackWidth + 8) * progress
	slot := ui.Box(c.Key("rhine-return-slot")).Height(42).Shrink(0).Width(space)
	if progress == 0 || alpha == 0 {
		return space
	}
	slot.Children(func() {
		interactive := back.interactive
		button := ui.ButtonBase(c.Key("rhine-return")).Size(headerBackWidth*progress, 42).Center().Clip().
			Translate(-10*(1-progress)-24*back.shift, 0).Opacity(alpha).Disabled(!interactive)
		if interactive {
			button.Label("返回上一页").Cursor(ui.CursorPointer)
		}
		color, hoverColor := ui.Hex("#4A4B53"), ui.Hex("#17181C")
		if a.pal.dark {
			color, hoverColor = a.pal.muted, a.pal.text
		}
		offset := float32(0)
		if interactive && (button.Hovered() || button.FocusVisible()) {
			color, offset = hoverColor, -3
		}
		if !reduce {
			color = button.AnimateColor("back-ink", color, ui.Animation{Duration: 200 * time.Millisecond, Ease: sideSubpageOpacityEase})
			offset = button.AnimateTo("back-arrow", offset, ui.Animation{Duration: 250 * time.Millisecond, Ease: sideTicketEase})
		}
		button.Children(func() {
			ui.Icon(c, headerBackArrow).Size(19, 19).Shrink(0).TextColor(color).Translate(offset, 0).PassThrough()
		})
		if interactive && button.Clicked() {
			a.back()
		}
	})
	return space
}

func (a *app) shellAccount(c *ui.Context, size float32) ui.Element {
	button := ui.ButtonBase(c.Key("rhine-account")).Size(size, size).Radius(size / 2).
		Center().Background(a.pal.hover).Label("我的账号").Expanded(a.accountOpen)
	button.Children(func() {
		if a.profile != nil && a.profile.ImageURL != "" {
			a.avatar(c, a.profile.ImageURL, size, a.pal.press)
		} else {
			ui.Icon(c, iconUser).Size(18, 18).TextColor(a.pal.text)
		}
	})

	state := &a.accountPanel
	now := c.Now()
	hovered := button.Hovered() && !a.login.open && !a.settingsOpen && !a.messages.open && !a.dm.open
	if hovered != state.overAvatar {
		state.overAvatar = hovered
		state.revealAt = time.Time{}
		if hovered && !a.accountOpen {
			state.revealAt = now.Add(260 * time.Millisecond)
			c.After(260 * time.Millisecond)
		}
	}
	if button.Clicked() {
		state.revealAt = time.Time{}
		if state.pinned {
			a.accountOpen = false
		} else {
			a.accountOpen, state.pinned = true, true
		}
	}
	if hovered && !a.accountOpen && !state.revealAt.IsZero() && !now.Before(state.revealAt) {
		a.accountOpen = true
		state.revealAt = time.Time{}
	}
	if a.accountOpen && a.profile != nil && a.users[accountRef(a.profile.ID)] == nil {
		a.loadUser(accountRef(a.profile.ID))
	}
	if a.accountOpen && a.profile != nil {
		a.loadAccountPanelDetails()
	}
	a.shellAccountMenu(c, button)
	if !a.accountOpen {
		state.pinned = false
		state.leaveAt = time.Time{}
	}
	return button
}

type accountLevel struct {
	Level *int
	Full  bool
}

type accountMembership struct {
	Label   string
	Expires time.Time
}

type shellAccountState struct {
	captionOpen, captionHeld      bool
	captionHideAt                 time.Time
	revealAt, leaveAt             time.Time
	overAvatar, pinned, switching bool
	detailsGen                    accountscope.Token
	detailsRequested              bool
	level                         accountLevel
	member                        accountMembership
}

func (a *app) shellWindowControls(c *ui.Context, hotZone, avatar ui.Element, u float32) {
	state := &a.accountPanel
	x, _, inside := hotZone.PointerPosition()
	inside = inside && (state.captionOpen || x >= 131*u)
	held := avatar.FocusVisible() || avatar.Pressed() || a.accountOpen || state.captionHeld
	now := c.Now()
	switch {
	case a.win != nil && !a.win.IsFocused():
		state.captionOpen = false
		state.captionHideAt = time.Time{}
	case inside || held:
		state.captionOpen = true
		state.captionHideAt = time.Time{}
	case state.captionOpen && state.captionHideAt.IsZero():
		state.captionHideAt = now.Add(300 * time.Millisecond)
		c.After(300 * time.Millisecond)
	case state.captionOpen && !now.Before(state.captionHideAt):
		state.captionOpen = false
	}
	target := float32(0)
	if state.captionOpen {
		target = 1
	}
	reveal := ui.Box(c.Key("caption-reveal")).Height(34 * u).Shrink(0).Clip()
	progress := target
	if a.motion != motionOff {
		progress = reveal.Animate("reveal", target, 300*time.Millisecond)
	}
	reveal.Width(131 * u * progress)
	state.captionHeld = false
	if !state.captionOpen && progress <= 0 {
		ui.Box(c.Key("caption-edge")).Absolute().Top(10*u).Right(-4*u).Size(3*u, 14*u).
			Radius(2 * u).Background(a.pal.muted.Alpha(.38)).PassThrough()
		return
	}
	reveal.Children(func() {
		ui.Row(c.Key("caption-buttons")).Absolute().Right(0).Width(123 * u).Height(34 * u).
			AlignItems(ui.Center).Gap(10 * u).Opacity(progress).Children(func() {
			ui.Box(c).Size(u, 16*u).Background(a.pal.muted.Alpha(.25))
			maxLabel, maxIcon := "最大化", iconWindowMaximize
			if a.win != nil && a.win.IsMaximized() {
				maxLabel, maxIcon = "还原", iconWindowRestore
			}
			for i, spec := range []struct {
				label string
				icon  *ui.SVG
			}{
				{"最小化", iconWindowMinimize}, {maxLabel, maxIcon}, {"关闭窗口", iconX},
			} {
				button := ui.ButtonBase(c.Key(i)).Label(spec.label).Size(30*u, 30*u).Center().
					Radius(15 * u).Disabled(!state.captionOpen || progress < .95)
				state.captionHeld = state.captionHeld || button.FocusVisible() || button.Pressed()
				color := a.pal.muted
				if button.Hovered() {
					button.Background(ui.RGBA(255, 255, 255, .75))
					color = ui.RGB(26, 27, 34)
					if i == 2 {
						button.Background(ui.RGB(255, 106, 61))
						color = white
					}
				}
				button.Children(func() {
					ui.Icon(c, spec.icon).Size(12*u, 12*u).TextColor(color)
				})
				if button.Clicked() && a.win != nil {
					switch i {
					case 0:
						// Leave the current frame before Windows animates the window.
						a.win.Update(a.win.Minimize)
					case 1:
						a.win.ToggleMaximize()
					case 2:
						a.win.Close()
					}
				}
			}
		})
	})
}

func (a *app) loadAccountPanelDetails() {
	state := &a.accountPanel
	if state.detailsGen != a.accountScope.Current() {
		state.detailsGen, state.detailsRequested = a.accountScope.Current(), false
		state.level = accountLevel{}
	}
	if state.detailsRequested || a.win == nil {
		return
	}
	state.detailsRequested = true
	gen := a.accountScope.Current()
	go func() {
		mem := accountExtensions().Membership
		if mem == nil {
			return
		}
		ctx, cancel := sourceContext()
		defer cancel()
		plans, err := mem.Memberships(ctx)
		if err == nil && len(plans) > 0 {
			p := plans[0]
			var expires time.Time
			if p.Expires > 0 {
				expires = time.UnixMilli(p.Expires)
			}
			a.post(func() {
				if a.accountScope.Current() == gen {
					a.accountPanel.member = accountMembership{Label: p.Name, Expires: expires}
				}
			})
		}
	}()
}

func (a *app) shellAccountMenu(c *ui.Context, avatar ui.Element) {
	state := &a.accountPanel
	width, height := c.Size()
	u := max(0.9, playerIslandScale(width))
	bounds := avatar.Bounds()
	reserved := c.TitleBar().Right
	if runtime.GOOS == "windows" && (state.captionOpen || state.pinned || a.accountOpen) {
		reserved = 131 * headerScale(width)
	}
	rightOffset := width - reserved - 14*u - bounds.X - bounds.W
	topOffset := 48*u - bounds.Y
	if a.accountOpen && state.pinned {
		ui.Overlay(c.Key("account-outside"), func() {
			// Consume a press outside the pinned menu while leaving its avatar
			// trigger available to close it.
			for i, r := range []ui.Rect{
				{W: width, H: bounds.Y},
				{Y: bounds.Y, W: bounds.X, H: bounds.H},
				{X: bounds.X + bounds.W, Y: bounds.Y, W: width - bounds.X - bounds.W, H: bounds.H},
				{Y: bounds.Y + bounds.H, W: width, H: height - bounds.Y - bounds.H},
			} {
				if r.W > 0 && r.H > 0 {
					ui.Box(c.Key(i)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).OnClick(func() {
						a.accountOpen = false
					})
				}
			}
		})
	}
	const animationKey = "rhine-account"
	stage := a.growKeep(animationKey)
	stage.ready = true
	k := a.growK(c, animationKey, a.accountOpen, growOpen)
	if !a.accountOpen && k > growGone && stage.full.W > 0 {
		r := accountPopupRect(bounds, stage.full, k, a.motion)
		ui.Overlay(c.Key("account-closing"), func() {
			shape := ui.Box(c.Key("surface")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).
				PassThrough().Opacity(smoothstep(0, .6, k))
			a.pane(shape, lerp(bounds.H/2, 20, clamp01(k)), false)
		})
	}
	ui.PopoverBase(c.Key("rhine-account-menu"), avatar, &a.accountOpen, func(panel ui.Element) {
		panel.AttachTo(avatar, ui.AnchorTopEnd, ui.AnchorTopEnd).Left(rightOffset).Top(topOffset).
			Width(min(380*u, width-32)).MaxHeight(max(150, height-120*u)).
			Padding(18 * u).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("个人音乐档案")
		full := panel.LayoutBounds()
		if full.W > 0 && full.H > 0 {
			stage.full = full
		}
		if a.motion == motionOff || k >= .999 {
			a.pane(panel, 20, false)
		} else if full.W > 0 && full.H > 0 {
			r := accountPopupRect(bounds, full, k, a.motion)
			shape := ui.Box(c.Key("surface")).Absolute().Left(r.X-full.X).Top(r.Y-full.Y).Size(r.W, r.H).
				PassThrough().Opacity(smoothstep(0, .6, k))
			a.pane(shape, lerp(bounds.H/2, 20, clamp01(k)), false)
		}
		if state.pinned || state.overAvatar || panel.Hovered() {
			state.leaveAt = time.Time{}
		} else if state.leaveAt.IsZero() {
			state.leaveAt = c.Now().Add(230 * time.Millisecond)
			c.After(230 * time.Millisecond)
		} else if !c.Now().Before(state.leaveAt) {
			a.accountOpen = false
		}
		ui.Scroll(c.Key("account-content")).Grow(1).MinHeight(0).Gap(8*u).
			Opacity(popupContentShown(k, true)).
			ScrollbarInsets(0, -24*u, 0, 0).Children(func() {
			a.shellAccountIdentity(c, u)
			a.shellAccountActions(c, u)
		})
	})
}

func accountPopupRect(from, full ui.Rect, k float32, motion int) ui.Rect {
	if motion == motionFull && from.W > 0 && from.H > 0 {
		return lerpRect(from, full, clamp01(k))
	}
	return full
}

func (a *app) shellAccountIdentity(c *ui.Context, u float32) {
	ink, muted, surface := ui.Hex("#30382d"), ui.Hex("#5b6654"), ui.Hex("#d7decb")
	if a.pal.dark {
		ink, muted, surface = ui.Hex("#eceee4"), ui.Hex("#c5ccbd"), ui.Hex("#464e3c")
	}
	var person *music.User
	avatar, name := "", "欢迎来到 Rhine"
	if a.profile != nil {
		avatar, name = a.profile.ImageURL, a.profile.Name
		if d := a.users[accountRef(a.profile.ID)]; d != nil {
			person = d.user
		}
	}
	levelHeader, levelLabel, signature := "NETEASE", "", "让喜欢的音乐，留下自己的痕迹。"
	if person != nil {
		if person.Signature != "" {
			signature = person.Signature
		}
	}
	level := a.accountPanel.level
	if level.Level != nil {
		levelHeader = fmt.Sprintf("LV %d", *level.Level)
		levelLabel = fmt.Sprintf("Lv.%d", *level.Level)
	}
	if level.Full {
		levelLabel = "MAX / 满级"
	}
	ui.Row(c).Height(22 * u).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "RHINE / 个人音乐档案").FontSize(10 * u).LetterSpacing(0.6).TextColor(muted).Grow(1)
		ui.Text(c, levelHeader).FontSize(11 * u).TextColor(muted)
	})
	ui.Box(c).Height(110 * u).Radius(14 * u).Clip().Background(surface).Center().Children(func() {
		if avatar != "" {
			bg := ui.Box(c.Key("identity-backdrop")).Absolute().Top(-18 * u).Right(-18 * u).Bottom(-18 * u).Left(-18 * u).Opacity(.78).Blur(16 * u)
			bmp := bitmap(a.art.get(music.SizedImage(avatar, 192), false))
			in := artIn(bg, bmp)
			bg.Children(func() {
				artImage(c, bmp, 14*u, in)
			})
			tint := white.Alpha(.12)
			if a.pal.dark {
				tint = ui.Hex("#202430").Alpha(.19)
			}
			ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(14 * u).
				Background(tint).PassThrough()
		}
		// MyGo paints absolute children after flow children; keep the portrait above the backdrop.
		ui.Box(c.Key("identity-avatar")).Attach(ui.AnchorCenter, ui.AnchorCenter).
			Size(78*u, 78*u).Radius(39 * u).Background(ui.Hex("#f4f6ed")).Center().Label("账号头像").Children(func() {
			if avatar != "" {
				a.avatar(c, avatar, 70*u, surface)
			} else {
				ui.Icon(c, iconUser).Size(34*u, 34*u).TextColor(muted)
			}
		})
	})
	ui.Text(c, name).FontSize(25 * u).FontWeight(650).TextColor(ink).SingleLine()
	ui.Text(c, signature).FontSize(12 * u).TextColor(muted).MaxLines(2)
	accent := ui.Hex("#ff6a3d")
	ui.Row(c).Height(24 * u).AlignItems(ui.Center).Children(func() {
		member := a.accountPanel.member.Label
		if member == "" {
			member = "Rhine"
		}
		if len(a.vip) > 0 {
			ui.Row(c).Grow(1).Children(func() { memberTag(c, a.vip[0], true) })
		} else {
			ui.Text(c, member).FontSize(12 * u).TextColor(accent).Grow(1)
		}
		ui.Text(c, levelLabel).FontSize(11 * u).TextColor(muted)
	})
	progress := ui.Box(c).Height(4 * u).Radius(2 * u).Background(surface)
	fraction := float32(0)
	if level.Full || level.Level != nil && *level.Level >= 10 {
		fraction = 1
	}
	progress.Draw(func(p *ui.Painter, r ui.Rect) {
		if fraction > 0 {
			r.W *= fraction
			p.Fill(r, accent, 2*u)
		}
	})
	ui.Row(c).Height(66 * u).Children(func() {
		for i, label := range []string{"笔记", "关注", "粉丝"} {
			value := "—"
			if person != nil {
				switch i {
				case 1:
					value = fmt.Sprint(person.Follows)
				case 2:
					value = fmt.Sprint(person.Followers)
				}
			}
			item := ui.ButtonBase(c.Key(label)).Grow(1).Basis(0).Radius(12 * u).Center().Label(label).
				Disabled(a.profile == nil || i == 0)
			color := ink
			if item.Hovered() && i != 0 && a.profile != nil {
				item.Background(muted.Alpha(.12))
				color = accent
			}
			item.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(3 * u).Children(func() {
					ui.Text(c, value).FontSize(22 * u).FontWeight(650).TextColor(color)
					ui.Text(c, label).FontSize(12 * u).TextColor(muted)
				})
			})
			if item.Clicked() {
				a.accountOpen = false
				a.openAccountProfile(i)
			}
		}
	})
	ui.Box(c).Height(u).Background(muted.Alpha(.18))
}

func (a *app) openAccountProfile(_ int) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	a.open(route{page: pageUser, ref: accountRef(a.profile.ID)})
}

func (a *app) shellAccountActions(c *ui.Context, u float32) {
	ink, muted := ui.Hex("#30382d"), ui.Hex("#5b6654")
	if a.pal.dark {
		ink, muted = ui.Hex("#eceee4"), ui.Hex("#c5ccbd")
	}
	signed := a.profile != nil
	profileLabel := "登录账户"
	if signed {
		profileLabel = "个人主页"
	}
	auth := func(fn func()) func() {
		return func() {
			if signed {
				fn()
			} else {
				a.openLogin()
			}
		}
	}
	links := []struct {
		label   string
		icon    *ui.SVG
		enabled bool
		open    func()
	}{
		{"播放历史", iconHistory, true, auth(func() { a.open(route{page: pageRecent}) })},
		{"私信", iconComment, true, auth(func() { a.openPrivateMessages(nil) })},
		{"听歌周报", iconHistory, true, auth(func() { a.open(route{page: pageWeek}) })},
		{"音乐来源", iconFolder, true, func() { a.openSettingsAt(settingsAccount) }},
		{"我喜欢的音乐", iconHeart, true, auth(func() {
			if ref := a.likedPlaylist(); !ref.IsZero() {
				a.open(route{page: pagePlaylist, ref: ref})
			} else {
				a.openMine(mineMade)
			}
		})},
		{"导入本地音乐", iconFolder, a.route.page == pageLocalLibrary, a.pickLocalFolder},
		{profileLabel, iconUser, true, func() { a.openAccountProfile(0) }},
		{"我的歌单与收藏", iconFolder, signed, func() { a.openMine(mineMade) }},
		{"切换账号", iconUpDown, signed, func() { a.accountPanel.switching = true }},
		{"退出登录", iconSignOut, signed, a.signOut},
	}
	for i, link := range links {
		if link.label == profileLabel {
			ui.Row(c).Height(30 * u).AlignItems(ui.Center).Children(func() {
				member := a.accountPanel.member
				label := "会员身份 · 暂未读取"
				switch {
				case !member.Expires.IsZero():
					label = "会员有效期 · " + member.Expires.Format("2006.01.02")
				case member.Label != "":
					label = "会员身份 · " + member.Label
				}
				ui.Text(c, label).FontSize(12 * u).TextColor(muted)
			})
			ui.Box(c).Height(u).Background(muted.Alpha(.18))
		}
		row := ui.ButtonBase(c.Key(link.label)).Role(ui.RoleMenuItem).Label(link.label).Height(43 * u).
			PaddingX(10 * u).AlignItems(ui.Center).Justify(ui.Start).Gap(11 * u).Radius(11 * u).Disabled(!link.enabled)
		if i == 0 && a.accountPanel.pinned {
			row.AutoFocus()
		}
		if row.Hovered() || row.FocusVisible() {
			row.Background(muted.Alpha(.12))
		}
		row.Children(func() {
			color := ink
			if !link.enabled {
				color = ink.Alpha(.4)
			}
			ui.Icon(c, link.icon).Size(19*u, 19*u).TextColor(muted)
			ui.Text(c, link.label).FontSize(15 * u).FontWeight(500).TextColor(color)
		})
		if row.Clicked() {
			a.accountOpen = false
			link.open()
		}
	}
}

func (a *app) shellAccountSwitch(c *ui.Context) {
	open := &a.accountPanel.switching
	a.dialog(c, "shell-account-switch", 0.35, open, func(panel ui.Element) {
		a.pane(panel, 20, false)
		ink := a.inkOn(false)
		panel.Width(400).TextColor(ink.text)
		dialogHeader(c, ink, "切换账号", "将退出当前账号并打开登录页面。当前播放会停止。", func() { *open = false })
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
				*open = false
			}
			if dangerButton(c.Key("switch"), "退出并切换", nil, false).Clicked() {
				*open = false
				if a.pl.Playing() {
					a.pl.TogglePlay()
				}
				a.login.gen++
				a.signedIn(nil)
				gen := a.accountScope.Current()
				go func() {
					_ = sourceCall(accountRef(""), func(ctx context.Context, src music.Source) error {
						return src.SignOut(ctx)
					})
					a.post(func() {
						if a.accountScope.Current() == gen {
							a.openLogin()
						}
					})
				}()
			}
		})
	})
}
