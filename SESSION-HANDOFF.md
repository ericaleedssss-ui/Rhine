# Rhine M11 开发交接

2026-12-09 · `M11-architecture` / `develop` · 正式基线 `ef960c27`（v1.1.5）。本轮仅制作本地试用包，不改版本号、不发布。之前的 Cloudy 适配交接可用 `git show 1b283f33:SESSION-HANDOFF.md` 查阅。

## 灵动岛：Windows 任务栏停靠原型

- 保留悬浮模式。右键拖入横向任务栏空位时预览紧凑胶囊，松手后动画吸附，再把同一个透明窗口挂为 Explorer 任务栏子窗口；点击向桌面展开，收起后挂回。右键拖出恢复悬浮，不覆盖常驻位置；停靠状态不跨重启保存。
- [源码入口与测试](CODEMAP.md)：`ui_island_dock.go` 管状态与动画，`island_dock_windows.go` 管 HWND 挂靠，`island_dock_uia_windows.go` 在后台探测空位。找不到安全空位或 DPI 感知模式不兼容时不挂靠。
- 修复重复展开后裁切：在本机跨进程挂靠会将原生窗口的尺寸缩到约 75%，仅移动窗口会保留这个缩小后的尺寸。挂靠和脱离时按目标屏幕的物理像素恢复完整窗口尺寸；动画帧仍只移动。
- 本机 200% 缩放下，`TestIslandNativeTaskbarDock` 验证真实挂靠、连续五次展开收回的窗口尺寸及右侧/底部像素、拖离不改常驻位置。`TestIslandNativeRoundedEdges` 和 `TestIslandTaskbarGap` 通过。自动隐藏和 Explorer 重启未实机验证。
- 从工作区根目录执行 `./Build-Rhine.ps1 -PortableDirectory` 导出本地试用版。试用前从托盘退出已有实例，打开新包后在设置中启用默认关闭的灵动岛，再尝试拖到任务栏空位。
