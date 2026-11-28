package player

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// A truncated response resumes at the first missing byte using the CDN's size.
func TestDownloadResumesInterruptedRange(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 1000)
	split := len(payload) / 3
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Range") {
		case "":
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.Write(payload[:split])
		case fmt.Sprintf("bytes=%d-", split):
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", split, len(payload)-1, len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[split:])
		default:
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}
	}))
	defer srv.Close()
	dl := startDownload(srv.URL, int64(len(payload)+100), nil, nil)
	defer dl.Close()
	got, err := io.ReadAll(&downloadReader{d: dl})
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("resume read %d of %d bytes: %v", len(got), len(payload), err)
	}
}

// A seek can read a distant range before the original download fills the gap.
func TestDownloadSeekAhead(t *testing.T) {
	const size, off = 2 << 20, 1 << 20
	payload := make([]byte, size)
	for i := range payload {
		payload[i] = byte(i ^ (i >> 9))
	}
	for _, mode := range []string{"range", "no range", "wrong offset"} {
		t.Run(mode, func(t *testing.T) {
			unblock, gotRange := make(chan struct{}), make(chan string, 3)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if rg := r.Header.Get("Range"); rg != "" {
					gotRange <- rg
					switch mode {
					case "range":
						w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off, size-1, size))
						w.WriteHeader(http.StatusPartialContent)
						w.Write(payload[off:])
					case "wrong offset":
						w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off+1, size-1, size))
						w.WriteHeader(http.StatusPartialContent)
						w.Write(payload[off+1:])
					default:
						w.WriteHeader(http.StatusOK)
					}
					return
				}
				w.Write(payload[:64<<10])
				w.(http.Flusher).Flush()
				select {
				case <-unblock:
					w.Write(payload[64<<10:])
				case <-r.Context().Done():
				}
			}))
			defer srv.Close()
			part, err := os.Create(filepath.Join(t.TempDir(), "seek.part"))
			if err != nil {
				t.Fatal(err)
			}
			dl := startDownload(srv.URL, size, part, nil)
			defer dl.Close()
			result := make(chan error, 1)
			go func() {
				got := make([]byte, 96<<10)
				_, err := io.ReadFull(&downloadReader{d: dl, pos: off}, got)
				if err == nil && !bytes.Equal(got, payload[off:off+len(got)]) {
					err = fmt.Errorf("read corrupt data after seeking")
				}
				result <- err
			}()
			select {
			case rg := <-gotRange:
				if rg != fmt.Sprintf("bytes=%d-", off) {
					t.Fatal(rg)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no request at the seek target")
			}
			if mode != "range" {
				close(unblock)
			}
			select {
			case err := <-result:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("seek did not land")
			}
			if mode == "range" {
				close(unblock)
			}
			if _, err := io.Copy(io.Discard, &downloadReader{d: dl}); err != nil {
				t.Fatal(err)
			}
			if dl.Progress() != 1 {
				t.Fatalf("incomplete download: %.3f", dl.Progress())
			}
		})
	}
}

// A throttled connection is cut and its replacement continues exactly at the received byte.
func TestSlowStreamReconnectsAtReceivedByte(t *testing.T) {
	payload := bytes.Repeat([]byte("abcd"), 4096)
	const split = 1024
	seen := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Range")
		seen <- header
		switch header {
		case "":
			w.Header().Set("Accept-Ranges", "bytes")
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.Write(payload[:split])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "bytes=1024-":
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", split, len(payload)-1, len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[split:])
		default:
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}
	}))
	defer srv.Close()
	dl := startDownload(srv.URL, int64(len(payload)), nil, nil)
	defer dl.Close()
	if dl.waitFor(split) != split {
		t.Fatal("the first response did not arrive")
	}
	dl.mu.Lock()
	dl.durationMs = 1000
	tick := time.Now()
	for i := range slowStarves {
		dl.noteStarve(split, tick.Add(time.Duration(i)*time.Second))
	}
	cuts := dl.slowCuts
	dl.mu.Unlock()
	if cuts != 1 {
		t.Fatalf("reconnections %d, want 1", cuts)
	}
	data, err := io.ReadAll(&downloadReader{d: dl})
	if err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("received %d of %d bytes: %v", len(data), len(payload), err)
	}
	if first, resumed := <-seen, <-seen; first != "" || resumed != "bytes=1024-" {
		t.Fatalf("requests %q then %q", first, resumed)
	}
}
