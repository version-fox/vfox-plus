# 架构

> [English](../../en/dev/architecture.md)

vfox-plus 是 [vfox](https://vfox.dev) 命令行工具的图形化前端。它使用
[mygo](https://github.com/egoist/mygo)（Go 桌面应用框架）及其原生用户界面构建：
无 Web 视图、无 HTML、无 JavaScript。mygo 从 flexbox 布局的元素出发，用自研渲染器
绘制窗口，经 GTK 4 打开，无需 C 编译器。

## 仓库布局

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: 仓库布局
    accDescr: docs 存放文档，shared 存放应用使用的资源，mygo 是应用、Docker 镜像的网关和手机端应用，.github 是 CI 工作流。
    subgraph docs["<b>docs/</b> · 全部文档，先按语言、再按受众分类"]
        direction LR
        d1("<b>en/user/</b><br/>用户指南：安装、使用、<br/>远端与安卓") ~~~ d2("<b>en/dev/</b><br/>开发者规约<br/>（本文档在这里）") ~~~ d3("<b>zh-CN/user/</b><br/>简体中文用户指南") ~~~ d4("<b>zh-CN/dev/</b><br/>简体中文开发者规约")
    end
    subgraph shared["<b>shared/</b> · 应用使用的机器可读资源"]
        direction LR
        s1("<b>i18n/</b><br/>翻译目录<br/>（ARB：带 ICU 消息的 JSON）") ~~~ s2("<b>icons.json</b><br/>界面使用的<br/>Material Symbols") ~~~ s3("<b>fixtures/</b><br/>捕获的 vfox 输出<br/>及期望解析结果") ~~~ s4("<b>test-plugin/</b><br/>对真实 vfox 做端到端测试的<br/>离线 vfox 插件")
        s5("<b>packaging/linux/</b><br/>桌面入口、AppStream 元数据和图标，<br/><code>vfxtool build-deb</code> 打包") ~~~ s6("<b>packaging/windows/</b><br/>MSIX 清单、徽标和 bundle 布局，<br/>为 Windows 11 打包，<br/><code>vfxtool build-msix</code>") ~~~ s7("<b>tooling/</b><br/><code>vfxtool</code>：构建、测试、<br/>打包一切的 Go 工具") ~~~ s8("<b>sandbox/</b><br/>Docker 沙箱的共享部分")
    end
    subgraph code["<b>应用</b>与<b>自动化</b>"]
        direction LR
        m("<b>mygo/</b><br/>桌面应用及其远程服务器（Go；不接受任何参数），<br/>以及 Docker 镜像的网关") ~~~ a("<b>mygo/phone/</b><br/>手机端应用：mygo 的<br/>安卓原生应用") ~~~ g("<b>.github/</b><br/>CI 与发布工作流：仓库检查、构建、<br/>手机端应用、内存报告、开发容器、<br/>沙箱和发布")
    end
    docs ~~~ shared ~~~ code

    classDef docs fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px,rx:12,ry:12
    classDef shared fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef app fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px,rx:12,ry:12
    classDef ci fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px,rx:12,ry:12
    class d1,d2,d3,d4 docs
    class s1,s2,s3,s4,s5,s6,s7,s8 shared
    class m,a app
    class g ci
    style docs fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style shared fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style code fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
```

应用从 `shared/` 读取共享资源，从不复制，保证翻译或夹具只改一处。

## 分层

应用分三层，依赖只向下。

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: 应用的分层
    accDescr: UI 依赖 State，State 依赖 Core，Core 以子进程运行 vfox 命令行。
    subgraph UI["<b>UI</b> · mygo/ui"]
        direction LR
        ui1(["页面"]) ~~~ ui2(["组件<br/>ui/kit"]) ~~~ ui3(["主题<br/>ui/mcu · ui/shapes"]) ~~~ ui4(["动效"]) ~~~ ui5(["平台集成"])
    end
    subgraph State["<b>State</b> · mygo/state"]
        direction LR
        st1(["设置"]) ~~~ st2(["vfox 可用性"]) ~~~ st3(["已安装 SDK"]) ~~~ st4(["插件仓库"]) ~~~ st5(["配置"]) ~~~ st6(["任务队列"]) ~~~ st7(["各运行环境<br/>的模型"])
    end
    subgraph Core["<b>Core</b> · mygo/core · 无 UI 框架"]
        direction LR
        co1(["模型"]) ~~~ co2(["进程运行器"]) ~~~ co3(["vfox 客户端与<br/>输出解析"]) ~~~ co4(["设置存储"]) ~~~ co5(["运行环境<br/>core/env"])
    end
    UI --> State --> Core
    Core -->|"子进程"| vfox(["各运行环境中的<br/>vfox 命令行"])

    classDef ui fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef state fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef core fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px
    classDef ext fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class ui1,ui2,ui3,ui4,ui5 ui
    class st1,st2,st3,st4,st5,st6,st7 state
    class co1,co2,co3,co4,co5 core
    class vfox ext
    style UI fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style State fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style Core fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    linkStyle default stroke-width:2px
```

**Core** 是不依赖 UI 框架的纯 Go，包含：

- 领域模型（`InstalledSdk`、`PluginInfo`、`AvailablePlugin`、
  `AvailableVersion`、`ConfigEntry`、`UseScope`）；
- *进程运行器*接口，按平台进程 API 实现，另有在其他运行环境中运行进程的实现；测试用脚本化替身；
- 电脑之外的[运行环境](environments.md)（`core/env`）：发现它们，在其中运行 vfox、读取文件；
- *vfox 客户端*：组装命令行、运行只读查询并解析输出，把改变状态的操作描述为
  *命令*（值）而不直接执行；
- *设置存储*；
- 带 ICU 消息的*翻译目录*（`core/i18n`）；
- *插件配置档案*（`core/profile`），见下；
- 其他工具安装的 SDK（`core/installs`，在档案列出的位置查找，其他环境里由 `core/env` 查找；见
  [机器上的 SDK](vfox-cli-contract.md#机器上的-sdk)）；
- [安装 vfox](vfox-cli-contract.md#安装-vfox)（`core/vfoxinstall`）。

它用 `shared/fixtures` 测试。

**State** 把 core 结果变成 UI 可观察状态。`Workspace` 保存设置、任务队列，以及每个[运行环境](environments.md)的模型（`EnvModel`：它的 vfox、已安装 SDK、插件仓库、配置和健康状况），首次用到时创建。最重要的是*任务队列*：每个改变状态的命令（安装、卸载、使用、取消使用、添加、移除、更新）都排队，**每个运行环境一次执行一个**，因为 vfox 不锁数据目录。每个任务流式输出进程内容、提取下载进度、保留有界日志并总结失败。任务结束重载它所在环境的已安装 SDK。

**UI** 按[界面规约](ui-spec.md)和[设计系统](design-system.md)渲染状态。桌面集成
（浏览器、文件选择器、剪贴板、强调色）藏在小*平台服务*接口后，UI 测试可替换。
Material 3 Expressive 组件在 `ui/kit`，基于 mygo 元素与无样式部件；
配色（`ui/mcu`，Material 颜色工具的 Go 移植）与形状（`ui/shapes`，
`androidx.graphics.shapes` 的 Go 移植）和 `core`、`state` 一样是无 UI 框架的纯 Go。

源码中三层是 `mygo/core`、`mygo/state`、`mygo/ui`
（`ui/kit`、`ui/mcu`、`ui/shapes` 属 UI 层）；`core` 不知道其它层，`state` 只知道
`core`。

## 插件配置档案

vfox 对每个插件都用同样的方式列出、安装、选择与移除版本，但插件提供的更多，这些在 vfox 的输出里一点也看不出来：
`vfox search java tem` 列出 Java 的一个发行版，而 `vfox search java` 只列出 OpenJDK；`nodejs@24` 安装最新的
Node.js 24；插件还会读取把下载指向镜像的环境变量与 `.nvmrc` 之类的版本文件。不了解这些，界面只能提供所有插件共有的功能，
第一版的网页界面就是这样只显示了 Java 的 OpenJDK 列表（[#43](https://github.com/version-fox/vfox-plus/issues/43)）。

*配置档案*把这些写成三个界面共用的数据：搜索的选项、安装的简写、变量、版本文件、筛选、版本名的读法，以及两种语言的说明、
须知和链接。[插件配置档案](profiles.md)说明格式、来源（用户、插件自带的 `lib/vfox-plus.json`、在线目录、应用内置与推断）
和安全规则。代码里：

- `core/profile` 读取、检查并合并档案，是无 UI 框架的纯 Go；`core/profile/builtin` 是应用内置的档案，由
  `vfxtool prepare` 从 `shared/profile/plugins` 复制进资源。
- `state.Workspace` 用内置档案、用户档案和在线目录缓存（`profile.Catalog`）创建注册表，并在后台刷新在线目录；
  端到端构建不带在线目录。每个 `state.EnvModel` 按自己运行环境的平台使用它（`Profiles`）。
- `state.SdkDetailController` 先按 vfox 里的名称查找插件的档案，再按 `vfox info` 报告的名称查找（用
  `vfox add --alias` 添加的插件仍有档案）；读取已安装插件的文件（`Files`：自带档案、Lua 读取的设置、能否检测已装版本），
  两者到达或注册表变化时重新查找；搜索随之改变时重新列出版本。界面显示的是 `EffectiveProfile`，包含推断部分与按版本列表生成的筛选。
- 控制器保存所选的搜索与筛选。`SetSearch` 会忘掉之前的列表与筛选（有人要列表时才加载）；`ChooseSearch` 对用户所做的
  选择同样处理，并交给 `SearchMemory`，`Workspace` 用 `searches` 设置实现它，所以选择在详情关闭和重启后仍在，各个界面
  也一致。`EnvModel.SetPluginVariable` 按变量检查值，存入该运行环境的额外环境变量，那里的每个 vfox 进程都带着它运行；
  对应用没有内置的值，界面会先询问（`Variable.NeedsConfirmation`）。

档案里的文字用两种语言写在数据旁边，而不放进翻译目录，因为网页界面通过 HTTP 获取它们，页面本身也不带翻译目录。

## 与 vfox 对话

GUI 从不直接读写 vfox 文件，一切走命令行，见
[CLI 契约](vfox-cli-contract.md)。这让 GUI 跨 vfox 版本保持正确，也让 vfox 保持
自身不变式。契约还列出解析器必须容忍的现行 vfox 输出 quirks。

只读查询并发跑且便宜（每次约 10 ms）；只有 `vfox search` 和 `vfox available`
可能联网。在其他[运行环境](environments.md)中，同样的命令经 `wsl.exe`、`docker exec` 或 `ssh` 运行。

在 Windows 上，应用是窗口子系统的程序（`-H=windowsgui`），启动任何进程都不带控制台窗口（`core.HideConsole`）：
否则每运行一次 `vfox`、`wsl.exe`、`docker.exe`、`ssh.exe` 或 `cloudflared`，屏幕上就会闪现一个控制台。

## 设置

GUI 自身设置存为 JSON：

- Linux：`$XDG_CONFIG_HOME/vfox-plus/settings.json`（默认
  `~/.config/vfox-plus/settings.json`）；
- Windows：`%APPDATA%/vfox-plus/settings.json`。

该文件夹始终是完整路径。取不到时（Linux 上没有 `HOME` 且没有绝对路径的 `XDG_CONFIG_HOME`，Windows 上没有 `APPDATA`），
应用不会启动，并说明需要哪些变量：它不会在启动它的文件夹里留下任何东西。任务锁（`tasks.lock`）、[通知](#通知)（`notices.json`）、用户的配置档案，
以及供其他设备连接的服务器的证书和密钥（`serve-cert.pem` 与 `serve-key.pem`）都放在同一个文件夹，所以它们也不会写到那里。
`settings.json` 如果是链接（例如指向 dotfile 管理工具保管的文件），会穿过链接写入：链接保持不变，被指向的文件被替换，并保留原来的权限模式。

设置、配置档案在线目录的缓存、网关记住的内容、手机端应用的记录、`cloudflared`、应用安装的 vfox、更新下载的文件，以及设置导出所写入的文件（它替换已有文件时保留原文件的权限模式，新建时是 0600）都以同样的方式写入，
由 [`mygo/internal/atomicfile`](../../../mygo/internal/atomicfile/atomicfile.go) 完成：先写进该文件所在文件夹里的一个新文件，
同步到磁盘，再改名覆盖原文件，因此崩溃只会留下旧内容或新内容，绝不会留下一部分。链接会被穿过，只有应用安装的 vfox 例外：
它像在环境里安装时一样，用程序替换链接本身。在 Windows 上，另一个程序（例如病毒扫描程序）短暂打开文件时文件无法被替换，
改名会在两秒内重试；只读的文件也会像在 Linux 上一样被替换。

文件可以以字节顺序标记（BOM）开头，Windows 上有些编辑器会这样写（UTF-8，或 PowerShell 的 UTF-16）。无法使用的文件（不是 JSON
对象，或读不了）不会在下一次保存设置时被覆盖：它会改名为 `settings.json.invalid-<日期>-<时间>`，日志里会说明，应用用默认值
启动。同时发生的更改按顺序保存，因此文件最终是最新的设置。无法保存的更改（例如文件夹不可写，或磁盘已满）照样生效，
直到应用退出：桌面端做的每一项更改（例如导航栏的标签、项目、要运行的 vfox）都会说设置未能保存及原因（`settingsNotSaved`），
而不是说已保存；做出更改的其他设备会收到带原因的拒绝 `settingsNotSaved`（见[错误](remote-protocol.md#错误)），网页界面和手机把它当作已生效的更改：重读改到的内容，保留所做的选择，照样提供撤销，并说明原因；之后第一次成功的保存（没有改动任何东西的那次也算）会把它连同此后的更改一并写入（`SettingsController.SaveError`）。
安装 vfox 时，如果选用该程序的设置无法保存，安装以失败结束并给出这个原因（`SettingsNotSavedError`）：vfox 已经装好并在运行，重试即可保存。

| 键 | 类型 | 默认 | 含义 |
| --- | --- | --- | --- |
| `theme` | string | `"system"` | `system`、`light` 或 `dark`。 |
| `useSystemColor` | boolean | `true` | 从桌面强调色派生颜色。 |
| `seedColor` | integer (ARGB) | `0xFFF28C1B` | 不用强调色时的种子颜色。 |
| `motion` | string | `"system"` | `system`、`full` 或 `reduced`：窗口动多少（见[动效](design-system.md#动效)）。 |
| `language` | string | `"system"` | `system`、`english` 或 `simplifiedChinese`。 |
| `vfoxExecutable` | string | 无 | 电脑上的 vfox 路径；无表示自动探测。 |
| `extraEnvironment` | object | `{}` | 给电脑上 vfox 的额外环境变量，如镜像。 |
| `projects` | array | 无 | 用户在电脑上添加的[项目](ui-spec.md#项目)文件夹，按添加顺序：`["/srv/payments-api"]`。不是文本、为空或已经在列的条目忽略。 |
| `ignoredFindings` | array | 无 | 用户在电脑上忽略的[健康检查](ui-spec.md#健康结果)发现，写法与 `vfox doctor --ignore` 一致：`["sdk.drift:flutter@3.47.7-x64"]`。应用自己把它们应用到报告上。 |
| `environments` | object | 无 | 其他[运行环境](environments.md)的 `vfoxExecutable`、`extraEnvironment`、`projects` 与 `ignoredFindings`，以环境 ID 为键：`{"wsl:Ubuntu": {"extraEnvironment": {}, "projects": ["/srv/payments-api"]}}`。 |
| `sshHosts` | array | 无 | 用户添加的 [SSH 主机](environments.md#ssh-主机)，按添加顺序：`[{"id": "ssh:0123456789ab", "name": "Build box", "destination": "ci@build.example.com", "port": 2222, "identityFile": "~/.ssh/build"}]`，其中 `port` 和 `identityFile` 可以没有。无效的条目忽略。 |
| `railExpanded` | boolean | `false` | 导航栏是否显示标签。 |
| `overviewList` | boolean | `false` | 总览是否用列表显示正在使用的内容，而不画[地图](ui-spec.md#总览)。 |
| `activityView` | string | 无 | 已退役：总览的图画由它所展示的任务种类决定，不再有人选择（[各功能的图画](design-system.md#各功能的图画)）。只读，用来让它从文件与导入中被丢弃，且从不写入。 |
| `groups` | list | `[]` | 项目分组：名称、项目文件夹与在其上设置的版本。 |
| `editor` | string | `""` | 打开项目文件夹的命令（仅桌面端）。 |
| `lightweight` | boolean | `false` | 关闭窗口后应用不退出，在托盘里继续无窗口运行，无论其他设备能否连接。 |
| `webRemote` | boolean | `false` | 允许网络中的其他设备通过 HTTPS 连接：Docker 网关、手机与其他电脑。 |
| `webInterface`、`remoteAccess` | boolean | 无 | 已退役：应用不在自己的电脑上提供网页界面。只读，用来让它们从文件中被丢弃，且从不写入。 |
| `webPort` | integer | 无 | 其他设备连接的端口，1024 到 65535；无表示 8369。 |
| `webPublicAddress` | string | 无 | 别的东西（反向代理、隧道或网关）为其他设备发布服务器的地址，如 `https://vfox.example.com`。配对链接与二维码随之使用它。 |
| `webCertificate`、`webKey` | string | 无 | 其他设备得到的证书与私钥的 PEM 文件；无表示由应用自己生成证书。 |
| `searches` | object | `{}` | 为某个插件选择的搜索列表，以插件名为键：`{"java": "tem"}`。默认值没有条目。 |
| `updateMirror`     | string          | `""`         | GitHub 镜像前缀，如 `https://gh-proxy.org/`。空为直连。设置页与 API 只保存 `http://` 或 `https://` 地址。用于自身更新与[安装 vfox](ui-spec.md#安装-vfox)（它们的文件按 GitHub 公布的 SHA-256 核对）；仅当它是 `https://` 地址时，也用于 vfox 的安装脚本与插件配置档案的在线目录（见[自身更新](#自身更新)）。 |

未知键必须保留或忽略，不得拒绝。

vfox 配置（代理、仓库、存储目录等）**不是**这些设置的一部分：它属于 vfox，经
`vfox config` 编辑。

## 查找 vfox

未配置可执行文件时，GUI 先搜 `PATH`，再搜桌面启动器 `PATH` 常缺的常见安装位置：

- Linux：`/usr/local/bin`、`/usr/bin`、`~/.local/bin`、`~/bin`、
  `~/.linuxbrew/bin`、`/home/linuxbrew/.linuxbrew/bin` 和 `/snap/bin`，找 `vfox`；
- macOS（例如 [SSH 主机](environments.md#ssh-主机)）：Linux 的各处以及 `/opt/homebrew/bin`；
- Windows：`%ProgramFiles%/vfox`、`%LOCALAPPDATA%/Programs/vfox`、
  `%LOCALAPPDATA%/Microsoft/WindowsApps`、`~/scoop/shims` 和 `~/.vfox/bin`，找
  `vfox.exe`（`PATH` 按 `;` 分隔，条目可以带引号）。Windows 的变量名不区分大小写：它把 `PATH` 写作 `Path`。

用户也可自选可执行文件。vfox 缺失或损坏时，GUI 说明如何安装，并保持设置可达。
[其他运行环境](environments.md#查看内部)用各自的 `PATH` 在同样的位置查找。

## 自身更新

`core/update` 检查 `version-fox/vfox-plus` 的 GitHub releases 并下载对应平台的包：`GET
https://api.github.com/repos/version-fox/vfox-plus/releases/latest` 给出最新标签与附件，下载走
`https://github.com/.../releases/download/...`，可按 `updateMirror` 设置（如 `https://gh-proxy.org/`）加前缀，
github.com 慢的地方走镜像。检查本身直连，镜像只用于下载，镜像失败回退直连。下载不自行安装：`.deb` 留给 `dpkg`，
`.snap` 留给 `snapd`，`.msixbundle` 留给安装器。发布工作流发布的就是下面这些附件名。

镜像为三样东西服务，规则只有一条。只在与 GitHub API 经 https 给出的 SHA-256 一致时才保留的内容，即更新的安装包与应用安装的
vfox 压缩包（[`update.Download`](vfox-cli-contract.md#安装-vfox)），经由任何镜像，`http://` 的也一样：保留与否由摘要决定，
不一致的下载会再直接从 GitHub 下载。没有这样核对的内容，即会原样管道给 `bash` 的 vfox 安装脚本，以及插件配置档案的
[在线目录](profiles.md)（其文件按同一途径取得的索引核对），只在镜像是 `https://` 地址时经由它，否则直接从 GitHub 上它的
`https://` 原地址获取，不经过路径上任何人都能改动的通道。两者都由 `update.HTTPSMirror` 决定，规则不会分叉。根本不是地址的
镜像对三者结果相同：前两者取原地址，经由它的下载失败后再从 GitHub 下载。

Linux 上取哪个文件，看正在运行的这一份是怎么安装的（`update.CurrentInstallation`，由它的程序所在位置判定，
只判定一次），因为另一种包会在旁边再装出第二份：程序在 `/usr/lib/vfox-plus`（`.deb` 放它的地方）的取
`.deb`；在 `SNAP` 所指文件夹之内的取 `.snap`（文件被更新替换后，内核会在运行中进程的程序路径末尾加上空格和
`(deleted)`，照样按原位置算）；其余的取 `.tar.gz`。release 里没有这一种文件时，什么都不提供，只提供它的页面。
`TestPlatformAssetFollowsHowTheApplicationWasInstalled` 与 `TestDetectInstallation` 锁定这一选择：

| 平台 | 文件 |
| --- | --- |
| Linux amd64，由 `.deb` 安装 | `vfox-plus_<版本>_amd64.deb` |
| Linux arm64，由 `.deb` 安装 | `vfox-plus_<版本>_arm64.deb` |
| Linux amd64，由 snap 安装 | `vfox-plus_<版本>_amd64.snap` |
| Linux，由 `.tar.gz` 安装或从源码构建 | `vfox-plus-<版本>-linux-x64.tar.gz` / `vfox-plus-<版本>-linux-arm64.tar.gz` |
| Windows x64/arm64 | `vfox-plus_<版本>_x64.msix` / `vfox-plus_<版本>_arm64.msix`，没有则 `vfox-plus_<版本>.msixbundle` |

发布的另一个附件，即手机端应用的 APK，不提供下载：检查只认上面的名字。发布有哪些文件，以 `vfxtool check-assets`
所取的为准（`shared/tooling/internal/release/assets.go`），[发布](contributing.md#发布)一节也列出了它们。

下载的文件保留附件的名字，`apt`（不接受不以 `.deb` 结尾的文件）和 Windows 的安装器都靠名字认文件。文件放在临时目录下新建的
`vfox-plus-update-<随机>` 文件夹里，只有该用户能进入，免得别的程序在核对与安装之间替换它；写入时先叫 `<名字>.part`，
只有 sha256 与 GitHub 公布的摘要一致，才改成附件的名字，所以没下完的文件不会看起来像完整的。不一致的下载连同文件夹一起删除。

桌面启动时静默检查一次，结果填入设置页；设置页的更新区（`updateSection`）有检查按钮、镜像输入框、
下载按钮和旁边的发布页链接。只有比 `ui.Version` 新的版本才显示下载，否则显示已是最新。远程 API 带着
`updateMirror` 设置（`GET` 与 `PUT /api/settings`），其他设备的界面都不检查更新：更新属于应用所在的机器。

## 依赖

运行时依赖必须属于 Apache 软件基金会许可证分类的 A 或 B 类
（见 <https://www.apache.org/legal/resolved>）：ASF 产品允许的即可——宽松许可证
（如 Apache-2.0、MIT、BSD、Unlicense）或弱 copyleft 许可证（如 MPL-2.0、
EPL-2.0）。X 类（GPL、AGPL 等强 copyleft）排除在外。
B 类依赖按自身许可证及其条件发布（声明保留、源码可得）；应用原样链接。应用框架
mygo 为 MIT 许可证，其链接的 Go 模块 purego 为 Apache License 2.0，文本塑形
`go-text/typesetting` 为 Unlicense 或 BSD，`golang.org/x` 模块与 Go 标准库为 BSD；
TOML 解析器 `BurntSushi/toml`（MIT，vfox 用的同一个）读取项目的 `.vfox.toml`；
二维码编码器 `skip2/go-qrcode`（MIT）把设置里的配对链接编码成
二维码供手机端扫描；二维码解码器 `makiuchi-d/gozxing`（MIT，ZXing 的 Go 移植）读取照片里的二维码，供手机端配对；
文件锁 `gofrs/flock`（BSD-3-Clause）以文件取得任务的跨进程锁，对它的等待可以用 context 结束，
取消任务就是这样结束等待的（Nodra，即 [Awesome MyGo](https://awesomemygo.dev/state) 收录的状态库，依赖它，
它的五个文件不启动进程，也不打开套接字）；`mygo/ui/mcu` 与 `mygo/ui/shapes` 中的移植代码来自 Apache License 2.0 与 MIT 许可证
的库，声明随应用发布（[`mygo/NOTICE.txt`](../../../mygo/NOTICE.txt)）。应用不链接 LGPL 的
GTK 4、GLib、Pango 和 Cairo：mygo 启动时从系统加载，包按
`vfxtool runtask`（`shared/tooling/internal/runtask`）声明依赖。托盘图标在 Linux 上不需要系统的库：
应用用 `godbus/dbus`（BSD-2-Clause）通过会话总线说 StatusNotifierItem 协议，由桌面的面板画出图标（见[托盘](#托盘)）。公网隧道运行
`cloudflared`（Apache-2.0），只有当人开启隧道时应用才下载它（见[远端前端](#远端前端)）。`mygo` 中 SSH 主机的测试还使用 `golang.org/x/crypto`（SSH 服务器，BSD-3-Clause），应用从不构建它。应用不含 X 类
强 copyleft 代码；若有 B 类弱 copyleft 依赖，按其许可证发布。`shared/tooling`
中的构建工具（`vfxtool`，不随应用发布）还用 `go-github`（内存报告的 GitHub API）、
`nfpm`（Debian 打包库）、`go-licenses`（许可证分类）、`go-getter`（带校验和的断点续传，用于包预取与图标的 npm 包，以及 `vfxtool sign-msix` 对 osslsigncode 压缩包的下载与解压）、`chromedp`
（启动 Chrome 并讲 DevTools Protocol，用于 Web 堆的测量与网页界面的截图，MIT）、`golang.org/x/image`
（绘制 Windows 徽标的矢量光栅化库，BSD-3-Clause）、`go.yaml.in/yaml/v3`（`vfxtool check-ci` 用它读取工作流关心的路径，MIT 与 Apache-2.0）、`golang.org/x/tools`（覆盖率文件的解析器，
BSD-3-Clause）、`golang.org/x/sys`
（`vfxtool sign-msix` 的 Windows 调用：提权用的令牌、证书库；BSD-3-Clause）与 `godbus/dbus`（会话总线，端到端测试用它做
替身托盘宿主，以及向 GNOME Shell 提问；BSD-2-Clause），均为 A 类。`vfxtool profile lint` 运行的档案检查程序
`core/profile/cmd/profilelint` 是 `mygo` 模块里的程序，所以它新增的唯一依赖声明在该模块中：`santhosh-tekuri/jsonschema`
（按[档案的 schema](profiles.md#描述你的插件) 校验每份档案；Apache-2.0，A 类）。只有这个程序导入它，所以应用从不构建它，
该程序的一个测试用桌面应用与手机端应用的 `go list -deps` 检查这一点。图标是 Google 的 Material Symbols Rounded（Apache-2.0），由 `vfxtool prepare` 从
`shared/icons.json` 锁定的 npm 包 `@iconify-json/material-symbols` 切出：该包在构建时下载并校验，
不链接，只有所用符号的 SVG 被嵌入。
Windows `.msix` 与 `.msixbundle` 无额外运行时依赖：Go 可执行文件自包含，包自带徽标。
优先用平台与技术官方库而非第三方包，依赖声明旁注明用途。

许可证门禁是 `vfxtool golicenses`，由 `vfxtool prepare` 运行；遇到不能发布的模块，构建即失败。程序编进什么，
取决于它为哪个系统构建（Windows 程序会用到 Linux 程序用不到的模块，手机端应用则是另一个程序），
所以门禁列出每个发布构建的模块：Linux 与 Windows 的桌面应用（各有 amd64 与 arm64），以及 Android
每个 ABI 的手机端应用。对每个模块，它读取每个被构建引入的包所在目录、以及往上直到模块根的各级目录里的许可证文件。
接受的许可证是 Apache-2.0、MIT、BSD-2-Clause、BSD-3-Clause、ISC 与 Unlicense（A 类），以及 MPL-2.0 与
EPL-2.0（B 类）。模块里只要有一个许可证文件含有分类器识别出的其他许可证（如 GPL 或 LGPL），即使它的另一个文件是
MIT，构建也失败。某个许可证文件里分类器识别不出任何许可证（`NOTICE` 除外）时同样失败：除了许可证全文，门禁还读文件里的声明：
把代码置于 GPL 系许可证之下的文件头或句子、GPL 系的 SPDX 标识，即使与可发布许可证的全文写在同一个文件里，模块也会失败。双重许可的模块，或这类文件已有人读过的模块，若应用按可发布的那个许可证使用，就在
[`golicenses.go`](../../../shared/tooling/internal/golicenses/golicenses.go) 的 `allowed` 里按模块名列出，并写明使用的许可证；目前一个也没有。
所有模块的许可证文本在同一个文件 `licenses.txt` 里，每个构建都嵌入它：Linux 包把它装进系统，桌面应用与手机端应用展示它。

### 选择依赖

先找库，再写代码，没有合适的库才自己实现。第三方库满足以下全部条件才采用：

- 许可证属于 A 类或 B 类（见上）；
- 在 GitHub 上的 star 超过 1,000；
- 近六个月内有发布：tag、GitHub release 或发布到其包仓库（Go 模块的伪版本不算发布）；
- 使用广泛：其包仓库有下载统计的（npm、PyPI、crates.io，Docker 镜像看 Docker Hub 的拉取数），近 30
  天下载量超过 200,000；没有统计的（Go 模块、GitHub Actions、dev container feature），依赖方超过
  1,000：GitHub 的 "Used by"，Go 模块则取 pkg.go.dev 的 "Imported by"，各主版本合计。

mygo 的生态刚起步，所以列在 [awesomemygo.dev](https://awesomemygo.dev/) 上的库，或被其上某个条目依赖的库，只需许可证属于 A 类或 B 类，
并查看其源码确认没有恶意行为（没有它不需要的 `os/exec`、网络访问、`unsafe` 或 `init()`，没有二进制文件或编码的数据块，没有安全公告）：
star、下载量与发布时间都不计。依赖声明旁的注释里说明它满足这两条规则中的哪一条。

满足规则并不意味着合适：只是标准库薄薄一层封装的库、需要 cgo 的库（应用不用 cgo 构建）、比它所取代的代码重得多的库，仍然不采用。
规则针对新增的依赖；已有的依赖在它们还胜任时保留。

## 内存

低内存占用是项目目标。应用：

- 列表懒加载（仅 Node.js 版本列表就近 900 条；任务输出最多 2000 行，也是只构建可见行的列表）；
- 每个已完成任务只在内存保留最新 500 行（运行时保留 2000 行），已完成任务
  最多记 50 条；失败任务的完整日志落盘，只保留最新 20 个文件；
- 只打包使用的图标，即 `shared/icons.json` 列出的符号，描边与填充各一（每个符号的 SVG 约 1.1 KB），首次绘制时才解析；
- 不可见动画停止，桌面不画转场，因为它的图层一直占着内存（见[设计系统](design-system.md#动效)）；
- 最后一帧两秒后，归还绘制时撑大的 Go 堆，并把帧留在 C 堆里的页还给系统：窗口在绘制时每秒至多一次，静止时再做一次；
- 启动时只运行过一次的可执行文件页与库文件页，在第一帧两秒后以及每次窗口静止时，从自己的映射里去掉：它们仍留在系统的页缓存里，
  代码再运行时重新映射（见[内存页](memory.md#启动时只运行一次的页)）；
- 不缓存 vfox 可廉价重产的数据；
- 没有窗口时，告诉系统它暂时不要自己文件的页（常驻内存少 11 MB），Go 调度器最多用四个处理器，
  因为每个处理器都带着自己的内存缓存（见[内存页](memory.md#轻量模式)）。

[内存页](memory.md)记录应用占用。

## 远端前端

应用是桌面应用，没有命令行：不接受任何参数，它还做什么由设置决定。其中之一是是否允许其他设备连接。
`mygo/pair` 包放着给它们用的服务器，由 `Host` 按设置运行；窗口和已配对页面都会改写这些设置。应用不在它所在的电脑上提供
网页界面：Docker 网关把界面提供给浏览器；手机端应用则是同一 API 的原生客户端，有自己的界面。

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart TB
    accTitle: 设置如何决定其他设备能否连接
    accDescr: Host 读取设置 webRemote、webPort 与证书。webRemote 开启时，它为 Docker 网关、手机与其他电脑运行一个 HTTPS 服务器。窗口生成配对链接，已配对的页面则修改设置。
    set(["<b>设置</b><br/>webRemote · webPort<br/>webCertificate · lightweight"]) --> host("<b>pair.Host</b><br/>跟随设置，<br/>立即启动与停止")
    rem("<b>远程服务器</b><br/>0.0.0.0，设置里的端口，<br/>只讲 HTTPS，<br/>会话 24 小时")
    host -->|webRemote| rem
    rem --> b2(["<b>网关、手机<br/>与其他电脑</b>"])
    win(["<b>窗口</b><br/>配对手机"]) -->|"RemoteLink"| host
    web(["<b>已配对的页面</b><br/>其他设备 · 轻量模式 · 退出"]) -->|"PUT /api/web · POST /api/quit"| set

    classDef cfg fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef own fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef client fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class set,win,web cfg
    class host,rem own
    class b2 client
    linkStyle default stroke-width:2px
```

- **其他设备**（`webRemote`）在 `0.0.0.0` 和设置里的端口上起服务器，只讲 HTTPS，没有证书 `pair.NewServer`
  拒绝启动。证书是 `webCertificate` 与 `webKey` 指定的那一份，或由应用在设置旁为自己生成的（`EnsureServerCert`），
  设置里显示它的指纹供核对。*配对手机*为它生成链接（`Host.RemoteLink`），链接里带用户选的本机地址，并画成二维码
  （`pair.QRMatrix`）。关闭它会关掉服务器和它持有的所有连接，已配对页面的 server-sent events 也在内，会话随之结束。
  端口被占用，或证书加载失败，设置会用 `Status.RemoteError` 说明。用户更换端口时，端口若被别的程序占用，会在保存任何东西之前
  被拒绝，正在运行的服务器不受影响（`Host.Change`，它先绑定新端口）；服务器无法使用的证书也一样
  （`pair.CertificateError`：`Host.Change` 在保存之前先加载它）。窗口和已配对的页面都通过 `Host.Change` 修改连接方式，
  有设备配对时窗口会先询问，因为服务器重启会结束它们的会话。启动失败的配置不会记为已应用，所以下一次 `Host.Apply` 会再试：
  设置的任何改动都会触发一次，占用端口的程序放开之后，把同一个端口再保存一次也一样。
- **公网地址**让电脑所在网络之外的设备也能连接。设置 `webPublicAddress` 写明用户自己的反向代理、隧道或网关在哪里发布服务器。
  设置里的开关*公网隧道*则改用 Cloudflare 快速隧道发布（`pair.Tunnel`），开启前先确认：应用运行 `cloudflared`（依次取
  `VFOX_PLUS_CLOUDFLARED` 指定的、应用旁边的、下载过的与 `PATH` 上的；都没有时下载一次固定版本并用 SHA-256 校验，
  见 `pair/cloudflared.go`），取它打印的随机 `trycloudflare.com` 地址，随服务器一起结束。配对链接与二维码带的是公网地址。隧道因 `cloudflared` 退出而自己结束时，
  会连同它的地址一起撤下，设置会说明原因（`Status.TunnelError`）。程序用 `core.StartBound` 启动，所以无论应用怎样结束，它都会随应用结束：
  比应用活得更久的隧道会继续把它的地址转发到 `127.0.0.1` 和那个端口，下一个监听该端口的程序就会被它连到。在 Linux 上，启动它的线程
  结束时内核会向它发 SIGKILL（`Pdeathsig`；由一个守着自己线程的 goroutine 启动程序并等它结束，因为 Go 的线程只有在锁定它的 goroutine
  结束时才会结束），在 Windows 上它运行在一个作业里，该作业在最后一个句柄关闭时结束其中的进程（`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`，
  代码在 `mygo/core/process_windows.go`，和容纳任务进程的作业是同一份），应用结束时由系统关闭这个句柄。macOS 两者都没有，那里的程序只在应用
  让它结束时才结束：`App.shutDown` 会关闭 host，隧道随之结束，凡是会运行它的退出方式都一样（窗口退出、mygo 当作退出的 SIGINT 与 SIGTERM、
  会话结束、窗口失败后的 `os.Exit`）；应用被强行结束或崩溃，或收到第二个信号（mygo 会立即退出）时则不会。
- **设置立即生效。**`Host` 监听设置并应用差异（`Host.Apply`）；它再通知自己的监听者，窗口据此重绘，已配对的页面通过
  `web` 事件得知。
- **已配对的页面**可以改变其他设备如何连接，并退出应用（`PUT /api/web`、`POST /api/quit`，仅限同源且已配对）。会结束它们自己
  连接的改动先应答，稍后再应用。
- **已配对的设备**由服务器记录（`mygo/pair/devices.go`）：每台有 ID、它的 `User-Agent` 所说的身份、谁邀请了它，以及一个它会续期
  或会结束的会话。设置列出并撤销它们：撤销会结束这台设备以及它所邀请的设备的会话，连同链接和流（`Host.Devices`、`Host.Revoke`），
  与[远端协议](remote-protocol.md#设备)里的路由一样。这份记录是一个 `pair.Registry`，[网关](#网关)也用它记录自己的浏览器：链接、会话与撤销
  只写一份，两者共用。
- **端到端构建**（`e2e` 标签）在 `VFOX_PLUS_E2E_LINK` 指定了存放链接的文件时，还会启动一个回环服务器（`LocalLink`）。那个链接用来把网关与应用配对，工具经由该网关为界面拍照与测量。发布的构建没有它
  （`mygo/pair/loopback_e2e.go` 与 `loopback_off.go`）。

### 窗口与轻量模式

每个用户运行一个应用。mygo 的 `RequestSingleInstanceLock` 让第二个应用把自己的启动转交给第一个
并结束，第一个打开窗口（`App.showWindow`），已有窗口则把它带到前台。端到端构建由测试启动，
无论机器上还有什么在运行，所以跳过这把锁。

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
stateDiagram-v2
    accTitle: 窗口与轻量模式
    accDescr: 应用带着窗口启动。关闭窗口时应用退出，除非轻量模式开启，此时它无窗口继续运行，释放窗口占用的东西，并在托盘里放一个图标。在图标的菜单里选打开，或再次启动应用，会重新打开窗口；从图标的菜单、设置、已配对的页面退出，或收到信号，应用结束。
    direction LR
    [*] --> window: 启动
    window --> quit: 关闭窗口，<br/>轻量模式关闭
    window --> background: 关闭窗口，<br/>轻量模式开启
    background --> window: 托盘图标 ·<br/>再次启动
    background --> quit: 退出 · 信号
    window --> quit: 退出
    quit --> [*]

    classDef busy fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef stop fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px
    class window busy
    class background busy
    class quit stop
```

关闭最后一个窗口（`OnWindowAllClosed`）会让应用退出，除非 `Settings.Lightweight` 开启（它不需要其他设备：就是“最小化到托盘”选项）。此时 `App.releaseWindow` 放掉窗口占用的全部东西（控件、页面、列表、任务上的监听、
本为窗口准备的工作），在托盘里放上图标（见[托盘](#托盘)），并把 Go 的内存还给系统，两秒后如果窗口仍关着，
再告诉系统它暂时不要自己文件的页（`App.scheduleTrim`，见
[内存页](memory.md#应用对文件页做了什么)）；之后打开的窗口从干净状态开始。任务、给其他设备的服务器及其会话继续，因为它们不属于窗口。mygo 的界面库（GTK 4 及其库）仍留在内存里，所以轻量模式
只省几 MB，而不是大部分内存（见[内存页](memory.md#轻量模式)）。

即使两个模型同机并存（如两个用户的应用共用一个 vfox 数据目录、同一用户的第二个应用用着自己的设置，
或端到端测试），变更命令依然串行：每条任务在 vfox 进程运行时持有跨进程锁（`core.ProcessLock`），
进程内队列之外再加一道。电脑本身的任务先锁住它的命令可能改动的每个 vfox 数据目录，按 vfox 1.1
在应用交给它的环境变量里找它们的方式（`vfox.DataDirectories`）：主目录下 vfox 的文件夹（有 `~/.version-fox`
时是它，否则是 `~/.vfox`），里面放全局作用域的 `.vfox.toml` 和链接；设置了 `VFOX_HOME` 时的该目录，里面放插件和安装；
设置了 `storage.sdkPath` 时的该文件夹，里面放安装，任务加锁之前由 `vfox config storage.sdkPath` 告知，
这个查询和之后的等待一样随任务结束。之后任务再拿设置旁的 `tasks.lock`；数据目录加锁之前的 vfox+ 只拿这一把，
因此两者都在用时依然互斥。数据目录的锁按目录本身的身份排序：先比 inode，再比设备号（Windows 上是文件索引和卷序列号；
`core.CompareDirectories`），与 vfox 在里面放什么无关：先按这个顺序拿每个目录本身（Windows 上是代替它的那个本机锁文件）
及其内部的锁文件，再按同一顺序拿各目录旁边的锁文件（`core.LockDataDirectories`），`tasks.lock` 排在最后。所以即使一方的 `VFOX_HOME`
是另一方的 `storage.sdkPath`，两条任务也不会互相等待。其他环境的任务先拿所在环境在设置旁的锁 `tasks-<哈希>.lock`，
再按同样的顺序拿环境内数据目录的锁，后者由运行 vfox 的包装脚本在环境里有 `flock` 时用它拿
（[运行命令](environments.md#运行命令)）。

数据目录的锁（`core.NewDataDirectoryLock`）加在目录本身上（Linux 与 macOS 用 flock(2)），同时加在一个锁文件上。
Windows 不能给目录加锁，改由本机的一个锁文件代替它：`%ProgramData%\vfox-plus\locks\<卷序列号>-<文件索引>.lock`，按目录所在卷的
序列号和它的文件索引命名，所以本机的每条任务无论经哪个路径到达这个目录、无论其用户能不能在目录里面或旁边写东西，拿的都是
同一个。本机用户共用这个文件夹：各人都能在里面建文件，也能给别人建的、自己可读的文件加锁。`storage.sdkPath` 的文件夹里
不创建任何东西，因为 `vfox migrate`（vfox 1.1.1）拒绝搬移含有任何非 vfox 所放内容的安装目录。目录锁和本机锁文件都只在一台机器
内有效，对 NFS 之类网络文件系统上的目录也一样；而那里文件上的锁由它的服务器为所有机器执行，所以共用文件夹的两台机器是靠
目录里面或旁边的锁文件看到对方的：

- vfox 自己的文件夹（主目录下的那个和 `VFOX_HOME`）在里面持有锁文件 `.vfox-plus.lock`，除非 `storage.sdkPath`
  指的就是它；
- `storage.sdkPath` 的文件夹把锁文件放在旁边，即它的父目录里的 `<目录>.vfox-plus.lock`：例如
  `/mnt/share/vfox-sdks` 对应 `/mnt/share/vfox-sdks.vfox-plus.lock`（链接先解析；系统说不出目录指向哪里时，例如 Windows
  上没有盘符的卷，就按写出来的路径命名）。用户能写父目录时任务创建它，文件已经在时就锁它；既建不了也锁不了时（例如用户不能在
  `C:\` 下建文件时 `C:\sdks` 旁边的那个）只锁目录本身（Windows 上是本机锁文件），任务照常运行。因此只有父目录也在共享上时，两台机器才会互相
  等待：如果 `storage.sdkPath` 就是共享的挂载点本身，请改用它下面的文件夹。任务结束后这个文件会保留，`vfox migrate`
  搬走安装后也会留在原处；没有 vfox+ 运行时可以删掉。

目录本身锁不住时（例如用户不能读它，或所在文件系统不支持给目录加锁），旁边的文件同时代替目录锁；Windows 不能给目录加锁，
除本机锁文件外，对每个目录都一律再锁这个文件。这几样里拿到任一个即算锁住。不存在的数据目录不加锁：里面没有命令可能弄坏的东西，
vfox 会自己创建它。指向同一目录的两个路径（例如经过链接）只锁一次。锁文件创建时与它所锁的目录一样可写，不受创建者
umask 的影响（`core.SharedLockMode`：所有人可读；能写该目录的组或所有人也能写它），这样能改动该目录的其他用户也能以写方式
打开它；用户只能读的、由别的用户创建的锁文件，以只读方式打开后加锁，flock(2) 和 LockFileEx 都允许这样做（flock 在 NFS
上的模拟则不行）。完全锁不住的目录，例如用户不能读、又位于不能写的文件夹里的安装目录，不加锁：应用日志和任务日志都会说明，
后者占单独一行，不作为任务的摘要，命令照常运行。拿 `tasks.lock` 时若锁文件及其文件夹不存在就先创建，例如在还没保存过
任何设置的电脑上。

另一个进程可以任意久地持有某把锁，等待它的任务显示为运行中。每次等待都用任务自己的 context 进行
（`ProcessLock.LockContext`，每 50 毫秒问一次锁），所以取消任务或释放队列会立刻结束等待：任务以已取消结束，
没有开始时间，它的命令绝不会启动（拿到锁之后，队列还会再看一次状态），同一环境的下一条任务接替它的位置。

### 托盘

应用没有窗口时，由托盘里的一个图标代表它。它在应用测试的两种桌面上受支持：Windows 11，图标在通知区域；
GNOME，由 Shell 的 AppIndicator 扩展把它显示在面板里（Ubuntu 默认启用这个扩展）。其他桌面不受支持：
KDE Plasma 和托盘是旧式（XEmbed）的桌面，请用户换到 GNOME，或者不用这个图标，没有图标时应用照常运行。
代码并不拒绝它们（Linux 上会话总线上有 StatusNotifierWatcher 就会创建图标；macOS 则是菜单栏），
但这些都没有测试，也不作承诺。菜单有*打开 vfox+*和*退出 vfox+*。没有窗口的进程原本缺少的两样东西，回到窗口的路和结束应用的路，由它提供。代码在
`mygo/ui/tray.go`，Linux 的图标在 `mygo/ui/tray_linux.go`，mygo 的图标在 `mygo/ui/tray_other.go`。

- **何时。**`App.releaseWindow` 在放掉窗口时创建图标（`showTray`），`App.openWindow` 把它移除
  （`hideTray`），所以应用有窗口时没有图标，内存最要紧的那个状态不为它占用任何东西。
- **身份。**Linux 上图标是 StatusNotifierItem 协议的一个条目，由代码自己（用 godbus）放到会话总线上，不通过桌面的库。
  条目带着应用的 ID，桌面凭它保存对这个图标的设置。每次出现都是会话总线上的一个新条目，用一个名字：
  `org.freedesktop.StatusNotifierItem-PID-N`，N 是计数器。打开窗口时放掉这个名字，桌面于是把图标从面板里拿掉并忘记该条目；
  再次关窗时，下一个名字的新条目出现。Windows 与 macOS 上，ID 保留用户给图标定下的位置（mygo 0.9.1 遵守这一点）。
  这是协议的做法，也是 GNOME Shell 能正确处理的做法。应用以前加载的库（libayatana-appindicator3）在应用的整个生命周期里只保留一个条目：
  GNOME Shell 对同一 ID 重新注册的条目保留着原来隐藏的指示器，图标在第一次出现之后就留在面板外，而且每次出现都会留下一个隐藏的指示器
  （每次约 1.6 MB 的 Shell 内存）。`vfxtool e2e-run tray-gnome` 检查这两点。
- **与窗口一样是一道接缝。**`desktop.newTray` 接收 `trayOptions`（PNG、提示文字、由标签与点击组成的条目、以及激活时做什么），
  返回 `trayIcon`（`Update`、`Destroy`）。`newNativeTray` 在 Linux 上把条目放到总线上，在 Windows 与 macOS 上调用 `mygo.NewTray`；
  测试用一个记录器（`fakeTray`）替换它，并由它点击条目。
- **回到窗口靠菜单。**Linux 上条目本身就是菜单（`ItemIsMenu`），点击图标即显示菜单，不需要激活。条目也实现了 `Activate`，
  供那些不显示菜单、而是对点击调用 `Activate` 的桌面使用，它同样打开窗口。
- **等待宿主。**图标由会话总线上的宿主显示，即 StatusNotifierWatcher。没有会话总线就没有图标。会话总线在、但上面没有
  谁拥有 `org.kde.StatusNotifierWatcher` 时，图标照常创建并等着，等待期间不占用与总线的连接：它保存文字与菜单，
  先等五秒，之后每次仍没有就加倍等待、最长一分钟（`waitForHost`），每次都用一条随即放掉的连接询问总线 watcher 有没有 owner，
  检查用的是 `NameHasOwner`，它不会启动服务。
  watcher 有了 owner 以后，图标才连上总线并显示，之后 watcher 每次重新启动都再接管一次（外壳重启时，它没有原来的图标）
  （`watchOwners`）。
- **没有托盘不算错误。**没有会话总线，或者向 watcher 注册失败：日志里一行（"no icon in the tray: ..."），应用不带图标继续运行。
  再次启动它，仍是回到窗口的路。图标在总线上时总线消失，图标随之消失：改它的文字或移除它时只在日志里记下总线没有得到通知，
  应用连同它的服务器和任务继续运行。
- **移除。**图标由一个 goroutine 在请求窗口的那次选择返回之后移除，因为桌面的库不指望菜单项的所有者在该项的处理函数里消失
  （`hideTray`）；应用结束时则立即移除（`OnWillQuit` → `removeTray`），因为 Windows 会一直显示已经退出的程序的图标，直到指针划过。
  在 Linux 上放掉名字同样把图标拿掉。
- **语言。**标签使用设置里的语言，而别的设备可以在没有窗口可画时修改它：设置上的一个监听（`refreshTray`）在语言变了时重写菜单。
- **图片。**`tray.png` 32×32 像素，是应用图标的狐狸，不带底板（橙色在浅色和深色面板上都看得清）。仓库里不放图片，所以由
  `vfxtool prepare` 用 `appicon.RenderFox` 绘制，`mygo/assets` 内嵌，与其他收集来的资源一样被 git 忽略。在 Linux 上，条目自己带着
  图片的像素（协议的 `IconPixmap`，alpha 在前），桌面不需要找文件。
- **打包。**图标什么也不链接，包也不为它声明库：应用通过会话总线说协议，图标由桌面的面板画出。

图标的内存开销见[内存页](memory.md#托盘图标)。它在四个层面上测试：

- **逻辑**：`ui` 的单元测试，把托盘换成一个记录器（`fakeTray`），由它选择条目；Linux 上条目本身（图片、菜单、总线上的名字）也有单元测试。
- **协议**：用一个替身托盘宿主，CI 的运行器需要它，因为运行器没有面板：工具链的 `trayhost` 包在会话总线上拥有
  `org.kde.StatusNotifierWatcher`，像 GNOME 的 AppIndicator 扩展那样读取条目及其 dbusmenu，并选择条目
  （godbus，BSD-2-Clause，是它唯一的依赖）。`vfxtool e2e-run tray`（`build` 任务的一步）关闭窗口，检查图标、它的 ID、
  提示文字、图片（条目自己带的像素，32×32 的狐狸，无底板）和菜单；选*打开 vfox+*（窗口回来，条目离开总线）；并确认应用不打开任何链接
  （一个注册为链接处理程序的、代替用户浏览器的程序什么也不会收到）；从菜单退出（应用以 0 结束，条目离开总线）。
  然后宿主重新启动一次，图标跟着新的宿主走；再之后，在窗口关闭时还没有宿主的地方运行应用，宿主出现以后图标由它接管（`tray-late`）。最后单独试用来让应用留在托盘里的那个模式，不允许其他设备（`lightweight`）：用户在设置里打开它，
  关闭窗口后应用带着图标继续运行，图标把窗口带回来；再把它关掉，关闭窗口就结束应用。
- **Shell**：用真正的 GNOME Shell。`vfxtool gnome-session` 在 `shared/sandbox/gnome.Dockerfile` 的容器里，在没有屏幕的 Ubuntu GNOME Shell 50
  （mutter 无需 GPU 就能提供 Wayland）里运行一条命令，并启用 AppIndicator 扩展；`vfxtool e2e-run tray-gnome`（`tray-gnome` 任务运行）
  是对着它的场景：应用关闭窗口，Shell 在面板里为它放一个指示器并为它生成菜单（用 `org.gnome.Shell.Eval` 读取，Shell 在不安全模式下提供它），
  像用户那样选择*打开 vfox+*和*退出 vfox+*，做法是让扩展发出点击事件，应用照做。窗口回来时 Shell 隐藏图标；
  每次关窗后，面板里只剩当前的这一个指示器，上一次的已经离开。应用结束时它把图标撤掉，这一切之后 Shell 仍在运行。
- **Windows**：`run-windows` 任务在 Windows Server 2025（x64）与 Windows 11 ARM 上，用 Windows 的端到端构建，
  在运行器的桌面上（那里有 `explorer.exe` 及其任务栏）运行 `vfxtool e2e-run fake`、`vfxtool e2e-run python`、`vfxtool e2e-run plugins` 与 `vfxtool e2e-run tray`。
  窗口回来、应用结束按端到端构建的控制文件的要求发生，因为点击任务栏的图标不是程序该做的事。图标的位置由应用向桌面
  询问（mygo 的 `Tray.Bounds`，即 `Shell_NotifyIconGetRect`），应用为它创建的每个图标把答案写进日志：在
  Windows Server 2025 上，图标两次创建都在通知区域得到了位置。桌面能不能说出图标在哪，由场景自己添加的一个普通图标
  来查明，用 `Shell_NotifyIconW` 和每个程序都用的结构（`tray_windows_probe.go`），应用的图标拿它来对照。在 Windows 11
  ARM 的运行器上，shell 不接受任何程序的图标（连那个普通图标也被这个调用拒绝，而 `explorer.exe` 及其任务栏与测试在
  同一个桌面、会话和用户下），所以那里不检查图标的位置：场景用一条 NOTE 说明，并检查能检查的，也就是窗口和应用。
  场景的第一行会说它运行在哪个 Windows 上。之后在同一个桌面上跟着 `lightweight` 场景（单独测轻量模式，如上），它的图标用同样的方式判断。

控制文件是端到端构建的 `VFOX_PLUS_E2E_CONTROL`：工具往里写 `close`、`show` 或 `quit`，应用就做用户用关闭按钮和
菜单的两个条目所做的事，并把文件删掉。mygo 的自动化插件没有关闭窗口的办法，Windows 也没有可发的信号。

### 服务器与手机端应用

给其他设备用的服务器（`mygo/pair` 包）提供一次性链接与会过期的会话。配对后的设备得到的是服务器的 API：
已安装 SDK 的安装/使用/卸载、插件仓库的添加/更新/删除、带 server-sent events 实时进度与日志的任务、以及设置。
服务器不提供页面，界面由网关提供（见下文）。界面使用的 HTTP 接口见[远端协议](remote-protocol.md)。

手机端应用（`mygo/phone`）是同一个 API 的原生客户端，它没有自己的页面：它是为安卓构建的 mygo 应用，屏幕由 `ui/kit`
的组件搭成，与桌面应用同一主题（种子色 `#F28C1B`）。它用电脑设置里的配对链接与电脑配对，配对前两边的证书指纹要由人对比，
然后驱动那台电脑上的 vfox-plus 实例。[远端协议](remote-protocol.md#手机端应用)说明它怎样配对、保持会话与调用接口。
它的包有 `remote`（API 的客户端）、`pairing`（配对链接与指纹）、`store`（保存的电脑及其会话）、`app`（连接与屏幕所示的数据）、
`screens`（界面）与 `i18n`（屏幕的语言；它的中英两种文字就是桌面端也读取的[共享目录](i18n.md)中的消息）。

网页界面遵循[设计系统](design-system.md)（种子色、形状、动效），资源全部内联（favicon 也是），因为网关提供的是
单个无外部请求的嵌入页面。网关在 `/manifest.webmanifest` 提供的 Web 应用清单让 Chromium 系浏览器能把该页面安装为应用，图标相同。

### 桌面端与手机端的页面

桌面应用（`mygo/ui`）与手机端应用（`mygo/phone/screens`）用同样的组件画同样的屏幕，数据层却有两套：桌面端基于
自己的状态（`mygo/state`），手机端基于与它配对的电脑（`mygo/phone/app`，经由 `mygo/phone/remote`）。两者的页面里
相同的判断放在同一个包 `ui/pages` 中，一条规则只写一次、也只改一次：

- [任务条](ui-spec.md#任务条)显示什么，即最新的运行中任务，否则最先排队的任务，否则最新的、尚未看过的失败，以及任务条本身：
  同一个函数为两者画它（`pages.TaskDock`），用网页端任务条的词；
- [项目](ui-spec.md#项目)所要的一个版本那一行在名称下说什么、在行尾提供什么（版本已生效的标记、可以代替它的已安装版本、
  安装它，或者在不可让 vfox 处理它时什么也不提供），以及安装项目所缺内容的按钮会安装哪些版本。无论电脑怎么说，
  是路径的版本或插件都会被拒绝（较旧的电脑对此什么也不说），所以从不提供；如果电脑自己会安装这样的版本，
  也不为该项目提供这个按钮。这一行跟随哪个任务也在这里决定（`pages.Tool.Follows`），这些行本身也是同一个函数
  （`pages.ToolList`），包括一行的任务进展到哪里（`pages.TaskProgress`，插件版本的行也用它）；
- 任务在任务列表里说什么：在哪里运行、进行到哪一步、下载了多少以及为什么失败（`pages.TaskInfo.StatusLine`），
  以及告诉它已结束的提示条说什么（`pages.TaskInfo.Ended`），与网页界面说的一样；
- 安装项目所缺内容的按钮处于什么状态：有东西要安装时出现，每个安装都在排队或运行时空闲，这样再按一次不会把它们重新排队
  （`pages.Project.InstallStateOf`）；
- 一批[系统里的 SDK](ui-spec.md#系统里的-sdk)的链接做什么、问什么：先添加哪些插件、问题怎么说（`pages.PlanLinks`）；
- 一个运行环境叫什么、用哪个图标和哪一行说明它是什么、状态如何、SSH 主机为什么连不上，以及任务怎样写出它的运行环境
  （`pages.Environment`、`pages.TaskPlace`、`pages.SSHShort`）；
- [通知](ui-spec.md#通知)说什么、总览与通知页怎样列出它们：总览列出哪些（未读的前五条）、通知页的分组、一条通知叫什么、它的第二行说什么
  （vfox 检查结果的说明，只在 `pages.FindingTitle` 里写一次）、是多久以前的事、标记一条之后提示条说什么，以及标记它的按钮给辅助技术的名称是什么
  （`pages.OverviewOf`、`pages.Groups`、`pages.Title`、`pages.Detail`、`pages.Ago`、`pages.Marked`、`pages.MarkName`）；
- 操作发往哪里：`pages.Begin` 记下人按下按钮时页面所显示的地方，即电脑与它的运行环境；这个操作（`pages.Action`）
  的每一次调用都发到那里，否则就不发，不管页面那时显示的是什么。安装项目所要的某个版本、安装项目所缺的版本都经由它，
  并且在发送任何东西之前就拒绝页面所拒绝的版本，不管某个页面提供了什么。

指南的图片和端到端场景点击的控件，在桌面端和手机端有同一套 ID（`projectRefresh`、`projectMenu`、`addTool`、`installMissing`，
以及 `pages` 所画的各行的 ID），网页界面也是如此。

这个包既不导入 `state`，也不导入手机端的包。两者画得一样的部分，由它用 `ui/kit` 的组件来画；其余部分，每个应用把读到的内容
转换成这个包的值（`pages.Task`、`pages.Tool`），并带上由它的电脑决定的拒绝原因（桌面端是自己的判断，手机端是电脑的回答），
再用自己的页面画出判断的结果。这个包所画的部分各通过自己的接口读取电脑：任务条读取 `pages.Queue`，即电脑的任务队列，
由每个应用基于自己的任务实现（`ui/dock.go` 基于状态，`phone/screens/dock.go` 基于电脑列出的任务）：任务本身、任务条对一个任务
说什么（`pages.TaskInfo`）、某个失败是否已看过，以及它的按钮做什么，即取消任务、关掉失败与打开任务列表。任务条随队列的方法
从应用状态中读到的内容而变化，并保存自己最后显示的内容，收起时继续显示它；应用把任务条放在自己页面的底部。项目的工具行读取
`pages.ProjectRows`，由每个应用在自己的项目页旁实现（`ui/projects.go`、`phone/screens/page_project.go`）：作用于某个工具的
任务，以及一行的按钮做什么，即取消那个任务、安装该版本、使用一个已安装的版本、把工具从项目中移除与打开它的插件。操作经由 `pages.Backend`，由每个应用各自实现，它只包含已移过来的操作所需要的东西：页面所显示的地方、安装一个版本、安装
项目所缺的版本。桌面端基于自己的状态实现它（`ui/backend.go`），能到达它显示过的每个运行环境，所以人切换到别的环境之后，
操作仍然发往原来的环境；vfox 只能读取的环境会拒绝它。手机端基于自己的 service 实现它（`phone/screens/backend.go`），
`Service.StartTaskAt` 与 `Service.InstallProjectAt` 的调用发往它们的地方；一旦手机改为显示另一个环境或另一台电脑，
就不再发送（`ErrPlaceChanged`）。撤销要读和写的东西（`Service.UndoTaskAt`、`Service.PutConfigAt`、`Service.AddProjectAt`
以及它核对时的读取等）发往操作所在的环境，不管手机此时显示哪个环境；手机改连另一台电脑后则不发送。

### 通知

某个运行环境里需要人处理的事，以及后来怎样了（见[通知](ui-spec.md#通知)），在运行 vfox 的电脑上只判定一次，三个界面只负责画出来：桌面端从环境的模型读取，
手机和网页界面经由 [`/api/notices`](remote-protocol.md#通知) 读取。以前它们各自用项目、系统里的 SDK 与健康检查按自己的规则生成这个列表。

- **模型**是 [`mygo/core/notice`](../../../mygo/core/notice)：`Notice` 是不带语言的数据（讲的是什么、有多严重、何时出现、何时读过、何时解决），`Item` 是来源
  现在所说的一条通知，带有决定已读的通知是否有新情况的事实，`Journal` 保管出现过的通知。给日志喂的是各来源现在所说的（`Observe`），来源还没有说的通知
  不动（`unknown`）；来源已经说过、却不再列出的就解决，已解决超过 30 天的与超出 200 条的最旧的通知则忘掉，并支持标记（`Read`、`ReadAll`、`Unread`）。
  已读的通知有了读的时候没有的事实就重新变为未读：项目缺的版本、更严重的程度、变了的消息或详情（保存的是摘要）、多出的一个系统 SDK。`Snapshot`
  按界面展示的顺序排好。这个包里没有任何东西知道语言、窗口或网络。
- **面板**是 `state.EnvModel.Notices`，每个运行环境一个，与它的模型一起创建、一起销毁。它观察项目、系统里的 SDK、健康检查与 vfox，其中任何一个变化后过一会儿
  再重新读取，所以任务结束时那一连串变化只读一次。它只读已经稳定下来的：vfox 已经说过状况的项目、查完的系统 SDK、有报告且没有在重读的健康检查，vfox 未就绪时什么也不读；
  它不去要求加载其中任何一个，那是需要它们的页面做的事，读取时也不持有任何锁。内容变化时它通知监听者，服务器的事件 `notices` 与桌面端的镜像跟随的就是这个。
  标记会回答变了的 ID，界面用它们来撤销。
- **文件**是设置文件夹里的 `notices.json`（`notice.FileStore`：`{"schema": 1, "environments": {id: [条目]}}`，权限模式 0600，由
  [`atomicfile`](../../../mygo/internal/atomicfile/atomicfile.go) 在最后一次变化一秒后写入，模型结束时也写）。文件里的内容要等来源在这次运行里再说一遍
  才显示，所以应用关闭期间被人处理好的项目会被解决，人读过的通知仍是已读。读不了的文件，或更高版本写的文件，等于没有文件。
- **服务器**回答 `GET` 与 `POST /api/notices`（环境下的路由也一样），并有事件 `notices`。不带 `sdk` 的 `GET /api/doctor` 经同一个模型读取整个环境的报告
  （`EnvModel.CheckHealth`），所以设备要的就是通知所依据的。

### 网关

Docker 镜像（`mygo/Dockerfile`）是远端服务器的第二种客户端，与手机端应用并列，而不是应用的一个实例。它的程序
是 `mygo/cmd/vfox-plus-gateway`，不接受任何参数；它的包是 `mygo/gateway`。它用 `mygo/pair` 的证书与指纹，
不用窗口、界面库和 vfox，所以不需要 cgo 就能构建成一个约 10 MB 的静态二进制，镜像就是这个二进制放在
`scratch` 上，再加机构证书和用户 10001 的主目录。想通过自己选定的地址（比如容器主机）使用某个 vfox-plus
界面的人，把网关配对给它。

```mermaid
---
config:
  theme: base
  themeVariables:
    fontFamily: "system-ui, -apple-system, 'Segoe UI', 'Noto Sans', 'Noto Sans CJK SC', 'PingFang SC', 'Microsoft YaHei', sans-serif"
    lineColor: "#7C79A8"
    primaryColor: "#FFE9D0"
    primaryBorderColor: "#F28C1B"
    primaryTextColor: "#3B2200"
    clusterBkg: "#F4F2FF"
    clusterBorder: "#B9B3F5"
    titleColor: "#1E1470"
    edgeLabelBackground: "#FFFFFF"
  flowchart:
    curve: basis
    wrappingWidth: 320
    subGraphTitleMargin:
      top: 10
      bottom: 8
---
flowchart LR
    accTitle: 网关的两次配对
    accDescr: 浏览器用网关的证书经 HTTPS 与网关配对，持有一个以网关自己命名的 cookie，即 vfox-plus-gateway 加上它的 ID。网关经 HTTPS 与某个实例的远端服务器配对，以人核对过的证书为唯一的根，持有 cookie vfox-plus-session。网关提供自己的页面与界面页面，并转发实例的 API。
    b(["<b>浏览器</b>"]) -->|"HTTPS，网关的证书<br/>cookie <code>vfox-plus-gateway-#lt;id#gt;</code>"| g("<b>网关</b><br/>自己的页面与界面，<br/>以及反向代理")
    g -->|"HTTPS，人核对过的证书就是根<br/>cookie <code>vfox-plus-session</code>"| r("<b>某个实例的</b><br/><b>远端服务器</b>")

    classDef own fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px,rx:12,ry:12
    classDef client fill:#17123F,stroke:#17123F,color:#FFFFFF,stroke-width:1.5px
    class g,r own
    class b client
    linkStyle default stroke-width:2px
```

- **两次配对，按协议来。** 浏览器用一次性链接（`/auth/connect/<token>`，五分钟，网关启动时打印）与网关配对，
  靠的是链接打开的页面上的按钮：只打开链接不会配对任何东西，所以链接预览机器人取到分享出去的链接时不会用掉它。之后浏览器持有自己的会话。它的 cookie 是 `vfox-plus-gateway-<id>`（`<id>` 是网关第一次启动时生成并记住的 16 个十六进制数字），
  而不是 `vfox-plus-session`：cookie 属于主机而不属于端口，同一主机上网关与实例的 cookie 否则就成了同一个，两个网关的也一样。网关与实例配对的方式和手机端应用一样：人把实例的
  配对链接粘贴到网关的页面上，网关查看证书（`certificateOf`），拿到的会话 cookie 归网关所有。系统根证书
  担保的证书直接信任；应用自己生成的证书则以指纹显示，与应用设置里的核对，只有人说两者一致才信任并固定。
  任何连接都不会跳过证书校验（不使用 `InsecureSkipVerify`）：被查看的证书取自一次校验失败的连接的错误，其中
  有对方出示的证书；被固定的证书保存在网关的状态里，并成为连到那个实例的连接的唯一根证书，所以它像任何证书
  一样被校验，有效期和用途也在内，所用的名字是它自己有的（应用把这台电脑的各个地址写进了证书，而网关可能用
  另一个地址到达这台电脑）。被信任的就是展示过的那个证书：人同意时会再看一次，不同的会被拒绝。之后证书若
  变了，就不会带着网关的会话去连，并带着警告再次询问。明文 HTTP 只用于回环地址，仅供端到端测试使用。粘贴的链接里的地址会检查形式
  （`hostPattern`、`checkAddress`）：主机名或 IP 地址，加上 1 到 65535 的端口；解析器会当作另一种写法的地址的数字
  （`127.1`、`2130706433`、`0x7f.1`）既不是主机名也不是地址，主机名用不到的字符同样不行。关于地址，说的仅此而已。
  人可以指定哪些主机并不受限制，因为实例可能在任何地方，而与网关配对的人被信任可以这样做（用户指南里这么说）；
  运行网关的人授权的目标清单才能限制它，网关没有这样的清单。
- **网关自己提供什么，什么属于实例。** 页面 `/`、`/auth/connect/`、`/api/token`、`/api/session/renew`（对浏览器一律拒绝）、`/gateway/` 下的表单、
  `/app` 的界面页面及其清单 `/manifest.webmanifest` 属于网关（见[远端协议](remote-protocol.md#网关)）。
  实例不提供页面。`/api/*` 的路由属于实例，由 `httputil.ReverseProxy` 带着网关的会话转发；页面调用它们，
  而页面与网关由同一份源码构建，所以网关与实例的版本不同时，它们对路由的看法可能不一致。事件随到随发。
  代理从请求里去掉属于浏览器和网关、不属于实例的东西（cookie、`Origin`、`Referer`、`Authorization`、
  `Forwarded`、`X-Forwarded-*`、`X-Real-Ip` 和 `Sec-Fetch-*`：实例会拒绝来源指向另一台主机的修改，而网关在转发前
  已用 `http.CrossOriginProtection` 按自己的来源检查过），并去掉应答里的 `Set-Cookie`。
- **它自己的页面。** 网关自己提供的页面是同一个模板（`pages.html`）的各个部分：浏览器还没有配对时的介绍页，已配对浏览器的页面
  （已与某个实例配对、没有配对，或会话已结束，以及与网关配对的浏览器，页面上的表单可以撤销它们，`POST /gateway/revoke`）、要核对的指纹、另一个浏览器的链接、网关忘记实例之前的询问，以及对每个被拒绝的请求
  （`400`、`401`、`403`、`404`、`405`、`408`、`413`）的应答，应答会说明原因和该怎么办。它们是服务器渲染的表单，用界面的
  [设计系统](design-system.md#网关的页面)绘制（`pages.css`，图标与形状在 `pages.svg`），每个页面只用一种语言：英文或简体中文
  （[怎么选](i18n.md#网关的页面)：`Accept-Language`，或人自己用 `?lang=` 选的，存在它自己的 cookie 里；文本在 `texts.go`）。
  粘贴的链接、证书或连不上的实例出了什么问题，表示为一个代码和它那句话要说出的值（`problems.go`），页面用自己的语言说出来；
  错误的英文文本仍是日志和 `/api/*` 的应答所说的。页面的 Content-Security-Policy 用一个为这次应答生成的 nonce 放行它唯一的样式和
  唯一的脚本（脚本只负责显示复制指纹或链接的按钮，别的什么都不做：没有它页面也能用），其余一概不放行，尤其没有 `unsafe-inline`。
  网关忘记实例之前会先问：`GET /gateway/forget` 是询问，不改变任何东西，它那个表单的 `POST` 才是回答。工具需要页面的什么，
  就读 body 的 `data-page` 与 `data-state`，不涉及任何语言；`/api/` 的路由则像实例的一样用 JSON 应答。
- **保持配对。** 实例的会话 24 小时，随实例结束。`keepPaired` 在网关启动时和之后每六小时续期一次：用
  `POST /api/session/renew`，让实例里的同一台设备换一个新会话；连不上的实例，或续期的应答没有收到时，五分钟后重试，会话
  保留，因为实例可能在会话结束前恢复，而且实例会把被续期换下的会话再接受十分钟（`pair.DefaultRenewGrace`），并用第一次续期所生成的
  会话应答第二次续期，所以丢了一个应答并无代价；实例返回 `401` 就把会话标记为结束（`invalidate`），网关的页面
  请人给新链接。更旧的实例会让之前的会话立即结束，所以一个带着旧会话在路上、并因此被拒绝的请求，会用新会话重发
  （`instanceRoundTripper`），除非它的请求体太大、没有留下。网关转发的东西随配对结束：每个配对有一个上下文，网关离开这个配对时
  （改与另一个实例配对、忘记实例，或得知会话已结束）就取消它，为它转发的请求与事件流随之结束；续期保留这个上下文。为某个浏览器
  转发的东西也随这个浏览器的会话结束：网关在转发期间监视它（`pair.Registry.Watch`），浏览器被撤销或退出登录，或会话按墙上时钟
  到期（每 25 秒看一次）时，就结束请求。
- **它记住什么。** `gateway.json`（权限 `0600`：里面有它在实例处的会话、人核对过的实例证书，以及给它的浏览器的 cookie 命名的 ID）和网关自己的证书——由
  `pair.EnsureServerCert` 生成的 `serve-cert.pem` 与 `serve-key.pem`，或人放进去的 `cert.pem` 与 `key.pem`——都在
  用户配置目录的 `vfox-plus-gateway` 下（镜像里是一个卷，其用户 10001 必须能读取它们）。人放进去的那一对文件变化后，网关在下一个连接时
  重新读取，能用就从此用它提供服务（`servedCertificate`，即其 TLS 的 `GetCertificate`），所以续期的证书不需要重启。浏览器的会话不记：
  重新启动的网关会打印新链接。
- **停止。** 页面的事件永不结束，开着界面的浏览器会让 `docker stop` 等满整个宽限期：网关让在途的请求再
  完成一秒，然后以代码 0 结束。
- **CodeQL 怎么看它。** 网关配对时会向人输入的地址发请求，`go/request-forgery` 会报告这一点。对值做检查去不掉它
  （网关就是为这个而存在的），上面对形式的检查是这条查询当作校验的东西：它认可对正则表达式的任何一次匹配，不管
  表达式写了什么。它并不能让网关免受已与之配对的人的影响，不应该被这样理解。
- **测试。** 包测试让网关对着 `mygo/pair` 的真实服务器运行，包括明文 HTTP 和用应用生成的证书的 HTTPS。页面的测试确认：每个页面
  只用一种语言并如实声明，选择会被记住、除此之外什么都不记，拒绝是带正确状态码的页面，没有哪个动作不先询问就执行，样式确实是设计系统的
  （颜色是种子色的配色方案，弹簧是 `ui/kit` 的，形状与图标分别是形状库和图标集里的）。`vfxtool gateway-check` 让镜像（或程序）对着应用本身运行，
  `vfxtool gateway-shots` 在浏览器里给这些页面拍图，`vfxtool web-check` 在无头 Chrome 里驱动网关提供的网页界面（见[实现指南](implementation-mygo.md)）。
