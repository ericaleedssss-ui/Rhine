package player

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"netease-music-mygo/internal/netease"
)

// A resolved file plays under its online track ID, and a stale file falls back to the stream.
func TestOnlineTrackUsesResolvedLocalFile(t *testing.T) {
	fallback := errors.New("network fallback")
	old := songURL
	t.Cleanup(func() { songURL = old })
	requested := int64(0)
	songURL = func(_ context.Context, id int64, _ string) (*netease.Stream, error) {
		requested = id
		return nil, fallback
	}
	song := netease.Track{ID: 42, Duration: 1000}
	p := &Player{LocalFile: func(track netease.Track) string {
		if track.ID != song.ID {
			t.Fatalf("resolved track %d, want %d", track.ID, song.ID)
		}
		return filepath.Join("testdata", "seek.flac")
	}}
	info, decoded, err := p.openContext(context.Background(), song, "exhigh")
	if err != nil || info.Type != "flac" || requested != 0 {
		t.Fatalf("local stream %+v, error %v, network request %d", info, err, requested)
	}
	decoded.Close()
	missing := filepath.Join(t.TempDir(), "missing.flac")
	p.LocalFile = func(netease.Track) string { return missing }
	if _, _, err := p.openContext(context.Background(), song, "exhigh"); !errors.Is(err, fallback) || requested != song.ID {
		t.Fatalf("stale local path did not return to the stream: %v, request %d", err, requested)
	}
}
