package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// playbackSession keeps the queue and its account-scoped playlist source in one write.
type playbackSession struct {
	player.Session
	Source *sessionPlaylist `json:"rhinePlaylist,omitempty"`
}

type sessionPlaylist struct {
	Account int64          `json:"account"`
	ID      int64          `json:"id"`
	Songs   map[int64]bool `json:"songs"`
}

// saveSession keeps where playback is, if it moved on since last kept.
func (a *app) saveSession() {
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.savedSession != "" {
			if path, err := sessionPath(); err == nil {
				if err := os.Remove(path); err == nil || os.IsNotExist(err) {
					a.savedSession = ""
				}
			}
		}
		return
	}
	saved := playbackSession{Session: s}
	r := &a.resume
	saved.Source = &sessionPlaylist{Account: a.listenAccount()}
	if r.from != 0 && r.gen == a.pl.RadioGeneration() && s.Radio == "" {
		saved.Source.ID, saved.Source.Songs = r.from, r.songs
	}
	b, err := json.Marshal(saved)
	if err != nil || string(b) == a.savedSession {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if writeFileAtomic(path, b, 0o600) == nil {
		a.savedSession = string(b)
	}
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = 30 * time.Second

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if len(a.pl.Queue()) == 0 {
		a.saveSession()
		return
	}
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSession()
		a.noteSpot()
		a.saveResume()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() {
	if a.restored {
		return
	}
	a.restored = true
	path, err := sessionPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s playbackSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	a.savedSession = string(b)
	a.pl.Restore(s.Session)
	a.loadResume()
	if s.Source == nil {
		a.restoreResumeList()
	} else if s.Source.Account == a.listenAccount() && s.Source.ID > 0 &&
		s.Radio == "" && a.pl.Current() != nil && s.Source.Songs[a.pl.Current().ID] {
		a.resume.from, a.resume.songs, a.resume.gen = s.Source.ID, s.Source.Songs, a.pl.RadioGeneration()
	}
	if s.Radio != "" && a.pl.Current() != nil {
		a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
	}
}
