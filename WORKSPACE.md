# 本机工作区与工具

2026-11-30 Windows 只读盘点。以下位置供本机复用，不是构建依赖。测试命令见 [应用 AGENTS.md](M11-v1.0.3/AGENTS.md)，正式打包见 [RELEASING.md](M11-v1.0.3/RELEASING.md)。

## 现用环境

| 项目 | 位置与约束 |
| --- | --- |
| Git / 源码 | `E:/Git/cmd/git.exe`；`H:/Development/Rhine/M11-Source/M11-v1.0.4-release` 是 `main`，同级 `M11-v1.0.4-architecture` 是 `refactor/architecture-governance`。当前仓库只登记这两个 worktree；`rhine-go` 是独立源码，不是工具链。 |
| Go | `H:/Development/Rhine/rhine-go-toolchains/go1.27.3/go/bin/go.exe`；另一个已知目录 `E:/Rhine-Go-Toolchains` 为空。共享 `GOCACHE=E:/DevCache/go-build`（约 15.12 GiB）、`GOMODCACHE=%USERPROFILE%/go/pkg/mod`（约 0.28 GiB），不要作为 Rhine 专用缓存清理。 |
| 脚本 / SDK | PowerShell 7、主机 Python 3.11.9、Rhine 目录 Python 3.12.14、`E:/New Folder/node.exe` v24.13.0；Codex 另有随应用交付的工具。日常 Go 应用验证不需要 Node、Windows SDK 或安装器工具。已查常规位置未定位 MSVC、NSIS、Zig，`dotnet --list-sdks` 无结果；正式发布时再查现有工具的实际路径。 |
| 浏览器 | 系统 Chrome、Edge 已有。复查找到 `cache/temp/rhine-layout-python/playwright` 的 Python Playwright 1.65.0 和驱动（约 95.5 MiB），未在该包、Rhine 缓存或已查默认目录发现独立 Playwright 浏览器二进制；`edge-shot` 与天气参考目录是浏览器 profile，不是额外 Chromium。原生应用测试用 `ui.NewTester`。 |

## 缓存组成

`H:/Development/Rhine` 第一轮逻辑大小约 **80 GiB**（主要另有 `_旧版归档` 17.72、`smtc-source-migration` 10.46、`QA` 9.20、`M11-Source` 1.65 GiB）。本次单独复查 `cache`：**35.44 GiB / 464,068 个可读文件**，早先约 35.33 GiB；`temp` 仍在变化。大小未去重，不跟随 13 个 reparse point，另有 2 个无权访问目录。

| `cache` 子目录 | GiB | 实际内容与结论 |
| --- | ---: | --- |
| `high-refresh-20261113` | 12.35 | 多轮高刷候选、QML/Qt 运行时、截图、测量及实验上下文。 |
| `temp` | 6.00 | 约 3.25 GiB 图片/视频，另混有独立应用和测试 profile、构建临时目录，以及 WinGet、VS Code、OCCT 等非 Rhine 产物；不可整体处理。 |
| `performance-20261109` | 4.05 | 性能便携候选、调试构建及资源。`portable-performance-candidate` 单项 0.43 GiB，还含 `data`，不能视同可重编的纯输出。 |
| `detail-cadence-20261113` | 3.53 | 每轮约 0.35 GiB 的详情候选和焦点测量。与高刷目录一起比过 83 个 `candidate` / `focused` 目录，无完全相同的文件名和大小清单。抽查高刷 `wall-live-20261115-layer/candidate` 与 `wall-live-20261115-bind/candidate`，54 个匹配 DLL 的 SHA-256 相同（约 119 MiB），但整目录不同，也不能单独抽掉 DLL 破坏旧包。 |
| `github-package-20261109` | 0.80 | 发布暂存、ZIP、仓库 bundle 和完成记录；不能按目录名判断可删除。 |
| 两份 `go-cloudy141-followup-*` | 1.10 | `README`、`trim.txt` 和哈希对象确认是任务专用 Go 构建缓存；不是上表共享缓存。 |
| 其余合计 | 7.60 | 包括社交/歌单 QA、内存测量、若干上游 Git 参考 clone、pip（0.31 GiB）、npm（0.22 GiB）及零散备份。 |

## 清理清单（本次未删除）

以下路径相对 `H:/Development/Rhine/cache`。执行前确认无进程使用；只处理列出的精确路径，不使用通配符扫目录。

| 明确可清理的对象 | 逻辑大小 | 损失或代价 |
| --- | ---: | --- |
| `go-cloudy141-followup-test` | 762.57 MiB | 任务专用 Go 缓存；含一个内嵌于缓存对象目录的 review EXE，属于编译产物。下次历史任务冷编。 |
| `go-cloudy141-followup-build` | 365.18 MiB | 同类独立 Go 缓存。下次历史任务冷编。 |
| `temp/rhine-m11-final-445c45ab7e50437983b4cfb4f2b2e2e4` | 0.71 MiB | 第一轮隔离测试 profile，已确认是合成数据和缓存。若要保留测试现场，先归档。 |

- **确认实验退役后再清**：`edge-shot`（7.84 MiB）、`temp/rhine-weather-reference-u43epx2b.xps/profile`（6.98 MiB），清理会丢掉网页测试会话，保留同级 `reference.html`，不得删除系统 Edge/Chrome profile；`temp/rhine-layout-python`（约 95.5 MiB）应先确认旧截图脚本不再引用，重建需复用现有 Python 与记录的版本。`temp/WacomWeb/EBWebView` 属于其他应用，不在本清单。pip/npm 缓存只在确认不需离线安装且有明确腾空间需求时考虑回收。
- **保留待归档**：`cache` 内识别出 15 处 `.git` 根或指针。`M11-Source` 的 28 个目录中，除两个登记 worktree，另有 5 个历史 Git 目录和 21 个其他目录。抽查 `M11-v1.0.3-guest-release` 有工作树改动，三个旧仓库的所有权校验未通过；不改信任配置，不把这些目录当成可安全清理的副本。确认 commit 可恢复、未追踪内容已留存后再归档。未知 `.tmp`、发布 bundle、QA 日志和截图均保留。

## 归位

- 正式源码复用现有 checkout；设计定稿放既有 `design`/`designs`，实验放 `design-drafts`/`mockups`。临时测试、截图与隔离配置用 `cache/temp/<任务>` 或系统临时目录；只将必要证据纳入 `QA/<功能>`。
- 普通编译不输出 EXE；手测只在源码树外留一份标注提交的包，正式发布资产另放。保留现有第一轮手测包，不覆盖。第二轮验证的临时 profile 和诊断文件已自动回收；未新增工具链或工作树，未修改系统配置。
