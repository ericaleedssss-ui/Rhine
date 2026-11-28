# Rhine M11 v1.0.0 Windows 安装包

安装包使用 NSIS 3.13，默认安装到 %LOCALAPPDATA%\Programs\Rhine-M11，可在向导中选择目标目录。开始菜单中显示 Rhine M11，可以通过 Windows 的「已安装的应用」卸载。升级或卸载前请退出 Rhine，包括托盘中的实例，并关闭正在使用本安装目录中伴随程序的 MCP 客户端。同一 Windows 账户继续使用已有 Rhine-M11 登录和设置。

## 构建

在工作区根目录使用 PowerShell 7，提供解压后的 NSIS 编译器和已完成的 v1.0.0 便携发行目录。

```powershell
./M11-Source/M11-v1.0.0-installer/build-installer.ps1 -Makensis C:/tools/NSIS/makensis.exe -PortableDirectory ./Rhine-M11-v1.0.0-windows-x64 -OutputFile ./Rhine-M11-v1.0.0-Setup-x64.exe
```

脚本核对便携版清单的文件大小与 SHA-256，然后构建安装器。它从清单生成安装和卸载列表，卸载仅删除随包提供的文件、开始菜单入口及卸载记录。Rhine 的用户配置和下载目录由应用管理。

## 接入应用内更新

1. 将发布资产放到 Rhine 自己的公开 GitHub Releases 或 HTTPS 下载目录。此安装版和便携版均未写入更新源。如果尚未分发，可先打包启用更新的 v1.0.0。如果已经发给用户，请让他们手动覆盖安装一次启用更新的引导版本，例如 v1.0.1。
2. 运行 MyGo 的 `mygo keygen`，在 Rhine 的 `mygo.json` 中配置 `updates.publicKey`，以及 `updates.github` 或 `updates.url`。私钥保存于有备份的发布密钥库，构建时通过 `MYGO_UPDATER_PRIVATE_KEY` 注入。
3. 接入 `mygo build` 的签名发布流程。MyGo 以 `name` 生成 Windows 可执行文件名，也用打包后的应用名定位数据目录。使用 `name: "Rhine-M11"` 保留现有文件名和数据身份，保留 `identifier: "io.github.rhine.music"` 对应的卸载入口，并确保更新归档包含 resources、rhine-mcp.exe 和发行所需的许可文件。当前 `build-portable.ps1` 直接用 Go 构建，单改 mygo.json 不会将更新配置写入程序。
4. 每次发布递增版本号并更新 CHANGELOG。发布供首次安装的 Setup EXE，以及 MyGo 生成的更新归档和 `update-windows-amd64.json`。应用使用公钥验证下载后的更新包。从旧版升级一次，确认重启后登录、设置、MCP 路径和卸载入口仍可用，再发布稳定版本。

MyGo 的更新包签名用于应用内验签。Windows Authenticode 单独为 EXE 提供发行者签名。

项目中有 MyGo [更新机制文档](../mygo-cloudy141-complete/docs/updates.md)和 Rhine [更新界面实现](../M11-v1.0.0/internal/app/updates.go)。
