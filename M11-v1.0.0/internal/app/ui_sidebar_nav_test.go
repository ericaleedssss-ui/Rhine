package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sideNavTester(t *testing.T, fullHover bool) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.HomeGlass = false
	a.settings.SidebarHoverMerge = fullHover
	a.settings.HeaderOrder = []headerTab{headerLocal, headerFM, headerHome, headerDownloads, headerPodcasts}
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.view, 1280, 760)
	tt.Frame()
	return a, tt
}

// Pinning hands the configured routes to the sidebar in order, and unpinning gives input back to the capsule.
func TestSidebarNavPinRoundTrip(t *testing.T) {
	a, tt := sideNavTester(t, false)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(130 * time.Millisecond)
	if f := a.collectionSide.nav.frame; !f.flight || f.interactive {
		t.Fatalf("capsule still owns input during pin flight: %+v", f)
	}
	tt.Advance(sideNavEnd)
	entries, tools := a.sideNavRows(a.sideList(760, sideMast+sideListExtraTop, time.Now(), true))
	want := [...]pageKind{pageLocalLibrary, pageFM, pageDownloads, pagePodcasts}
	if len(entries) != len(want) {
		t.Fatalf("pinned navigation has %d routes, want %d", len(entries), len(want))
	}
	for i, entry := range entries {
		if entry.row.route.page != want[i] {
			t.Fatalf("pinned route %d = %v, want %v", i, entry.row.route.page, want[i])
		}
	}
	for _, row := range tools {
		if row.route.page == pageLocalLibrary || row.route.page == pageDownloads {
			t.Fatalf("a moved tool still has a second destination: %+v", row)
		}
	}
	if f := a.collectionSide.nav.frame; f.flight || !f.group || f.interactive {
		t.Fatalf("pin did not finish the handoff: %+v", f)
	}
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageLocalLibrary {
		t.Fatalf("pinned entry opened %v instead of the local library", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	tt.Move(910, 400)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(135 * time.Millisecond)
	if f := a.collectionSide.nav.frame; !f.flight || f.interactive {
		t.Fatalf("capsule took input before the return flight finished: %+v", f)
	}
	tt.Advance(sideNavEnd + time.Second)
	if f := a.collectionSide.nav.frame; f.flight || f.group || !f.interactive {
		t.Fatalf("unpin left a navigation handoff behind: %+v", f)
	}
	if err := tt.Click("下载歌曲"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageDownloads {
		t.Fatalf("restored capsule opened %v instead of downloads", a.route)
	}
}

// A hovered rail temporarily takes ownership according to the setting, never leaving the hidden capsule clickable.
func TestSidebarNavHoverModes(t *testing.T) {
	for _, merge := range []bool{false, true} {
		name := "fade"
		if merge {
			name = "merge"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := sideNavTester(t, merge)
			r, ok := tt.Find("播客")
			if !ok {
				t.Fatal("missing capsule trigger in fixture")
			}
			tt.Move(34, 38)
			tt.Advance(300*time.Millisecond + sideNavEnd + time.Second)
			if f := a.collectionSide.nav.frame; f.interactive || f.group != merge || f.flight || a.settings.SidebarPinned {
				t.Fatalf("wrong input owner at rest on hover: %+v", f)
			}
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			if a.route.page != pageHome {
				t.Fatalf("the hidden capsule handled a click: %v", a.route)
			}
			tt.Move(910, 400)
			tt.Advance(sideLeave + sideNavEnd + time.Second)
			if f := a.collectionSide.nav.frame; !f.interactive || f.group || f.flight {
				t.Fatalf("leaving the rail did not restore normal navigation: %+v", f)
			}
			if tt.FramePending() {
				t.Fatal("the settled navigation handoff keeps requesting frames")
			}
		})
	}
}

// Playlist details use the saved hover rule just like the playlist square.
func TestSidebarNavPlaylistHoverModes(t *testing.T) {
	for _, merge := range []bool{false, true} {
		a, tt := sideNavTester(t, merge)
		detail := playlistDetailFixture()
		a.playlists[detail.route.id] = detail.playlists[detail.route.id]

		a.route = detail.route
		tt.Frame()
		tt.Move(34, 38)
		tt.Advance(450 * time.Millisecond)
		if f := a.collectionSide.nav.frame; f.yielding || f.group != merge || f.flight != merge || f.interactive || f.capsule <= 0 || f.capsule >= 1 {
			t.Fatalf("playlist hover did not follow the selected rule (merge = %v): %+v", merge, f)
		}
		tt.Advance(sideNavEnd)
		if f := a.collectionSide.nav.frame; f.group != merge || f.flight || f.interactive || f.capsule != 0 {
			t.Fatalf("playlist hover settled into the wrong mode (merge = %v): %+v", merge, f)
		}

		tt.Move(920, 450)
		tt.Advance(sideLeave + sideNavEnd + time.Second)
		if f := a.collectionSide.nav.frame; f.group || f.flight || !f.interactive {
			t.Fatalf("leaving the playlist rail did not restore header input: %+v", f)
		}

		a.route = route{page: pagePlaylists}
		tt.Frame()
		tt.Move(34, 38)
		tt.Advance(450 * time.Millisecond)
		if f := a.collectionSide.nav.frame; f.yielding || f.flight != merge || f.interactive {
			t.Fatalf("playlist square did not retain its old hover mode (merge = %v): %+v", merge, f)
		}
	}
}

// A second toggle during flight can reverse it; turning on reduced motion settles directly.
func TestSidebarNavInterruptedFlight(t *testing.T) {
	a, tt := sideNavTester(t, false)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(170 * time.Millisecond)
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Advance(sideNavEnd + time.Second)
	if f := a.collectionSide.nav.frame; !f.interactive || f.group || f.flight {
		t.Fatalf("mid-flight reverse did not restore the capsule: %+v", f)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Key(ui.Ctrl, ui.KeyB)
	if f := a.collectionSide.nav.frame; !f.group || f.flight || f.interactive {
		t.Fatalf("reduced motion animated instead of completing pin: %+v", f)
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	if f := a.collectionSide.nav.frame; !f.interactive || f.group || f.flight {
		t.Fatalf("reduced motion did not restore the capsule immediately: %+v", f)
	}
}

// Choosing the full hover merge in settings stores the preference for the next launch.
func TestSidebarNavHoverSetting(t *testing.T) {
	a, tt := sideNavTester(t, false)
	a.settings.Motion = "off"
	a.openSettingsAt(settingsHome)
	tt.Frame()
	if err := tt.Click("完整合并"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.SidebarHoverMerge {
		t.Fatal("setting did not change the hover mode")
	}
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(data, &restored); err != nil || !restored.SidebarHoverMerge {
		t.Fatalf("hover mode was not saved: %v", err)
	}
}
