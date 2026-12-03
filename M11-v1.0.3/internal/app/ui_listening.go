package app

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"netease-music-mygo/internal/netease"
)

var listeningGreen = ui.Hex("#7fd49a")

func (a *app) listeningEntryAvailable() bool {
	s := &a.more.listening
	return s.countOK && (s.count.ShowEntrance || s.count.OnlineUserCnt > 0)
}

// Fit the label without changing the dot's padding or its animation anchors.
func (a *app) listeningAction(c *ui.Context, tr *netease.Track, size float32) ui.Element {
	s := &a.more.listening
	label := a.listeningActionLabel()
	textWidth, _ := c.MeasureText(0, ui.Span{Text: label, Size: 12})
	width := textWidth + 12
	wrap := ui.Box(c).Width(width).Height(size + 16).AlignItems(ui.Start).Shrink(0)
	if tr.ProgramID != 0 || !a.listeningEntryAvailable() {
		return wrap
	}
	wrap.Children(func() {
		b := ui.ButtonBase(c.Key("listening-action-button")).Width(width).Height(size + 16).Gap(6).AlignItems(ui.Center).Justify(ui.Start).Label("查看在听图谱").FocusRing(false)
		var dot ui.Element
		b.Children(func() {
			dot = a.listeningDot(c).Shrink(0)
			ui.Text(c, label).FontSize(12).TextColor(white.Alpha(.75)).SingleLine().Shrink(1).MinWidth(0)
		})
		if !s.active && dot.LayoutBounds().W > 0 {
			s.entrySource = listeningCenter(dot.LayoutBounds())
			s.entrySourceOK = true
		}
		if s.active {
			if s.closing && !s.tab && !s.quiet && dot.LayoutBounds().W > 0 {
				s.source = b.LayoutBounds()
				s.dot = listeningCenter(dot.LayoutBounds())
			}
			wrap.Opacity(0).PassThrough()
		} else if b.Clicked() {
			a.openListening(b.LayoutBounds(), listeningCenter(dot.LayoutBounds()), false, false, c.Now())
		}
	})
	return wrap
}

// Fade the graph into its existing backdrop, in viewport coordinates even
// while the listening space pans. A single native effect keeps the fade smooth.
var listeningEdgeFade = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
func ColorEffect(pos vec2, color vec4) vec4 {
	size := rectSize()
	depth := min(vec2(96), size * 0.22)
	distance := min(pos, size - pos)
	fade := smoothstep(vec2(0), max(depth, vec2(1)), distance)
	return color * fade.x * fade.y
}`)
})

func listeningBack(p float32) float32 { p = clamp01(p) - 1; return 1 + 2.6*p*p*p + 1.6*p*p }
func listeningProgress(el time.Duration, delay, duration float32) float32 {
	return clamp01((float32(el/time.Millisecond) - delay) / duration)
}
func listeningCenter(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

func (a *app) listeningLabel(short bool) string {
	s := &a.more.listening
	if !s.countOK {
		return "在听"
	}
	if short {
		return "在听 " + s.count.OnlineUserStr
	}
	return fmt.Sprintf("%s 人在听", listeningNumber(s.count.OnlineUserCnt))
}
func (a *app) listeningActionLabel() string {
	return fmt.Sprintf("%d人在听", a.more.listening.count.OnlineUserCnt)
}
func listeningNumber(n int64) string {
	t := fmt.Sprint(n)
	for i := len(t) - 3; i > 0; i -= 3 {
		t = t[:i] + "," + t[i:]
	}
	return t
}

func (a *app) listeningDot(c *ui.Context) ui.Element {
	return ui.Box(c).Size(6, 6).Radius(3).Background(listeningGreen)
}

func (a *app) listeningEntryView(c *ui.Context, quiet bool) (ui.Element, ui.Element) {
	b := ui.ButtonBase(c.Key("listening-entry")).AlignSelf(ui.Start).Gap(6).AlignItems(ui.Center).Padding(4, 11).Radius(12).Label("查看在听图谱").FocusRing(false)
	if quiet {
		b.Padding(4, 0).AlignSelf(ui.Center)
	}
	var dot ui.Element
	b.Children(func() {
		dot = a.listeningDot(c)
		text := ui.Text(c, a.listeningActionLabel()).FontSize(12).TextColor(white.Alpha(.75)).SingleLine()
		if quiet && !a.more.listening.active && a.more.listening.entrySourceOK {
			k := a.more.listening.entryCalm
			_, expand := listeningEntryStages(k)
			// Pull the whole label into the dot, keeping its ink until the
			// final sliver. Fading alone made the entrance look discarded.
			text.TransformOrigin(0, .5).Scale(expand, .55+.45*expand).
				Translate(-9*(1-expand), 0).Opacity(clamp01(expand / .12))
			// Absorb the text with a little squash, then softly release it
			// at the other end. Both poses settle exactly at the endpoints.
			intake := float32(math.Sin(math.Pi * float64(clamp01(k/.32))))
			release := float32(math.Sin(math.Pi * float64(clamp01((k-.76)/.24))))
			mass := .14 * (1 - expand)
			dot.Scale(1+mass+.28*intake-.12*release, 1+mass-.16*intake+.24*release)
			if expand < 1 {
				dot.Shadow(0, 0, 6, 1, listeningGreen.Alpha(.16*(1-expand)))
			}
		}
	})
	return b, dot
}

func (a *app) listeningEntry(c *ui.Context, quiet bool) {
	s := &a.more.listening
	if !a.listeningEntryAvailable() {
		return
	}
	b, dot := a.listeningEntryView(c, quiet)
	if quiet && !s.active && s.entrySourceOK && s.entryCalm > 0 && s.entryCalm < 1 {
		p, _ := listeningEntryStages(s.entryCalm)
		end := listeningCenter(dot.LayoutBounds())
		point := ui.Point{X: lerp(s.entrySource.X, end.X, p), Y: lerp(s.entrySource.Y, end.Y, p)}
		// A small hop separates the dot's travel from the cover's slower slide.
		hop := float32(math.Sin(float64(clamp01((s.entryCalm-.18)/.64))*math.Pi)) * 12
		b.Translate(point.X-end.X, point.Y-end.Y-hop).PassThrough()
	}
	hover := b.AnimateTo("entry-hover", b2f(b.Hovered() && !s.active), ui.Animation{Duration: 160 * time.Millisecond})
	b.Background(white.Alpha(.1 * hover))
	if s.active {
		if s.closing && !s.tab && s.quiet == quiet && b.LayoutBounds().W > 0 {
			s.source = b.LayoutBounds()
			s.dot = listeningCenter(dot.LayoutBounds())
		}
		b.Opacity(0).PassThrough()
		return
	}
	if b.Clicked() && !(quiet && s.entryCalm > 0 && s.entryCalm < 1) {
		a.openListening(b.LayoutBounds(), listeningCenter(dot.LayoutBounds()), quiet, false, c.Now())
	}
}

// A separate overlay above the calm input cover makes the compact entry usable
// without changing which ordinary inputs wake the accepted lyrics view.
func (a *app) listeningQuietEntry(c *ui.Context) {
	s := &a.more.listening
	if a.pl.Current().ProgramID != 0 {
		return
	}
	r := s.quietSlot
	if r.H <= 0 {
		return
	}
	// On the first calm frame AnimateTo is still at zero: keep the normal
	// entry until the shared timeline actually starts, avoiding a one-frame flash.
	if s.entryCalm == 0 && s.entrySourceOK && !s.active {
		return
	}
	if s.entryCalm <= 0 && !a.more.npCalm.calm && !(s.active && s.quiet) {
		return
	}
	quiet := a.more.npCalm.calm
	if s.entryCalm > 0 {
		quiet = true
	}
	if s.active {
		quiet = s.quiet
	}
	ui.Row(c.Key("listening-quiet")).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).Justify(ui.Start).AlignItems(ui.Center).Children(func() { a.listeningEntry(c, quiet) })
}

// One shared calm timeline makes interruptions reverse continuously: collapse,
// hop, then unfold, with no timer left running after either endpoint.
func listeningEntryStages(k float32) (travel, expand float32) {
	travel = listeningBack(clamp01((k - .18) / .64))
	expand = 1 - clamp01(k/.18) + clamp01((k-.82)/.18)
	return
}

func listeningReasonSpans(r netease.ListeningReason) []ui.Span {
	if r.Highlight != "" {
		if i := strings.Index(r.Reason, r.Highlight); i >= 0 {
			return []ui.Span{{Text: r.Reason[:i]}, {Text: r.Highlight, Color: ui.Hex("#ffb066"), Weight: 700}, {Text: r.Reason[i+len(r.Highlight):]}}
		}
	}
	return []ui.Span{{Text: r.Reason}}
}

func (a *app) listeningAvatar(c *ui.Context, u *netease.ListeningUser, size float32) {
	if u != nil && u.User.AvatarURL != "" {
		art := a.art.get(netease.Sized(u.User.AvatarURL, int(size*3)), false)
		if art == nil || !art.failed {
			a.avatar(c, u.User.AvatarURL, size, white.Alpha(.12))
			return
		}
	}
	ui.Box(c).Size(size, size).Radius(size / 2).Background(white.Alpha(.1)).Center().Children(func() { ui.Icon(c, iconUser).Size(size*.42, size*.42).TextColor(white.Alpha(.5)) })
}

func listeningEllipse(c *ui.Context, key any, cx, cy, rx, ry, k, opacity float32, color ui.Color, width float32) {
	if k <= 0 || rx <= 0 {
		return
	}
	ui.Box(c.Key(key)).Absolute().Left(cx-rx).Top(cy-ry).Size(2*rx, 2*ry).Scale(k, k).Opacity(opacity).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		p.Transform(ui.Scaling(1, ry/rx), r.X+rx, r.Y+ry, func() { p.Stroke(ui.Rect{X: r.X, Y: r.Y + ry - rx, W: 2 * rx, H: 2 * rx}, color, rx, width) })
	})
}

func (a *app) listeningPane(c *ui.Context, tr *netease.Track) {
	s := &a.more.listening
	now := s.clock
	elapsed := now.Sub(s.start)
	if !s.tab {
		elapsed -= 240 * time.Millisecond
	}
	nodeElapsed := now.Sub(s.nodeAt)
	closingElapsed := now.Sub(s.closeAt)
	reduced := a.motion == motionOff
	graph := ui.Box(c.Key("listening-graph")).Absolute().Top(48).Left(0).Right(0).Bottom(0)
	s.pane = graph.LayoutBounds()
	graph.Children(func() {
		header := listeningProgress(elapsed, 250, 500)
		footer := listeningProgress(elapsed, 900, 400)
		if reduced {
			header, footer = 1, 1
		}
		if s.closing {
			header = 1 - listeningProgress(closingElapsed, 0, 500)
			footer = 1 - listeningProgress(closingElapsed, 0, 400)
		}
		ui.Column(c.Key("listening-header")).Absolute().Top(0).Left(36).Right(36).AlignItems(ui.Center).Gap(6).Opacity(header).Translate(0, -12*(1-header)).Children(func() {
			label := "—"
			if s.countOK {
				n := s.count.OnlineUserCnt
				if !reduced && !s.closing {
					p := listeningProgress(elapsed, 350, 1100)
					n = int64(math.Round(float64(n) * (1 - math.Pow(float64(1-p), 4))))
				}
				label = listeningNumber(n)
			}
			ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() { ui.Text(c, label).FontSize(46).FontWeight(700); ui.Text(c, "人在听").FontSize(22) })
			interval := s.count.IntervalSeconds
			if interval <= 0 {
				interval = 60
			}
			ui.Text(c, fmt.Sprintf("%s · %s　·　每 %d 秒更新", tr.Name, tr.ArtistNames(), interval)).FontSize(13).TextColor(white.Alpha(.55)).SingleLine()
			if s.countErr != "" {
				label := "人数暂不可用"
				if s.countOK {
					label = "人数更新失败，显示上次结果"
				}
				ui.Text(c, label).FontSize(11).TextColor(white.Alpha(.5))
			}
		})
		x := ui.ButtonBase(c.Key("listening-close")).Absolute().Right(0).Top(4).Size(32, 32).Radius(16).Background(white.Alpha(.08)).Center().Label("收起在听")
		x.Children(func() { ui.Icon(c, iconX).Size(16, 16) })
		if x.Clicked() {
			a.closeListening(s.returnPane)
		}
		stage := ui.Box(c.Key("listening-stage")).Absolute().Top(100).Left(0).Right(0).Bottom(50)
		b := stage.LayoutBounds()
		w, h := b.W, b.H
		cx, cy := w/2, h/2
		s.center = ui.Point{X: b.X + cx, Y: b.Y + cy}
		sc := float32(1)
		// The small view is a viewport into the same graph, rather than squeezing
		// fixed size avatars into shrinking rings. Reuse MyGo's bounded inertia.
		bx, by := max(0, 440*sc+90-w/2), max(0, 300*sc+90-h/2)
		bounds := ui.Rect{X: -bx, Y: -by, W: 2 * bx, H: 2 * by}
		s.pan.X = max(-bx, min(bx, s.pan.X))
		s.pan.Y = max(-by, min(by, s.pan.Y))
		stage.Clip()
		px, py, over := stage.PointerPosition()
		pointer := ui.Point{X: px, Y: py}
		if over && s.pointerIn && !s.dragging && !s.closing && !reduced && s.hovered < 0 && now.Sub(s.pointerAt) >= 65*time.Millisecond {
			distance := float32(math.Hypot(float64(px-s.pointer.X), float64(py-s.pointer.Y)))
			if distance > 5 {
				s.ripples = append(s.ripples, listeningRipple{at: now, point: pointer, strength: min(1, distance/35)})
				s.pointerAt = now
				s.pointer = pointer
			}
		}
		if !s.pointerIn || !over || s.dragging {
			s.pointer = pointer
			s.pointerAt = now
		}
		s.pointerIn = over
		for len(s.ripples) > 0 && now.Sub(s.ripples[0].at) > 3*time.Second {
			s.ripples = s.ripples[1:]
		}
		stage.Children(func() {
			ui.Box(c.Key("listening-edge-fade")).Fill().Effect(listeningEdgeFade().Effect(shader.Options{})).Children(func() {
				content := ui.Box(c.Key("listening-space")).Fill().Draggable(&s.pan, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: wallGlide})
				s.dragging = content.Dragging()
				pan := content.DragOffset()
				s.center = ui.Point{X: b.X + w/2 + pan.X, Y: b.Y + h/2 + pan.Y}
				content.Children(func() {
					radii := [3]float32{130, 235, 340}
					for i, r := range radii {
						k := listeningBack(listeningProgress(elapsed, 120+float32(i)*90, 600))
						if reduced {
							k = 1
						}
						if s.closing {
							k = 1 - listeningProgress(closingElapsed, (120+float32(i)*90)*.4, 260)
						}
						listeningEllipse(c, fmt.Sprintf("ring-%d", i), cx, cy, r*1.25*sc, r*.82*sc, max(k, 0), min(1, k*1.5), white.Alpha([3]float32{.13, .07, .035}[i]), 1)
					}
					if !s.closing && !reduced {
						for i := 0; i < 3; i++ {
							p := listeningProgress(elapsed, 740+float32(i)*180, 1100)
							if p > 0 && p < 1 {
								e := ui.CubicBezier(.2, .7, .3, 1)(p)
								listeningEllipse(c, fmt.Sprintf("wave-%d", i), cx, cy, 6+414*e, 6+274*e, 1, (1-p)*.9, listeningGreen.Alpha(.6), 2)
							}
						}
					}
					frozenOrbit := s.hovered
					s.hovered = -1
					if s.nodePositions == nil {
						s.nodePositions = make(map[int64]ui.Point)
					}
					var hints []func()
					// Far orbits paint first, then nearby listeners, then the current user.
					for oi := 2; oi >= 0; oi-- {
						start := [3]int{0, 4, 10}[oi]
						capacity := [3]int{4, 6, 8}[oi]
						for j := 0; j < capacity && start+j < len(s.nodes); j++ {
							index := start + j
							u := &s.nodes[index]
							// Read the existing hit target before advancing its position: the
							// first hovered frame must keep the last displayed location too.
							node := ui.Box(c.Key(u.User.ID))
							hover := node.Hovered()
							p := listeningProgress(nodeElapsed, 740+float32(oi)*140+float32(j)*45, 650)
							if reduced {
								p = 1
							}
							if s.closing || s.batchPending {
								el := closingElapsed
								if s.batchPending {
									el = now.Sub(s.batchAt)
								}
								p = 1 - listeningProgress(el, float32(len(s.nodes)-index)*18, 280)
							}
							e := listeningBack(p)
							if s.closing || s.batchPending {
								e = p * p
							}
							angle := float64(j)/float64(capacity)*6.283 + float64(oi)*.6 + s.spin[oi]*[3]float64{.05, -.035, .025}[oi]
							seed := float64(uint64(u.User.ID)*2654435761%10000) / 10000
							angle += (seed - .5) * .38
							radial := float32(.88 + .24*seed)
							drift := float32(0)
							if !reduced {
								drift = float32(math.Sin(s.spin[oi]*.24+seed*6.28)) * 5
							}
							x := cx + float32(math.Cos(angle))*(radii[oi]*radial+drift)*1.25*sc*e
							y := cy + float32(math.Sin(angle))*(radii[oi]*radial+drift)*.82*sc*e
							if !reduced && !s.dragging {
								d := s.disturbance(ui.Point{X: x, Y: y}, u.User.ID, now)
								x += d.X * e
								y += d.Y * e
							}
							if old, ok := s.nodePositions[u.User.ID]; ok && (hover || frozenOrbit == oi) && !s.closing && !s.batchPending {
								x, y = old.X, old.Y
							}
							s.nodePositions[u.User.ID] = ui.Point{X: x, Y: y}
							size := [3]float32{76, 62, 50}[oi] * float32(.82+.33*seed)
							node.Absolute().Left(x-size/2).Top(y-size/2).Size(size, size).Scale(max(0, .3+.7*e), max(0, .3+.7*e)).Label(fmt.Sprintf("在听听友-%d", u.User.ID))
							if hover {
								s.hovered = oi
							}
							op := [3]float32{1, .62, .32}[oi]
							if hover {
								op = 1
							}
							node.Opacity(min(1, p*1.8) * op).Children(func() {
								hint := node.AnimateTo("hint", b2f(hover), ui.Animation{Duration: 150 * time.Millisecond})
								if hint > 0 {
									hints = append(hints, func() {
										left := max(8-pan.X, min(w-216-pan.X, x-104))
										top := y + size/2 + 12
										if top+90 > h-pan.Y {
											top = y - size/2 - 94
										}
										ui.Column(c.Key(fmt.Sprintf("listening-hint-%d", u.User.ID))).Absolute().Left(left).Top(top).Width(208).Padding(10, 12).Gap(5).Radius(12).Background(ui.RGB(18, 22, 20).Alpha(.86)).Border(1, white.Alpha(.18)).Shadow(0, 4, 16, 0, ui.RGB(0, 0, 0).Alpha(.18)).Opacity(hint).PassThrough().Children(func() {
											ui.Text(c, u.User.Nickname).FontSize(12).FontWeight(600).TextColor(white.Alpha(.94)).SingleLine()
											if len(u.Reasons) > 0 {
												ui.RichText(c, listeningReasonSpans(u.Reasons[0])...).FontSize(12).TextColor(white.Alpha(.72)).MaxHeight(36)
											}
										})
									})
								}
								av := ui.Box(c).Size(size, size).Radius(size / 2)
								if oi == 2 && !hover {
									av.Blur(1.2)
								}
								av.Children(func() {
									a.listeningAvatar(c, u, size)
									ui.Box(c.Key("avatar-rim")).Absolute().Left(0).Top(0).Size(size, size).Radius(size/2).Border(2, white.Alpha(.15)).PassThrough()
								})
								// Paint outside the image, after it, so the avatar cannot cover
								// the ring. Only opacity changes; geometry stays fixed.
								if hint > 0 {
									ui.Box(c.Key("hover-ring")).Absolute().Left(-4).Top(-4).Size(size+8, size+8).Radius((size+8)/2).Border(1.5, listeningGreen.Alpha(.9*hint)).PassThrough()
								}
							})
						}
					}
					p := listeningProgress(elapsed, 740, 500)
					if reduced {
						p = 1
					}
					if s.closing {
						p = 1 - listeningProgress(closingElapsed, float32(len(s.nodes)+1)*18, 280)
					}
					k := listeningBack(p)
					if s.closing {
						k = p
					}
					ui.Box(c.Key("listening-self")).Absolute().Left(cx-52).Top(cy-52).Size(104, 104).Radius(52).Scale(max(k, 0), max(k, 0)).Opacity(min(1, p*1.8)).Shadow(0, 0, 28, 0, listeningGreen.Alpha(.4)).Children(func() {
						a.listeningAvatar(c, s.self, 104)
						ui.Box(c.Key("self-ring")).Absolute().Left(-2).Top(-2).Size(108, 108).Radius(54).Border(2, listeningGreen).PassThrough()
					})
					ui.Text(c, "我").Absolute().Left(cx-10).Top(cy+58).FontSize(12).FontWeight(600).Scale(max(k, 0), max(k, 0)).Opacity(min(1, p*1.8))
					for _, hint := range hints {
						hint()
					}
				})
			})
			state := ""
			switch {
			case a.profile == nil:
				state = "登录后查看同歌听友"
			case s.loading && len(s.nodes) == 0:
				state = "正在寻找同歌听友…"
			case s.listErr != "":
				state = s.listErr
			case s.loaded && len(s.users) == 0:
				state = "暂时没有可展示的听友"
			}
			if state != "" {
				ui.Text(c, state).Absolute().Left(12).Right(12).Bottom(0).TextAlign(ui.Center).FontSize(13).TextColor(white.Alpha(.6))
			}
		})
		ui.Row(c.Key("listening-footer")).Absolute().Left(0).Right(0).Bottom(0).Justify(ui.Center).Gap(12).Opacity(footer).Children(func() {
			b := ui.ButtonBase(c.Key("listening-batch")).Padding(6, 14).Radius(14).Background(white.Alpha(.08)).Label("换一批")
			b.Children(func() { ui.Text(c, "换一批").FontSize(13) })
			if b.Clicked() && !s.closing && !s.batchPending {
				if s.listErr != "" {
					a.listeningLoad()
				} else {
					s.batchPending = true
					s.batchAt = now
					if s.hasMore && s.offset+18 >= len(s.users) {
						a.listeningLoad()
					}
				}
			}
			if b := pillButton(c.Key("together-entry"), iconTogether, "一起听", white.Alpha(.10), white); b.Clicked() && !s.closing {
				a.rememberDialogTrigger(b)
				a.openTogether(a.pl.Current())
			}
		})
	})
	if !s.suspended && !reduced && (len(s.nodes) > 0 || elapsed < 2300*time.Millisecond || s.closing || s.batchPending) {
		c.AnimationFrame()
	}
}

// The prototype's three ballistic hops use distance 62/26/12 percent and
// durations proportional to sqrt(height), including the landing squash.
func listeningFlight(a, b ui.Point, p float32, forward bool) (ui.Point, float32, float32) {
	heights := [3]float64{max(140, math.Abs(float64(a.Y-b.Y))*.5+120), 46, 14}
	distances := [3]float32{.62, .26, .12}
	total := math.Sqrt(heights[0]) + math.Sqrt(heights[1]) + math.Sqrt(heights[2])
	acc, base := float32(0), float32(0)
	i := 0
	for i < 2 && p > acc+float32(math.Sqrt(heights[i])/total) {
		acc += float32(math.Sqrt(heights[i]) / total)
		base += distances[i]
		i++
	}
	t := clamp01((p - acc) / float32(math.Sqrt(heights[i])/total))
	q := base + distances[i]*t
	pos := ui.Point{X: lerp(a.X, b.X, q), Y: lerp(a.Y, b.Y, q) - float32(heights[i])*4*t*(1-t)}
	sq := float32(0)
	if i > 0 {
		sq = max(0, 1-min(t, 1-t)/.12) * (.35 / float32(i))
	}
	scale := 1 + .3*(1-p)
	if forward {
		scale = 1 + 4*p*p*p
	}
	return pos, scale * (1 + sq), scale * (1 - sq)
}

func (a *app) listeningFlightLayer(c *ui.Context) {
	s := &a.more.listening
	if !s.active || s.suspended || a.motion == motionOff {
		return
	}
	elapsed := s.clock.Sub(s.start)
	morph := !s.tab && s.quiet && elapsed < 240*time.Millisecond
	reverse := s.closing
	flightAt := s.start
	if !s.tab && s.quiet {
		flightAt = flightAt.Add(240 * time.Millisecond)
	}
	p := listeningProgress(s.clock.Sub(flightAt), 0, 760)
	if reverse {
		el := s.clock.Sub(s.closeAt)
		p = listeningProgress(el, 330, 640)
		morph = false
		if el < 330*time.Millisecond {
			return
		}
		if !s.tab && el >= listeningReturnLand {
			// Keep the real entrance hidden until this elastic release has
			// finished, so restoring it cannot flash a fully expanded label.
			t := clamp01(float32(el-listeningReturnLand) / float32(listeningReturnReveal))
			expand := listeningBack(t)
			pulse := float32(math.Sin(math.Pi * float64(t)))
			ui.Row(c.Key("listening-return-entry")).Absolute().Left(s.dot.X - 3).Top(s.source.Y).Height(s.source.H).Gap(6).AlignItems(ui.Center).PassThrough().Children(func() {
				a.listeningDot(c).Scale(1+.22*pulse, 1-.16*pulse)
				ui.Text(c, a.listeningActionLabel()).FontSize(12).TextColor(white.Alpha(.75)).SingleLine().
					TransformOrigin(0, .5).Scale(expand, .55+.45*expand).Translate(-9*(1-clamp01(expand)), 0).Opacity(clamp01(t / .08))
			})
			c.AnimationFrame()
			return
		}
	}
	if morph {
		k := ui.CubicBezier(.5, 0, .75, 0)(listeningProgress(elapsed, 0, 240))
		r := lerpRect(s.source, ui.Rect{X: s.dot.X - 4, Y: s.dot.Y - 4, W: 8, H: 8}, k)
		ui.Box(c.Key("listening-morph")).Absolute().Left(r.X).Top(r.Y).Size(max(0, r.W), max(0, r.H)).Radius(max(4, r.H/2)).Background(white.Alpha(.08).Mix(listeningGreen, k)).Clip().PassThrough().Children(func() { ui.Text(c, a.listeningLabel(false)).FontSize(12).Padding(4, 11).Opacity(1 - k) })
	} else if p < 1 {
		from, to := s.dot, s.center
		if reverse {
			from, to = to, from
		}
		pos, sx, sy := listeningFlight(from, to, p, !reverse)
		ui.Box(c.Key("listening-flight")).Absolute().Left(pos.X-4).Top(pos.Y-4).Size(8, 8).Radius(4).Background(listeningGreen).Shadow(0, 0, 18, 0, listeningGreen).Scale(sx, sy).PassThrough()
	}
	if morph || p < 1 || reverse {
		c.AnimationFrame()
	}
}
