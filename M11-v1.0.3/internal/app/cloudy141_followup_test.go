package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
)

// Matching prefers the exact ID, tolerates full-width titles, and excludes a different-length recording.
func TestCloudy141LocalMatch(t *testing.T) {
	a := testDownloadApp(t)
	file := func(name string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name+".flac")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	seed := fixtureTrack(37, music.Track{Name: "Ｗｏｎｄｅｒ", Artists: []music.Artist{{Name: "音乐人"}}, Duration: 200000})
	exact, match, live := file("exact"), file("match"), file("live")
	first := fixtureTrack(-1, music.Track{Name: "Wonder", Artists: seed.Artists, Duration: seed.Duration, LocalPath: match})
	second := fixtureTrack(-2, music.Track{Name: seed.Name, Artists: seed.Artists, Duration: 220000, LocalPath: live})
	a.localLibrary.roots = []musicRoot{{Tracks: []music.Track{first, second}}}
	a.noteLocalFiles()
	if got := a.localFileFor(seed); got != "" {
		t.Fatalf("matched by name with the option disabled: %q", got)
	}
	a.settings.PreferLocal = true
	a.noteLocalFiles()
	if got := a.localFileFor(seed); got != match {
		t.Fatalf("matched %q, want %q", got, match)
	}
	a.downloads = []download.Item{{Track: seed, Path: exact}}
	a.noteLocalFiles()
	if got := a.localFileFor(seed); got != exact {
		t.Fatalf("matched %q, want the downloaded track", got)
	}
	if err := os.Remove(exact); err != nil {
		t.Fatal(err)
	}
	if got := a.localFileFor(seed); got != match {
		t.Fatalf("missing download overshadowed a matching file: %q", got)
	}
	seed.Duration = 300000
	if got := a.localFileFor(seed); got != "" {
		t.Fatalf("matched a different recording: %q", got)
	}
}

// Cancelling the cloud dialog keeps the batch selected. Confirming submits the uploaded file's ID.
func TestCloudy141CloudDeleteConfirmation(t *testing.T) {
	a := testDownloadApp(t)
	a.profile = &music.Account{ID: "7"}
	a.settings.Motion = "off"
	a.route = route{page: pageCloud}
	a.startSongsBatch()
	tr := fixtureTrack(99, music.Track{Name: "示例"})
	a.batch.selected[tr.Key()] = true
	open := func() {
		a.cloud.deletion = cloudDelete{
			open: true, ids: []string{"900"},
			tracks: []music.Track{tr},
		}
	}
	sent := make(chan []string, 1)
	old := deleteCloud
	t.Cleanup(func() { deleteCloud = old })
	deleteCloud = func(ids []string) ([]string, error) {
		sent <- ids
		return ids, nil
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.cloudDeleteDialog(c)
	}, 880, 580)
	open()
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.cloud.deletion.open || !a.batch.selected[tr.Key()] || a.cloud.deletion.busy {
		t.Fatal("cancel changed the selection or started deletion")
	}
	open()
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, sent, "delete request"); !slices.Equal(got, []string{"900"}) {
		t.Fatalf("sent %v", got)
	}
}

// Shortcut recording distinguishes the keypad keys from the digit row and punctuation.
func TestCloudy141KeypadShortcuts(t *testing.T) {
	for _, tc := range []struct {
		key    ui.Key
		keypad bool
		want   string
	}{
		{ui.Key1, false, "Ctrl+1"},
		{ui.Key1, true, "Ctrl+Num1"},
		{ui.KeyEqual, true, "Ctrl+NumAdd"},
		{ui.KeyMultiply, true, "Ctrl+NumMult"},
	} {
		got, ok := shortcutFromEvent(ui.InputEvent{Key: tc.key, Keypad: tc.keypad, Mods: ui.Ctrl})
		if !ok || got != tc.want {
			t.Errorf("key %v, keypad %v: %q, want %q", tc.key, tc.keypad, got, tc.want)
		}
	}
}

func TestCloudy141FollowupFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save frames")
	}
	a := testDownloadApp(t)
	a.settings.Motion = "off"
	a.settings.HomeGlass = true
	a.settings.DownloadDirs, a.settings.DownloadName = "{artist}/{album}", "{disc}-{track} {title}"
	a.route = route{page: pageAlbum, ref: accountRef("42")}
	coverURL := "cover-followup"
	sideExampleCover(a, coverURL, ui.Hex("#b27170"), ui.Hex("#252440"))
	song := fixtureTrack(94, music.Track{Name: "示例歌曲", Duration: 200000, Explicit: true, Artists: []music.Artist{{Name: "示例歌手"}}, Album: music.Album{ID: "42", ImageURL: coverURL}})
	a.albums[accountRef("42")] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: "42", Name: "示例专辑", ImageURL: coverURL}, Tracks: []music.Track{song}}}
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	save := func(name string) {
		tt.Frame()
		tt.Advance(time.Second)
		writeNavigationFrame(t, tt, filepath.Join(dir, name+".png"))
	}
	save("cover-veil-off")
	a.settings.TopVeil = true
	save("cover-veil-on")
	tt.SetDark(true)
	save("cover-veil-dark")
	tt.SetDark(false)
	a.settingsOpen, a.settingsTab = true, settingsStorage
	save("download-layout")
	a.settingsTab = settingsAbout
	save("about-at-minimum")
	a.settingsOpen = false
	a.pl.Restore(player.Session{Queue: []music.Track{song}, Order: []int{0}})
	a.npPane, a.nowPlaying = paneAnalysis, true
	t.Cleanup(func() { player.SetAnalyzing(false) })
	save("analysis-at-minimum")
}
