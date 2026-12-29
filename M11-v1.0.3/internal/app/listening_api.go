package app

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"netease-music-mygo/internal/music"
)

const listeningEAPIKey = "e82ckenh8dichen8"

var (
	errListeningLogin = errors.New("请先登录网易云音乐")

	listeningMu      sync.RWMutex
	listeningCookies func() map[string]string
	listeningClient  = &http.Client{Timeout: 12 * time.Second}
)

func setListeningCookies(fn func() map[string]string) {
	listeningMu.Lock()
	listeningCookies = fn
	listeningMu.Unlock()
}

func readNetEaseCookies() map[string]string {
	listeningMu.RLock()
	fn := listeningCookies
	listeningMu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func listeningEncrypt(path string, data any) (string, error) {
	text, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	digest := md5.Sum([]byte("nobody" + path + "use" + string(text) + "md5forencrypt"))
	plain := []byte(path + "-36cd479b6b5-" + string(text) + "-36cd479b6b5-" + hex.EncodeToString(digest[:]))
	block, err := aes.NewCipher([]byte(listeningEAPIKey))
	if err != nil {
		return "", err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(plain, bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(plain))
	for i := 0; i < len(plain); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	return strings.ToUpper(hex.EncodeToString(out)), nil
}

func listeningEAPIPost(ctx context.Context, path string, data map[string]any, out any) error {
	now := time.Now()
	header := map[string]string{
		"osver":       "14",
		"deviceId":    "",
		"os":          "android",
		"appver":      "9.6.22",
		"versioncode": "140",
		"mobilename":  "",
		"buildver":    fmt.Sprint(now.Unix()),
		"resolution":  "1920x1080",
		"channel":     "netease",
		"requestId":   fmt.Sprintf("%d_%04d", now.UnixMilli(), now.Nanosecond()%1000),
		"__csrf":      "",
	}
	cookies := readNetEaseCookies()
	for _, name := range []string{"MUSIC_U", "NMTID", "__csrf"} {
		if v := cookies[name]; v != "" {
			header[name] = v
		}
	}
	hdrJSON, err := json.Marshal(header)
	if err != nil {
		return err
	}
	payload := make(map[string]any, len(data)+1)
	for k, v := range data {
		payload[k] = v
	}
	payload["header"] = string(hdrJSON)

	params, err := listeningEncrypt(path, payload)
	if err != nil {
		return err
	}
	eapiPath := strings.Replace(path, "/api/", "/eapi/", 1)
	form := url.Values{"params": {params}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://interface3.music.163.com"+eapiPath, strings.NewReader(form))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "https://music.163.com")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Mobile Safari/537.36")
	var cookieParts []string
	for k, v := range header {
		cookieParts = append(cookieParts, url.QueryEscape(k)+"="+url.QueryEscape(v))
	}
	req.Header.Set("Cookie", strings.Join(cookieParts, "; "))

	res, err := listeningClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func listeningStatusErr(code int) error {
	if code == 301 || code == 302 {
		return errListeningLogin
	}
	if code != 200 {
		return fmt.Errorf("在听暂不可用（%d）", code)
	}
	return nil
}

type rawListeningUser struct {
	User struct {
		ID        int64  `json:"userId"`
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatarUrl"`
	} `json:"user"`
	Reasons []struct {
		Reason    string `json:"reason"`
		Highlight string `json:"highLight"`
	} `json:"recommendReasons"`
}

func (r rawListeningUser) toListeningUser() listeningUser {
	u := listeningUser{
		User: music.User{
			ID:       strconv.FormatInt(r.User.ID, 10),
			Name:     r.User.Nickname,
			ImageURL: r.User.AvatarURL,
		},
	}
	for _, reason := range r.Reasons {
		u.Reasons = append(u.Reasons, listeningReason{
			Reason:    reason.Reason,
			Highlight: reason.Highlight,
		})
	}
	return u
}

func neteaseSongListeningCount(ctx context.Context, songID string) (listeningCount, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(songID), 10, 64)
	if err != nil || id <= 0 {
		return listeningCount{}, music.ErrUnsupported
	}
	var res struct {
		Code int `json:"code"`
		Data struct {
			OnlineUserCnt   int64  `json:"onlineUserCnt"`
			OnlineUserStr   string `json:"onlineUserStr"`
			IntervalSeconds int    `json:"intervalSeconds"`
			ShowEntrance    bool   `json:"showEntrance"`
		} `json:"data"`
	}
	if err := listeningEAPIPost(ctx, "/api/pl/count/song/onlineUser", map[string]any{"songId": id}, &res); err != nil {
		return listeningCount{}, err
	}
	if err := listeningStatusErr(res.Code); err != nil {
		return listeningCount{}, err
	}
	if res.Data.OnlineUserCnt < 0 {
		return listeningCount{}, errors.New("在听人数无效")
	}
	return listeningCount{
		ShowEntrance:    res.Data.ShowEntrance,
		OnlineUserCnt:   res.Data.OnlineUserCnt,
		OnlineUserStr:   res.Data.OnlineUserStr,
		IntervalSeconds: res.Data.IntervalSeconds,
	}, nil
}

func neteaseSongListeners(ctx context.Context, songID string, page int) (listeningPage, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(songID), 10, 64)
	if err != nil || id <= 0 {
		return listeningPage{}, music.ErrUnsupported
	}
	data := map[string]any{"songId": id}
	if page > 0 {
		data["page"] = page
	}
	var res struct {
		Code int `json:"code"`
		Data struct {
			SongID      int64              `json:"songId"`
			CurrentUser *rawListeningUser  `json:"currentUser"`
			Users       []rawListeningUser `json:"users"`
			NextPage    int                `json:"nextPage"`
			HasMore     bool               `json:"hasMore"`
		} `json:"data"`
	}
	if err := listeningEAPIPost(ctx, "/api/listen/together/song/listening/users", data, &res); err != nil {
		return listeningPage{}, err
	}
	if err := listeningStatusErr(res.Code); err != nil {
		return listeningPage{}, err
	}
	if res.Data.SongID != 0 && res.Data.SongID != id {
		return listeningPage{}, errors.New("在听歌曲不匹配")
	}
	out := listeningPage{
		NextPage: res.Data.NextPage,
		HasMore:  res.Data.HasMore,
	}
	if res.Data.CurrentUser != nil && res.Data.CurrentUser.User.ID > 0 {
		cur := res.Data.CurrentUser.toListeningUser()
		out.CurrentUser = &cur
	}
	for _, ru := range res.Data.Users {
		if ru.User.ID > 0 {
			out.Users = append(out.Users, ru.toListeningUser())
		}
	}
	return out, nil
}
