package app

import (
	"path/filepath"
	"strings"
)

// holderOf is who, of the programs named, would hold Rhine's keys: another
// Rhine or Cloudy before NetEase's player, for they take the same defaults.
func holderOf(names []string) string {
	cloudy, netease := false, false
	for _, n := range names {
		n = strings.ToLower(strings.TrimSuffix(filepath.Base(n), filepath.Ext(n)))
		switch {
		case n == "rhine" || n == "rhine-m11" || strings.HasPrefix(n, "rhine "):
			return "另一个 Rhine"
		case n == "cloudy" || strings.HasPrefix(n, "cloudy "):
			cloudy = true
		case n == "cloudmusic":
			netease = true
		}
	}
	if cloudy {
		return "Cloudy"
	}
	if netease {
		return "网易云音乐"
	}
	return ""
}
