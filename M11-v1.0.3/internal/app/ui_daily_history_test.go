package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// Switching history dates swaps the queue's source and going back returns to today's songs.
func TestDailyHistoryDateNavigation(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.route = route{page: pageDaily}
	a.daily = []music.Track{fixtureTrack(1, music.Track{Name: "Today"})}
	const newest, older = "2026-11-21", "2026-11-20"
	a.dailyHistory = dailyHistoryState{
		loaded:   true,
		days:     music.HistoryDays{Dates: []string{newest, older}},
		selected: newest,
		byDate: map[string]*dailyHistoryDate{
			newest: {songs: []music.Track{fixtureTrack(2, music.Track{Name: "Yesterday"})}},
			older:  {songs: []music.Track{fixtureTrack(3, music.Track{Name: "Two days ago"})}},
		},
	}
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Frame()
	if err := tt.Click("历史日推"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageDailyHistory || len(a.shownTracks) != 1 || a.shownTracks[0].ID != "2" {
		t.Fatal("opening history did not show the newest day")
	}
	if err := tt.Click(older); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.dailyHistory.selected != older || len(a.shownTracks) != 1 || a.shownTracks[0].ID != "3" {
		t.Fatal("switching dates did not load the chosen list")
	}
	a.back()
	tt.Frame()
	if a.route.page != pageDaily || len(a.shownTracks) != 1 || a.shownTracks[0].ID != "1" {
		t.Fatal("going back did not restore today's list")
	}
}
