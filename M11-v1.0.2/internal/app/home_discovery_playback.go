// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// Discovery controls own only the queue they started, never a matching song
// that happens to be playing from another part of the app.
type discoveryPlaybackState struct {
	key, pending       string
	generation, intent int
	started            time.Time
}

func (a *app) discoveryOwns(item netease.HomeRecommendation) bool {
	s := &a.homeSections.discoveryPlayback
	return s.key != "" && s.key == item.Key &&
		s.generation == a.pl.RadioGeneration() && a.pl.Current() != nil
}

func (a *app) toggleDiscoveryPlayback(item netease.HomeRecommendation, now time.Time) {
	s := &a.homeSections.discoveryPlayback
	if s.pending == item.Key {
		return
	}
	s.intent++
	s.pending = ""
	if a.discoveryOwns(item) {
		if !a.pl.Playing() {
			s.started = now
		}
		a.pl.TogglePlay()
		return
	}
	request, account, queue := s.intent, a.accountGen, a.pl.RadioGeneration()
	start := func(tracks []netease.Track, pl *netease.Playlist) {
		if !slices.ContainsFunc(tracks, func(t netease.Track) bool { return t.Playable() }) {
			a.toast = "这组推荐暂无可播放歌曲"
			return
		}
		a.playPlaylistQueue(pl, tracks, firstPlayable(tracks))
		s.key, s.generation, s.started = item.Key, a.pl.RadioGeneration(), now
	}
	if len(item.Tracks) > 0 {
		var pl *netease.Playlist
		if item.ID > 0 && !item.Album {
			pl = &netease.Playlist{ID: item.ID, Name: item.Title, CoverURL: item.Cover}
		}
		start(item.Tracks, pl)
		return
	}
	post := func(fn func()) {
		a.post(func() {
			if account != a.accountGen || request != s.intent {
				return
			}
			s.pending = ""
			if queue != a.pl.RadioGeneration() {
				return
			}
			fn()
		})
	}
	if item.Album {
		if data := a.albums[item.ID]; data != nil && data.album != nil {
			start(data.album.Songs, nil)
			return
		}
		s.pending = item.Key
		go func() {
			album, err := albumDetail(item.ID)
			post(func() {
				if err != nil || album == nil {
					a.toast = "专辑暂时无法播放"
					return
				}
				a.albums[item.ID] = &albumData{album: album}
				start(album.Songs, nil)
			})
		}()
		return
	}
	if pl := a.playlists[item.ID]; pl != nil {
		start(pl.Tracks, pl)
		return
	}
	s.pending = item.Key
	go func() {
		pl, err := fetchPlaylist(item.ID)
		post(func() {
			if err != nil || pl == nil {
				a.toast = "歌单暂时无法播放"
				return
			}
			a.playlists[item.ID] = pl
			start(pl.Tracks, pl)
		})
	}()
}

const (
	discoveryPlayHoverDelay = 160 * time.Millisecond
	discoveryPlayEnter      = 210 * time.Millisecond
	discoveryPlayExit       = 145 * time.Millisecond
)

type discoveryPlayInteraction struct {
	hovered, keyboard, animate bool
}

type discoveryPlayHover struct {
	readyAt, hideAt time.Time
	shown           bool
}

func (a *app) discoveryPlayButton(c *ui.Context, item netease.HomeRecommendation, size float32, fg, bg ui.Color, disabled, radar bool, interaction discoveryPlayInteraction) ui.Element {
	playing := a.discoveryOwns(item) && a.pl.Playing()
	label := "播放" + item.Title
	if !radar {
		label = "播放 " + item.Title
	}
	if playing {
		label = "暂停" + item.Title
	}
	pending := a.homeSections.discoveryPlayback.pending == item.Key
	b := ui.ButtonBase(c).Size(size, size).Shrink(0).Center().Radius(size / 2).
		Background(bg).Label(label).Cursor(ui.CursorPointer)
	hover := ui.Local(b, "hover", func() discoveryPlayHover { return discoveryPlayHover{} })
	now := c.Now()
	if !interaction.hovered {
		hover.readyAt = time.Time{}
	} else if hover.readyAt.IsZero() {
		hover.readyAt = now.Add(discoveryPlayHoverDelay)
	}
	show := interaction.keyboard || b.FocusVisible()
	if !show && interaction.hovered {
		if wait := hover.readyAt.Sub(now); wait > 0 {
			c.After(wait)
		} else {
			show = true
		}
	}
	if show {
		hover.hideAt = time.Time{}
	} else if hover.shown && interaction.animate {
		hover.hideAt = now.Add(discoveryPlayExit)
	}
	hover.shown = show
	fadingOut := !show && interaction.animate && now.Before(hover.hideAt)
	if fadingOut {
		c.After(hover.hideAt.Sub(now))
	}
	b.Disabled(disabled || pending || !show).Hidden(!show && !fadingOut)
	if !show {
		b.PassThrough()
	}
	if interaction.animate {
		duration := discoveryPlayEnter
		if !show {
			duration = discoveryPlayExit
		}
		scale := 1 + .06*b2f(b.Hovered() || b.FocusVisible())
		if b.Pressed() {
			scale = .94
		}
		// AnimatePose only repaints during the transition, without rebuilding Home.
		b.AnimatePose(ui.Pose{Y: .18 * size * b2f(!show), Fade: b2f(!show), Scale: scale},
			ui.Animation{Duration: duration, Ease: ui.EaseInOut})
	}
	if !show && !fadingOut {
		return b
	}
	if b.Hovered() {
		b.Background(bg.Mix(white, .12))
	}
	if radar {
		reduced := a.motion == motionOff || c.Preferences().ReduceMotion
		bars := &a.homeSections.radarBars
		if !playing || reduced {
			*bars = barState{}
		}
		if playing {
			b.Draw(func(p *ui.Painter, r ui.Rect) {
				if show && !reduced {
					levels, live := a.pl.Levels()
					bars.step(p.Now(), levels, live)
					if live || bars.group(0, player.Bands) > .01 {
						p.AnimationFrameRate(30)
					} else {
						p.After(100 * time.Millisecond)
					}
				}
				w, h := r.W*.38, r.H*.44
				wave := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
				drawBars(p, wave, bars, 3, fg, size*.07)
			})
			return b
		}
	}
	glyph := iconPlay
	if playing {
		glyph = iconPause
	}
	b.Children(func() {
		ui.Icon(c, glyph).Size(size*.36, size*.36).TextColor(fg).PassThrough()
	})
	return b
}
