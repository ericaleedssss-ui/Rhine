# Rhine M11 开发交接

2026-12-10 · `M11-architecture` / `develop` · 正式基线 `ef960c27`（v1.1.5）。本轮仅制作本地试用包，不改版本号、不发布。之前的 Cloudy 适配交接可用 `git show 1b283f33:SESSION-HANDOFF.md` 查阅。

## 下一轮从这里接续（当前有效状态）

- **迷你模式内存（2026-12-10）**：浮动背景复用像素缓冲和 GPU 纹理；拖动期间整屏折射素材最多 144 万像素，停稳和停靠采用原分辨率。标准缩放使用 592×300 DIP 背板，放大时按需切换至 780×448 DIP，停靠仍用同一 HWND。主窗隐藏后释放渲染资源，恢复时重建；迷你模式形态切换和松开拖动后按需回收瞬时分配。Windows 4K／200% 隔离实测工作集，收起 196 MiB，展开稳定 235 → 211 MiB，移动中 244 → 219 MiB，松手约 3 秒 235 → 211 MiB。原生截图见 `QA/mini-mode-memory-200-2026-12-10`。
- **迷你模式交互更新**：Windows 启动只有主窗。进入时主窗立即隐藏到托盘，播放栏飞成收起的迷你胶囊。点击或悬停可展开；展开态右上「返回主窗口」先将面板收成胶囊，再从胶囊当前位置飞回播放栏，主窗在飞行后半程显示，播放栏在落位时接上。轻量动效也有双向过渡。Windows 原生截图见工作区 `QA/mini-mode-return-fold-2026-12-10`。
- **接续点**：`H:\Development\Rhine\M11-Source\M11-architecture` 的 `develop`。`37a7995d` 用光幕替代旧小窗，`41f55ec6` 恢复主界面原图标，`b80eac0f` 只登记试用包。后续从实际 `develop` 接着做，不按这些 SHA 回退。先跑 `git status -sb`、`git log -1 --oneline`，再读工作区、仓库、`M11-v1.0.3` 的 `AGENTS.md` 和 `CODEMAP.md`「Windows 刘海播放器」。
- **主界面不改外观**：主窗口顶部和底部播放栏继续用原小窗图标、位置和样式，只把点击目标换成新的「迷你模式」。**不要再换成胶囊图标**。旧小窗及其菜单已删除；托盘不再单列「灵动岛」开关，只留一个「迷你模式」入口，设置也用「迷你模式」。
- **窗口行为**：`ui_mini.go` 负责入口和主播放栏形变，`ui_notch.go` 管光幕窗口。Windows 迷你窗只在本次进入迷你模式后存在，旧 `Notch` 常驻设置不会启用它。左上封面仍可打开主窗的正在播放页，托盘「打开 Rhine」也可回主窗。不用 `SetOpacity` 淡入/淡出 DirectComposition 光幕 HWND。悬停开合、悬浮折射与单 HWND 停靠继续由迷你窗处理；右键按住时先在任务栏槽内渐显凹槽，松手才沉降。
- **展开卡片**：保留 `544×226` DIP、`R28`、现有封面取景和 `350×114` 词幕（双语/纯原文、长句缓动与动态羽化）。顶栏链接一次点击复制、成功短暂变橙、不弹菜单；旁边的锁与卡片设置「固定展开」同步。底栏保留喜欢、上一首、播放／暂停、下一首、音量五键的原坐标；音量调播放音量，不开设备页。删除的是底栏的热评和桌面歌词两个按钮，不是中央内容：两个热评选项固定开启，间奏自动热评、演唱时显示歌词。独立桌面歌词仍可从主界面或托盘开启。下文是历史记录，不代表当前布局。
- **试用包**：`H:\Development\Rhine\builds\Rhine-M11-v1.1.5-preview-41f55ec-windows-x64\Rhine-M11.exe`。已核对 Windows x64、`vcs.revision=41f55ec626d2fb26b4cc5047aca1f48b7088952d`、`vcs.modified=false`。先退出正在运行的旧版，再启动此包。
- **验证**：`TestMiniModeNativeRoundTrip`（交互 Windows，`RHINE_ISLAND_NATIVE=1`）及 `TestIslandRightTools` 已通过。原生渲染截图在 `H:\Development\Rhine\QA\mini-mode-original-icon-2026-12-10`，`01-header.png` 是恢复图标后的顶栏，另有形变、歌词/热评、返回、托盘和设置截图。上一轮全量测试有页面位置断言失败、听歌室用例使应用包 120 秒超时；亮玻璃透射与 `TestQuietCard` 律动页断言是已知基线问题。未在图标修正后重跑全量或原生拖停/折射。不借下一轮需求顺手修这些问题。
- **已暂停，不要主动接着查**：首页周谱/听歌周报口径差异、网易云官方听歌排行上报。已知 Rhine 有发请求、一部分播放可与网易云「最近播放」对上，但 HTTP `200` 不证明官方周榜计数，原因未定。只做过本机只读核对；未改统计或上报逻辑，未补发历史。等用户明确要求再继续。
- **下一轮做什么**：等用户下一条具体需求，只做必要的定向测试；涉及 UI 看实际渲染截图，不只检查命中框。Windows 正式配置用根目录 `Manage-RhineWorkspace.ps1 run --isolated-profile`、`GOWORK=off`、`CGO_ENABLED=0`、`-modfile=release.mod -tags=mygo_noinspector`。若需试用包，从干净提交在根目录运行 `.\Build-Rhine.ps1 -PortableDirectory`，用 `go version -m` 核对提交和 `vcs.modified=false`，给出准确 `.exe` 路径。不动 `M11-release`（正式基线 `ef960c27`），不改版本号，不推送、不发布。

## 本轮结果：底栏图标等重与音量／歌词换位（2026-12-09）

- 从 `8c78a242` 接续，只校准六个次级图标的实际轮廓和中心，播放键与命中框不变。「音量」移到「词」左边，「词」和桌面歌词飞行落点同步移至最右。
- `TestIslandCinemaVolumeTransport`、`TestIslandClickAndSeek` 与独立 `TestIslandNativeLyricsFlight` 通过；已查看 `QA/island-control-balance-2026-12-09` 的 100% 暗色／140% 亮色改前改后，并检查了实心红心与静音图标。组合 `TestIslandNativeRoundedEdges` 在亮色玻璃透射子阶段失败（[168, 168]）；用原提交文件作覆盖层对照，`8c78a242` 同样失败，本轮没有修改材质或拖停逻辑。

## 本轮结果：展开态七键、音量和锁定（2026-12-09）

- 接续 `ce377a6a`。七键按热评、喜欢、上一首、播放、下一首、词、音量排列，保留中间五键与歌词飞行坐标。右上链条位置和反馈不变，原扬声器位置使用小窗同款开/闭锁和圆形悬停效果；与设置「固定展开」共用 `NotchPinOpen`，不修改 `MiniLocked`。右下扬声器支持点击打开同卡片音量滑条及滚轮调音量，不再进入输出设备页。
- 仅验收 `TestIslandCinemaCopyLink`、`TestIslandCinemaHotCommentAction`、`TestIslandCinemaVolumeTransport`、`TestIslandCinemaPinOpen`。离屏截图在 `QA/island-transport-lock-2026-12-09`（100% 暗色、140% 亮色）。未重跑原生拖停/折射或全量；不改版本、不推送。

## 本轮结果：悬浮胶囊真实折射（2026-12-09）

- 从 `d3892c10` 接续。旧版悬浮停稳后没有背景快照，折射强度只影响外缘。Windows 10 2004+ 现在限频读取卡片后面的小范围像素，读取时临时排除自己的顶层 HWND、立即还原捕获属性，不隐藏窗口；背景像素不变复用旧纹理，不触发重绘。系统禁用透明或采样不可用时回退原合成材质。拖停、任务栏子窗及展开交接仍走原快照路径。
- GPU 折射集中在悬浮胶囊边沿，100% 保留中央内容对比。只跑 `TestIslandNativeFloatingRefraction`、`TestBarGlassCompiles`：交互桌面 200% DPI 的 0%/100% 条纹对照有 10 个像素行达到位移阈值，同时确认背景变化后更新、静止复用和捕获属性还原。截图位于 `QA/island-floating-refraction-2026-12-09` 的 `native-floating-bend-{0,100}.png`。未重跑停靠/拖拽或全量，不改版本或发布树，不推送。

## 本轮结果：统一设置与输出面板，链条复制反馈（2026-12-09）

- 从 `fd2bd5e5` 接续，按 `design-drafts/island-cover-bloom.html` 重排原地设置六项控件和音频输出双列滚动卡片。展开、设置、输出统一 `544×226` DIP、R28；扬声器仍为无圆框图标，选择输出后返回展开态。链条成功复制时短暂变朱红，约 1.1 秒恢复，失败不显示成功色，均不加文字或浮层。
- 固定展开防鼠标移开自动收起；暗/亮/透明三档兼容旧亮玻璃设置。滑块使用主界面材质共用的明暗透明度及折射强度字段，拖动实时刷新，松手保存。有干净背景快照时走 GPU 折射，无快照的悬浮位置只有实时透射和边缘着色，不声称连续桌面折射。透明档封面左侧渐隐保存在位图缓存中，系统禁止透明时仍走不透明后备。
- 定向 `TestIslandCinemaCopyLink`、`TestIslandUnifiedSheets`、`TestIslandOutputMenu`、`TestIslandGlassTransmission` 通过；截图在工作区 `QA/island-unified-panels-2026-12-09`。没有重跑全量、原生任务栏拖停或实机 GPU 折射测试；保留既有单 HWND 停靠与按住时凹槽，未实施原型建议的双窗常驻胶囊。
- 从干净提交导出同版本本地试用包；不改版本号、不动 `M11-release`、不推送或发布。

## 本轮结果：展开态顶栏改为纯图标（2026-12-09）

- 在 `develop` 的 `63ec73d4` 上接续。展开态右上为热评 / 链条 / 扬声器，三个入口均无圆框。分享原位仅显示软件原有链条图标，点击一次即复用歌曲菜单的剪贴板动作。不显示「复制链接」文字，不开分享浮层；复制结果只作无障碍播报。热评和输出设备仍在岛内打开。
- 本次最终调整仅运行 `TestIslandCinemaCopyLink`：100% 暗色、140% 亮色均验证一次点击传入当前歌曲 URL、不开菜单、不打开主窗，输出设备仍可点击。查看两档顶栏渲染截图：工作区 `QA/island-link-icon-2026-12-09`。按要求未重跑停靠、拖拽或全量测试。
- 从干净提交用 `Build-Rhine.ps1 -PortableDirectory` 导出本地试用包；不改版本、不推送、不发布。

## 本轮结果：展开态「光幕沉浸 / Cinema Panorama」（2026-12-09）

- 在 `develop` 的 `c0efa0d9` 基线上接续（不是其父提交 `6b5112a4`）。对照 `H:\Development\Rhine\design-drafts\island-cover-bloom.html`，仅替换展开卡片；未改拖停生产逻辑、亮暗胶囊材质、`M11-release` 或版本号。
- 展开 `544×226` DIP、圆角 `28`；背板 `780×448` DIP。全景左侧保留封面清晰画幅，右侧渐进毛玻璃与暗色／珍珠亮色遮罩。使用共享封面缓存，按 `(trackID, cover, dark)` 在后台合成并保留一张位图，换歌/切色不串图、晚到封面短淡入，无逐帧 CPU 模糊。保留原同窗 Blur → Morph → Crystallize。
- 顶栏是可点击的歌曲胶囊和原地输出按钮；中部是前句、跟唱当前句、可选译文和后句，无时间轴回退歌名/歌手；底部是通栏乐谱、等宽时间和居中五键。桌面歌词返回和控件共用几何，并区分实际 HWND 起点与逻辑岛体位置。
- 证据目录：工作区 `QA/island-cinema-panorama-2026-12-09`。查看了 `native-cinema-dark.png`、`native-cinema-light.png`、`native-cinema-taskbar-140.png`、`native-taskbar-docked.png` 与收起态样张。实机 200% DPI 上 140% 展开未见黑角、文字裁切或底部按钮溢出；桌面歌词往返与缩放后按钮落点误差在 2 DIP 内。定向 Windows 正式配置，未跑全量。
- 最终定向与三个 Windows 原生用例同轮通过，日志 `targeted-and-native.txt`。按住右键时凹槽内 7248 个采样点变化；松手 Y 1980 → 2038 → 2074、背板矩形不变。真实右拖早期有屏幕/悬停采样波动；最终按 UIA 实际预览槽与落座槽中心取样，仍检查靠近加深、移开撤销、落座和悬停开合。原生窗口暂停/静置分别观察 280ms 无词幕重绘；播放 855ms 内采到 115 个不同词幕绘制时戳，最大观察间隔 16ms。这不是 DWM 提交帧率或功耗测量。
- 本地试用继续使用 `Build-Rhine.ps1 -PortableDirectory` 从干净提交导出；不推送、不发布。正式版工作树保持不动。

## 本轮结果：按住右键的任务栏凹槽及交接跳变（2026-12-09）

- 用户指出缺少的是按住右键时的任务栏内凹槽，不是松手后的反馈。基线 `6b5112a4` 的实机像素采样确认：有效槽内变化为 0，已有预览只处理岛体自身。对照 HTML 的 Optical Immersion：靠近时按距离逐渐显出内凹槽、增加吸附，近处才切紧凑；离开即退回，松手才真正挂靠。
- 同一 HWND 绘制岛体及 UIA 核实槽内的半透明凹槽，不加常驻窗。实机还发现 200% 主屏底部的透明画布跨入下方 150% 屏导致误选 DPI。现在把画布限制在目标显示器内，岛体在画布内偏移；松手从上一帧位置沉降，交接不跳到新验出的槽，悬停展开/收回不再依赖窗口跨屏重排。
- 交互桌面定向通过：按住右键时槽内变化 7248 个采样点、靠近渐显和移开消失；松手 Y 1980 → 2039 → 2074，原生画布矩形不变；实际悬停打开、移开收回、5 次展开与 140% 面板测试通过。截图：工作区 `QA/island-held-recess-20261209/native-held-recess.png`。未做逐帧闪烁统计、帧率测量或逐块屏幕/自动隐藏验收。
- 基于 `develop` 导出同版本号的本地试用包，未发布、未推送，未改 `M11-release`。

## 本轮结果：液态玻璃、VSync 单窗动效与视觉对齐（2026-12-09）

- 基于 `68ba549e` 继续在 `develop` 落地 `design-drafts/island-rhine-glass.html` 的材质、帧率、动效与版式细节，未改版本号、未推送、未动 `M11-release`。
- **真 GPU 液态玻璃与高通透悬浮态**：新增 `island_backdrop_windows.go` / `island_backdrop_other.go`，在任务栏落位前、任务栏向上展开前及右键拖动起手做一次性无遮挡快照并拼接任务栏与工作区底图（零逐帧截屏），直接驱动 Rhine 原生 GPU `barGlassShader()`（Snell 折射、色散、方向性高光）；静止悬浮态采用无发灰/发绿偏色的高通透 DirectComposition 亮/暗玻璃与紧贴外缘的折射倒角。
- **VSync 全刷流畅度与单窗向上展开**：停靠/归位滑移（`stepDockMove` / `stepIslandReturn`）、封面旋转、迷你音符、五线谱波形与歌词逐字扫光全部切到 `AnimationFrame()`（仅播放/动效期间续帧，静置零空转）；底部任务栏展开/收起改在单一固定 HWND（`660×448` DIP）内由同一 GPU 时钟向上生长与回落（`beginDockExpand` / `beginDockCollapse` / `completeDockCollapse`），消除 `SetWindowPos` 与形变不同步；形变期间 `clipEdgeAt(..., growOnly)` 配合 `SetWindowRgn(..., bRedraw=0)` 避免逐帧重设窗口区域。
- **视觉与交互对齐**：补全离去态与进入态的 Blur → Morph → Crystallize 模糊形变、停靠态悬停微胀与光学沉降回弹、光学居中自定义扬声器图标、带高光与柔光的朱红播放圆钮、舒展五线谱波形与白心珠玉指针、左右方向独立 Alpha 羽化、任务栏宽阔档（396 DIP）双栏乐谱排版，以及凹槽分段式原地设置与朱红选中态音频输出列表。
- **实机右拖入栏与光学沉降修复**：修复 `island_dock_uia_windows.go` 在真实播放进程中被已有 STA COM 线程触发 `RPC_E_CHANGED_MODE (0x80010106)` 导致 UIA 返回空并卡死在任务栏上方的问题（同时放宽超时 600ms、节点上限 2048、过滤全栏背景容器）；右键按下即预探测任务栏空位并在探测回包后即时刷新当前拖动；改用 `GetMonitorInfoW` 物理矩形校验；拖动跨过任务栏边缘时允许阻尼表面张力浸入任务栏内（保留 10 DIP 落位缓冲并 `keepOverTaskbar` 避免被透明任务栏遮挡），叠加实时弯月面高光、折射增强与微压扁；松手后沉降挂入 Explorer 并播放 400ms 液态回弹 + 660ms 任务栏边缘扫光与内层漫反射光波。
- **验证边界（如实记录）**：
  - 隔离正式配置构建 `go build -modfile=release.mod -tags=mygo_noinspector ./...` 通过。
  - 定向单测 `^(TestIsland|TestNotchWindowsEdgeHover|TestNotchRegion|TestBarGlass|TestGlass)` 全部通过（含新增 `TestIslandDockSingleHWNDBloom`、`TestIslandGlassTransmission` 测得暗/亮玻璃中心红通道差值 66/68、不透明回退 0，以及 `TestIslandVisualGallery` 10 张全形态暗/亮视觉采样图，存放在工作区 `QA/island-gemini-verify` 并已逐张核验）。
  - 当前沙箱终端运行在隔离桌面上（无 `Shell_TrayWnd` 且屏蔽屏幕 `BitBlt`），因此未在实机桌面跑通 `RHINE_ISLAND_NATIVE=1` 三个交互原生用例；已从干净提交用 `Build-Rhine.ps1 -PortableDirectory` 导出本地试用包供用户在实机 60/120Hz 桌面直接体验与核验。

### 上一轮记录（68ba549e，2026-12-09）

- `develop` 本地提交 `719114ca`（右拖与沉降）、`68ba549e`（停靠三档与玻璃）。未改版本、未推送、未发布或导出新试用包；`M11-release` 未动。
- 在本机主屏 200% 缩放下，对照 `729c45cc` 用真实 Windows 右键消息和 Explorer 验证。边界往返的预览切换 3 → 0 次；松手位移从 0 变为 94 物理像素（Y 1980 → 2026 → 2074），同一 HWND 真正挂入 Explorer；拖出未改常驻位置。此数值是窗口位置采样，不是帧率或逐帧闪烁测量。
- 停靠三档在实机空位测得 240/316/396 DIP，高度目标仍是 38 DIP；定向测试覆盖空位缩窄和仅封面、850ms 悬停与走廊、140% 原地面板和五次展开收回不裁切。未测多屏、自动隐藏或 60 FPS。
- 亮／暗玻璃在同一窗口换测试底色后，中心红通道变化 58/57，不透明回退变化 0；圆弧边缘像素采样通过。已查看测试截图，证据在工作区 `QA/island-dock-glass-20261209`。关闭透明仍走不透明回退；不是桌面折射。
- 隔离 Windows 正式配置定向测试 `^(TestIsland|TestNotchWindowsEdgeHover|TestNotchRegion)`（`RHINE_ISLAND_NATIVE=1`）通过。未跑全量。后续如需试用包，按工作区构建流程从可复现的干净提交导出，不用旧的 `729c45c` 试用包判断本轮效果。

## 下一轮待办：先修任务栏实机体验（原交接，已实施；验收边界见上）

### 接手位置与边界

- 工作区：`H:\Development\Rhine`。在 `H:\Development\Rhine\M11-Source\M11-architecture` 的 `develop` 继续，勿改 `M11-release`。交接时工作树原本干净，`develop` 比 `origin/main` 领先 3 个提交：`4fab5b4f` 真正挂入任务栏、`e013826e` 修复反复展开裁切、`729c45cc` 玻璃与交互改版。正式基线 `ef960c27`（v1.1.5）。本轮不改版本号、不推送、不发布。
- 先读工作区及仓库 `AGENTS.md`、`CODEMAP.md` 的「Windows 刘海播放器」、`M11-v1.0.3/AGENTS.md`。完整参考 `H:\Development\Rhine\design-drafts\island-rhine-glass.html` 的「双栏乐谱」与「光学沉降」；不把 HTML 搬进源码。玻璃参数对照 `internal/app/ui_barglass.go`（路径相对应用目录 `M11-v1.0.3`）。
- 用户试用包：`H:\Development\Rhine\builds\Rhine-M11-v1.1.5-preview-729c45c-windows-x64\Rhine-M11.exe`。下面是这版的实机反馈和接手建议，不是已完成的修复。

### 1. 右键拖入／拖出：卡顿、闪烁，光学沉降看不出来（优先）

- 用户要的是同一个灵动岛在松手后看得见地融进任务栏，真正挂入 Explorer，不是贴在任务栏上方，也不只是亮一下；拖出时自然回到悬浮。先实机复现右键拖近、边缘来回、松手、拖出。现有原生测试直接驱动停靠，不代表真实鼠标拖动体验已验收。
- 代码已确认：`island_dock_windows.go` 的 `previewIslandDock` 每次移动枚举任务栏并重算预览，进入有效区后岛体可能已对到最终槽位，松手动画虽运行却几乎无位移；`ui_island_adjust.go` 的拖动路径查询显示器、预览形态还可能反过来影响命中尺寸。同槽位反复失效重绘，以及形变期间的窗口区域更新、内容模糊合成，都是待采样的性能点，不要把它们写成已经证实的闪烁根因。
- 建议先固定本次拖动的命中几何，对进入／退出做滞回，复用显示器与任务栏信息，只在状态或尺寸变化时重绘。靠近时留一点距离，松手才完成短而可见的沉降和一次高光反馈，交接前后尽量保持几何与绘制连续。拖动阶段以移动窗口为主，不额外常驻窗口、不做逐帧截屏、不增加空闲轮询。

### 2. 停靠态也能调「紧凑／标准／宽阔」

- 用户发现悬浮时切档有效，停靠后没变化。已确认 `NotchWidth` 只被悬浮布局读取；`dockSlot` 以固定 316 DIP 为目标，按安全空位缩短，实在放不下文字时只显示封面。不是 Windows 禁止调宽度。
- 建议同一组三档在停靠态也生效，使用适合任务栏的独立目标宽度，设置标签同步去掉「仅悬浮」的暗示。调档时重新核对当前槽位，空位不足就缩到安全宽度或退到仅封面。不要挤压或覆盖系统图标，不把设置重算加进逐帧拖动。宽度仍与悬浮缩放独立，停靠高度保持目标 38 DIP，不随 `NotchScale` 放大。

### 3. 玻璃质感：不再像实心贴片

- 用户希望保留 HTML 的通透中心、方向性边缘高光与局部柔光，不要整卡横纹、假描边或阴影遮问题。保留亮／暗玻璃与关闭透明效果时的降级。先查实际 Alpha 合成与不透明回退；区分绘制是否硬件加速与窗口能否合成逐像素 Alpha。独立 HWND 不具备原型相同的背景采样条件，不把模拟玻璃称为真实桌面折射，也不为折射逐帧截屏。
- 若实机仍有轮廓锯齿，从原生裁剪、最终 Alpha 合成和 DPI 查；不要继续靠改半径、描边、模糊或阴影碰运气。若改动边缘链路，用实机截图与边缘像素采样验证。

### 保留的行为与定向验收

- 保留 UIA 安全槽位和同一 HWND、`e013826e` 在挂靠／脱离时恢复物理尺寸、850ms 悬停防误触及「槽位＋过渡走廊＋卡片」命中、原地设置／输出设备及 140% 面板不裁切。普通右键拖动不改常驻位置，Shift 拖动才保存，中键只平滑归位，默认位置与默认尺寸分别重置。保留现有播放与桌面歌词交互。
- 用户要求节省 token、不要反复验收。优先用鼠标在本机验证拖入、拖出、来回划过边缘不闪、松手沉降可见；再验停靠三档和空位不足情形、反复展开不裁切。目标拖动流畅（约 60 FPS），只报告实际观测或测量结果。旧测试在本机 200% DPI 通过，不代表本次反馈已经解决或多屏、自动隐藏已经覆盖。
- 从工作区根目录用 `Manage-RhineWorkspace.ps1 run --isolated-profile` 运行 Windows 正式配置关联测试：`GOWORK=off`、`CGO_ENABLED=0`，执行 `go -C M11-Source/M11-architecture/M11-v1.0.3 test -modfile=release.mod -tags=mygo_noinspector ./internal/app -run '^(TestIsland|TestNotchWindowsEdgeHover|TestNotchRegion)' -count=1`（从其他目录执行则调整 `-C`）。交互桌面可加 `RHINE_ISLAND_NATIVE=1` 验证 `TestIslandNativeTaskbarDock`、`TestIslandNativeRoundedEdges`。上轮全量有失败／超时，不把它表述为全绿。需交付本地试用包时用工作区根目录的 `Build-Rhine.ps1 -PortableDirectory`，不写入源码树。

## 灵动岛：Windows 任务栏停靠原型

- 保留悬浮模式。右键拖入横向任务栏空位时预览紧凑胶囊，松手后动画吸附，再把同一个透明窗口挂为 Explorer 任务栏子窗口；点击向桌面展开，收起后挂回。右键拖出恢复悬浮，不覆盖常驻位置；停靠状态不跨重启保存。
- [源码入口与测试](CODEMAP.md)：`ui_island_dock.go` 管状态与动画，`island_dock_windows.go` 管 HWND 挂靠，`island_dock_uia_windows.go` 在后台探测空位。找不到安全空位或 DPI 感知模式不兼容时不挂靠。
- 修复重复展开后裁切：在本机跨进程挂靠会将原生窗口的尺寸缩到约 75%，仅移动窗口会保留这个缩小后的尺寸。挂靠和脱离时按目标屏幕的物理像素恢复完整窗口尺寸；动画帧仍只移动。
- 本机 200% 缩放下，`TestIslandNativeTaskbarDock` 验证真实挂靠、连续五次展开收回的窗口尺寸及右侧/底部像素、拖离不改常驻位置。`TestIslandNativeRoundedEdges` 和 `TestIslandTaskbarGap` 通过。自动隐藏和 Explorer 重启未实机验证。
- 从工作区根目录执行 `./Build-Rhine.ps1 -PortableDirectory` 导出本地试用版。试用前从托盘退出已有实例，打开新包后在设置中启用默认关闭的灵动岛，再尝试拖到任务栏空位。

## 玻璃与交互更新

- 原型：工作区 `design-drafts/island-rhine-glass.html`。实现双栏乐谱、原地设置和输出设备、五线谱寻址以及停靠槽内的光学沉降高光。不复制 HTML，不逐帧截屏；材质为 DirectComposition 透明加边缘高光，不是真实桌面折射。
- `NotchLightGlass` 可选亮色玻璃，旧 JSON 缺省为暗色；缩放和位置沿用既有字段。任务栏 38 DIP 胶囊不受悬浮缩放影响，独立安全空位和跨进程尺寸保护保留。
- Windows 正式配置定向通过；本机 200% 缩放覆盖悬停早离、任务栏悬停并集、140% 原地设置与反复展开无裁切、桌面歌词往返。真实帧率、多屏和自动隐藏仍未验收。
