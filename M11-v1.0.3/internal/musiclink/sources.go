package musiclink

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"netease-music-mygo/internal/netease"
)

// The share client has no cookie jar. Only known hosts on the same platform
// can be visited, and a short URL is never allowed to redirect to plaintext.
var shareClient = &http.Client{
	Timeout: 6 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || !sameSharePlatform(via[0].URL, req.URL) {
			return http.ErrUseLastResponse
		}
		// The Location is sufficient when it already identifies the song.
		if link, ok := identify(req.URL); ok && !link.short {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func sameSharePlatform(a, b *url.URL) bool {
	platform := sharePlatform(a)
	return platform != "" && platform == sharePlatform(b)
}

func expand(ctx context.Context, link Link) (Link, error) {
	u, err := url.Parse(link.Original)
	if err != nil || sharePlatform(u) != link.Platform || link.Platform == "" {
		return Link{}, ErrUnavailable
	}
	u.Scheme = "https"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Link{}, err
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := shareClient.Do(req)
	if err != nil {
		return Link{}, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		target, err := res.Location()
		if err == nil && target.Scheme == "https" && sameSharePlatform(u, target) {
			if resolved, ok := identify(target); ok && !resolved.short {
				return resolved, nil
			}
		}
	}
	return Link{}, ErrUnavailable
}

type neteaseAdapter struct{}

func (neteaseAdapter) fetch(ctx context.Context, link Link) (Song, netease.Track, error) {
	id, _ := strconv.ParseInt(link.id, 10, 64)
	tracks, err := netease.SongDetailsContext(ctx, []int64{id})
	if err != nil {
		return Song{}, netease.Track{}, err
	}
	if len(tracks) == 0 || tracks[0].ID != id || tracks[0].Name == "" {
		return Song{}, netease.Track{}, ErrUnavailable
	}
	t := tracks[0]
	song := Song{ID: link.id, Name: t.Name, Album: t.Album.Name, Cover: t.Album.PicURL, Duration: time.Duration(t.Duration) * time.Millisecond}
	for _, artist := range t.Artists {
		song.Artists = append(song.Artists, artist.Name)
	}
	return song, t, nil
}

type qqAdapter struct{}

func (qqAdapter) fetch(ctx context.Context, link Link) (Song, netease.Track, error) {
	param := map[string]any{"song_mid": link.id}
	if id, err := strconv.ParseInt(link.id, 10, 64); err == nil && id > 0 {
		param = map[string]any{"song_id": id}
	}
	data, err := json.Marshal(map[string]any{"req": map[string]any{
		"module": "music.pf_song_detail_svr", "method": "get_song_detail_yqq", "param": param,
	}})
	if err != nil {
		return Song{}, netease.Track{}, err
	}
	query := url.Values{"data": {string(data)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://u.y.qq.com/cgi-bin/musicu.fcg?"+query.Encode(), nil)
	if err != nil {
		return Song{}, netease.Track{}, err
	}
	// QQ's public song-detail endpoint uses no listener credentials.
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := shareClient.Do(req)
	if err != nil {
		return Song{}, netease.Track{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Song{}, netease.Track{}, ErrUnavailable
	}
	return decodeQQ(io.LimitReader(res.Body, 512<<10), link.id)
}

func decodeQQ(body io.Reader, id string) (Song, netease.Track, error) {
	var response struct {
		Code int
		Req  struct {
			Code int
			Data struct {
				Track struct {
					ID       int64
					MID      string
					Name     string
					Interval int64
					ISRC     string
					Singer   []struct{ Name string }
					Album    struct{ MID, Name string }
				} `json:"track_info"`
			}
		}
	}
	if err := json.NewDecoder(body).Decode(&response); err != nil {
		return Song{}, netease.Track{}, err
	}
	t := response.Req.Data.Track
	if response.Code != 0 || response.Req.Code != 0 || strings.TrimSpace(t.Name) == "" || (t.MID != id && strconv.FormatInt(t.ID, 10) != id) {
		return Song{}, netease.Track{}, ErrUnavailable
	}
	song := Song{ID: id, Name: t.Name, Album: t.Album.Name, Duration: time.Duration(t.Interval) * time.Second, ISRC: t.ISRC}
	for _, artist := range t.Singer {
		if artist.Name != "" {
			song.Artists = append(song.Artists, artist.Name)
		}
	}
	if qqToken.MatchString(t.Album.MID) {
		song.Cover = "https://y.gtimg.cn/music/photo_new/T002R150x150M000" + t.Album.MID + ".jpg"
	}
	return song, netease.Track{}, nil
}
