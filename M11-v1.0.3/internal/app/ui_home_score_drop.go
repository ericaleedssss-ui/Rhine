// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	scoreDropLead    = 300 * time.Millisecond
	scoreDropStagger = 90 * time.Millisecond
	scoreDropLength  = 500 * time.Millisecond
	scoreDropSettled = time.Hour
)

type scoreDrop struct {
	start time.Time
	done  bool
}

// Loading, offscreen layout and empty weeks must not consume the one entrance.
// Its clock continues while away; returning does not restart it.
func (d *scoreDrop) elapsed(now time.Time, visible, ready, animate bool, notes int) time.Duration {
	if d.done || notes == 0 {
		return scoreDropSettled
	}
	if !animate {
		d.done = visible || !d.start.IsZero()
		return scoreDropSettled
	}
	if d.start.IsZero() {
		if !visible || !ready {
			return 0
		}
		d.start = now
	}
	elapsed := now.Sub(d.start)
	if elapsed >= scoreDropLead+time.Duration(notes-1)*scoreDropStagger+scoreDropLength {
		d.done = true
		return scoreDropSettled
	}
	return elapsed
}

func scoreDropEase(p *ui.Painter, elapsed time.Duration, index int, visible bool) float32 {
	offset := elapsed - scoreDropLead - time.Duration(index)*scoreDropStagger
	if visible {
		if offset < 0 {
			p.After(-offset)
		} else if offset < scoreDropLength {
			p.AnimationFrameRate(60)
		}
	}
	return guestScoreEase(min(1, max(0, float32(offset)/float32(scoreDropLength))))
}
