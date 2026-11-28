// SPDX-License-Identifier: AGPL-3.0-only
package netease

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

// Official history is requested by end date, while the rolling ranking keeps the song metadata.
func TestHomeWeeklyReportPeriods(t *testing.T) {
	oldClient, oldTransport := httpClient, http.DefaultTransport
	t.Cleanup(func() { httpClient, http.DefaultTransport = oldClient, oldTransport })
	zone := time.FixedZone("CST", 8*60*60)
	wantEnd := time.Date(2026, 11, 14, 0, 0, 0, 0, zone).UnixMilli()
	completed := 0
	transport := browseTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/eapi/content/activity/listen/data/realtime/report":
			body = `{"data":{"listenTimeDistributionBlock":{"durationDetails":[{"period":"2026-11-24","duration":24}]}}}`
		case "/eapi/content/activity/listen/data/report":
			completed++
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			_, data := eapiOpen(t, r.Form.Get("params"))
			if completed == 1 {
				if _, ok := data["endTime"]; ok {
					t.Fatal("latest completed report should use the server's default dates")
				}
				body = `{"data":{"listenTimeDistributionBlock":{"durationDetails":[{"period":"2026-11-15","duration":15},{"period":"2026-11-23","duration":23},{"period":"2026-11-24","duration":null}]}}}`
			} else {
				if got := data["endTime"]; got != float64(wantEnd) {
					t.Fatalf("older report ends at %v, want %d", got, wantEnd)
				}
				body = `{"data":{"listenTimeDistributionBlock":{"durationDetails":[{"period":"2026-11-09","duration":0}]}}}`
			}
		case "/weapi/v1/play/record":
			body = `{"code":200,"weekData":[{"song":{"id":42,"name":"Current","dt":180000,"al":{"picUrl":"cover"},"ar":[{"name":"Artist"}]},"playCount":3}]}`
		case "/weapi/play-record/song/list":
			body = `{"code":200,"data":{"list":[{"data":{"id":42,"name":"Current","dt":180000},"playTime":1794190000000}]}}`
		default:
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	jar, _ := cookiejar.New(nil)
	httpClient = &http.Client{Transport: transport, Jar: jar}
	http.DefaultTransport = transport

	var initial WeeklyScore
	score, err := HomeWeeklyScoreProgress(42, time.Date(2026, 11, 9, 0, 0, 0, 0, zone), func(report WeeklyScore) { initial = report })
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.Days) != 3 || initial.Days[2].Date != "2026-11-24" || initial.Days[2].Minutes != 24 {
		t.Fatalf("initial days = %+v", initial.Days)
	}
	if len(score.Days) != 4 || score.Days[0] != (ScoreDay{Date: "2026-11-09", Minutes: 0}) || completed != 2 {
		t.Fatalf("combined days = %+v after %d completed requests", score.Days, completed)
	}
	if len(score.Ranking) != 1 || len(score.Recent) != 1 {
		t.Fatalf("ranking or recent track missing: %+v", score)
	}
	track := score.Ranking[0].Track
	if track.ID != 42 || track.Duration != 180000 || track.Album.PicURL != "cover" || track.ArtistNames() != "Artist" {
		t.Fatalf("ranking lost playback metadata: %+v", track)
	}
}
