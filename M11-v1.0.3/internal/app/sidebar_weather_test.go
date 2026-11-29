package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type weatherTestTransport func(*http.Request) (*http.Response, error)

func (f weatherTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// 三明 previously resolved to a village in Sichuan. Known domestic cities should query only their NMC station.
func TestSidebarWeatherProviders(t *testing.T) {
	previous := sidebarWeatherClient
	defer func() { sidebarWeatherClient = previous }()
	at := time.Date(2026, 11, 28, 3, 55, 0, 0, time.FixedZone("CST", 8*3600))
	var visited []string
	sidebarWeatherClient = &http.Client{Transport: weatherTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("a weather request sent account credentials")
		}
		path := r.URL.Host + r.URL.Path
		visited = append(visited, path)
		var body string
		switch path {
		case "ipwho.is/":
			body = `{"success":true,"city":"Paris","region":"Île-de-France","country_code":"FR","latitude":48.8,"longitude":2.3}`
		case "geocoding-api.open-meteo.com/v1/search":
			if r.URL.Query().Get("name") != "Tokyo" || r.URL.Query().Get("countryCode") != "JP" {
				t.Fatalf("unrecognized weather search: %s", r.URL.Query().Get("name"))
			}
			body = `{"results":[{"name":"Tokyo","country_code":"JP","latitude":35.6895,"longitude":139.6917}]}`
		case "www.nmc.cn/rest/province":
			body = `[{"code":"AFJ","name":"福建省"}]`
		case "www.nmc.cn/rest/province/AFJ":
			body = `[{"code":"testStation","city":"测试新站"}]`
		case "www.nmc.cn/rest/weather":
			id := r.URL.Query().Get("stationid")
			city := map[string]string{
				"CZiRH": "三明", "djeOy": "福州", "mvsaF": "闽侯", "testStation": "测试新站",
				"UXDVf": "通州", "EvnXS": "通州", "oWYwK": "承德", "WYnNt": "承德县",
			}[id]
			if city == "" {
				t.Fatal("weather used the wrong NMC station")
			}
			body = fmt.Sprintf(`{"code":0,"data":{
				"real":{"station":{"code":%q,"city":%q},"publish_time":"2026-11-28 03:45",
					"weather":{"temperature":"15.1","info":"-"},"sunriseSunset":{"sunrise":"2026-11-28 06:30","sunset":"2026-11-28 17:10"}},
				"predict":{"detail":[{"date":"2026-11-27","day":{"weather":{"info":"9999","temperature":"9999"}},"night":{"weather":{"info":"晴","temperature":"13"}}},
					{"date":"2026-11-28","day":{"weather":{"info":"晴","temperature":"25"}}}]}
			}}`, id, city)
		case "api.open-meteo.com/v1/forecast":
			if lat := r.URL.Query().Get("latitude"); lat != "48.800" && lat != "35.690" {
				t.Fatal("weather didn't use the selected city's coordinates")
			}
			body = `{"current":{"temperature_2m":9.1,"weather_code":63,"is_day":1}}`
		default:
			t.Fatalf("unexpected weather request: %s", path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	direct := []string{"www.nmc.cn/rest/weather"}
	for _, tc := range []struct {
		input, city, station string
		route                []string
	}{
		{"三明", "三明", "CZiRH", direct},
		{"三明市", "三明", "CZiRH", direct},
		{"三明，福建省", "三明", "CZiRH", direct},
		{"福州市", "福州", "djeOy", direct},
		{"福州", "福州", "djeOy", direct},
		{"闽侯县，福建省", "闽侯", "mvsaF", direct},
		{"闽侯县, 福建", "闽侯", "mvsaF", direct},
		{"通州，北京市", "通州", "UXDVf", direct},
		{"通州，江苏省", "通州", "EvnXS", direct},
		{"承德市", "承德", "oWYwK", direct},
		{"承德县", "承德县", "WYnNt", direct},
		{"测试新站，福建省", "测试新站", "testStation", []string{"www.nmc.cn/rest/province", "www.nmc.cn/rest/province/AFJ", "www.nmc.cn/rest/weather"}},
	} {
		visited = nil
		place, report, err := fetchSideWeather(context.Background(), tc.input, sideWeatherPlace{}, at)
		want := sideWeatherReport{sideWeatherMoon, tc.city, "晴夜", 15}
		if err != nil || report != want || place.Station != tc.station || !reflect.DeepEqual(visited, tc.route) {
			t.Fatalf("%q weather = %+v, station %q, route %v, err %v", tc.input, report, place.Station, visited, err)
		}
	}
	visited = nil
	for _, query := range []string{"福建省", "通州"} {
		if _, _, err := fetchSideWeather(context.Background(), query, sideWeatherPlace{}, at); err == nil || len(visited) != 0 {
			t.Fatalf("incomplete city query %q used route %v, err %v", query, visited, err)
		}
	}
	_, report, err := fetchSideWeather(context.Background(), "", sideWeatherPlace{}, at)
	wantInternational := sideWeatherReport{sideWeatherRain, "Paris", "中雨", 9}
	if err != nil || report != wantInternational || !reflect.DeepEqual(visited, []string{"ipwho.is/", "api.open-meteo.com/v1/forecast"}) {
		t.Fatalf("automatic weather = %+v, route %v, err %v", report, visited, err)
	}
	visited = nil
	_, report, err = fetchSideWeather(context.Background(), "东京", sideWeatherPlace{}, at)
	if err != nil || report.city != "东京" || !reflect.DeepEqual(visited, []string{"geocoding-api.open-meteo.com/v1/search", "api.open-meteo.com/v1/forecast"}) {
		t.Fatalf("overseas city weather = %+v, route %v, err %v", report, visited, err)
	}
}

// A temporary failure should retry within seconds, then back off if the provider stays down.
func TestSidebarWeatherRetryBackoff(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	var state sideWeatherState
	req := state.request(now, "三明", true, true)
	for _, delay := range []time.Duration{5, 10, 20, 40, 80, 120, 120} {
		state.answered(now, req, sideWeatherPlace{}, sideWeatherReport{}, errors.New("temporary provider failure"))
		req.cancel()
		now = now.Add(delay * time.Second)
		if state.request(now.Add(-time.Millisecond), "三明", true, true) != nil {
			t.Fatalf("retried before the %ds delay", delay)
		}
		req = state.request(now, "三明", true, true)
		if req == nil {
			t.Fatalf("did not retry after %ds", delay)
		}
	}
	req = state.request(now, "福州", true, true)
	if req == nil || req.city != "福州" || state.retryDelay != 0 {
		t.Fatal("changing city retained the previous city's retry state")
	}
	req.cancel()
}

// Disabled weather and collapsed rails launch no work, and stale replies cannot replace a manual city.
func TestSidebarWeatherRequestLifecycle(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	var state sideWeatherState
	if state.request(now, "", false, true) != nil || state.request(now, "", true, false) != nil {
		t.Fatal("the rail tried weather or location without being enabled and expanded")
	}
	old := state.request(now, "", true, true)
	if old == nil {
		t.Fatal("didn't start location after opt-in")
	}
	req := state.request(now, "东京", true, true)
	if req == nil || !errors.Is(old.ctx.Err(), context.Canceled) || req.city != "东京" {
		t.Fatal("changing the city did not cancel automatic location")
	}
	state.answered(now, old, sideWeatherPlace{City: "Paris"}, sideWeatherReport{kind: sideWeatherCloud}, nil)
	if state.location.City != "" || state.report.kind != sideWeatherNone {
		t.Fatal("a stale location overwrote a manual city")
	}
	place := sideWeatherPlace{City: "东京", Country: "JP"}
	state.answered(now, req, place, sideWeatherReport{kind: sideWeatherSun}, nil)
	req.cancel()
	if state.request(now.Add(29*time.Minute), "东京", true, true) != nil {
		t.Fatal("weather refreshed before 30 minutes")
	}
	req = state.request(now.Add(30*time.Minute), "东京", true, true)
	if req == nil || req.place != place {
		t.Fatal("refresh didn't reuse its cached city")
	}
	state.answered(now.Add(30*time.Minute), req, place, sideWeatherReport{}, errors.New("offline"))
	req.cancel()
	if state.report.kind != sideWeatherNone || state.locationUntil != now.Add(6*time.Hour) {
		t.Fatal("failure should hide weather but keep the city until its six-hour expiry")
	}
	req = state.request(now.Add(6*time.Hour), "东京", true, true)
	if req == nil || req.place != (sideWeatherPlace{}) {
		t.Fatal("expired location was reused")
	}
	state.request(now.Add(6*time.Hour), "东京", false, true)
	if !errors.Is(req.ctx.Err(), context.Canceled) {
		t.Fatal("turning weather off didn't cancel its request")
	}
}

// The weather settings reject incomplete cities and save valid ones.
func TestSidebarWeatherCitySettings(t *testing.T) {
	a, tt := sideInputTester(t)
	a.openSettingsAt(settingsHome)
	tt.Frame()
	if err := tt.Click("切换侧栏显示天气"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.SidebarWeather {
		t.Fatal("weather setting did not toggle")
	}
	if _, enabled := a.settings.sideWeatherTarget(); enabled {
		t.Fatal("an empty manual city started IP location without opt-in")
	}
	if err := tt.Click("输入天气城市"); err != nil {
		t.Fatal(err)
	}
	tt.Type("福建省")
	tt.Key(0, ui.KeyEnter)
	if a.settings.SidebarWeatherCity != "" {
		t.Fatal("submitting a province without a city shouldn't save it")
	}
	if _, ok := tt.Find("请加上具体城市或区县，例如「福州，福建省」。"); !ok {
		t.Fatal("the settings did not explain how to complete the province-only entry")
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("通州")
	tt.Key(0, ui.KeyEnter)
	if a.settings.SidebarWeatherCity != "" {
		t.Fatal("saving an ambiguous city could send weather for the wrong location")
	}
	tt.Type("，江苏省")
	tt.Key(0, ui.KeyEnter)
	if a.settings.SidebarWeatherCity != "通州，江苏省" {
		t.Fatalf("adding a province did not resolve the ambiguity: %q", a.settings.SidebarWeatherCity)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("东京")
	tt.Key(0, ui.KeyEnter)
	if a.settings.SidebarWeatherCity != "东京" {
		t.Fatalf("submitting the city field didn't save %q", a.collectionSide.weather.draft)
	}
	if err := tt.Click("切换按 IP 自动识别城市"); err != nil {
		t.Fatal(err)
	}
	if city, enabled := a.settings.sideWeatherTarget(); !enabled || city != "" || a.settings.SidebarWeatherCity != "东京" {
		t.Fatal("automatic location did not take precedence while retaining the manual city")
	}
	if err := tt.Click("切换按 IP 自动识别城市"); err != nil {
		t.Fatal(err)
	}
	if city, enabled := a.settings.sideWeatherTarget(); !enabled || city != "东京" {
		t.Fatal("switching back did not restore the manual city")
	}
}

// Old weather settings retain their effective city, while an explicit opt-out survives reload.
func TestSidebarWeatherLocationModeMigration(t *testing.T) {
	for _, tt := range []struct {
		raw, city string
		enabled   bool
	}{
		{`{"sidebarWeather":true}`, "", true},
		{`{"sidebarWeather":true,"sidebarWeatherCity":"东京"}`, "东京", true},
		{`{"sidebarWeather":true,"sidebarWeatherAutoIP":false}`, "", false},
	} {
		s := defaultSettings()
		if err := json.Unmarshal([]byte(tt.raw), &s); err != nil {
			t.Fatal(err)
		}
		s.migrate([]byte(tt.raw))
		if city, enabled := s.sideWeatherTarget(); city != tt.city || enabled != tt.enabled {
			t.Fatalf("weather target from %s = %q, %t", tt.raw, city, enabled)
		}
	}
}

// The full stub toggles the pin, the weather face is passive, and the saved pin restores.
func TestSidebarTicketFooterInput(t *testing.T) {
	a, tt := sideInputTester(t)
	a.settings.SidebarWeather, a.settings.SidebarWeatherAutoIP = true, true
	a.collectionSide.weather.report = sideWeatherReport{sideWeatherSun, "三明", "晴", 14}
	tt.Frame()
	tt.ClickAt(4, 756)
	if !a.settings.SidebarPinned {
		t.Fatal("click at the edge of the stub did not pin")
	}
	tt.ClickAt(232, 723)
	if !a.settings.SidebarPinned {
		t.Fatal("click in the weather face toggled the pin")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	restored := newTestApp()
	restored.settings = saved
	view := ui.NewTester(restored.view, 1280, 760)
	view.Frame()
	if !restored.settings.SidebarPinned || restored.collectionSide.railWidth != sideWide {
		t.Fatal("the stored pin did not restore the wide sidebar")
	}
	tt.Key(ui.Ctrl, ui.KeyB)
	if a.settings.SidebarPinned {
		t.Fatal("Ctrl+B did not unpin the ticket")
	}
}

// The mast date uses the local calendar day and the same date rolls the issue.
func TestSidebarMastDateAtMidnight(t *testing.T) {
	now := time.Date(2026, 11, 28, 23, 59, 0, 0, time.FixedZone("CST", 8*3600))
	tomorrow := now.Add(time.Minute)
	if sideMastDate(now) != "11 月 28 日 · 星期六" || sideMastDate(tomorrow) != "11 月 29 日 · 星期日" ||
		dailyIssue(tomorrow)-dailyIssue(now) != 1 {
		t.Fatal("the Chinese date and issue didn't roll together at local midnight")
	}
}

// The ticket uses romanized localities and compact region codes without changing the weather place.
func TestSidebarWeatherLocality(t *testing.T) {
	for _, test := range []struct {
		city, region, country, want string
	}{
		{"三明市", "福建省", "CN", "SANMING · FJ"},
		{"重庆", "重庆市", "CN", "CHONGQING · CQ"},
		{"Sanming", "福建", "CN", "SANMING · FJ"},
		{"东京", "", "JP", "TOKYO · JP"},
		{"Paris", "", "FR", "PARIS · FR"},
	} {
		if got := sideWeatherLocality(test.city, sideWeatherPlace{Region: test.region, Country: test.country}); got != test.want {
			t.Errorf("%s: got %q, want %q", test.city, got, test.want)
		}
	}
}

// Capture the five scenes and the ticket states using local, deterministic reports.
func TestSidebarMastWeatherFrames(t *testing.T) {
	if os.Getenv("NM_FRAMES") == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	if b, err := os.ReadFile("../../resources/fonts/LibreBodoni-Italic.ttf"); err == nil {
		if err := ui.RegisterFont(b, "Rhine Radar Serif"); err != nil {
			t.Fatal(err)
		}
	}
	a := sidebarTicketFixture(t)
	a.settings.SidebarWeather, a.settings.SidebarWeatherAutoIP = true, true
	a.settings.Motion = "off"
	a.collectionSide.weather.location = sideWeatherPlace{City: "三明", Region: "福建省", Country: "CN"}
	reports := [...]struct {
		name   string
		report sideWeatherReport
	}{
		{"sun", sideWeatherReport{sideWeatherSun, "三明", "晴", 14}},
		{"moon", sideWeatherReport{sideWeatherMoon, "三明", "晴夜", 8}},
		{"cloud", sideWeatherReport{sideWeatherCloud, "三明", "多云", 12}},
		{"rain", sideWeatherReport{sideWeatherRain, "三明", "中雨", 9}},
		{"snow", sideWeatherReport{sideWeatherSnow, "三明", "小雪", -2}},
	}
	a.collectionSide.weather.report = reports[0].report
	tt := ui.NewTester(a.view, 1280, 760)
	save := func(name string) {
		tt.Frame()
		saveHomeAcceptance(t, "ticket-"+name, tt.Image())
	}
	save("collapsed")
	tt.Move(34, 38)
	tt.Advance(time.Second)
	save("expanded")
	tt.Move(36, 726)
	save("stub-hover")
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Move(940, 440)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, sample := range reports {
			a.collectionSide.weather.report = sample.report
			save(theme + "-" + sample.name)
		}
	}
	tt.SetDark(false)
	a.collectionSide.weather.location = sideWeatherPlace{City: "东京", Region: "东京", Country: "JP"}
	a.collectionSide.weather.report = sideWeatherReport{sideWeatherMoon, "东京", "晴夜", 8}
	save("international")
	a.settings.Motion = "full"
	a.collectionSide.weather.report = sideWeatherReport{sideWeatherRain, "东京", "中雨", 9}
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	save("weather-roll")

	// Match the enlarged prototype's scale without resampling a 1× raster.
	a.collectionSide.weather.location = sideWeatherPlace{City: "三明", Region: "福建省", Country: "CN"}
	ticket := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("ticket-sample")).Size(sideWide, sideFoot).Background(ui.Hex("#EFEEF3")).Children(func() {
			a.sideFooter(c, sideMetrics{width: sideWide, wide: sideWide, font: a.sideFont(c), reduce: true},
				sideWeatherPose{report: a.collectionSide.weather.report})
		})
	}, sideWide, sideFoot)
	ticket.SetScale(2.4)
	for _, sample := range reports {
		a.settings.SidebarPinned = true
		a.collectionSide.weather.report = sample.report
		ticket.Frame()
		saveHomeAcceptance(t, "ticket-2.4x-"+sample.name, ticket.Image())
	}
}
