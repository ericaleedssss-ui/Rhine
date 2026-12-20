package app

import (
	"testing"

	"netease-music-mygo/internal/player"
)

// The badge uses the decoded resolution without treating lossy audio as Hi-Res.
func TestQualityTier(t *testing.T) {
	for _, tc := range []struct {
		level      string
		rate, bits int
		want       string
	}{
		{"lossless", 0, 0, ""},
		{"lossless", 48000, 16, "无损"},
		{"lossless", 44100, 24, "Hi-Res"},
		{"lossless", 96000, 16, "Hi-Res"},
		{"standard", 96000, 0, ""},
		{"lossless", 2822400, 1, "Hi-Res"},
		{"jymaster", 96000, 24, "超清母带"},
	} {
		if got, _ := qualityTier(&player.Stream{Level: tc.level}, tc.rate, tc.bits); got != tc.want {
			t.Errorf("%s %d Hz %d bits: got %q, want %q", tc.level, tc.rate, tc.bits, got, tc.want)
		}
	}
}
