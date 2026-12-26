package app

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"netease-music-mygo/internal/music"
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
	scanned     bool
	scanner     string
	avatar      string
	err         string
	finished    bool
	cookie      bool
	cookieText  string
	cookieBusy  bool
	cookieErr   string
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
	gen := a.accountScope.Current()
	go func() {
		var prof *music.Account
		if _, err := sources.Of(accountRef("")); err == nil {
			prof = accountAtBoot()
		}
		a.post(func() {
			a.loginRestoring = false
			if gen == a.accountScope.Current() {
				a.signedIn(prof)
				if a.clipboardLinkForeground() {
					a.clipboardLinkFocused()
				}
			}
		})
	}()
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *music.Account) {
	if a.pl != nil {
		a.pl.RestartListeningSample()
		a.commitWeekProgress()
		// A quick return to this account must reread its most recent week.
		ledgerPending.Wait()
	}
	a.privKnown, a.privAsked = nil, nil
	a.recent.invalidate()
	for _, e := range a.likeEdits {
		if e.timer != nil {
			e.timer.Stop()
		}
	}
	a.finishHomeMemoListening()
	a.accountScope.Advance()
	a.playlistPlay = nil
	a.musicLinks.clear()
	a.musicLinks.stopSearch()
	a.orderEdits = nil
	a.orderRevision++
	a.closeSongRecognition()
	a.songRecognition = recognitionView{}
	a.picked = pickedUp{}
	a.naming, a.deleting = nameDialog{}, deleteDialog{}
	a.resetCloudForAccount()
	a.queueRechecked = time.Time{}
	a.playlistSquare = playlistSquareState{}
	a.resetHomeForAccount()
	a.style = styleState{}
	a.resetMessagesForAccount()
	a.resetPrivateMessages()
	a.resetCollectionSocialForAccount()
	a.playIntent.ResetAccount()
	a.noteSpot()
	a.saveResume()
	a.resume = resumeState{}
	a.profile = prof
	accountUID.Store(a.uid())
	a.collectionSide.showAllGroup = ""
	a.uploadsFor(prof)
	if a.listen.syncTimer != nil {
		a.listen.syncTimer.Stop()
	}
	a.listen = listenState{}
	a.week = weekState{}
	a.accountPanel.member.Label = ""
	a.accountPanel.member.Expires = time.Time{}
	a.loadMemberships(prof)
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.togetherSignedIn(prof)

	a.recheckQueue(true)
	a.restoreDownloadQueue()
	a.mine, a.saved, a.liked = nil, nil, nil
	a.myAlbums, a.myAlbumsErr, a.myAlbumsBusy = nil, "", false
	a.likedPrograms, a.askedPrograms = nil, nil
	a.likePending, a.programLikePending = nil, nil
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[music.Ref]*music.Playlist{}
	a.loadingPl = map[music.Ref]bool{}
	a.plErr = map[music.Ref]string{}
	a.artists, a.albums, a.users, a.podcasts = map[music.Ref]*artistData{}, map[music.Ref]*albumData{}, map[music.Ref]*userData{}, map[music.Ref]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	a.loadHomeWeekly()
	if prof == nil {
		return
	}
	uid := a.uid()
	a.loadLiked(uid)
	a.loadMine(uid)
	a.loadMyAlbums()
}

func (a *app) loadLiked(uid int64) {
	gen := a.accountScope.Current()
	go func() {
		lib := accountExtensions().Library
		if lib == nil {
			return
		}
		ctx, cancel := sourceContext()
		defer cancel()
		ids, err := lib.LikedIDs(ctx, strconv.FormatInt(uid, 10))
		if err != nil {
			return
		}
		a.post(func() {
			if gen != a.accountScope.Current() || a.profile == nil || a.uid() != uid {
				return
			}
			liked := make(map[music.Ref]bool, len(ids))
			for _, id := range ids {
				liked[accountRef(id)] = true
			}
			a.liked = liked
		})
	}()
}

func (a *app) openLogin() {
	if !installedSource(accountSource) {
		a.open(route{page: pageHome})
		return
	}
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
	cancel := a.login.cancel
	go a.watchLogin(ctx, cancel, gen)
	go func() {
		defer cancel()
		src, err := sources.Of(accountRef(""))
		var prof *music.Account
		if err == nil {
			prof, err = src.SignIn(ctx, func(p music.SignInPrompt) {
				var code *qr.Code
				if p.QR != "" {
					code, _ = qr.Encode(p.QR, qr.M)
				}
				a.post(func() {
					l := &a.login
					if !a.acceptsLogin(gen) {
						return
					}
					switch {
					case code != nil:
						l.code = code
						l.status = qrWaiting
						if inline {
							l.deadline = time.Now().Add(homeLoginWindow)
						}
					case p.QR == "":
						l.scanned = true
						l.status = qrScanned
						if p.Name != "" {
							l.scanner, l.avatar = p.Name, p.Avatar
						}
					}
				})
			})
		}
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			l := &a.login
			if !a.acceptsLogin(gen) {
				return
			}
			switch {
			case err == nil:
				l.status, l.finished, l.draft = qrConfirmed, true, ""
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
				if prof != nil {
					a.pickUp(neteaseNum(prof.ID))
				}
				a.closeLoginSoon(gen)
			case l.code == nil:
				l.err = "无法获取二维码，请检查网络"
				if why := cmp.Or(refusal(err), netTrouble(err)); why != "" {
					l.err += "（" + why + "）"
				}
			default:
				l.err = cmp.Or(refusal(err), "登录失败，请稍后再试")
			}
		})
	}()
}

func (a *app) acceptsLogin(gen int) bool {
	l := &a.login
	return l.gen == gen && (l.open || l.inline)
}

// watchLogin stops the login gen once its dialog closes, or another takes
// its place, looking every two seconds as the code is polled.
func (a *app) watchLogin(ctx context.Context, cancel func(), gen int) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		a.post(func() {
			if !a.acceptsLogin(gen) {
				cancel()
			}
		})
	}
}

func (a *app) finishHomeLogin(gen int, prof *music.Account) {
	if !a.acceptsLogin(gen) || !a.login.finished {
		return
	}
	// Keep only the outgoing face, never the login request or Cookie draft.
	l := &a.login
	var front *loginState
	if a.route.page == pageHome && !l.static && !a.settings.PowerSaver && a.motion != motionOff {
		front = &loginState{inline: true, finished: true, status: qrConfirmed, code: l.code, confirmedQR: l.confirmedQR}
	}
	a.resetLogin(false)
	a.signedIn(prof)
	a.homeSections.admission.front = front
	if prof != nil {
		a.pickUp(neteaseNum(prof.ID))
	}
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
	// First, so that what signedIn(nil) loads is nobody's.
	if src, err := sources.Of(accountRef("")); err == nil {
		src.SignOut(context.Background())
	}
	a.signedIn(nil)
}

// askSignOut asks before signing out: next to the listener's own page in the
// account menu, it was easy to press by mistake.
func (a *app) askSignOut() {
	a.signingOut = true
	a.redraw()
}

// signOutDialog asks whether to sign out.
func (a *app) signOutDialog(c *ui.Context) {
	a.dialog(c, "sign-out", 0.35, &a.signingOut, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Width(400).TextColor(ink.text)
		name := ""
		if a.profile != nil {
			name = "“" + a.profile.Name + "”"
		}
		dialogHeader(c, ink, "退出登录", "确定退出"+accountSourceName()+"账号"+name+"吗？之后需要重新扫码或登录才能使用账号功能。", func() { a.signingOut = false })
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).AutoFocus().Clicked() {
				a.signingOut = false
			}
			if dangerButton(c.Key("ok"), "退出登录", iconSignOut, false).Clicked() {
				a.signingOut = false
				a.signOut()
			}
		})
	})
}
// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog(c *ui.Context) {
	p := a.pal
	l := &a.login
	a.dialog(c, "login", 0.35, &l.open, func(panel ui.Element) {
		a.pane(panel, 26, false)
		panel.Width(340).Padding(28, 28, 26, 28).Gap(6).AlignItems(ui.Center)
		if l.cookie && !l.finished {
			a.cookieLogin(c, panel)
			return
		}
		title, sub := "扫码登录", "打开"+accountSourceName()+" App，扫一扫登录"
		switch {
		case l.finished:
			title, sub = "登录成功", "欢迎回来，"+a.profileName()
		case l.err != "":
			sub = l.err
		case l.scanned:
			title, sub = "扫描成功", "请在手机上确认登录"
		}
		ui.Text(c, title).FontSize(20).FontWeight(700)
		ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)

		ui.Box(c).Size(212, 212).Radius(14).Background(ui.RGB(255, 255, 255)).Border(1, p.hairline).Children(func() {
			if l.code != nil {
				code := l.code
				opacity := float32(1)
				if l.scanned || l.finished || l.err != "" {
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
				case l.finished || l.scanned:
					if bmp := bitmap(a.art.get(sizedImage(l.avatar, 160), false)); bmp != nil {
						pic := ui.Box(c).Size(72, 72).Radius(36).Shadow(0, 6, 16, -4, ui.RGBA(0, 0, 0, 0.3))
						in := artIn(pic, bmp)
						pic.Children(func() { artImage(c, bmp, 36, in) })
					}
					if l.scanner != "" {
						ui.Text(c, l.scanner).FontSize(14).FontWeight(600).TextColor(ui.Hex("#1d1d1f"))
					}
				case l.status == qrExpired || l.err != "":
					if pillButton(c.Key("refresh"), iconRepeat, "刷新二维码", p.accent, p.onAccent).Clicked() {
						a.openLogin()
					}
				}
			})
		})
		ui.Text(c, "登录后，每日推荐与歌单将根据你的口味生成").FontSize(11.5).TextColor(p.faint).Margin(16, 0, 0, 0)
		if !l.finished && textLink(c.Key("to-cookie"), "没有手机 App？使用 Cookie 登录", p.muted).Clicked() {
			a.showCookieLogin()
		}
	})
}

// cookieLogin is the other face of the login dialog: a field for the
// MUSIC_U cookie of a browser signed in at music.163.com.
func (a *app) cookieLogin(c *ui.Context, panel ui.Element) {
	p := a.pal
	l := &a.login
	panel.AlignItems(ui.Stretch)
	ui.Text(c, "Cookie 登录").FontSize(20).FontWeight(700).TextAlign(ui.Center)
	ui.Text(c, "在浏览器登录 music.163.com，从开发者工具复制 Cookie 里的 MUSIC_U，粘贴到下面").
		FontSize(12.5).TextColor(p.muted).LineHeight(1.45).TextAlign(ui.Center).Margin(0, 0, 12, 0)
	in := ui.TextInput(c.Key("cookie"), &l.cookieText).Placeholder("MUSIC_U=… 或整段 Cookie").Label("Cookie").
		Password().FontSize(13).AutoFocus().Disabled(l.cookieBusy)
	if in.Submitted() {
		a.importCookie()
	}
	if l.cookieErr != "" {
		ui.Text(c, l.cookieErr).FontSize(12).TextColor(dangerColor).LineHeight(1.4).Margin(4, 0, 0, 0)
	}
	ui.Text(c, "Cookie 等同于账号密码，不要发给任何人。Rhine 只把它存在本机的系统凭据里").
		FontSize(11.5).TextColor(p.faint).LineHeight(1.45).Margin(8, 0, 0, 0)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Margin(16, 0, 0, 0).Children(func() {
		if textLink(c.Key("to-qr"), "返回扫码登录", p.muted).Clicked() && !l.cookieBusy {
			a.showQRLogin()
		}
		ui.Box(c).Grow(1)
		label := "登录"
		if l.cookieBusy {
			label = "正在验证…"
		}
		if primaryButton(c.Key("cookie-ok"), label, nil, p, l.cookieBusy || strings.TrimSpace(l.cookieText) == "").Clicked() {
			a.importCookie()
		}
	})
}

// showCookieLogin turns the login dialog to the cookie field. Nobody scans
// the code meanwhile, and waiting for that would hold up the cookie: a plugin
// takes one sign-in at a time.
func (a *app) showCookieLogin() {
	l := &a.login
	l.cookie, l.cookieErr = true, ""
	if l.cancel != nil {
		l.cancel()
	}
}

// showQRLogin turns the login dialog back to the QR code, a new one, as the
// last stopped being waited for.
func (a *app) showQRLogin() {
	text := a.login.cookieText
	inline := a.login.inline
	a.login.cookie, a.login.cookieErr = false, ""
	if a.login.cancel != nil {
		a.startLoginQR(inline)
		a.login.cookieText = text
	}
}

// importCookie signs in with the cookie in the login dialog, off the frame.
func (a *app) importCookie() {
	l := &a.login
	if l.cookieBusy || strings.TrimSpace(l.cookieText) == "" {
		return
	}
	l.cookieBusy, l.cookieErr = true, ""
	gen, text := l.gen, l.cookieText
	go func() {
		prof, err := cookieSignIn(text)
		a.post(func() {
			l := &a.login
			if gen != l.gen {
				return
			}
			l.cookieBusy = false
			switch {
			case errors.Is(err, music.ErrSignIn):
				l.cookieErr = cmp.Or(refusal(err), "Cookie 无效或已过期，请重新复制 MUSIC_U")
			case prof == nil:
				l.cookieErr = "无法验证 Cookie，请检查网络"
				if why := cmp.Or(refusal(err), netTrouble(err)); why != "" {
					l.cookieErr += "（" + why + "）"
				}
			default:
				// Signed in, even if the keychain would not keep the session:
				// then it lasts until the app quits.
				l.cookieText, l.finished = "", true
				l.scanner, l.avatar = prof.Name, prof.ImageURL
				a.signedIn(prof)
				a.pickUp(neteaseNum(prof.ID))
				a.closeLoginSoon(gen)
			}
		})
	}()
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

// uid is NetEase's number of the listener signed in, as Cloudy's own
// files and NetEase's numeric calls key them; 0 signed out.
func (a *app) uid() int64 {
	if a.profile == nil {
		return 0
	}
	return neteaseNum(a.profile.ID)
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Name
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(c *ui.Context, icon *ui.SVG, label, shortcut string) ui.Element {
	return menuItemWithPalette(c, a.pal, icon, label, shortcut)
}

func menuItemWithPalette(c *ui.Context, p palette, icon *ui.SVG, label, shortcut string) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItem).Label(label).Height(30).PaddingX(8).Gap(9).Radius(14).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || b.FocusVisible() {
		b.Background(p.press)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(p.muted)
		ui.Text(c, label).FontSize(13).Grow(1).MinWidth(0).SingleLine()
		if shortcut != "" {
			ui.Text(c, shortcut).FontSize(12).TextColor(p.faint)
		}
	})
	return b
}
// bootRetries is how long, and how often, the session in the keychain is
// tried again while NetEase cannot be reached: started at login, the app
// opens before the network is up, and a first failed try showed the
// listener signed out at every boot. Tests shorten it.
var bootRetries = struct {
	every time.Duration
	tries int
}{3 * time.Second, 40}

// accountAtBoot returns who the source's session belongs to, asking again
// while the network is not up yet, or nil once the source says nobody is
// signed in or still cannot be reached after bootRetries. Only an answer
// from the source signs the listener out.
func accountAtBoot() *music.Account {
	for try := 0; ; try++ {
		p, err := accountOf()
		switch {
		case err == nil && p == nil, errors.Is(err, music.ErrSignIn):
			return nil
		case err == nil:
			return p
		case try+1 >= bootRetries.tries:
			return nil
		}
		time.Sleep(bootRetries.every)
	}
}

// accountOf asks the account's source who is signed in; tests replace it.
var accountOf = func() (*music.Account, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return src.Account(ctx)
}

// cookieSignIn signs in with a cookie at the account's source.
func cookieSignIn(text string) (*music.Account, error) {
	m := accountExtensions().Membership
	if m == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return m.ImportCookie(ctx, text)
}
