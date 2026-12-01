package netease

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

// The listener's session is NetEase's login cookie, MUSIC_U, which every
// request carries once signed in. The app keeps it in the system's
// keychain. Development builds keep it in a private file instead: each
// rebuild is signed anew, and the keychain would ask before every one of
// them read it.

const sessionSecret = "netease-session"

func sessionFile() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session"), nil
}

func readSession() ([]byte, error) {
	if !mygo.IsDev() {
		return mygo.Secrets.Get(sessionSecret)
	}
	path, err := sessionFile()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func writeSession(b []byte) error {
	if !mygo.IsDev() {
		return mygo.Secrets.Set(sessionSecret, b)
	}
	path, err := sessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func deleteSession() {
	if !mygo.IsDev() {
		mygo.Secrets.Delete(sessionSecret)
		return
	}
	if path, err := sessionFile(); err == nil {
		os.Remove(path)
	}
}

var siteURL, _ = url.Parse(apiBase)

func init() {
	httpClient.Jar, _ = cookiejar.New(nil)
}

// RestoreSession puts the session from the keychain in the cookie jar, and
// reports whether there was one.
func RestoreSession() bool {
	b, err := readSession()
	if err != nil || len(b) == 0 {
		diagf("restore session: unavailable")
		return false
	}
	var cookies []*http.Cookie
	for _, part := range strings.Split(string(b), ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			cookies = append(cookies, &http.Cookie{Name: name, Value: value, Path: "/"})
		}
	}
	httpClient.Jar.SetCookies(siteURL, cookies)
	diagf("restore session: loaded")
	return true
}

// SaveSession keeps the login cookies of the jar in the keychain.
func SaveSession() error {
	var parts []string
	for _, c := range httpClient.Jar.Cookies(siteURL) {
		if c.Name == "MUSIC_U" || c.Name == "__csrf" {
			parts = append(parts, c.Name+"="+c.Value)
		}
	}
	if len(parts) == 0 {
		return errors.New("no session cookie")
	}
	return writeSession([]byte(strings.Join(parts, "; ")))
}

// ImportLegacySession restores a migrated login if this install has none.
func ImportLegacySession(login, csrf string) error {
	if mygo.IsDev() {
		return errors.New("importing a login requires a production build")
	}
	if existing, _ := readSession(); len(existing) > 0 {
		return nil
	}
	return ImportSession(login, csrf)
}

// ImportSession stores NetEase login cookies in the system credential store.
func ImportSession(login, csrf string) error {
	token := &http.Cookie{Name: "MUSIC_U", Value: login}
	csrfToken := &http.Cookie{Name: "__csrf", Value: csrf}
	if login == "" || token.Valid() != nil || csrfToken.Valid() != nil {
		return errors.New("invalid NetEase session")
	}
	session := token.String()
	if csrf != "" {
		session += "; " + csrfToken.String()
	}
	return writeSession([]byte(session))
}

// ClearSession forgets the session, here and in the keychain.
func ClearSession() {
	httpClient.Jar.SetCookies(siteURL, []*http.Cookie{
		{Name: "MUSIC_U", Path: "/", MaxAge: -1},
		{Name: "__csrf", Path: "/", MaxAge: -1},
	})
	forgetStoredSession()
}

var forgetStoredSession = deleteSession

type Profile struct {
	UserID    int64  `json:"userId"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
}

type AccountLevel struct {
	Level    *int    `json:"level"`
	Progress float64 `json:"progress"`
	Full     bool    `json:"-"`
}

func ReadAccountLevel() (AccountLevel, error) {
	var res struct {
		Data AccountLevel `json:"data"`
		Full bool         `json:"full"`
	}
	err := webAPI("/api/user/level", nil, &res)
	res.Data.Full = res.Full
	return res.Data, err
}

type AccountMembership struct {
	Label   string
	Expires time.Time
}

func ReadAccountMembership(uid int64) (AccountMembership, error) {
	type expiry struct {
		At int64 `json:"expireTime"`
	}
	var res struct {
		Data *struct {
			Now    int64  `json:"now"`
			Plus   expiry `json:"redplus"`
			Normal expiry `json:"associator"`
		} `json:"data"`
	}
	err := webAPI("/api/music-vip-membership/client/vip/info", map[string]any{"userId": strconv.FormatInt(uid, 10)}, &res)
	if err != nil || res.Data == nil {
		return AccountMembership{}, err
	}
	d := res.Data
	now := d.Now
	if now <= 0 {
		now = time.Now().UnixMilli()
	}
	switch {
	case d.Plus.At > now:
		return AccountMembership{"SVIP", time.UnixMilli(d.Plus.At)}, nil
	case d.Normal.At > now:
		return AccountMembership{"黑胶 VIP", time.UnixMilli(d.Normal.At)}, nil
	default:
		return AccountMembership{Label: "普通账户"}, nil
	}
}

// Account returns the profile of who is signed in, or nil.
func Account() (*Profile, error) {
	var res struct {
		Profile *Profile `json:"profile"`
	}
	err := get("/api/nuser/account/get", nil, &res)
	return res.Profile, err
}

// QRKey starts a QR code login: the code shows LoginURL(key). The login
// goes through the eapi, as the desktop client's does.
func QRKey() (string, error) {
	return QRKeyContext(context.Background())
}

func QRKeyContext(ctx context.Context) (string, error) {
	diagf("qr login: started")
	var res struct {
		Code   int    `json:"code"`
		Unikey string `json:"unikey"`
	}
	if err := eapiPostContext(ctx, "/api/login/qrcode/unikey", map[string]any{"type": 3}, &res); err != nil {
		return "", err
	}
	if res.Unikey == "" {
		return "", fmt.Errorf("netease: no QR key (code %d)", res.Code)
	}
	return res.Unikey, nil
}

func LoginURL(key string) string { return "https://music.163.com/login?codekey=" + key }

// QR login states, as NetEase reports them.
const (
	QRExpired   = 800
	QRWaiting   = 801
	QRScanned   = 802
	QRConfirmed = 803
)

// QRCheck reports where the login of key is: a QR state, or another code
// with NetEase's message when it refuses. Once scanned, it names who
// scanned; once confirmed, the session cookie is in the jar.
func QRCheck(key string) (code int, msg, nickname, avatar string, err error) {
	r, err := checkQR(context.Background(), eapiAs{}, key)
	return r.Code, r.Message, r.Nickname, r.AvatarURL, err
}

type QRStatus struct {
	Code      int           `json:"code"`
	Message   string        `json:"message"`
	Nickname  string        `json:"nickname"`
	AvatarURL string        `json:"avatarUrl"`
	Session   *LoginSession `json:"-"`
}

func checkQR(ctx context.Context, as eapiAs, key string) (QRStatus, error) {
	var r QRStatus
	err := eapiSend(ctx, as, "/api/login/qrcode/client/login", map[string]any{"key": key, "type": 3}, &r)
	return r, err
}

func PollQRLogin(ctx context.Context, key string) (QRStatus, error) {
	var cookies []*http.Cookie
	status, err := checkQR(ctx, eapiAs{responseCookies: &cookies}, key)
	if err == nil && status.Code == QRConfirmed {
		status.Session, err = prepareLoginSession(ctx, cookies)
	}
	return status, err
}

// LoginSession holds a verified account without changing the active cookies.
type LoginSession struct {
	Profile *Profile
	jar     http.CookieJar
}

func PrepareCookieLogin(ctx context.Context, login, csrf string) (*LoginSession, error) {
	token := &http.Cookie{Name: "MUSIC_U", Value: login, Path: "/"}
	csrfToken := &http.Cookie{Name: "__csrf", Value: csrf, Path: "/"}
	if login == "" || token.Valid() != nil || csrfToken.Valid() != nil {
		return nil, errors.New("invalid NetEase session")
	}
	return prepareLoginSession(ctx, []*http.Cookie{token, csrfToken})
}

func prepareLoginSession(ctx context.Context, cookies []*http.Cookie) (*LoginSession, error) {
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(siteURL, cookies)
	var authenticated bool
	for _, cookie := range jar.Cookies(siteURL) {
		if cookie.Name == "MUSIC_U" && cookie.Value != "" {
			authenticated = true
			break
		}
	}
	if !authenticated {
		return nil, errors.New("no valid session cookie")
	}
	client := *httpClient
	client.Jar = jar
	req, err := http.NewRequestWithContext(ctx, "GET", apiBase+"/api/nuser/account/get", nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Profile *Profile `json:"profile"`
	}
	if err := doWithClient(&client, req, &res); err != nil {
		return nil, err
	}
	if res.Profile == nil || res.Profile.UserID <= 0 {
		return nil, errors.New("NetEase session has no account")
	}
	return &LoginSession{Profile: res.Profile, jar: jar}, nil
}

// Activate persists the accepted login and makes it the active session.
func (s *LoginSession) Activate() error {
	cookies := s.jar.Cookies(siteURL)
	var login, csrf string
	for _, cookie := range cookies {
		switch cookie.Name {
		case "MUSIC_U":
			login = cookie.Value
		case "__csrf":
			csrf = cookie.Value
		}
		cookie.Path = "/"
	}
	if err := ImportSession(login, csrf); err != nil {
		return err
	}
	httpClient.Jar.SetCookies(siteURL, append([]*http.Cookie{
		{Name: "__csrf", Path: "/", MaxAge: -1},
	}, cookies...))
	return nil
}

// Logout forgets the session at once, and ends it with NetEase too, which
// the listener need not wait for: another may sign in meanwhile, or the app
// quit.
func Logout() {
	diagf("sign out")
	session := httpClient.Jar.Cookies(siteURL)
	ClearSession()
	go endSession(session)
}

// endSession ends session with NetEase. What NetEase sets in its answer is
// left: the jar may hold another listener's session by now.
func endSession(session []*http.Cookie) {
	req, err := http.NewRequest("POST", apiBase+"/api/logout", nil)
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	for _, c := range session {
		req.AddCookie(c)
	}
	var status apiError
	_ = doWithClient(&http.Client{Timeout: httpClient.Timeout, Transport: httpClient.Transport}, req, &status)
}

// UserPlaylists returns the playlists a listener made, the liked songs
// first, and those they saved.
func UserPlaylists(uid int64) (made, saved []Playlist, err error) {
	all, err := allPlaylistPages(func(offset int) ([]Playlist, bool, error) {
		var res struct {
			Playlist []Playlist `json:"playlist"`
			More     bool       `json:"more"`
		}
		q := url.Values{"uid": {strconv.FormatInt(uid, 10)}, "limit": {strconv.Itoa(playlistPage)}, "offset": {strconv.Itoa(offset)}}
		if err := get("/api/user/playlist", q, &res); err != nil {
			return nil, false, err
		}
		return res.Playlist, res.More, nil
	})
	if err != nil {
		return nil, nil, err
	}
	for _, p := range all {
		if p.Subscribed {
			saved = append(saved, p)
		} else {
			made = append(made, p)
		}
	}
	return made, saved, nil
}

// playlistPage is how many of a listener's playlists NetEase sends at a
// time, and playlistPages how many times the app asks: past that, a list
// would take longer to load than anyone would scroll it.
const (
	playlistPage  = 200
	playlistPages = 25
)

// allPlaylistPages asks fetch for the pages of a listener's playlists, one
// after the other, until NetEase has no more. A playlist made or saved
// while the pages load can move one along into the next: it is kept once.
func allPlaylistPages(fetch func(offset int) ([]Playlist, bool, error)) ([]Playlist, error) {
	var out []Playlist
	seen := map[int64]bool{}
	for page := 0; page < playlistPages; page++ {
		lists, more, err := fetch(page * playlistPage)
		if err != nil {
			if page > 0 {
				// What came keeps: a list cut short beats none.
				return out, nil
			}
			return nil, err
		}
		for _, p := range lists {
			if !seen[p.ID] {
				seen[p.ID] = true
				out = append(out, p)
			}
		}
		if !more || len(lists) == 0 {
			break
		}
	}
	return out, nil
}

// RecommendedPlaylists returns the day's playlists picked for the listener.
func RecommendedPlaylists() ([]Playlist, error) {
	var res struct {
		Recommend []struct {
			Playlist
			Playcount float64 `json:"playcount"`
		} `json:"recommend"`
	}
	if err := get("/api/v1/discovery/recommend/resource", nil, &res); err != nil {
		return nil, err
	}
	out := make([]Playlist, len(res.Recommend))
	for i, r := range res.Recommend {
		out[i] = r.Playlist
		out[i].PlayCount = r.Playcount
	}
	return out, nil
}

// LikedIDs returns the songs a listener likes, in no order.
func LikedIDs(uid int64) ([]int64, error) {
	var res struct {
		Code int     `json:"code"`
		IDs  []int64 `json:"ids"`
	}
	if err := eapiPost("/api/song/like/get", map[string]any{"uid": strconv.FormatInt(uid, 10)}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: liked songs: code %d", res.Code)
	}
	return res.IDs, nil
}

// Play is a song the listener played, on one of their devices.
type Play struct {
	Track Track
	At    time.Time
	// Device is the system NetEase names the device by: iphone, android,
	// osx, pc, web…
	Device string
}

// RecentPlays returns the songs the listener played last, on any device
// signed in as them, the latest first.
func RecentPlays(limit int) ([]Play, error) {
	var res struct {
		Code int `json:"code"`
		Data struct {
			List []struct {
				Data     Track `json:"data"`
				PlayTime int64 `json:"playTime"` // milliseconds
				Terminal struct {
					OS string `json:"os"`
				} `json:"multiTerminalInfo"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := eapiPost("/api/play-record/song/list", map[string]any{"limit": limit}, &res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("netease: recent plays: code %d", res.Code)
	}
	plays := make([]Play, len(res.Data.List))
	songs := make([]Track, len(plays))
	for i, l := range res.Data.List {
		songs[i] = l.Data
		plays[i] = Play{At: time.UnixMilli(l.PlayTime), Device: l.Terminal.OS}
	}
	// They come without privileges, as the daily songs do.
	detailPrivileges(songs)
	for i := range plays {
		plays[i].Track = songs[i]
	}
	return plays, nil
}

// Like likes a song, adding it to the listener's liked songs, or unlikes it.
func Like(id int64, like bool) error {
	playlistEdits.Lock()
	defer playlistEdits.Unlock()
	return likeWith(weapiPost, id, like)
}

func likeRequest(id int64, like bool) (string, map[string]any) {
	return "/api/song/like", map[string]any{"trackId": strconv.FormatInt(id, 10), "like": strconv.FormatBool(like), "time": "3"}
}

func likeWith(post accountPost, id int64, like bool) error {
	var res struct {
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	path, data := likeRequest(id, like)
	if err := post(path, data, &res); err != nil {
		return err
	}
	if res.Code != 200 {
		return &RefusedError{Op: "like", Code: res.Code, Msg: cmp.Or(res.Msg, res.Message)}
	}
	return nil
}

// RefusedError is NetEase turning a request down, with the reason it gave.
type RefusedError struct {
	Op   string
	Code int
	Msg  string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("netease: %s: code %d %s", e.Op, e.Code, e.Msg)
}

// Reason returns the reason NetEase gave for refusing err, in its own words
// for the listener, or "" if it gave none.
func Reason(err error) string {
	var r *RefusedError
	if !errors.As(err, &r) {
		return ""
	}
	msg := strings.TrimSpace(r.Msg)
	// A reason is a short sentence; anything else is no message for anyone.
	if utf8.RuneCountInString(msg) > 40 || strings.ContainsAny(msg, "{}<>") {
		return ""
	}
	return msg
}
