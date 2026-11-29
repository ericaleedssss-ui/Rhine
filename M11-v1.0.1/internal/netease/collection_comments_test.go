package netease

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A ranked page sends the provider's heat cursor and keeps total, metadata, and paging separate from the rows.
func TestCollectionRankedCommentsProtocol(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		path, data := eapiOpen(t, r.PostForm.Get("params"))
		if r.URL.Path != "/eapi/v2/resource/comments" || path != "/api/v2/resource/comments" || data["threadId"] != "A_PL_0_42" || data["sortType"] != float64(2) || data["pageNo"] != float64(2) || data["cursor"] != "normalHot#20" {
			t.Errorf("wrong ranked request: %s %s %v", r.URL.Path, path, data)
		}
		fmt.Fprint(w, `{"code":200,"data":{"totalCount":34,"hasMore":true,"comments":[{"commentId":27,"showFloorComment":{"replyCount":3},"ipLocation":{"location":"广东"}}]}}`)
	}))
	defer srv.Close()
	p, err := rankedCollectionComments(eapiAs{domain: srv.URL}, "A_PL_0_42", 2, 20)
	if err != nil || p.Total != 34 || !p.More || len(p.Latest) != 1 || p.Latest[0].Floor.ReplyCount != 3 || p.Latest[0].IPLocation.Location != "广东" {
		t.Fatalf("bad ranked response: %+v / %v", p, err)
	}
}

// A floor can return its cursor as a string; album heat respects zero and ignores missing or out-of-range scores.
func TestCollectionFloorAndAlbumHeat(t *testing.T) {
	old := httpClient
	t.Cleanup(func() { httpClient = old })
	httpClient = &http.Client{Transport: browseTransport(func(r *http.Request) (*http.Response, error) {
		var payload string
		switch r.URL.Path {
		case "/weapi/resource/comment/floor/get":
			if err := r.ParseForm(); err != nil || r.PostForm.Get("encSecKey") == "" {
				t.Errorf("bad Web API form: %v", err)
			}
			payload = `{"code":200,"data":{"time":"1700012345678","totalCount":4,"hasMore":true,"comments":[{"commentId":9,"content":"hey"}]}}`
		case "/api/v1/album/42":
			payload = `{"code":200,"album":{"id":42},"songs":[{"id":1,"pop":0,"popularity":92},{"id":2,"popularity":93.5},{"id":3},{"id":4,"pop":120}]}`
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	page, cursor, err := CommentReplies("R_AL_3_42", 21, -1)
	if err != nil || cursor != 1700012345678 || !page.More || len(page.Latest) != 1 || page.Latest[0].ID != 9 {
		t.Fatalf("bad floor: %+v / %d / %v", page, cursor, err)
	}
	album, err := albumTracks(42)
	if err != nil || len(album.Songs) != 4 {
		t.Fatalf("album %v / %v", album, err)
	}
	zero, known := album.SongHeat[1]
	if !known || zero != 0 || album.SongHeat[2] != 93.5 || len(album.SongHeat) != 2 {
		t.Fatalf("album heat %+v", album.SongHeat)
	}
}
