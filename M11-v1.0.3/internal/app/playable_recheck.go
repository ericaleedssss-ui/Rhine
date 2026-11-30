package app

import (
	"time"

	"netease-music-mygo/internal/netease"
)

var privilegeDetails = netease.SongDetails

const queueRecheckGap = 10 * time.Minute

func looksUnplayable(tr *netease.Track) bool {
	return tr.ID > 0 && tr.ProgramID == 0 && tr.LocalPath == "" && !tr.Playable()
}

func (a *app) askPrivileges(ids []int64, done func(map[int64]netease.Privilege)) {
	gen := a.accountScope.Current()
	go func() {
		byID := make(map[int64]netease.Privilege, len(ids))
		// Keep requests small and serial even for a large restored queue.
		for len(ids) > 0 {
			n := min(50, len(ids))
			songs, _ := privilegeDetails(ids[:n])
			ids = ids[n:]
			for _, song := range songs {
				if song.Privilege != nil {
					byID[song.ID] = *song.Privilege
				}
			}
		}
		a.post(func() {
			if gen == a.accountScope.Current() {
				a.pl.SetPrivileges(byID)
				if done != nil {
					done(byID)
				}
			}
		})
	}()
}

func (a *app) recheckQueue(force bool) {
	if a.profile == nil || a.pl == nil {
		return
	}
	now := time.Now()
	if !force && now.Sub(a.queueRechecked) < queueRecheckGap {
		return
	}
	queue := a.pl.Queue()
	if len(queue) == 0 {
		return
	}
	a.queueRechecked = now
	seen := make(map[int64]bool)
	var ids []int64
	for _, tr := range queue {
		if looksUnplayable(&tr) && !seen[tr.ID] {
			ids = append(ids, tr.ID)
			seen[tr.ID] = true
		}
	}
	if len(ids) != 0 {
		a.askPrivileges(ids, nil)
	}
}

func (a *app) playGrey(tr *netease.Track, play func()) {
	if !looksUnplayable(tr) {
		return
	}
	if a.profile == nil {
		a.say("unplayable", "请登录后检查这首歌的播放权限")
		return
	}
	id, intent, at := tr.ID, a.greyIntent, a.route
	req := a.requestPlay()
	a.askPrivileges([]int64{id}, func(byID map[int64]netease.Privilege) {
		privilege, found := byID[id]
		if found {
			tr.Privilege = &privilege
		}
		if a.greyIntent != intent || a.route != at || !a.acceptPlay(req) {
			return
		}
		switch {
		case tr.Playable():
			play()
		case !found:
			a.say("unplayable", "暂时无法检查这首歌的播放权限")
		case privilege.St < 0:
			a.say("unplayable", "这首歌暂无版权")
		default:
			a.say("unplayable", "这首歌需要 VIP 才能播放")
		}
	})
}
