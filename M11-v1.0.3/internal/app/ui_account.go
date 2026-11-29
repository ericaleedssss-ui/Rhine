package app

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"netease-music-mygo/internal/netease"
)

// loginState is a QR code login under way.
type loginState struct {
	open        bool
	inline      bool
	gen         int // counts logins, to stop the polls of closed ones
	cancel      context.CancelFunc
	deadline    time.Time
	code        *qr.Code
	confirmedQR *ui.Bitmap
	status      int // a QR state, or 0 while the code loads
	scanner     string
	avatar      string
	err         string
	finished    bool
	cookie      bool
	draft       string
	busy        bool
	stampAt     time.Time
	static      bool
}

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	a.loginRestoring = true
	go func() {
		var prof *netease.Profile
		if netease.RestoreSession() {
			p, err := netease.Account()
			switch {
			case err == nil && p == nil:
				netease.ClearSession() // expired
			case err == nil:
				prof = p
			}
		}
		a.post(func() {
			a.loginRestoring = false
			a.signedIn(prof)
		})
	}()
}

// nextLogin ends the login so far: what was asked for it comes to nothing,
// and what it still sends stops.
func (a *app) nextLogin() {
	a.accountGen++
	if a.loginDone != nil {
		close(a.loginDone)
		a.loginDone = nil
	}
}

// loginEnds is closed once another login takes the place of this one.
func (a *app) loginEnds() <-chan struct{} {
	if a.loginDone == nil {
		a.loginDone = make(chan struct{})
	}
	return a.loginDone
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *netease.Profile) {
	if a.pl != nil {
		a.pl.RestartListeningSample()
		a.commitWeekProgress()
		// A quick return to this account must reread its most recent week.
		ledgerPending.Wait()
	}
	if a.homeMemo.listening != nil {
		a.persistHomeMemo()
		a.homeMemo.listening = nil
	}
	a.nextLogin()
	a.closeSongRecognition()
	a.songRecognition = recognitionView{}
	a.picked = pickedUp{}
	a.playlistPlay = nil
	a.naming, a.deleting = nameDialog{}, deleteDialog{}
	if a.cloud.cancel != nil {
		a.cloud.cancel()
	}
	a.cloud = cloudState{}
	a.queueRechecked = time.Time{}
	a.playlistSquare = playlistSquareState{}
	a.resetHomeForAccount()
	a.style = styleState{}
	a.messages = messageState{}
	a.resetPrivateMessages()
	a.collectionSocial = collectionSocialState{}
	a.cancelRadioStart()
	a.profile = prof
	a.uploadsFor(prof)
	if a.listen.syncTimer != nil {
		a.listen.syncTimer.Stop()
	}
	a.listen = listenState{}
	a.week = weekState{}
	a.accountPanel.member = netease.AccountMembership{}
	a.loadMemberships(prof)
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.recheckQueue(true)
	a.restoreDownloadQueue()
	a.mine, a.saved, a.recPlaylists, a.liked = nil, nil, nil, nil
	a.myAlbums, a.myAlbumsErr, a.myAlbumsBusy = nil, "", false
	a.likedPrograms, a.askedPrograms = nil, nil
	a.likePending, a.programLikePending = nil, nil
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.loadingPl = map[int64]bool{}
	a.plErr = map[int64]string{}
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	a.loadHomeWeekly()
	if prof == nil {
		return
	}
	a.loadLiked(prof.UserID)
	a.loadMine(prof.UserID)
	a.loadMyAlbums()
}

func (a *app) openLogin() {
	if a.login.inline && a.login.finished {
		return
	}
	a.closePrivateMessages()
	a.startLoginQR(false)
}

func (a *app) resetLogin(inline bool) context.Context {
	if a.login.cancel != nil {
		a.login.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.login = loginState{inline: inline, gen: a.login.gen + 1, cancel: cancel}
	return ctx
}

const homeLoginWindow = 118 * time.Second

func (a *app) startLoginQR(inline bool) {
	ctx := a.resetLogin(inline)
	a.login.open = !inline
	if a.win == nil {
		return
	}
	gen := a.login.gen
	go func() {
		key, err := netease.QRKeyContext(ctx)
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(netease.LoginURL(key), qr.M)
		}
		a.post(func() {
			if !a.acceptsLogin(gen) {
				return
			}
			if err != nil {
				a.login.err = "无法获取二维码，请检查网络"
				return
			}
			a.login.code, a.login.status = code, netease.QRWaiting
			if inline {
				a.login.deadline = time.Now().Add(homeLoginWindow)
			}
			a.pollLogin(ctx, gen, key)
		})
	}()
}

func (a *app) acceptsLogin(gen int) bool {
	l := &a.login
	return l.gen == gen && (l.open || l.inline)
}

// pollLogin asks every two seconds whether the code was scanned, until the
// login ends or its presentation closes.
func (a *app) pollLogin(ctx context.Context, gen int, key string) {
	go func() {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			status, err := netease.PollQRLogin(ctx, key)
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if !a.acceptsLogin(gen) || l.status == netease.QRExpired {
					done <- true
					return
				}
				switch {
				case status.Code == netease.QRConfirmed && err != nil:
					l.err = "无法确认账号，请刷新后重试"
				case err != nil:
					// Try again: the network may come back.
				case status.Code == netease.QRConfirmed:
					a.acceptLoginSession(gen, status.Session)
				case status.Code == netease.QRExpired || status.Code == netease.QRWaiting || status.Code == netease.QRScanned:
					l.status = status.Code
					if status.Nickname != "" {
						l.scanner, l.avatar = status.Nickname, status.AvatarURL
					}
				default:
					l.err = status.Message
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				done <- l.status == netease.QRExpired || l.finished || l.err != ""
			})
			select {
			case <-ctx.Done():
				return
			case stop := <-done:
				if stop {
					return
				}
			}
			timer.Reset(2 * time.Second)
		}
	}()
}

func (a *app) acceptLoginSession(gen int, session *netease.LoginSession) {
	l := &a.login
	l.busy = false
	if err := session.Activate(); err != nil {
		l.err = "无法保存登录，请重试"
		return
	}
	l.status, l.finished, l.draft = netease.QRConfirmed, true, ""
	prof := session.Profile
	if l.inline {
		if a.route.page != pageHome || l.static || a.settings.PowerSaver || a.motion == motionOff {
			a.finishHomeLogin(gen, prof)
		} else {
			time.AfterFunc(homeStampHold, func() {
				a.post(func() { a.finishHomeLogin(gen, prof) })
			})
		}
		return
	}
	a.signedIn(prof)
	a.pickUp(prof.UserID)
	a.closeLoginSoon(gen)
}

func (a *app) finishHomeLogin(gen int, prof *netease.Profile) {
	if !a.acceptsLogin(gen) || !a.login.finished {
		return
	}
	// Keep only the outgoing face, never the login request or Cookie draft.
	l := &a.login
	var front *loginState
	if a.route.page == pageHome && !l.static && !a.settings.PowerSaver && a.motion != motionOff {
		front = &loginState{inline: true, finished: true, status: netease.QRConfirmed, code: l.code, confirmedQR: l.confirmedQR}
	}
	a.resetLogin(false)
	a.signedIn(prof)
	a.homeSections.admission.front = front
	a.pickUp(prof.UserID)
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open = false
			}
		})
	}()
}

func (a *app) signOut() {
	a.resetLogin(false)
	netease.Logout()
	a.signedIn(nil)
}

// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog(c *ui.Context) {
	p := a.pal
	l := &a.login
	a.dialog(c, "login", 0.35, &l.open, func(panel ui.Element) {
		a.pane(panel, 26, false)
		panel.Width(340).Padding(28, 28, 26, 28).Gap(6).AlignItems(ui.Center)
		title, sub := "扫码登录", "打开网易云音乐 App，扫一扫登录"
		switch {
		case l.finished:
			title, sub = "登录成功", "欢迎回来，"+a.profileName()
		case l.err != "":
			sub = l.err
		case l.status == netease.QRScanned:
			title, sub = "扫描成功", "请在手机上确认登录"
		case l.status == netease.QRExpired:
			sub = "二维码已失效"
		}
		ui.Text(c, title).FontSize(20).FontWeight(700)
		ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)

		ui.Box(c).Size(212, 212).Radius(14).Background(ui.RGB(255, 255, 255)).Border(1, p.hairline).Children(func() {
			if l.code != nil {
				code := l.code
				opacity := float32(1)
				if l.status == netease.QRScanned || l.status == netease.QRExpired || l.finished || l.err != "" {
					opacity = 0.12
				}
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(opacity).
					Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
			} else if l.err == "" {
				// On white whatever the appearance, as the code is.
				s := shimmer{base: ui.RGBA(0, 0, 0, 0.08), sheen: ui.RGBA(0, 0, 0, 0.03)}.in(c)
				qrSkeleton(c, s, 14).Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
				switch {
				case l.finished || l.status == netease.QRScanned:
					if bmp := bitmap(a.art.get(netease.Sized(l.avatar, 160), false)); bmp != nil {
						pic := ui.Box(c).Size(72, 72).Radius(36).Shadow(0, 6, 16, -4, ui.RGBA(0, 0, 0, 0.3))
						in := artIn(pic, bmp)
						pic.Children(func() { artImage(c, bmp, 36, in) })
					}
					if l.scanner != "" {
						ui.Text(c, l.scanner).FontSize(14).FontWeight(600).TextColor(ui.Hex("#1d1d1f"))
					}
				case l.status == netease.QRExpired || l.err != "":
					if pillButton(c.Key("refresh"), iconRepeat, "刷新二维码", p.accent, p.onAccent).Clicked() {
						a.openLogin()
					}
				}
			})
		})
		ui.Text(c, "登录后，每日推荐与歌单将根据你的口味生成").FontSize(11.5).TextColor(p.faint).Margin(16, 0, 0, 0)
	})
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := ui.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow(c *ui.Context) {
	p := a.pal
	b := ui.ButtonBase(c.Key("account")).Height(40).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || a.accountOpen && a.profile != nil {
		b.Background(p.hover)
	}
	if a.profile == nil {
		a.accountOpen = false
		b.Label("登录").Children(func() {
			ui.Box(c).Size(26, 26).Radius(13).Background(p.press).Center().Children(func() {
				ui.Icon(c, iconUser).Size(14, 14).TextColor(p.muted)
			})
			ui.Text(c, "登录网易云音乐").FontSize(13).FontWeight(500).TextColor(p.muted)
		})
		if b.Clicked() {
			a.openLogin()
		}
		return
	}
	prof := a.profile
	b.Label(prof.Nickname).Expanded(a.accountOpen).Children(func() {
		a.avatar(c, prof.AvatarURL, 26, p.press)
		ui.Text(c, prof.Nickname).FontSize(13).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Icon(c, iconUpDown).Size(13, 13).TextColor(p.faint)
	})
	if b.Clicked() {
		a.accountOpen = !a.accountOpen
	}
	a.accountMenu(c, b)
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the listener's own page and the settings, then
// signing out.
func (a *app) accountMenu(c *ui.Context, row ui.Element) {
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("account-menu"), row, &a.accountOpen, func(panel ui.Element) {
		a.pane(panel, 20, false)
		panel.AttachTo(row, ui.AnchorTopStart, ui.AnchorBottomStart).Margin(0, 0, 6, 0).Padding(6).Gap(1).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96, Y: 4}, Exit: &ui.Motion{Scale: 0.98}})
		if w := row.Bounds().W; w > 0 {
			panel.Width(w)
		}
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		if a.menuItem(c, iconUser, "我的主页", "").AutoFocus().Clicked() {
			a.accountOpen = false
			a.open(route{page: pageUser, id: a.profile.UserID})
		}
		if a.menuItem(c, iconSettings, "设置…", shortcut).Clicked() {
			a.accountOpen = false
			a.openSettings()
		}
		ui.Box(c).Height(0.5).Margin(4, 8).Background(pop.edge)
		if a.menuItem(c, iconSignOut, "退出登录", "").Clicked() {
			a.accountOpen = false
			a.signOut()
		}
	})
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(c *ui.Context, icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItem).Label(label).Height(30).PaddingX(8).Gap(9).Radius(14).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || b.FocusVisible() {
		b.Background(p.press)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(p.muted)
		ui.Text(c, label).FontSize(13).Grow(1)
		if shortcut != "" {
			ui.Text(c, shortcut).FontSize(12).TextColor(p.faint)
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(c *ui.Context, title string, lists []netease.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	ui.Row(c.Key(title)).AlignItems(ui.Center).Margin(18, 0, 6, 0).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(28).PaddingX(10).Gap(6).Radius(8).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label(title)
		if b.Clicked() {
			*collapsed = !*collapsed
		}
		b.Expanded(!*collapsed)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Text(c, title).FontSize(a.side().title).FontWeight(600).TextColor(p.faint).Grow(1)
			turn := float32(0)
			if *collapsed {
				turn = -90
			}
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.faint).Rotate(b.AnimateTo("turn", turn, motionFast))
		})
		if mine && iconButton(c.Key("new"), iconPlus, 13, p.faint, "新建歌单").Size(26, 26).Radius(8).Clicked() {
			a.newPlaylist(nil)
		}
	})
	if !*collapsed {
		rows := ui.Column(c.Key(title + "-rows")).Gap(4)
		if a.motion > motionOff {
			rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
		}
		rows.Children(func() {
			group := 1
			if mine {
				group = 0
			}
			shown := a.legacySideShown(c, len(lists), group)
			a.playlistRows(c, lists[:shown], mine)
			if shown < len(lists) {
				kind := mineSaved
				if mine {
					kind = mineMade
				}
				a.sideMore(c, len(lists), kind)
			}
		})
	}
}

// playlistRows lists playlists in the sidebar.
func (a *app) playlistRows(c *ui.Context, lists []netease.Playlist, mine bool) {
	p := a.pal
	for i := range lists {
		pl := &lists[i]
		selected := a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlaying
		d := a.side()
		b := ui.ButtonBase(c.Key(pl.ID)).Height(d.row).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name)
		if b.Hovered() && !selected {
			b.Background(p.hover)
		}
		b.Children(func() {
			if selected {
				a.navPill(c)
			}
			a.cover(c, a.playlistCover(pl), 96, d.cover, d.coverRadius)
			ui.Text(c, pl.Name).FontSize(d.text).SingleLine().Shrink(1).MinWidth(0)
		})
		switch {
		case mine && pl.SpecialType != 5:
			a.contextMenu(b, false, func() [][]menuAction { return a.playlistMenu(pl) }, nil)
		case !mine:
			a.contextMenu(b, false, func() [][]menuAction {
				return [][]menuAction{{{label: "取消收藏", do: func() { a.toggleSaved(*pl) }}}}
			}, nil)
		}
		if b.Clicked() {
			a.open(route{page: pagePlaylist, id: pl.ID})
		}
	}
}
