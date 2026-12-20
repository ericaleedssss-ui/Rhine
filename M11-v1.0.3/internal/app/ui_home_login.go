// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

const (
	qrExpired   = 800
	qrWaiting   = 801
	qrScanned   = 802
	qrConfirmed = 803
)

var (
	loginTicket = ui.Hex("#1b1c20")
	loginStub   = ui.Hex("#25262b")
	loginPaper  = ui.Hex("#f6f4ef")
	loginOrange = ui.Hex("#ff6633")
	loginInk    = ui.Hex("#18191b")
	loginMuted  = ui.Hex("#8a868e")
	loginScan   = strokeIcon(`<path d="M8 4H4v4m12-4h4v4M4 16v4h4m12-4v4h-4M4 12h16"/>`)
)

func (a *app) rhineGuestLogin(c *ui.Context, width, tear float32) ui.Element {
	l := &a.login
	if !l.inline && !l.open && !a.loginRestoring && a.win != nil {
		a.startLoginQR(true)
	}
	l.static = !a.homeMotion(c)
	if l.inline && l.status == qrWaiting && !l.deadline.IsZero() && !c.Now().Before(l.deadline) {
		l.status = qrExpired
		if l.cancel != nil {
			l.cancel()
		}
	}
	box := ui.Box(c).Width(width).Height(homeTicketHeight).Shrink(0).Margin(24, 0, 0, 0).Radius(22).Clip().
		Focusable().FocusRing(false).Label("网易云音乐登录区")
	box.Draw(func(p *ui.Painter, r ui.Rect) { drawLoginTicket(p, r, tear) }).Children(func() {
		a.loginTicketCopy(c.Key("copy"), tear)
		a.loginTicketStub(c.Key("stub"), tear, width-tear, l)
	})
	return box
}

func (a *app) revealGuestLogin(c *ui.Context, viewport, banner ui.Rect) {
	animation := homeScrollSnap
	if a.motion != motionOff && !c.Preferences().ReduceMotion {
		animation = ui.Animation{Duration: 440 * time.Millisecond, Ease: homeCopyEase}
	}
	s := &a.pageScroll
	center := viewport.Y + (viewport.H-banner.H)/2
	s.ScrollTo(s.X, max(0, s.Y+banner.Y-center), animation)
}

// Each half is cut away at the tear so the home backdrop shows through.
func drawLoginTicket(p *ui.Painter, r ui.Rect, tear float32) {
	x, y, bottom := r.X+tear, r.Y, r.Y+r.H
	const radius, tangent = 13, 13 * 0.55228475
	var left, right ui.Path
	left.MoveTo(r.X, y).LineTo(x-radius, y).
		CubeTo(x-radius, y+tangent, x-tangent, y+radius, x, y+radius).
		LineTo(x, bottom-radius).CubeTo(x-tangent, bottom-radius, x-radius, bottom-tangent, x-radius, bottom).
		LineTo(r.X, bottom).Close()
	right.MoveTo(r.X+r.W, y).LineTo(x+radius, y).
		CubeTo(x+radius, y+tangent, x+tangent, y+radius, x, y+radius).
		LineTo(x, bottom-radius).CubeTo(x+tangent, bottom-radius, x+radius, bottom-tangent, x+radius, bottom).
		LineTo(r.X+r.W, bottom).Close()
	p.Clip(r, 22, func() {
		p.FillPath(&left, loginTicket)
		p.FillPath(&right, loginStub)
	})
	fill := func(x, y, width, height float32, color ui.Color, radius float32) {
		p.Fill(ui.Rect{X: x, Y: y, W: width, H: height}, color, radius)
	}
	for dot := y + 20; dot < bottom-20; dot += 5 {
		fill(x-1, dot, 2, 2, loginPaper.Alpha(.22), 1)
	}
	staffTop := y + (r.H-45)/2
	for i := range 5 {
		fill(r.X, staffTop+float32(i)*11, tear-31, 1, loginPaper.Alpha(.07), 0)
	}
	for _, offset := range []float32{32, 27} {
		fill(x-offset, staffTop, 1.5, 45, loginPaper.Alpha(.22), 0)
	}
}

func (a *app) loginTicketCopy(c *ui.Context, width float32) {
	inset := min(132, max(51, (width-260)*.56))
	right := min(44, max(22, (width-235)*.25))
	ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(width).Children(func() {
		ui.Text(c.Key("clef"), "𝄞").Absolute().Left(min(34, inset*.3)).Top(38).
			Font("Noto Music").FontSize(min(96, inset+12)).LineHeight(1).TextColor(loginPaper.Alpha(.14))
		ui.Text(c.Key("note"), "♪").Absolute().Right(42).Top(78).
			Font("Noto Music").FontSize(34).LineHeight(1).TextColor(loginOrange)
		ui.Column(c.Key("heading")).Absolute().Left(inset).Right(right).Top(0).Bottom(0).
			Justify(ui.Center).Children(func() {
			ui.Row(c.Key("title")).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, "登录网易云音乐").FontSize(26).FontWeight(700).LetterSpacing(-.26).TextColor(loginPaper)
				ui.Box(c.Key("accent")).Size(7, 7).Radius(3.5).Background(loginOrange).Margin(6, 0, 0, 0)
			})
			ui.Text(c, "同步你的歌单、喜欢和播放记录。下面这些功能需要登录后使用。").
				FontSize(13.5).LineHeight(1.45).TextColor(loginPaper.Alpha(.6)).Margin(10, 0, 0, 0)
			ui.Row(c.Key("features")).Wrap().Gap(8).Margin(22, 0, 0, 0).Children(func() {
				for _, feature := range []string{"每日推荐", "私人 FM", "私人雷达", "这一周的谱子", "我的歌单"} {
					ui.Text(c.Key(feature), feature).FontSize(12).SingleLine().Shrink(0).Radius(99).
						Padding(5, 12).Background(loginPaper.Alpha(.06)).TextColor(loginPaper.Alpha(.8))
				}
			})
		})
	})
}

func (a *app) loginTicketStub(c *ui.Context, tear, width float32, l *loginState) {
	// At narrow widths the QR and instructions stack to keep the code large.
	vertical := width < 305
	inset := min(40, max(15, (width-230)*.25))
	tail := min(26, max(8, (width-223)*.19))
	ui.Box(c).Absolute().Left(tear).Top(0).Bottom(0).Width(width).Children(func() {
		if l.inline && l.cookie && !l.finished {
			ui.Column(c.Key("form")).Absolute().Left(inset).Right(tail).Top(0).Bottom(0).
				Justify(ui.Center).Gap(8).Children(func() { a.loginTicketCookie(c) })
			return
		}
		ui.Box(c.Key("barcode")).Absolute().Right(tail+12).Top(54).Size(16, 120).
			Draw(func(p *ui.Painter, r ui.Rect) {
				for y := float32(0); y < r.H; y += 13 {
					for _, bar := range [][2]float32{{0, 2}, {4, 1}, {8, 3}} {
						if height := min(bar[1], r.H-y-bar[0]); height > 0 {
							p.Fill(ui.Rect{X: r.X, Y: r.Y + y + bar[0], W: r.W, H: height}, loginPaper.Alpha(.2), 0)
						}
					}
				}
			})
		ui.Text(c.Key("serial"), "1130 · R · 07").Absolute().Right(tail - 40).Top(109).Width(90).
			Font("Consolas").LetterSpacing(1.4).FontSize(8).TextAlign(ui.Center).TextColor(loginPaper.Alpha(.22)).Rotate(90)
		var content ui.Element
		size := float32(100)
		if vertical {
			content = ui.Column(c.Key("scan")).Center().Gap(6)
		} else {
			gap := min(22, max(12, (width-305)*.35))
			content = ui.Row(c.Key("scan")).AlignItems(ui.Center).Gap(gap)
			size = min(136, width-inset-tail-35-gap-108)
		}
		content.Absolute().Left(inset).Right(tail + 35).Top(0).Bottom(0).Children(func() {
			a.loginTicketQR(c.Key("qr"), size, l)
			a.loginTicketInfo(c.Key("info"), vertical, l)
		})
	})
}

func (a *app) loginTicketQR(c *ui.Context, size float32, l *loginState) {
	status, code := l.status, l.code
	if !l.inline {
		status, code = 0, nil
	}
	refresh := l.inline && (status == qrExpired || l.err != "")
	var tile ui.Element
	if refresh {
		tile = ui.ButtonBase(c).Label("刷新二维码")
	} else {
		tile = ui.Box(c)
	}
	tile.Size(size, size).Shrink(0).Radius(12).Background(white).Clip().Center().Children(func() {
		if code != nil {
			modules := ui.Box(c.Key("modules")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough()
			if status == qrConfirmed {
				// Behind the admission stamp the old QR is a single dimmed
				// bitmap, not hundreds of transformed squares and a blur pass.
				if l.confirmedQR == nil {
					l.confirmedQR = ui.NewBitmap(code.Image())
				}
				qrFace := l.confirmedQR
				modules.Opacity(.27).Draw(func(p *ui.Painter, r ui.Rect) { p.Image(qrFace, r, ui.Contain) })
			} else {
				pad := 4 * size / float32(code.Size+8)
				modules.Draw(func(p *ui.Painter, r ui.Rect) { drawQR(p, r, code, pad) })
				if status != qrWaiting || refresh {
					modules.Blur(3).Opacity(.30)
				}
			}
		} else if !refresh && status != qrConfirmed {
			ui.Icon(c, loginScan).Size(30, 30).TextColor(loginInk.Alpha(.2))
		}
		switch {
		case refresh:
			ui.Text(c, "刷新").FontSize(11.5).FontWeight(600).TextColor(white).
				Padding(6, 14).Radius(99).Background(loginTicket)
		case status == qrConfirmed:
			a.loginAdmissionStamp(c.Key("stamp"), size, l)
		case status == qrScanned:
			label, symbol, fill, ink := "已扫码", iconUser, ui.Hex("#d9d6dc"), loginMuted
			ui.Column(c.Key("overlay")).AlignItems(ui.Center).Gap(8).Children(func() {
				avatar := bitmap(a.art.get(music.SizedImage(l.avatar, 160), false))
				if avatar != nil {
					circle := ui.Box(c).Size(44, 44).Radius(22).Border(3, white)
					region := artIn(circle, avatar)
					circle.Children(func() { artImage(c, avatar, 22, region) })
				} else {
					ui.Box(c).Size(44, 44).Radius(22).Background(fill).Center().Children(func() {
						ui.Icon(c, symbol).Size(22, 22).TextColor(ink)
					})
				}
				ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(loginInk)
			})
		}
	})
	if refresh && tile.Clicked() {
		a.startLoginQR(true)
	}
}

func (a *app) loginTicketInfo(c *ui.Context, vertical bool, l *loginState) {
	title, detail, timer := "扫码登录", "打开网易云音乐 App\n点击「扫一扫」", "正在获取二维码…"
	if l.inline {
		switch {
		case l.err != "":
			detail, timer = l.err, "点击二维码重试"
		case l.status == qrScanned:
			title, detail, timer = "已扫码", "请在手机上\n点「确认登录」", "等待确认"
		case l.status == qrExpired:
			title, detail, timer = "二维码已过期", "二维码 2 分钟有效\n点击二维码刷新", "已过期"
		case l.status == qrConfirmed:
			title, detail, timer = "登录成功", "正在同步歌单…", "同步中"
		case l.status == qrWaiting:
			remaining := l.deadline.Sub(c.Now())
			seconds := max(0, int(math.Ceil(remaining.Seconds())))
			timer = fmt.Sprintf("等待扫码 · %d:%02d", seconds/60, seconds%60)
			if seconds > 0 {
				c.After(remaining - time.Duration(seconds-1)*time.Second)
			}
		}
	}
	column := ui.Column(c).MinWidth(0).Gap(6)
	if vertical {
		column.AlignItems(ui.Center).Gap(4)
	}
	column.Children(func() {
		ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(loginPaper)
		body := ui.Text(c, detail).FontSize(11.5).LineHeight(1.4).TextColor(loginPaper.Alpha(.55))
		if vertical {
			body.TextAlign(ui.Center)
		}
		ui.Row(c.Key("timer")).Gap(6).AlignItems(ui.Center).Children(func() {
			dot, ink := loginOrange, loginPaper.Alpha(.55)
			if l.status == qrExpired || l.finished || l.err != "" {
				dot, ink = loginMuted, loginMuted
			}
			ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(dot)
			ui.Text(c, timer).Font("Consolas").FontSize(10.5).TextColor(ink)
		})
		if !l.finished && loginTicketLink(c.Key("cookie"), "用 Cookie 登录").Clicked() && !l.open {
			a.resetLogin(true)
			a.login.cookie = true
		}
	})
}

func loginTicketLink(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c).Label(label).Padding(3, 0)
	ink := loginPaper.Alpha(.6)
	if b.Hovered() || b.FocusVisible() {
		ink = loginPaper
	}
	b.Children(func() { ui.Text(c, label).FontSize(11.5).TextColor(ink).Underline() })
	return b
}

func (a *app) loginTicketCookie(c *ui.Context) {
	l := &a.login
	ui.TextArea(c.Key("draft"), &l.draft).Height(100).MinWidth(0).Radius(10).
		Border(1, loginPaper.Alpha(.14)).Background(loginTicket).Padding(10).
		Font("Consolas").FontSize(10.5).TextColor(loginPaper).
		Placeholder("粘贴 MUSIC_U=…; __csrf=…").Label("网易云音乐 Cookie")
	ui.Row(c.Key("actions")).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		if loginTicketLink(c.Key("scan"), "← 扫码").Clicked() {
			a.startLoginQR(true)
			return
		}
		label := "登录"
		if l.busy {
			label = "登录中…"
		}
		b := ui.ButtonBase(c.Key("submit")).Label("Cookie 登录").Disabled(l.busy).
			Radius(99).Padding(6, 16).Background(loginOrange)
		b.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(700).TextColor(loginInk) })
		if b.Clicked() {
			a.submitLoginCookie()
		}
	})
	note := "只保存在本机，不会上传"
	if l.err != "" {
		note = l.err
	}
	ui.Text(c, note).FontSize(10.5).TextColor(loginPaper.Alpha(.65))
}

func loginCookieValues(header string) (login, csrf string) {
	for _, part := range strings.FieldsFunc(header, func(r rune) bool { return r == ';' || r == '\r' || r == '\n' }) {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(name) {
		case "MUSIC_U":
			login = strings.TrimSpace(value)
		case "__csrf":
			csrf = strings.TrimSpace(value)
		}
	}
	return
}

func (a *app) submitLoginCookie() {
	draft := strings.TrimSpace(a.login.draft)
	login, _ := loginCookieValues(draft)
	if login == "" {
		a.login.err = "请粘贴包含 MUSIC_U 的 Cookie"
		return
	}
	ctx := a.resetLogin(true)
	a.login.cookie, a.login.busy = true, true
	gen := a.login.gen
	if a.win == nil {
		return
	}
	go func() {
		mem := accountExtensions().Membership
		var acc *music.Account
		var err error
		if mem == nil {
			err = music.ErrUnsupported
		} else {
			acc, err = mem.ImportCookie(ctx, draft)
		}
		a.post(func() {
			if !a.acceptsLogin(gen) {
				return
			}
			if err != nil || acc == nil {
				a.login.busy = false
				a.login.err = "登录失败，请检查 Cookie 是否有效"
				return
			}
			a.login.busy = false
			a.login.finished = true
			a.login.status = qrConfirmed
			a.login.stampAt = time.Now()
			a.signedIn(acc)
		})
	}()
}
