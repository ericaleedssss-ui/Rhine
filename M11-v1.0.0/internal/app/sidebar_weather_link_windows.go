package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var sideNetworkHint = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetNetworkConnectivityHint")

func init() {
	sideWeatherLinkOffline = func() bool {
		if sideNetworkHint.Find() != nil {
			return false
		}
		// NL_NETWORK_CONNECTIVITY_HINT has two 32-bit enums, then three BOOLEANs.
		var hint [3]uint32
		result, _, _ := sideNetworkHint.Call(uintptr(unsafe.Pointer(&hint[0])))
		const noConnectivity = 1
		return result == 0 && hint[0] == noConnectivity
	}
}
