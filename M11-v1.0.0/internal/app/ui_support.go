package app

import (
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo/ui"
)

const supportNumFamily = "Cloudy Numerals"

var supportNumerals = sync.OnceFunc(func() {
	font, err := supportFiles.ReadFile("support/BarlowCondensed-SemiBold.ttf")
	if err == nil {
		err = ui.RegisterFont(font, supportNumFamily)
	}
	if err != nil {
		log.Printf("support: numerals: %v", err)
	}
})

func supportNum(c *ui.Context, s string, size float32) ui.Element {
	supportNumerals()
	return ui.Text(c, s).Font(supportNumFamily).FontSize(size).FontWeight(600).FontFeatures("tnum")
}

var supportAuthor = sync.OnceValue(func() *ui.Bitmap {
	b, _ := supportFiles.ReadFile("support/nya.jpg")
	return supportAvatarBitmap("nya.jpg", b)
})

func (a *app) supportCard(k *settingsKit) {
	ui.Row(k.c).Padding(16, 20).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(k.c, "感谢 nya-owo 开发 Cloudy。").FontSize(13).Grow(1)
		if k.button("support-cloudy", "支持 Cloudy 作者", nil, false, false).Clicked() {
			a.support.page, a.support.all, a.support.shown = true, false, false
			a.support.selected, a.support.scroll = 0, ui.ScrollState{}
			a.settingsTab, a.settingsQuery = settingsAbout, ""
			k.c.AnimationFrame()
		}
	})
}

func (a *app) supportPage(k *settingsKit) {
	c, ink := k.c, k.ink
	st := &a.support
	wall := a.supportWall()
	fill, edge := a.cardColors()
	ui.Column(c).Gap(16).Children(func() {
		if k.button("support-back", "返回关于", iconBack, false, false).AlignSelf(ui.Start).Clicked() {
			st.page, st.shown = false, false
			c.AnimationFrame()
		}
		ui.Column(c).Padding(20).Gap(14).Radius(20).Background(fill).Border(.5, edge).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				if bmp := supportAuthor(); bmp != nil {
					ui.Image(c, bmp).Size(46, 46).Radius(23).Fit(ui.Cover)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, "支持 Cloudy").FontSize(26).FontWeight(700)
					ui.Text(c, "支持 Cloudy 作者 nya-owo，所有功能仍向每个人免费开放。").FontSize(12).TextColor(ink.muted)
				})
			})
			ui.Row(c).Gap(14).Wrap().Children(func() {
				for _, stat := range []struct {
					n     int
					label string
				}{{wall.Updates, "次更新"}, {wall.Issues, "项反馈"}, {wall.PRs, "个贡献合并"}} {
					if stat.n > 0 {
						ui.Text(c, fmt.Sprintf("%d %s", stat.n, stat.label)).FontSize(12).TextColor(ink.muted)
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				a.segmented(c.Key("support-method"), &st.method, "微信", "支付宝")
				label := "显示收款码"
				if st.shown {
					label = "收起收款码"
				}
				if k.button("support-code-toggle", label, nil, false, false).Clicked() {
					st.shown = !st.shown
				}
				if k.button("support-afdian", "爱发电", iconExternal, false, false).Clicked() {
					openLink("https://ifdian.net/a/nya12138")
				}
			})
			if st.shown {
				if code := supportCodes()[st.method]; code != nil {
					ui.Image(c.Key("support-code"), code).Size(160, 160).Fit(ui.Contain).
						Label([]string{"微信收款码", "支付宝收款码"}[st.method])
				}
			}
		})
		ui.Column(c).Padding(20).Gap(14).Radius(20).Background(fill).Border(.5, edge).Children(func() {
			a.supportSeatWall(k, wall.Supporters)
		})
	})
}

func (a *app) supportSeatWall(k *settingsKit, seated []supporter) {
	c, ink, st := k.c, k.ink, &a.support
	seats, next := supportSeats(seated)
	block := (next - 1) / supportBlock * supportBlock
	if st.selected > 0 {
		block = (st.selected - 1) / supportBlock * supportBlock
	}
	supportNum(c, fmt.Sprintf("NO. %03d – %03d", block+1, block+supportBlock), 14).TextColor(a.pal.accent)
	ui.Text(c, "感谢墙").FontSize(22).FontWeight(700)
	row, place := seatPlace(next)
	ui.Text(c, fmt.Sprintf("已入座 %d 位 · 余座 %d · 下一席 %03d（第 %d 排 %d 座）",
		len(seated), seats-len(seated), next, row, place)).FontSize(12).TextColor(ink.muted)

	var occupied [supportBlock]supporter
	for _, s := range seated {
		if s.No > block && s.No <= block+supportBlock {
			occupied[s.No-block-1] = s
		}
	}
	ui.Grid(c).Columns(supportRowSeats).Gap(5).Children(func() {
		for i, supporter := range occupied {
			no := block + i + 1
			cell := c.Key(no)
			switch {
			case supporter.No > 0:
				b := ui.ButtonBase(cell).Height(20).Radius(4).Center().
					Label(fmt.Sprintf("%03d · %s", no, supporter.Name)).Tooltip(supporter.Name).
					Background(a.pal.accent.Alpha(.26))
				if st.selected == no || b.Hovered() {
					b.Background(a.pal.accent.Alpha(.48))
				}
				if b.Clicked() {
					st.selected = no
				}
			case no == next:
				ui.Box(cell).Height(20).Radius(4).Center().Border(1, a.pal.accent.Alpha(.6)).Children(func() {
					supportNum(c, fmt.Sprintf("%03d", no), 11).TextColor(a.pal.accent)
				})
			default:
				ui.Box(cell).Height(20).Radius(4).Background(ink.hover)
			}
		}
	})
	if st.selected == 0 {
		shown := len(seated)
		if !st.all {
			shown = min(shown, supportWallRows)
		}
		for _, s := range seated[:shown] {
			a.supportSeatRow(c, ink, s)
		}
		if len(seated) > supportWallRows {
			label := "查看全部"
			if st.all {
				label = "收起名单"
			}
			if k.button("support-all", label, nil, false, false).AlignSelf(ui.Start).Clicked() {
				st.all = !st.all
			}
		}
	} else {
		s := occupied[(st.selected-1)%supportBlock]
		if s.No != 0 {
			a.supportSeatRow(c, ink, s)
		}
		if k.button("support-reset", "返回支持者名单", nil, false, false).AlignSelf(ui.Start).Clicked() {
			st.selected = 0
		}
	}
}

func (a *app) supportSeatRow(c *ui.Context, ink paneInk, s supporter) {
	ui.Row(c.Key(s.No)).Gap(10).AlignItems(ui.Center).Children(func() {
		if bmp := a.supportAvatar(s); bmp != nil {
			ui.Image(c, bmp).Size(30, 30).Radius(15).Fit(ui.Cover).Shrink(0)
		} else {
			ui.Box(c).Size(30, 30).Radius(15).Center().Background(ink.hover).Shrink(0).Children(func() {
				ui.Text(c, supportInitial(s.Name)).FontSize(12).FontWeight(700)
			})
		}
		ui.Text(c, s.Name).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(s.Name)
		supportNum(c, fmt.Sprintf("%03d", s.No), 17).TextColor(ink.muted)
	})
}
