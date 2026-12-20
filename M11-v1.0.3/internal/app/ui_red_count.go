package app

import (
	"cmp"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// fetchRedCount asks the song's source how many like it; tests replace it.
var fetchRedCount = func(ref music.Ref) (music.RedCount, error) {
	info := sourceExtensions(ref).SongInfo
	if info == nil {
		return music.RedCount{}, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	n, err := info.RedCount(ctx, ref.ID)
	if err != nil || n == nil {
		return music.RedCount{}, cmp.Or(err, music.ErrUnavailable)
	}
	return *n, nil
}

type redCountState struct {
	value       music.RedCount
	known, busy bool
	failed      bool
	at          time.Time
}

// Refresh a count without removing its last successful value from the UI.
func (a *app) redCountChanged(ref music.Ref) {
	if s := a.redCounts[ref]; s != nil {
		s.at = time.Time{}
	}
}

// askRedCount shares the current song's count between the bar and playback
// page. Ordinary list rows do not fetch counts.
func (a *app) askRedCount(ref music.Ref) *redCountState {
	if a.redCounts == nil {
		a.redCounts = map[music.Ref]*redCountState{}
	}
	s := a.redCounts[ref]
	if s == nil {
		if len(a.redCounts) >= 128 {
			clear(a.redCounts)
		}
		s = &redCountState{}
		a.redCounts[ref] = s
	}
	gap := time.Minute
	if s.known && !s.failed {
		gap = 10 * time.Minute
	}
	if a.win == nil || s.busy || time.Since(s.at) < gap {
		return s
	}
	s.busy, s.at = true, time.Now()
	gen := a.accountScope.Current()
	go func() {
		value, err := fetchRedCount(ref)
		a.post(func() {
			if gen != a.accountScope.Current() || a.redCounts[ref] != s {
				return
			}
			a.redCountAnswered(ref, s, value, err)
		})
	}()
	return s
}

func (a *app) redCountAnswered(ref music.Ref, s *redCountState, value music.RedCount, err error) {
	if a.redCounts[ref] != s {
		return
	}
	s.busy = false
	s.failed = err != nil
	if err == nil {
		s.value, s.known = value, true
	}
}

// Cloudy displays the service's badge text, falling back to the numeric count.
func redCountBadge(value music.RedCount) string {
	if value.Description != "" {
		return value.Description
	}
	return count(value.Count)
}

func (a *app) likeCountButton(c *ui.Context, tr *music.Track, size float32, color ui.Color) ui.Element {
	button := a.countedHeart(c, tr, size, color, true)
	width := size + 16
	if !heartless(tr) && !tr.IsEpisode() {
		if s := a.askRedCount(tr.Ref()); s.known {
			label := redCountBadge(s.value)
			w, _ := c.MeasureText(0, ui.Span{Text: label, Size: max(10, size*0.46), Weight: 700, Features: "tnum"})
			width = max(width, 8+size*0.86+w+2)
		}
	}
	return button.Width(width).Shrink(0)
}

// countedHeart can put the count in its tooltip only, without reserving
// empty space for it in a narrow player bar.
func (a *app) countedHeart(c *ui.Context, tr *music.Track, size float32, color ui.Color, showCount bool, accent ...ui.Color) ui.Element {
	return a.countedHeartStyle(c, tr, size, color, showCount, false, accent...)
}

func (a *app) countedHeartStyle(c *ui.Context, tr *music.Track, size float32, color ui.Color, showCount, notched bool, accent ...ui.Color) ui.Element {
	if heartless(tr) || tr.IsEpisode() {
		return a.likeButton(c, tr, size, color, accent...)
	}
	s := a.askRedCount(tr.Ref())
	red := a.heartRed()
	shade := color
	if a.isLiked(tr) {
		shade = red
	}
	width := size + 16
	if showCount {
		width = size + max(44, size*1.3)
	}
	wrap := ui.Box(c).Width(width).Height(size + 16).AlignItems(ui.Start)
	wrap.Children(func() {
		// The whole heart, round, the count beside its upper right as a
		// superscript, rather than in a corner cut from it.
		outline, fill := npIconHeart, npIconHeartFill
		if notched && showCount && s.known {
			outline, fill = iconHeartNotch, iconHeartNotchFill
		}
		heart := a.heartButton(c.Key("heart"), tr, size, color, red, outline, fill, accent...).Cursor(ui.CursorPointer)
		if s.known {
			heart.Tooltip(fmt.Sprintf("%d 人喜欢", s.value.Count))
		}
		if s.known && showCount {
			if notched {
				notchCount(c.Key("red-count"), redCountBadge(s.value), size, shade).Label(fmt.Sprintf("%d 人喜欢", s.value.Count))
				return
			}
			label := redCountBadge(s.value)
			ui.Text(c.Key("red-count"), label).FontSize(max(10, size*0.46)).FontWeight(700).FontFeatures("tnum").TextColor(shade).
				Absolute().Top(-2).Left(8 + size*0.86).SingleLine().PassThrough().Label(fmt.Sprintf("%d 人喜欢", s.value.Count))
		}
	})
	return wrap
}

// countSlot is the width the heart, the comments and the buttons beside
// them each take, so that they stand at even steps: an icon button's, and
// with counts, room for one of four characters out of its notch.
func countSlot(size float32, counted bool) float32 {
	if !counted {
		return size + 16
	}
	return 8 + size*countNotchX + 2.5*countFont(size) + 2
}

// countNotchX is where a count starts in its icon's notch, of its size.
const countNotchX = 0.76

func countFont(size float32) float32 { return max(9, size*0.44) }

// notchCount is a count set in the notch of an icon button of size, at
// the left of the slot it is in.
func notchCount(c *ui.Context, label string, size float32, color ui.Color) ui.Element {
	fs := countFont(size)
	return ui.Text(c, label).FontSize(fs).FontWeight(700).FontFeatures("tnum").TextColor(color).LineHeight(1).
		Absolute().Top(8 - size*0.06 - fs/2).Left(8 + size*countNotchX).SingleLine().PassThrough()
}

// heartRed is the red of a liked song's heart, brighter on the dark.
func (a *app) heartRed() ui.Color {
	if a.pal.dark || a.nowPlaying {
		return ui.Hex("#ff3b43")
	}
	return ui.Hex("#d92d43")
}
