package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The global keys in the settings (#529): each action in a row of its own
// in the 快捷键 group of 快捷键与窗口, its keys shown as keycaps. A press
// on them records new ones, there in the row; its ⌄ records or puts the
// default back, and its switch turns it off. An action whose keys another
// app holds has a ⊘ beside its name, at the same place in every row.

type shortcutEditor struct {
	recording string
	since     time.Time
	capture   ui.Handle
	focus     bool // the field is to take the keys, on its next build
	err       string
	errFor    string
	chosen    string
	layer     *string
}

const shortcutOff = "off"

const shortcutNameWidth = 140

var iconInUse = strokeIcon(`<circle cx="12" cy="12" r="8.5"/><path d="m6 6 12 12"/>`)

func (a *app) shortcutShown(act shortcutAction) (key string, held bool) {
	custom, _ := a.shortcutSetting(act.id)
	held = a.keysTaken[act.id]
	switch {
	case custom != "":
		return custom, held
	case a.shortcutKeys[act.id] != "":
		return a.shortcutKeys[act.id], false
	case len(act.keys) > 0:
		return act.keys[0], held
	}
	return "", false
}

func (a *app) keysHolderWords() string {
	return holderWords(a.keysHolder)
}

func holderWords(who string) string {
	if who == "" {
		return "其他软件"
	}
	if last := who[len(who)-1]; last < 0x80 {
		return who + " "
	}
	return who
}

func (a *app) holderColor(ink paneInk) ui.Color {
	if a.keysHolder != "" {
		return warnColor
	}
	return ink.muted
}

func (a *app) shortcutsGroup(k *settingsKit) {
	s := &a.settings
	k.group("快捷键", func() {
		k.row("全局快捷键", "在其他软件里也能用", func() {
			if n := len(a.keysTaken); s.GlobalKeys && n > 0 {
				color := a.holderColor(k.ink)
				ui.Row(k.c).Gap(5).AlignItems(ui.Center).Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Children(func() {
					ui.Icon(k.c, iconInUse).Size(15, 15).Shrink(0).TextColor(color)
					ui.Text(k.c, fmt.Sprintf("%s正在用其中 %d 个", a.keysHolderWords(), n)).FontSize(14).TextColor(color).SingleLine().Shrink(1).MinWidth(0)
				})
			}
			k.toggle("global-keys", "全局快捷键", &s.GlobalKeys, false, a.applyGlobalKeys)
		})
		for _, act := range shortcutActions {
			if act.id != "like" || installedSource(accountSource) {
				a.shortcutRow(k, act)
			}
		}
		k.row("恢复默认快捷键", "自己录的组合键和禁用的都会清掉", func() {
			k.confirm("shortcut-reset", "恢复", false, func() {
				a.settings.Shortcuts = nil
				_ = a.settings.save()
				a.applyGlobalKeys()
				a.shortcutSetup.recording, a.shortcutSetup.err = "", ""
				a.toast = "已恢复默认快捷键"
				a.redraw()
			})
		})
		if k.probe {
			return
		}
		st := &a.shortcutSetup
		capture := ui.Box(k.c.Key("shortcut-capture")).Absolute().Size(1, 1).Focusable().Bind(&st.capture)
		capture.HandleInput(func(ev ui.InputEvent) bool { return a.recordShortcut(ev) })
		if st.focus {
			st.focus = false
			st.capture.Focus(k.c)
		}
	})
}

func (a *app) shortcutRow(k *settingsKit, act shortcutAction) {
	if !k.match(act.label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	st := &a.shortcutSetup
	key, held := a.shortcutShown(act)
	_, off := a.shortcutSetting(act.id)
	global := a.settings.GlobalKeys
	held = held && global && !off
	recording := st.recording == act.id
	dim := float32(1)
	if off || !global {
		dim = 0.5
	}
	hoverAnim := ui.Animation{Duration: 120 * time.Millisecond}
	ui.Row(c.Key("shortcut-row-"+act.id)).Padding(4, 12, 4, 16).Gap(10).AlignItems(ui.Center).MinHeight(48).
		Draw(func(p *ui.Painter, b ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Text(c, act.label).FontSize(14).Width(shortcutNameWidth).Shrink(0).SingleLine().Opacity(dim)
			ui.Box(c).Size(28, 20).Shrink(0).AlignItems(ui.Center).Children(func() {
				if held {
					why := a.keysHolderWords() + "正在用这个组合键，点它换一个"
					ui.Box(c.Key("in-use-"+act.id)).Size(20, 20).Center().Tooltip(why).Label(why).Children(func() {
						ui.Icon(c, iconInUse).Size(16, 16).TextColor(a.holderColor(ink))
					})
				}
			})
			ui.Spacer(c)
			if st.errFor == act.id && st.err != "" {
				ui.Text(c, st.err).FontSize(12.5).TextColor(warnColor).SingleLine().Shrink(1).MinWidth(0)
			}
			b := ui.ButtonBase(c.Key("keys-" + act.id)).Height(32).PaddingX(6).Gap(4).Radius(8).AlignItems(ui.Center).Shrink(0).
				FocusRing(false).Label(act.label + "的组合键").Tooltip("点击录制新的组合键")
			bg := ui.Transparent
			if b.Hovered() || recording {
				bg = ink.hover
			}
			b.Background(b.AnimateColor("bg", bg, hoverAnim))
			if recording {
				b.Border(1.5, a.pal.accent)
			}
			b.Children(func() {
				switch {
				case recording:
					ui.Text(c, "按下组合键… Esc 取消").FontSize(12.5).FontWeight(600).TextColor(a.pal.accent).SingleLine().Margin(0, 4, 0, 4)
				case key == "":
					ui.Text(c, "未设置").FontSize(12.5).TextColor(ink.faint).Margin(0, 4, 0, 4)
				default:
					caps := dim
					if held {
						caps = 0.45
					}
					ui.Row(c).Gap(4).AlignItems(ui.Center).Opacity(caps).Children(func() { keycaps(c, keyLabel(key), ink) })
				}
			})
			if b.Clicked() {
				if recording {
					st.recording, st.err = "", ""
				} else {
					a.recordFor(act.id)
				}
				a.redraw()
			}
			more := ui.ButtonBase(c.Key("more-"+act.id)).Size(26, 32).Radius(8).Center().Shrink(0).FocusRing(false).Label(act.label + "的更多选项")
			mbg := ui.Transparent
			if more.Hovered() {
				mbg = ink.hover
			}
			more.Background(more.AnimateColor("bg", mbg, hoverAnim)).Children(func() {
				ui.Icon(c, iconDown).Size(12, 12).TextColor(ink.faint)
			})
			if more.Clicked() {
				a.menuBelow(more, false, a.shortcutMenu(act, held), nil)
			}
			on := !off
			sw := settingSwitch(c.Key("on-"+act.id), &on).Label("启用" + act.label + "的快捷键")
			if !global {
				sw.Opacity(0.5)
			}
			if sw.Changed() {
				a.setShortcutOff(act, !on)
			}
		})
}

func (a *app) shortcutMenu(act shortcutAction, held bool) [][]menuAction {
	var groups [][]menuAction
	if held {
		who := a.keysHolderWords() + "正在用"
		groups = append(groups, []menuAction{{label: who, icon: iconInUse, locked: who + "这个组合键，录一个别的吧"}})
	}
	acts := []menuAction{{label: "录制新组合键", icon: iconKeyboard, do: func() { a.recordFor(act.id) }}}
	if len(act.keys) > 0 {
		acts = append(acts, menuAction{label: "恢复默认", note: keyLabel(act.keys[0]), icon: iconReload, do: func() { a.resetShortcut(act) }})
	}
	return append(groups, acts)
}

func (a *app) recordFor(id string) {
	st := &a.shortcutSetup
	st.recording, st.since, st.focus = id, time.Now(), true
	st.err, st.errFor = "", ""
	a.redraw()
}

func (a *app) shortcutRecording(c *ui.Context) {
	st := &a.shortcutSetup
	if st.recording != "" {
		away := !st.focus && !st.capture.Focused(c) && time.Since(st.since) > 300*time.Millisecond
		if !a.settingsOpen || away {
			st.recording = ""
		}
	}
	a.pauseKeys(st.recording != "")
}

func keycaps(c *ui.Context, keys string, ink paneInk) {
	for i, key := range strings.Split(keys, "+") {
		ui.Box(c.Key(i)).Height(24).MinWidth(24).PaddingX(7).Radius(8).Center().
			Background(ink.hover).Border(0.5, ink.line).Shadow(0, 1, 0, 0, ink.line).Children(func() {
			ui.Text(c, strings.TrimSpace(key)).FontSize(11.5).FontWeight(600).FontFeatures("tnum").SingleLine()
		})
	}
}

func (a *app) recordShortcut(ev ui.InputEvent) bool {
	st := &a.shortcutSetup
	if st.recording == "" || ev.Kind != ui.InputKeyDown {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape {
		st.recording, st.err = "", ""
		a.redraw()
		return true
	}
	var act shortcutAction
	for _, candidate := range shortcutActions {
		if candidate.id == st.recording {
			act = candidate
			break
		}
	}
	wrong := func(why string) bool {
		st.err, st.errFor = why, act.id
		a.redraw()
		return true
	}
	keys, ok := shortcutFromEvent(ev)
	if !ok {
		return wrong("要按 Ctrl/Alt 加一个键，或 F1–F12")
	}
	for _, other := range shortcutActions {
		if other.id == act.id {
			continue
		}
		if _, off := a.shortcutSetting(other.id); off {
			continue
		}
		if used, _ := a.shortcutShown(other); used != "" && strings.EqualFold(used, keys) {
			return wrong("已用于「" + other.label + "」")
		}
	}
	if a.settings.GlobalKeys && !strings.EqualFold(a.shortcutKeys[act.id], keys) {
		if err := registerShortcut(keys, func() {}); err != nil {
			return wrong(holderWords(keyHolder()) + "正在用，换一个")
		}
		unregisterShortcut(keys)
	}
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]string{}
	}
	a.settings.Shortcuts[act.id] = keys
	_ = a.settings.save()
	a.applyGlobalKeys()
	st.recording, st.err = "", ""
	if !a.settings.GlobalKeys {
		a.toast = "已保存；打开全局快捷键后生效"
	}
	a.redraw()
	return true
}

var shortcutKeyNames = map[ui.Key]string{
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace",
	ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End",
	ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyUp: "Up", ui.KeyDown: "Down",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".",
	ui.KeySlash: "/", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[",
	ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E",
	ui.KeyF: "F", ui.KeyG: "G", ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J",
	ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N", ui.KeyO: "O",
	ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T",
	ui.KeyU: "U", ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y", ui.KeyZ: "Z",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4",
	ui.KeyF5: "F5", ui.KeyF6: "F6", ui.KeyF7: "F7", ui.KeyF8: "F8",
	ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
}

var keypadKeyNames = map[ui.Key]string{
	ui.Key0: "Num0", ui.Key1: "Num1", ui.Key2: "Num2", ui.Key3: "Num3", ui.Key4: "Num4",
	ui.Key5: "Num5", ui.Key6: "Num6", ui.Key7: "Num7", ui.Key8: "Num8", ui.Key9: "Num9",
	ui.KeyEqual: "NumAdd", ui.KeyMinus: "NumSub", ui.KeyMultiply: "NumMult", ui.KeyPeriod: "NumDec", ui.KeySlash: "NumDiv",
}

func shortcutFromEvent(ev ui.InputEvent) (string, bool) {
	name := shortcutKeyNames[ev.Key]
	if n := keypadKeyNames[ev.Key]; ev.Keypad && n != "" {
		name = n
	}
	if name == "" {
		return "", false
	}
	var mods []string
	if ev.Mods&ui.Ctrl != 0 {
		mods = append(mods, "Ctrl")
	}
	if ev.Mods&ui.Alt != 0 {
		mods = append(mods, "Alt")
	}
	if ev.Mods&ui.Shift != 0 {
		mods = append(mods, "Shift")
	}
	if ev.Mods&ui.Super != 0 {
		mods = append(mods, "Super")
	}
	strong := ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	function := ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12
	if !strong && !function {
		return "", false
	}
	if len(mods) == 0 {
		return name, true
	}
	return strings.Join(mods, "+") + "+" + name, true
}

var keypadLabels = map[string]string{"NumAdd": "＋", "NumSub": "-", "NumMult": "*", "NumDiv": "/", "NumDec": "."}

func keyLabel(acc string) string {
	parts := strings.Split(acc, "+")
	for i, p := range parts {
		if l := keypadLabels[p]; l != "" {
			parts[i] = "小键盘" + l
			continue
		}
		if len(p) == 4 && strings.HasPrefix(p, "Num") && p[3] >= '0' && p[3] <= '9' {
			parts[i] = "小键盘" + p[3:]
			continue
		}
		switch p {
		case "Left":
			parts[i] = "←"
		case "Right":
			parts[i] = "→"
		case "Up":
			parts[i] = "↑"
		case "Down":
			parts[i] = "↓"
		}
	}
	return strings.Join(parts, "+")
}

func (a *app) setShortcutOff(act shortcutAction, off bool) {
	custom, _ := a.shortcutSetting(act.id)
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]string{}
	}
	switch {
	case off && custom != "":
		a.settings.Shortcuts[act.id] = shortcutOff + ":" + custom
	case off:
		a.settings.Shortcuts[act.id] = shortcutOff
	case custom != "":
		a.settings.Shortcuts[act.id] = custom
	default:
		delete(a.settings.Shortcuts, act.id)
	}
	_ = a.settings.save()
	a.applyGlobalKeys()
	if a.shortcutSetup.errFor == act.id {
		a.shortcutSetup.err = ""
	}
	a.redraw()
}

func (a *app) resetShortcut(act shortcutAction) {
	delete(a.settings.Shortcuts, act.id)
	_ = a.settings.save()
	a.applyGlobalKeys()
	if a.shortcutSetup.errFor == act.id {
		a.shortcutSetup.err = ""
	}
	a.redraw()
}
