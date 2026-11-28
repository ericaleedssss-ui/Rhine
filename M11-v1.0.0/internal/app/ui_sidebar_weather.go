package app

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/mozillazg/go-pinyin"
)

const (
	sideWeatherFaceLeft     = 73
	sideWeatherFaceHeight   = sideFoot - 1
	sideWeatherReadoutRight = 18
	sideWeatherTempFont     = "Rhine Radar Serif, Georgia"
	sideFooterMono          = "JetBrains Mono, Consolas"
	sideWeatherCrossfade    = 900 * time.Millisecond
	sideWeatherRollIn       = 550 * time.Millisecond
	sideWeatherRollOut      = 350 * time.Millisecond
)

type sideWeatherPalette [sideWeatherMoon + 1]float32

type sideWeatherMotion struct {
	target   sideWeatherKind
	tintFrom sideWeatherPalette
	tintAt   time.Time
	ticket   sideWeatherTicket
}

type sideWeatherPose struct {
	report sideWeatherReport
	tints  sideWeatherPalette
}

func (m *sideWeatherMotion) palette(now time.Time) (sideWeatherPalette, bool) {
	duration := 800 * time.Millisecond
	if m.target == sideWeatherNone {
		duration = 200 * time.Millisecond
	}
	k := sideFraction(now.Sub(m.tintAt), 0, duration)
	var out sideWeatherPalette
	moving := false
	for i := 1; i < len(out); i++ {
		target := b2f(sideWeatherKind(i) == m.target)
		out[i] = lerp(m.tintFrom[i], target, k)
		moving = moving || (m.tintFrom[i] != target && k < 1)
	}
	return out, moving
}

func (m *sideWeatherMotion) update(now time.Time, report sideWeatherReport, expanded, reduced bool) (sideWeatherPose, bool) {
	target := sideWeatherNone
	if expanded {
		target = report.kind
	}
	if m.target != target {
		m.tintFrom, _ = m.palette(now)
		m.tintAt = now
		m.target = target
	}
	if reduced {
		m.tintAt = time.Time{}
	}
	tints, moving := m.palette(now)
	return sideWeatherPose{report: report, tints: tints}, moving
}

type sideWeatherTintPair struct{ a, b ui.Color }

var sideWeatherTints = [...]sideWeatherTintPair{
	sideWeatherRain:  {ui.RGB(140, 160, 190), ui.RGB(105, 112, 135)},
	sideWeatherCloud: {ui.RGB(190, 190, 200), ui.RGB(130, 130, 140)},
	sideWeatherSun:   {ui.RGB(240, 190, 140), ui.RGB(230, 160, 150)},
	sideWeatherSnow:  {ui.RGB(200, 210, 230), ui.RGB(150, 160, 180)},
	sideWeatherMoon:  {ui.RGB(120, 120, 160), ui.RGB(80, 80, 110)},
}

func sideWeatherGlass(c *ui.Context, wx sideWeatherPose) {
	for kind, weight := range wx.tints {
		if weight <= 0 {
			continue
		}
		pair := sideWeatherTints[kind]
		// Keep the tint subtle across the whole rail, with more color near the weather readout.
		ui.Box(c.Key(kind)).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().
			Gradient(pair.a.Alpha(.025*weight), pair.b.Alpha(.065*weight), 180)
	}
}

type sideWeatherTicket struct {
	report, previous        sideWeatherReport
	place                   sideWeatherPlace
	locality                string
	sceneFrom               sideWeatherPalette
	sceneChange, rollChange time.Time
	sceneStart              time.Time
	sceneElapsed            time.Duration
}

func (s *sideWeatherTicket) sceneWeights(now time.Time) (sideWeatherPalette, bool) {
	var weights sideWeatherPalette
	k := sideFooterEase(sideFraction(now.Sub(s.sceneChange), 0, sideWeatherCrossfade))
	for i := 1; i < len(weights); i++ {
		weights[i] = lerp(s.sceneFrom[i], b2f(sideWeatherKind(i) == s.report.kind), k)
	}
	return weights, k < 1
}

func (s *sideWeatherTicket) update(now time.Time, report sideWeatherReport, place sideWeatherPlace, expanded, animate, reduced bool) {
	if animate && s.sceneStart.IsZero() {
		s.sceneStart = now
	} else if !animate && !s.sceneStart.IsZero() {
		s.sceneElapsed += now.Sub(s.sceneStart)
		s.sceneStart = time.Time{}
	}
	if reduced {
		s.sceneElapsed = 0
		s.sceneChange, s.rollChange = time.Time{}, time.Time{}
	}
	if !expanded {
		return
	}
	if report.kind == sideWeatherNone {
		*s = sideWeatherTicket{}
		return
	}
	if s.report.kind != report.kind {
		s.sceneFrom, _ = s.sceneWeights(now)
		s.sceneChange = time.Time{}
		if !reduced && s.report.kind != sideWeatherNone {
			s.sceneChange = now
		}
	}
	if s.report.condition != report.condition || s.report.temperature != report.temperature {
		s.previous, s.rollChange = s.report, time.Time{}
		if !reduced && s.report.kind != sideWeatherNone {
			s.rollChange = now
		}
	}
	if s.report.city != report.city || s.place != place {
		s.locality = sideWeatherLocality(report.city, place)
	}
	s.report, s.place = report, place
}

var sideWeatherRegionCodes = map[string]string{
	"北京": "BJ", "天津": "TJ", "河北": "HE", "山西": "SX", "内蒙古": "NM",
	"辽宁": "LN", "吉林": "JL", "黑龙江": "HL", "上海": "SH", "江苏": "JS",
	"浙江": "ZJ", "安徽": "AH", "福建": "FJ", "江西": "JX", "山东": "SD",
	"河南": "HA", "湖北": "HB", "湖南": "HN", "广东": "GD", "广西": "GX",
	"海南": "HI", "重庆": "CQ", "四川": "SC", "贵州": "GZ", "云南": "YN",
	"西藏": "XZ", "陕西": "SN", "甘肃": "GS", "青海": "QH", "宁夏": "NX", "新疆": "XJ",
}

// Place names whose spelling differs from their default character readings.
var sideWeatherCitySpellings = map[string]string{
	"重庆": "Chongqing", "厦门": "Xiamen", "六安": "Lu'an", "丽水": "Lishui",
	"乐山": "Leshan", "乐清": "Yueqing", "亳州": "Bozhou", "蚌埠": "Bengbu",
	"香港": "Hong Kong", "澳门": "Macao", "台北": "Taipei", "臺北": "Taipei",
	"东京": "Tokyo",
}

func sideWeatherLocality(city string, place sideWeatherPlace) string {
	country := strings.ToUpper(strings.TrimSpace(place.Country))
	code := country
	if country == "CN" {
		if region := sideWeatherRegionCodes[weatherName(place.Region)]; region != "" {
			code = region
		}
	}
	city = weatherName(city)
	spelling := sideWeatherCitySpellings[city]
	if spelling == "" && strings.ContainsFunc(city, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		if domesticSideWeather(country) {
			args := pinyin.NewArgs()
			args.Separator = ""
			args.Fallback = func(r rune, _ pinyin.Args) []string { return []string{string(r)} }
			spelling = pinyin.Slug(city, args)
		}
	} else if spelling == "" {
		spelling = city
	}
	if spelling == "" || strings.EqualFold(spelling, code) {
		return code
	}
	if code == "" {
		return strings.ToUpper(spelling)
	}
	return strings.ToUpper(spelling) + " · " + code
}

func sideWeatherEnglish(condition string) string {
	switch {
	case condition == "晴":
		return "CLEAR"
	case condition == "晴夜":
		return "CLEAR NIGHT"
	case condition == "多云":
		return "CLOUDY"
	case condition == "阴":
		return "OVERCAST"
	case condition == "雾":
		return "FOG"
	case condition == "霾":
		return "HAZE"
	case strings.Contains(condition, "雷"):
		return "THUNDER"
	case condition == "小雪":
		return "LIGHT SNOW"
	case strings.Contains(condition, "雪"):
		return "SNOW"
	case strings.Contains(condition, "雨"):
		return "RAIN"
	default:
		return "WEATHER"
	}
}

func (a *app) sideWeatherFooter(c *ui.Context, footer ui.Element, m sideMetrics, report sideWeatherReport, expanded bool, ink, muted ui.Color) {
	now := c.Now()
	target := b2f(expanded)
	reveal := sideFooterTween(footer, "face-clip", target, m.reduce, ui.Animation{Duration: 500 * time.Millisecond, Ease: sideTicketEase})
	alpha := sideFooterTween(footer, "face-alpha", target, m.reduce, ui.Animation{Duration: 300 * time.Millisecond, Ease: sideFooterEase})
	var opacity, shift [3]float32
	for i, key := range [...]string{"city", "readout", "date"} {
		delay := time.Duration(0)
		if expanded {
			delay = 120*time.Millisecond + time.Duration(i)*45*time.Millisecond
		}
		opacity[i] = sideFooterTween(footer, key+"-alpha", target, m.reduce,
			ui.Animation{Duration: 300 * time.Millisecond, Delay: delay, Ease: sideFooterEase})
		entry := sideFooterTween(footer, key+"-shift", target, m.reduce,
			ui.Animation{Duration: 450 * time.Millisecond, Delay: delay, Ease: sideTicketEase})
		shift[i] = -6 * (1 - entry)
	}
	state := &a.collectionSide.weather.view.ticket
	animate := expanded && report.kind != sideWeatherNone && !m.reduce
	state.update(now, report, a.collectionSide.weather.location, expanded, animate, m.reduce)
	if alpha <= 0 || reveal <= 0 || state.report.kind == sideWeatherNone {
		return
	}

	weights, crossfading := state.sceneWeights(now)
	age := now.Sub(state.rollChange)
	out := sideTicketEase(sideFraction(age, 0, sideWeatherRollOut))
	in := sideTicketEase(sideFraction(age, 0, sideWeatherRollIn))
	if expanded && (crossfading || in < 1) {
		c.AnimationFrame()
	}
	current, previous, locality := state.report, state.previous, state.locality
	subtle := ui.Hex("#4A4B53").Alpha(.9)
	if a.pal.dark {
		subtle = ink.Alpha(.70)
	}
	readoutInk := ink.Alpha(.86)
	width := m.wide - sideWeatherFaceLeft
	ui.Box(c.Key("weather-face")).Absolute().Left(sideWeatherFaceLeft).Top(1).Size(width*reveal, sideWeatherFaceHeight).
		Clip().PassThrough().Opacity(alpha).Children(func() {
		ui.Box(c.Key("weather-sheet")).Absolute().Left(0).Top(0).Size(width, sideWeatherFaceHeight).PassThrough().Children(func() {
			sideWeatherArtwork(c, width, weights, ink.Alpha(.76), state.sceneStart, state.sceneElapsed)
			ui.Row(c.Key("weather-city")).Absolute().Right(sideWeatherReadoutRight).Top(11).
				MaxWidth(width-2*sideWeatherReadoutRight).AlignItems(ui.Baseline).Gap(6).PassThrough().
				Opacity(opacity[0]).Translate(shift[0], 0).Children(func() {
				ui.Text(c, current.city).Font(m.font).FontSize(12).FontWeight(600).LetterSpacing(.48).
					TextColor(readoutInk).MinWidth(0).Shrink(1).SingleLine().PassThrough()
				if locality != "" {
					ui.Text(c, locality).Font(sideFooterMono).FontSize(7).LineHeight(1).FontWeight(600).
						LetterSpacing(1.26).TextColor(muted).MinWidth(0).SingleLine().PassThrough()
				}
			})
			ui.Row(c.Key("weather-readout")).Absolute().Right(sideWeatherReadoutRight).Top(25).
				Height(34).AlignItems(ui.End).PassThrough().Opacity(opacity[1]).Translate(shift[1], 0).Children(func() {
				condition := ui.Span{Text: current.condition, Font: m.font, Size: 13, Weight: 600}
				roll := weatherRoll(c, "condition", condition, previous.condition, subtle, 16, 0, -.5, out, in)
				roll.Margin(0, 9, 5, 0)
				number := ui.Span{Text: strconv.Itoa(current.temperature), Font: sideWeatherTempFont, Size: 36, Weight: 400, Italic: true, LetterSpacing: -1.08}
				// MyGo and CSS place the ink differently inside the same Bodoni line box.
				roll = weatherRoll(c, "temperature", number, strconv.Itoa(previous.temperature), readoutInk, 34, 5, -4.5, out, in)
				roll.Margin(0, -3, 0, 0)
				ui.Text(c.Key("weather-degree"), "°").AlignSelf(ui.Start).Margin(.5, 0, 0, 1).
					Font(m.font).FontSize(14).LineHeight(1).FontWeight(300).TextColor(readoutInk).SingleLine().PassThrough()
			})
			date := sideWeatherEnglish(current.condition) + " · " + strings.ToUpper(now.Format("01.02 Mon"))
			ui.Text(c.Key("weather-date"), date).Absolute().Right(sideWeatherReadoutRight).Bottom(10).
				Font(sideFooterMono).FontSize(7).LineHeight(1).FontWeight(600).LetterSpacing(1.26).
				TextColor(muted).SingleLine().PassThrough().Opacity(opacity[2]).Translate(shift[2], 0)
		})
	})
}

func weatherRoll(c *ui.Context, key string, span ui.Span, previous string, ink ui.Color, height, pad, top, out, in float32) ui.Element {
	width, _ := c.MeasureText(0, span)
	box := ui.Box(c.Key(key)).Size(width+pad, height).Clip().Shrink(0).PassThrough()
	box.Children(func() {
		draw := func(key string, text string, alpha, y float32) {
			label := ui.Text(c.Key(key), text).Absolute().Top(top).Left(0).Right(0).
				Font(span.Font).FontSize(span.Size).FontWeight(span.Weight).FontFeatures("tnum").
				LineHeight(1).LetterSpacing(span.LetterSpacing).SingleLine().TextColor(ink).
				Opacity(alpha).Translate(0, y).PassThrough()
			if span.Italic {
				label.Italic()
			}
		}
		if span.Text != previous && in < 1 {
			lineHeight := max(height, span.Size)
			if out < 1 {
				draw("old", previous, 1-out, -.70*lineHeight*out)
			}
			draw("new", span.Text, in, lineHeight*(1-in))
		} else {
			draw("new", span.Text, 1, 0)
		}
	})
	return box
}
