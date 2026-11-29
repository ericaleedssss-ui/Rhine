# 发布 Rhine M11（Windows x64）

## 首次接入自动更新

已有 v1.0.0 安装包没有更新源及公钥。用户需手动安装接入更新的 v1.0.0 安装包一次，选择原安装目录。该安装包仍使用原有的卸载标识、快捷方式和 Rhine-M11 用户数据目录。已解压使用的便携版可以换用接入更新的 ZIP。此后应用在「设置 → 关于」提供检查更新。自动提醒默认开启，后台自动下载并安装可在同页单独开启，重启后使用新版本。

当前 GitHub 同名 v1.0.0 发布如需替换，先保留原资产与版本记录，再发布这套配对的安装包、源码、更新清单和完整更新包。必须先上传完整更新包，再上传更新清单。旧客户端需从下载页重新下载安装。该次同版本替换应单独操作，普通发布脚本只处理草稿。

## 构建和上传新版本

1. 将 `mygo.json` 的 `version` 提升到新的数字版本，例如 `1.0.1`。在 `CHANGELOG.md` 增加对应的 `## 1.0.1` 节，里面写用户会在应用内看到的更新说明。
2. 用 PowerShell 7、Go 1.27.3、NSIS 3.13 和 Zig 0.15.2 从应用源码目录运行构建脚本。输出目录必须是新目录。脚本从相邻的 `M11-v1.0.3-warm-installer` 构建安装包，并生成便携 ZIP、源码 ZIP、签名更新清单和完整更新包。MyGo 会尝试为最近三版生成可节省流量的差分包，需要能访问 GitHub 上的上一版更新清单和更新包。首发或没有合适差分时使用完整包。
   
   ```powershell
   ./scripts/build-release.ps1 -Go C:/tools/go.exe -Makensis C:/tools/makensis.exe -Zig C:/tools/zig.exe -OutputDirectory ../Rhine-windows-build
   ```

3. 用候选安装包离屏验证暖光安装界面，并验证它生成的卸载器也显示暖光界面。检查覆盖安装沿用已登记的目录，以及发布目录中的 SHA-256。提交源码并推送主分支，将该提交打上新标签后推到 GitHub。使用已登录的 GitHub CLI 将 `release` 目录上传为草稿。脚本检查标签、上传文件和 GitHub 资产哈希。
   
   ```powershell
   git tag v1.0.1
   git push origin v1.0.1
   ./scripts/publish-release.ps1 -Gh C:/tools/gh.exe -ReleaseDirectory ../Rhine-v1.0.1-build/release
   ```

4. 核对草稿中的说明和资产后再正式发布。将 Release 标为 Latest。应用会读取固定名称的更新清单，从新版本的 Release 下载经签名的差分或完整包。保留最近版本的更新资产，供后续构建生成差分。
   
   ```powershell
   gh release edit v1.0.1 --repo ericaleedssss-ui/smtc-cover-fix --draft=false --latest
   ```

5. 核对 Latest 提供的 `update-windows-amd64.json`，用上一正式版本手动检查一次。确认应用展示的目标版本、更新说明、下载和重启均正确。

## 更新签名

应用内置 `mygo.json` 的公钥，验证清单和包的 Ed25519 签名。本机发布时，脚本可读取当前 Windows 账户受 DPAPI 保护的 `%LOCALAPPDATA%\Rhine-M11-ReleaseSigning\ed25519.dpapi`。其他可信发布机可以通过进程环境里的 `MYGO_UPDATER_PRIVATE_KEY` 使用同一私钥。请通过受控凭据库保管可恢复的密钥备份。公钥与旧客户端绑定，后续发布需要继续使用这把私钥。更新签名与 Windows 安装器的 Authenticode 签名是两套独立机制。

## 离屏跨版本测试

在配套 MyGo 源码目录运行。将三个变量换成当前应用源码、此次构建的便携目录以及 Go 工具链的绝对路径。测试临时构建两个版本的 Rhine，使用回环更新源和独立签名密钥，在临时安装目录更新并从原路径启动，检查差分、完整包回退、篡改拒绝和模拟用户数据保留。

```powershell
$env:RHINE_UPDATE_SOURCE = 'H:/Development/Rhine/M11-Source/M11-v1.0.0-brand'
$env:RHINE_UPDATE_PORTABLE = 'H:/Development/Rhine/Rhine-M11-v1.0.0-Rhine-Brand/Rhine-M11-v1.0.0-windows-x64'
$env:RHINE_UPDATE_GO = 'C:/tools/go.exe'
& $env:RHINE_UPDATE_GO test ./cmd/mygo -run '^TestRhineWindowsUpdate$' -v -count=1
```
