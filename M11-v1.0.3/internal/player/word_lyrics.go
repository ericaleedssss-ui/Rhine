package player

import (
	"context"
	"strings"
	"time"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/wordlyrics"
)

type wordLyricsState struct {
	enabled bool
	own     bool
	base    []lyrics.Line
	request *wordLyricsRequest
}

type wordLyricsRequest struct{ cancel context.CancelFunc }

func (s *wordLyricsState) cancelLookup() {
	if s.request != nil {
		s.request.cancel()
		s.request = nil
	}
}

var findWordLyrics = wordlyrics.Find

// SetMoreWords enables a secondary word-timed source for the current and future tracks.
func (p *Player) SetMoreWords(enabled bool) {
	s := &p.wordLyrics
	if s.enabled == enabled {
		return
	}
	s.enabled = enabled
	if enabled {
		p.findWordLyrics()
		return
	}
	s.cancelLookup()
	if p.lyricsLoaded {
		p.lyrics = s.base
		if p.Changed != nil {
			p.Changed()
		}
	}
}

func (p *Player) findWordLyrics() {
	s := &p.wordLyrics
	if !s.enabled || s.own || s.request != nil || p.lyricsLoading || !p.lyricsLoaded || !canFindWordLyrics(p.track, s.base) {
		return
	}
	track, base, lookup := p.track, s.base, findWordLyrics
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	request := &wordLyricsRequest{cancel: cancel}
	s.request = request
	gen := p.gen
	go func() {
		found := lookupWordLyrics(ctx, track, base, lookup)
		p.post(func() {
			// An explicitly canceled request may finish after the option
			// was turned back on, even for the same track.
			if gen != p.gen || s.request != request {
				return
			}
			defer cancel()
			s.request = nil
			if ctx.Err() != nil || len(found) == 0 {
				return
			}
			p.lyrics = found
			if p.Changed != nil {
				p.Changed()
			}
		})
	}()
}

func lookupWordLyrics(ctx context.Context, track *netease.Track, base []lyrics.Line, lookup func(context.Context, wordlyrics.Song) ([]lyrics.Line, string)) []lyrics.Line {
	song := wordlyrics.Song{ID: track.ID, Name: track.Name, Length: track.Length()}
	for _, artist := range track.Artists {
		song.Artists = append(song.Artists, artist.Name)
	}
	found, _ := lookup(ctx, song)
	if ctx.Err() != nil || len(found) == 0 {
		return nil
	}
	return lyrics.KeepTranslations(found, base)
}

func canFindWordLyrics(track *netease.Track, lines []lyrics.Line) bool {
	if track == nil || track.ID <= 0 || track.ProgramID != 0 || track.LocalPath != "" {
		return false
	}
	if len(lines) == 0 {
		return track.Privilege != nil && track.Privilege.Cs
	}
	if lyrics.IsPlain(lines) {
		return false
	}
	for _, line := range lines {
		if line.Timed || strings.Contains(line.Text, "纯音乐，请欣赏") || strings.TrimSpace(line.Text) == "暂无歌词" {
			return false
		}
	}
	return true
}
