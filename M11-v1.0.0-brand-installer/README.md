# Rhine M11 Windows 安装器

安装器使用 NSIS 3.13。首页可直接安装，展开「安装选项」可以更改安装目录。默认安装到当前账户的 `%LOCALAPPDATA%\Programs\Rhine-M11`，复用已有安装目录、开始菜单快捷方式和卸载入口。

从应用源码执行 `scripts/build-release.ps1` 可一次构建安装包、便携包和签名更新资产。单独重打安装包时，使用 PowerShell 7 运行本目录的 `build-installer.ps1`，传入 NSIS 的 `makensis.exe`、含文件哈希与 Rhine ICO 的便携发行目录和新输出路径。

自定义首屏和完成屏位于 `Rhine-UI.nsh`，应用资源清单负责安装和卸载文件。快捷方式的 ICO 随签名更新包发布，以便覆盖安装时同步更换。图片使用项目内 Rhine 定稿图标。许可证和应用内素材遵循应用源码。
