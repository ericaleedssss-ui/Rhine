package netease

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// Read-only verification of dynamic playlist IDs with an existing login; never log credentials.
func TestRadarDiscoveryLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE not set")
	}
	b, err := os.ReadFile(os.Getenv("RHINE_RADAR_SESSION"))
	if err != nil {
		t.Fatal("session unavailable")
	}
	for _, part := range strings.Split(string(b), ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			httpClient.Jar.SetCookies(siteURL, []*http.Cookie{{Name: name, Value: value, Path: "/"}})
		}
	}
	for _, id := range []int64{3136952023, 5320167908, 5327906368, 5300458264, 5362359247, 5341776086, 8402996200} {
		pl, err := PlaylistDetail(id)
		if err != nil {
			t.Logf("ID=%d ERROR=%v", id, err)
			continue
		}
		t.Logf("ID=%d name=%s trackCount=%d tracks=%d trackIDs=%d", pl.ID, pl.Name, pl.TrackCount, len(pl.Tracks), len(pl.TrackIDs))
		for i, tr := range pl.Tracks[:min(5, len(pl.Tracks))] {
			t.Logf("  %d. %s — %s", i+1, tr.Name, tr.ArtistNames())
		}
	}
	items, err := RadarPlaylists()
	if err != nil || len(items) != 6 {
		t.Fatalf("six radar integration: count=%d err=%v", len(items), err)
	}
	for _, item := range items {
		t.Logf("integrated %s id=%d songs=%d", item.Title, item.ID, len(item.Tracks))
	}
}
