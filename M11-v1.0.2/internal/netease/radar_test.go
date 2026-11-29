package netease

import (
	"errors"
	"testing"
)

// Feed order, language variants and failures cannot put the wrong radar in a card.
func TestRadarResolution(t *testing.T) {
	feed := []HomeRecommendation{{ID: 77, Title: "今天从《曲目》听起｜神秘雷达"}, {ID: 88, Title: "华语私人雷达"}}
	detail := func(id int64) (*Playlist, error) {
		switch id {
		case 3136952023:
			return &Playlist{ID: id, Name: "今天从《曲目》听起|私人雷达", Tracks: []Track{{ID: 1}}}, nil
		case 5320167908:
			return nil, errors.New("offline")
		case 77:
			return &Playlist{ID: id, Name: "神秘雷达", Tracks: []Track{{ID: 2}}}, nil
		default:
			return &Playlist{ID: id, Name: "无关歌单", Tracks: []Track{{ID: 3}}}, nil
		}
	}
	items, err := resolveRadars(feed, nil, detail)
	if err != nil || len(items) != 2 || items[0].Title != "私人雷达" || items[1].Title != "神秘雷达" || items[1].ID != 77 {
		t.Fatalf("wrong resolution: %+v %v", items, err)
	}
	_, err = resolveRadars(nil, nil, func(int64) (*Playlist, error) { return nil, errors.New("offline") })
	if err == nil {
		t.Fatal("private failure created an empty radar strip")
	}
}
