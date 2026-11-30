package app

import (
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// What is left of a batch of hearts is not sent as another account (#120).
func TestBatchLikesEndWithLogin(t *testing.T) {
	for _, pause := range []time.Duration{0, 50 * time.Millisecond} {
		a := newTestApp()
		a.profile = &netease.Profile{UserID: 1}
		a.liked = map[int64]bool{}
		oldPause := batchLikePause
		started, gate := make(chan int64, 9), make(chan bool)
		batchLikePause = pause
		restore := stubAccountWrites(func(w *netease.AccountWrites) {
			w.Like = func(id int64, _ bool) error { started <- id; <-gate; return nil }
		})
		a.likeAll([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}})
		<-started
		a.accountScope.Advance()
		gate <- true
		select {
		case id := <-started:
			t.Errorf("pause %v: song %d went to the next account", pause, id)
			gate <- true
		case <-time.After(300 * time.Millisecond):
		}
		restore()
		batchLikePause = oldPause
	}
}

// A batch goes through while the login stays.
func TestBatchLikesSendAll(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.liked = map[int64]bool{}
	oldPause := batchLikePause
	defer func() { batchLikePause = oldPause }()
	started := make(chan int64, 9)
	batchLikePause = time.Millisecond
	defer stubAccountWrites(func(w *netease.AccountWrites) { w.Like = func(id int64, _ bool) error { started <- id; return nil } })()
	a.likeAll([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}})
	for want := int64(1); want <= 3; want++ {
		select {
		case id := <-started:
			if id != want {
				t.Fatalf("sent %d, not %d", id, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("song %d was not sent", want)
		}
	}
}

// A playlist made as the account changes is not shown to the next, nor are
// songs added to it as that account.
func TestPlaylistCreatedForEarlierLogin(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	added := make(chan int64, 1)
	insert := func(pid int64, _ ...int64) error { added <- pid; return nil }
	a.naming.open, a.naming.busy = true, true
	gen := a.accountScope.Current()
	a.accountScope.Advance()
	a.playlistCreated(gen, &netease.Playlist{ID: 9}, nil, &netease.Track{ID: 1}, nil, insert)
	if len(a.mine) != 0 || a.playlists[9] != nil {
		t.Fatal("the next account has the earlier one's playlist")
	}
	select {
	case <-added:
		t.Fatal("a song was added as the next account")
	case <-time.After(100 * time.Millisecond):
	}

	a.naming.busy = true
	a.playlistCreated(a.accountScope.Current(), &netease.Playlist{ID: 9}, nil, &netease.Track{ID: 1}, nil, insert)
	select {
	case pid := <-added:
		if pid != 9 || len(a.mine) != 1 || a.route.id != 9 {
			t.Fatalf("added to %d, mine %d, route %+v", pid, len(a.mine), a.route)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the song was not added to the playlist made for it")
	}
}
