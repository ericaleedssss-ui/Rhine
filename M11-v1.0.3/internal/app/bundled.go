package app

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"

	"netease-music-mygo/internal/plugin"
)

//go:embed bundled/netease.zip
var bundledNetEaseZip []byte

//go:embed bundled/netease.sig
var bundledNetEaseSig []byte

// bundledNetEase is the official NetEase plugin carried by Rhine, signed with
// Cloudy's release key so first launch works offline and updates normally from
// plugin.NetEaseRepo.
var bundledNetEase = plugin.Bundled{
	Repo: plugin.NetEaseRepo,
	Zip:  bundledNetEaseZip,
	Sig:  bundledNetEaseSig,
}

// settleNetEase unpacks the bundled NetEase plugin into dir before plugin
// discovery: on a first run (not yet seen), or to upgrade an older official
// copy. If the user already had NetEase and removed it (seen == true), it will
// not reinstall behind their back.
func settleNetEase(dir string, secrets plugin.Secrets, seen, offered bool) (bool, error) {
	if !seen {
		if _, err := os.Stat(filepath.Join(dir, accountSource)); err == nil {
			seen = true
		} else if secrets != nil {
			if _, err := secrets.Get(claimedMarker); err == nil {
				seen = true
			} else if !errors.Is(err, plugin.ErrSecretNotFound) {
				// Ignore keyring read errors when checking marker.
			}
		}
	}
	add := !seen && !offered
	if err := bundledNetEase.Settle(dir, add); err != nil {
		return seen, err
	}
	if _, err := os.Stat(filepath.Join(dir, accountSource)); err == nil {
		seen = true
	}
	return seen, nil
}

func (a *app) netEaseSeen() {
	if !a.settings.NetEaseSeen {
		a.settings.NetEaseSeen = true
		a.changed()
	}
}
