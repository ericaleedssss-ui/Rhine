package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type sideWeatherKind uint8

const (
	sideWeatherNone sideWeatherKind = iota
	sideWeatherRain
	sideWeatherCloud
	sideWeatherSun
	sideWeatherSnow
	sideWeatherMoon

	sideWeatherTTL         = 30 * time.Minute
	sideWeatherLocationTTL = 6 * time.Hour
	sideWeatherFirstRetry  = 5 * time.Second
	sideWeatherMaxRetry    = 2 * time.Minute
	sideWeatherLinkCheck   = 15 * time.Second
)

type sideWeatherReport struct {
	kind            sideWeatherKind
	city, condition string
	temperature     int
}

type sideWeatherPlace struct {
	City      string  `json:"name"`
	Region    string  `json:"admin1"`
	Country   string  `json:"country_code"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Station   string  `json:"-"`
}

type sideWeatherState struct {
	city, draft, draftSource string
	location                 sideWeatherPlace
	locationUntil, due       time.Time
	retryDelay               time.Duration
	report                   sideWeatherReport
	cancel                   context.CancelFunc
	generation               uint64
	view                     sideWeatherMotion
	linkAt                   time.Time
	linkOffline              bool
}

// The weather client is independent of NetEase and has no cookie jar or account headers.
var sidebarWeatherClient = &http.Client{
	Timeout:       7 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Platforms may provide a local connectivity hint without sending a probe.
var sideWeatherLinkOffline = func() bool { return false }

func weatherJSON[T any](ctx context.Context, endpoint string, q url.Values) (T, error) {
	var out T
	if len(q) != 0 {
		endpoint += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := sidebarWeatherClient.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, errors.New("weather provider unavailable")
	}
	return out, json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
}

func validWeatherPlace(place sideWeatherPlace) bool {
	return place.City != "" && len(place.Country) == 2 &&
		math.Abs(place.Latitude) <= 90 && math.Abs(place.Longitude) <= 180
}

func weatherGeocode(ctx context.Context, city, country string) (sideWeatherPlace, error) {
	if city == "东京" {
		city, country = "Tokyo", "JP"
	}
	if city == "香港" || city == "澳门" {
		if city == "香港" {
			city, country = "Hong Kong", "HK"
		} else {
			city, country = "Macao", "MO"
		}
	}
	type results struct {
		Places []sideWeatherPlace `json:"results"`
	}
	params := url.Values{"name": {city}, "language": {"zh"}, "count": {"6"}}
	if country != "" {
		params.Set("countryCode", country)
	}
	answer, err := weatherJSON[results](ctx, "https://geocoding-api.open-meteo.com/v1/search", params)
	if err != nil {
		return sideWeatherPlace{}, err
	}
	for _, place := range answer.Places {
		if validWeatherPlace(place) {
			if city == "Tokyo" && country == "JP" {
				place.City = "东京"
			}
			return place, nil
		}
	}
	return sideWeatherPlace{}, errors.New("weather city was not found")
}

func weatherIPPlace(ctx context.Context) (sideWeatherPlace, error) {
	type location struct {
		Success   bool    `json:"success"`
		City      string  `json:"city"`
		Region    string  `json:"region"`
		Country   string  `json:"country_code"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	}
	q := url.Values{"fields": {"success,city,region,country_code,latitude,longitude"}}
	ip, err := weatherJSON[location](ctx, "https://ipwho.is/", q)
	if err != nil {
		return sideWeatherPlace{}, err
	}
	place := sideWeatherPlace{City: ip.City, Region: ip.Region, Country: ip.Country, Latitude: ip.Latitude, Longitude: ip.Longitude}
	if !ip.Success || !validWeatherPlace(place) {
		return sideWeatherPlace{}, errors.New("weather city could not be located")
	}
	if place.Country == "CN" {
		if localized, err := weatherGeocode(ctx, ip.City+","+ip.Region, "CN"); err == nil {
			place.City, place.Region = localized.City, localized.Region
		} else if localized, err := weatherGeocode(ctx, ip.City, "CN"); err == nil &&
			math.Hypot(localized.Latitude-ip.Latitude, localized.Longitude-ip.Longitude) < 1 {
			place.City, place.Region = localized.City, localized.Region
		}
	}
	return place, nil
}

func domesticSideWeather(country string) bool {
	return country == "CN" || country == "HK" || country == "MO" || country == "TW"
}

func weatherName(s string) string {
	s = strings.TrimSpace(s)
	for _, suffix := range []string{"特别行政区", "壮族自治区", "回族自治区", "维吾尔自治区", "自治区", "市", "省", "县", "区"} {
		if strings.HasSuffix(s, suffix) {
			return strings.TrimSuffix(s, suffix)
		}
	}
	return s
}

var weatherRegions = strings.Fields("北京 天津 河北 山西 内蒙古 辽宁 吉林 黑龙江 上海 江苏 浙江 安徽 福建 江西 山东 河南 湖北 湖南 广东 广西 海南 重庆 四川 贵州 云南 西藏 陕西 甘肃 青海 宁夏 新疆 香港 澳门 台湾")

func weatherProvinceOnly(query string) bool {
	name := weatherName(query)
	switch name {
	case "北京", "天津", "上海", "重庆", "香港", "澳门":
		return false
	default:
		return slices.Contains(weatherRegions, name)
	}
}

func weatherCityInputNotice(query string) string {
	if weatherProvinceOnly(query) {
		return "请加上具体城市或区县，例如「福州，福建省」。"
	}
	city, region := nmcCityQuery(query)
	if city == "" && region != "" {
		return "请在省份前填写具体城市或区县。"
	}
	if _, ambiguous := nmcDirectoryPlace(city, region); ambiguous {
		return "有同名气象站，请加上省份，例如「通州，北京市」。"
	}
	return ""
}

func weatherManualPlace(ctx context.Context, query string) (sideWeatherPlace, error) {
	if notice := weatherCityInputNotice(query); notice != "" {
		return sideWeatherPlace{}, errors.New(notice)
	}
	city, region := nmcCityQuery(query)
	if place, _ := nmcDirectoryPlace(city, region); place.Station != "" {
		return place, nil
	}
	if region != "" {
		// The live NMC directory may have counties absent from geocoding.
		return sideWeatherPlace{City: city, Region: region, Country: "CN"}, nil
	}
	return weatherGeocode(ctx, strings.ReplaceAll(query, "，", ","), "")
}

const sideNMC = "https://www.nmc.cn"

func weatherStation(ctx context.Context, place sideWeatherPlace) (sideWeatherPlace, error) {
	type province struct{ Code, Name string }
	type station struct{ Code, City string }
	if place.Country != "CN" {
		place.Region = map[string]string{"HK": "香港", "MO": "澳门", "TW": "台湾"}[place.Country]
	}
	region, city := weatherName(place.Region), weatherName(place.City)
	if !slices.Contains(weatherRegions, region) {
		region = city
	}
	if match, ambiguous := nmcDirectoryPlace(strings.TrimSpace(place.City), region); ambiguous {
		return place, errors.New("multiple NMC stations match the selected city")
	} else if match.Station != "" {
		place.City, place.Station = match.City, match.Station
		return place, nil
	}
	provinces, err := weatherJSON[[]province](ctx, sideNMC+"/rest/province", nil)
	if err != nil {
		return place, err
	}
	for _, p := range provinces {
		name := weatherName(p.Name)
		if name != region || len(p.Code) != 3 {
			continue
		}
		list, err := weatherJSON[[]station](ctx, sideNMC+"/rest/province/"+url.PathEscape(p.Code), nil)
		if err != nil {
			return place, err
		}
		var candidates []sideWeatherPlace
		for _, s := range list {
			if s.Code != "" && weatherName(s.City) == city {
				candidates = append(candidates, sideWeatherPlace{City: strings.TrimSpace(s.City), Station: s.Code})
			}
		}
		if match, _ := nmcStationPlace(strings.TrimSpace(place.City), "", candidates); match.Station != "" {
			place.City, place.Station = match.City, match.Station
			return place, nil
		}
	}
	return place, errors.New("no NMC station for weather city")
}

func nmcSideWeather(ctx context.Context, place sideWeatherPlace, now time.Time) (sideWeatherReport, error) {
	type station struct{ Code, City string }
	type period struct{ Weather struct{ Info string } }
	type daily struct {
		Date       string
		Day, Night period
	}
	type nmcResponse struct {
		Code int
		Data struct {
			Real struct {
				Station station
				Weather struct {
					Info        string
					Temperature json.Number
				}
				Publish string                           `json:"publish_time"`
				Sun     struct{ Sunrise, Sunset string } `json:"sunriseSunset"`
			}
			Predict struct{ Detail []daily }
		}
	}
	q := url.Values{"stationid": {place.Station}}
	reply, err := weatherJSON[nmcResponse](ctx, sideNMC+"/rest/weather", q)
	if err != nil {
		return sideWeatherReport{}, err
	}
	real := reply.Data.Real
	local := now.In(time.FixedZone("CST", 8*3600))
	parseTime := func(s string) time.Time {
		t, _ := time.ParseInLocation("2006-01-02 15:04", s, local.Location())
		return t
	}
	published := parseTime(real.Publish)
	temp, tempErr := real.Weather.Temperature.Float64()
	if reply.Code != 0 || real.Station.Code != place.Station || weatherName(real.Station.City) != weatherName(place.City) ||
		tempErr != nil || temp < -100 || temp > 70 || published.IsZero() || now.Sub(published) > 6*time.Hour || published.Sub(now) > 5*time.Minute {
		return sideWeatherReport{}, errors.New("invalid NMC observation")
	}
	dawn, dusk := parseTime(real.Sun.Sunrise), parseTime(real.Sun.Sunset)
	beforeDawn := local.Hour() < 6
	daylight := !beforeDawn && local.Hour() < 18
	if !dawn.IsZero() && !dusk.IsZero() && dawn.Day() == local.Day() {
		beforeDawn = now.Before(dawn)
		daylight = !beforeDawn && now.Before(dusk)
	}
	condition := real.Weather.Info
	if !validNMCCondition(condition) {
		date := local
		if beforeDawn {
			date = date.AddDate(0, 0, -1)
		}
		for _, period := range reply.Data.Predict.Detail {
			if period.Date != date.Format(time.DateOnly) {
				continue
			}
			condition = period.Night.Weather.Info
			if daylight {
				condition = period.Day.Weather.Info
			}
			break
		}
	}
	if !validNMCCondition(condition) {
		return sideWeatherReport{}, errors.New("NMC condition unavailable")
	}
	kind := sideWeatherCloud
	switch {
	case strings.ContainsAny(condition, "雾霾沙尘"):
	case strings.Contains(condition, "雪"):
		kind = sideWeatherSnow
	case strings.ContainsAny(condition, "雨雷"):
		kind = sideWeatherRain
	case strings.Contains(condition, "晴") && !strings.ContainsAny(condition, "云阴"):
		kind = sideWeatherSun
		if !daylight {
			kind, condition = sideWeatherMoon, "晴夜"
		}
	}
	return sideWeatherReport{kind: kind, city: place.City, condition: condition, temperature: int(math.Round(temp))}, nil
}

func validNMCCondition(s string) bool { return s != "" && s != "-" && s != "9999" }

func sideWMOCodes(code int, day bool) (sideWeatherKind, string) {
	switch code {
	case 0:
		if !day {
			return sideWeatherMoon, "晴夜"
		}
		return sideWeatherSun, "晴"
	case 1, 2:
		return sideWeatherCloud, "多云"
	case 3:
		return sideWeatherCloud, "阴"
	case 45, 48:
		return sideWeatherCloud, "雾"
	case 51, 53, 55, 56, 57:
		return sideWeatherRain, "毛毛雨"
	case 61:
		return sideWeatherRain, "小雨"
	case 63:
		return sideWeatherRain, "中雨"
	case 65:
		return sideWeatherRain, "大雨"
	case 66, 67:
		return sideWeatherRain, "冻雨"
	case 71, 77:
		return sideWeatherSnow, "小雪"
	case 73:
		return sideWeatherSnow, "中雪"
	case 75:
		return sideWeatherSnow, "大雪"
	case 80, 81, 82:
		return sideWeatherRain, "阵雨"
	case 85, 86:
		return sideWeatherSnow, "阵雪"
	case 95, 96, 99:
		return sideWeatherRain, "雷阵雨"
	}
	return sideWeatherNone, ""
}

func openMeteoSideWeather(ctx context.Context, place sideWeatherPlace) (sideWeatherReport, error) {
	type response struct {
		Current struct {
			Temperature *float64 `json:"temperature_2m"`
			Code        *int     `json:"weather_code"`
			Day         *int     `json:"is_day"`
		}
	}
	params := url.Values{
		"latitude":      {strconv.FormatFloat(place.Latitude, 'f', 3, 64)},
		"longitude":     {strconv.FormatFloat(place.Longitude, 'f', 3, 64)},
		"current":       {"temperature_2m,weather_code,is_day"},
		"timezone":      {"auto"},
		"forecast_days": {"1"},
	}
	answer, err := weatherJSON[response](ctx, "https://api.open-meteo.com/v1/forecast", params)
	if err != nil {
		return sideWeatherReport{}, err
	}
	c := answer.Current
	if c.Temperature == nil || *c.Temperature < -100 || *c.Temperature > 70 || c.Code == nil || c.Day == nil {
		return sideWeatherReport{}, errors.New("invalid Open-Meteo observation")
	}
	kind, condition := sideWMOCodes(*c.Code, *c.Day == 1)
	if kind == sideWeatherNone {
		return sideWeatherReport{}, errors.New("unknown Open-Meteo weather code")
	}
	return sideWeatherReport{kind: kind, city: place.City, condition: condition, temperature: int(math.Round(*c.Temperature))}, nil
}

func fetchSideWeather(ctx context.Context, city string, place sideWeatherPlace, now time.Time) (sideWeatherPlace, sideWeatherReport, error) {
	var err error
	if place.City == "" {
		if city == "" {
			place, err = weatherIPPlace(ctx)
		} else {
			place, err = weatherManualPlace(ctx, city)
		}
		if err != nil {
			return place, sideWeatherReport{}, err
		}
	}
	if domesticSideWeather(place.Country) {
		if place.Station == "" {
			place, err = weatherStation(ctx, place)
			if err != nil {
				return place, sideWeatherReport{}, err
			}
		}
		report, err := nmcSideWeather(ctx, place, now)
		return place, report, err
	}
	report, err := openMeteoSideWeather(ctx, place)
	return place, report, err
}

func (s *sideWeatherState) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.generation++
	}
}

type sideWeatherRequest struct {
	ctx        context.Context
	cancel     context.CancelFunc
	generation uint64
	city       string
	place      sideWeatherPlace
}

func (s *sideWeatherState) request(now time.Time, city string, enabled, expanded bool) *sideWeatherRequest {
	if city != s.city {
		s.stop()
		s.city, s.location, s.report = city, sideWeatherPlace{}, sideWeatherReport{}
		s.due, s.locationUntil = time.Time{}, time.Time{}
		s.retryDelay = 0
	}
	if !enabled {
		s.stop()
		return nil
	}
	if !expanded || s.linkOffline || now.Before(s.due) || s.cancel != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	s.cancel = cancel
	s.generation++
	place := s.location
	if !now.Before(s.locationUntil) {
		place = sideWeatherPlace{}
	}
	return &sideWeatherRequest{ctx: ctx, cancel: cancel, generation: s.generation, city: city, place: place}
}

func (s *sideWeatherState) answered(now time.Time, req *sideWeatherRequest, location sideWeatherPlace, report sideWeatherReport, err error) {
	if req.generation != s.generation {
		return
	}
	s.cancel = nil
	if location.City != "" {
		s.location = location
		if req.place.City == "" {
			s.locationUntil = now.Add(sideWeatherLocationTTL)
		}
	}
	wait := sideWeatherTTL
	if err != nil {
		s.retryDelay = min(sideWeatherMaxRetry, max(sideWeatherFirstRetry, 2*s.retryDelay))
		report, wait = sideWeatherReport{}, s.retryDelay
	} else {
		s.retryDelay = 0
	}
	s.report, s.due = report, now.Add(wait)
}

func (s *settings) sideWeatherTarget() (city string, enabled bool) {
	if s.SidebarWeatherAutoIP {
		return "", s.SidebarWeather
	}
	city = strings.TrimSpace(s.SidebarWeatherCity)
	return city, s.SidebarWeather && city != ""
}

func (a *app) sideWeatherRefresh(c *ui.Context, expanded bool) sideWeatherReport {
	s := &a.collectionSide.weather
	city, enabled := a.settings.sideWeatherTarget()
	now := c.Now()
	live := enabled && expanded && a.win != nil
	if live {
		if !now.Before(s.linkAt) {
			s.linkOffline = sideWeatherLinkOffline()
			s.linkAt = now.Add(sideWeatherLinkCheck)
		}
		c.After(s.linkAt.Sub(now))
		if s.linkOffline {
			s.stop()
		} else if now.Before(s.due) {
			c.After(s.due.Sub(now))
		}
	} else {
		s.linkAt = time.Time{}
	}
	if req := s.request(now, city, enabled, live); req != nil {
		go func() {
			defer req.cancel()
			loc, report, err := fetchSideWeather(req.ctx, req.city, req.place, now)
			mygo.RunOnMain(func() {
				if city, enabled := a.settings.sideWeatherTarget(); !enabled || city != req.city {
					return
				}
				s.answered(time.Now(), req, loc, report, err)
				a.redraw()
			})
		}()
	}
	if !enabled || s.linkOffline {
		return sideWeatherReport{}
	}
	return s.report
}
