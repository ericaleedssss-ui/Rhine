package local

import (
	"path/filepath"
	"runtime"
	"strings"
)

// PathKey compares paths as the system does: Windows ignores case,
// the others do not.
func PathKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

// PathWithin compares paths lexically; it does not resolve symlinks.
func PathWithin(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
