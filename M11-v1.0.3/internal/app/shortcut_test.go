package app

import (
	"time"

	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A recorded key is written the way the system's shortcut registry reads it.
func TestShortcutFromEvent(t *testing.T) {
	cases := []struct {
		ev   ui.InputEvent
		want string
		ok   bool
	}{
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyP, Mods: ui.Ctrl | ui.Alt}, "Ctrl+Alt+P", true},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyF5}, "F5", true},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyRight, Mods: ui.Ctrl | ui.Shift}, "Ctrl+Shift+Right", true},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyP, Mods: ui.Shift}, "", false},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyP}, "", false},
		{ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Mods: ui.Ctrl}, "", false},
	}
	for _, c := range cases {
		got, ok := shortcutFromEvent(c.ev)
		if got != c.want || ok != c.ok {
			t.Errorf("%+v: got %q %v, want %q %v", c.ev, got, ok, c.want, c.ok)
		}
	}
}

// Recording an action saves its key and registers that key at once.
func TestShortcutEditorRecords(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = true
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	var registered []string
	registerShortcut = func(acc string, fn func()) error {
		registered = append(registered, acc)
		return nil
	}
	unregisterShortcut = func(string) {}
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	a.applyGlobalKeys()
	a.shortcutSetup.recording = "play"
	if !a.recordShortcut(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyK, Mods: ui.Ctrl | ui.Alt}) {
		t.Fatal("the key was not taken")
	}
	if got := a.settings.Shortcuts["play"]; got != "Ctrl+Alt+K" {
		t.Fatalf("saved %q", got)
	}
	if got := a.shortcutKeys["play"]; got != "Ctrl+Alt+K" {
		t.Fatalf("registered %q, all %v", got, registered)
	}
	if a.shortcutSetup.recording != "" {
		t.Fatal("still recording")
	}
}

// A letter without a modifier is too easy to trigger by accident.
func TestShortcutRecordingRejectsALetterAlone(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.shortcutSetup.recording = "play"
	a.recordShortcut(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyP})
	if a.settings.Shortcuts["play"] != "" || a.shortcutSetup.err == "" {
		t.Fatalf("saved %q, err %q", a.settings.Shortcuts["play"], a.shortcutSetup.err)
	}
}

// A custom key already used by another action is refused, naming that action.
func TestShortcutRecordingRejectsDuplicate(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Shortcuts = map[string]string{"play": "Ctrl+Alt+K"}
	a.shortcutSetup.recording = "next"
	a.recordShortcut(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyK, Mods: ui.Ctrl | ui.Alt})
	if a.settings.Shortcuts["next"] != "" || !strings.Contains(a.shortcutSetup.err, "播放/暂停") {
		t.Fatalf("saved %q, err %q", a.settings.Shortcuts["next"], a.shortcutSetup.err)
	}
	if a.shortcutSetup.recording != "next" {
		t.Fatal("the action stopped recording")
	}
}

// A key held by another app counts as taken rather than replacing its action.
func TestShortcutRegisterFailure(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = true
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	registerShortcut = func(string, func()) error { return errors.New("taken") }
	unregisterShortcut = func(string) {}
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	a.applyGlobalKeys()
	wantTaken := 0
	for _, k := range shortcutActions {
		if len(k.keys) > 0 {
			wantTaken++
		}
	}
	if len(a.keysTaken) != wantTaken || len(a.shortcutKeys) != 0 {
		t.Fatalf("taken %d (want %d), keys %v", len(a.keysTaken), wantTaken, a.shortcutKeys)
	}
}

// In settings, clicking an action's keycaps records a new key in place.
func TestShortcutEditorFromSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	registerShortcut = func(string, func()) error { return nil }
	unregisterShortcut = func(string) {}
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	a.applyGlobalKeys()
	a.openSettingsAt(settingsSystem)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("播放/暂停的组合键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	tt.Frame()
	if got := a.settings.Shortcuts["play"]; got != "Ctrl+Alt+K" {
		t.Fatalf("saved %q", got)
	}
}

// With NM_FRAMES set, saves the shortcut settings at regular and compact sizes.
func TestShortcutEditorFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, size := range []struct{ w, h int }{{1180, 780}, {880, 580}} {
		for _, dark := range []bool{false, true} {
			for _, off := range []bool{false, true} {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.GlobalKeys = !off
				a.settings.Shortcuts = map[string]string{
					"play": "Ctrl+Alt+K",
					"mute": "Ctrl+Alt+Shift+X",
				}
				a.shortcutKeys = map[string]string{
					"play": "Ctrl+Alt+K", "next": "Ctrl+Alt+Right",
					"prev": "Ctrl+Alt+Left", "volume-up": "Ctrl+Alt+Up",
					"volume-down": "Ctrl+Alt+Down", "like": "Ctrl+Alt+V",
					"show": "Ctrl+Alt+M",
				}
				a.openSettingsAt(settingsSystem)
				tt := ui.NewTester(a.view, size.w, size.h)
				tt.SetDark(dark)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				name := fmt.Sprintf("shortcuts-%d-%t-%t.png", size.w, dark, off)
				f, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, tt.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}

// One shortcut turned off is not registered, preserves any custom key, and
// on again has it back.
func TestShortcutTurnedOff(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = true
	a.settings.Shortcuts = map[string]string{"play": "Ctrl+Alt+K"}
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	registerShortcut = func(string, func()) error { return nil }
	unregisterShortcut = func(string) {}
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	a.applyGlobalKeys()
	var act shortcutAction
	for _, s := range shortcutActions {
		if s.id == "play" {
			act = s
			break
		}
	}
	a.setShortcutOff(act, true)
	if key := a.shortcutKeys[act.id]; key != "" {
		t.Fatalf("turned off, %s still has %s", act.id, key)
	}
	if len(a.keysTaken) != 0 {
		t.Fatalf("a shortcut turned off counts as taken by another app")
	}
	if got, off := a.shortcutSetting(act.id); !off || got != "Ctrl+Alt+K" {
		t.Fatalf("off setting = %q, %v", got, off)
	}
	if len(a.shortcutKeys) == 0 {
		t.Fatal("the other shortcuts went with it")
	}
	a.setShortcutOff(act, false)
	if got := a.shortcutKeys[act.id]; got != "Ctrl+Alt+K" {
		t.Fatalf("restored %q, want Ctrl+Alt+K", got)
	}
}

// holderOf prioritizes another Rhine, then Cloudy, then NetEase.
func TestShortcutHolderDetection(t *testing.T) {
	if got := holderOf([]string{"cloudmusic.exe", "Rhine-M11.exe"}); got != "另一个 Rhine" {
		t.Fatalf("got %q", got)
	}
	if got := holderOf([]string{"cloudmusic.exe", "Cloudy.exe"}); got != "Cloudy" {
		t.Fatalf("got %q", got)
	}
	if got := holderOf([]string{"cloudmusic.exe"}); got != "网易云音乐" {
		t.Fatalf("got %q", got)
	}
	if got := holderOf([]string{"notepad.exe"}); got != "" {
		t.Fatalf("got %q", got)
	}
}
