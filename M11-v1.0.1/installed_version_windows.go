package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func refreshInstalledVersion(version string) {
	const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.rhine.music`
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir, err := os.Stat(filepath.Dir(exe))
	if err != nil {
		return
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	location, _, err := key.GetStringValue("InstallLocation")
	if err != nil || !filepath.IsAbs(location) {
		return
	}
	installed, err := os.Stat(location)
	if err != nil || !os.SameFile(dir, installed) {
		return
	}
	if previous, _, err := key.GetStringValue("DisplayVersion"); err == nil && previous != version {
		_ = key.SetStringValue("DisplayVersion", version)
	}
}
