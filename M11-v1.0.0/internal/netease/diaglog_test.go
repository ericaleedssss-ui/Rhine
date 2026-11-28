package netease

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Request diagnostics remain bounded and exclude credentials, query values and response messages.
func TestRequestDiagnosticsRotateAndOmitValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "netease.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = f.Truncate(diagMax)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	startDiagLog(path, "test")
	t.Cleanup(func() { startDiagLog("", "") })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "response_cookie=secret-response-cookie")
		io.WriteString(w, `{"code":403,"message":"secret-response-message"}`)
	}))
	defer server.Close()
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/test?token=secret-query", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "session=secret-request-cookie")
	if err := do(req, &struct{}{}); err == nil {
		t.Fatal("the mock API response should report an error")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	log := string(got)
	if !strings.Contains(log, `GET "/api/test" http=200 code=403`) || strings.Contains(log, "secret-") {
		t.Fatalf("unexpected diagnostic content: %q", log)
	}
	if old, err := os.Stat(path + ".1"); err != nil || old.Size() != diagMax {
		t.Fatalf("original log not rotated: %v (%v)", old, err)
	}
}
