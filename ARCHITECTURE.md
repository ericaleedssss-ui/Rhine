# Rhine M11 架构与维护指南

## 基线与审查方法

两轮均以 `v1.0.4`（`ebbe903`）为行为和数据兼容基线。保留 Go + MyGo，应用目录名 `M11-v1.0.3` 是历史名称，不代表当前版本。审查使用 Windows 正式构建的 `go list -modfile=release.mod -tags=mygo_noinspector ./...` 确认编译依赖，再按生产入口、状态定义、字段读写和异步回调追踪运行时依赖。Windows 基线上 `internal/app` 编入 241 个生产 Go 文件和 179 个测试文件；这是第一轮的历史快照，不作为代码规模目标。

## 目录与依赖

- `M11-v1.0.3/`：主程序、`cmd/rhine-mcp`、产品资源、构建脚本和应用测试。`main` 设版本并调用 `app.Run`。
- `mygo-v1.0.0-brand/`：通过 `release.mod` 的 `replace` 使用的本地框架 fork，包括控件、绘制/合成、音频、Window/Tray/系统集成。产品功能留在应用内，不往框架塞业务。
- `M11-v1.0.3-warm-installer/`：Windows 安装器。安装、卸载、签名和更新渠道不随应用内部重构变更。

应用生产包的依赖（省略标准库和三方解码库）：

```text
main → app → MyGo
           → playintent → accountscope
           → accountscope
           → player → MyGo/audio, netease, local, flacframe, lyrics, wordlyrics
           → netease → MyGo（平台服务）, lyrics
           → download → netease, local
           → local / lyrics
           → recognition → netease
           → speech → lyrics
           → automationpipe ← cmd/rhine-mcp（也使用 MyGo）
wordlyrics → lyrics
```

保留这些已经生效的包边界：`player` 拥有队列、播放/续播世代、解码/缓存及音频设备，`netease` 拥有 API、凭据和请求实现；不要把播放器或 API 移回页面。现有包依赖无环，但 Go 包图看不见 `internal/app` 内页面间的隐式状态依赖。

功能入口、状态归属、测试入口及敏感性能契约集中见 [CODEMAP.md](CODEMAP.md)。本机工具、目录用途和清理记录见 [WORKSPACE.md](WORKSPACE.md)。

## 状态、线程与复用约定

- `app` 持有窗口、路由、UI 任务调度和服务装配，并协调少数需要有序执行的跨模块生命周期。功能状态优先由所属模块封装；视图只读状态或派发动作。跨功能传值、只读快照或窄命令，不传 `*app` 给业务包，不暴露可写 slice/map。不要引入全局事件总线或为单个函数机械地做接口。
- `accountscope.Scope.Current` 取账号快照，`Watch` 同时取跨 goroutine 可读的结束信号。不要用 UID、QR 次数或面板 `epoch` 代替。`playintent.Pending` 只决定过期结果是否还能起播，不负责网络、缓存或改队列；直点曲目的意图仍由 `player.Player.Choice()` 表达。`download.Store.LoadFolder`/`SaveFolder` 是当前目录视图的读写边界，`Record` 只记不属于当前视图的完成项；写入索引仍由调用方串行执行。切换目录不能清掉未挂载盘记录；文件删除失败不得继续删歌词，账号云盘上传不共用本地下载生命周期。
- MyGo UI 与 `app` 状态仅在主线程访问；网络/磁盘长操作沿用现有异步契约。启动任务时捕获必要的值，在 `app.post` 内根据账号与功能任务的有效范围再次验收，然后才写状态或提示。取消用于节省工作，不代替结果验收。账号切换由 `signedIn` 编排，仍须先落旧账号账本，再结束账号世代，再清理/加载各功能；同一用户重新登录也会换代。公开首页请求按自己的生命周期验收，不随账号状态笼统取消；私信额外校验会话、面板和请求序号。
- UI 与动效放在功能 `ui_*` / `*_motion.go`，复用 `ui_kit.go`、`ui_dialog_kit.go`、`motion_kit.go` 的现有规则；保持控件 key、时间线、绘制层、可访问性标签和空闲唤醒策略。复用之前要确认原语义一致（例如用户数据文件的写入权限、顺序和重试不一定相同）。
- 新 API/协议放 `netease`，新音频管线放 `player` 或其已有下层，新下载文件操作放 `download`，平台差异用原有 `*_windows.go` / `*_other.go`。业务状态确实需要独立生命周期、测试或复用时才建功能包；新增包只能依赖更低层，不反向 import `app`。改 JSON 字段、存储路径、账号分区、授权和迁移前必须先记录兼容契约并测试旧数据。
- 数据兼容重点：`settings` 迁移和 MyGo 用户目录、网易云凭据与账号范围、播放恢复快照、`downloads.json` 与队列、上传队列、周谱/听歌账本和本机 `recognized.json`。不要改发布版本、签名、更新源或安装器来验证重构。

## 第一轮交付

| 阶段 / 提交 | 已完成 | 定向验证（均通过正式配置编译） |
| --- | --- | --- |
| 0 `ce4ac9b` | 基线审查与开发约定 | Windows 正式配置 Go 导入图与实际状态读写 |
| 1 `54785a7` | `accountscope` 统一账号快照和写任务停止信号；不动登录引导和旧账本落盘顺序 | 账号换代、登录、晚回、批量喜欢和歌单写入等 |
| 2 `e701f4b` | `playintent` 接管起播准入和待加载电台/歌单，保留私信的专用准入 | 同意图重选、晚回、直接点播、FM、播客、私信、歌单等 |
| 3 `5e31018` | 下载索引读写和标签/封面转换归属 `download`，去掉为转换而构造的临时 `app` | 索引损坏恢复、其他目录离线、只读导入、目录切换、删除、本地播放、旧版迁移等 |

需要回退时在独立分支上按逆序逐项 `git revert <提交>`，不要重写发布分支。未调整 UI 布局、缓动、动画时间线、渲染层或调度参数；本轮不额外制作安装包，也不作新的实机帧率承诺。

### 第一轮整体验证（Windows）

- 应用模块整体验证只运行一次（`./... -count=1 -timeout 120s`；`LIVE` 未开启，使用独立临时用户目录）。除 `internal/app` 外，包含测试的包均通过；`internal/app` 的 `TestHomeDiscoveryRotationSleepsAndWakes` 报告空闲时仍刷新 120 次，随后整包在 `TestListeningEntriesAndReturn/chip` 触及 120 秒超时，剩余用例未完成。
- 上述空闲刷新和在听图谱超时在本机较早的发布基线验证已有同类记录（`QA/guest-home-103/baseline-rotation.log`、`baseline-listening.log`）。未为本次重构放宽断言、改动其动画或重复运行；不能把本次整套测试记为通过。
- 应用 `go build -modfile=release.mod -tags=mygo_noinspector ./...` 成功；未生成安装包、未启动已安装应用。

## 第二轮交接

分支 `refactor/architecture-governance`，从第一轮 `032b417` 接续；本轮不再扩大重构范围。不改发布版、底层框架、动效参数或用户数据格式；手测用独立便携候选，不做安装包。

| 独立提交 | 范围与验证 |
| --- | --- |
| `91f6306` 歌词与字幕 | `ui_lyrics_timed.go` 的 `timedLyricsState` 是详情视口唯一所有者，收拢曲目切换、重新锚定和滚动步进。保留同曲目重锚定时的手势与滚动状态，不牵连桌面/舞台。新增视口生命周期用例；定向歌词跟随、设置、用户歌词、字幕跳转等 7 项通过。 |
| `831f57a` 删除确认 | 本地与云盘复用 `ui_dialog_kit.go:deleteDialogFooter`。公共部件只处理按钮、禁用及动作转发；两条业务路径保留各自的面板、异步规则和删除范围。关联用例通过。 |
| `82c4559` 旧迁移 | 全平台引用检索后删除无生产入口的 `moveOldData` / `copyFormerData` 链和仅测这段死代码的用例。现行 `settings.migrate` 和 `import_rhine.go` 未改，关联验证通过。 |
| `c164623` 侧栏 | 旧渲染链只保留为 `legacy_sidebar_fixture_test.go`，不再编入生产；去掉只写不读的 `sideEdge`。现用侧栏和共享菜单不改；侧栏/托盘定向验证仅旧 fixture 的 `TestSidebarPlaylistCollapse/mine`、`/saved` 失败，与 `QA/cloudy141-complete/baseline.log` 一致。 |

- **最终整体验证（2026-11-30，Windows）**：用 `release.mod` / `mygo_noinspector`，隔离用户目录，未开启 `LIVE` / `NM_FRAMES`。`go test ./... -count=1 -timeout=180s` 只跑一次：12 个包通过，`internal/app` 未通过。`TestHomeDiscoveryRotationSleepsAndWakes` 的 120 次空闲刷新与既有基线一致；随后在 `TestListeningFrameLifecycle` 执行约 17 秒时触及整包 180 秒上限，后续用例未完成。
- **超时复核**：同机、同正式配置，各单跑一次 `-run '^TestListeningFrameLifecycle$' -count=1 -timeout=90s`。第二轮 `557b9ad` 通过（22.60 秒，带 CPU 采样），第一轮 `032b417` 通过（23.27 秒，用 Go overlay 还原本轮修改过的 20 个 Go 文件）。该用例直接驱动在听图谱，不经过重构的歌词、侧栏或弹窗入口。`ui.NewTester.Advance` 会求值动画期间到期的帧，约 85% 的 CPU 样本累计在软件光栅化的 shader 解释器 `Program.Color` 路径。全量套件的剩余预算比该用例正常耗时短；未发现第二轮引入该超时的证据。这不是实机掉帧数据，也不代表其余用例已通过。
- **构建与交付**：正式配置 `go build … ./...` 已通过。手测候选从同一治理分支构建，隔离名称、文件关联、默认下载目录和 MCP 管道，不接正式更新源；不修改分支产品代码。未重复跑全量测试，也没有新的实机帧率结论。

## 第三轮应用层治理（2026-12-06）

参考现有 Cloudy 适配和 MyGo 主线程约定，保留 `app` 的窗口、路由、调度及账号切换编排。Rhythmbox 的 Shell 和 KDE Elisa 的应用对象也集中装配播放器和功能对象，各自保留功能的状态边界。 [Rhythmbox Shell](https://github.com/GNOME/rhythmbox/blob/master/shell/rb-shell.c) · [Elisa 应用对象](https://github.com/KDE/elisa/blob/master/src/elisaapplication.cpp)

| 功能 | 状态归属和调用边界 |
| --- | --- |
| 账号切换 | `signedIn` 控制旧账号结算、账号换代、功能重置和新数据加载的先后。各功能负责清除自己的状态。 |
| 私信、通知、收藏社交 | 功能间用关闭动作交接面板。通知和收藏社交关闭后保留已有数据及草稿，账号换代分别清空。私信继续区分账号世代、面板关闭和会话请求，保留原有贴纸资源释放和晚回验收。 |
| 云盘与批量操作 | 云盘负责取消读取、清空账号数据和判断曲目是否在云盘。删除回执由批量选择入口处理已成功删除的条目。侧栏和背景仍就地读取渲染所需的云盘数据，避免为绘制路径增加快照或复制。 |
| 本地下载和云盘上传 | 本地下载队列按本机恢复，曲目权限依赖登录会话。云盘上传按账号保存并恢复，云盘列表读取另有取消条件。继续沿用各自的存储、取消和恢复入口。 |
| 首页业务数据 | `home_sections.go` 管加载入口、跨天更新和账号重置。`home_memo.go` 在换代前关闭旧账号的听歌记录。公共推荐与账号数据保留各自的结果验收条件。 |

首页局部 Painter、侧栏与页面几何、播放详情、私信动效与缓存继续沿用现有协作方式。这些路径依赖相同主线程上的状态和执行顺序。调整它们会扩大视觉和性能验证范围，当前收益有限。
