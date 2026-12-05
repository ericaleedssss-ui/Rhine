package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

// The session is kept a while after playback changes and every while as
// it plays, and paused nothing more is due. It was kept by a ticker that
// woke the app, and redrew its window, every half minute even at rest.
func TestSessionRestsWhilePaused(t *testing.T) {
	var due []func()
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }

	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.pl.TogglePlay()
	a.pl.TogglePlay()
	if len(due) != 1 {
		t.Fatalf("%d saves due after pausing and playing", len(due))
	}
	due[0]()
	if len(due) != 2 {
		t.Fatalf("playing, %d saves due after one, want another", len(due)-1)
	}

	a.pl.TogglePlay()
	due[1]()
	if len(due) != 2 {
		t.Errorf("paused, %d more saves due", len(due)-2)
	}
}

// The saved queue carries its original playlist even if the separate resume write never finished.
func TestSessionPlaylistSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	previous, previousResume := sessionPath, resumePath
	t.Cleanup(func() { sessionPath, resumePath = previous, previousResume })
	sessionPath = func() (string, error) { return path, nil }
	resumePath = func() (string, error) { return filepath.Join(filepath.Dir(path), "resume.json"), nil }
	// Restore a local track fixture without contacting a service.
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: -7, Name: "test", LocalPath: filepath.Join(filepath.Dir(path), "fixture.mp3"), Duration: 200000}})
	a.resume.from, a.resume.songs, a.resume.gen = 55, map[int64]bool{-7: true}, a.pl.RadioGeneration()
	a.saveSession()
	b := newTestApp()
	b.restoreSession()
	if b.resume.from != 55 || !b.resume.songs[-7] {
		t.Fatalf("restored source: %d (%v)", b.resume.from, b.resume.songs)
	}
}
