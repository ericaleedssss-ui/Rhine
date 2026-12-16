package player

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/cmplx"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
	gomp3 "github.com/hajimehoshi/go-mp3"

	"netease-music-mygo/internal/beat"
	"netease-music-mygo/internal/netease"
)

// A download fetches a song as it plays: readers wait for the bytes they
// need, so playback starts with the first ones. The song comes into a file
// of the cache, which keeps it once it has all come in, and is read from
// there: the system holds what of it was read lately, rather than the
// app's memory, as much again as the song. Uncached songs use temporary
// files; only a failure to create or write one falls back to bounded memory.
type download struct {
	dropView func()
	// A shared decoder has its own cancellable view of the same bytes.
	// Cancelling it wakes only that reader, leaving playback's download alive.
	parent *download
	ctx    context.Context
	mu     sync.Mutex
	cond   sync.Cond
	file   *os.File // where the song is, or nil: then data
	data   []byte
	n      int64 // the bytes in so far
	size   int64 // expected, or 0 if unknown
	done   bool
	err    error
	cancel context.CancelFunc
	// part is the file's path until the cache keeps it, which keep does
	// once the song has all come in: the path it is at then.
	part string
	keep func(part string, n int64) (string, bool)
	// users counts what reads or writes the song: the stream decoding it,
	// until it closes, and the goroutine fetching it. The last to go
	// closes the file, and removes it unless the cache kept it.
	users  int
	closed bool
	// base is what stops every connection of the download, and url
	// where the song is: a reader that wants bytes far past what is in
	// has a connection of its own fetch them from there (jump), into
	// the file where they belong: ahead, which has brought in the bytes
	// from a0 up to a1. The head, on its way, takes them as it meets
	// them. noJump is set once the server would send no part of the
	// song, and jumpFails counts the connections ahead that failed.
	base      context.Context
	url       string
	ahead     *fetcher
	a0, a1    int64
	noJump    bool
	jumpFails int

	head        *fetcher
	rangeOK     bool
	durationMs  int64
	slowCuts    int
	lastSlowCut time.Time
	cushion     time.Duration
	waiting     time.Time
	hurried     uint64
}

// startDownload fetches url, of size bytes if known, into part, a file
// that keep keeps once it has all come in: or into memory, without one.
func startDownload(url string, size int64, part *os.File,
	keep func(string, int64) (string, bool)) *download {
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{size: size, cancel: cancel, users: 2, base: ctx, url: url}
	d.cond.L = &d.mu
	switch {
	case part != nil:
		d.file, d.part, d.keep = part, part.Name(), keep
	case size > 0:
		d.data = make([]byte, 0, prealloc(size))
	}
	head := &fetcher{head: true}
	hctx, stop := context.WithCancelCause(ctx)
	head.cancel = stop
	d.head = head
	go d.fetch(hctx, head, 0)
	return d
}

// maxPrealloc is the most memory set aside for a song before its bytes
// come in: the size it is said to be is the API's word, which a song that
// turns out longer only outgrows.
const maxPrealloc = 32 << 20

// maxMemoryDownload bounds playback's fallback when no file can be written.
// Failing the download is preferable to retaining an unbounded long episode.
const maxMemoryDownload = 32 << 20

var errDownloadMemory = errors.New("player: audio buffer is full; no writable temporary file")

func prealloc(size int64) int64 { return min(size, maxPrealloc) }

// downloaded returns a download that has all of b in already.
func downloaded(b []byte) *download {
	d := &download{data: b, n: int64(len(b)), size: int64(len(b)), done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

// opened returns a download that has all of the file f in already, of
// size bytes, as a song from the cache.
func opened(f *os.File, size int64) *download {
	d := &download{file: f, n: size, size: size, done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

type streamHTTPError struct {
	code   int
	status string
}

func (e *streamHTTPError) Error() string { return e.status }

// A fetcher is a connection fetching a download: its head, from the
// start, which brings in all of the song; or the one ahead
// (download.ahead), from where a reader jumped to, past what the head
// had brought in.
type fetcher struct {
	cancel  context.CancelCauseFunc
	head    bool                    // it brings in the head: only the head ends the download
	ended   bool                    // ahead, it reached the song's end
	request context.CancelCauseFunc // download.mu guards the active request
	starves []streamStarve
}

type streamStarve struct {
	at     time.Time
	offset int64
}

var errSlowConnection = errors.New("player: audio connection too slow")

const (
	slowStarves = 3
	slowWindow  = 40 * time.Second
	slowGap     = 6 * time.Second
	slowMax     = 4
)

// jumpGap is how far past what is in a reader must want bytes for a
// connection of its own to fetch them: nearer, the one that is coming
// gets there sooner than a new one would.
const jumpGap = 256 << 10

// jumpTries is how many connections ahead may fail before a download
// gives them up, and its readers wait for the head as they did.
const jumpTries = 3

// What put says of the bytes it took: more are wanted, the fetcher is
// to stop, or the song is whole.
const (
	putOn = iota
	putStop
	putWhole
)

// fetch fetches the song from byte from on, for f.
func (d *download) fetch(ctx context.Context, f *fetcher, from int64) {
	defer d.release()
	defer f.cancel(nil)
	const resumeAttempts = 2
	for attempt := 0; ; {
		next, err := d.fetchPart(ctx, f, from)
		if err == nil {
			return
		}
		d.mu.Lock()
		if errors.Is(err, errSlowConnection) && ctx.Err() == nil && !d.done && !d.noJump &&
			next < d.size && (f.head && next == d.n || d.ahead == f && next == d.a1) {
			d.mu.Unlock()
			from = next
			continue
		}
		resume := f.head && !d.done && !d.noJump && next > from && next == d.n &&
			next < d.size && attempt < resumeAttempts && ctx.Err() == nil
		if resume {
			d.mu.Unlock()
			from = next
			attempt++
			continue
		}
		if f.head && !d.done {
			d.done, d.err = true, err
		} else if d.ahead == f {
			d.ahead, d.a0, d.a1 = nil, 0, 0
			d.jumpFails++
		}
		d.cond.Broadcast()
		d.mu.Unlock()
		return
	}
}

// fetchPart returns the first missing byte after a broken response, so a
// range request can continue without discarding bytes already being decoded.
func (d *download) fetchPart(ctx context.Context, f *fetcher, from int64) (int64, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	d.mu.Lock()
	f.request, f.starves = cancel, f.starves[:0]
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		f.request = nil
		d.mu.Unlock()
		cancel(nil)
	}()
	idle := time.AfterFunc(20*time.Second, func() { cancel(context.DeadlineExceeded) })
	defer idle.Stop()
	// whole ends the download with all of the song in: the cache's, if
	// it is as long as promised.
	whole := func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if !d.done {
			if d.keep != nil && d.part != "" && (d.size <= 0 || d.n == d.size) {
				d.hand()
			}
			d.done = true
		}
		d.cond.Broadcast()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", d.url, nil)
	if err != nil {
		return from, err
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	want := http.StatusOK
	if from > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
		want = http.StatusPartialContent
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return from, cmp.Or(context.Cause(ctx), err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		if from > 0 && res.StatusCode == http.StatusOK {
			// The server sends the song only whole: no part of it is
			// asked for again.
			d.mu.Lock()
			d.noJump = true
			d.mu.Unlock()
		}
		return from, &streamHTTPError{code: res.StatusCode, status: res.Status}
	}
	if from > 0 {
		size := d.totalSize()
		wantRange := fmt.Sprintf("bytes %d-%d/%d", from, size-1, size)
		if res.Header.Get("Content-Range") != wantRange || (res.ContentLength >= 0 && res.ContentLength != size-from) {
			return from, errors.New("invalid audio content range")
		}
	} else if res.ContentLength > 0 {
		// The CDN's full response is authoritative when it advertises a length.
		d.mu.Lock()
		d.size = res.ContentLength
		d.mu.Unlock()
	}
	if res.StatusCode == http.StatusPartialContent || strings.EqualFold(res.Header.Get("Accept-Ranges"), "bytes") {
		d.mu.Lock()
		d.rangeOK = true
		d.mu.Unlock()
	}
	buf := make([]byte, 64<<10)
	at := from
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			idle.Reset(20 * time.Second)
			state, werr := d.put(f, buf[:n], at)
			at += int64(n)
			switch {
			case werr != nil:
				return from, werr
			case state == putStop:
				return at, nil
			case state == putWhole:
				whole()
				return at, nil
			}
		}
		if err == io.EOF {
			d.mu.Lock()
			if !f.head {
				// Ahead, at the song's end: the head, when it meets
				// what this brought in, has it all.
				if d.ahead == f {
					if d.a1 == d.size {
						f.ended = true
					} else {
						d.ahead, d.a0, d.a1 = nil, 0, 0
						d.jumpFails++
					}
				}
				d.cond.Broadcast()
				d.mu.Unlock()
				return at, nil
			}
			short := d.size > 0 && d.n < d.size
			d.mu.Unlock()
			if short {
				return at, io.ErrUnexpectedEOF
			}
			whole()
			return at, nil
		}
		if err != nil {
			return at, cmp.Or(context.Cause(ctx), err)
		}
	}
}

func (d *download) totalSize() int64 {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.size
}

// put adds b, the song's bytes from at on, which f fetched: to what is
// in, for the head, or to what is ahead. The head that meets what was
// fetched ahead takes it: and stops, leaving the connection ahead, if
// it still fetches, to bring in the rest as the head.
func (d *download) put(f *fetcher, b []byte, at int64) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done || (!f.head && d.ahead != f) {
		return putStop, nil
	}
	if d.size > 0 && at+int64(len(b)) > d.size && !f.head {
		return putStop, errors.New("audio range exceeds stream size")
	}
	if d.file != nil {
		if _, err := d.file.WriteAt(b, at); err != nil {
			if !f.head {
				return putStop, err
			}
			if err := d.toMemory(); err != nil {
				return putStop, err
			}
		}
	}
	if !f.head {
		d.a1 = at + int64(len(b))
		d.cond.Broadcast()
		return putOn, nil
	}
	if d.file == nil {
		if d.n+int64(len(b)) > maxMemoryDownload {
			return putStop, errDownloadMemory
		}
		if need := len(d.data) + len(b); need > cap(d.data) {
			next := make([]byte, len(d.data), min(maxMemoryDownload, max(need, 2*cap(d.data))))
			copy(next, d.data)
			d.data = next
		}
		d.data = append(d.data, b...)
	}
	d.n = max(d.n, at+int64(len(b)))
	state := putOn
	if a := d.ahead; a != nil && d.n >= d.a0 && a.ended {
		d.n = max(d.n, d.a1)
		d.ahead, d.a0, d.a1 = nil, 0, 0
		state = putWhole
	} else if a != nil && d.n >= d.a0 && d.a1 >= d.n && d.a1 > d.a0 {
		d.n = max(d.n, d.a1)
		d.ahead, d.a0, d.a1 = nil, 0, 0
		a.head, f.head = true, false
		d.head = a
		state = putStop
	}
	d.cond.Broadcast()
	return state, nil
}

// avail returns how many bytes are in from off on, without a gap. Its
// caller holds the lock.
func (d *download) avail(off int64) int64 {
	switch {
	case off < 0:
		return 0
	case off < d.n:
		return d.n - off
	case d.ahead != nil && off >= d.a0 && off < d.a1:
		return d.a1 - off
	}
	return 0
}

// pastEnd reports whether off is at or past the song's end, as the
// connection ahead found it: a reader there has all it will get, without
// waiting for the head to bring in what lies before (#123). Its caller
// holds the lock.
func (d *download) pastEnd(off int64) bool {
	return d.ahead != nil && d.ahead.ended && off >= d.a1
}

// jump has a connection of its own fetch the song from off on, if that
// is far past what is in and no connection ahead is about to get there:
// the listener jumped ahead in a song still coming in, and hears it from
// there without waiting for all that lies before. Its caller holds the
// lock.
func (d *download) jump(off int64) {
	if d.file == nil || d.size <= 0 || d.base == nil || d.done || d.noJump || d.jumpFails >= jumpTries || d.users <= 0 {
		return
	}
	if off < d.n+jumpGap || off >= d.size {
		return
	}
	if d.ahead != nil {
		if off >= d.a0 && off <= d.a1+jumpGap && (!d.ahead.ended || off < d.a1) {
			return
		}
		d.ahead.cancel(context.Canceled)
	}
	f := &fetcher{}
	ctx, stop := context.WithCancelCause(d.base)
	f.cancel = stop
	d.ahead, d.a0, d.a1 = f, off, off
	d.users++
	go d.fetch(ctx, f, off)
}

// waitAt waits until the n bytes from off on are in, or the download
// ended, and reports whether they are. The stream that plays, waiting
// far past what is in, has them fetched from there (jump).
func (d *download) waitAt(off, n int64) bool {
	view := d
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.avail(off) < n && !d.done && !d.pastEnd(off+d.avail(off)) && view.errContext() == nil {
		if view.parent == nil {
			d.jump(off)
		}
		d.cond.Wait()
	}
	return view.errContext() == nil && d.avail(off) >= n
}

// toMemory moves the song into memory from a file that takes no more, as
// on a full disk: it plays on, but is not kept. The caller holds d.mu.
func (d *download) toMemory() error {
	if d.n > maxMemoryDownload {
		return errDownloadMemory
	}
	d.data = make([]byte, d.n, max(prealloc(d.size), d.n))
	got, _ := d.file.ReadAt(d.data, 0)
	d.data = d.data[:got]
	d.n = int64(got)
	d.file.Close()
	os.Remove(d.part)
	d.file, d.part = nil, ""
	// What was fetched ahead was in the file only.
	if d.ahead != nil {
		d.ahead.cancel(context.Canceled)
		d.ahead, d.a0, d.a1 = nil, 0, 0
	}
	return nil
}

// hand gives the song, all in, to the cache, and reads it from where it
// is kept. The caller holds d.mu while the file is closed and reopened.
func (d *download) hand() {
	d.file.Close()
	path, ok := d.keep(d.part, d.n)
	f, err := os.Open(path)
	if err != nil {
		d.file, d.n, d.done, d.err = nil, 0, true, err
		return
	}
	d.file = f
	if ok {
		d.part = ""
	}
}

// Close stops the download and wakes its readers: the stream lets the
// song go.
func (d *download) Close() {
	if d.dropView != nil {
		d.dropView()
		return
	}
	d.cancel()
	d.mu.Lock()
	if !d.done {
		d.done, d.err = true, context.Canceled
	}
	d.cond.Broadcast()
	closed := d.closed
	d.closed = true
	d.mu.Unlock()
	if !closed {
		d.release()
	}
}

// share counts one more user of the song, as a second stream decoding
// it, unless it is gone already.
func (d *download) share() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users <= 0 {
		return false
	}
	d.users++
	return true
}

// release lets the song go for one of its users. With none left, nothing
// reads it any more: its file closes, and goes unless the cache kept it.
func (d *download) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users--; d.users > 0 {
		return
	}
	if d.file != nil {
		d.file.Close()
	}
	if d.part != "" {
		os.Remove(d.part)
	}
	d.file, d.data, d.n, d.part = nil, nil, 0, ""
	d.ahead, d.a0, d.a1 = nil, 0, 0
}

// Progress returns the share of the song downloaded so far.
func (d *download) Progress() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done && d.err == nil {
		return 1
	}
	if d.size <= 0 {
		return 0
	}
	return float64(d.n) / float64(d.size)
}

// waitFor waits until n bytes are in, or the download ended, and returns
// how many there are.
func (d *download) waitFor(n int64) int64 {
	view := d
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.n < n && !d.done && view.errContext() == nil {
		d.cond.Wait()
	}
	if view.errContext() != nil {
		return 0
	}
	return d.n
}

func (d *download) root() *download {
	if d.parent != nil {
		return d.parent
	}
	return d
}

func (d *download) errContext() error {
	if d.ctx != nil {
		return d.ctx.Err()
	}
	return nil
}

// readAt reads into b what is in from off, as much as fits. Its caller
// holds the lock.
func (d *download) readAt(b []byte, off int64) (int, error) {
	n := min(int64(len(b)), d.avail(off))
	if n <= 0 {
		return 0, nil
	}
	if d.file == nil {
		return copy(b, d.data[off:off+n]), nil
	}
	return d.file.ReadAt(b[:n], off)
}

// peek returns up to n bytes from off, as far as they are in.
func (d *download) peek(off int64, n int) []byte {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	b := make([]byte, n)
	got, _ := d.readAt(b, off)
	return b[:got]
}

// A window reads a download a piece at a time, for scanning it byte by
// byte without reading the file for each.
type window struct {
	dl  *download
	off int64
	b   []byte
}

// at returns up to n bytes from off, as far as they are in.
func (w *window) at(off int64, n int) []byte {
	if off < w.off || off+int64(n) > w.off+int64(len(w.b)) {
		w.off, w.b = off, w.dl.peek(off, max(n, 32<<10))
	}
	return w.b[off-w.off : min(int64(len(w.b)), off-w.off+int64(n))]
}

// A downloadReader reads a download from an offset, waiting for its bytes.
// It is no io.Seeker, so go-mp3 does not read the whole file up front to
// find where each frame starts.
type downloadReader struct {
	d    *download
	pos  int64
	read bool
}

// noteStarve is called with the download locked when the playback reader
// has consumed data and is waiting again. Each connection tracks its own
// rate so a seek never compares offsets from different responses.
func (d *download) noteStarve(pos int64, now time.Time) {
	if !d.rangeOK || d.noJump || d.durationMs <= 0 || d.size <= 0 {
		return
	}
	f, offset := d.head, d.n
	if d.ahead != nil && pos >= d.a0 && pos <= d.a1 {
		f, offset = d.ahead, d.a1
	}
	if f == nil || f.request == nil || offset <= 0 || offset >= d.size {
		return
	}
	keep := f.starves[:0]
	for _, previous := range f.starves {
		if now.Sub(previous.at) < slowWindow {
			keep = append(keep, previous)
		}
	}
	f.starves = append(keep, streamStarve{now, offset})
	if len(f.starves) < 2 {
		return
	}
	first := f.starves[0]
	elapsed := now.Sub(first.at).Seconds()
	if elapsed <= 0 || float64(offset-first.offset)/elapsed >= float64(d.size)*1000/float64(d.durationMs) {
		return
	}
	if elapsed >= 1 {
		d.cushion = min(12*time.Second, max(2*time.Second, d.cushion*2))
	}
	if len(f.starves) < slowStarves || now.Sub(d.lastSlowCut) < slowGap || d.slowCuts >= slowMax {
		return
	}
	d.slowCuts++
	d.lastSlowCut = now
	f.starves = f.starves[:0]
	f.request(errSlowConnection)
}

func (r *downloadReader) Read(p []byte) (int, error) {
	d := r.d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	waited := false
	hurried := d.hurried
	for d.avail(r.pos) <= 0 && !d.done && !d.pastEnd(r.pos) && r.d.errContext() == nil {
		if r.d.parent == nil {
			if r.read && !waited {
				d.waiting = time.Now()
				defer func() { d.waiting = time.Time{} }()
				d.noteStarve(r.pos, d.waiting)
			}
			d.jump(r.pos)
		}
		waited = true
		d.cond.Wait()
	}
	if waited && r.read && r.d.parent == nil && d.cushion > 0 && d.durationMs > 0 {
		want := int64(float64(d.size) * float64(d.cushion/time.Millisecond) / float64(d.durationMs))
		want = min(want, max(0, d.size-r.pos))
		if d.file == nil {
			want = min(want, max(0, maxMemoryDownload-r.pos))
		}
		if d.avail(r.pos) < want && !d.done && !d.pastEnd(r.pos+d.avail(r.pos)) {
			timedOut := false
			timer := time.AfterFunc(15*time.Second, func() { d.mu.Lock(); timedOut = true; d.cond.Broadcast(); d.mu.Unlock() })
			defer timer.Stop()
			for d.avail(r.pos) < want && !d.done && !d.pastEnd(r.pos+d.avail(r.pos)) && r.d.errContext() == nil && !timedOut && hurried == d.hurried {
				d.cond.Wait()
			}
		}
	}
	if err := r.d.errContext(); err != nil {
		return 0, err
	}
	if d.avail(r.pos) <= 0 {
		if d.pastEnd(r.pos) {
			return 0, io.EOF
		}
		if d.err != nil {
			return 0, d.err
		}
		return 0, io.EOF
	}
	n, err := d.readAt(p, r.pos)
	if n == 0 {
		return 0, cmp.Or(err, io.ErrUnexpectedEOF)
	}
	r.pos += int64(n)
	r.read = true
	return n, nil
}

// hurry releases a cushion wait on an explicit seek.
func (d *download) hurry() { d = d.root(); d.mu.Lock(); d.hurried++; d.cond.Broadcast(); d.mu.Unlock() }
func (d *download) dry(after time.Duration) bool {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.waiting.IsZero() && time.Since(d.waiting) >= after
}

func (s *checkedStream) whole() bool {
	dl, _ := s.source()
	if dl == nil {
		return false
	}
	d := dl.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done && d.err == nil && (d.size <= 0 || d.n >= d.size)
}

func (s *checkedStream) endFetched() bool {
	dl, _ := s.source()
	if dl == nil {
		return false
	}
	d := dl.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ahead != nil && d.ahead.ended
}

// A stream decodes a download for package audio, and measures the
// spectrum of what it decodes, for the visualizers: an MP3's or a FLAC's.
type stream interface {
	audio.Decoder
	Close() error
	// source returns the download decoded, and its spectrum.
	source() (*download, *spectrum)
}

// checkedStream preserves decode errors which audio.OnEnd otherwise reports
// in the same way as the natural end of a song.
type checkedStream struct {
	stream
	mu  sync.Mutex
	err error
}

func (s *checkedStream) Read(dst []float32) (int, error) {
	n, err := s.stream.Read(dst)
	if err != nil && err != io.EOF {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
	return n, err
}

func (s *checkedStream) Err() error {
	s.mu.Lock()
	err := s.err
	s.mu.Unlock()
	if err != nil {
		return err
	}
	dl, _ := s.source()
	dl.mu.Lock()
	defer dl.mu.Unlock()
	return dl.err
}

// openStream chooses a decoder from the audio header.
func openStream(dl *download, durationMs int64) (stream, error) {
	if dl.parent == nil && durationMs > 0 {
		dl.mu.Lock()
		dl.durationMs = durationMs
		dl.mu.Unlock()
	}
	off := id3Size(dl)
	if dl.waitFor(off+4) >= off+4 && string(dl.peek(off, 4)) == "fLaC" {
		return openFLACStream(dl)
	}
	dl.waitFor(off + 12)
	format := otherFormat(dl.peek(off, 12))
	if format == "" {
		return openMP3Stream(dl, durationMs)
	}
	var s stream
	var err error
	switch format {
	case "WAV":
		s, err = openWAVStream(dl)
	case "AIFF":
		s, err = openAIFFStream(dl)
	case "DSD":
		s, err = openDSDStream(dl)
	default:
		s, err = openOther(dl, durationMs, format)
	}
	if err != nil {
		root := dl.root()
		root.mu.Lock()
		failure := root.err
		root.mu.Unlock()
		if failure != nil {
			return nil, failure
		}
		if err := dl.errContext(); err != nil {
			return nil, err
		}
		return nil, &UnsupportedError{Format: format}
	}
	return s, nil
}

// openShared opens a second stream of what dl fetches, for decoding apart
// from what plays: it measures no spectrum, and closing it lets the song
// go for it alone, leaving the download to the stream that plays.
func openShared(dl *download, durationMs int64) (stream, error) {
	return openSharedContext(context.Background(), dl, durationMs)
}

func openSharedContext(ctx context.Context, dl *download, durationMs int64) (stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !dl.share() {
		return nil, errors.New("player: the song is gone")
	}
	view := &download{parent: dl, ctx: ctx}
	stop := context.AfterFunc(ctx, func() {
		dl.mu.Lock()
		dl.cond.Broadcast()
		dl.mu.Unlock()
	})
	view.dropView = sync.OnceFunc(func() {
		stop()
		dl.release()
	})
	s, err := openStream(view, durationMs)
	if err != nil {
		view.Close()
	}
	return s, err
}

func (d *download) spectrum(rate int, frames int64) *spectrum {
	if d.parent != nil {
		return nil
	}
	return newSpectrum(rate, frames)
}

// mp3Stream decodes a download for package audio, seeking by bytes: at a
// constant bit rate time and bytes are in proportion, and a variable bit
// rate file carries a table of contents (Xing or VBRI) that maps one to the
// other. It also measures the spectrum of what it decodes, for the
// visualizers.
type mp3Stream struct {
	dl      *download
	dec     *gomp3.Decoder
	rate    int
	frames  int64       // the song's length in frames, from its duration
	start   int64       // the first audio frame's byte, after the ID3 tag
	toc     []seekPoint // a VBR file's table of contents, or nil
	index   []int64     // the bytes MP3 frames start at, from start on, as far as read
	scan    int64       // where the frame after them starts, or -1 past the last
	spf     int64       // the frames of sound in each
	pos     int64       // the frame decoded next
	skip    int         // bytes of decoded audio to drop after a seek
	buf     []byte
	spec    *spectrum
	drop    func() // lets the download go, as the stream closes
	closeMu sync.Once
}

func openMP3Stream(dl *download, durationMs int64) (*mp3Stream, error) {
	s := &mp3Stream{dl: dl, drop: dl.Close}
	dec, err := gomp3.NewDecoder(&downloadReader{d: dl})
	if err != nil {
		return nil, err
	}
	s.dec, s.rate = dec, dec.SampleRate()
	s.frames = durationMs * int64(s.rate) / 1000
	s.start = id3Size(dl)
	s.scan = s.start
	s.toc = vbrTOC(dl, s.start)
	s.spec = dl.spectrum(s.rate, s.frames)
	return s, nil
}

// id3Size returns the length of the ID3v2 tag at the start of the file.
func id3Size(dl *download) int64 {
	dl.waitFor(10)
	b := dl.peek(0, 10)
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	size := int64(b[6]&0x7f)<<21 | int64(b[7]&0x7f)<<14 | int64(b[8]&0x7f)<<7 | int64(b[9]&0x7f)
	return 10 + size
}

func (s *mp3Stream) SampleRate() int { return s.rate }
func (s *mp3Stream) Channels() int   { return 2 }
func (s *mp3Stream) Len() int64      { return s.frames }

func (s *mp3Stream) Read(dst []float32) (int, error) {
	n := len(dst) / 2 * 4
	if cap(s.buf) < n {
		s.buf = make([]byte, n)
	}
	b := s.buf[:n]
	for s.skip > 0 {
		got, err := io.ReadFull(s.dec, b[:min(n, s.skip)])
		s.skip -= got
		if err != nil {
			s.skip = 0
		}
	}
	got, err := io.ReadFull(s.dec, b)
	got -= got % 4
	samples := got / 2
	for i := range samples {
		dst[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / (1 << 15)
	}
	frames := int64(samples / 2)
	s.spec.feed(s.pos, dst[:samples])
	s.pos += frames
	if samples > 0 {
		return samples, nil
	}
	if err == io.ErrUnexpectedEOF || err == nil {
		err = io.EOF
	}
	return 0, err
}

// preroll is how many frames of sound a seek decodes before the one asked
// for, and drops. An MP3 frame borrows bits from the frames before it, up
// to 511 bytes back, which at 128 kbps is two frames, and its sound
// overlaps theirs: the first few decoded from the middle of a file are
// noise, as loud as the loudest sound.
const preroll = 4 * 1152

func (s *mp3Stream) SetPosition(frame int64) error {
	off := s.start
	skip := min(frame, preroll)
	if k, ok := s.frameOf(frame); frame > preroll && ok {
		// Exact: from a frame early enough that the two before frame's,
		// whose sound overlaps it, have all the bits they borrow.
		j := max(0, k-2)
		for j > 0 && s.index[max(0, k-2)]-s.index[j] < reservoir {
			j--
		}
		off, skip = s.index[j], frame-j*s.spf
	} else if from := frame - preroll; from > 0 && s.frames > 0 {
		size := s.dl.totalSize()
		if size <= 0 {
			size = s.dl.waitFor(math.MaxInt64)
		}
		if size > s.start {
			frac := float64(from) / float64(s.frames)
			off = s.start + int64(float64(size-s.start)*frac)
			if s.toc != nil {
				off = tocOffset(s.toc, frac)
			}
			off = findFrame(s.dl, min(max(off, s.start), size-1))
		}
	}
	dec, err := gomp3.NewDecoder(&downloadReader{d: s.dl, pos: off})
	if err != nil {
		return err
	}
	s.dec, s.pos = dec, frame
	// Drop what comes before frame: the preroll, or near the start, all
	// of it from there.
	s.skip = int(skip) * 4
	return nil
}

// reservoir is how far back from its own an MP3 frame's bits may start,
// with room for the headers between: 511 bytes, as many frames as that is.
const reservoir = 640

// frameOf is the MP3 frame the sound's frame f is in, counted from the
// first, its byte in index: false where the bytes up to it are not all in
// yet, or are not frame after frame. It reads the headers on from where it
// last stopped, without waiting for any.
func (s *mp3Stream) frameOf(f int64) (k int64, ok bool) {
	if f < 0 {
		return 0, false
	}
	w := window{dl: s.dl}
	for s.scan >= 0 && (s.spf == 0 || int64(len(s.index)) <= f/s.spf) {
		h := w.at(s.scan, 4)
		if len(h) < 4 {
			break // not in yet
		}
		size := frameSize(h)
		if size <= 0 {
			// A tag at the end, or bytes no frame: no further.
			s.scan = -1
			break
		}
		if s.spf == 0 {
			s.spf = 1152
			if (h[1]>>3)&3 != 3 {
				s.spf = 576 // MPEG 2 and 2.5
			}
		}
		s.index = append(s.index, s.scan)
		s.scan += int64(size)
	}
	if s.spf == 0 {
		return 0, false
	}
	k = f / s.spf
	return k, k < int64(len(s.index))
}

func (s *mp3Stream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *mp3Stream) Close() error {
	s.closeMu.Do(s.drop)
	return nil
}

// findFrame returns the start of the first MP3 frame at or after off whose
// header the next frame's confirms, so that bytes that only look like one
// within the audio do not count.
func findFrame(dl *download, off int64) int64 {
	w := window{dl: dl}
	for tries := 0; tries < 64<<10; tries++ {
		if !dl.waitAt(off, 4) {
			return off
		}
		size := frameSize(w.at(off, 4))
		if size > 0 {
			dl.waitAt(off+int64(size), 4)
			next := w.at(off+int64(size), 4)
			if len(next) < 4 || frameSize(next) > 0 {
				return off
			}
		}
		off++
	}
	return off
}

var (
	bitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	rates      = [4]int{44100, 48000, 32000, 0}
)

// frameSize returns the length of the MPEG layer III frame whose header b
// starts with, or 0 if it starts with none.
func frameSize(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	version := (b[1] >> 3) & 3 // 3: MPEG 1, 2: MPEG 2, 0: MPEG 2.5
	layer := (b[1] >> 1) & 3   // 1: layer III
	if version == 1 || layer != 1 {
		return 0
	}
	bi, ri := b[2]>>4, (b[2]>>2)&3
	if bi == 0 || bi == 15 || ri == 3 {
		return 0
	}
	pad := int(b[2]>>1) & 1
	rate := rates[ri]
	switch version {
	case 3:
		return 144*bitratesV1[bi]*1000/rate + pad
	case 2:
		return 72*bitratesV2[bi]*1000/(rate/2) + pad
	default:
		return 72*bitratesV2[bi]*1000/(rate/4) + pad
	}
}

// The spectrum of a song, measured in chunks of fftSize frames as it
// decodes, a second ahead of what plays: the visualizers look up the
// chunk playing.

const (
	fftSize       = 1024
	Bands         = 24
	spectrumSlots = 512 // ~5.5 s at 96 kHz, ~11.9 s at 44.1 kHz (~56 KB fixed)
)

type spectrumSlot struct {
	chunk int64 // chunk index stored in this slot, or -1 if empty
	bands [Bands]float32
}

type spectrum struct {
	mu     sync.RWMutex
	rate   int
	slots  [spectrumSlots]spectrumSlot
	window [fftSize]float32
	acc    []float32 // mono samples of the chunk being filled
	accAt  int64     // its first frame
	edges  [Bands + 1]int
	fft    []complex128
	// The analysis (analysis.go): each channel's samples of the chunk
	// being filled, while it is measured, and its ring, made the first
	// time it is.
	accL, accR []float32
	an         atomic.Pointer[analyzer]
	// The tempo (bpm.go): what the beat follower hears, from which frame
	// and up to which, and the vote that holds it. beatMu guards them; the
	// pane reads the tempo shown and the beats, which keep their own lock,
	// without it.
	beatMu             sync.Mutex
	live               *beat.Live
	liveFrom, liveNext int64
	vote               tempoVote
	bpmVal, bpmConf    atomic.Uint64
	beats              beatRing
}

// analyzer returns the analysis's ring, or nil if none was measured.
func (s *spectrum) analyzer() *analyzer { return s.an.Load() }

func newSpectrum(rate int, _ int64) *spectrum {
	s := &spectrum{rate: rate, accAt: -1}
	for i := range s.slots {
		s.slots[i].chunk = -1
	}
	for i := range s.window {
		s.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	// Bands spaced evenly in pitch, from 40 Hz to 14 kHz.
	lo, hi := math.Log(40), math.Log(14000)
	for i := range s.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/Bands)
		s.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(s.edges); i++ {
		s.edges[i] = max(s.edges[i], s.edges[i-1]+1)
	}
	s.fft = make([]complex128, fftSize)
	return s
}

// feed takes stereo samples decoded from frame at, unless the stream
// measures no spectrum.
func (s *spectrum) feed(at int64, stereo []float32) {
	if s == nil {
		return
	}
	if s.accAt < 0 || at != s.accAt+int64(len(s.acc)) {
		// The start, or a seek: begin a chunk at a chunk's boundary, and
		// what the tempo was heard from is of another place.
		s.forget()
		s.acc = s.acc[:0]
		s.accL, s.accR = s.accL[:0], s.accR[:0]
		if an := s.an.Load(); an != nil {
			an.cut()
		}
		skip := (fftSize - at%fftSize) % fftSize
		if int(skip)*2 >= len(stereo) {
			s.accAt = -1
			return
		}
		stereo = stereo[skip*2:]
		at += skip
		s.accAt = at
	}
	on := analyzing.Load()
	if on && s.an.Load() == nil {
		s.an.Store(newAnalyzer(s.rate))
	}
	if on {
		// The tempo follows the sound as it is decoded.
		s.follow(stereo, at)
	}
	for i := 0; i+1 < len(stereo); i += 2 {
		s.acc = append(s.acc, (stereo[i]+stereo[i+1])/2)
		if on {
			s.accL = append(s.accL, stereo[i])
			s.accR = append(s.accR, stereo[i+1])
		}
		if len(s.acc) == fftSize {
			chunk := s.accAt / fftSize
			s.analyze(chunk)
			// Begun part way into the chunk, it waits for the next.
			if on && len(s.accL) == fftSize {
				s.an.Load().analyze(chunk, s.accL, s.accR, &s.window)
			}
			s.accAt += fftSize
			s.acc = s.acc[:0]
			s.accL, s.accR = s.accL[:0], s.accR[:0]
		}
	}
}

func (s *spectrum) analyze(chunk int64) {
	if chunk < 0 {
		return
	}
	for i, v := range s.acc {
		s.fft[i] = complex(float64(v*s.window[i]), 0)
	}
	fft(s.fft)
	var bands [Bands]float32
	for b := range Bands {
		var sum float64
		for k := s.edges[b]; k < s.edges[b+1]; k++ {
			sum += cmplx.Abs(s.fft[k])
		}
		mag := sum / float64(s.edges[b+1]-s.edges[b]) / (fftSize / 4)
		// Higher bands carry less energy: tilt them up, as the ear hears.
		mag *= 1 + float64(b)/6
		db := 20 * math.Log10(mag+1e-9)
		bands[b] = float32(math.Max(0, math.Min(1, (db+60)/52)))
	}
	s.mu.Lock()
	slot := &s.slots[chunk%spectrumSlots]
	slot.chunk = chunk
	slot.bands = bands
	s.mu.Unlock()
}

// at returns the bands of frame, or false if not measured.
func (s *spectrum) at(frame int64) ([Bands]float32, bool) {
	if frame < 0 {
		return [Bands]float32{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := frame / fftSize
	slot := &s.slots[c%spectrumSlots]
	if slot.chunk != c {
		return [Bands]float32{}, false
	}
	return slot.bands, true
}

// fft transforms x in place; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}

// write adds b after what is in, as the head does.
func (d *download) write(b []byte) error {
	d.mu.Lock()
	at := d.n
	d.mu.Unlock()
	_, err := d.put(&fetcher{head: true}, b, at)
	return err
}
