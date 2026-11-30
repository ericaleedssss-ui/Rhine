# 本机工作区与工具

2026-11-30 在 Windows 上只读盘点。以下路径供本机复用，不是项目的跨机器构建依赖。构建命令见 [应用 AGENTS.md](M11-v1.0.3/AGENTS.md)，打包另见 [发布说明](M11-v1.0.3/RELEASING.md)。

## 现用环境

| 项目 | 实测位置／处理 |
| --- | --- |
| Git / 源码 | `E:/Git/cmd/git.exe`；`H:/Development/Rhine/M11-Source/M11-v1.0.4-release` 是 `main` 发布 checkout，`H:/Development/Rhine/M11-Source/M11-v1.0.4-architecture` 是 `refactor/architecture-governance`，`git worktree list` 仅登记这两个。`M11-Source` 下实测 28 个目录，其他目录不是该仓库的登记 worktree，不能据此当成重复或可删；另有独立的 `rhine-go` 源码，不是编译器。 |
| Go | 实际使用 `H:/Development/Rhine/rhine-go-toolchains/go1.27.3/go/bin/go.exe`。本次在已知两个工具目录只找到这一套，`E:/Rhine-Go-Toolchains` 为空。复用 `go env GOCACHE GOMODCACHE`，隔离测试用户目录前先解析；日常 Windows 应用使用 `GOWORK=off CGO_ENABLED=0 GOTOOLCHAIN=local`。 |
| 脚本运行时 | PowerShell 7；主机 Python 3.11.9 和项目工具目录 `H:/Development/Rhine/python` 的 3.12.14；Node `E:/New Folder/node.exe` v24.13.0，Codex 另有自带 Node/Git。按脚本实际需要选用，不为日常 Go 任务再装一套，不动应用自带运行时。 |
| 浏览器 / 测试环境 | 系统 Chrome 与 Edge 均已安装，分别位于 `C:/Program Files/Google/Chrome/Application/`、`C:/Program Files (x86)/Microsoft/Edge/Application/`。未在已查的默认 Playwright/Puppeteer 浏览器缓存或环境变量找到独立安装；这不是全盘否定。原生 MyGo 验证走 `ui.NewTester`，不用 Chromium/Playwright；网页需求先查现有浏览器或该任务已有依赖。 |
| SDK / 发布工具 | `dotnet --list-sdks` 无结果，常规 PATH/安装路径未检出 MSVC/Windows Kits；未在已查位置定位 NSIS、Zig。普通 Go 应用验证不需要这些工具。正式打包时按 `RELEASING.md` 明确提供现有 Go、NSIS、Zig 路径；先查最近发布的构建记录，不因本轮盘点而安装或修改系统配置。 |

## 磁盘快照

目录大小为逻辑文件大小（GiB，非去重或实际占用），不跟随 reparse point；Rhine 树扫描跳过 14 个 reparse point 和 2 个访问错误，合计约 **80.01 GiB**。可用空间 C: / E: / H: 约 48.9 / 212.5 / 1271.1 GiB。表中子目录已包含在父目录统计内。

| 目录 | GiB | 结论 |
| --- | ---: | --- |
| Rhine `cache` | 35.33 | 最大：`high-refresh-20261113` 12.35、`temp` 5.89、`performance-20261109` 4.05、`detail-cadence-20261113` 3.53，混有历史构建、QA 和动效基线；不能整目录删除。 |
| Rhine `_旧版归档` / `smtc-source-migration` / `QA` | 17.72 / 10.46 / 9.20 | 归档、迁移或已知验证记录；保留。 |
| Rhine `m10-recovery-20261116` / `M11-Source` / `qa-archive` | 2.56 / 1.65 / 1.05 | 恢复资料、源码与 QA；保留。 |
| Rhine `python` / `Rhine-M11-v1.0.4-Release` / `Rhine-M11-v1.0.4-Architecture-Test` | 0.45 / 0.27 / 0.09 | 脚本环境、发布资产、第一轮独立手测包；保留。 |
| `E:/DevCache/go-build` / `%USERPROFILE%/go/pkg/mod` | 15.12 / 0.28 | 实际共享 Go 缓存。保留；全部清空会触发冷编或重新下载。 |
| `%USERPROFILE%/.codex/visualizations` | 2.46 | 跨任务资产，不归 Rhine 清理。 |

## 归位与清理

- **正式源码**：复用两个现有 checkout，按提交保留阶段；不要按版本复制整个工程、依赖或工具链。核对历史目录时，先确认 Git 未提交/未推送内容、非 Git 文件、恢复用途和唯一备份，再提交归档或删除方案。
- **设计和测试**：定稿进既有 `design`/`designs` 等目录，实验先归已有 `design-drafts`/`mockups`。一次性截图、构建中间件、隔离用户配置用 `cache/temp/<任务>` 或系统临时目录；只保留必要的实机证据和基线到 `QA/<功能>`。`scratch` 与旧原型不自动清理。
- **构建与归档**：普通检查 `go build … ./...`，不落 EXE；需手测时只在源码树外留一份标明分支/提交的输出，发布资产单列，旧版进已有档案。任务结束让测试临时目录自动回收，不把 PNG、日志、安装包或缓存提交进源码。
- **待审批候选**：`cache/go-cloudy141-followup-test`（0.74 GiB）和 `cache/go-cloudy141-followup-build`（0.36 GiB）优先核对是否为独立可重建缓存；若确认，清理代价是重跑相关历史任务时冷编。`cache/temp/rhine-m11-final-445c45ab7e50437983b4cfb4f2b2e2e4` 是上一轮遗留隔离 profile（25 个文件、约 0.71 MiB），若需保留测试现场先归档。三者均未删，不能用目录名匹配批量删除。较大的混合目录先生成按文件类型和用途的保留清单，即使需要腾空间，也不要按目录名批量清理。
- **本轮实际处理**：复用现有 checkout 和共享 Go 缓存；本轮隔离验证 profile 由临时目录上下文自动回收，未新增长期构建目录或重复安装。历史数据、源码、软件与系统配置未改，第一轮手测包没有覆盖。
