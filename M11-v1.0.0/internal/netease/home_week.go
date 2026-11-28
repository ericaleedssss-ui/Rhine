// SPDX-License-Identifier: AGPL-3.0-only
package netease

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ScoreDay struct {
	Date    string
	Minutes float64
}
type ScoreObservation struct {
	Track Track
	At    int64
}
type ScoreRank struct {
	Track     Track
	PlayCount int
}
type WeeklyScore struct {
	Days    []ScoreDay
	Ranking []ScoreRank
	Recent  []ScoreObservation
}

type scoreReport struct {
	Data struct {
		ListenTimeDistributionBlock struct {
			DurationDetails []struct {
				Period   string
				Duration *float64
			}
		}
	}
}

func weeklyScoreDays(path string, query map[string]any) ([]ScoreDay, error) {
	var report scoreReport
	if err := eapiPost(path, query, &report); err != nil {
		return nil, err
	}
	var days []ScoreDay
	for _, d := range report.Data.ListenTimeDistributionBlock.DurationDetails {
		if _, err := time.Parse(time.DateOnly, d.Period); err == nil && d.Duration != nil {
			days = append(days, ScoreDay{d.Period, max(0, *d.Duration)})
		}
	}
	slices.SortFunc(days, func(a, b ScoreDay) int { return strings.Compare(a.Date, b.Date) })
	return days, nil
}

// HomeWeeklyScoreProgress gathers official daily totals back to the comparison window.
// When periods overlap, the realtime response is authoritative.
func HomeWeeklyScoreProgress(uid int64, from time.Time, ready func(WeeklyScore)) (*WeeklyScore, error) {
	const completed = "/api/content/activity/listen/data/report"
	current, currentErr := weeklyScoreDays("/api/content/activity/listen/data/realtime/report", map[string]any{"type": "week"})
	latest, completedErr := weeklyScoreDays(completed, map[string]any{"type": "week"})
	if len(current) == 0 && len(latest) == 0 {
		if currentErr != nil || completedErr != nil {
			return nil, errors.Join(currentErr, completedErr)
		}
		return nil, errors.New("暂未生成听歌报告")
	}
	days := slices.Concat(latest, current)
	if ready != nil {
		ready(WeeklyScore{Days: days})
	}
	older := latest
	if len(older) == 0 {
		older = current
	}
	earliest := from.Format(time.DateOnly)
	serviceZone := time.FixedZone("CST", 8*60*60)
	// Two further weeks cover the preceding window even just after rollover.
	for range 2 {
		first := older[0].Date
		if first <= earliest {
			break
		}
		start, _ := time.ParseInLocation(time.DateOnly, first, serviceZone)
		previous, err := weeklyScoreDays(completed, map[string]any{
			"type": "week", "endTime": start.AddDate(0, 0, -1).UnixMilli(),
		})
		if err != nil || len(previous) == 0 || previous[0].Date >= first {
			break
		}
		days = slices.Concat(previous, days)
		older = previous
	}
	score := &WeeklyScore{Days: days}
	var rank struct {
		WeekData []struct {
			Song      Track
			PlayCount int
		}
	}
	if err := webAPI("/api/v1/play/record", map[string]any{"uid": uid, "type": 1}, &rank); err == nil {
		for _, row := range rank.WeekData {
			if row.Song.ID > 0 {
				score.Ranking = append(score.Ranking, ScoreRank{Track: row.Song, PlayCount: row.PlayCount})
			}
		}
	}
	var recent struct {
		Data struct {
			List []struct {
				Data     Track
				PlayTime int64
			}
		}
	}
	if err := webAPI("/api/play-record/song/list", map[string]any{"limit": 1000}, &recent); err == nil {
		for _, row := range recent.Data.List {
			if row.Data.ID > 0 && row.PlayTime > 0 {
				score.Recent = append(score.Recent, ScoreObservation{row.Data, row.PlayTime})
			}
		}
	}
	return score, nil
}

func HomeScoreComments(id int64) ([]Comment, error) {
	var reply Comments
	if err := webAPI("/api/v1/resource/hotcomments/R_SO_4_"+strconv.FormatInt(id, 10), map[string]any{"limit": 50, "offset": 0}, &reply); err != nil {
		return nil, err
	}
	return reply.Hot, nil
}
