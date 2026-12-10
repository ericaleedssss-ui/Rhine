# Rhine M11 源码导航

先按需求选一行，读入口、状态归属和对应测试；涉及交接的模块才向下一层追。下表文件名默认相对 `M11-v1.0.3/internal/app/`；`internal/` 或 `cmd/` 路径相对应用目录。目录关系和状态契约见 [ARCHITECTURE.md](ARCHITECTURE.md)，命令见 [应用 AGENTS.md](M11-v1.0.3/AGENTS.md)。

| 要改什么 | 首读入口、状态和必要依赖 | 定向验证 |
| --- | --- | --- |
| 启动、路由、窗口、托盘 | `app.go`：`Run`、`post`、`redraw`；`ui_main.go`：`view`、`content`、`open`、`show`。`app` 持有路由、滚动恢复和窗口；窗口状态同步查 `ui_notch.go:syncWindows`、`window_motion.go`，托盘入口 `ui_tray.go:toggleTrayPopup`。 | `window_motion_test.go:TestWindowMotionSettlesInput`；按需求补查导航或托盘测试。 |
| 首页模块、推荐、周谱 | `ui_pages.go:homePage` → `ui_home_rhine.go:rhineHomeLead/rhineHomeRecent/rhineHomePlaylists`。数据加载及账号重置在 `home_sections.go`，推荐起播在 `home_discovery_playback.go`；周谱查询/发布在 `home_week.go:homeScoreForView/publishHomeScore`，绘制在 `ui_home_week.go` / `ui_home_guest_score.go`，账本在 `listen_log.go`。 | `home_discovery_test.go`、`home_week_test.go`；查目标入口的行为测试，跑帧预算时留意 [已知基线](ARCHITECTURE.md#第二轮交接)。 |
| 登录票、落音符、账号换代 | `ui_home_login.go` + `ui_home_admission.go` 持有首页票据的入场状态；`ui_home_score_drop.go:scoreDrop` 管落音符时钟。不从动画代码改账号；真实切换入口是 `ui_account.go:signedIn`，`internal/accountscope` 管账号世代及取消信号。 | `home_admission_perf_test.go:TestHomeAdmissionSwapRepaintsWithoutRebuilding`、`ui_home_login_test.go`；改账号再跑 `internal/accountscope` 及相关晚回用例。 |
| 播放详情、控件、展开和合拢 | `ui_nowplaying.go:nowPlayingLayer/nowPlayingBody/choosePane` 持有详情层挂载和页签选择；控件在 `ui_np_controls.go`，静置节奏在 `np_calm.go`，封面飞行动画在 `ui_expand.go:coverFlightView`，背景在 `backdrop.go`。播放数据从 `internal/player` 读。 | `perf_test.go:TestNowPlayingFrameBudget/TestNowPlayingTabSettles`；按改动跑详情里的控件交互。 |
| 当前侧栏、固定/悬浮、导航飞行 | `ui_collection_sidebar.go:sidebar` 是当前入口；`side_interaction.go:sideTogglePin/sideObserve/sideBodyInset` 管交互和占位；`ui_sidebar_nav.go` 管捕获和飞行，`ui_sidebar_covers.go:sideList` 管封面列表，偏好在 `side_custom.go`。天气刷新单独看 `sidebar_weather.go`。`legacy_sidebar_fixture_test.go` 不是现行 UI。 | `ui_collection_sidebar_test.go`、`ui_sidebar_nav_test.go`、`ui_sidebar_ticket_test.go`、`sidebar_hold_perf_test.go`；天气看 `sidebar_weather_test.go`。 |
| 歌词、字幕、舞台/桌面歌词 | `ui_lyrics_timed.go:lyricsPane/timedLines` 与 `ui_captions.go:captionsPane` 共用 `timedLyricsState`（视口、拖动和滑移）；筛选缓存 `lyrics_shown.go:shownLyrics`，用户歌词更新 `own_lyrics.go:lyricsChanged`。解析走 `internal/lyrics` / `wordlyrics`，字幕任务在 `captions.go`；`ui_stage.go`、`desk_fly.go` / `desk_watch.go` 不共用详情视口。 | `ui_lyrics_timed_test.go:TestTimedLyricsViewportLifetime`、`lyrics_settings_test.go`、`captions_test.go` / `captions_worker_test.go`；桌面/舞台只在改动对应入口时验证。 |
| 在听图谱 | `listening.go:listeningSync/listeningSuspend` 管时钟、异步与换批；`ui_listening.go:listeningPane/listeningFlightLayer` 管绘制及转场。`listeningState` 不共用歌词视口。 | `listening_test.go:TestListeningFrameLifecycle` 验暂停和关闭后不续帧；无窗口绘制较重，单跑及整包耗时背景见 [超时复核](ARCHITECTURE.md#第二轮交接)。 |
| 音乐分享链接 | `internal/musiclink` 按平台解析单曲链接并匹配网易云曲库。`music_links.go` 负责焦点、剪贴板序列号与异步结果验收，`music_clipboard_windows.go` 读取 Windows 剪贴板。`ui_music_links.go` 显示胶囊，`ui_suggest.go` 提供搜索入口。 | `TestMusicLink*` 验链接格式、重定向、匹配、去重与界面操作，`RHINE_LINK_LIVE=1` 开启公开链接实测。 |
| 设置、字体、用户数据 | `ui_settings.go:openSettingsAt/settingsPanel` → `ui_settings_pages.go`；`settings.go` 拥有数据、兼容迁移和保存，`settings_fonts.go` 管字体偏好。旧 Rhine 输入走 `import_rhine.go`，不是已删除的上游旧目录迁移。 | `settings_alignment_test.go`、`settings_test.go`；涉及歌词设置或旧数据，补对应 `lyrics_settings_test.go` / `import_rhine_test.go`。 |
| 起播、队列、FM/播客、私信 | `play_request.go` 是应用级起播入口；`internal/playintent` 管起播意图，`internal/player` 管队列、媒体和音频设备。电台/播客：`ui_radio.go` / `ui_podcast.go`；私信：`private_messages.go` / `private_inbox.go`，额外检查会话和面板有效性。 | `play_request_test.go`、`internal/playintent`、`internal/player`；改来源时优先跑对应的晚回/切换行为。 |
| 下载、媒体库、云盘、识曲 | `downloads.go` / `ui_download_*` 用 `internal/download` 的索引和文件元数据；`ui_local_library.go` / `local_match.go` 管本地视图；`ui_cloud.go` / `cloud_upload.go` 管账号云盘与上传。公共删除按钮不共享删除任务。识曲入口 `ui_recognition.go`，本机记录 `recognition_history.go`、服务 `internal/recognition`。 | `download_delete_test.go`、`cloudy141_followup_test.go:TestCloudy141CloudDeleteConfirmation`、`cloud_upload_test.go`、`internal/download`；涉及请求查 `internal/netease`，涉及识曲查 `recognition*test.go` / `internal/recognition`。 |
| 公共弹窗、菜单、封面、动画 | `ui_dialog_kit.go`（含 `deleteDialogFooter`）、`ui_expand.go:dialogProgress`、`menu.go`、`motion_kit.go`。封面入口 `ui_kit.go:coverBitmap`，内存状态 `artwork.go:artCache`，磁盘层 `art_disk.go`；空闲回收在 `view_memory.go` / `cache_trim.go`。 | 用现有调用方的事件/帧预算验证交互；封面缓存看 `artwork_test.go`。 |
| 平台、自动化、正式构建 | 系统专用入口沿现有 `*_windows.go` / `*_other.go`；自动化 `automation*.go` → `internal/automationpipe` ↔ `cmd/rhine-mcp`。`release.mod` 使用同级 MyGo fork；构建/签名入口见 [构建说明](M11-v1.0.3/BUILD-WINDOWS.md) / [发布说明](M11-v1.0.3/RELEASING.md)。 | 自动化改动跑关联 `internal/app`、`internal/automationpipe` / `cmd/rhine-mcp`；只有涉及框架或安装契约才读并验证对应工程。 |

### Cloudy 1.4.5 适配入口

- 一起听入口在 `ui_listening.go:listeningPane`、`ui_songmenu.go:togetherAction` 和播放控件头像。`together.go` 持有房间、账号取消和播放器同步，`internal/together` 管状态机，`internal/netease:SnapshotTogether` 按登录快照发请求。进度条水滴在 `ui_together_drops.go` 的局部 Painter。用各层的 `together*_test.go` 做离线验证，手机网易云互通需要独立实测。
- 歌曲右键和行内快捷操作见 `ui_songmenu.go`、`ui_row_actions.go`、`ui_pane.go:songMenu`。只在歌曲菜单启用搜索布局，测试见 `songmenu_test.go`、`row_actions_test.go`。歌单续播由 `home_recent_playlists.go:playPlaylistQueue` 标记来源，`resume.go` 按账号保存进度。
- 设置中的首页模块自定义在 `home_custom.go`，默认布局走原来的 `rhineHomeLead`。迷你窗口设置见 `mini_more.go`，锁定和尺寸限制在 `ui_float.go:placeMini/miniView`。
- Windows 音频：`outputs.go`/`settingsPlaybackPage` → `internal/player` → 本仓 `mygo-v1.0.0-brand/audio` 的 WASAPI 独占与共享回退；`OutputFormat` 是设备实际格式，不以请求值代替。更换采样率、默认设备、被占用与蓝牙回退需实机测试。
- 桌面歌词边缘与拖动：`desk_edge.go` 求歌词与工具条位置；`ui_float.go` 与 `desk_watch.go` 接入现有独立窗口。继续用 `DeskX/DeskY` 存歌词锚点，不以工具条位置替代。详情歌词淡化仍在 `ui_lyrics_timed.go`。
- 点歌、调整歌单：`ui_playlist.go:playPicked/queueShown` 保留来源与行内搜索队列；`playlist_order.go` 接 MyGo 列表拖放，写入用 `internal/netease` 的账号快照。收藏与评论继续走 `ui_social.go` 及现有杂志式侧栏，未替换成上游抽屉。
- Discord 动态：`presence.go` / `internal/discord`，默认关闭；需 Rhine 自己的 Discord 应用 ID，不沿用上游标识。

### Windows 刘海播放器（界面：迷你模式）

- `ui_mini.go` 负责主窗／迷你模式切换与播放栏形变；主界面、设置和托盘共用入口。Windows 只在迷你模式会话中显示胶囊，旧 `Notch` 设置不会常驻显示。播放栏与迷你胶囊双向形变。形变仅用临时绘制层，不改变光幕 HWND 的透明度。`ui_notch.go` 管窗口位置与状态，`ui_island.go` 管四种形态、VSync 步进和错峰模糊形变（Blur → Morph → Crystallize），仅在文本溢出时挂载离屏羽化 Effect；`island_backdrop_windows.go` 在无遮挡节点（落入任务栏前、从任务栏向上展开前、右键拖动起手）做一次性背景快照并拼接工作区与任务栏底图（不做逐帧截屏）；普通悬浮停稳后限频读取小范围背景，采样时仅排除自己的 HWND，不隐藏窗口，像素不变不更新纹理。`ui_island_glass.go` 在背景完整覆盖时直接调用 Rhine 原生 GPU `barGlassShader()`（Snell 折射、色散与方向高光），在静止悬浮态回退为高通透 DirectComposition 亮/暗玻璃，系统关闭透明时走不透明材质。悬停保持区包括展开卡片、原停靠槽和两者之间的走廊。
- `ui_island_cinema.go` 持有「光幕沉浸」展开态（`544×226` DIP、圆角 28）：清晰封面按卡片高度适配并留约 8% 出血，左实右虚，暗色/珍珠亮色遮罩在后台一次合成；`islandState.cinema` 按歌曲、封面位图与色调缓存，过时请求不接管画面。常态背景只画合成纹理和方向高光；透明胶囊仍走原材质路径。`islandTransportButton` 保留原中间五键的坐标。
- `ui_island_cinema_actions.go` 管展开交互：展开态右上依次为复制链接、固定展开、返回主窗口。链接复用 `ui_songmenu.go` 的 `songLinkAction` 一次复制（成功短暂变橙，无文字或二级菜单）；右侧锁与卡片设置共用 `NotchPinOpen`。底栏现在只有喜欢、上一首、播放、下一首、音量，沿用原坐标；扬声器弹出播放音量滑条（支持滚轮，复用 `applyUserVolume`，不切换设备页）。展开热评与播放页共用评论缓存及 `ui_quiet.go` 的播放时间轮换，固定在前奏、间奏和尾奏显示，唱词时显示歌词；热评卡片仍可打开播放页评论栏。
- `ui_island_lyrics.go` 管收起/停靠歌词；`ui_island_cinema_lyrics.go` 管展开态双语／纯原文槽位、按行播放时间同频推进的长句滑动和切句；`ui_island_cinema_lyrics_paint.go` 在 GPU glyph mask 中合并逐字高亮与动态羽化，只有入场软化才用限界遮罩。紧凑胶囊与展开词幕各用独立时钟和排版缓存，两种滚动互不影响。`ui_island_stave.go` 管五线谱波形进度条、三线迷你音符与光学居中扬声器/播放图标，仅播放时请求续帧。桌面歌词独立于迷你模式，仍可经主界面和托盘开启。
- `ui_island_adjust.go` 管右键拖动、Shift 保存常驻位置和 VSync 中键归位。右拖用固定命中形状、进出滞回与平滑横向趋近，按住时在 UIA 核实的任务栏槽中渐显凹槽，松手才沉降并移交 HWND。`ui_island_output.go` 管同窗 `544×226` 设置/双列音频设备面板（固定展开、三档宽度、暗/亮/透明玻璃、共用透明度与折射强度）；标准及以下缩放使用 `592×300` DIP 背板，超过 100% 时使用 `780×448` DIP 容纳 140% 的设置与底部任务栏单窗展开。
- `ui_island_dock.go` 管停靠状态与底部任务栏单 HWND VSync 向上展开/收起（`beginDockExpand` / `beginDockCollapse` / `completeDockCollapse`），动画期间由 `notch_region_windows.go` 的 `growOnly` 与 `bRedraw=0` 避免逐帧 `SetWindowRgn` 抖动；`island_dock_windows.go` 将同一个 DirectComposition HWND 挂入 Explorer 并按目标 DPI 还原物理尺寸。任务栏胶囊三档宽度 240/316/396 DIP（宽阔档采用双栏乐谱排版）、高度目标 38 DIP，不随悬浮缩放变化。仅使用 UIA 核实的空位，`island_dock_uia_windows.go` 后台探测。`RHINE_ISLAND_NATIVE=1` 在交互桌面启用 `TestIslandNativeRightDrag`、`TestIslandNativeTaskbarDock` 与 `TestIslandNativeRoundedEdges`。

### Cloudy 1.5.0-preview.2 适配入口

- 歌曲过渡设置由 crossfade.go 持有，internal/player 的 gapless.go、transition.go 和 deck.go 分别负责预载、过渡计划和按采样帧执行。一起听入房时撤销过渡计划，退房后恢复设置。可选完全体模型走 automix.go 和 internal/automix 的子进程，并与播客字幕共享 ONNX Runtime。
- 跟唱高亮在 lyric_sweep.go 和 desk_sweep.go，设备时钟在 MyGo 的 audio/output_windows.go。播放页高亮由当前行的 Painter 更新，换句时继续用 timedLyricsState。竖屏在 ui_nowplaying_portrait.go，复用现有的详情页签和拖动进度条。
- 本地专辑归组用 internal/local 的专辑艺人标签和 ui_playlist.go 的归组逻辑。崩溃记录由 crashlog.go 在获得单实例锁后开启。上游参考为 [Cloudy ceb8475](https://github.com/nya-owo/cloudy/commit/ceb84752d4cb833aaf6951e904e3d2831e2eba15) 和 [MyGo 20688508](https://github.com/nya-owo/mygo/commit/206885080849955e45aa710016dd70ee2f39d4f7)。

### Cloudy 1.5.0-preview.3 适配入口

- 播放页的隐现背景和设置固定预览由 `backdrop_latent.go` 与 `ui_settings_pages.go` 持有。间奏提示走 `lyric_interlude.go`，评论抽屉覆盖歌词层。界面及歌词的分语言字体由 `fonts.go`、`settings_fonts.go` 和 MyGo 的 `internal/text/script.go` 处理。
- 周报在 `listen_log.go`、`listen_netease.go` 和 `ui_week.go` 迁移周界并合并完整播放记录、听歌足迹。NCBL 由 `scrobble.go` 和 `internal/netease/scrobble_ncbl.go` 按账号顺序上报，播放时长沿用 Rhine 已确认的音频输出时间。首页周谱的官方排行与最近播放入口见 `home_week.go`。
- 智能混音的 BPM 预测与过渡调整在 `internal/player`。Windows 的 `MYGO_D3D_COMPAT=1` 只切换普通窗口的 Direct3D 呈现方式，迷你模式的 DirectComposition 窗口继续共用原硬件路径。上游参考为 [Cloudy 5f64ed68](https://github.com/nya-owo/cloudy/commit/5f64ed685423ee327962aae557ade98e0b0e81fd) 和 [MyGo c3b881bd](https://github.com/nya-owo/mygo/commit/c3b881bdda68)。

## 改动前先确认的性能契约

- **首页**：入场翻票冻结 `homeAdmission.faces` 位图，`c.After` 只在阶段边界唤醒视图，翻转 Painter 局部最高 120 Hz；音符 Painter 最高 60 Hz，未到下一段用 `p.After`。不能换成全窗逐帧重建，也不要把局部上限当实测帧率。
- **详情和窗口**：`npPageBackground` / `npSettle` 区分背景过渡和页面挂载阶段。保留窗口同步、原生窗口运动及输入恢复的顺序。侧栏同时保留内容占位、视觉位移和输入命中；固定与悬浮不能只看截图判断等价。
- **歌词**：保留下一行的定时唤醒、手势后短暂停跟随、弹簧轨迹和逐字高亮。平面逐行淡化与透视位图边缘渐变不是同一渲染策略；不要把平面歌词换成整视口位图，缩放时重建成本高。
- **封面与异步**：先复用已有缓存的并发去重、屏幕驻留、回退和 LRU，保留忙时回收保护；不把头像、动贴与封面混进同一生命周期。异步结果回到 `app.post` 后按账号、任务、视图或播放选择各自验收，取消不能代替验收。
