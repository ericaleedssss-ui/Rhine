// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func TestHomeWheelOneNotch(t *testing.T) {
	for _, size := range []struct {
		width, height int
		step          float32
	}{{960, 640, 64.60}, {1280, 800, 76}, {1600, 900, 82.08}, {1920, 1000, 85.12}, {2560, 1400, 85.12}} {
		t.Run(fmt.Sprint(size.width), func(t *testing.T) {
			a := homeFixture(t)
			tt := ui.NewTester(a.view, size.width, size.height)
			tt.Frame()
			x, y := float32(size.width)/2, float32(size.height)/2
			tt.Wheel(x, y, 0, homeNotchDIPs())
			tt.Advance(250 * time.Millisecond)
			if got := a.pageScroll.Y; math.Abs(float64(got-size.step)) > .15 {
				t.Fatalf("one notch moved %.2f DIP, want %.2f", got, size.step)
			}
			tt.Wheel(x, y, 0, 2*homeNotchDIPs())
			tt.Wheel(x, y, 0, -homeNotchDIPs())
			tt.Advance(250 * time.Millisecond)
			if got := a.pageScroll.Y; math.Abs(float64(got-2*size.step)) > .15 {
				t.Fatalf("combined notches reached %.2f DIP, want %.2f", got, 2*size.step)
			}
			tt.Scroll(x, y, 0, 17)
			if got := a.pageScroll.Y; math.Abs(float64(got-(2*size.step+17))) > .15 {
				t.Fatalf("precise scroll reached %.2f DIP, want %.2f", got, 2*size.step+17)
			}
		})
	}
}

// A stationary pointer must not expand rank rows as the wheel brings them back into view.
func TestHomeScrollSuspendsRankHoverUntilSettled(t *testing.T) {
	a := homeFixture(t)
	a.settings.Motion = "full"
	var scrolling bool
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		scrolling = a.homeScrollActive(c)
	}, 1280, 820)
	tt.Frame()
	row := "播放第 2 名：榜单曲目 2"
	r, ok := tt.Find(row)
	if !ok {
		t.Fatal("rank row missing")
	}
	a.pageScroll.ScrollTo(0, a.pageScroll.MaxY, homeScrollSnap)
	tt.Frame()
	tt.Advance(time.Second)
	if a.pageScroll.Y != a.pageScroll.MaxY || a.pageScroll.Y == 0 {
		t.Fatalf("could not reach the bottom: offset %.2f, maximum %.2f", a.pageScroll.Y, a.pageScroll.MaxY)
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Move(x, y)
	tt.Wheel(x, y, 0, -100*homeNotchDIPs())
	tt.Advance(80 * time.Millisecond)
	if !scrolling || a.pageScroll.Y >= a.pageScroll.MaxY {
		t.Fatalf("wheel glide did not activate scroll rendering: offset %.2f", a.pageScroll.Y)
	}
	for range 12 {
		if a.pageScroll.Y == 0 {
			break
		}
		tt.Advance(16 * time.Millisecond)
	}
	if !scrolling || a.pageScroll.Y != 0 {
		t.Fatalf("scroll rendering did not span the settling interval: offset %.2f", a.pageScroll.Y)
	}
	tt.Advance(250 * time.Millisecond)
	if scrolling || a.homeRank.expanded != 0 {
		t.Fatalf("return to top left scrolling=%v and rank %d expanded", scrolling, a.homeRank.expanded+1)
	}
	tt.Move(x+2, y)
	tt.Frame()
	if a.homeRank.expanded != 1 {
		t.Fatal("rank hover did not resume after scrolling")
	}
}

// Offscreen rotation and a stationary pointer must leave the same ticket in place on return.
func TestHomeScrollKeepsRecommendationStable(t *testing.T) {
	a := homeFixture(t)
	a.settings.Motion = "full"
	s := &a.homeSections
	s.recommendations.items = []netease.HomeRecommendation{
		{ID: 801, Key: "list:801", Title: "唱片一"},
		{ID: 802, Key: "list:802", Title: "唱片二"},
		{ID: 803, Key: "list:803", Title: "唱片三"},
	}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	second, ok := tt.Find("推荐 02 · 唱片二")
	if !ok {
		t.Fatal("second recommendation not found")
	}

	s.recommendationNextAt = tt.Now().Add(140 * time.Millisecond)
	tt.Wheel(560, 640, 0, 100*homeNotchDIPs())
	tt.Advance(2 * pickRotation)
	if a.pageScroll.Y != a.pageScroll.MaxY || s.recommendationPick != 0 {
		t.Fatalf("at bottom got offset %.2f and recommendation %d", a.pageScroll.Y, s.recommendationPick+1)
	}
	x, y := second.X+second.W/2, second.Y+second.H/2
	tt.Move(x, y)
	tt.Wheel(x, y, 0, -100*homeNotchDIPs())
	tt.Advance(time.Second)
	if a.pageScroll.Y != 0 || s.recommendationPick != 0 {
		t.Fatalf("return got offset %.2f and recommendation %d", a.pageScroll.Y, s.recommendationPick+1)
	}
	tt.Move(x+2, y)
	tt.Advance(pickHoverDelay + 35*time.Millisecond)
	if s.recommendationPick != 1 {
		t.Fatal("moving the pointer over the ticket did not resume preview")
	}
}

// The rail uses the theme accent instead of the collection backdrop tint, with fixed orange on Home.
func TestWaveScrollbarAccent(t *testing.T) {
	a := newTestApp()
	a.route.page = pagePlaylist
	a.pal = paletteFor(&ui.Theme{})
	a.pal.accent = ui.RGB(204, 168, 41)
	a.pageWash.shown = &artwork{}
	a.pageWash.tint = ui.RGB(225, 215, 208)
	if got := a.waveScrollColor(); got != a.pal.accent {
		t.Fatalf("playlist rail color is %v, want theme accent %v", got, a.pal.accent)
	}
	a.route.page = pageHome
	if got := a.waveScrollColor(); got != homeOrange {
		t.Fatalf("home rail color is %v, want %v", got, homeOrange)
	}
}

// The home rail keeps the percent beside the selection and captures drags outside its bounds.
func TestHomeWaveScrollbarInput(t *testing.T) {
	a := homeFixture(t)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	bar, ok := tt.Find("页面滚动条")
	if !ok || math.Abs(float64(bar.H-800*.33)) > 1 || math.Abs(float64(bar.Y+bar.H/2-400)) > 1 {
		t.Fatalf("rail is not centered at one third of the page height: %+v", bar)
	}
	if _, ok := tt.Find("0%"); ok {
		t.Fatal("idle rail shows a percent")
	}
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	tt.Move(x, y)
	tt.Advance(350 * time.Millisecond)
	if pct, ok := tt.Find("0%"); !ok || math.Abs(float64(pct.Y+pct.H/2-bar.Y-waveScrollInset)) > 1 {
		t.Fatalf("hover did not place the percent beside the first bar: %+v", pct)
	}
	tt.Wheel(x, y, 0, homeNotchDIPs())
	tt.Advance(250 * time.Millisecond)
	if got := a.pageScroll.Y; math.Abs(float64(got-76)) > .15 {
		t.Fatalf("wheel over the rail moved %.2f DIP, want 76", got)
	}
	tt.Press(x, y)
	tt.Advance(34 * time.Millisecond)
	mid := a.pageScroll.Y
	if math.Abs(float64(mid/a.pageScroll.MaxY-.5)) > .02 {
		t.Fatalf("middle of rail moved to %.2f%%", 100*mid/a.pageScroll.MaxY)
	}
	tt.Move(x-70, bar.Y+bar.H+70)
	tt.Advance(34 * time.Millisecond)
	if a.pageScroll.Y != a.pageScroll.MaxY {
		t.Fatalf("drag outside the rail reached %.2f, want %.2f", a.pageScroll.Y, a.pageScroll.MaxY)
	}
	if pct, ok := tt.Find("100%"); !ok || math.Abs(float64(pct.Y+pct.H/2-(bar.Y+bar.H-waveScrollInset))) > 1 {
		t.Fatalf("the percent did not follow the drag to the end of the rail: %+v", pct)
	}
	tt.Release(x-70, bar.Y+bar.H+70)
	tt.Advance(time.Second)
	if _, ok := tt.Find("100%"); ok {
		t.Fatal("scroll position stayed visible after release")
	}
	tt.Key(0, ui.KeyHome)
	tt.Advance(34 * time.Millisecond)
	if a.pageScroll.Y != 0 {
		t.Fatalf("Home reached %.2f, want 0", a.pageScroll.Y)
	}
}

// The rail can drag a virtual song list to its true end and back to its hero.
func TestPlaylistWaveScrollbarInput(t *testing.T) {
	a := playlistDetailFixture()
	tt := ui.NewTester(a.view, 960, 660)
	tt.Frame()
	bar, ok := tt.Find("页面滚动条")
	if !ok {
		t.Fatal("the scrollable playlist has no wave rail")
	}
	x := bar.X + bar.W/2
	tt.Move(x, bar.Y+bar.H/2)
	tt.Advance(350 * time.Millisecond)
	tt.Press(x, bar.Y+bar.H/2)
	tt.Advance(34 * time.Millisecond)
	first, _ := a.trackList.Visible()
	if first < 25 || first > 45 {
		t.Fatalf("playlist middle shows row %d", first)
	}
	tt.Move(x, bar.Y+bar.H+40)
	tt.Advance(85 * time.Millisecond)
	if !a.trackList.AtEnd() {
		t.Fatal("the drag missed the last rows")
	}
	tt.Release(x, bar.Y+bar.H+40)
	tt.Key(0, ui.KeyHome)
	tt.Advance(85 * time.Millisecond)
	if first, _ := a.trackList.Visible(); first != 0 || a.listScroll.Y != 0 {
		t.Fatalf("Home restored row %d with offset %.2f", first, a.listScroll.Y)
	}
}
