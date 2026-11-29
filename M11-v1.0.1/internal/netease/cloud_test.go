package netease

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// A song of the cloud drive plays whole, under its file's names where
// NetEase matched it to none, and a taken-down song in the drive too.
func TestCloudItemTrack(t *testing.T) {
	var it cloudItem
	raw := `{"simpleSong":{"id":0,"name":"","ar":[{"id":0,"name":null}],"al":{"id":0,"name":null},"privilege":{"id":0,"st":-200,"pl":0}},
		"songId":1234,"songName":"我的录音","artist":"某人","album":"现场","fileName":"rec.flac"}`
	if err := json.Unmarshal([]byte(raw), &it); err != nil {
		t.Fatal(err)
	}
	tr := it.track()
	if tr.ID != 1234 || tr.Name != "我的录音" || tr.ArtistNames() != "某人" || tr.Album.Name != "现场" {
		t.Fatalf("track %+v", tr)
	}
	if !tr.Playable() {
		t.Fatal("a song of the drive is not playable")
	}
	taken := Track{ID: 1, Privilege: &Privilege{ID: 1, St: -200, Pl: 0, Cs: true}}
	if !taken.Playable() {
		t.Fatal("a taken-down song in the drive is not playable")
	}
	taken.Privilege.Cs = false
	if taken.Playable() {
		t.Fatal("a taken-down song plays")
	}
}

// The drive follows pagination, keeps capacity metadata across pages, and ignores entries without an ID.
func TestCloudSongsPages(t *testing.T) {
	old := httpClient
	defer func() { httpClient = old }()
	httpClient = &http.Client{Transport: browseTransport(func(r *http.Request) (*http.Response, error) {
		query := r.URL.Query()
		if r.URL.Path != "/api/v1/cloud/get" || query.Get("limit") != "200" {
			t.Fatalf("unexpected cloud request %s", r.URL)
		}
		var body string
		switch query.Get("offset") {
		case "0":
			body = `{"code":200,"size":1073741824,"maxSize":"64424509440","hasMore":true,"data":[{"songId":44,"songName":"first"}]}`
		case "200":
			body = `{"code":200,"hasMore":false,"data":[{"songId":29,"songName":"second"},{"songId":0}]}`
		default:
			t.Fatalf("unexpected cloud offset %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	drive, err := CloudSongs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(drive.Songs) != 2 || drive.Songs[0].ID != 44 || drive.Songs[1].ID != 29 ||
		drive.Used != 1<<30 || drive.Max != 60<<30 {
		t.Fatalf("unexpected cloud drive: %+v", drive)
	}
}
