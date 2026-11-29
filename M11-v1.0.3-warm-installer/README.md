# Rhine M11 Windows 安装器

安装器和卸载器采用「暖光」方案。首屏的「立即安装」使用当前账户的默认目录 %LOCALAPPDATA%\Programs\Rhine-M11。覆盖安装沿用已登记的目录。无边框窗口可按住背景拖动。

「安装选项」显示发行载荷大小及目标盘可用空间。通过「更改位置」选择父目录，安装时会创建其中的 `Rhine-M11` 文件夹。也可以选择名为 `Rhine-M11` 的文件夹，或手输任意完整安装路径，包括尚未创建的目录。桌面和开始菜单快捷方式默认创建，可以分别关闭。「安装完成后启动」默认关闭，开启后安装成功即打开 Rhine 并跳过完成页。解压和写入文件阶段可通过右上角关闭按钮确认中止。选定文件、快捷方式和卸载注册完成后才报告成功。

卸载会移除安装文件和两个快捷方式。「保留我的用户数据」默认开启。关闭后会清理当前账户下的 %APPDATA%\Rhine-M11、%LOCALAPPDATA%\Rhine-M11 及 Rhine 的网易云登录凭据；音乐下载、用户另存的文件和云端歌单仍在原处。

静默安装使用 /S，创建两个快捷方式且不启动 Rhine。静默卸载使用 Uninstall.exe /S，保留用户数据。

## 构建

使用 PowerShell 7、NSIS 3.13 和 Zig 0.15.2。向 build-installer.ps1 传入 -Makensis、-PortableDirectory、-OutputFile 和 -Zig。Zig 也可通过 RHINE_ZIG 或 PATH 提供，生成的安装包只依赖 Windows 自带组件。便携目录需包含发行清单和 Rhine ICO，输出路径应是新的文件名。

使用同版本便携载荷即可单独重打安装包。Rhine-M11.nsi 管理页面和安装卸载，RhineSkin.cpp 按系统 DPI 原生绘制，RhineFiles.cpp 管理文件替换及回滚。installer-ui-mockups.html 中的 A 方案是视觉基准。
