package app

// sinkWindow places the floating window behind normal app windows.
func sinkWindow(hwnd uintptr) {
	if hwnd != 0 {
		const bottom = 1
		const keepGeometryAndFocus = 0x0001 | 0x0002 | 0x0010 | 0x0200
		procSetWindowPosTray.Call(hwnd, bottom, 0, 0, 0, 0, keepGeometryAndFocus)
	}
}
