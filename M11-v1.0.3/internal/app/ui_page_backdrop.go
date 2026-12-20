package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

type pageBackdropState struct {
	shown, before *artwork
	page          route
	fromTrack     bool // the source is the current song, shared across pages
	changed       time.Time
	tint          ui.Color
	mix           float32
	veil          float32
}

// Every page except Home shares the playing cover. With no usable playing
// cover, an available page cover or avatar takes its place.
func (a *app) pageBackdrop(c *ui.Context) func(*ui.Painter, ui.Rect) {
	g := &a.pageWash
	if a.route.page == pageHome || a.art == nil {
		*g = pageBackdropState{}
		return nil
	}
	// followCover holds the last song's image while the next one loads.
	cover := a.npArt
	fromTrack := backdrop(cover) != nil
	if !fromTrack {
		url := a.pageArt()
		cover = a.art.get(music.SizedImage(url, 600), true)
		if url != "" && cover == nil && !g.fromTrack && g.page == a.route {
			cover = g.shown
		}
	}
	if backdrop(cover) == nil {
		*g = pageBackdropState{}
		return nil
	}
	canBlend := g.fromTrack && fromTrack || !g.fromTrack && g.page == a.route
	if !canBlend {
		g.before = nil
	}
	if cover != g.shown {
		if canBlend {
			g.before = g.shown
		}
		g.shown, g.changed = cover, c.Now()
	}
	g.page, g.fromTrack = a.route, fromTrack
	k := float32(1)
	if g.before != nil && a.motion != motionOff && !a.settings.PowerSaver && !c.Preferences().ReduceMotion {
		k = ui.EaseOut(clamp01(float32(c.Now().Sub(g.changed)) / float32(backdropFade)))
	}
	if k >= 1 {
		g.before = nil
	} else {
		c.AnimationFrame()
	}
	tint := g.shown.tint
	if g.before != nil {
		tint = g.before.tint.Mix(tint, k)
	}
	g.veil = 0
	if !a.pal.dark {
		tint = liftTint(tint)
		g.veil = coverVeil(g.shown)*k + coverVeil(g.before)*(1-k)
	}
	g.tint, g.mix = tint, k
	return g.paint(1)
}

// pageArt picks an image the page already knows about. Account artwork gives
// pages without covers a shared color after playback has been cleared.
func (a *app) pageArt() string {
	id := a.route.ref
	var url string
	var lists []music.Playlist
	switch a.route.page {
	case pagePlaylist:
		if pl := a.playlists[id]; pl != nil {
			url = a.playlistCover(pl)
		}
	case pageAlbum:
		if d := a.albums[id]; d != nil && d.album != nil {
			url = d.album.Album.ImageURL
		}
	case pagePodcast:
		if d := a.podcasts[id]; d != nil && d.show != nil {
			url = d.show.ImageURL
		}
	case pageArtist:
		if d := a.artists[id]; d != nil && d.page != nil {
			url = d.page.Artist.ImageURL
			if url == "" {
				url = d.page.Artist.WideURL
			}
		}
	case pageUser:
		if d := a.users[id]; d != nil && d.user != nil {
			url = d.user.ImageURL
		}
	case pagePlaylists:
		if d := a.playlistSquare.pages[a.playlistSquare.filter]; d != nil {
			lists = d.lists
		}
	case pageCharts:
		lists = a.charts
	case pagePodcasts:
		for _, pods := range [][]music.Show{a.podcastTab.subs, a.podcastTab.picks, a.podcastTab.hot} {
			for _, pod := range pods {
				if pod.ImageURL != "" {
					return pod.ImageURL
				}
			}
		}
	case pageDownloads:
		url = a.downloadArtURL()
	case pageDaily:
		if len(a.daily) > 0 {
			url = a.trackCover(&a.daily[0])
		}
	case pageRecent:
		if len(a.recent.played) > 0 {
			url = a.trackCover(&a.recent.played[0].Track.Track)
		}
	case pageCloud:
		if d := a.cloud.drive; a.profile != nil && d != nil && len(d.Tracks) > 0 {
			url = a.trackCover(&d.Tracks[0])
		}
	}
	for i := range lists {
		if cover := a.playlistCover(&lists[i]); cover != "" {
			return cover
		}
	}
	if url != "" {
		return url
	}
	switch a.route.page {
	case pagePlaylist, pageAlbum, pagePodcast, pageArtist:
		if url := a.heldCover(); url != "" {
			return url
		}
	}
	if a.profile != nil {
		return a.profile.ImageURL
	}
	return ""
}

// Both detail content and its comments use the same cover, wash and fade.
// Capture this frame's values, including for pages that are animating out.
func (g pageBackdropState) paint(strength float32) func(*ui.Painter, ui.Rect) {
	shown, before := backdrop(g.shown), backdrop(g.before)
	return func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, From: g.tint.Alpha(.28 * strength), To: g.tint.Alpha(.04 * strength)}, 0)
		if before != nil {
			p.ImageRegion(before, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(.32 * strength * (1 - g.mix))})
		}
		p.ImageRegion(shown, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(.32 * strength * g.mix)})
		if g.veil > 0.005 {
			p.Fill(r, white.Alpha(g.veil*strength), 0)
		}
	}
}

// coverLiftFrom is how light a cover may be, on the whole, before the light
// page lifts it; coverVeilMost is the most white it lays over the darkest.
const (
	coverLiftFrom = 0.6
	coverVeilMost = 0.5
)

// coverVeil is how much white lifts art, a cover the light page shows.
func coverVeil(art *artwork) float32 {
	if art == nil || art.backdrop == nil {
		return 0
	}
	d := clamp01((coverLiftFrom - art.light) / coverLiftFrom)
	return coverVeilMost * d
}

// liftTint is c, a cover's color laid over the light page, mixed with white
// until it is at least as light as a pastel: a black cover's grey would
// make the whole page dim.
func liftTint(c ui.Color) ui.Color {
	const least = 0.72
	l := luminance(c)
	if l >= least {
		return c
	}
	t := (least - l) / (1 - l)
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return ui.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}
