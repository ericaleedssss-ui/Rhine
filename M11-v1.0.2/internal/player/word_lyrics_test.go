package player

import (
	"context"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/wordlyrics"
)

// The fallback upgrades the current song while keeping its translation;
// turning it off restores the native lyrics and rejects late results.
func TestMoreWordsReplacesAndRestoresCurrentLyrics(t *testing.T) {
	previous := findWordLyrics
	t.Cleanup(func() { findWordLyrics = previous })
	type request struct {
		ctx  context.Context
		song wordlyrics.Song
		out  chan []lyrics.Line
	}
	requests := make(chan request, 2)
	findWordLyrics = func(ctx context.Context, song wordlyrics.Song) ([]lyrics.Line, string) {
		out := make(chan []lyrics.Line, 1)
		requests <- request{ctx: ctx, song: song, out: out}
		select {
		case lines := <-out:
			return lines, "AMLL"
		case <-ctx.Done():
			return nil, ""
		}
	}
	posted := make(chan func(), 2)
	apply := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("lookup did not post its result")
		}
	}
	p := &Player{post: func(fn func()) { posted <- fn }}
	t.Cleanup(p.wordLyrics.cancelLookup)
	p.Cue([]netease.Track{{ID: 11, Duration: 10000, Name: "Song A"}})
	base := lyrics.Build("[00:01]original", "[00:01]translation", "")
	p.SetLyrics(base)
	p.SetMoreWords(true)
	var first request
	select {
	case first = <-requests:
	case <-time.After(2 * time.Second):
		t.Fatal("enabling word lyrics did not start a lookup for the current song")
	}
	if first.song.ID != 11 {
		t.Fatalf("lookup used song %d", first.song.ID)
	}
	first.out <- []lyrics.Line{{At: time.Second, Text: "timed", Timed: true}}
	apply()
	if lines, _ := p.Lyrics(); !lines[0].Timed || lines[0].Translation != "translation" {
		t.Fatalf("unexpected upgraded lyrics: %+v", lines)
	}
	p.SetMoreWords(false)
	if lines, _ := p.Lyrics(); &lines[0] != &base[0] {
		t.Fatal("disabling the fallback did not restore the original lyrics")
	}
	p.SetMoreWords(true)
	var late request
	select {
	case late = <-requests:
	case <-time.After(2 * time.Second):
		t.Fatal("re-enabling the fallback did not start a lookup")
	}
	late.out <- []lyrics.Line{{At: time.Second, Text: "late", Timed: true}}
	p.SetMoreWords(false)
	if late.ctx.Err() != context.Canceled {
		t.Fatal("turning the option off did not cancel the lookup")
	}
	apply()
	if lines, _ := p.Lyrics(); &lines[0] != &base[0] {
		t.Fatal("a late result replaced the original lyrics after disabling the option")
	}
}
