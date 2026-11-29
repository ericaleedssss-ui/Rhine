//go:build !windows

package app

func initialTrayIcon(icon []byte) []byte { return icon }

func (a *app) syncTrayIcon() {}
