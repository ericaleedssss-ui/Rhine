package netease

import (
	"fmt"
	"strings"
	"sync"
)

var RadarNames = []string{"私人雷达", "时光雷达", "乐迷雷达", "新歌雷达", "宝藏雷达", "神秘雷达"}

// RadarKind matches an exact name or final feed suffix, never a language variant.
func RadarKind(name string) int {
	name = strings.TrimSpace(strings.ReplaceAll(name, "｜", "|"))
	if i := strings.LastIndex(name, "|"); i >= 0 {
		name = strings.TrimSpace(name[i+1:])
	}
	for i, known := range RadarNames {
		if name == known {
			return i
		}
	}
	return -1
}

// RadarPlaylists discovers IDs through existing account feeds, then verifies the
// actual playlist name and tracks. Missing secondary radars are omitted.
func RadarPlaylists() ([]HomeRecommendation, error) {
	feed, _ := HomeRecommendations()
	lists, _ := RecommendedPlaylists()
	return resolveRadars(feed, lists, PlaylistDetail)
}

func resolveRadars(feed []HomeRecommendation, lists []Playlist, detail func(int64) (*Playlist, error)) ([]HomeRecommendation, error) {
	ids := []int64{3136952023, 5320167908, 5327906368, 5300458264, 5362359247, 5341776086}
	for _, item := range feed {
		if !item.Album {
			if kind := RadarKind(item.Title); kind >= 0 {
				ids[kind] = item.ID
			}
		}
	}
	for _, list := range lists {
		if kind := RadarKind(list.Name); kind >= 0 {
			ids[kind] = list.ID
		}
	}
	out := make([]HomeRecommendation, len(ids))
	var wg sync.WaitGroup
	for kind, id := range ids {
		if id == 0 {
			continue
		}
		wg.Add(1)
		go func(kind int, id int64) {
			defer wg.Done()
			pl, err := detail(id)
			if err != nil || pl == nil || RadarKind(pl.Name) != kind || len(pl.Tracks) == 0 {
				return
			}
			out[kind] = HomeRecommendation{ID: pl.ID, Key: fmt.Sprint("radar:", pl.ID), Title: RadarNames[kind], Cover: pl.Cover(), Tracks: pl.Tracks}
		}(kind, id)
	}
	wg.Wait()
	if out[0].ID == 0 {
		return nil, fmt.Errorf("私人雷达暂不可用，请稍后重试")
	}
	result := out[:0]
	for _, item := range out {
		if item.ID > 0 {
			result = append(result, item)
		}
	}
	return result, nil
}
