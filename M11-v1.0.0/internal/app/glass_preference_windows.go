package app

import "golang.org/x/sys/windows/registry"

func systemGlassOpaque() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("EnableTransparency")
	return err == nil && enabled == 0
}
