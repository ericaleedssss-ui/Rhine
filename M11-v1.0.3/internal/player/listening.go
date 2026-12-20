package player

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"netease-music-mygo/internal/music"
)

const listeningInterval = 500 * time.Millisecond

func (p *Player) armListening() {
	if p.ListeningProgress == nil || p.track == nil || p.track.IsEpisode() ||
		p.out == nil || p.info == nil || p.loading || p.seeking || !p.playing {
		return
	}
	if p.listeningAt.IsZero() {
		p.listeningAt, p.listeningPosition = time.Now(), p.Position()
	}
	if p.listeningTimer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(listeningInterval, func() {
		mygo.RunOnMain(func() {
			if p.listeningTimer != timer {
				return
			}
			p.listeningTimer = nil
			p.sampleListening(time.Now())
			p.armListening()
		})
	})
	p.listeningTimer = timer
}

func (p *Player) sampleListening(now time.Time) {
	if p.listeningAt.IsZero() || p.ListeningProgress == nil || p.out == nil || p.track == nil || p.seeking {
		return
	}
	position := p.Position()
	elapsed := confirmedListening(now.Sub(p.listeningAt), position-p.listeningPosition)
	p.listeningAt, p.listeningPosition = now, position
	if elapsed > 0 {
		p.ListeningProgress(*p.track, p.gen, position, elapsed, now)
	}
}

// A stall may advance less than wall time. Reject jumps and long gaps.
func confirmedListening(wall, movement time.Duration) time.Duration {
	if wall <= 0 || wall > 1500*time.Millisecond || movement <= 0 || movement > wall+250*time.Millisecond {
		return 0
	}
	return min(wall, movement)
}

// ResetListeningSample settles the last interval before playback or the account changes.
func (p *Player) ResetListeningSample() {
	p.sampleListening(time.Now())
	p.listeningAt = time.Time{}
	if p.listeningTimer != nil {
		p.listeningTimer.Stop()
		p.listeningTimer = nil
	}
}

// RestartListeningSample closes the previous account's interval.
func (p *Player) RestartListeningSample() {
	p.ResetListeningSample()
	p.armListening()
}

// FinishListening flushes the last listening sample before shutdown.
func (p *Player) FinishListening() {
	p.ResetListeningSample()
}

// PlayQueueFrom starts playback of tracks at start from the given position.
func (p *Player) PlayQueueFrom(tracks []music.Track, start int, from time.Duration) {
	p.PlayQueueAt(tracks, start, from)
}

// RefreshLocalArtwork refreshes now-playing artwork if the active local file matches path.
func (p *Player) RefreshLocalArtwork(path string) {
	if p.track == nil || strings.TrimSpace(path) == "" {
		return
	}
	if strings.EqualFold(filepath.Clean(p.track.LocalPath), filepath.Clean(path)) {
		p.RefreshCover()
	}
}

// InvalidateNextLyrics clears any preloaded next-track lyrics matching match.
func (p *Player) InvalidateNextLyrics(match func(music.Track) bool) {
	if p.pre != nil && match != nil && match(p.pre.track) {
		p.pre.words = p.startLyrics(p.pre.track)
	}
}

// RefreshTransitions re-arms transition watching after crossfade/automix settings change.
func (p *Player) RefreshTransitions() {
	p.cutTail()
	p.disarm()
	p.endFade, p.endWait, p.fadeInNext = 0, 0, 0
	if p.watchDone != nil {
		close(p.watchDone)
		p.watchDone = nil
	}
	if p.pre != nil {
		p.pre.discard()
		p.pre = nil
	}
	if p.ending != nil {
		p.ending.stop()
		p.ending = nil
	}
	if d := p.Duration(); p.playing && !p.loading && p.out != nil && p.info != nil && d > 0 {
		p.watchDone = make(chan struct{})
		go p.watchEnd(p.gen, p.out, d, p.watchDone)
	}
}

// Transitioning reports whether a crossfade or smart transition is currently active.
func (p *Player) Transitioning() bool {
	return p.tail != nil || p.crossing != nil || p.crossNext != nil || p.armed != nil
}
