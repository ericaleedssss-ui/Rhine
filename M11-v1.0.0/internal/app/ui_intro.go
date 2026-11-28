package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type introState struct {
	open   bool
	title  string
	text   string
	scroll ui.ScrollState
}

// introLine previews two lines and opens the original paragraphs in a dialog.
func (a *app) introLine(c *ui.Context, title, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	p := a.pal
	b := ui.ButtonBase(c.Key("intro-line")).Gap(8).AlignItems(ui.End).Justify(ui.Start).FocusRing(false).
		Label(title).Tooltip("查看全部").Cursor(ui.CursorPointer).Margin(2, 0, 0, 0)
	b.Children(func() {
		ui.Text(c, strings.Join(strings.Fields(text), " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).
			Grow(1).Shrink(1).MinWidth(0)
		ink := p.muted
		if b.Hovered() {
			ink = p.text
		}
		ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, "全部").FontSize(12).FontWeight(600).TextColor(ink)
			ui.Icon(c, iconForward).Size(12, 12).TextColor(ink)
		})
	})
	if b.Clicked() {
		a.more.intro = introState{open: true, title: title, text: text}
	}
}

func (a *app) introDialog(c *ui.Context) {
	v := &a.more.intro
	a.dialog(c, "collection-intro", .35, &v.open, func(panel ui.Element) {
		a.pane(panel, 26, false)
		ink := a.inkOn(false)
		_, h := c.Size()
		panel.Width(560).MaxHeight(max(240, h-120)).TextColor(ink.text)
		dialogHeader(c, ink, v.title, "", func() { v.open = false })
		ui.Scroll(c.Key("intro-scroll")).Label(v.title+"全文").TrackScroll(&v.scroll).Shrink(1).MinHeight(0).Padding(0, 28, 26, 28).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				for i, para := range strings.Split(v.text, "\n") {
					if para = strings.TrimSpace(para); para != "" {
						ui.Text(c.Key(i), para).FontSize(14).LineHeight(1.65).TextColor(ink.text.Alpha(.86)).Selectable()
					}
				}
			})
		})
	})
}
