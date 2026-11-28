// SPDX-License-Identifier: AGPL-3.0-only
// Adapted from Cloudy v1.3.4.
package netease

import (
	"net/url"
	"slices"
	"strings"
	"time"
)

type HistoryDays struct {
	Dates []string // YYYY-MM-DD, newest first
	Note  string
}

func HistoryRecommendDates() (HistoryDays, error) {
	const path = "/api/discovery/recommend/songs/history/recent"
	var res struct {
		apiError
		Data struct {
			Dates       []string `json:"dates"`
			Description string   `json:"description"`
			NoHistory   string   `json:"noHistoryMessage"`
		} `json:"data"`
	}
	if err := post(path, url.Values{}, &res); err != nil {
		return HistoryDays{}, err
	}
	if err := res.check(path); err != nil {
		return HistoryDays{}, err
	}
	dates := slices.DeleteFunc(res.Data.Dates, func(date string) bool {
		_, err := time.Parse(time.DateOnly, date)
		return err != nil
	})
	slices.SortFunc(dates, func(a, b string) int { return strings.Compare(b, a) })
	dates = slices.Compact(dates)
	note := res.Data.Description
	if len(dates) == 0 {
		note = res.Data.NoHistory
	}
	return HistoryDays{Dates: dates, Note: note}, nil
}

func HistoryRecommendSongs(date string) ([]Track, error) {
	const path = "/api/discovery/recommend/songs/history/detail"
	var res struct {
		apiError
		Data struct {
			Songs []Track `json:"songs"`
		} `json:"data"`
	}
	if err := post(path, url.Values{"date": {date}}, &res); err != nil {
		return nil, err
	}
	if err := res.check(path); err != nil {
		return nil, err
	}
	songs := res.Data.Songs
	detailPrivileges(songs)
	return songs, nil
}
