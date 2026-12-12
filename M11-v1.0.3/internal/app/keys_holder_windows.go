package app

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// keyHolder says who holds the global keys Rhine could not register, where
// it can tell: another Rhine/Cloudy or NetEase's own player.
func keyHolder() string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	var names []string
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	self := uint32(os.Getpid())
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID != self {
			names = append(names, windows.UTF16ToString(e.ExeFile[:]))
		}
	}
	return holderOf(names)
}
