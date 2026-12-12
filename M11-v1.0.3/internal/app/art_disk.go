package app

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

const artDiskFileLimit = 8 << 20

var otherCacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"}, {100, "100 MB"}, {200, "200 MB"}, {500, "500 MB"}, {1024, "1 GB"},
}

// artDisk stores encoded artwork independently of the renderer's memory budget.
type artDisk struct {
	dir   string
	limit atomic.Int64
	mu    sync.Mutex
	size  int64
	epoch uint64
}

func newArtDisk(dir string, limit int64) *artDisk {
	d := &artDisk{dir: dir, size: -1}
	d.limit.Store(limit)
	return d
}

func otherCacheDir(folder string) string {
	if folder != "" {
		return filepath.Join(folder, "Rhine 图片缓存")
	}
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "covers")
}

func defaultArtDisk(folder string, mb int) *artDisk {
	dir := otherCacheDir(folder)
	if dir == "" {
		return nil
	}
	return newArtDisk(dir, int64(max(0, mb))<<20)
}

func (d *artDisk) path(url string) string {
	sum := sha256.Sum256([]byte(url))
	key := hex.EncodeToString(sum[:])
	return filepath.Join(d.dir, key[:2], key)
}

func (d *artDisk) read(url string) (data []byte, epoch uint64) {
	if d == nil || !(strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")) {
		return nil, 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.limit.Load() <= 0 {
		return nil, 0
	}
	path := d.path(url)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > artDiskFileLimit {
		return nil, d.epoch + 1
	}
	b, err := os.ReadFile(path)
	if err == nil {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return b, d.epoch + 1
}

func (d *artDisk) write(url string, b []byte, epoch uint64) {
	if epoch == 0 || len(b) == 0 || len(b) > artDiskFileLimit {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if epoch != d.epoch+1 || int64(len(b)) > d.limit.Load()/8 {
		return
	}
	if d.size < 0 {
		d.trimLocked(d.limit.Load())
	}
	path := d.path(url)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	var old int64
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		old = info.Size()
	}
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		return
	}
	d.size += int64(len(b)) - old
	if limit := d.limit.Load(); d.size > limit {
		d.trimLocked(limit * 9 / 10)
	}
}

func (d *artDisk) usage() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if limit := d.limit.Load(); d.size < 0 || d.size > limit {
		d.trimLocked(limit)
	}
	return d.size
}

func (d *artDisk) clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++ // requests from before Clear must not repopulate the cache
	d.trimLocked(0)
}

func (d *artDisk) setDir(dir string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dir == dir {
		return
	}
	d.epoch++
	d.trimLocked(0)
	if d.dir != "" {
		_ = os.Remove(d.dir)
	}
	d.dir = dir
	d.size = -1
}

// trimLocked removes only the image cache's own regular files, oldest first.
func (d *artDisk) trimLocked(keep int64) {
	type entry struct {
		path string
		size int64
		at   time.Time
	}
	var files []entry
	var total int64
	dirs, _ := os.ReadDir(d.dir)
	for _, dir := range dirs {
		prefix := dir.Name()
		if !dir.IsDir() || len(prefix) != 2 {
			continue
		}
		if _, err := hex.DecodeString(prefix); err != nil {
			continue
		}
		folder := filepath.Join(d.dir, prefix)
		entries, _ := os.ReadDir(folder)
		for _, file := range entries {
			name := file.Name()
			if len(name) != sha256.Size*2 || !strings.HasPrefix(name, prefix) {
				continue
			}
			if _, err := hex.DecodeString(name); err != nil {
				continue
			}
			if info, err := file.Info(); err == nil && info.Mode().IsRegular() {
				files = append(files, entry{filepath.Join(folder, name), info.Size(), info.ModTime()})
				total += info.Size()
			}
		}
	}
	if total > keep {
		slices.SortFunc(files, func(a, b entry) int { return a.at.Compare(b.at) })
		for _, file := range files {
			if total <= keep {
				break
			}
			if err := os.Remove(file.path); err == nil || os.IsNotExist(err) {
				total -= file.size
			}
		}
	}
	d.size = total
}
