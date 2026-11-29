package player

import (
	"fmt"
	"net/url"
	"strings"

	"netease-music-mygo/internal/netease"
)

const maxMediaArtwork = 16 << 20

// SetMediaCoverSize selects the resolution sent to the system media session.
func (p *Player) SetMediaCoverSize(size int) {
	if size != 1080 && size != -1 {
		size = 600
	}
	if p.mediaCoverSize == size {
		return
	}
	p.mediaCoverSize = size
	if p.track == nil {
		return
	}
	p.presentMedia(p.track, p.Cover())
	p.refreshMediaArtwork()
}

func mediaArtworkURL(pic string, size int) string {
	u, err := url.Parse(pic)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return pic
	}
	u.Scheme = "https"
	q := u.Query()
	if size == -1 {
		q.Del("param")
	} else {
		q.Set("param", fmt.Sprintf("%dy%d", size, size))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Keep thumbnails at their usual size and publish the larger image only to SMTC.
func (p *Player) refreshMediaArtwork() {
	p.mediaCoverGen++
	track, size, gen, request := p.track, p.mediaCoverSize, p.gen, p.mediaCoverGen
	if track == nil || size == 0 || size == 600 {
		return
	}
	pic := track.Album.PicURL
	if !strings.HasPrefix(pic, "https://") && !strings.HasPrefix(pic, "http://") {
		return
	}
	go func() {
		b, err := netease.FetchLimited(mediaArtworkURL(pic, size), maxMediaArtwork)
		if err == nil {
			p.post(func() {
				if p.gen == gen && p.mediaCoverGen == request && p.track == track {
					p.presentMedia(track, b)
				}
			})
		}
	}()
}
