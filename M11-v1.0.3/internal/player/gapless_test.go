package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func gaplessPlayer(t *testing.T) (*Player, chan func()) {
	t.Helper()
	quietNavigation(t)
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		return nil, errors.New("songs come from the cache")
	}
	p, ch := navigationPlayer(t, []netease.Track{{ID: 1, Duration: 60000}, {ID: 2, Duration: 60000}})
	cacheNavigationTrack(t, p, 1)
	cacheNavigationTrack(t, p, 2)
	// What closes later — a preload, a tail — closes before the cache goes.
	t.Cleanup(func() {
		if n := p.pre; n != nil {
			p.pre = nil
			n.discard()
		}
		p.cutTail()
		for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); {
			select {
			case fn := <-ch:
				fn()
			case <-time.After(20 * time.Millisecond):
			}
		}
	})
	p.load(0)
	finishNavigation(t, p, ch)
	if p.out == nil {
		t.Fatalf("first track did not load: %s", p.err)
	}
	return p, ch
}

// waitPreload runs what the player posts until the next track's audio is in.
func waitPreload(t *testing.T, p *Player, _ chan func()) {
	t.Helper()
	if p.pre == nil {
		t.Fatal("nothing preloads")
	}
	select {
	case <-p.pre.audio:
	case <-time.After(3 * time.Second):
		t.Fatal("preload did not finish")
	}
	if p.pre.err != nil {
		t.Fatal(p.pre.err)
	}
}
