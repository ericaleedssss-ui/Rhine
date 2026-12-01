package app

import (
	"strings"
	"time"

	"netease-music-mygo/internal/discord"
	"netease-music-mygo/internal/netease"
)

// Optional product ID, set by a Rhine release build or in settings.
var discordAppID string

func (a *app) closePresence() {
	if a.presence != nil {
		a.presence.Close()
		a.presence = nil
		a.presenceID = ""
	}
}

func (a *app) syncPresence() {
	id := strings.TrimSpace(a.settings.DiscordAppID)
	if id == "" {
		id = discordAppID
	}
	if !a.settings.DiscordPresence || !validDiscordID(id) {
		a.closePresence()
		return
	}
	if a.presenceID != id {
		a.closePresence()
		a.presence = discord.New(id)
		a.presenceID = id
	}
	tr := a.pl.Current()
	if tr == nil || !a.pl.Playing() || !a.pl.Ready() {
		a.presence.Set(nil)
		return
	}
	a.presence.Set(presenceOf(tr, a.pl.Position(), a.pl.Speed(), time.Now()))
}

func validDiscordID(id string) bool {
	return len(id) >= 17 && len(id) <= 20 && strings.IndexFunc(id, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// presenceOf is what Discord shows of tr, at pos at now, played at speed.
func presenceOf(tr *netease.Track, pos time.Duration, speed float64, now time.Time) *discord.Activity {
	act := &discord.Activity{Title: tr.Name, Artists: tr.ArtistNames(), Album: tr.Album.Name}
	if act.Album == act.Title {
		// A single: its name is there already.
		act.Album = ""
	}
	if pic := netease.Sized(tr.Album.PicURL, 512); strings.HasPrefix(pic, "https://") {
		act.Cover = pic
	}
	if speed <= 0 {
		speed = 1
	}
	heard := func(d time.Duration) time.Duration { return time.Duration(float64(d) / speed) }
	act.Start = now.Add(-heard(pos))
	if length := tr.Length(); length > pos {
		act.End = now.Add(heard(length - pos))
	}
	return act
}
