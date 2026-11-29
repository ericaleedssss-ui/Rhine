package netease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const diagMax = 2 << 20

var diag struct {
	sync.Mutex
	path string
	size int64
	file *os.File
}

// StartDiagLog enables the local request log in the app's data directory.
func StartDiagLog(version string) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	startDiagLog(filepath.Join(dir, "netease.log"), version)
}

func startDiagLog(path, version string) {
	diag.Lock()
	if diag.file != nil {
		diag.file.Close()
	}
	diag.file = nil
	diag.path, diag.size = path, 0
	if info, err := os.Stat(path); err == nil {
		diag.size = info.Size()
	}
	diag.Unlock()
	diagf("start version=%q", version)
}

// DiagLogPath returns the current local log path.
func DiagLogPath() string {
	diag.Lock()
	defer diag.Unlock()
	if diag.file == nil {
		return ""
	}
	return diag.path
}

// Log only application events and request metadata. Response text, errors
// with full URLs, and account, device and cookie values stay out of the file.
func diagf(format string, args ...any) {
	diag.Lock()
	defer diag.Unlock()
	if diag.path == "" {
		return
	}
	line := time.Now().Format("2006-01-02 15:04:05.000 ") + fmt.Sprintf(format, args...) + "\n"
	if diag.size+int64(len(line)) > diagMax {
		if diag.file != nil {
			diag.file.Close()
			diag.file = nil
		}
		old := diag.path + ".1"
		if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
			return
		}
		if err := os.Rename(diag.path, old); err != nil && !errors.Is(err, os.ErrNotExist) {
			return
		}
		diag.size = 0
	}
	if diag.file == nil {
		f, err := os.OpenFile(diag.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		diag.file = f
	}
	n, _ := diag.file.WriteString(line)
	diag.size += int64(n)
}

func diagRequest(method, path string, start time.Time, httpCode, apiCode int, outcome string) {
	diagf("%s %q http=%d code=%d %dms %s", method, path, httpCode, apiCode, time.Since(start).Milliseconds(), outcome)
}
