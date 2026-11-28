package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

var radarFontOnce sync.Once

const radarExpandRatio float32 = 2.8
const homeFigureFont = "Consolas"

// Keep velocity when the pointer changes cards before a transition finishes.
// A duration curve restarted its slow entrance on every new target.
var radarGeometryMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
var radarContentMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond}}
var radarOrnamentMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}

var radarWatermarks = [...]string{"𝄞", "𝄇", "♪", "♯", "𝄐", "?"}

func (a *app) loadRadarFont() {
	radarFontOnce.Do(func() {
		dir, err := mygo.App.Path(mygo.PathResources)
		if err != nil {
			return
		}
		name := filepath.Join("fonts", "LibreBodoni-Italic.ttf")
		b, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			// The standalone Rhine folder keeps its assets under resources.
			b, err = os.ReadFile(filepath.Join(dir, "resources", name))
		}
		if err == nil {
			_ = ui.RegisterFont(b, "Rhine Radar Serif")
		}
	})
}

type radarCopy struct {
	term, meaning, description string
	symbol                     *ui.SVG
}

var radarCopies = []radarCopy{
	{"Tutti", "全体合奏", "按你的口味挑选", strokeIcon("<path d='M13 3c-7 4 5 16 0 18-5 2-9-4-5-8 4-5 11-1 9 3-1 3-6 3-7 0-2-5 8-12 5-14-3-2-5 3-3 7l3 13'/>")},
	{"D.C.", "Da Capo · 从头再来", "你以前常听的", fillIcon("<path d='M15 2h2v20h-2zM19 2h3v20h-3z'/><circle cx='10' cy='9' r='2'/><circle cx='10' cy='16' r='2'/>")},
	{"Solo", "独奏", "关注的歌手", fillIcon("<path d='M13 2h2c0 5 7 5 7 10 0 3-2 5-4 6 3-6-2-7-3-8v10c0 4-10 5-10 1 0-3 5-5 8-4z'/>")},
	{"Prima", "首演", "本周新发行", strokeIcon("<path d='M9 2v20M16 1v20M3 9l19-5M3 17l19-5'/>")},
	{"Rubato", "自由速度", "冷门但合口味", strokeIcon("<path d='M4 8c0-8 13-8 13 0s-8 12-14 14'/><circle cx='5' cy='8' r='2'/><circle cx='21' cy='6' r='.8'/><circle cx='21' cy='12' r='.8'/>")},
	{"Ad lib.", "随意", "今天是什么？", strokeIcon("<path d='M5 6c0-7 14-7 14 0 0 6-7 5-7 11'/><circle cx='12' cy='22' r='.7'/>")},
}

// Readable accent is derived with sRGB relative luminance and a real 3:1 ratio.
func radarLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
}
func radarReadable(c ui.Color) ui.Color {
	paper := ui.Hex("#efece5")
	for range 40 {
		l, p := radarLuminance(c), radarLuminance(paper)
		if (math.Max(l, p)+.05)/(math.Min(l, p)+.05) >= 3 {
			return c
		}
		c = c.Mix(ui.Hex("#1d1d1f"), .1)
	}
	return ui.Hex("#1d1d1f")
}

func (a *app) homeRadarAccent() ui.Color {
	if a.settings.DailyCoverColor {
		return a.playingCoverAccent()
	}
	return homeOrange
}

func (a *app) playingCoverAccent() ui.Color {
	if tr := a.pl.Current(); tr != nil {
		if art := a.art.peek(netease.Sized(tr.Album.PicURL, 96)); art != nil {
			return art.tint
		}
	}
	return homeOrange
}

func (a *app) rhineRadar(c *ui.Context, width, u float32) {
	state := &a.homeSections
	items := state.modes.items
	outer := ui.Box(c).Absolute().Top(homeRadarTop*u).Left(0).Size(width, homeRadarHeight*u)
	if state.modeBounds == nil {
		state.modeBounds = make(map[string]ui.Rect)
	}
	px, py, inside := outer.PointerPosition()
	ob := outer.Bounds()
	px += ob.X
	py += ob.Y
	if inside && !a.homeScrollActive(c) {
		candidate := ""
		for _, item := range items {
			key := item.Key
			if key == "" {
				key = item.Title
			}
			if r := state.modeBounds[key]; r.W > 0 && px >= r.X && px < r.X+r.W && py >= r.Y && py < r.Y+r.H {
				candidate = key
				break
			}
		}
		if candidate != "" {
			state.modeRevealed = candidate
		}
	}
	state.modeKeyboard = ""
	if len(items) > 0 && netease.RadarKind(items[0].Title) != 0 {
		items = nil
	}
	outer.Children(func() {
		if len(items) == 0 && !state.modes.loading {
			message := "雷达暂不可用，请重新读取"
			if a.profile == nil {
				message = "登录后开启你的私人雷达"
			}
			if state.modes.err != "" {
				message = state.modes.err
			}
			ui.Column(c).Fill().Center().Gap(12 * u).Children(func() {
				ui.Text(c, message).FontSize(13 * u).TextColor(a.pal.muted)
				if ui.Button(c.Key("retry"), "重新读取雷达").Clicked() {
					if a.profile == nil {
						a.openLogin()
					} else {
						a.homeSections.radarDay = ""
						a.loadHomeModes()
					}
				}
			})
			return
		}
		count := len(items)
		if count == 0 {
			count = 6
		}
		contentWidth := width
		// Very narrow windows get horizontal browsing rather than six
		// illegible slivers. The outer grid and its height remain unchanged.
		if width < 780*u {
			contentWidth = max(width, (float32(count-1)+radarExpandRatio)*150*u+float32(count-1)*12*u)
		}
		active := 0
		if state.modeRevealed != "" {
			for i, item := range items {
				key := item.Key
				if key == "" {
					key = item.Title
				}
				if key == state.modeRevealed {
					active = i
					break
				}
			}
		}
		unit := (contentWidth - float32(count-1)*12*u) / (float32(count-1) + radarExpandRatio)
		render := func() {
			x := float32(0)
			for i := 0; i < count; i++ {
				w := unit
				if i == active {
					w *= radarExpandRatio
				}
				item := netease.HomeRecommendation{Title: netease.RadarNames[i]}
				if len(items) > 0 {
					item = items[i]
				}
				a.radarCard(c.Key(item.Title), item, i, i == active, x, w, u, len(items) == 0)
				x += w + 12*u
			}
		}
		if contentWidth > width {
			outer.Clip()
			ui.ScrollHorizontal(c.Key("radar-scroll")).Fill().TrackScroll(&a.homeSections.modeScroll).Children(func() { ui.Box(c).Size(contentWidth, homeRadarHeight*u).Children(render) })
		} else {
			render()
		}
	})
}

func (a *app) radarCard(c *ui.Context, item netease.HomeRecommendation, position int, expanded bool, x, width, u float32, loading bool) {
	kind := netease.RadarKind(item.Title)
	if kind < 0 {
		return
	}
	copy := radarCopies[kind]
	dark := position%2 == 0
	accent := a.homeRadarAccent()
	readable := radarReadable(accent)
	ink, bg, termInk := ui.Hex("#1d1d1f"), ui.Hex("#f5f3ef"), readable
	sub, watermark := ui.Hex("#8a8784"), ui.Hex("#e5dfd5")
	if dark {
		ink, bg, termInk = white, ui.Hex("#222225"), white
		sub, watermark = ui.Hex("#8f8f93"), ui.Hex("#323237")
	}
	card := ui.ButtonBase(c).Absolute().Top(0).Radius(18 * u).AlignItems(ui.Stretch).Justify(ui.Start).Label(item.Title).FocusRing(false)
	reduced := a.motion == motionOff || c.Preferences().ReduceMotion
	animatedX, animatedWidth := x, width
	reveal, ornament, wipe := b2f(expanded), b2f(expanded), b2f(expanded)
	if !reduced {
		geometry := radarGeometryMotion
		animatedX = card.AnimateTo("radar-x", x, geometry)
		animatedWidth = card.AnimateTo("radar-width", width, geometry)
		reveal = card.AnimateTo("radar-reveal", reveal, geometry)
		ornament = card.AnimateTo("radar-ornament", ornament, radarOrnamentMotion)
		wipe = card.AnimateTo("radar-wipe", wipe, radarContentMotion)
	} else {
		// Clear in-flight channels as well when motion is disabled mid-transition.
		card.Jump("radar-x", x)
		card.Jump("radar-width", width)
		card.Jump("radar-reveal", reveal)
		card.Jump("radar-ornament", ornament)
		card.Jump("radar-wipe", wipe)
	}
	card.Left(animatedX).Size(animatedWidth, homeRadarHeight*u).Background(bg)
	key := item.Key
	if key == "" {
		key = item.Title
	}
	if card.FocusVisible() && a.homeSections.modeRevealed != key {
		a.homeSections.modeRevealed = key
		c.Invalidate()
	}
	if card.FocusVisible() {
		a.homeSections.modeKeyboard = key
	}
	a.homeSections.modeBounds[key] = card.Bounds()
	if card.FocusVisible() {
		card.Border(2*u, readable)
	}
	played := false
	card.Children(func() {
		ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).Radius(18 * u).Clip().PassThrough().Children(func() {
			if !loading {
				// Compensate for native fallback metrics and keep the visible ornament
				// subordinate to the copy at the application's card scale.
				symbolTop := float32(-15)
				if kind == 4 {
					// Rubato's glyph has a high visual baseline in Segoe UI Symbol.
					symbolTop = 5
				}
				symbol := ui.Text(c, radarWatermarks[kind]).Absolute().Right((-28+110*ornament)*u).Top(symbolTop*u).Font("Segoe UI Symbol, Noto Music").FontSize(230*u).LineHeight(1).TextColor(watermark).SingleLine().TransformOrigin(1, 0).Scale(1, float32(homeRadarHeight)/232)
				if kind == 5 {
					symbol.Font("Palatino Linotype, Book Antiqua, Georgia").Italic().FontWeight(700)
				}
			}
		})
		if loading {
			shimmer := a.pageShimmer(c)
			shimmer.still = shimmer.still || reduced
			shimmer.base = white.Alpha(.025)
			shimmer.sheen = white.Alpha(.15)
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(18 * u).Draw(func(p *ui.Painter, r ui.Rect) { shimmer.paint(p, r, 18*u) })
			return
		}
		ui.Box(c.Key("loaded-copy")).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(18 * u).Clip().Children(func() {
			compact := animatedWidth < 160*u
			termScale := min((38+26*reveal)/64, max(0, animatedWidth-36*u)/(float32(len(copy.term))*36*u))
			ui.Text(c, copy.term).Absolute().Left(20*u).Top(14*u).Width(320*u).Font("Palatino Linotype, Book Antiqua, Georgia").Italic().FontWeight(700).FontSize(64*u).LineHeight(1).LetterSpacing(-1.28*u).TextColor(termInk).SingleLine().TransformOrigin(0, 0).Scale(termScale, termScale)
			// Keep the heading below the term and above the bottom-anchored playback row.
			ui.Column(c).Absolute().Top((68 + 16*reveal) * u).Left(22 * u).Right(16 * u).Gap(5 * u).Children(func() {
				heading := ui.Row(c).AlignItems(ui.Baseline).Gap(8 * u)
				if compact {
					heading.Column().AlignItems(ui.Stretch).Gap(4 * u)
				}
				heading.Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", position+1)).Font(homeFigureFont).FontSize(11 * u).LetterSpacing(.44 * u).TextColor(sub).Shrink(0).SingleLine()
					// Shape once at a fixed size; animate the visual transform instead
					// of generating a new font/layout cache entry at every frame.
					titleScale := min(float32(1), max(float32(.75), (animatedWidth-38*u)/(64*u)))
					ui.Box(c.Key("title-size")).Size(64*u*titleScale, 20*u*titleScale).Children(func() {
						ui.Text(c, item.Title).Width(64*u).FontSize(16*u).FontWeight(700).TextColor(ink).SingleLine().TransformOrigin(0, 0).Scale(titleScale, titleScale)
					})
				})
				ui.Text(c, copy.description).FontSize(12.5 * u).TextColor(sub).SingleLine()
			})
			if kind == 0 {
				ui.Box(c).Absolute().Top(24*u).Left(animatedWidth-62*u).Size(40*wipe*u, 16*u).Clip().PassThrough().Children(func() {
					ui.Text(c, "06:00").Width(40 * u).Font(homeFigureFont).FontSize(11 * u).TextColor(sub).SingleLine()
				})
			}
			if wipe > 0 && (len(item.Tracks) > 0 || kind == 5) {
				lineWidth := max(0, animatedWidth-106*u)
				ui.Box(c).Absolute().Left(22*u).Bottom(36*u).Size(lineWidth*wipe, 17*u).Clip().PassThrough().Children(func() {
					ui.RichText(c,
						ui.Span{Text: "TODAY", Font: homeFigureFont, Size: 10.5 * u, LetterSpacing: 1.05 * u, Color: sub.Alpha(.8)},
						ui.Span{Text: "￼", ObjectWidth: 12 * u},
					).Width(1200 * u).FontSize(12.5 * u).FontWeight(400).TextColor(sub).SingleLine().Children(func() {
						if kind == 5 {
							ui.Text(c, "点开才知道").TextColor(ink).FontWeight(500)
							return
						}
						for i, track := range item.Tracks[:min(3, len(item.Tracks))] {
							color, weight := sub, 400
							if i == 0 {
								color, weight = ink, 500
							} else {
								ui.RichText(c, ui.Span{Text: "￼", ObjectWidth: 7 * u}, ui.Span{Text: "/", Color: sub.Alpha(.5)}, ui.Span{Text: "￼", ObjectWidth: 7 * u})
							}
							index := i
							song := ui.Text(c.Key(index), track.Name).TextColor(color).FontWeight(weight).Cursor(ui.CursorPointer).Label("雷达歌曲 " + item.Title + " " + track.Name)
							if song.Hovered() {
								hover := readable
								if dark {
									hover = homeOrange
								}
								song.TextColor(hover)
							}
							song.OnClick(func() {
								a.playRecommendationQueue(item, index)
							})
							if song.Clicked() {
								played = true
							}
						}
					})
				})
			}
			fg, playBG := accent, ui.Hex("#1d1d1f")
			if dark {
				fg, playBG = ui.Hex("#1d1d1f"), accent
			}
			play := homeRound(c.Key("play"), iconPlay, "播放 "+item.Title, 44*u, 15.4*u, fg, playBG).
				Absolute().Right(22 * u).Bottom(22 * u).FocusRing(false)
			if play.FocusVisible() {
				a.homeSections.modeKeyboard = key
				if a.homeSections.modeRevealed != key {
					a.homeSections.modeRevealed = key
					c.Invalidate()
				}
				play.Border(2*u, readable)
			}
			a.homePlayFade(c, play, expanded && (card.Hovered() || card.FocusVisible()) || play.FocusVisible())
			if play.Clicked() {
				played = true
				a.openHomeRecommendation(item, true)
			}
		})
	})
	if !loading && !played && card.Clicked() {
		a.openHomeRecommendation(item, false)
	}
}
