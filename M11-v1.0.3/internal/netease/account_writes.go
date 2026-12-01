package netease

import (
	"context"
	"net/http"
)

// AccountWrites sends related edits with the credentials that were current
// when the operation was chosen. Late requests and their response cookies
// cannot act on, or change, the next session.
type AccountWrites struct {
	Like           func(int64, bool) error
	CreatePlaylist func(string) (*Playlist, error)
	AddToPlaylist  func(int64, ...int64) error
}

func SnapshotAccountWrites() AccountWrites {
	cookies := append([]*http.Cookie{}, httpClient.Jar.Cookies(siteURL)...)
	post := func(path string, data map[string]any, out any) error {
		return eapiSend(context.Background(), eapiAs{cookies: cookies}, path, data, out)
	}
	web := func(path string, data map[string]any, out any) error { return webAPIWith(cookies, path, data, out) }
	return AccountWrites{
		Like: func(id int64, like bool) error {
			playlistEdits.Lock()
			defer playlistEdits.Unlock()
			return likeWith(web, id, like)
		},
		CreatePlaylist: func(name string) (*Playlist, error) { return createPlaylistWith(post, name) },
		AddToPlaylist: func(pid int64, ids ...int64) error {
			playlistEdits.Lock()
			defer playlistEdits.Unlock()
			return manipulateWith(web, "add", pid, ids)
		},
	}
}

// accountPost lets a multi-step edit keep the same credentials for retries.
type accountPost func(path string, data map[string]any, out any) error
