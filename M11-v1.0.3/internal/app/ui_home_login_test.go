package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A guest can refresh expired QR codes and switch methods without keeping a stale login or Cookie.
func TestGuestLoginRefreshAndSwitch(t *testing.T) {
	a := newTestApp()
	a.resetLogin(true)
	a.login.status = netease.QRWaiting
	tt := ui.NewTester(func(c *ui.Context) {
		if a.login.status == netease.QRWaiting && a.login.deadline.IsZero() {
			a.login.deadline = c.Now().Add(2 * time.Second)
		}
		a.rhineGuestLogin(c, 546, 348)
	}, 960, 320)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}

	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.login.status != netease.QRExpired {
		t.Fatal("the countdown did not expire the code")
	}
	gen := a.login.gen
	click("刷新二维码")
	if a.acceptsLogin(gen) || a.login.status != 0 || !a.login.inline || a.login.open {
		t.Fatal("refresh did not start a fresh inline QR request")
	}
	gen = a.login.gen
	click("用 Cookie 登录")
	if a.acceptsLogin(gen) || !a.login.cookie || a.login.open {
		t.Fatal("the Cookie panel did not replace the existing QR request")
	}
	click("Cookie 登录")
	if a.login.err == "" || a.login.busy {
		t.Fatal("an empty Cookie should be rejected before starting a request")
	}
	a.login.draft = "MUSIC_U=offscreen-fixture==; __csrf=test"
	click("Cookie 登录")
	if !a.login.busy || a.login.draft != "" {
		t.Fatal("the submitted Cookie stayed in the input or did not start login")
	}
	gen = a.login.gen
	click("← 扫码")
	if a.acceptsLogin(gen) || a.login.cookie || a.login.draft != "" || a.login.busy || a.login.open {
		t.Fatal("switching back did not discard the pending Cookie login")
	}
}
