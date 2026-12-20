package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
)

func (a *app) playlistCoverKey(id string) string {
	userID := "0"
	if a.profile != nil && a.profile.ID != "" {
		userID = a.profile.ID
	}
	return fmt.Sprintf("playlist:%s:%s", userID, id)
}

func (a *app) playlistCover(pl *music.Playlist) string {
	if url := a.customCover(a.playlistCoverKey(pl.ID)); url != "" {
		return url
	}
	return pl.ImageURL
}

func (a *app) playlistImage(ref music.Ref, cover string) string {
	if url := a.customCover(a.playlistCoverKey(ref.ID)); url != "" {
		return url
	}
	return cover
}

func songCoverKey(path string) string {
	return "file:" + local.PathKey(path)
}

func (a *app) trackCover(tr *music.Track) string {
	return a.localCover(tr.LocalPath, tr.Album.ImageURL)
}

func (a *app) localCover(path, original string) string {
	if path != "" {
		if url := a.customCover(songCoverKey(path)); url != "" {
			return url
		}
	}
	return original
}

func (a *app) customCoverDir() string {
	return filepath.Join(filepath.Dir(a.settings.path), "custom-covers")
}

func (a *app) loadCustomCovers() map[string]string {
	if a.customCovers == nil {
		a.customCovers = map[string]string{}
		if a.settings.path != "" {
			if b, err := os.ReadFile(filepath.Join(a.customCoverDir(), "index.json")); err == nil {
				_ = json.Unmarshal(b, &a.customCovers)
			}
		}
		if a.customCovers == nil {
			a.customCovers = map[string]string{}
		}
	}
	return a.customCovers
}

func (a *app) customCover(key string) string {
	name := a.loadCustomCovers()[key]
	if name == "" || name != filepath.Base(name) || (filepath.Ext(name) != ".png" && filepath.Ext(name) != ".jpg") {
		return ""
	}
	return filepath.Join(a.customCoverDir(), name)
}

// Keep the existing picture until its replacement or removal is recorded.
func (a *app) saveCustomCover(key string, picture []byte, ext string) error {
	if a.settings.path == "" {
		return fmt.Errorf("没有数据文件夹")
	}
	dir := a.customCoverDir()
	old := a.customCover(key)
	covers := a.loadCustomCovers()
	prev := covers[key]
	var path string
	if len(picture) > 0 {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		f, err := os.CreateTemp(dir, "cover-*"+ext)
		if err != nil {
			return err
		}
		path = f.Name()
		_, writeErr := f.Write(picture)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(path)
			if writeErr != nil {
				return writeErr
			}
			return closeErr
		}
		covers[key] = filepath.Base(path)
	} else {
		delete(covers, key)
	}
	b, _ := json.Marshal(covers)
	if err := writeFileAtomic(filepath.Join(dir, "index.json"), b, 0o600); err != nil {
		if path != "" {
			_ = os.Remove(path)
		}
		if prev == "" {
			delete(covers, key)
		} else {
			covers[key] = prev
		}
		return err
	}
	if old != "" {
		_ = os.Remove(old)
	}
	return nil
}

func readCustomCover(path string) ([]byte, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if info.Size() > 20<<20 {
		return nil, "", fmt.Errorf("图片大小不能超过 20 MB")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, "", fmt.Errorf("请选择有效的 PNG 或 JPG 图片")
	}
	if config.Width > 8192 || config.Height > 8192 {
		return nil, "", fmt.Errorf("图片宽度和高度不能超过 8192 像素")
	}
	if _, _, err := image.Decode(bytes.NewReader(b)); err != nil {
		return nil, "", fmt.Errorf("无法读取图片")
	}
	if format == "jpeg" {
		return b, ".jpg", nil
	}
	return b, ".png", nil
}

func (a *app) coverActions(key, songPath string) []menuAction {
	apply := func(b []byte, ext, message string) {
		if err := a.saveCustomCover(key, b, ext); err != nil {
			a.toast = "无法保存封面：" + err.Error()
			return
		}
		if songPath != "" && a.pl != nil {
			a.pl.RefreshLocalArtwork(songPath)
		}
		a.toast = message
	}
	actions := []menuAction{{label: "更换封面…", do: func() {
		win := a.win
		go func() {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: win, Title: "选择封面图片",
				Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg"}}},
			})
			if err != nil || len(paths) == 0 {
				return
			}
			b, ext, err := readCustomCover(paths[0])
			a.post(func() {
				if a.quitting {
					return
				}
				if err != nil {
					a.toast = err.Error()
					return
				}
				apply(b, ext, "已更换 Rhine 本地封面")
			})
		}()
	}}}
	if a.customCover(key) != "" {
		actions = append(actions, menuAction{label: "恢复原封面", do: func() {
			apply(nil, "", "已恢复原封面")
		}})
	}
	return actions
}
