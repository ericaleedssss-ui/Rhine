package netease

import (
	"context"
	"errors"
	"fmt"
)

var ErrListeningLogin = errors.New("请先登录网易云音乐")

type ListeningCount struct {
	OnlineUserCnt   int64  `json:"onlineUserCnt"`
	OnlineUserStr   string `json:"onlineUserStr"`
	IntervalSeconds int    `json:"intervalSeconds"`
	ShowEntrance    bool   `json:"showEntrance"`
}
type ListeningReason struct {
	Reason    string `json:"reason"`
	Highlight string `json:"highLight"`
}
type ListeningUser struct {
	User struct {
		ID        int64  `json:"userId"`
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatarUrl"`
	} `json:"user"`
	MatchScore    *float64          `json:"matchScore"`
	Reasons       []ListeningReason `json:"recommendReasons"`
	InviteEnabled bool              `json:"listeningInviteEnabled"`
}
type ListeningPage struct {
	SongID      int64           `json:"songId"`
	CurrentUser *ListeningUser  `json:"currentUser"`
	Users       []ListeningUser `json:"users"`
	Page        int             `json:"page"`
	NextPage    int             `json:"nextPage"`
	HasMore     bool            `json:"hasMore"`
}

var listeningPost = func(ctx context.Context, path string, data map[string]any, out any) error {
	return eapiPostClient(ctx, "https://interface3.music.163.com", map[string]string{
		"os": "android", "appver": "9.6.22", "osver": "14", "channel": "netease",
	}, path, data, out)
}

func listeningCode(code int) error {
	if code == 301 || code == 302 {
		return ErrListeningLogin
	}
	if code != 200 {
		return fmt.Errorf("在听暂不可用（%d）", code)
	}
	return nil
}
func SongListeningCount(ctx context.Context, id int64) (ListeningCount, error) {
	var res struct {
		Code int            `json:"code"`
		Data ListeningCount `json:"data"`
	}
	if err := listeningPost(ctx, "/api/pl/count/song/onlineUser", map[string]any{"songId": id}, &res); err != nil {
		return ListeningCount{}, err
	}
	if err := listeningCode(res.Code); err != nil {
		return ListeningCount{}, err
	}
	if res.Data.OnlineUserCnt < 0 {
		return ListeningCount{}, fmt.Errorf("在听人数无效")
	}
	return res.Data, nil
}
func SongListeners(ctx context.Context, id int64, page int) (ListeningPage, error) {
	data := map[string]any{"songId": id}
	if page > 0 {
		data["page"] = page
	}
	var res struct {
		Code int           `json:"code"`
		Data ListeningPage `json:"data"`
	}
	if err := listeningPost(ctx, "/api/listen/together/song/listening/users", data, &res); err != nil {
		return ListeningPage{}, err
	}
	if err := listeningCode(res.Code); err != nil {
		return ListeningPage{}, err
	}
	if res.Data.SongID != 0 && res.Data.SongID != id {
		return ListeningPage{}, fmt.Errorf("在听歌曲不匹配")
	}
	return res.Data, nil
}
