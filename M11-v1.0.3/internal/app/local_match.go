package app

import (
	"os"
	"strings"
	"unicode"

	"netease-music-mygo/internal/music"
)

type localIndex struct {
	ids    map[music.Ref]string
	byName map[string][]localCandidate
}

type localCandidate struct {
	path     string
	duration int64
}

const localMatchSlack = 2000

// noteLocalFiles publishes a snapshot for the playback loading goroutine.
func (a *app) noteLocalFiles() {
	idx := &localIndex{ids: map[music.Ref]string{}}
	if a.settings.PreferLocal {
		idx.byName = map[string][]localCandidate{}
	}
	add := func(tr music.Track, ref music.Ref, path string) {
		if path == "" {
			return
		}
		if !ref.IsZero() && ref.Source != music.Local {
			if idx.ids[ref] == "" {
				idx.ids[ref] = path
			}
			return
		}
		if idx.byName != nil && tr.Duration > 0 {
			if key := localMatchKey(tr); key != "" {
				idx.byName[key] = append(idx.byName[key], localCandidate{path, tr.Duration})
			}
		}
	}
	items := a.downloads
	if !a.downloadsLoaded {
		items, _ = a.downloadStore().Load()
	}
	for _, it := range items {
		add(it.Track, it.Track.Ref(), it.Path)
	}
	for _, root := range a.localLibrary.roots {
		for _, tr := range root.Tracks {
			add(tr, root.OnlineIDs[tr.ID], tr.LocalPath)
		}
	}
	a.localFiles.Store(idx)
}

func (a *app) localFileFor(tr music.Track) string {
	idx := a.localFiles.Load()
	if idx == nil {
		return ""
	}
	if exact := idx.ids[tr.Ref()]; exact != "" && availableLocalFile(exact) {
		return exact
	}
	if idx.byName == nil || tr.Duration <= 0 {
		return ""
	}
	var best localCandidate
	delta := int64(localMatchSlack + 1)
	for _, candidate := range idx.byName[localMatchKey(tr)] {
		d := max(candidate.duration-tr.Duration, tr.Duration-candidate.duration)
		if d < delta && availableLocalFile(candidate.path) {
			best, delta = candidate, d
		}
	}
	return best.path
}

func availableLocalFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// localMatchKey is a song's title and first artist, as a file's tags and
// NetEase may each write them: in any case, full-width or not, spaced
// anyhow. "" without either.
func localMatchKey(t music.Track) string {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	title, artist := localFold(t.Name), localFold(artist)
	if title == "" || artist == "" || artist == localFold("未知歌手") {
		return ""
	}
	return title + "\x00" + artist
}

// localFold folds a name for matching.
func localFold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '　':
			continue
		case r >= '！' && r <= '～':
			r -= 0xfee0 // full-width to half
		case unicode.IsSpace(r):
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
