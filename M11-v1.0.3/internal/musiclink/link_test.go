package musiclink

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

// Share text and common direct/short links resolve only on supported hosts.
func TestMusicLinkFind(t *testing.T) {
	for _, tc := range []struct {
		text     string
		platform Platform
		id       string
		short    bool
	}{
		{"分享《歌曲》：https://music.163.com/#/song?id=42（网易云音乐）", NetEase, "42", false},
		{"https://y.music.163.com/m/song?id=9&userid=7。", NetEase, "9", false},
		{"https://163cn.tv/ZQogimY", NetEase, "", true},
		{"https://y.qq.com/n/ryqq/songDetail/001qvvgF38HVc4", QQ, "001qvvgF38HVc4", false},
		{"https://c6.y.qq.com/base/fcgi-bin/u?__=CuU2m4lL02Xv", QQ, "", true},
		{"https://i.y.qq.com/v8/playsong.html?songid=102065756#wechat_redirect", QQ, "102065756", false},
		{"普通文本", "", "", false},
		{"https://example.org/song?id=42", "", "", false},
		{"https://music.163.com.example.org/song?id=42", "", "", false},
		{"https://music.163.com@127.0.0.1/song?id=42", "", "", false},
		{"https://music.163.com:3/song?id=42", "", "", false},
		{"https://music.163.com/#/playlist?id=42", "", "", false},
	} {
		link, ok := Find(tc.text)
		if ok != (tc.platform != "") || ok && (link.Platform != tc.platform || link.id != tc.id || link.short != tc.short) {
			t.Errorf("%q => %+v, %v", tc.text, link, ok)
		}
	}
}

// The redirect policy rejects other platforms, credentials and hop overflow.
func TestMusicLinkRedirect(t *testing.T) {
	first, _ := http.NewRequest(http.MethodGet, "https://c6.y.qq.com/base/fcgi-bin/u?__=token", nil)
	for _, dst := range []string{"https://example.com/song", "https://127.0.0.1/", "https://music.163.com/song?id=1", "http://i.y.qq.com/forward", "https://user@i.y.qq.com/forward"} {
		u, _ := url.Parse(dst)
		if shareClient.CheckRedirect(&http.Request{URL: u}, []*http.Request{first}) == nil {
			t.Errorf("accepted %q", dst)
		}
	}
	next, _ := http.NewRequest(http.MethodGet, "https://i.y.qq.com/forward", nil)
	if err := shareClient.CheckRedirect(next, []*http.Request{first}); err != nil {
		t.Fatal(err)
	}
	if shareClient.CheckRedirect(next, []*http.Request{first, first, first, first, first}) == nil {
		t.Fatal("accepted too many redirects")
	}
}

// A cover, live version or tied recordings must never turn into a play action.
func TestMusicLinkMatch(t *testing.T) {
	song := Song{Name: "标题 (Live)", Artists: []string{"歌手"}, Album: "现场专辑", Duration: 180 * time.Second}
	track := func(id string, title, artist, album string, duration int64) music.Track {
		return music.Track{Source: music.NetEase, ID: id, Name: title, Artists: []music.Artist{{Name: artist}}, Album: music.Album{Name: album}, Duration: duration}
	}
	exact := track("1", "标题（Live）", "歌手", "现场专辑", 181000)
	cover := track("2", "标题 (Live)", "其他歌手", "现场专辑", 180000)
	studio := track("3", "标题", "歌手", "原版", 180000)
	long := track("4", "标题 (Live)", "歌手", "现场专辑", 210000)
	other := track("5", "标题 (Live)", "歌手", "合辑", 180000)
	if got := match(song, []music.Track{cover, studio, long, other, exact}); got.ID != exact.ID {
		t.Fatalf("got %q, want %q", got.ID, exact.ID)
	}
	tied := exact
	tied.ID = "6"
	if got := match(song, []music.Track{tied, exact}); got.ID != "" {
		t.Fatalf("picked an ambiguous recording: %q", got.ID)
	}
	if got := match(song, []music.Track{cover, studio, long}); got.ID != "" {
		t.Fatalf("picked a different recording: %q", got.ID)
	}
}

// The QQ credit and NetEase credit identify the same artist, not every version.
func TestMusicLinkMatchCrossPlatformArtistCredit(t *testing.T) {
	song := Song{Name: "銀の龍の背に乗って", Artists: []string{"中岛美雪"}, Duration: 376093 * time.Millisecond}
	studio := music.Track{Source: music.NetEase, ID: "624751", Name: song.Name, Artists: []music.Artist{{Name: "中島みゆき"}}, Duration: 376093}
	mix := studio
	mix.ID, mix.Name = "624759", studio.Name+"(TV MIX)"
	live := studio
	live.ID, live.Duration = "2731365783", 382360
	if got := match(song, []music.Track{mix, live}); got.ID != "" {
		t.Fatalf("matched a different recording: %q", got.ID)
	}
	if got := match(song, []music.Track{mix, live, studio}); got.ID != studio.ID {
		t.Fatalf("matched %q, want %q", got.ID, studio.ID)
	}
}

// A changed QQ response must not associate metadata with the wrong song ID.
func TestMusicLinkQQDecode(t *testing.T) {
	const fixture = `{"code":0,"req":{"code":0,"data":{"track_info":{"id":42,"mid":"track42","name":"歌名","singer":[{"name":"歌手"}],"album":{"mid":"album42","name":"专辑"},"interval":150}}}}`
	song, _, err := decodeQQ(strings.NewReader(fixture), "42")
	if err != nil || song.Name != "歌名" || song.Query() != "歌名 歌手" || song.Duration != 150*time.Second || !strings.HasSuffix(song.Cover, "album42.jpg") {
		t.Fatalf("decoded %+v, %v", song, err)
	}
	if _, _, err := decodeQQ(strings.NewReader(fixture), "43"); err == nil {
		t.Fatal("accepted mismatched song")
	}
}

// Exercise each public platform's real short link and track metadata request.
func TestMusicLinkLive(t *testing.T) {
	if os.Getenv("RHINE_LINK_LIVE") != "1" {
		t.Skip("public share-link smoke test")
	}
	r := NewResolver()
	for _, text := range []string{
		"分享一首歌 https://163cn.tv/ZQogimY",
		"https://music.163.com/#/song?id=1995353958",
		"https://c6.y.qq.com/base/fcgi-bin/u?__=CuU2m4lL02Xv",
		"https://y.qq.com/n/ryqq/songDetail/001qvvgF38HVc4",
	} {
		link, ok := Find(text)
		if !ok {
			t.Fatalf("not recognized: %s", text)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		result, err := r.Resolve(ctx, link, 0)
		cancel()
		if err != nil || result.Song.Name == "" {
			t.Errorf("%s: %+v, %v", text, result, err)
			continue
		}
		t.Logf("%s · %s · catalog ID %s", link.Platform, result.Song.Name, result.Exact.ID)
	}
}
