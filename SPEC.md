# gomcp

## 目标

开发一个轻量级 Windows 原生桌面程序，
内置 OpenAI Tunnel，支持内置及外部 MCP Server，
提供类似 WireGuard 的连接配置管理体验。

## 技术约束

- 使用 Go 和 Go Modules。
- 参考 WireGuard Windows 客户端的 GUI 实现方式。
- 使用 Walk、Win32 原生控件。
- 使用 OpenAI Tunnel 官方 Go SDK。
- 使用 MCP 官方 Go SDK。
- Tunnel 与内置 MCP Server 通过内存传输连接。
- Tunnel 与外部 MCP Server 通过 stdio 连接。
- 不监听本地网络端口。
- 不启动独立的 tunnel-client 进程。
- 不使用 Electron、WebView 或 Web 前端。
- 不引入非必要的 GUI 和主题框架。
- 尽可能不依赖 CGO。
- gomcp 本身编译为单个 Windows EXE。

## 界面设计

- 遵循简洁、紧凑的 Windows 原生桌面应用设计风格。
- 使用 Common Controls 6 和 Per-Monitor V2 DPI Awareness。
- 使用系统默认字体及原生控件视觉样式。
- 所有界面、提示信息及程序自身生成的日志使用英文。
- 不实现多语言支持。
- 支持高 DPI 缩放及窗口大小调整。
- 避免控件重叠、文字截断以及不合理的留白。
- 使用统一的系统图标或 Fluent UI System Icons。
- 为 gomcp 提供独立、简洁的应用程序图标。
- 所有必要的图标和资源嵌入 EXE。

## 应用程序图标

- 应用程序图标必须嵌入 EXE 的 Windows PE 图标资源，
  而非仅设置窗口图标。
- 图标资源包含 16、32、48、256 像素等常用尺寸。
- 窗口标题栏、资源管理器、任务栏及任务管理器
  均应正确显示 gomcp 应用程序图标。
- 图标资源生成应集成到可重复的构建流程中。
- 保持应用程序图标与系统托盘图标的视觉一致性。

## 主题

- 默认跟随 Windows 系统的应用程序 Light/Dark 主题。
- 系统主题发生变化时自动更新界面，无需重启程序，
  不影响当前 Tunnel 连接。
- 标题栏、背景、文字、列表、按钮、输入框、
  选项卡、图标、编辑对话框及日志区域保持主题一致性。
- 保证正常、选中、禁用等状态下的文字及控件可读性。
- 优先使用 Windows 官方主题 API。
- 必要时对个别原生控件进行主题适配。
- 不提供独立的手动主题选择设置。

## 主窗口

- 提供 Profiles 和 Log 两个选项卡。
- Profiles 页面采用左右分栏布局。
- 左侧显示 Profile 列表及对应的连接状态图标。
- Profile 列表不显示 YAML 文件扩展名。
- 右侧显示选中 Profile 的名称、连接状态及操作按钮。
- 使用原生分组控件分别展示 Connection 和 MCP Server 信息。
- 配置详情使用只读标签，不使用不必要的输入框。
- 提供新增、编辑、删除、导入、导出操作。
- 常用操作使用带图标的紧凑布局。
- 根据连接状态显示 Enable 或 Disable 按钮。
- 新增及编辑操作使用独立对话框。
- Profile 编辑界面提供可选的 MCP Command 输入框。
- Log 页面集中显示连接及运行日志。

## 系统托盘

- 程序运行期间显示系统托盘图标。
- 点击主窗口关闭按钮时隐藏窗口，而非退出程序。
- 隐藏窗口不影响 Tunnel 连接及 MCP Server 运行。
- 单击托盘图标即可恢复并显示主窗口。
- 托盘图标能够区分已连接和未连接状态。
- 托盘提示信息显示当前 Profile 名称及连接状态。
- 托盘右键菜单提供以下操作：
  - Show Window
  - Enable / Disable
  - Exit
- Enable / Disable 操作与主窗口行为保持一致。
- 选择 Exit 时关闭 Tunnel 及外部 MCP Server，
  移除托盘图标，释放资源并彻底退出程序。

## 登录自启动

- 默认在首次正常启动后为当前 Windows 用户注册登录自启动。
- 使用当前用户的 Windows Run 注册项（HKCU），不需要管理员权限，
  不创建 Windows Service 或计划任务。
- 登录自启动以 `--startup` 参数启动，仅显示系统托盘图标，
  不弹出主窗口，遵循与普通启动相同的 Profile 自动连接设置。
- 普通启动显示主窗口；同一 Windows 会话仅允许运行一个 gomcp 实例。
  已运行时再次普通启动恢复现有窗口。
- 用户可通过 Windows Startup Apps 禁用自启动，不提供额外设置界面，
  不重置 Windows 已保存的禁用状态。
- Scoop 安装时优先使用稳定的 current 路径，避免版本升级导致启动项失效。
- Scoop 卸载时清除指向该安装目录的 gomcp 登录启动项。
- 注册失败仅在 Log 中报告，不阻止程序使用。

## Profile 自动连接

- 在 Connection 分组内提供 `Connect automatically on startup` 复选框。
  默认关闭，同一时间最多指定一个有效 Profile，勾选另一个时替换原选择。
- 勾选即授权以后启动时自动启用该 Profile，包括执行其中的 MCP Command。
  勾选或取消不影响当前连接，手动 Disable 不取消后续自动连接。
- 设置单独保存在 `%LOCALAPPDATA%\gomcp\auto-connect.json`，
  记录文件名和配置内容摘要，不保存明文凭据，不随 Profile 导入或导出。
- 新实例启动时选中并仅自动启用已授权的 Profile，复用手动 Enable 的
  Tunnel 和 MCP Server 流程。恢复窗口、切换 Profile 不触发自动连接。
- 删除目标或导入同名 Profile 时清除授权。配置内容发生变化后须重新勾选，
  避免未经授权执行替换后的命令。目标缺失或无效、设置读取失败时
  保持停止并在 Log 中提示，不尝试连接其他 Profile。

## Profile 管理

- 每个 Profile 使用独立的 YAML 文件保存。
- 配置存放在 `%LOCALAPPDATA%\gomcp\profiles`。
- Profile 文件名去除扩展名后作为配置名称。
- 支持明文保存 Runtime API Key。
- 配置字段与 OpenAI Tunnel 官方格式保持一致：

  ```yaml
  config_version: 1
  control_plane:
    base_url: https://api.openai.com
    tunnel_id: tunnel_xxxxxxxxxx
    api_key: sk-xxxxxxxxxx
  mcp:
    commands:
      - channel: main
        command: uvx windows-mcp serve
  ```

- `mcp.commands` 为可选配置。
- 暂时仅支持一个外部 MCP Command，使用 main channel。
- 未配置 MCP Command 时，使用内置 MCP Server。
- 兼容已有不包含 MCP Command 的 Profile。
- 支持导入和导出单个完整的 Profile 文件。
- 导出的配置包含凭据，可直接迁移至其他设备。
- API Key 在界面中默认隐藏，不得出现在日志中。
- 导入外部 Profile 时不得自动执行其中的命令。
- 用户主动点击 Enable 即视为授权执行当前 Profile
  配置的 MCP Command，不显示额外的确认弹窗。
- 实际 Profile 不得提交到 Git 仓库。

## Tunnel 管理

- 根据选中的 Profile 建立真实的 OpenAI Tunnel 连接。
- 同一时间仅允许一个 Profile 处于启用状态。
- 显示 Stopped、Connecting、Connected 及 Error 状态。
- 使用文字和图标区分不同连接状态。
- 主窗口与系统托盘的连接状态保持同步。
- 只有成功建立控制平面通信后才能显示 Connected。
- 支持重复启用、停用及断线重连。
- 程序彻底退出时释放连接及相关资源。

## 内置 MCP Server

- 与 Tunnel 运行在同一进程。
- 暂时只提供 echo 工具，用于验证通信链路。
- echo 工具原样返回输入的文本。

## 外部 MCP Server

- 启用包含 MCP Command 的 Profile 时，
  启动对应的外部 MCP Server 子进程。
- 使用 stdio 完成 MCP 协议通信及请求转发。
- 外部模式下不暴露内置 echo 工具。
- 外部进程不显示独立控制台窗口。
- 外部进程的错误信息写入连接日志，并进行凭据脱敏。
- 不向外部 MCP Server 传递 Tunnel API Key。
- 外部进程启动或通信失败时显示错误状态。
- 隐藏主窗口不影响外部 MCP Server 运行。
- 停用 Profile 或彻底退出程序时关闭外部 MCP Server，
  不遗留由 gomcp 启动的子进程。

## 非目标

- 暂不实现知乎抓取、YouTube 下载及语音转写。
- 暂不实现外部 HTTP MCP Server 接入。
- 暂不实现云端 Tunnel 创建、删除及管理功能。
- 暂不实现 Windows Service 及安装程序。
- 暂不实现用户登录前的开机自启动和凭据加密存储。
- 不内置外部 MCP Server 所需的运行环境及依赖。
- 不实现自定义主题及多语言管理系统。

## 验收标准

- 可以通过 Go 工具链直接编译运行。
- 界面、提示信息及程序自身生成的日志均为英文。
- 界面具有统一的 Windows 原生风格及图标体系。
- Profiles 和 Log 页面正常工作。
- 资源管理器、窗口标题栏、任务栏及任务管理器
  正确显示应用程序图标。
- 在 Light/Dark 两种主题下均正常显示，控件清晰可读。
- 修改系统主题后，程序自动更新界面且保持当前连接。
- 高 DPI 缩放及窗口调整大小时布局正常。
- 关闭主窗口后，程序继续在系统托盘运行。
- 隐藏窗口后仍然可以正常调用 MCP 工具。
- 单击托盘图标可以恢复主窗口。
- 托盘图标及菜单正确反映连接状态。
- 通过托盘 Exit 可以彻底退出程序并清理子进程。
- 用户登录后 gomcp 自动在系统托盘运行，不弹出窗口。
- 普通启动与登录启动均只自动连接已勾选且内容未变的 Profile，
  未授权时不自动连接或运行 MCP Command。
- 自动连接选择互斥且重启后保留，取消、删除及同名导入后不再自动连接。
- 再次手动启动时恢复现有窗口，不启动重复实例。
- Scoop 升级后登录启动项仍有效；卸载时清除该启动项。
- Profile 管理操作正常，重启程序后配置保持不变。
- 可以通过导出和重新导入恢复完整配置。
- 导入 Profile 不执行其中的命令。
- 点击 Enable 时不显示额外的执行确认弹窗。
- 可以使用有效凭据建立、停止及重新建立 Tunnel 连接。
- 内置模式下，ChatGPT 可以通过 Tunnel 调用 echo 工具。
- 外部模式下，可以通过 uvx 启动 Windows-MCP，
  并通过 Tunnel 查询及调用其工具。
- 停用 Profile 后不遗留外部子进程。
- 日志正确反映实际连接状态，且不泄露凭据。
- 正式构建运行时不显示控制台窗口。
- Windows-MCP 能够通过配置加载自定义操作规范。
- 自定义规范与原有 MCP Instructions 均通过 Tunnel 正确传递。
- 未配置操作规范时，原有工具及行为保持不变。
- 可以通过 Scoop dev bucket 安装、升级及卸载 gomcp。
- Scoop 安装后可以通过 gomcp 命令直接启动程序。
- Scoop 升级后，原有 Profile 保持不变。

## 测试

- 使用项目目录下的 CS64.yaml 进行真实连接验证。
- 可通过 Profile 编辑界面添加 MCP Command：

  `uvx windows-mcp serve`

- 实际运行程序，检查 Light/Dark 主题、
  高 DPI 下的布局、控件状态及图标显示。
- 检查 Windows PE 图标资源及系统中的实际显示效果。
- 验证系统主题切换不影响正在运行的 Tunnel。
- 验证关闭主窗口、托盘恢复及彻底退出行为。
- 验证隐藏窗口期间 MCP 工具仍然可以正常调用。
- CS64.yaml 包含真实凭据，仅用于本地测试，
  必须排除在 Git 版本管理之外。
- 不得在测试报告、终端输出或日志中泄露真实凭据。

## Windows-MCP 集成

- 使用 dsoyet/Windows-MCP 作为 Windows 桌面自动化后端。
- Windows-MCP 支持通过 TOML 配置文件中的
  `server.instructions_file` 指定自定义 Markdown 操作规范。
- 相对路径以 TOML 配置文件所在目录为基准。
- 启动时读取 UTF-8 操作规范，与原有 MCP Instructions 合并，
  自定义规范置于原有 Instructions 之前。
- 未配置操作规范时保持原有行为。
- 已配置的规范文件不存在或无法读取时，启动失败并报告错误。
- 操作规范通过标准 MCP Instructions 提供给客户端。
- 操作规范在 MCP Server 启动时加载，不实现热更新。
- 不同 Windows 主机可以维护独立的操作规范。
- gomcp 通过现有 MCP Command 指定 Windows-MCP
  的版本及配置文件，不增加专用 Profile 字段。
- gomcp 不解析、不执行、不修改操作规范。
- 实际主机配置及操作规范存放在 AppData，
  不随 gomcp 发布。

## 构建与发布

- 使用 Taskfile 管理构建及打包任务。
- 构建产物统一存放于 dist/。
- 使用 Git Tag 和 GitHub Release 管理发布版本。
- 发布 Windows AMD64 ZIP 软件包，包含 gomcp.exe 和 LICENSE。
- 通过 dsoyet/dev 仓库中的 bucket/gomcp.json 提供 Scoop 分发。
- Scoop Manifest 引用对应版本的 Release 文件及 SHA256 校验值。
- 支持 Scoop 安装、升级、卸载及开始菜单快捷方式。
- Scoop Manifest 同时提供命令行入口和开始菜单快捷方式，支持通过 gomcp 命令直接启动程序。
- 安装及升级不修改用户现有 Profile。
- 不打包实际 Profile、凭据及主机操作规范。
- 不捆绑 Windows-MCP、Python、uv 或其他外部运行环境。
