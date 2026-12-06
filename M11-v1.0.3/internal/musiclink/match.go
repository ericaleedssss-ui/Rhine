package musiclink

import (
	"strings"
	"time"
	"unicode"

	"netease-music-mygo/internal/netease"
)

func normalized(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			r -= '！' - '!'
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Canonicalize verified cross-service credits, not arbitrary similar names.
func artistKey(name string) string {
	key := normalized(name)
	switch key {
	case "中岛美雪", "中島美雪":
		return "中島みゆき"
	default:
		return key
	}
}

// An exact title (including version qualifiers), the same artist credits and
// a close duration are required. Album agreement breaks otherwise close ties.
func match(song Song, tracks []netease.Track) netease.Track {
	title, album := normalized(song.Name), normalized(song.Album)
	artists := make(map[string]bool, len(song.Artists))
	for _, artist := range song.Artists {
		if key := artistKey(artist); key != "" {
			artists[key] = true
		}
	}
	var best netease.Track
	bestScore := 0
	tie := false
	for _, t := range tracks {
		if t.ID == 0 || !t.Playable() || title == "" || title != normalized(t.Name) || len(artists) == 0 || len(artists) != len(t.Artists) || song.Duration <= 0 || t.Duration <= 0 {
			continue
		}
		if delta := (time.Duration(t.Duration)*time.Millisecond - song.Duration).Abs(); delta > 3*time.Second {
			continue
		}
		sameArtists := true
		matched := make(map[string]bool, len(t.Artists))
		for _, credit := range t.Artists {
			key := artistKey(credit.Name)
			if !artists[key] || matched[key] {
				sameArtists = false
				break
			}
			matched[key] = true
		}
		if !sameArtists {
			continue
		}
		score := 1
		if album != "" && album == normalized(t.Album.Name) {
			score++
		}
		switch {
		case score > bestScore:
			best, bestScore, tie = t, score, false
		case score == bestScore && best.ID != t.ID:
			tie = true
		}
	}
	if tie {
		return netease.Track{}
	}
	return best
}
