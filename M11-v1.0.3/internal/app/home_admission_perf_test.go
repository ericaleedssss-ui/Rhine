// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"rsc.io/qr"
)

// BenchmarkHomeAdmissionSwap measures a one-second, 60-refresh swap in the software renderer.
func BenchmarkHomeAdmissionSwap(b *testing.B) {
	a := newTestApp()
	accentHome(a)
	a.motion = motionFull
	a.profile = &netease.Profile{UserID: 42}
	code, err := qr.Encode("https://music.163.com/login?code=rhine-benchmark-not-a-session", qr.M)
	if err != nil {
		b.Fatal(err)
	}
	front := &loginState{inline: true, finished: true, status: netease.QRConfirmed, code: code}
	a.homeSections.recommendations.items = []netease.HomeRecommendation{{ID: 11, Title: "出走颂", Creator: "普阿山 / MoonJellies", Category: "新歌新碟"}}
	a.homeSections.modes.items = []netease.HomeRecommendation{{ID: 12, Title: netease.RadarNames[0]}}
	var builds int
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		if s := &a.homeSections.admission; s.front == nil || c.Now().Sub(s.at) >= homeMoveEnd*time.Millisecond {
			*s = homeAdmission{front: front, at: c.Now().Add(-homeMoveStart * time.Millisecond)}
		}
		a.pal = paletteFor(c.Theme())
		ui.Column(c).Fill().Background(a.homeSurface()).Padding(24).Children(func() {
			a.rhineHomeLead(c, 1532, 1)
		})
	}, 1580, 850)
	const interval = time.Duration(homeMoveEnd-homeMoveStart) * time.Millisecond
	tt.Advance(interval)
	start := builds
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		tt.Advance(interval)
	}
	b.ReportMetric(float64(builds-start)/float64(b.N), "view-builds/op")
}

// During a swap one drawing changes without rebuilding Home until the real cards land.
func TestHomeAdmissionSwapRepaintsWithoutRebuilding(t *testing.T) {
	a := newTestApp()
	a.motion = motionFull
	a.homeSections.admission.front = &loginState{inline: true, finished: true, status: netease.QRConfirmed}
	var builds int
	var landed bool
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		s := &a.homeSections.admission
		if s.at.IsZero() {
			s.at = c.Now().Add(-homeMoveStart * time.Millisecond)
		}
		pose := a.homeAdmissionPose(c)
		landed = !pose.active || pose.ms >= homeMoveEnd
		ui.Box(c).Fill().Children(func() {
			a.drawHomeAdmission(c, 650, 445, 1, pose)
		})
	}, 800, 570)
	start, covered := builds, tt.Image().RGBAAt(26, 310)
	tt.Advance(440 * time.Millisecond)
	if landed || builds != start || tt.Image().RGBAAt(26, 310) == covered {
		t.Fatalf("the moving paper should uncover its old position without rebuilding: landed=%t builds=%d->%d", landed, start, builds)
	}
	tt.Advance(800 * time.Millisecond)
	if !landed || builds == start {
		t.Fatal("the phase timer did not return to the live cards")
	}
}
