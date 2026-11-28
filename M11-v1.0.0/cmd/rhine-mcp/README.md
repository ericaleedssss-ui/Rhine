# Rhine MCP

Windows 便携版附带 `rhine-mcp.exe`。先运行同一目录中的 `Rhine-M11.exe`，然后把伴随程序配置为 MCP stdio 服务器。以下为 Codex 配置示例，请将路径替换为解压后的实际位置。

```toml
[mcp_servers.rhine]
command = 'C:\Apps\Rhine-M11-v1.0.0-windows-x64\rhine-mcp.exe'
```

- `app_session` 返回当前实例、导航页面和应用命令。
- `app_state` 读取页面、曲目、队列、进度和音量。
- `app_action` 执行导航、播放和窗口命令。
- `ui_inspect`、`ui_input`、`ui_capture` 读取控件、输入和截取应用窗口。坐标以窗口内容区的 DIP 为单位。

伴随程序连接当前已运行的 Rhine 实例，托盘中的实例也可以连接。连接走仅限当前 Windows 账户的本机命名管道。
