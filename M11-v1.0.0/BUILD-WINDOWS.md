# Rhine M11 v1.0.0 便携版构建

在 Windows 上使用 PowerShell 7 和 Go 1.27.3。从应用源码根目录执行以下命令，将输出写入一个新目录。

```powershell
./scripts/build-portable.ps1 -Go C:/path/to/go.exe -OutputDirectory ../rhine-build
```

`release.mod` 引用旁边的 `mygo-cloudy141-complete`，源码压缩包按此目录关系解压。Go 使用 `release.sum` 校验其余模块。构建脚本从 `mygo.json` 读取应用版本，用 `mygo_noinspector` 构建主程序，并生成独立的 MCP 伴随程序。

运行便携版时，将发行包中的 `resources` 放到主程序旁边。签出源码的 `resources` 也可以使用。发行包保留基准候选中逐项校验过的图标和字体。
