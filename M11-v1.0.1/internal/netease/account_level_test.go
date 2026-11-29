package netease

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// Opening the account preview requests a level without parameters; adding CSRF must not panic.
func TestAccountLevelEmptyParameters(t *testing.T) {
	old := httpClient
	t.Cleanup(func() { httpClient = old })
	requested := false
	httpClient = &http.Client{Transport: browseTransport(func(r *http.Request) (*http.Response, error) {
		requested = true
		if r.URL.Path != "/weapi/user/level" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":200,"data":{"level":8,"progress":0.6},"full":false}`))}, nil
	})}
	level, err := ReadAccountLevel()
	if err != nil || !requested || level.Level == nil || *level.Level != 8 || level.Progress != .6 {
		t.Fatalf("level: %+v, requested: %v, error: %v", level, requested, err)
	}
}
