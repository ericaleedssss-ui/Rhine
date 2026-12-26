package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/store"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	FontLatin                string `json:"fontLatin,omitempty"`
	FontJa                   string `json:"fontJa,omitempty"`
	LyricFontLatin           string `json:"lyricFontLatin,omitempty"`
	LyricFontJa              string `json:"lyricFontJa,omitempty"`
	Crossfade                bool   `json:"crossfade,omitempty"`
	CrossfadeSec             int    `json:"crossfadeSec,omitempty"`
	SmartTransition          bool   `json:"smartTransition,omitempty"`
	BuildUp                  bool   `json:"buildUp,omitempty"`
	AutomixUse               bool   `json:"automixUse,omitempty"`
	pathErr                  error
	ClipboardMusicLinks      bool              `json:"clipboardMusicLinks"`
	SidebarPlaylistOrder     string            `json:"sidebarPlaylistOrder,omitempty"`
	SidebarManualOrder       map[int64][]int64 `json:"sidebarManualOrder,omitempty"`
	DeskDown                 bool              `json:"deskDown,omitempty"`
	DeskHideUnlock           bool              `json:"deskHideUnlock,omitempty"`
	DeskAlign                string            `json:"deskAlign,omitempty"`
	DeskOpacity              float64           `json:"deskOpacity,omitempty"`
	DeskStill                bool              `json:"deskStill,omitempty"`
	PageImage                string            `json:"pageImage,omitempty"`
	PageImageShow            float64           `json:"pageImageShow,omitempty"`
	PageImageBlur            bool              `json:"pageImageBlur,omitempty"`
	PageImageLabel           string            `json:"pageImageLabel,omitempty"`
	PageImages               []pageImageItem   `json:"pageImages,omitempty"`
	ChorusMarks              bool              `json:"chorusMarks,omitempty"`
	HomeOrder                []string          `json:"homeOrder,omitempty"`
	HomeHidden               []string          `json:"homeHidden,omitempty"`
	DiscordPresence          bool              `json:"discordPresence,omitempty"`
	DiscordAppID             string            `json:"discordAppId,omitempty"`
	ClickAdds                bool              `json:"clickAdds,omitempty"`
	MediaCover               int               `json:"mediaCover,omitempty"`
	// CompatDisplay has the windows present the older way from the next
	// start on, for the PCs whose drivers or overlays garble the picture
	// (Windows, #306).
	CompatDisplay            bool              `json:"compatDisplay,omitempty"`
	BarDocked                bool              `json:"barDocked,omitempty"`
	IgnoreSystemTransparency bool              `json:"ignoreSystemTransparency,omitempty"`
	MenuPlain                bool              `json:"menuPlain,omitempty"`
	DialogPlain              bool              `json:"dialogPlain,omitempty"`
	AnalysisPlain            bool              `json:"analysisPlain,omitempty"`

	AlbumGrid          bool    `json:"albumGrid,omitempty"`
	DailyCoverColor    bool    `json:"dailyCoverColor"`
	LyricFont          string  `json:"lyricFont,omitempty"`
	HomeGlass          bool    `json:"homeGlass"`
	SidebarFrost       float64 `json:"sidebarFrost"`
	GlobalGlass        bool    `json:"globalGlass,omitempty"`
	LyricPerspective   bool    `json:"lyricPerspective,omitempty"`
	LyricBlur          bool    `json:"lyricBlur"`
	NpCalm             bool    `json:"npCalm"`
	LyricBlurLevel     float64 `json:"lyricBlurLevel"`
	LyricTilt          float64 `json:"lyricTilt"`
	LyricBounce        float64 `json:"lyricBounce"`
	NpWholeLines       bool    `json:"npWholeLines,omitempty"`
	HideCredits        bool    `json:"hideCredits,omitempty"`
	MoreWords          bool    `json:"moreWords,omitempty"`
	DeskOverFullscreen bool    `json:"deskOverFullscreen,omitempty"`
	DeskVertical       bool    `json:"deskVertical,omitempty"`
	DeskHideStopped    bool    `json:"deskHideStopped,omitempty"`
	DeskTrans          *bool   `json:"deskTrans,omitempty"`
	DeskRoman          bool    `json:"deskRoman,omitempty"`
	DeskHideNext       bool    `json:"deskHideNext,omitempty"`
	DeskColor          string  `json:"deskColor,omitempty"`
	DeskFont           string  `json:"deskFont,omitempty"`
	DeskWholeLines     bool    `json:"deskWholeLines,omitempty"`

	// Notch shows the quick player around the macOS notch. Windows mini mode
	// is temporary and ignores this saved preference.
	Notch bool `json:"notch"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual    bool            `json:"notchVirtual"`
	NotchPinOpen    bool            `json:"notchPinOpen,omitempty"`
	NotchGlassMode  string          `json:"notchGlassMode,omitempty"`
	NotchLightGlass bool            `json:"notchLightGlass,omitempty"`
	NotchWidth      string          `json:"notchWidth,omitempty"`
	NotchScale      float64         `json:"notchScale,omitempty"`
	NotchPosition   *islandPosition `json:"notchPosition,omitempty"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// SourceQuality is the level of each other source's songs, by the
	// source's own name for it: Quality is the account source's.
	SourceQuality map[string]string `json:"sourceQuality,omitempty"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// Font is the font of the app's text (uiFonts): empty for the default.
	Font string `json:"font,omitempty"`
	// LiquidGlass floats the player bar as a capsule of glass. Off is kept
	// too, without omitempty: left out, it would load as the default.
	LiquidGlass bool `json:"liquidGlass"`
	// LightGlass opts into Cloudy's light player material; absent preserves Rhine dark glass.
	LightGlass bool `json:"lightGlass"`
	// NpGear is which of 播放页 and 歌词 Now Playing's gear opens at:
	// "nowPlaying" or "lyrics", the one last looked at from there, or ""
	// for the one of the tab showing.
	NpGear string `json:"npGear,omitempty"`
	// CacheFolder is a custom folder for song and artwork caches, empty for default.
	CacheFolder string `json:"cacheFolder,omitempty"`
	// NpLight gives the line sung, the progress bar and the volume a faint
	// glow in Now Playing (ui_light.go). As for LiquidGlass, off is kept too.
	NpLight bool `json:"npLight"`
	// GlowLevel is how strong that glow is, from 0 to 1.
	GlowLevel float64 `json:"glowLevel"`
	// GlassClear is how clear the glass of the player bar is, from 0 to 1,
	// and GlassBend how far it bends what shows through.
	GlassClear float64 `json:"glassClear"`
	GlassBend  float64 `json:"glassBend"`
	// GlassClearDark is GlassClear in dark mode, once set there: until
	// then dark mode takes the light one's (glassClear).
	GlassClearDark *float64 `json:"glassClearDark,omitempty"`
	// GlassPanels makes menus, popovers, dialogs and the settings panes of
	// glass, else plain, which takes less of the GPU. Off is kept too.
	GlassPanels bool `json:"glassPanels"`
	// BarFrost glazes the player bar (and the batch bar over it) in frosted
	// glass, the glass plugin's, rather than the liquid glass of the bar's
	// own shader (barGlass), as by default. MenuLiquid and DialogLiquid
	// glaze the menus and popovers, and the dialogs and the settings, in
	// liquid glass rather than frosted, as 1.3.6 had them and they stay by
	// default. An explicit selection takes precedence over GlobalGlass. AnalysisFrost frosts the analysis pane's cards, liquid by
	// default.
	BarFrost      bool  `json:"barFrost,omitempty"`
	MenuLiquid    *bool `json:"menuLiquid,omitempty"`
	DialogLiquid  *bool `json:"dialogLiquid,omitempty"`
	AnalysisFrost bool  `json:"analysisFrost,omitempty"`
	// Motion is how much the app moves: full, lite or off.
	Motion             string `json:"motion,omitempty"`
	IgnoreSystemMotion bool   `json:"ignoreSystemMotion,omitempty"`
	// AccentCover takes the accent from the cover playing: else the app's red.
	AccentCover bool `json:"accentCover"`
	// Accent is a chosen #RRGGBB, or empty for
	// the app's red: the light and the dark take their own shade of it, and
	// the window and the sidebar a breath of it.
	Accent       string `json:"accent,omitempty"`
	AccentSystem bool   `json:"accentSystem,omitempty"`
	// UpdateChecks checks for new versions soon after launch and then once
	// a day; UpdateInstall installs them without asking. UpdateChecked is
	// when the app last asked for one, in Unix seconds.
	UpdateChecks  bool   `json:"updateChecks"`
	UpdateInstall bool   `json:"updateInstall"`
	UpdateChecked int64  `json:"updateChecked,omitempty"`
	UpdateSource  string `json:"updateSource,omitempty"`
	// AlbumSort is how the albums the listener saved are listed: by time,
	// name or artist; empty for the time.
	AlbumSort string `json:"albumSort,omitempty"`
	// BarSpin turns the cover in the bar as a record while music plays. Off
	// is kept too.
	BarSpin bool `json:"barSpin"`
	// GlobalKeys has the shortcuts work from any app.
	GlobalKeys bool `json:"globalKeys"`
	// Shortcuts are the listener's own global shortcuts, by action id; an
	// action absent here uses its defaults.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// LyricScale is the size of lyrics, of their size as designed: 0 for 1.
	LyricScale float64 `json:"lyricScale,omitempty"`
	// LyricShift is how many milliseconds a song's lyrics run early, where
	// they don't keep time with it.
	LyricShift savedMap[int] `json:"lyricShift,omitempty"`
	// SceneSong and SceneArtist are the group of sets 换景 sets a song in,
	// as the listener chose it for the song or for its first artist (by the
	// song's source and the artist's ID): 0 安静, 1 复古纸感, 2 几何科技,
	// 3 流行高能. A song's own comes first.
	SceneSong   savedMap[int] `json:"sceneSong,omitempty"`
	SceneArtist savedMap[int] `json:"sceneArtist,omitempty"`
	// DeskLyrics shows the lyrics in a window of their own, over the others,
	// at DeskX and DeskY, or at the foot of the screen, DeskScale of their
	// size as designed. DeskLock lets the pointer through them.
	DeskLyrics  bool    `json:"deskLyrics"`
	DeskLock    bool    `json:"deskLock"`
	DeskStyle   string  `json:"deskStyle,omitempty"`
	DeskScale   float64 `json:"deskScale,omitempty"`
	DeskX       int     `json:"deskX,omitempty"`
	DeskY       int     `json:"deskY,omitempty"`
	DeskDisplay string  `json:"deskDisplay,omitempty"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageIntensity sets how far stage animations move, empty for standard.
	StageIntensity string `json:"stageIntensity,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	StageHiRes  bool `json:"stageHiRes,omitempty"`
	// Chisu is how 尺素 writes (stage_chisu.go), as its menu sets it.
	Chisu chisuTune `json:"chisu,omitzero"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize bool `json:"normalize"`
	// Retained for older builds; this build always shows comments in the gaps.
	HotComments bool `json:"hotComments"`
	HotAll      bool `json:"hotAll,omitempty"`
	// Fog fills Now Playing's backdrop with fog of the cover's color,
	// rising and swelling with the bass: an experiment the listener turns
	// on.
	Fog bool `json:"fog"`
	// FogStyle is the scene of that backdrop (backdropScenes): the fog
	// itself when empty, "bokeh", "aurora" or "stars".
	FogStyle string `json:"fogStyle,omitempty"`
	// SceneCover are the scenes of the backdrop, by id, that paint in the
	// cover's color in place of their own (sceneTints): a pool's
	// blue-green, an aurora's green. Each is set by itself.
	SceneCover map[string]bool `json:"sceneCover,omitempty"`
	// Latent is how the listener has set 隐现 out (latentTune), nil as
	// Folia sets it; it does so only while LatentTuned, which keeps it for
	// when it is on again.
	Latent      *latentTune `json:"latent,omitempty"`
	LatentTuned bool        `json:"latentTuned,omitempty"`
	// AppIcon is where the app's icon shows on macOS: "dock-and-menubar",
	// "menubar" alone (在程序坞中显示 off), or "dock" alone; elsewhere it is
	// always in the notification area.
	AppIcon string `json:"appIcon"`
	// IconLook is the app's icon as it runs (iconLooks): "" the gradient,
	// "solid", "cat" (the Siamese cat), or "custom", the listener's own
	// picture.
	IconLook string `json:"iconLook,omitempty"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB                int         `json:"cacheMB"`
	OtherCacheMB           int         `json:"otherCacheMB"`
	HeaderOrder            []headerTab `json:"headerOrder,omitempty"`
	HeaderHidden           []headerTab `json:"headerHidden,omitempty"` // hidden entries from the old variable-length header
	SideOrder              []string    `json:"sideOrder,omitempty"`
	SideHidden             []string    `json:"sideHidden,omitempty"`
	SideFolded             []string    `json:"sideFolded,omitempty"`
	CollectionSidebarWidth int         `json:"collectionSidebarWidth,omitempty"` // expanded width before UI scaling; 0 is the default
	SidebarPinned          bool        `json:"sidebarPinned,omitempty"`
	SidebarHoverMerge      bool        `json:"sidebarHoverMerge,omitempty"`
	// DownloadFolder is where the songs they download are kept; empty for
	// the Cloudy Downloads folder among their music.
	DownloadFolder string `json:"downloadFolder,omitempty"`
	DownloadDirs   string `json:"downloadDirs,omitempty"`
	DownloadName   string `json:"downloadName,omitempty"`
	PreferLocal    bool   `json:"preferLocal,omitempty"`
	TopVeil        bool   `json:"topVeil,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`
	// RecognizeMic has songs recognized (听歌识曲) from the microphone rather
	// than from what the computer plays.
	RecognizeMic bool `json:"recognizeMic,omitempty"`
	// LyricTrans shows the translation under each line of lyrics. Off is
	// kept too.
	LyricTrans bool `json:"lyricTrans"`
	// LyricRoman shows each line's reading (音译) below the original.
	LyricRoman bool `json:"lyricRoman,omitempty"`
	// DownloadQuality is the level songs download at; empty for Quality.
	DownloadQuality string `json:"downloadQuality,omitempty"`
	// StartHidden opens the app to the tray, its window hidden, when it
	// starts as the listener logs in.
	StartHidden bool `json:"startHidden,omitempty"`
	// PodcastSpeed is how fast episodes play, their pitch kept: 0 for 1.
	PodcastSpeed float64 `json:"podcastSpeed,omitempty"`
	// OutputDevice is the endpoint ID of the output music plays through;
	// empty for the system's default, which it follows.
	OutputDevice string `json:"outputDevice,omitempty"`
	// Exclusive has music play through the output alone, at each track's
	// rate (WASAPI's exclusive mode), on Windows.
	Exclusive bool `json:"exclusive,omitempty"`
	// SidebarWidth is how wide the listener dragged the sidebar, 0 for its
	// own width; SidebarSize how large its rows are: "", large or huge.
	SidebarWidth int    `json:"sidebarWidth,omitempty"`
	SidebarSize  string `json:"sidebarSize,omitempty"`
	// SidebarAll lists every playlist and album in the sidebar's enabled groups.
	SidebarAll           bool   `json:"sidebarAll,omitempty"`
	SidebarWeather       bool   `json:"sidebarWeather"`
	SidebarWeatherAutoIP bool   `json:"sidebarWeatherAutoIP"`
	SidebarWeatherCity   string `json:"sidebarWeatherCity,omitempty"`
	// Keep orders belonging to other sources when editing this account.
	otherOrders map[music.Ref][]music.Ref
	// PlaylistSort is how the listener's page lists playlists: empty for
	// NetEase's own order, name or songs.
	PlaylistSort string `json:"playlistSort,omitempty"`
	// Scrobble tells NetEase of the songs played, for them to count in the
	// listener's listening: enabled by default for new profiles. NetEase does not
	// document it.
	Scrobble bool `json:"scrobble"`
	// Effects shape the sound, from the preset EffectsPreset names, or
	// "custom" once a band moved.
	Effects       player.Effects `json:"effects"`
	EffectsPreset string         `json:"effectsPreset,omitempty"`
	// NetEaseOffered is that the listener of 1.x was offered the official
	// NetEase plugin, once; the home page offers it after.
	NetEaseOffered bool `json:"netEaseOffered,omitempty"`
	// NetEaseSeen records that the bundled/official NetEase plugin has been
	// installed at least once, so removing it later won't trigger re-install.
	NetEaseSeen bool `json:"netEaseSeen,omitempty"`
	// PowerSaver has the effects that cost power turned off, SaverBefore
	// keeping how they were, to put back as it is turned off again.
	PowerSaver  bool          `json:"powerSaver,omitempty"`
	SaverBefore *savedEffects `json:"saverBefore,omitempty"`

	path   string // where they were loaded from, and are saved to
	loaded bool   // read from an existing settings file
}

// The island is opt-in. A saved Notch preference is loaded over this default.
func defaultSettings() settings {
	return settings{HotComments: true, ClipboardMusicLinks: true, SidebarWeather: true, SidebarWeatherAutoIP: true, HomeGlass: true, SidebarFrost: .5, NpCalm: true, LyricBlur: true, LyricBlurLevel: .5, LyricTilt: .5, LyricBounce: .5, UpdateChecks: true, BarSpin: true, GlobalKeys: true, NotchActivity: true, Quality: "exhigh", Appearance: "system", LiquidGlass: true, NpLight: true, GlowLevel: 0.5, GlassClear: 0.6, GlassBend: 0.3, GlassPanels: true, Volume: 0.8, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 2048, OtherCacheMB: 200, Captions: true, LyricTrans: true}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	path, err := settingsPath()
	if err != nil {
		s := defaultSettings()
		s.pathErr = err
		return s
	}
	return loadSettingsFrom(path)
}

// loadSettingsFrom reads the settings at path, or returns the defaults. A
// file that does not parse is moved aside to settings.json.bad first, so
// the next save, of the defaults, does not lose what it held for good.
func loadSettingsFrom(path string) settings {
	s := defaultSettings()
	dest := store.Path(path)
	if b, err := os.ReadFile(dest); err == nil {
		var loadErr error
		if dest == path {
			loadErr = json.Unmarshal(b, &s)
		} else {
			v := settingsRecord{settings: &s}
			loadErr = json.Unmarshal(b, &v)
			s.LyricShift, s.SceneSong, s.SceneArtist = v.LyricShift, v.SceneSong, v.SceneArtist
			s.SidebarManualOrder = make(map[int64][]int64)
			s.otherOrders = v.SidebarManualOrder
			for user, lists := range v.SidebarManualOrder {
				if user.Source == music.NetEase {
					uid := neteaseNum(user.ID)
					s.SidebarManualOrder[uid] = nil
					for _, list := range lists {
						if list.Source == music.NetEase {
							s.SidebarManualOrder[uid] = append(s.SidebarManualOrder[uid], neteaseNum(list.ID))
						}
					}
				}
			}
		}
		if err := loadErr; err != nil {
			log.Println("settings:", err)
			os.Rename(dest, dest+".bad")
			s = defaultSettings()
		} else {
			s.migrate(b)
			s.loaded = true
		}
	}
	s.path = path
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return s.pathErr
	}
	if store.Path(path) != path {
		orders := make(map[music.Ref][]music.Ref)
		for user, lists := range s.otherOrders {
			if user.Source != music.NetEase {
				orders[user] = lists
			}
		}
		for uid, lists := range s.SidebarManualOrder {
			user := neteaseRef(uid)
			for _, id := range lists {
				orders[user] = append(orders[user], neteaseRef(id))
			}
			for _, list := range s.otherOrders[user] {
				if list.Source != music.NetEase {
					orders[user] = append(orders[user], list)
				}
			}
		}
		return store.Save(path, settingsRecord{&s, s.LyricShift, s.SceneSong, s.SceneArtist, orders}, s)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, b, 0o600)
}

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}

// migrate preserves choices made before the settings were split.
func (s *settings) migrate(b []byte) {
	s.HotComments, s.HotAll = true, false
	var keys map[string]json.RawMessage
	if json.Unmarshal(b, &keys) != nil {
		return
	}
	if _, ok := keys["homeGlass"]; !ok {
		s.HomeGlass = s.LiquidGlass
		if s.PowerSaver && s.SaverBefore != nil {
			s.SaverBefore.HomeGlass = s.SaverBefore.LiquidGlass
		}
	}
	// Before 1.0.4 these two switches omitted false when saving. Treat a
	// missing key in existing settings as the old off setting, not a new install.
	if _, ok := keys["scrobble"]; !ok {
		s.Scrobble = false
	}
	if _, ok := keys["sidebarWeather"]; !ok {
		s.SidebarWeather = false
	}
	if _, ok := keys["sidebarWeatherAutoIP"]; !ok {
		s.SidebarWeatherAutoIP = s.SidebarWeather && strings.TrimSpace(s.SidebarWeatherCity) == ""
	}
}

// liquidChosen honors an explicit material choice before the global preset.
func liquidChosen(choice *bool, global bool) bool {
	if choice != nil {
		return *choice
	}
	return global
}

type glassLocation int

const (
	glassBar glassLocation = iota
	glassMenu
	glassDialog
	glassAnalysis
)

const (
	glassDefault = iota
	glassLiquid
	glassFrosted
)

func (s *settings) glassChoice(place glassLocation) int {
	if place == glassBar {
		if !s.LiquidGlass {
			return glassDefault
		}
		if s.BarFrost {
			return glassFrosted
		}
		return glassLiquid
	}
	plain, frosted := s.glassOptions(place)
	if s.PowerSaver || !s.GlassPanels || *plain {
		return glassDefault
	}
	if frosted {
		return glassFrosted
	}
	return glassLiquid
}

func (s *settings) glassOptions(place glassLocation) (plain *bool, frosted bool) {
	switch place {
	case glassMenu:
		return &s.MenuPlain, !liquidChosen(s.MenuLiquid, s.GlobalGlass)
	case glassDialog:
		return &s.DialogPlain, !liquidChosen(s.DialogLiquid, s.GlobalGlass)
	default:
		return &s.AnalysisPlain, s.AnalysisFrost
	}
}

func (s *settings) setGlassChoice(place glassLocation, value int) {
	if place == glassBar {
		s.LiquidGlass, s.BarFrost = value != glassDefault, value == glassFrosted
		return
	}
	if !s.GlassPanels && value != glassDefault {
		s.GlassPanels = true
		s.MenuPlain, s.DialogPlain, s.AnalysisPlain = true, true, true
	}
	plain, _ := s.glassOptions(place)
	*plain = value == glassDefault
	liquid := value == glassLiquid
	switch place {
	case glassMenu:
		s.MenuLiquid = &liquid
	case glassDialog:
		s.DialogLiquid = &liquid
	case glassAnalysis:
		s.AnalysisFrost = !liquid
	}
}

// savedMap is what the app keeps of songs or artists in its files. The
// files keep it by NetEase's number, or a file's negative one, as 1.5 did,
// so they keep only those of NetEase and of files.
type savedMap[V any] map[music.Ref]V

// keepsSetting reports whether ref is one the files can keep.
func keepsSetting(ref music.Ref) bool {
	return (ref.Source == music.NetEase || ref.Source == music.Local) && ref.ID != ""
}

func (m savedMap[V]) MarshalJSON() ([]byte, error) {
	out := make(map[string]V, len(m))
	for ref, v := range m {
		if keepsSetting(ref) {
			out[ref.ID] = v
		}
	}
	return json.Marshal(out)
}

func (m *savedMap[V]) UnmarshalJSON(b []byte) error {
	var in map[int64]V
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*m = make(savedMap[V], len(in))
	for id, v := range in {
		ref := music.Ref{Source: music.NetEase, ID: strconv.FormatInt(id, 10)}
		if id < 0 {
			ref.Source = music.Local
		}
		(*m)[ref] = v
	}
	return nil
}

// The four reference fields shadow their numeric counterparts in settings.
type settingsRecord struct {
	*settings
	LyricShift         map[music.Ref]int         `json:"lyricShift,omitempty"`
	SceneSong          map[music.Ref]int         `json:"sceneSong,omitempty"`
	SceneArtist        map[music.Ref]int         `json:"sceneArtist,omitempty"`
	SidebarManualOrder map[music.Ref][]music.Ref `json:"sidebarManualOrder,omitempty"`
}

func (s *settings) keeps(ref music.Ref) bool {
	return keepsSetting(ref) || !ref.IsZero() && store.Path(s.path) != s.path
}
