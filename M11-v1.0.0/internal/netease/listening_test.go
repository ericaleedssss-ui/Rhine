package netease

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// Live validation uses the existing keychain session and logs only aggregate counts.
func TestListeningLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE not set")
	}
	if !RestoreSession() {
		t.Skip("no saved session")
	}
	ctx := context.Background()
	n, err := SongListeningCount(ctx, 3456047164)
	if err != nil {
		t.Fatal(err)
	}
	p, err := SongListeners(ctx, 3456047164, 0)
	if err != nil {
		t.Fatal(err)
	}
	avatars, reasons := 0, 0
	for _, u := range p.Users {
		if u.User.AvatarURL != "" {
			avatars++
		}
		if len(u.Reasons) > 0 {
			reasons++
		}
	}
	t.Logf("count=%d interval=%d entrance=%v listeners=%d avatars=%d reasons=%d self=%v next=%d more=%v", n.OnlineUserCnt, n.IntervalSeconds, n.ShowEntrance, len(p.Users), avatars, reasons, p.CurrentUser != nil, p.NextPage, p.HasMore)
	if p.HasMore {
		next, err := SongListeners(ctx, 3456047164, p.NextPage)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("next listeners=%d", len(next.Users))
	}
}

// Count is independent of the paginated listeners and missing optional fields stay missing.
func TestListeningAPI(t *testing.T) {
	old := listeningPost
	defer func() { listeningPost = old }()
	calls := 0
	listeningPost = func(ctx context.Context, path string, data map[string]any, out any) error {
		calls++
		if data["songId"] != int64(42) {
			t.Fatalf("songId: %v", data)
		}
		if path == "/api/pl/count/song/onlineUser" {
			return json.Unmarshal([]byte(`{"code":200,"data":{"onlineUserCnt":1680,"onlineUserStr":"999+","intervalSeconds":90,"showEntrance":false}}`), out)
		}
		if path != "/api/listen/together/song/listening/users" || data["page"] != 3 {
			t.Fatalf("unexpected list request %s %v", path, data)
		}
		return json.Unmarshal([]byte(`{"code":200,"data":{"songId":42,"users":[{"user":{"userId":8,"nickname":"听友"},"matchScore":null,"recommendReasons":[{"reason":"共同关注某艺人","highLight":"某艺人"}]}],"nextPage":4,"hasMore":true}}`), out)
	}
	n, err := SongListeningCount(context.Background(), 42)
	if err != nil || n.OnlineUserCnt != 1680 || n.ShowEntrance || n.IntervalSeconds != 90 {
		t.Fatalf("count: %+v %v", n, err)
	}
	p, err := SongListeners(context.Background(), 42, 3)
	if err != nil || len(p.Users) != 1 || p.NextPage != 4 || !p.HasMore {
		t.Fatalf("page: %+v %v", p, err)
	}
	if p.Users[0].MatchScore != nil || p.Users[0].Reasons[0].Highlight != "某艺人" || calls != 2 {
		t.Fatal("optional data or independent requests lost")
	}
	listeningPost = func(_ context.Context, _ string, _ map[string]any, out any) error {
		return json.Unmarshal([]byte(`{"code":301}`), out)
	}
	if _, err := SongListeners(context.Background(), 42, 0); !errors.Is(err, ErrListeningLogin) {
		t.Fatalf("login: %v", err)
	}
	listeningPost = func(_ context.Context, _ string, _ map[string]any, out any) error {
		return json.Unmarshal([]byte(`{"code":200,"data":{"songId":43}}`), out)
	}
	if _, err := SongListeners(context.Background(), 42, 0); err == nil {
		t.Fatal("accepted another song")
	}
}
