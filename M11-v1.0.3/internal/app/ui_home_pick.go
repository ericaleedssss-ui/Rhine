// SPDX-License-Identifier: AGPL-3.0-only
package app

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/music"
)

const (
	discoveryPickLimit = 12
	pickHoverDelay     = 150 * time.Millisecond
	pickRotation       = 5 * time.Second
	pickTextOut        = 130 * time.Millisecond
	pickCoverWipe      = 560 * time.Millisecond
	pickCoverZoom      = 800 * time.Millisecond
	pickIdleAfter      = time.Minute
)

var pickTextFade = ui.CubicBezier(.25, .1, .25, 1)

var desktopInputIdle = func() time.Duration {
	// Windows and macOS can answer in-process. On Linux this can block
	// the render thread waiting on the session bus.
	if !mygo.App.IsReady() || runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return -1
	}
	return mygo.Power.IdleTime()
}

func (a *app) rhineRecommendationPick(c *ui.Context, width, u float32) {
	s := &a.homeSections
	section := &s.recommendations
	items := section.items[:min(discoveryPickLimit, len(section.items))]
	// The populated ticket's paper already draws rounded, notched edges.
	// Its moving text needs only rectangular clipping. A rounded parent
	// otherwise gives the transformed text a mask the size of the whole card.
	card := ui.Box(c).Size(width, discoveryHeight*u).Shrink(0).Clip()
	if len(items) == 0 {
		card.Radius(discoveryCorner*u).Shadow(0, 2*u, 12*u, 0, homeInk.Alpha(.04))
		if a.pal.dark {
			a.homeFrost(card, discoveryCorner*u)
		} else {
			a.homeFrostFill(card, ui.Hex("#F5F4F7"))
			if a.homeGlass() {
				card.Border(1, homeFrostBorder)
			}
		}
	}
	card.Children(func() {
		if len(items) == 0 {
			s.recommendationNextAt, s.recommendationPausedAt, s.recommendationHoverAt = time.Time{}, time.Time{}, time.Time{}
			s.recommendationHover = 0
			s.recommendationCueAt = time.Time{}
			a.discoveryPickEmpty(c, section, u)
			return
		}
		if max(s.recommendationPick, s.recommendationText, s.recommendationPrevious) >= len(items) {
			s.recommendationPick, s.recommendationText, s.recommendationPrevious = 0, 0, 0
			s.recommendationHover = 0
			s.recommendationChanged, s.recommendationNextAt, s.recommendationHoverAt = time.Time{}, time.Time{}, time.Time{}
		}
		bounds := card.Bounds()
		_, viewportHeight := c.Size()
		visible := bounds.H == 0 || bounds.Y < viewportHeight && bounds.Y+bounds.H > 0
		scrolling := a.homeScrollActive(c)
		hoverEnabled := s.discoveryPickHover(card, bounds, scrolling)
		hovered := card.Hovered()
		now := c.Now()
		rotates := len(items) > 1
		if rotates && (visible || s.recommendationIdle) {
			a.updateDiscoveryIdle(now)
		}
		s.updateDiscoveryClock(now, scrolling || !visible || hovered || s.recommendationIdle, rotates)
		reduced := a.motion == motionOff || c.Preferences().ReduceMotion
		// Give the copy more of the card as the window narrows.
		room := clamp01((width/u - 410) / 150)
		indexWidth := min((96+32*room)*u, width*.28)
		mainWidth := width - indexWidth
		pad := min((16+6*room)*u, mainWidth*.079)
		paper := ui.Box(c.Key("paper")).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough()
		a.discoveryPickIndex(c.Key("index"), items, indexWidth, u, reduced, hoverEnabled && visible)
		elapsed := c.Now().Sub(s.recommendationChanged)
		if reduced || elapsed >= pickTextOut {
			s.recommendationText = s.recommendationPick
		}
		selected, copy := items[s.recommendationPick], items[s.recommendationText]
		next := items[(s.recommendationPick+1)%len(items)]
		coverArt := a.art.get(music.SizedImage(selected.Cover, 256), false)
		a.discoveryPickPaper(paper, coverArt, indexWidth, u, reduced)
		a.art.get(music.SizedImage(next.Cover, 256), false)
		for _, item := range []homeRecommendation{selected, next} {
			ref := accountRef(item.ID)
			if item.Album && a.albums[ref] == nil {
				a.loadAlbum(ref)
			}
		}
		playing := a.discoveryOwns(selected) && a.pl.Playing()
		dir := float32(1)
		if !s.recommendationForward {
			dir = -1
		}
		textMotion := func(e ui.Element, delay time.Duration) {
			if reduced || elapsed >= pickTextOut+delay+500*time.Millisecond {
				return
			}
			if elapsed < pickTextOut {
				k := clamp01(float32(elapsed) / float32(pickTextOut))
				e.Opacity(1 - pickTextFade(k)).Transform(ui.Translation(0, -10*u*dir*discoveryStrike(k)))
			} else {
				n := float32(elapsed - pickTextOut - delay)
				e.Opacity(pickTextFade(clamp01(n / float32(260*time.Millisecond)))).
					Transform(ui.Translation(0, 16*u*dir*(1-discoveryStrike(clamp01(n/float32(500*time.Millisecond))))))
			}
			if visible {
				c.AnimationFrame()
			}
		}
		ui.Row(c.Key("head")).Absolute().Left(pad).Right(indexWidth + pad).Top(17 * u).Height(21 * u).
			AlignItems(ui.Center).Gap(8 * u).Children(func() {
			ui.Text(c, "今日为你推荐").FontSize(15 * u).FontWeight(800).Shrink(0).SingleLine()
			if mainWidth > 208*u {
				no := ui.Textf(c, "NO.%02d / %02d", s.recommendationText+1, len(items)).Font(homeFigureFont).
					FontSize(10 * u).LetterSpacing(.8 * u).TextColor(a.pal.muted).SingleLine().MinWidth(0)
				textMotion(no, 30*time.Millisecond)
			}
			ui.Box(c).Grow(1).MinWidth(0)
			a.discoveryPickCue(c.Key("cue"), u, playing, playing && visible && !scrolling && !reduced, mainWidth > 196*u)
		})
		coverSize := min((94+30*room)*u, max(70*u, (mainWidth-2*pad)*.47))
		textWidth := max(0, mainWidth-2*pad-coverSize-(12+6*room)*u)
		titleSize := min((22+4*room)*u, max(15*u, textWidth*.21))
		lineRight := indexWidth + pad + coverSize + 20*u
		if width > pad+lineRight {
			ui.Box(c.Key("rule")).Absolute().Top(44 * u).Left(pad).Right(lineRight).Height(u).
				Background(ui.RGBA(23, 23, 28, .14)).PassThrough()
		}
		titleMark := ui.Box(c.Key("title-mark")).Absolute().Top(54*u+titleSize*.14).Left(max(2*u, pad-14*u)).
			Size(3*u, 28*u).Radius(2 * u).Background(homeOrange).PassThrough()
		textMotion(titleMark, 0)
		const (
			creditHeight = 17
			reasonHeight = 18
			footerGap    = 5
			footerBottom = 17
			footerHeight = creditHeight + reasonHeight + footerGap
		)
		// Keep room for two lines of glyphs above the fixed footer.
		detail := ui.ButtonBase(c.Key("title")).Absolute().Top(54 * u).Left(pad).Width(textWidth).
			Bottom((footerBottom + footerHeight + 5) * u).Clip().
			Column().AlignItems(ui.Start).Justify(ui.Start).Label("打开详情 · " + copy.Title)
		detail.Children(func() {
			title := ui.Text(c.Key("name"), copy.Title).Width(textWidth).Shrink(0).MaxLines(2).Ellipsis("…").
				FontSize(titleSize).FontWeight(800).LineHeight(1.18).LetterSpacing(-.015 * titleSize)
			textMotion(title, 0)
		})
		if detail.Clicked() {
			a.openHomeRecommendation(copy, false)
		}
		ui.Column(c.Key("footer")).Absolute().Left(pad).Width(textWidth).Bottom(footerBottom * u).
			Height(footerHeight * u).Gap(footerGap * u).AlignItems(ui.Start).Clip().Children(func() {
			ink := a.pal.muted.Mix(a.pal.text, .18)
			if !a.pal.dark {
				ink = ui.Hex("#54515C")
			}
			credit := ui.RichText(c.Key("credit")).Width(textWidth).Height(creditHeight * u).
				SingleLine().Ellipsis("…").FontSize(13 * u).FontWeight(500).TextColor(ink)
			textMotion(credit, 30*time.Millisecond)
			credit.Children(func() {
				artists, note := a.discoveryPickCredit(copy)
				for i, artist := range artists {
					if i > 0 {
						ui.Text(c, " / ")
					}
					if artist.ID != "" {
						a.link(c.Key(i), artist.Name, ink, a.pal.accent, route{page: pageArtist, ref: accountRef(artist.ID)})
					} else {
						ui.Text(c.Key(i), artist.Name)
					}
				}
				if note != "" {
					ui.Text(c, note)
				}
			})
			why := ui.Row(c.Key("why")).Width(textWidth).Height(reasonHeight * u).AlignItems(ui.Center).Gap(7 * u)
			textMotion(why, 60*time.Millisecond)
			why.Children(func() {
				ui.Box(c).Size(5*u, 5*u).Shrink(0).Radius(2.5 * u).Background(homeOrange)
				reason := copy.Description
				if reason == "" {
					reason = copy.Category
				}
				if reason == "" {
					switch {
					case copy.Album:
						reason = "推荐专辑"
					case len(copy.Tracks) > 0:
						reason = "为你定制"
					default:
						reason = "推荐歌单"
					}
				}
				ui.Text(c, reason).FontSize(11.5 * u).TextColor(a.pal.muted).MinWidth(0).SingleLine()
			})
		})
		a.discoveryPickCover(c.Key("sleeve"), selected, items[s.recommendationPrevious], bitmap(coverArt), indexWidth+pad, coverSize, u, dir, elapsed, playing, reduced, visible, hoverEnabled && visible && hovered)
		if !s.recommendationNextAt.IsZero() && s.recommendationPausedAt.IsZero() {
			if !c.Now().Before(s.recommendationNextAt) {
				s.selectDiscoveryPick(c, (s.recommendationPick+1)%len(items), true)
			}
			c.After(s.recommendationNextAt.Sub(c.Now()))
		}
	})
}

// Scrolling moves the ticket under a stationary mouse. Require real pointer
// movement before another hover preview, and continue to allow clicks.
func (s *homeSectionState) discoveryPickHover(card ui.Element, bounds ui.Rect, scrolling bool) bool {
	if scrolling || s.recommendationHoverBlocked {
		x, y, _ := card.PointerPosition()
		position := ui.Point{X: bounds.X + x, Y: bounds.Y + y}
		if scrolling {
			s.recommendationScrollPointer = position
			s.recommendationHoverBlocked = true
		} else {
			old := s.recommendationScrollPointer
			dx, dy := math.Abs(float64(position.X-old.X)), math.Abs(float64(position.Y-old.Y))
			if max(dx, dy) >= .5 {
				s.recommendationHoverBlocked = false
			}
		}
	}
	return !s.recommendationHoverBlocked
}

func (a *app) updateDiscoveryIdle(now time.Time) {
	s := &a.homeSections
	if now.Before(s.recommendationIdleCheckAt) {
		return
	}
	remaining := pickIdleAfter - max(0, desktopInputIdle())
	if remaining > 0 {
		s.recommendationIdleCheckAt = now.Add(remaining)
		if s.recommendationIdle {
			// Give the visible choice a fresh interval when input returns.
			s.recommendationIdle = false
			s.recommendationNextAt, s.recommendationPausedAt = time.Time{}, time.Time{}
		}
		return
	}
	if !s.recommendationIdle {
		s.recommendationIdle = true
		a.scheduleViewMemory(memoryWindowDelay)
	}
}

func (s *homeSectionState) updateDiscoveryClock(now time.Time, paused, rotates bool) {
	switch {
	case !rotates:
		s.recommendationNextAt, s.recommendationPausedAt = time.Time{}, time.Time{}
		return
	case paused && s.recommendationPausedAt.IsZero():
		s.recommendationPausedAt = now
	case !paused && !s.recommendationPausedAt.IsZero():
		if !s.recommendationNextAt.IsZero() {
			s.recommendationNextAt = s.recommendationNextAt.Add(now.Sub(s.recommendationPausedAt))
		}
		s.recommendationPausedAt = time.Time{}
	}
	if s.recommendationNextAt.IsZero() {
		s.recommendationNextAt = now.Add(pickRotation)
	}
}

func (s *homeSectionState) selectDiscoveryPick(c *ui.Context, next int, forward bool) {
	s.recommendationPrevious, s.recommendationPick = s.recommendationPick, next
	s.recommendationForward = forward
	s.recommendationChanged = c.Now()
	now := c.Now()
	if !s.recommendationPausedAt.IsZero() {
		now = s.recommendationPausedAt
	}
	s.recommendationNextAt = now.Add(pickRotation)
	c.Invalidate()
}

func (a *app) discoveryPickCredit(item homeRecommendation) (artists []music.Artist, note string) {
	add := func(credits []music.Artist) {
		for _, artist := range credits {
			artist.Name = strings.TrimSpace(artist.Name)
			if artist.Name == "" {
				continue
			}
			i := slices.IndexFunc(artists, func(existing music.Artist) bool { return existing.Name == artist.Name })
			if i < 0 {
				artists = append(artists, artist)
			} else if artists[i].ID == "" && artist.ID != "" {
				artists[i].ID = artist.ID
			}
		}
	}
	if item.Album {
		d := a.albums[accountRef(item.ID)]
		if d == nil || d.loading {
			return nil, "正在读取艺人"
		}
		if d.album != nil {
			add(d.album.Album.Artists)
			if len(artists) == 0 {
				for _, track := range d.album.Tracks {
					add(track.Artists)
				}
			}
		}
		if len(artists) == 0 {
			return nil, "未知艺人"
		}
	} else {
		for _, track := range item.Tracks {
			add(track.Artists)
		}
	}
	if len(artists) > 2 {
		return artists[:1], fmt.Sprintf(" 等 %d 位", len(artists))
	}
	if len(artists) > 0 {
		return artists, ""
	}
	if creator := strings.TrimSpace(item.Creator); creator != "" {
		return nil, creator
	}
	if list := a.playlists[accountRef(item.ID)]; list != nil {
		if creator := strings.TrimSpace(list.Owner); creator != "" {
			return nil, creator
		}
	}
	return nil, "Rhine 编辑"
}

func (a *app) discoveryPickEmpty(c *ui.Context, section *homeSection[homeRecommendation], u float32) {
	ui.Column(c).Fill().Padding(18*u, 22*u).Gap(16 * u).AlignItems(ui.Start).Children(func() {
		ui.Text(c, "今日为你推荐").FontSize(15 * u).FontWeight(800)
		label := "暂无个性化推荐"
		switch {
		case section.loading:
			label = "正在准备推荐…"
		case a.profile == nil:
			label = "登录后查看个性化推荐"
		case section.err != "":
			label = section.err
		}
		ui.Text(c, label).FontSize(12 * u).TextColor(a.pal.muted)
		if !section.loading && ui.Button(c.Key("retry"), "重新读取").Clicked() {
			if a.profile == nil {
				a.openLogin()
			} else {
				a.loadHomeRecommendations()
			}
		}
	})
}

func (a *app) discoveryPickIndex(c *ui.Context, items []homeRecommendation, width, u float32, reduced, hoverEnabled bool) {
	s := &a.homeSections
	index := ui.Box(c).Absolute().Top(0).Bottom(0).Right(0).Width(width).Label("切换推荐")
	index.Children(func() {
		now := c.Now().Local()
		year, month, day := now.Date()
		c.After(time.Date(year, month, day+1, 0, 0, 0, 0, now.Location()).Sub(now))
		ui.Row(c.Key("date")).Absolute().Left(0).Right(0).Bottom(10 * u).Height(11 * u).
			Center().PassThrough().Children(func() {
			ui.Text(c, now.Format("01.02")+" · 今日").Font(homeFigureFont).FontSize(9 * u).
				LetterSpacing(.6 * u).TextColor(a.pal.muted).SingleLine()
		})
		left, right := 12*u, 16*u
		cellW := (width - left - right) / 3
		cellH := (discoveryHeight - 36 - 14) * u / 4
		hot, chosen := -1, -1
		for i, item := range items {
			x, y := left+float32(i%3)*cellW, 18*u+float32(i/3)*cellH
			b := ui.ButtonBase(c.Key(i)).Absolute().Left(x).Top(y).Size(cellW, cellH).Center().
				Label(fmt.Sprintf("推荐 %02d · %s", i+1, item.Title))
			active := i == s.recommendationPick
			playing := a.discoveryOwns(item) && a.pl.Playing()
			ink := a.pal.text.Alpha(.35)
			if !a.pal.dark {
				ink = ui.Hex("#7E7A88")
			}
			if active {
				ink = ui.Hex("#d95b32")
			} else if b.Hovered() || b.FocusVisible() {
				ink = a.pal.text.Alpha(.8)
			} else if playing {
				ink = a.pal.text.Alpha(.7)
			}
			b.Children(func() {
				ui.Textf(c, "%02d", i+1).Font(homeFigureFont).FontSize(11 * u).LetterSpacing(.44 * u).TextColor(ink)
				if playing && !active {
					ui.Box(c).Absolute().Right(4*u).Top(cellH/2-9*u).Size(2*u, 7*u).
						Radius(u).Background(homeOrange).PassThrough()
				}
			})
			if hoverEnabled && b.Hovered() {
				hot = i
			}
			if b.Clicked() {
				chosen = i
			}
		}
		// A pointer preview still works while the automatic clock is paused.
		if s.recommendationHover != hot+1 {
			s.recommendationHover = hot + 1
			s.recommendationHoverAt = time.Time{}
			if hot >= 0 && hot != s.recommendationPick {
				s.recommendationHoverAt = c.Now().Add(pickHoverDelay)
			}
		}
		if chosen >= 0 {
			s.recommendationHoverAt = time.Time{}
			if chosen == s.recommendationPick {
				a.toggleDiscoveryPlayback(items[chosen], c.Now())
				c.Invalidate()
			} else {
				s.selectDiscoveryPick(c, chosen, chosen > s.recommendationPick)
			}
		} else if !s.recommendationHoverAt.IsZero() {
			if wait := s.recommendationHoverAt.Sub(c.Now()); wait > 0 {
				c.After(wait)
			} else {
				s.recommendationHoverAt = time.Time{}
				if hot != s.recommendationPick {
					s.selectDiscoveryPick(c, hot, hot > s.recommendationPick)
				}
			}
		}
		i := s.recommendationPick
		x, y := left+(float32(i%3)+.5)*cellW-6*u, 18*u+(float32(i/3)+.5)*cellH+10*u
		mark := ui.Box(c.Key("mark")).Absolute().Size(12*u, 2*u).Radius(u).Background(homeOrange).PassThrough()
		if !reduced {
			anim := ui.Animation{Duration: 420 * time.Millisecond, Ease: discoveryStrike}
			x, y = mark.AnimateTo("x", x, anim), mark.AnimateTo("y", y, anim)
		}
		mark.Left(x).Top(y)
	})
}

func (a *app) discoveryPickCover(c *ui.Context, item, previous homeRecommendation, bmp *ui.Bitmap, right, size, u, dir float32, elapsed time.Duration, playing, reduced, visible, cardHovered bool) {
	radius := 8 * u
	placeholder := a.homeCoverPlaceholder()
	cover := ui.Box(c).Absolute().Right(right).Bottom(18*u).Size(size, size).Radius(radius).Background(placeholder)
	hovered := cardHovered && cover.Hovered()
	cover.Children(func() {
		open := ui.ButtonBase(c.Key("open")).Absolute().Top(0).Bottom(0).Left(0).Right(0).
			Radius(radius).Label("打开封面 · " + item.Title)
		hot := hovered || open.FocusVisible()
		art := ui.Box(c.Key("art")).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough()
		var before *ui.Bitmap
		wipe, hoverZoom, zoom, opacity := float32(1), float32(1), float32(1), float32(1)
		if !reduced {
			opacity = artIn(art, bmp)
			hoverZoom = art.AnimateTo("hover", 1+.03*b2f(hot), ui.Animation{Duration: 500 * time.Millisecond, Ease: discoveryStrike})
			if elapsed < pickCoverWipe {
				before = bitmap(a.art.get(music.SizedImage(previous.Cover, 256), false))
				wipe = discoveryStrike(clamp01(float32(elapsed) / float32(pickCoverWipe)))
			}
			if elapsed < pickCoverZoom {
				zoom += .12 * (1 - discoveryStrike(clamp01(float32(elapsed)/float32(pickCoverZoom))))
				if visible {
					c.AnimationFrame()
				}
			}
		}
		// Crop the wipe in image coordinates so the rounded sleeve stays
		// fixed while the reveal and the zoom run at different speeds.
		art.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Clip(r, radius, func() {
				if wipe < 1 {
					drawDiscoveryCover(p, before, r, r, hoverZoom, 1)
				}
				if wipe <= 0 || bmp == nil || opacity <= 0 {
					return
				}
				band := r
				band.W *= wipe
				if dir > 0 {
					band.X += r.W - band.W
				}
				drawDiscoveryCover(p, bmp, r, band, hoverZoom*zoom, opacity)
			})
		})
		ui.Box(c.Key("outline")).Absolute().Top(0).Bottom(0).Left(0).Right(0).Radius(8*u).
			Border(u, a.pal.hairline).PassThrough()
		fg, bg := homeOrange, homeInk
		if playing {
			fg, bg = homeInk, homeOrange
		}
		interaction := discoveryPlayInteraction{hovered: cardHovered, keyboard: open.FocusVisible(), animate: !reduced && visible && !a.homeScrollActive(c)}
		play := a.discoveryPlayButton(c.Key("play"), item, 30*u, fg, bg, false, false, interaction).
			Absolute().Right(8 * u).Bottom(8 * u)
		if play.Clicked() {
			a.toggleDiscoveryPlayback(item, c.Now())
		}
		if open.Clicked() {
			a.openHomeRecommendation(item, false)
		}
	})
}

func drawDiscoveryCover(p *ui.Painter, bmp *ui.Bitmap, frame, band ui.Rect, zoom, opacity float32) {
	if bmp == nil {
		return
	}
	w, h := bmp.Size()
	zoomed := ui.Rect{X: frame.X - frame.W*(zoom-1)/2, Y: frame.Y - frame.H*(zoom-1)/2,
		W: frame.W * zoom, H: frame.H * zoom}
	dst := coverRect(zoomed, float32(w), float32(h))
	sx, sy := float32(w)/dst.W, float32(h)/dst.H
	src := ui.Rect{X: (band.X - dst.X) * sx, Y: (band.Y - dst.Y) * sy, W: band.W * sx, H: band.H * sy}
	p.ImageRegion(bmp, src, band, ui.ImageOptions{Tint: white.Alpha(opacity)})
}

func (a *app) discoveryPickCue(c *ui.Context, u float32, playing, animate, showLabel bool) {
	label := "CUE"
	if playing {
		label = "PLAYING"
	}
	started := &a.homeSections.recommendationCueAt
	if !playing {
		*started = time.Time{}
	} else if started.IsZero() {
		*started = c.Now()
	}
	epoch := *started
	ui.Row(c).AlignItems(ui.Center).Gap(6 * u).Shrink(0).PassThrough().Children(func() {
		ui.Box(c).Size(10*u, 9*u).Draw(func(p *ui.Painter, r ui.Rect) {
			if animate {
				p.AnimationFrameRate(30)
			}
			for i, height := range [...]float32{4, 9, 6} {
				if animate {
					delay := time.Duration(i) * 300 * time.Millisecond
					phase := max(0, p.Now().Sub(epoch)-delay) % time.Second
					wave := float32((1 - math.Cos(2*math.Pi*phase.Seconds())) / 2)
					height *= .30 + .70*wave
				}
				h := height * u
				p.Fill(ui.Rect{X: r.X + float32(i)*4*u, Y: r.Y + r.H - h, W: 2 * u, H: h}, homeOrange, u)
			}
		})
		if showLabel {
			ui.Text(c, label).Font(homeFigureFont).FontSize(10 * u).LetterSpacing(.8 * u).TextColor(homeOrange).SingleLine()
		}
	})
}
