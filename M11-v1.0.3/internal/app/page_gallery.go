package app

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The pictures kept for the main window's background (#222): a gallery of
// them, in a pane that grows out of 设置 → 外观 → 自定义背景, each shown as
// the window would look over it, to choose one, add another or delete one.

// pageImageItem is a picture kept for the background: the copy in the
// app's data, and what the listener's file was called.
type pageImageItem struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

// pageGallery is the gallery's state: open, the picture asked to be
// deleted and when (a second click deletes it), and the pictures' small
// copies for its previews, by path.
type pageGallery struct {
	open      bool
	thumbs    map[string]*pageThumb
	thumbBusy map[string]bool
	thumbSeen map[string]time.Time // when each preview was last asked for (trimPageThumbs)
	deleting  string
	undo      *pageImageItem
}

// pageThumb is a picture of the gallery small, as it is and blurred.
type pageThumb struct {
	sharp  *ui.Bitmap
	failed bool
}

// pageThumbLong is how many pixels across a picture's preview keeps.
const pageThumbLong = 480

// pageImages are the pictures kept, the one chosen among them: one chosen
// before there was a gallery is kept in it.
func (a *app) pageImages() []pageImageItem {
	s := &a.settings
	if s.PageImage != "" && !slices.ContainsFunc(s.PageImages, func(it pageImageItem) bool { return it.Path == s.PageImage }) {
		s.PageImages = append(s.PageImages, pageImageItem{Path: s.PageImage, Label: s.PageImageLabel})
	}
	return s.PageImages
}

// pageThumbOf is the preview of the picture at path, loaded off the main
// thread the first time it is asked for: nil until it is.
func (a *app) pageThumbOf(path string) *pageThumb {
	g := &a.pageGallery
	if t := g.thumbs[path]; t != nil {
		if g.thumbSeen == nil {
			g.thumbSeen = map[string]time.Time{}
		}
		g.thumbSeen[path] = time.Now()
		return t
	}
	if g.thumbBusy[path] || a.win == nil {
		return nil
	}
	if g.thumbBusy == nil {
		g.thumbBusy, g.thumbs, g.thumbSeen = map[string]bool{}, map[string]*pageThumb{}, map[string]time.Time{}
	}
	g.thumbBusy[path] = true
	go func() {
		t := readPageThumb(path)
		a.post(func() {
			delete(g.thumbBusy, path)
			if slices.ContainsFunc(a.settings.PageImages, func(item pageImageItem) bool { return item.Path == path }) {
				g.thumbs[path], g.thumbSeen[path] = t, time.Now()
			}
		})
	}()
	return nil
}

// readPageThumb reads the picture at path small, as it is and blurred.
func readPageThumb(path string) *pageThumb {
	_, img, err := readPagePicture(path)
	if err != nil {
		return &pageThumb{failed: true}
	}
	small := fitImage(img, pageThumbLong)
	return &pageThumb{sharp: ui.NewBitmap(small)}
}

// pickPageImage asks for pictures for the main window's background, keeps
// a copy of each in the app's data and the gallery, and chooses the first.
func (a *app) pickPageImage() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "添加背景图片", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		var kept []pageImageItem
		failed := false
		for _, p := range paths {
			to, err := keepPageImage(p)
			if err != nil {
				failed = true
				continue
			}
			kept = append(kept, pageImageItem{Path: to, Label: filepath.Base(p)})
		}
		a.post(func() { a.addPageImages(kept, failed) })
	}()
}

// addPageImages keeps pictures in the gallery, and chooses the first.
func (a *app) addPageImages(kept []pageImageItem, failed bool) {
	if failed {
		a.toast = "有图片读取失败，请换一张"
	}
	if len(kept) == 0 {
		return
	}
	a.pageImages()
	a.settings.PageImages = append(a.settings.PageImages, kept...)
	a.choosePageImage(kept[0].Path)
}

// choosePageImage makes the kept picture at path the background, or none
// if "".
func (a *app) choosePageImage(path string) {
	s := &a.settings
	// The picture there was fades out as none is chosen.
	a.pageImgOut = pageImageState{}
	if path == "" && s.PageImage != "" && a.pageImg.bmp != nil && a.pageImg.path == s.PageImage {
		a.pageImgOut = a.pageImg
	}
	s.PageImage, s.PageImageLabel = path, ""
	for _, it := range a.pageImages() {
		if it.Path == path {
			s.PageImageLabel = it.Label
		}
	}
	a.pageImg = pageImageState{}
	a.loadPageImage()
	a.changed()
}

// setPageImage makes path the background picture, or none if "".
func (a *app) setPageImage(path string) { a.choosePageImage(path) }

// deletePageImage takes the picture at path out of the gallery and deletes
// its copy; the background it was is none then.
func (a *app) deletePageImage(path string) {
	s := &a.settings
	list := a.pageImages()
	s.PageImages = slices.DeleteFunc(slices.Clone(list), func(it pageImageItem) bool { return it.Path == path })
	if s.PageImage == path {
		a.choosePageImage("")
	} else {
		a.changed()
	}
	delete(a.pageGallery.thumbs, path)
	if isKeptPageImage(path) {
		time.AfterFunc(8*time.Second, func() {
			a.post(func() {
				if !slices.ContainsFunc(a.settings.PageImages, func(item pageImageItem) bool { return item.Path == path }) {
					go os.Remove(path)
				}
				if a.pageGallery.undo != nil && a.pageGallery.undo.Path == path {
					a.pageGallery.undo = nil
				}
			})
		})
	}
}

// isKeptPageImage says path is a copy the app keeps, which it may delete,
// not a picture of the listener's own.
func isKeptPageImage(path string) bool {
	dir, err := mygo.App.Path(mygo.PathUserData)
	return err == nil && strings.EqualFold(filepath.Clean(filepath.Dir(path)), filepath.Clean(dir)) &&
		strings.HasPrefix(filepath.Base(path), pageImageName+"-")
}

// keepPageImage copies the picture at from into the app's data, under a
// name of its own.
func keepPageImage(from string) (string, error) {
	b, _, err := readPagePicture(from)
	if err != nil {
		return "", err
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(from))
	to := filepath.Join(dir, pageImageName+"-"+strconv.FormatInt(time.Now().UnixNano(), 36)+ext)
	if err := os.WriteFile(to, b, 0o644); err != nil {
		return "", err
	}
	return to, nil
}

// pageImageRows keeps the gallery and its controls in Rhine's material settings.
func (a *app) pageImageRows(k *settingsKit) {
	c, s := k.c, &a.settings
	g := &a.pageGallery
	on := s.PageImage != ""
	k.navDisclosure("page-gallery", "背景图片", "为主界面选择自己的图片", "自定义背景 添加图片 图片显示程度 模糊图片", &g.open, func() {
		ui.Column(c.Key("images")).Padding(4, 16, 12, 16).Gap(8).Children(func() {
			ui.Row(c.Key("image-actions")).Gap(8).Children(func() {
				if k.button("page-image-add", "添加图片", iconPlus, false, false).Clicked() {
					a.pickPageImage()
				}
				if k.button("page-image-none", "不使用", nil, !on, false).Clicked() {
					a.choosePageImage("")
				}
				if g.undo != nil && k.button("page-image-undo", "撤销移除", nil, false, false).Clicked() {
					s.PageImages = append(s.PageImages, *g.undo)
					g.undo = nil
					a.changed()
				}
			})
			for _, item := range a.pageImages() {
				ui.Row(c.Key(item.Path)).Height(54).Gap(8).AlignItems(ui.Center).Children(func() {
					if thumb := a.pageThumbOf(item.Path); thumb != nil && !thumb.failed {
						ui.Image(c, thumb.sharp).Size(80, 48).Fit(ui.Cover).Radius(7)
					}
					name := item.Label
					if name == "" {
						name = filepath.Base(item.Path)
					}
					if k.button("choose", name, nil, item.Path == s.PageImage, false).Clicked() {
						a.choosePageImage(item.Path)
					}
					label := "移除"
					if g.deleting == item.Path {
						label = "确认移除"
					}
					if k.button("remove", label, nil, false, false).Clicked() {
						if g.deleting == item.Path {
							g.deleting = ""
							g.undo = &item
							a.deletePageImage(item.Path)
						} else {
							g.deleting = item.Path
						}
					}
				})
			}
		})
	})
	k.sub("图片显示程度", "调节背景图片的可见度", on, func() {
		now := float64(s.pageImageShowOf())
		value := now
		a.settingSlider(c.Key("page-image-show"), "图片显示程度", &value, on, k.ink)
		if value != now {
			s.PageImageShow = max(pageImageShowMin, min(value, pageImageShowMax))
			a.changed()
		}
	})
	k.sub("模糊图片", "", on, func() {
		k.toggle("page-image-blur", "模糊背景图片", &s.PageImageBlur, !on, a.loadPageImage)
	})
}

// maxPageThumbs is how many previews the gallery keeps once closed, those
// asked for last: each is about a megabyte, as it is and blurred.
const maxPageThumbs = 64

// trimPageThumbs bounds the previews kept while the gallery is closed.
// Open, it asks for all of its pictures each time it builds, and a bound
// below them would read them again and again.
func (a *app) trimPageThumbs() {
	g := &a.pageGallery
	if g.open {
		return
	}
	trimMap(g.thumbs, maxPageThumbs, func(path string) time.Time { return g.thumbSeen[path] }, func(string, *pageThumb) bool { return false })
	for path := range g.thumbSeen {
		if g.thumbs[path] == nil {
			delete(g.thumbSeen, path)
		}
	}
}
