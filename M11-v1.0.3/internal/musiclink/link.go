// Package musiclink recognizes single-track share links and resolves them into
// this application's catalog. It does not retain clipboard or search history.
package musiclink

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
	"netease-music-mygo/internal/music"
)

type Platform string

const (
	NetEase Platform = "网易云音乐"
	QQ      Platform = "QQ 音乐"
	MaxText          = 32 << 10
)

var ErrUnavailable = errors.New("music link unavailable")

type Link struct {
	Platform Platform
	Original string
	id       string
	short    bool
}

type Song struct {
	Link     Link
	ID       string
	Name     string
	Artists  []string
	Album    string
	Cover    string
	Duration time.Duration
	ISRC     string
}

func (s Song) Query() string {
	return strings.TrimSpace(s.Name + " " + strings.Join(s.Artists, " "))
}

type Result struct {
	Song  Song
	Exact music.Track // confirmed catalog track, or zero
	Found bool        // search had candidates, including ambiguous matches
}

var urlInText = regexp.MustCompile(`(?i)https?://[^\s<>"'，。；、！？（）【】《》「」\x00-\x1f]+`)
var qqToken = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

// Find returns the first supported single-song link in a share message.
func Find(text string) (Link, bool) {
	if len(text) > MaxText {
		return Link{}, false
	}
	for _, raw := range urlInText.FindAllString(text, -1) {
		raw = strings.TrimRight(raw, ".,;!?)]}")
		if len(raw) > 4096 {
			continue
		}
		u, err := url.Parse(raw)
		if err == nil {
			if link, ok := identify(u); ok {
				return link, true
			}
		}
	}
	return Link{}, false
}

func readHost(u *url.URL) string {
	if (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Opaque != "" || u.Port() != "" {
		return ""
	}
	return strings.ToLower(u.Host)
}

func sharePlatform(u *url.URL) Platform {
	switch readHost(u) {
	case "163cn.tv", "music.163.com", "y.music.163.com", "m.music.163.com":
		return NetEase
	case "y.qq.com", "c.y.qq.com", "c6.y.qq.com", "i.y.qq.com":
		return QQ
	}
	return ""
}

func identify(u *url.URL) (Link, bool) {
	link := Link{Original: u.String(), Platform: sharePlatform(u)}
	path, query := strings.TrimSuffix(u.Path, "/"), u.Query()
	switch link.Platform {
	case NetEase:
		if readHost(u) == "163cn.tv" {
			link.short = path != "" && !strings.HasPrefix(path, "/.")
			break
		}
		if (path == "" || path == "/m") && strings.HasPrefix(u.Fragment, "/song?") {
			fragment, err := url.Parse(u.Fragment)
			if err == nil {
				path, query = fragment.Path, fragment.Query()
			}
		}
		switch path {
		case "/song", "/m/song", "/m/song.html":
			link.id = numericID(query.Get("id"))
		default:
			if id, ok := strings.CutPrefix(path, "/song/"); ok {
				link.id = numericID(id)
			}
		}
	case QQ:
		switch {
		case path == "/base/fcgi-bin/u", strings.HasPrefix(path, "/s/"):
			link.short = true
		case strings.HasPrefix(path, "/n/ryqq/songDetail/"):
			link.id = strings.TrimPrefix(path, "/n/ryqq/songDetail/")
		case strings.HasPrefix(path, "/n/yqq/song/"):
			link.id = strings.TrimSuffix(strings.TrimPrefix(path, "/n/yqq/song/"), ".html")
		case path == "/n/m/detail/song.html", path == "/n/m/detail/song", path == "/v8/playsong.html", path == "/song.html", path == "/n/ryqq/songDetail":
			link.id = query.Get("songmid")
			if link.id == "" {
				link.id = query.Get("mid")
			}
			if link.id == "" {
				link.id = query.Get("songid")
			}
			if link.id == "" {
				link.id = query.Get("id")
			}
		}
		if !qqToken.MatchString(link.id) {
			link.id = ""
		}
	}
	return link, link.short || link.id != ""
}

func numericID(raw string) string {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

type adapter interface {
	fetch(context.Context, Link) (Song, music.Track, error)
}

type Resolver struct {
	links   singleflight.Group
	songs   singleflight.Group
	resolve func(context.Context, Link) (Link, error)
	sources map[Platform]adapter
	search  func(context.Context, string) ([]music.Track, error)
	lookupSource func() music.Source
}

func NewResolver() *Resolver {
	r := &Resolver{
		resolve: expand,
	}
	r.sources = map[Platform]adapter{
		NetEase: neteaseAdapter{source: func() music.Source {
			if r.lookupSource == nil {
				return nil
			}
			return r.lookupSource()
		}},
		QQ: qqAdapter{},
	}
	r.search = func(ctx context.Context, query string) ([]music.Track, error) {
		if r.lookupSource == nil {
			return nil, ErrUnavailable
		}
		src := r.lookupSource()
		if src == nil {
			return nil, ErrUnavailable
		}
		res, err := src.Search(ctx, query, music.SearchTracks, 20, 0)
		if err != nil || res == nil {
			return nil, err
		}
		return res.Tracks, nil
	}
	return r
}

// SetSource registers the active music source used for catalog lookups and matching.
func (r *Resolver) SetSource(fn func() music.Source) {
	r.lookupSource = fn
}

// Resolve coalesces short-link lookups and then metadata/matching by song ID.
// One caller can leave without cancelling a shared request that another needs.
func (r *Resolver) Resolve(ctx context.Context, link Link, account uint64) (Result, error) {
	if link.short {
		v, err := wait(ctx, &r.links, link.Original, func(ctx context.Context) (any, error) {
			return r.resolve(ctx, link)
		})
		if err != nil {
			return Result{}, err
		}
		original := link.Original
		link = v.(Link)
		link.Original = original
	}
	key := strconv.FormatUint(account, 10) + "/" + string(link.Platform) + "/" + link.id
	v, err := wait(ctx, &r.songs, key, func(ctx context.Context) (any, error) {
		return r.lookup(ctx, link)
	})
	if err != nil {
		return Result{}, err
	}
	result := v.(Result)
	result.Song.Link = link
	return result, nil
}

func wait(ctx context.Context, group *singleflight.Group, key string, fn func(context.Context) (any, error)) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ch := group.DoChan(key, func() (any, error) {
		request, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		return fn(request)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-ch:
		return result.Val, result.Err
	}
}

func (r *Resolver) lookup(ctx context.Context, link Link) (Result, error) {
	source := r.sources[link.Platform]
	if source == nil || link.id == "" {
		return Result{}, ErrUnavailable
	}
	song, exact, err := source.fetch(ctx, link)
	if err != nil {
		return Result{}, err
	}
	if exact.ID != "" {
		return Result{Song: song, Exact: exact, Found: true}, nil
	}
	tracks, err := r.search(ctx, song.Query())
	if err != nil {
		// Metadata can still give the listener a usable query for a retry.
		return Result{Song: song}, nil
	}
	return Result{Song: song, Exact: match(song, tracks), Found: len(tracks) > 0}, nil
}
