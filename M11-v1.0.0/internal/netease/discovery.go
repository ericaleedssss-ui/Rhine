package netease

import (
	"net/url"
	"strconv"
)

// PlaylistPage is a page from one of the public playlist lists.
type PlaylistPage struct {
	Playlists []Playlist `json:"playlists"`
	More      bool       `json:"more"`
}

// CategoryPlaylists returns the most popular playlists tagged category by NetEase.
func CategoryPlaylists(category string, limit, offset int) (PlaylistPage, error) {
	var res PlaylistPage
	err := get("/api/playlist/list", url.Values{
		"cat": {category}, "order": {"hot"}, "limit": {strconv.Itoa(limit)},
		"offset": {strconv.Itoa(offset)}, "total": {"true"},
	}, &res)
	return res, err
}

// HighQualityPlaylists returns NetEase's curated playlists, across all categories.
func HighQualityPlaylists(limit int, lastTime int64) (PlaylistPage, error) {
	var res PlaylistPage
	err := get("/api/playlist/highquality/list", url.Values{
		"cat": {"全部"}, "limit": {strconv.Itoa(limit)}, "lasttime": {strconv.FormatInt(lastTime, 10)},
	}, &res)
	return res, err
}
