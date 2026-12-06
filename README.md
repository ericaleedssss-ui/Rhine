# Rhine M11

Rhine M11 是基于 Cloudy 和 MyGo 的 Windows 网易云音乐客户端。适用于 Windows x64。当前正式版以 [Latest Release](https://github.com/ericaleedssss-ui/smtc-cover-fix/releases/latest) 为准。

## 下载

从 [最新正式 Release](https://github.com/ericaleedssss-ui/smtc-cover-fix/releases/latest) 下载对应版本的 `Rhine-M11-v<版本>-Setup-x64.exe`。安装默认使用当前 Windows 账户，无需管理员权限。同一账户继续使用现有 Rhine 登录和设置。

安装和卸载采用「暖光」界面。已安装 Rhine M11 的用户可以运行新的安装包覆盖安装到原目录，同步更新卸载器。卸载时默认保留登录和设置。

已接入自动更新的版本可在「设置 → 关于」检查更新。Release 同时提供便携版、源码包和 SHA-256 校验文件。便携版请解压整个 ZIP，并保留 `resources` 文件夹。MCP 配置见 [MCP 文档](M11-v1.0.3/cmd/rhine-mcp/README.md)。

## 源码与构建

- [应用源码](M11-v1.0.3)和 [Windows 构建说明](M11-v1.0.3/BUILD-WINDOWS.md)
- [源码导航](CODEMAP.md) · [架构与维护指南](ARCHITECTURE.md) · [开发约定](AGENTS.md) · [工作区与工具](WORKSPACE.md)
- [配套 MyGo 源码](mygo-v1.0.0-brand)
- [暖光安装器源码与构建说明](M11-v1.0.3-warm-installer)

Rhine M11 基于 [Cloudy](https://github.com/nya-owo/cloudy)，按 [AGPL-3.0](M11-v1.0.3/LICENSE) 发布。配套 [MyGo](mygo-v1.0.0-brand/LICENSE) 使用 MIT 许可证。Rhine 原界面、模型和场景版权归 LBEILC。本项目与网易云音乐官方无关。
