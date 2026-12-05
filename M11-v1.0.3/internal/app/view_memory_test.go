package app

import (
	"testing"
	"time"
)

// A quiet-time check collects only when the estimated savings are big enough,
// after scrolling and transitions have settled, and outside the cooldown.
func TestViewMemoryWaitsForIdleAndSavings(t *testing.T) {
	a := newTestApp()
	a.route.page = pageHome
	now := time.Unix(1000, 0)
	var free uint64
	reclaim, release := reclaimableViewMemory, returnViewMemory
	reclaimableViewMemory = func() uint64 { return free }
	returned := make(chan struct{}, 1)
	returnViewMemory = func() { returned <- struct{}{} }
	t.Cleanup(func() { reclaimableViewMemory, returnViewMemory = reclaim, release })
	check := func(at time.Time, want time.Time, busy bool) {
		t.Helper()
		if got := a.tryReleaseViewMemory(at, memoryQuietGap, memoryQuietWorth); got != busy {
			t.Fatalf("defer for activity = %v, want %v", got, busy)
		}
		if a.viewMemory.last != want {
			t.Fatalf("last release at %v, want %v", a.viewMemory.last, want)
		}
	}

	free = memoryQuietWorth - 1
	check(now, time.Time{}, false)
	free++
	a.homeEdge.quietAt = now.Add(homeScrollSettle)
	check(now, time.Time{}, true)
	a.homeEdge.quietAt = time.Time{}
	a.homeSections.recommendationChanged = now
	check(now, time.Time{}, true)
	now = now.Add(pickCoverZoom)
	check(now, now, false)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("eligible release did not return the memory")
	}
	check(now.Add(memoryQuietGap-time.Millisecond), now, false)
}

// Heavy views drop references already counted as live by the previous GC.
func TestHeavyViewMemoryReclaimsAfterSettling(t *testing.T) {
	a := newTestApp()
	a.route.page = pageHome
	now := time.Now()
	a.viewMemory.last = now.Add(-time.Second)
	reclaim, release := reclaimableViewMemory, returnViewMemory
	reclaimableViewMemory = func() uint64 { return 0 }
	returned := make(chan struct{}, 1)
	returnViewMemory = func() { returned <- struct{}{} }
	t.Cleanup(func() { reclaimableViewMemory, returnViewMemory = reclaim, release })
	a.npK = .5
	if !a.tryReleaseViewMemory(now, 0, 0) {
		t.Fatal("forced release did not defer during transition")
	}
	a.npK = 0
	a.homeEdge.quietAt = time.Time{}
	a.homeSections.recommendationChanged = time.Time{}
	a.viewMemory.due = now.Add(-time.Millisecond)
	a.viewMemory.force = true
	a.releaseViewMemoryDue()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("closed heavy view did not return memory")
	}
	if a.viewMemory.force || !a.viewMemory.due.IsZero() {
		t.Fatal("one-shot release stayed pending")
	}
}
