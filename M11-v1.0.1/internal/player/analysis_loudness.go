package player

import (
	"math"
	"netease-music-mygo/internal/netease"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func loudKey(t netease.Track, path string) string {
	if path != "" {
		info, err := os.Stat(path)
		if err != nil {
			return ""
		}
		return "f" + strings.ToLower(filepath.Clean(path)) + "|" + strconv.FormatInt(info.Size(), 10) + "|" + strconv.FormatInt(info.ModTime().Unix(), 10)
	}
	if t.ProgramID != 0 {
		return "p" + strconv.FormatInt(t.ProgramID, 10)
	}
	if t.ID > 0 {
		return "n" + strconv.FormatInt(t.ID, 10)
	}
	return ""
}

func loudCoefficients(rate int) (pre, rlb [5]float64) {
	fs := float64(rate)
	// The high shelf that models the head, and the high pass of the RLB
	// curve, at any rate, as libebur128 works them out.
	f0, gain, q := 1681.974450955533, 3.999843853973347, 0.7071752369554196
	k := math.Tan(math.Pi * f0 / fs)
	vh := math.Pow(10, gain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	pre = [5]float64{(vh + vb*k/q + k*k) / a0, 2 * (k*k - vh) / a0, (vh - vb*k/q + k*k) / a0, 2 * (k*k - 1) / a0, (1 - k/q + k*k) / a0}
	f0, q = 38.13547087602444, 0.5003270373238773
	k = math.Tan(math.Pi * f0 / fs)
	a0 = 1 + k/q + k*k
	rlb = [5]float64{1, -2, 1, 2 * (k*k - 1) / a0, (1 - k/q + k*k) / a0}
	return pre, rlb
}

func kStage(c *[5]float64, s *[4]float64, x float64) float64 {
	y := c[0]*x + c[1]*s[0] + c[2]*s[1] - c[3]*s[2] - c[4]*s[3]
	s[1], s[0] = s[0], x
	s[3], s[2] = s[2], y
	return y
}

func lufsOf(power float64) float64 { return -0.691 + 10*math.Log10(power) }
