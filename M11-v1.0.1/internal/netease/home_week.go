// SPDX-License-Identifier: AGPL-3.0-only
package netease

import "strconv"

type ScoreRank struct {
	Track     Track
	PlayCount int
}

func HomeScoreComments(id int64) ([]Comment, error) {
	var reply Comments
	if err := webAPI("/api/v1/resource/hotcomments/R_SO_4_"+strconv.FormatInt(id, 10), map[string]any{"limit": 50, "offset": 0}, &reply); err != nil {
		return nil, err
	}
	return reply.Hot, nil
}
