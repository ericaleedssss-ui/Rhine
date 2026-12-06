//go:build !windows

package app

const clipboardLinkSupported = false

func clipboardSequence() uint32                          { return 0 }
func clipboardOwnedByRhine() bool                        { return false }
func readLinkClipboard(uintptr, uint32) (string, uint32) { return "", 0 }
