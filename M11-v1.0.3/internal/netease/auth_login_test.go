package netease

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

// Verifying a pasted Cookie sends that Cookie to NetEase without altering the active session.
func TestPrepareCookieLoginLeavesActiveSessionAlone(t *testing.T) {
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: "active-session", Path: "/"}})
	httpClient = &http.Client{Jar: jar, Transport: browseTransport(func(req *http.Request) (*http.Response, error) {
		login, err := req.Cookie("MUSIC_U")
		if err != nil || login.Value != "candidate-session" {
			t.Fatal("account verification did not use the pasted session")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":200,"profile":{"userId":42}}`)),
		}, nil
	})}
	session, err := PrepareCookieLogin(context.Background(), "candidate-session", "")
	if err != nil || session.Profile.UserID != 42 {
		t.Fatalf("verifying the session returned %v, %v", session, err)
	}
	active := jar.Cookies(siteURL)
	if len(active) != 1 || active[0].Value != "active-session" {
		t.Fatal("verification changed the active session")
	}
}
