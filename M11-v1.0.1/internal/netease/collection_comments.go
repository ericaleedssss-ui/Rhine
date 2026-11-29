package netease

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// CollectionHotComments reads NetEase's ranked list. The legacy endpoint's
// hotComments preview is often empty even when the ranked list isn't.
func CollectionHotComments(thread string, page, limit int) (*Comments, error) {
	return rankedCollectionComments(eapiAs{}, thread, page, limit)
}

func rankedCollectionComments(as eapiAs, thread string, page, limit int) (*Comments, error) {
	var res struct {
		Code int `json:"code"`
		Data *struct {
			Rows  []Comment `json:"comments"`
			Total int       `json:"totalCount"`
			More  bool      `json:"hasMore"`
		} `json:"data"`
	}
	err := eapiSend(context.Background(), as, "/api/v2/resource/comments", map[string]any{
		"threadId": thread, "sortType": 2, "pageNo": page, "pageSize": limit,
		"showInner": true, "cursor": "normalHot#" + strconv.Itoa((page-1)*limit),
	}, &res)
	if err != nil {
		return nil, err
	}
	if res.Code != 200 || res.Data == nil {
		return nil, errors.New("ranked comments unavailable")
	}
	return &Comments{Latest: res.Data.Rows, Total: res.Data.Total, More: res.Data.More}, nil
}

// CommentReplies reads a comment's floor, with the last page's time as cursor.
func CommentReplies(thread string, parent, cursor int64) (*Comments, int64, error) {
	var res struct {
		Code int `json:"code"`
		Data *struct {
			Rows  []Comment   `json:"comments"`
			Total int         `json:"totalCount"`
			More  bool        `json:"hasMore"`
			Time  json.Number `json:"time"`
		} `json:"data"`
	}
	err := webAPI("/api/resource/comment/floor/get", map[string]any{
		"threadId": thread, "parentCommentId": strconv.FormatInt(parent, 10), "time": cursor, "limit": 20,
	}, &res)
	if err != nil {
		return nil, 0, err
	}
	if res.Code != 200 || res.Data == nil {
		return nil, 0, errors.New("comment replies unavailable")
	}
	next, _ := res.Data.Time.Int64()
	return &Comments{Latest: res.Data.Rows, Total: res.Data.Total, More: res.Data.More}, next, nil
}

// CollectionLatestComments extends offset paging with the provider's before-time cursor.
func CollectionLatestComments(thread string, offset, limit int, before int64) (*Comments, error) {
	var res Comments
	rid := thread[strings.LastIndexByte(thread, '_')+1:]
	if err := webAPI("/api/v1/resource/comments/"+thread, map[string]any{
		"rid": rid, "offset": offset, "limit": limit, "beforeTime": before,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}
