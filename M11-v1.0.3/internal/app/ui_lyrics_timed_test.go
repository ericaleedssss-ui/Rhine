package app

import "testing"

// Redrawing or reloading a song preserves scrolling, while a different
// song or podcast cannot inherit the old viewport or spring.
func TestTimedLyricsViewportLifetime(t *testing.T) {
	var v timedLyricsState
	v.showTrack(10)
	v.at, v.scroll.Y, v.glide.on = 4, 180, true
	v.showTrack(10)
	if v.at != 4 || v.scroll.Y != 180 || !v.glide.on {
		t.Fatal("another frame of the same track discarded its viewport")
	}
	v.reanchor()
	if v.at >= -1 || v.scroll.Y != 180 || !v.glide.on {
		t.Fatal("reanchoring replaced scrolling rather than invalidating the line")
	}
	v.showTrack(20)
	if v.at >= -1 || v.scroll.Y != 0 || v.glide.on {
		t.Fatal("the new track inherited the previous viewport")
	}
}
