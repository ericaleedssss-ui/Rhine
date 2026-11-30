# Rhine M11 架构与维护指南

## 基线与审查方法

本轮以 `v1.0.4`（`ebbe903`）为行为和数据兼容基线。保留 Go + MyGo，应用目录名 `M11-v1.0.3` 是历史名称，不代表当前版本。审查使用 Windows 正式构建的 `go list -modfile=release.mod -tags=mygo_noinspector ./...` 确认编译依赖，再按生产入口、状态定义、字段读写和异步回调追踪运行时依赖。Windows 基线上 `internal/app` 编入 241 个生产 Go 文件和 179 个测试文件；以下计数是对 `a.<字段>` 的文本引用文件数，不是复杂度指标。

## 目录与依赖

- `M11-v1.0.3/`：主程序、`cmd/rhine-mcp`、产品资源、构建脚本和应用测试。`main` 设版本并调用 `app.Run`。
- `mygo-v1.0.0-brand/`：通过 `release.mod` 的 `replace` 使用的本地框架 fork，包括控件、绘制/合成、音频、Window/Tray/系统集成。产品功能留在应用内，不往框架塞业务。
- `M11-v1.0.3-warm-installer/`：Windows 安装器。安装、卸载、签名和更新渠道不随应用内部重构变更。

应用生产包的依赖（省略标准库和三方解码库）：

```text
main → app → MyGo
           → player → MyGo/audio, netease, local, flacframe, lyrics, wordlyrics
           → netease → MyGo（平台服务）, lyrics
           → download → netease
           → local / lyrics
           → recognition → netease
           → speech → lyrics
           → automationpipe ← cmd/rhine-mcp（也使用 MyGo）
wordlyrics → lyrics
```

保留这些已经生效的包边界：`player` 拥有队列、播放/续播世代、解码/缓存及音频设备，`netease` 拥有 API、凭据和请求实现；不要把播放器或 API 移回页面。现有包依赖无环，但 Go 包图看不见 `internal/app` 内页面间的隐式状态依赖。

## 功能地图与具体耦合

| 功能 | 入口 / 状态位置（相对于应用目录） | 跨边界契约与本轮审查结论 |
| --- | --- | --- |
| 启动、窗口、导航 | `internal/app/app.go`、`ui_main.go`、`ui_shell.go`、`tray.go`、`thumbbar.go`、`window_motion*`；`route`、历史/滚动恢复、窗口句柄 | `app` 作为装配和 UI 主线程边界合理，但启动、退出、导航、窗口同步及业务刷新集中；后续由功能模块负责自己的清理，不迁移绘制时序。 |
| 登录与账号 | `ui_account.go`、`ui_home_login.go`、`internal/netease/auth.go`；资料、QR 和账号换代 | 基线 60 个生产文件引用资料、39 个引用可变世代。`signedIn` 直接重置首页、收藏、私信、识曲、云盘、上传、听歌记录和播放等。账号世代不是 UID，游客和重新登录同一用户也必须作废旧结果；不能只检查账号 ID 或笼统取消全部公开首页请求。 |
| 首页、周谱、发现与列表 | `home_sections.go`、`home_week.go`、`home_discovery_playback.go`、`ui_home_*`、`ui_main.go`、`ui_discovery.go`、`ui_pages.go`、`ui_search.go` | 公开/个人数据具有不同寿命；周谱与 `listen_log`、`scrobble`、本地记录相关，且换号前要完成旧账号记账。数据回调与背景绘制共用包；翻票、音符雨、局部重绘和空闲帧预算保持原样。 |
| 播放、FM、电台、播客、拖入 | `internal/player`、`play_request.go`、`ui_radio.go`、`ui_podcast.go`、`drop_audio.go`、`session.go` | 基线 86 个生产文件引用播放器；异步起播还须校验账号世代、用户意图及 `Player.Choice()`。私信分享另有面板/队列/播放状态约束；不能把两类准入不加区分地合并。 |
| 消息、私信、收藏互动 | `private_messages.go`、`private_inbox.go`、`private_message_*`、`collection_magazine.go`、对应 `ui_*` | 账号世代 + 面板/会话世代 + 请求序号共同挡住过期结果。私信通过播放入口发动作，不直接接管队列；过渡期已有缓存复用，后续以只读查询替代跨功能读内部 map。 |
| 下载、媒体库、云盘 | `downloads.go`、`downloads_more.go`、`ui_download_*`、`local_match.go`、`ui_local_library.go`、`cloud_upload.go`、`ui_cloud.go`；`internal/download`、`internal/local` | 下载保存与格式已有独立包，但目录视图、恢复扫描、索引合并、队列/失败重试、文件删除和 UI 仍混在 `app`。切换目录只过滤当前视图，不应清掉未挂载磁盘的记录；失败删除不得继续删歌词。云盘上传任务有账号约束，不能套用本地下载索引的生命周期。 |
| 识曲、歌词与转写 | `ui_recognition.go`、`recognition_history.go`、`captions.go`、`ui_lyrics_plain.go`、`own_lyrics.go`；`recognition`/`speech`/`lyrics`/`wordlyrics` | 识曲采集、超时/取消、匹配结果、按钮与本机历史混在画面层，历史不代表当前账号播放权限；先拆任务与历史所有权，再考虑 UI。歌词解析与语音适配器保留。 |
| 设置、天气、更新、自动化 | `settings.go`、`ui_settings*`、`sidebar_weather.go`、`updates.go`、`automation*.go`、`cmd/rhine-mcp` | 设置迁移、序列化和应用外观相邻，但不用统一成一个数据仓库；天气是独立刷新源；更新依赖 MyGo 平台更新器。自动化走主线程与既有功能动作，不新增旁路写状态。 |

## 状态、线程与复用约定

- `app` 持有窗口、路由、UI 任务调度和服务装配，并协调少数需要有序执行的跨模块生命周期。功能状态优先由所属模块封装；视图只读状态或派发动作。跨功能传值、只读快照或窄命令，不传 `*app` 给业务包，不暴露可写 slice/map。不要引入全局事件总线或为单个函数机械地做接口。
- MyGo UI 与 `app` 状态仅在主线程访问；网络/磁盘长操作沿用现有异步契约。启动任务时捕获必要的值，在 `app.post` 内根据账号与功能任务的有效范围再次验收，然后才写状态或提示。取消用于节省工作，不代替结果验收。账号切换由 `signedIn` 编排，仍须先落旧账号账本，再结束账号世代，再清理/加载各功能；新的取消点须明确受影响操作。
- UI 与动效放在功能 `ui_*` / `*_motion.go`，复用 `ui_kit.go`、`ui_dialog_kit.go`、`motion_kit.go` 的现有规则；保持控件 key、时间线、绘制层、可访问性标签和空闲唤醒策略。复用之前要确认原语义一致（例如用户数据文件的写入权限、顺序和重试不一定相同）。
- 新 API/协议放 `netease`，新音频管线放 `player` 或其已有下层，新下载文件操作放 `download`，平台差异用原有 `*_windows.go` / `*_other.go`。业务状态确实需要独立生命周期、测试或复用时才建功能包；新增包只能依赖更低层，不反向 import `app`。改 JSON 字段、存储路径、账号分区、授权和迁移前必须先记录兼容契约并测试旧数据。
- 数据兼容重点：`settings` 迁移和 MyGo 用户目录、网易云凭据与账号范围、播放恢复快照、`downloads.json` 与队列、上传队列、周谱/听歌账本和本机 `recognized.json`。不要改发布版本、签名、更新源或安装器来验证重构。

## 阶段计划

| 阶段 | 可独立验证的目标 | 验证重点 |
| --- | --- | --- |
| 0 审查与治理 | 确定现状与目标依赖、明确测试规则 | 对照正式构建导入图与实际调用位置 |
| 1 账号生命周期 | 统一账号世代的创建/作废与结束信号，调用方只持有快照 | 同账号重新登录、独立 pane 世代、切号后完成的写请求与回包 |
| 2 异步起播 | 把准入、待启动电台、待播放歌单收归意图模块，UI 保留业务和动画编排 | 同项重选、新请求、直接点歌、FM 退出/换模式、私信和播客晚回 |
| 3 下载索引 | 把当前目录过滤、目录恢复与跨目录保存归入下载包，不改变队列、UI 或存储格式 | 旧目录/离线盘、损坏索引恢复、旧数据重开与本地播放 |
| 后续 | 分步转移下载队列及识曲任务生命周期；逐项缩小 `signedIn` 重置面；清理有调用/构建证据的遗留代码 | 每次验证直接受影响的功能；不做批量 UI 搬迁 |

阶段按依赖顺序落地，回滚时从最后一个相关阶段开始。测试和代码修改规范见根目录 `AGENTS.md` 及应用目录 `AGENTS.md`。对“legacy”名称不能据此删除：例如 `legacySidebar` 仍被现有 UI 测试装配使用。
