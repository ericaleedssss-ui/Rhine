// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"rsc.io/qr"
)

// A legacy omitted false, and a newly saved explicit false, both survive reload.
func TestHomeDefaultsPreserveSavedChoices(t *testing.T) {
	load := func(b []byte) settings {
		t.Helper()
		s := defaultSettings()
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		s.migrate(b)
		return s
	}
	legacy := load([]byte(`{"sidebarWeatherAutoIP":false,"sidebarWeatherCity":"福州"}`))
	if legacy.Scrobble || legacy.SidebarWeather || legacy.SidebarWeatherAutoIP || legacy.SidebarWeatherCity != "福州" {
		t.Fatal("upgrade changed a saved account or weather choice")
	}
	s := defaultSettings()
	s.Scrobble, s.SidebarWeatherAutoIP = false, false
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if reload := load(b); reload.Scrobble || !reload.SidebarWeather || reload.SidebarWeatherAutoIP {
		t.Fatal("restarting did not keep both enabled and disabled choices")
	}
}

// The entrance waits for a visible, populated real score and does not restart on return, resize, or refresh.
func TestHomeScoreDropOnce(t *testing.T) {
	var d scoreDrop
	now := time.Unix(100, 0)
	d.elapsed(now, true, true, true, 0)
	d.elapsed(now, false, true, true, 2)
	d.elapsed(now, true, false, true, 2)
	if !d.start.IsZero() || d.done {
		t.Fatal("empty, hidden, or incoming score consumed the entrance")
	}
	if elapsed := d.elapsed(now, true, true, true, 2); elapsed != 0 || d.start.IsZero() {
		t.Fatal("first visible populated score did not start the entrance")
	}
	if elapsed := d.elapsed(now.Add(400*time.Millisecond), false, true, true, 2); elapsed != 400*time.Millisecond {
		t.Fatal("leaving paused or reset the score entrance")
	}
	if elapsed := d.elapsed(now.Add(time.Second), true, true, true, 2); elapsed != scoreDropSettled || !d.done {
		t.Fatal("returning after playback did not leave the score settled")
	}
	if elapsed := d.elapsed(now.Add(2*time.Second), true, true, true, 30); elapsed != scoreDropSettled {
		t.Fatal("a subsequent refresh replayed the entrance")
	}
}

// Reduced motion releases the outgoing ticket immediately rather than holding the new home behind it.
func TestHomeAdmissionReducedMotion(t *testing.T) {
	a := newTestApp()
	a.motion = motionFull
	a.homeSections.admission.front = &loginState{finished: true}
	var pose admissionPose
	tt := ui.NewTester(func(c *ui.Context) { pose = a.homeAdmissionPose(c) }, 960, 750)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if pose.active || a.homeSections.admission.front != nil || tt.FramePending() {
		t.Fatal("reduced motion kept a pending ticket transition")
	}
}

// Save the actual native ticket, tear, flip and settled cards at both supported review widths.
func TestHomeAdmissionFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	for _, width := range []int{960, 1580} {
		a := homeFixture(t)
		a.motion = motionFull
		prof := a.profile
		a.homeSections.recommendations.items = []netease.HomeRecommendation{{ID: 11, Title: "出走颂", Creator: "普阿山 / MoonJellies", Category: "新歌新碟"}}
		a.profile = nil
		code, err := qr.Encode("https://music.163.com/login?code=rhine-fixture-not-a-session", qr.M)
		if err != nil {
			t.Fatal(err)
		}
		a.login = loginState{inline: true, finished: true, status: netease.QRConfirmed, code: code}
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			ui.Column(c).Fill().Background(a.homeSurface()).Children(func() { a.homePage(c) })
		}, width, 1000)
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(550 * time.Millisecond)
		saveHomeAcceptance(t, fmt.Sprintf("admission-%d-01-stamped", width), tt.Image())
		a.profile = prof
		week := &a.homeSections.weekly
		week.hasSnapshot, week.cached.online = true, true
		for i := range week.cached.days {
			day := &week.cached.days[i]
			day.date = dayStartOf(time.Now()).AddDate(0, 0, i+1-scoreDays)
			day.known, day.minutes = true, float64(45+17*i)
			day.sessions = []scoreSession{{track: a.daily[i%len(a.daily)], weight: day.minutes}}
			week.cached.minutes += day.minutes
		}
		a.homeSections.admission.front = &a.login
		tt.Frame()
		for i, frame := range []struct {
			ms   time.Duration
			name string
		}{{540, "tear"}, {910, "swap-out"}, {460, "flip-in"}, {650, "score-begins"}, {950, "score-landed"}} {
			tt.Advance(frame.ms * time.Millisecond)
			tt.Frame()
			saveHomeAcceptance(t, fmt.Sprintf("admission-%d-%02d-%s", width, i+2, frame.name), tt.Image())
		}
	}
}
