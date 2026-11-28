package player

import "testing"

// A resized system media cover replaces the size parameter while original retains other URL options.
func TestMediaArtworkURL(t *testing.T) {
	cover := "http://example.test/cover%20art.jpg?token=a&param=96y96"
	if url := mediaArtworkURL(cover, 1080); url != "https://example.test/cover%20art.jpg?param=1080y1080&token=a" {
		t.Fatalf("1080 cover = %q", url)
	}
	if url := mediaArtworkURL(cover, -1); url != "https://example.test/cover%20art.jpg?token=a" {
		t.Fatalf("original cover = %q", url)
	}
}
