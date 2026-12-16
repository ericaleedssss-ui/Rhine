package app

import (
	"runtime/debug"
	"runtime/metrics"
	"time"

	"github.com/egoist/mygo"
)

const (
	memoryViewDelay   = 1500 * time.Millisecond
	memoryWindowDelay = 2500 * time.Millisecond // after MyGo's two-second renderer idle
	memoryInputQuiet  = 3 * time.Second
	memoryPageDelay   = 5 * time.Second
	memoryCheckEvery  = 30 * time.Second
	memoryEventGap    = 15 * time.Second
	memoryQuietGap    = time.Minute
	memoryEventWorth  = 16 << 20
	memoryQuietWorth  = 16 << 20 // a quiet home can keep this much between periodic collections
	memoryMiniGap     = 4 * time.Second
	memoryMiniWorth   = 8 << 20
)

// The timers and deadlines are owned by the main thread.
type viewMemoryState struct {
	check, event *time.Timer
	due, last    time.Time
	force        bool
}

func (m *viewMemoryState) stop() {
	if m.check != nil {
		m.check.Stop()
		m.check = nil
	}
	if m.event != nil {
		m.event.Stop()
		m.event = nil
	}
	m.due = time.Time{}
	m.force = false
}

func (a *app) releaseViewMemory() {
	a.scheduleHeavyViewMemory(memoryViewDelay)
}

// Heavy views may have dropped references that the last GC still counts as live.
func (a *app) scheduleHeavyViewMemory(delay time.Duration) {
	if a.win == nil || !mygo.App.IsReady() || a.quitting {
		return
	}
	a.viewMemory.force = true
	a.scheduleViewMemory(delay)
}

// Coalesce view exits, route changes, and window events until rendering settles.
func (a *app) scheduleViewMemory(delay time.Duration) {
	if a.win == nil || !mygo.App.IsReady() || a.quitting {
		return
	}
	m := &a.viewMemory
	m.due = time.Now().Add(delay)
	if m.event == nil {
		m.event = time.AfterFunc(delay, func() { mygo.RunOnMain(a.releaseViewMemoryDue) })
		return
	}
	m.event.Reset(delay)
}

func (a *app) scheduleMiniMemory() {
	if a.mini.present() {
		a.scheduleViewMemory(max(memoryViewDelay, time.Until(a.viewMemory.last.Add(memoryMiniGap))))
	}
}

func (a *app) releaseViewMemoryDue() {
	now, m := time.Now(), &a.viewMemory
	if m.due.IsZero() || now.Before(m.due) {
		return
	}
	m.due = time.Time{}
	gap, worth := memoryEventGap, uint64(memoryEventWorth)
	if a.mini.present() {
		gap, worth = memoryMiniGap, memoryMiniWorth
	}
	if m.force {
		gap, worth = 0, 0
	}
	if a.tryReleaseViewMemory(now, gap, worth) {
		a.scheduleViewMemory(memoryInputQuiet)
	} else {
		m.force = false
	}
}

func (a *app) watchViewMemory() {
	a.viewMemory.check = time.AfterFunc(memoryCheckEvery, func() { mygo.RunOnMain(a.checkViewMemory) })
}

func (a *app) checkViewMemory() {
	m := &a.viewMemory
	if m.check == nil || a.quitting {
		return
	}
	m.check.Reset(memoryCheckEvery)
	if m.due.IsZero() {
		a.tryReleaseViewMemory(time.Now(), memoryQuietGap, memoryQuietWorth)
	}
}

var returnViewMemory = debug.FreeOSMemory

// Return true if input or motion is the only reason to defer the release.
func (a *app) tryReleaseViewMemory(now time.Time, gap time.Duration, worth uint64) (busy bool) {
	m := &a.viewMemory
	if a.quitting || now.Sub(m.last) < gap {
		return false
	}
	if a.viewMemoryBusy(now) {
		return reclaimableViewMemory() >= worth
	}
	if a.mini.present() && a.notch != nil && a.notch.edge && a.win != nil {
		a.win.ReleaseHiddenGraphics()
	}
	a.trimPageCaches()
	a.trimAutoCache()
	var droppedArt uint64
	if a.art != nil && a.win != nil && !a.win.IsVisible() {
		a.releaseViews()
		before := a.art.size
		a.art.trim(artHiddenLimit)
		// Old bitmaps can still be counted as live by the last GC.
		droppedArt = uint64(before - a.art.size)
	}
	if max(reclaimableViewMemory(), droppedArt) >= worth {
		m.last = now
		go returnViewMemory()
	}
	return false
}

// releaseHidden lets go of what a hidden window has no use for when tucked
// away to the tray; minimized windows keep view caches since they often return soon.
func (a *app) releaseHidden(tray bool) {
	if tray {
		if a.art != nil {
			a.art.setHidden(true)
		}
		a.releaseViews()
	}
	a.trimPageCaches()
	a.trimAutoCache()
}

// releaseViews lets go of what the window drew, each of it drawn again for
// what it shows when it is back: the backdrop Now Playing paints, the
// record's label and spectrogram, the window a theme change keeps for its
// reveal, and the gallery's previews, a megabyte each.
func (a *app) releaseViews() {
	a.backdropCache = backdropCache{}
	a.an.drop()
	if r := a.reveal; r != nil && !r.applied.IsZero() {
		// The theme changed already: the reveal of a window out of sight
		// is over. One not yet applied stays, to apply it.
		a.reveal, r.old = nil, nil
	}
	clear(a.pageGallery.thumbs)
	clear(a.pageGallery.thumbSeen)
}

func (a *app) viewMemoryBusy(now time.Time) bool {
	if a.mini.active && a.notch != nil && (a.mini.flight != nil || a.mini.fold != nil ||
		a.notch.dragStart != nil || a.notch.returnMove != nil || a.notch.dock.move != nil || a.notch.scrub.held) {
		return true
	}
	if a.win != nil {
		if !a.win.IsVisible() || a.win.IsMinimized() {
			return false
		}
		if a.win.IsFocused() {
			if idle := desktopInputIdle(); idle >= 0 && idle < memoryInputQuiet {
				return true
			}
		}
	}
	if a.npK > .001 && a.npK < .999 || a.windowMotion.kind != 0 {
		return true
	}
	if a.npK >= .999 {
		return false
	}
	if a.pageScroll.Scrolling() || a.listScroll.Scrolling() {
		return true
	}
	return a.route.page == pageHome && (now.Before(a.homeEdge.quietAt) ||
		now.Sub(a.homeSections.recommendationChanged) < pickCoverZoom)
}

// Estimate garbage since the last GC, plus free heap spans still held by Go.
var reclaimableViewMemory = func() uint64 {
	samples := [...]metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(samples[:])
	objects, live, free := samples[0].Value.Uint64(), samples[1].Value.Uint64(), samples[2].Value.Uint64()
	return max(objects, live) - live + free
}
