# 界面规约

> [English](../../en/dev/ui-spec.md)

本文描述 vfox-plus 展示什么、做什么。
视觉细节——颜色、形状、字体与动效——见
[设计系统](design-system.md)；文本见
[`shared/i18n`](../../../shared/i18n)，下文以键引用，如 `navOverview`。图标以
[`shared/icons.json`](../../../shared/icons.json) 中的名字引用，如 `toolchain`。

## 窗口与导航

应用有 4 个顶级目的地：

| 目的地 | 标签键 | 图标 | 用途 |
| --- | --- | --- | --- |
| 总览 | `navOverview` | `overview` | 正在运行的、需要处理的和在用的版本。 |
| 项目 | `navProjects` | `projects` | `.vfox.toml` 指定版本的文件夹，以及它们缺什么。 |
| 工具链 | `navToolchain` | `toolchain` | 已安装插件及其版本，以及插件仓库。 |
| 设置 | `navSettings` | `settings` | 外观、语言、其他设备、vfox 可执行文件、vfox 配置、关于。 |

[任务](#任务)没有自己的目的地：它的列表从[任务条](#任务条)和总览打开。

布局按窗口宽度的 Material 3 窗口尺寸类：

- **Compact**（< 600 dp）：底部导航条。
- **Medium 及以上**（≥ 600 dp）：起始边导航栏。菜单按钮在折叠栏（图标下标签）与
  展开栏（图标旁标签）间切换；选择记住（`railExpanded`；网页界面保存在浏览器里）。折叠栏里菜单按钮、
  [运行环境](#运行环境)切换器与各目的地居中，展开栏里它们的图标对齐成一列。窗口矮到放不下整条导航栏时
  （例如横屏的手机），网页界面省去应用标志、排得更紧，低于 400 dp 时切换器下方也不显示名称；
  仍放不下时导航栏可以滚动。网页界面按弹簧展开与收起导航栏，标签一边滑出来；所选目的地的药丸从旧目的地移到新目的地，
  路上被拉长，导航栏与导航条都是如此（见[外框的动效](design-system.md#外框的动效)）。

页面置于圆角面板，距窗口边缘 16 dp。目的地切换在会画转场的界面（网页界面）里用 fade through，在桌面与
手机端应用上立即切换（见[设计系统](design-system.md#动效)）。网页界面里新页面的各个元素沿变化的轴一个接一个进来，页面本身只淡入。
选中目的地图标填充，其余描边。

最小窗口 360×480 dp。默认 1280×820 dp。两者都是窗口在标题栏下显示的内容的尺寸。

## 键盘

**按键。** `Ctrl+K`（macOS `⌘K`）打开、关闭命令面板，导航栏（窄屏在顶部）也有按钮。`Ctrl+1`～`Ctrl+5` 打开总览、项目、工具链、
设置和任务，`Ctrl+,` 打开设置；导航提示里写出快捷键。`/` 与 `Ctrl+F` 聚焦本页搜索；没有搜索框的页面上 `/` 打开面板。`Escape`
到返回按钮要去的地方：任务和通知页回到打开它的页面，下级页面回到上级；列表与详情并排时，只回到打开它们的别的页面。对话框、面板或
菜单打开时按键归它们。网页界面不占用 `F5`、`Ctrl+R`，没有搜索框的页面上的 `Ctrl+F` 也留给浏览器；本该有搜索框的页面（工具链、
下载版本、插件仓库）此刻没有时，`Ctrl+F` 打开面板。

**命令面板**（`paletteTitle`）：输入框（`paletteHint`）下是分组结果，底部 `paletteKeys`；↑↓ 选择、↵ 执行、`Escape` 关闭，以强调
缓动进场（网页界面里它从打开它的搜索按钮长出来、关闭时回到按钮里，输入的词在结果里被标出；三个界面里，面板打开与结果变化时结果都一个接一个进来，留下来的行不会被重新造出）。没有输入时列出命令、已装 SDK（下面写 `sdksCurrent` / `sdksNoCurrent`）和项目。输入按词匹配各条目的标题和其他词（命令的
英文名，短名 `node`、`go`、`py`、`jdk`、`js`），词首匹配优先；未在用的已装版本和插件库里未添加的插件在输入后才出现（SDK 最多 8 条、
项目 6 条、插件 6 条）。表达意图的输入排在最前、不带标题：`node 24` 或 `use go` 列出可设为全局的已装版本（版本号以它开头的，否则
包含它的），`install java 21` 打开下载列表并搜索 `21`、另有按名安装，`打开 api` 打开项目，`add plugin zig` 添加插件（中英文动词都认；
版本号前的 “go” 指 golang）。“open” 也能按页面名打开页面（窗口语言或英文名，如 `open settings`、`打开任务`），
名字打全时排在最前。未安装的版本给出下载项；已装版本只是“包含”这个号时（`18` 之于 `20.18.1`）下载项排在前面；正在使用中的版本
不给下载项，改为打开它的插件。命令有：
前往各页、`doctorCheck`、`actionRefresh`、`pluginsUpdateAll`、`tasksClearFinished`、`navAddPlugin`、从来源添加、`systemTitle`、
`storageMigrateTitle`、`projectsAdd`、`noticesMarkAllRead` 与切换环境——能执行时才列出。vfox 只读时不给改动项，点名的插件改为打开。

桌面端里，高亮的条目在其他条目增减时（如某个任务结束）仍是 `↵` 执行的那一条；它消失时高亮落到顶替它位置的条目上。在条目旁边、
分组标题或底部按键行上点按，键盘仍留在输入框；面板所在的页面被离开、或切换到别的运行环境时面板关闭。输入法组字时 `↵` 与 `Escape`
只归输入法。`navAddPlugin` 打开插件库并把键盘放在它的搜索框上；`projectsAdd` 与 `pluginsAddCustom` 先到各自的页面再在那里打开
对话框，关闭后键盘回到该页面上的同名按钮。没有可用的 vfox 时项目页不存在，因此只在 vfox 可用时列出 `projectsAdd`。

## 通用状态

每个加载数据的视图有 4 种状态：

- **加载中**：居中加载指示器，等待可能较长时配短文本（`availableLoading`）。
- **错误**：soft-burst 形上的错误图标、失败标题（如 `sdksLoadError`）、vfox 错误信息与
  重试按钮（`actionRetry`）。
- **空**：expressive 形上的图标、标题、说明与解决动作（如 `sdksEmptyTitle` 配
  `navAddPlugin`）。
- **内容**。重载时旧内容保留。

长耗时操作永不阻塞界面：都成为[任务](#任务)。

带按钮或常驻的提示条不会被后来的顶掉，桌面与手机上必须让人看到的（如撤销为何没有做任何事、更改没能保存）也不会。超过三条时
先离开的是最旧的、会自己消失的那条（带按钮的，或要让人看到的）；只有其余都是要手动关掉的，才轮到最旧的常驻提示条，所以最新的
那条总会显示。能撤回的事直接做，提示条带 `actionUndo`（见[确认](#确认与对话框)）。
刷新按钮在读取期间显示加载指示器。网页界面里关闭的东西（对话框、底部表单、菜单、面板、提示条）按快速弹簧退场，手机上底部表单
向下滑走；版本、项目、工具、任务列表的行增删像通知一样按默认空间弹簧折叠和展开；开启减少动画时原地变化。拥有焦点的行消失后
（卸载版本、移除项目），焦点移到相邻行。

网页界面收不到应用的事件时，顶部出现一个小标签说明正在重新连接（`reconnecting`），事件恢复后消失。它是连接状态
唯一的提示：它在的时候，页面上显示的内容可能是旧的。

事件无法说明自己为什么结束，因为浏览器的事件流读不到状态码；而会话从外部结束（已配对的设备在应用中被撤销、应用重新启动、
网关改为与另一个应用配对或忘记了自己的应用），看起来就像连接断了。所以事件流结束时，页面会用与其他调用相同的方式请求一个很小的东西。
回答 `401` 会把页面带到重新配对这个浏览器的页面，即网关的页面，此后页面既不显示这个小标签，也不再重试；
其他回答或没有回答，说明连接确实断了，页面每三秒重新打开一次事件流。页面正在撤销已配对设备时什么也不请求，也不打开事件流：
电脑先结束被撤销的会话，然后才回答，而回答会说明页面的连接是否也随之结束。

## 运行环境

vfox 运行在电脑上和它的[运行环境](environments.md)中。页面一次显示一个环境，起初是电脑本身；总览、项目、工具链与设置属于它，任务属于全部环境。电脑有多个运行环境时，以及显示电脑之外的环境时，界面提供切换：

- 带导航栏的窗口上，桌面与网页界面在栏的菜单按钮下方有一个**切换器**：种类图标（`envLocal`、`envWsl`、`envContainer`、`envSsh`）与健康标记、名称（电脑本身为*这台电脑*，`environmentLocal`）和几个字的状态：可用 vfox 的版本、`environmentShortOutdated`、`environmentShortNoVfox`、`environmentShortBroken`、`environmentStopped`、`environmentStarting` 或 `environmentChecking`；[SSH 主机](#ssh-主机)还有 `environmentNotConnected`、`environmentConnecting` 或无法访问的原因。tooltip 为 `environmentSwitch`。
- 窄窗口与手机端应用在页面上方有一条**环境条**：名称与状态（vfox 可用或只读时改为说明它是什么：`environmentKindWsl`、`environmentKindContainer` 或 `environmentKindSsh`，附镜像、发行版或目标）和切换按钮。
- 两者都打开运行环境**对话框**（`environmentTitle`）：列出各环境的种类、名称、说明与带标记的状态，当前显示的打勾，未运行的带 `environmentStart`，未连接的 SSH 主机带 `environmentConnect`（`envConnect`）；选择一个即显示它的页面。查找时有提示（`environmentDiscovering`），有*刷新*按钮，桌面端还有 `sshAdd`；桌面与网页界面打开对话框时会重新查找。网页界面在浏览器里记住所选环境，切换器的图块像所选环境的图块那样转进来，各页面沿切换器的顺序滑进来：去往排在后面的环境向前，去往排在前面的向后。
- 网页界面或手机端应用显示的环境在电脑查找之后不再列出时（例如容器或 SSH 主机被删除），改为显示电脑，并用 snackbar 说明（`envGone`）；盖在页面上的内容一并关闭。桌面应用仍保留它及其任务，但用户移除正在显示的 SSH 主机后改为显示电脑。

电脑之外、vfox 无法运行的环境在总览、项目与工具链处显示状态页，设置与任务列表照常可达：

- 未运行：`environmentStoppedTitle` / `environmentStoppedBody`，配 `environmentStart`。除这个按钮和对话框里的启动按钮外，没有任何东西会启动环境，除*连接*按钮外也没有任何东西会连接 [SSH 主机](#ssh-主机)；
- 没有 vfox：`environmentNoVfoxTitle` / `environmentNoVfoxBody`、`installVfox`（[安装器](#安装-vfox)），重试，桌面端还可
  前往设置；
- vfox 无法运行或无法进入环境：`environmentBrokenTitle`、原因，能进入环境时带 `installVfox`，重试，桌面端还可前往设置；
- 检查 vfox 时：加载指示器配 `environmentChecking`。

低于 1.1.1 的 vfox（电脑本身也一样）**只读**：页面照常显示它列出的内容，上方横幅说明（`environmentReadOnlyTitle`、`environmentReadOnly`），带 `installVfoxUpdate`（[安装器](#安装-vfox)）与打开安装指南的 `environmentUpgrade`；做改动时说明拒绝原因，不会变成任务。它的总览没有健康检查结果。

在电脑之外的环境中，选目录的输入框填写环境内部的路径（`environmentPathInside`）。当环境能看到电脑上的文件时（发行版挂载的盘、容器的挂载），桌面端提供浏览按钮并转换所选路径，环境看不到时提示 `environmentPathHidden`。

### SSH 主机

桌面应用添加、编辑和移除 [SSH 主机](environments.md#ssh-主机)；网页界面与手机端应用列出并连接它们。

- 桌面应用的设置在**其他设备**下面有 **SSH 主机**分区（`sshTitle`）：分段列表列出各主机，带名称首字母头像、名称、带端口的目标和菜单（`sshMore`：`sshEdit` 与 `sshRemove`），其后是 `sshAdd`，没有主机时说明可以添加什么（`sshAddHelp`）。
- 添加（`sshAdd`）或编辑（`sshEditTitle`）主机的对话框填写目标（`sshDestination`，提示 `user@host`），其下是 `~/.ssh/config` 中包含已输入内容的名字筹码（`sshDestinationSuggestions`，最多 8 个）；名称（`sshName`，留空时为目标中的主机名）；端口（`sshPort`，默认 22）；身份文件（`sshIdentityFile`，带浏览按钮）。字段有误时在该字段说明（`sshDestinationInvalid`、`sshNameInvalid`、`sshPortInvalid`、`sshIdentityInvalid`）。添加后用 snackbar 说明（`sshAdded`），其操作显示并连接该主机。
- 移除主机前先确认（`sshRemoveTitle`、`sshRemoveBody`）。
- OpenSSH 需要密码、密钥口令或键盘交互式回答时，桌面端显示遮蔽输入的原生对话框（`sshAuthTitle`、`sshAuthResponse`、`sshAuthContinue`），展示 OpenSSH 的提示，并说明回答不会保存（`sshAuthNotStored`）。是/否问题（例如是否把密钥加入代理）显示问题以及 `sshAuthNo`、`sshAuthYes`；通知（例如请触摸安全密钥）显示内容、说明 ssh 继续后对话框会关闭（`sshAuthWaiting`），并有*取消*。网页或手机发起连接时也会显示这些桌面对话框；轻量模式关闭的窗口会重新打开，关闭窗口即取消它们；回答只留在电脑上。
- 未连接的主机在原本显示 vfox 内容的页面处显示 `environmentNotConnectedTitle` / `environmentNotConnectedBody`，配 `environmentConnect`；网页界面或手机端应用正在连接它时显示 `sshConnectingBody`，说明密码或验证码在电脑上输入；无法连接、或连接后无法访问的主机显示 `sshFailureTitle` 和该怎么办（`sshFailureAuthentication`、`sshFailureUnknownHostKey`、`sshFailureChangedHostKey`、`sshFailureUnreachable`、`sshFailureUnsupported`、`sshFailureNoClient` 或 `sshFailureFailed`）、有用时在终端中连接它的命令（带复制按钮；无法访问、系统不受支持或没有 ssh 时不显示）、显示 ssh 原话的 `sshDetails`，以及 `environmentConnect`，已连接时是重试按钮。桌面端两种页面都有 `sshEdit`。网页界面与手机端应用用各自的文字说同样的内容，密钥和终端指电脑上的。
- 没有这类页面说明原因时连接失败（例如连接的不是正在显示的主机，或从设置页发起），用 snackbar 告知（`environmentConnectFailed`，附几个字的失败原因 `sshShort…`）。

## vfox 不可用

定位 vfox 时各页（设置除外）显示加载指示器与 `vfoxCheckingTitle`。找不到可执行文件
显示 `vfoxMissingTitle`（网页界面另有 `vfoxMissingBody`），四个动作：`installVfox`（[安装器](#安装-vfox)）、
选择可执行文件（`vfoxLocate`）、重试、打开安装指南（<https://vfox.dev/guides/quick-start.html>）。
可执行文件报不出版本显示 `vfoxBrokenTitle` / `vfoxBrokenBody`，动作相同。
设置页始终可达。以上是电脑本身的 vfox；其他环境显示[各自的状态](#运行环境)，低于 1.1.1 的 vfox 只读。

只读时，改动 vfox 的控件不出现或禁用：菜单只留只读项（版本的各个路径），“添加版本”变为 `sdkBrowseVersions`，配置的开关和菜单
禁用；插件的别名只在电脑列出时显示（过旧的 vfox 它拒绝列出）。

网页界面不能选择电脑上的文件，也不修改 vfox 的路径（电脑会拒绝，`changeOnComputer`）；它用此状态代替除设置与任务列表之外的页面，
带其中三个动作：`installVfox`、重试与安装指南。`vfoxMissingBody` 说明请安装 vfox，或在电脑上的 vfox+ 设置中指定它的位置；
vfox 无法运行时显示 `vfoxBrokenTitle`、错误与 `vfoxPathOnComputer`。它的重试让电脑
[重新查找运行环境](remote-protocol.md#运行环境)，从而重新检查 vfox。电脑上的 vfox+ 较旧、不能安装 vfox 时，
页面保持原样，总览的刷新按钮让电脑重新检查 vfox。

手机端应用在总览、项目与工具链处显示电脑的状态页（任务照常），带 `installVfox`、让电脑重新查找运行环境的 `retry` 与安装
指南。它的说明 `phoneVfoxMissingBody`，以及其他环境没有 vfox 时的 `phoneEnvironmentNoVfoxBody`，都说 vfox 的路径在电脑上的
vfox+ 设置中填写，手机不修改它。它只向可用的 vfox 询问健康状况与插件找到的安装，只向能运行的 vfox 询问别名；vfox 无法运行时，`doctorCheck` 与
总览的刷新按钮询问一次健康状况，让电脑重新检查。

### 安装 vfox

`installVfox`（vfox 过旧时为 `installVfoxUpdate`）打开关于[安装最新版本](vfox-cli-contract.md#安装-vfox)的对话框
（`installVfoxTitle` / `installVfoxUpdateTitle`）：

- 查找版本时：`installVfoxLooking` 配加载指示器；
- 之后说明装什么、装到哪里（`installVfoxPlan`，适用时加 `installVfoxReplaces`、`installVfoxInsteadOf`），
  `installVfoxOrTerminal` 下是安装 vfox 的其他[方式](vfox-cli-contract.md#安装-vfox)（桌面端里，这些、版本框与 `installVfoxRelease` 折叠在
  `installVfoxDetails` 下，点它展开，箭头转动；它之前是安装计划与执行它的按钮），每种有名称（vfox 的安装脚本用
  `installVfoxScript`，包管理器用它的名称，仓库不签名的加 `installVfoxUnsigned`）、说明（脚本：`installVfoxNoteScript`，
  更新镜像提供它时再加 `installVfoxNoteMirror`；脚本因更新镜像不是 `https://` 地址而不经由它时，在其下单独一行
  `installVfoxNoteMirrorLeftOut`）与复制按钮：先是 `installVfoxNoAdministrator` 与不需要管理员的方式，
  然后是带箭头的文字按钮 `installVfoxMore`，它展开需要管理员的方式，起初折叠，没有这类方式时不出现；
  `installVfoxRelease`，操作为 `actionCancel` 与 `installVfoxConfirm`。每种方式名称前有图标（安装脚本用 `terminal`，所有用户的脚本用
  `otherDevices`，包管理器用 `install`）；方式上方的带箭头文字按钮 `installVfoxAdvanced` 以与其他折叠部分相同的动效展开
  字段 `installVfoxVersion`（图标 `versions`，提示 `installVfoxVersionHint`），人在其中输入要安装的版本，留空则装最新版，
  输入的不可能是版本时说 `installVfoxVersionInvalid`。手机端应用与网页界面有同样的部分；
- `installVfoxDownloading` 配波浪进度条与百分比，然后 `installVfoxWriting` 配不确定进度条；`actionClose` 后继续进行；
- 完成时 `installVfoxDone`，在本机上还有 `installVfoxActivate` 与 `installVfoxTerminals`（打开总览的[终端](#终端)）；
- 失败以错误色显示原因，带命令与 `actionRetry`。

网页界面在电脑表明能安装 vfox 后才提供安装器（`HEAD /api/vfox/installer`，旧版本 vfox+ 回答 404）；电脑之外的
环境须在运行且进入过。它的 `installVfoxActivate` 说的是电脑上的终端（网页并不运行在电脑上）；它不知道所选的可执行
文件，因此没有 `installVfoxInsteadOf`。对话框在窄窗口中是底部面板，命令滚动时操作按钮保持可见。旧版本 vfox+ 的电脑不给
方式的名称，也不说哪些需要管理员，所以网页界面把它发来的命令只列在 `installVfoxOrTerminal` 下，不带 `installVfoxNoAdministrator`。

手机端应用与网页界面一样在电脑能安装时提供安装器：vfox 缺失时，或电脑上、进入过的环境里 vfox 无法运行时；vfox 过旧时在
环境条下方带 `installVfoxUpdate`。对话框每次打开都重新读取安装状态；失败且没有计划、或装完的 vfox 又失效时让电脑重新查找
一次；关闭后安装继续进行。它按电脑的设置显示 `installVfoxInsteadOf`，在手机浏览器里打开 `installVfoxRelease`，
`installVfoxActivate` 说的是电脑的终端，`installVfoxTerminals` 打开总览并滚动到终端。

## 总览

页面的各组就是它的分区，每个分区有[分区标题](design-system.md#字体)，比分组的标题大，引导视线沿页面往下走。

- 页眉：`navOverview`、`homeSubtitle`（`vfox <版本>`）与可执行文件路径，刷新按钮重新列出插件并再次询问各项目。
- `overviewActivity`（有带图画的任务在排队或运行，或本次启动后结束过、尚未清除已完成的任务时）：所有环境的工作的
  [画面](design-system.md#各功能的图画)，由它所展示的任务种类决定，没有人选择（页眉有 `tasksAll`，没有动画的选择），
  点击打开[任务列表](#任务)；它下面一排筹码写出所展示
  安装的各阶段（解析、带百分比的下载、校验、解包、已安装，标出已完成、进行中、失败或取消的那个；其他种类的任务没有阶段，
  也没有筹码）；运行中的任务与前两个
  排队任务按[任务列表](#任务)的行与顺序显示，其余排队的合为 `tasksMoreQueued` 一行（它的数在变化时滚动），点击打开列表（只多一个时直接
  列出），页眉带 `tasksAll`。没有任务有图画时不画图，只有任务的行。
- `overviewAttention`（待处理），一眼就能把出问题的与其余的分开（[有多严重](design-system.md#颜色)）：出错的那一行用错误
  配色，头像上有对应严重程度的徽标（错误的圆形、警告的三角、提示的信息图标），出问题或需留意的标题用强调字重。它列出未读的[通知](#通知)，
  也只列未读的（标为已读的与已解决的在通知页里）：最严重的五条，先错误、再警告、再提示，同一严重程度内先项目，再系统里的 SDK，
  再按 vfox 顺序（即按插件与版本）的检查结果。这个分区里的第一个操作是页面的填充按钮，其余是 tonal 按钮：
  - 每个缺版本的[项目](#项目)一项，错误配色，方块标记上带错误徽标：`overviewMissing`、缺少的版本（`golang 1.27.0, nodejs 22`；
    超过四个时写前三个与余数 `+17`），安装能补上其中一些时带 `overviewInstall`（补齐），对第一个这样的项目它就是这一分区的填充按钮。
    点击打开该项目；
  - 全局版本未安装时（`InstalledSdk.Missing`）：`noticeMissingTitle` / `noticeMissingBody`，带“安装”，点按打开插件；
  - 有 vfox 可以链接的[系统里的 SDK](#系统里的-sdk) 时：带数量的 `systemOverview` 与打开其页面的 `systemView`；
  - vfox 与已安装 SDK 的健康状况，来自 `vfox doctor --json`（见 [CLI 契约](vfox-cli-contract.md#健康别名与链接版本)）：
    vfox 未被要求忽略的每条结果各一项。第一次自动询问，任务结束时、点击页眉按钮时，以及桌面端窗口重新获得焦点且报告超过一分钟时再问。
    一项显示插件头像（与插件无关的用 `health` 图标，上面带严重程度的徽标）、用应用语言写的简短说明（`findingTitle…`，带 `<插件>@<版本>`；
    应用不认识的检查项显示 vfox 的消息）、vfox 的第一条建议（桌面端与网页端显示其开头的一行，读屏会同时读出严重程度；没有时是用文字写出的严重程度：`findingSeverityError`、
    `findingSeverityWarning`、`findingSeverityNotice`），项尾是应用能做的事（见[健康结果](#健康结果)），在它前面的各行都没有按钮时它是这一分区的填充按钮，
    否则是 tonal 按钮。点击显示详情。vfox 关于发问进程本身的结果
    （它的 shell 未激活）不列在其中（下面的[终端](#终端)说明哪里激活了 vfox）。

  每一项的末尾都是图标按钮 `noticesMarkRead`（图标 `markRead`，给辅助技术的名称是写明所指通知的 `noticesMarkReadNamed`），把该通知标为已读：这一项立刻
  离开这一分区，并有一条带 `actionUndo` 的提示条说 `noticesMarkedRead`，撤销就让它重新变为未读。事先不问。页眉除了 `doctorCheck` 按钮外，
  有两条或更多未读时还有图标按钮 `noticesMarkAllRead`（图标 `markAllRead`），一次把所有未读的标为已读，只出一条提示条（`noticesMarkedRead` 带个数），
  以及文字按钮 `noticesAll`，它打开[通知页](#通知)。未读超过五条时，下面的按钮 `noticesShowAll` 列出全部，`findingsShowFewer` 收回前五条；
  换一个运行环境后只列前五条。
  没有未读通知时是一项说明原因的内容：`noticesNothing`，或在标为已读的通知仍需处理时说 `noticesNothingNew`，并带 `doctorCheck`。
  有两项不是通知：第一次询问 vfox 的健康状况时，带进度指示的 `doctorCheck`；询问失败时，其消息与 `doctorCheck`。桌面端在通知的来源还没说之前，
  不说没有需要处理的事项：这一项显示 `loading`；某个来源读不到时显示 `noticesLoadError`、其消息与 `actionRetry`。

  [只读](#运行环境)的 vfox 没有健康检查：这一组只在有项目缺版本时出现。
- `overviewInUse`（在用版本）：在用内容画成环境的[地图](design-system.md#图画)或列成列表，页眉在两者间切换
  （`viewMap` 与 `viewList`，记为设置 `overviewList`；网页界面的选择记在浏览器里，手机端应用的记在手机上）。点击地图打开节点所代表的东西：项目；全局版本打开工具链；版本或
  插件打开该插件；缺失的打开第一个缺它的项目。[拥挤的地图](design-system.md#图画)把版本并入各自的插件。列表是有使用中版本的插件（头像、版本），点击在工具链中打开（没有时显示
  `homeActiveEmpty`）；随后是每个有 `.vfox.toml` 的项目：[方块标记](#项目)与各工具的版本，缺失的排在前面并带 `✕`（超过四个工具时写前三个
  与余数），点击打开该项目。没有可画
  的内容时只显示列表，不提供切换。
- 本机的[终端](#终端)（`shellsTitle`）。
- `overviewRecent`（没有排队或运行中的任务时）：最近完成的三个任务，带 `tasksAll`。

页面上没有列表里数量的统计，也没有通往导航已能到达的页面的快捷入口。它唯一的数字是总览目的地上的角标：有多少条[通知](#通知)未读
（`noticesBadgeName`，至多 99），在别的页面上也能看出有事需要处理。辅助技术在目的地名称之后读出它，作为该目的地的描述。角标弹出、弹回，它的数字会滚动，
选中的目的地的图标会弹一下（[怎么动](design-system.md#系统页导航与命令面板的动效)）。

页面触碰即醒（[怎么动](design-system.md#总览与通知页)）：各部分在页面显示时依次进入，被标为已读的通知收起离开、后面的行跟上，*在用版本*切换到的视图上升到自己的位置，
刷新按钮的图标在页面加载时转动、并正立着停下，没有事需要处理时标题旁的标记（8 道光芒的形状上的对勾；手机端应用里在它那一行上）在被触碰时呼吸。它没有用文字说页面没说过的话，
所以文字普查没有新增任何东西。

### 终端

当前运行环境的终端，即应用[找到](vfox-cli-contract.md#查找-shell)的结果，默认终端排在最前，分段列表，页眉带刷新按钮：总览
第一次显示时查找，在用的 vfox 或 WSL 发行版变化后再查，桌面端窗口获得焦点且列表超过一分钟时也再查。每个终端显示按名称生成
的头像、名称与版本（cmd 为 `shellCommandPrompt`，发行版为 `<发行版> (WSL)`），以及 vfox 是否激活：`shellStateActive`、
`shellStateInactive`、`shellStateNotNeeded`、`shellStateUnknown`、`shellStateNotRunning` 或 `shellStateWsl`；默认终端
标 `shellDefault`，有东西让激活无法生效的标 `shellNeedsStep`。

- 项尾：已激活时是填充标记（`current`），应用能激活时是 `shellActivate`，然后是展开按钮（`shellDetails`）。
- 展开后显示程序路径、激活 vfox 的文件（`shellActivatedIn`），或[激活方法](vfox-cli-contract.md#激活-shell)的说明与带复制
  按钮的命令（启动文件里的一行用 `homeShellBody`，Nushell 用 `homeShellOnce`，Clink 用 `homeShellScript` 与
  `homeShellGetScript`），以及提示（`shellNote…`）与各自可复制的命令。这个命令就是应用写入的那一行：vfox 所在文件夹不在任何 `PATH` 里时，它按
  完整路径调用 vfox；按名字调用它的那一行会让 shell 无法处于激活状态（`shellNoteNotOnPath`，带按路径调用它的那一行）。
- `shellActivate` 先询问（`shellActivateTitle`；`shellActivateFile` 写明要改的文件，只需运行一次的命令用
  `shellActivateOnce`），然后[写入激活](vfox-cli-contract.md#按需激活)，并说明新窗口是否用上所选版本
  （`shellActivated`）、是否仍被某项阻止（`shellActivatedBlocked`，保持展开），或为什么失败（`shellActivateFailed`）。
- WSL 发行版打开它的[运行环境](#运行环境)，那里的总览列出它自己的终端。

终端之后（没有终端时代以 `shellsNone`）是 vfox 支持而该环境缺少的终端（见
[未安装的 Shell](vfox-cli-contract.md#未安装的-shell)），单独一个分段列表，默认收起：一项，九边饼干形上的下载图标、
`shellsMore` 与它们的名称。点按后在它下面展开，箭头按快速空间弹簧转动，列表按默认空间弹簧长出，再点收起。每项显示按名称生成的头像和名称，下面是应知道的事（Git Bash 为 `shellOfferGitBash`，Clink 为 `shellOfferClink`，
以及提示 `shellNoteMinimumVersion`、`shellNoteCommunityPackage` 或 `shellNoteMicrosoftRepository`），项尾是打开官方页面的
`shellDownload`，下面是每条安装命令与复制按钮。环境什么都不缺时这部分不显示。

网页界面与手机端应用用同样的文字列出同样的终端，但没有 `shellActivate`：它们复制命令，`shellDownload` 在显示它们的设备上打开
页面（网页界面只接受 `http` 或 `https` 地址）。电脑上的 vfox+ 不提供缺少的终端时，这部分不显示。电脑上的 vfox+ 不列出终端时，
手机端应用显示[总览](remote-protocol.md#总览)里激活方式的卡片。

### 健康结果

应用能为一项结果做什么，各界面一致（[`vfox.DoctorFinding.Action`](vfox-cli-contract.md#健康别名与链接版本)）：已安装版本
变化或缺命令时 `versionReinstall`，没有记录时 `doctorAdopt`，链接目录消失时 `findingUnlink`，安装未完成时
`overviewInstall`，缺插件时 `systemAddPlugin`，别名失效时 `findingUnsetAlias`，其余（包括变化了的链接版本）什么也不做。会
删除版本的操作先询问：重装（`findingReinstallTitle`、`findingReinstallBody`：vfox 先删掉旧副本，下载失败会让版本消失）。
取消链接指向的是一个不存在的目录，没有什么值得用一个问题去护着，直接做；删除别名也直接做，桌面端带*撤销*。

结果详情是标题为 `<插件>@<版本>`、图标 `health` 的对话框：vfox 的消息，版本变化时的 `findingChanges`（每个事实原来与现在
的值，如 Flutter 检出的提交：`findingChange`），以及带建议和可复制命令的 `findingHints`；应用能做的操作按钮在
`actionClose` 旁边。

健康结果可以在详情（`findingIgnore`，带 `findingIgnoreHelp`）和列表行（图标 `ignoreFinding`）忽略：立即生效，只针对这个插件的
这个版本，提示条可撤销（从别处取消忽略后该提示条随即消失）。新通知下方和通知页底部按数量折叠“已忽略”的结果，每项有
`findingStopIgnoring`；vfox 的 `diagnostics.ignore` 里的写 `configListReadOnly`。

## 系统里的 SDK

环境里 vfox 安装的版本之外的 SDK，按 SDK 汇总：每个已添加插件找到的安装（`vfox link --detect`，不链接任何东西）、其他
工具装在[档案](profiles.md#安装位置)所列位置的安装，以及未添加插件的命令（见
[CLI 契约](vfox-cli-contract.md#机器上的-sdk)）。页面 `systemTitle` / `systemSubtitle` 由总览的 `systemView` 与工具链页眉的
`detect` 图标打开，带返回工具链的按钮和刷新按钮（查找时是加载指示器）。同时只有少数插件在查找；页面说明哪些在查
（`systemScanning…`），查完一个显示一个。

- 安装有两个及以上来源时，用筛选标签只看一个来源：`systemAllSources`，然后按数量从多到少列出每个来源及其数量；来源
  以自己的名称显示（`nvm`、`SDKMAN!`、`apt` 等），`sourceSystem`、`sourceManual`、`sourceInstaller` 与 `sourcePlugin`
  （只有插件发现的）按界面语言显示。超过六个来源时显示前五个（和选中的那个），`systemMoreSources` /
  `systemFewerSources` 展开或收起其余。
- `systemFound`，带对所显示内容的 `systemSelectAll` / `systemSelectNone`（被筛选隐藏的仍保持选中）；显示了共用目录里的
  安装时，`systemSharedNote` 说明一次为什么这类目录不链接。
- 每个有安装的 SDK 一组，标题是插件名，未添加时带 `systemNotAdded`，并按情况带 `systemAddAndLinkAll`（未添加且有两个
  及以上可链接）、`systemAddPlugin`（未添加且没有可链接的）或 `systemLinkAll`（已添加且有两个及以上可链接）。窄页面上
  标题的按钮换到标题下方。`systemLinkAll` 与 `systemLinkSelected` 一样先询问；其他按钮直接执行。
- 每个安装：插件与版本（读不出版本时为 `systemUnknownVersion`）、目录、来源与插件说明。可链接的带 `detectLink`
  （已添加，排队 `vfox link`）或 `systemAddAndLink`（未添加，先添加插件再链接，提示条显示 `systemAdding`）；点击选中
  （头像变成勾号）。所在目录还装着其他程序的标有 `systemSharedFolder`，不链接：插件已添加时，`systemInstallWithVfox`
  打开该插件可下载的版本并搜索这个版本。
- 选中安装时，页面底部、任务条上方的浮动工具栏提供 `systemSelectNone` 与 `systemLinkSelected`；后者询问
  （`systemLinkTitle`，列出清单，需要先添加的插件用 `systemAddsPlugins` 说明）后链接。vfox 用不了的名称（已安装版本、
  已链接版本、别名）：单个链接时打开[链接对话框](#选择与名称)，带原因（`linkProblem…`）、目录和另一个名称
  `<版本>-<来源>`；批量时桌面端自动改用下一个这样的名称，网页端说明哪些被拒绝及原因，手机端逐个询问。
- 链接还在进行时，人可能切换到别的运行环境（手机端 App 还可能换一台电脑）。桌面端在选择它们的环境里把剩下的做完。网页界面与手机端
  App 剩下的不再发送（两个环境都不发），用一条 snackbar 说明此前做了什么、哪些被拒绝，以及剩下的没有执行，并带上选择它们的环境名称。
  三端都一样：名称在那个环境已不再显示之后才被拒绝时，不在当前页面打开链接对话框，只说明原因并带上该环境名称。
- 手机端按组显示，满 50 个安装后用 `showMore` 展开；工具栏放不下文字时，`systemSelectNone` 改为 `close` 图标。
- vfox 安装的版本之外什么也没有时 `systemNothing` 配 `systemWhere`，没有插件时带 `navAddPlugin`。
- `systemSuggestions`：命令在 PATH 上、又没有发现任何安装的未添加插件，带命令（`systemSuggestion`）与
  `systemAddPlugin`。
- `systemFailed`：查找失败的插件及原因、`systemLinkFolder` 与重试；`systemUnsupported`：不能查找的插件与 `systemLinkFolder`。
- `systemSkipped`：vfox 略过的安装及原因（`systemSkippedInstalled`、`systemSkippedLinked`、`systemSkippedAlias` 或
  vfox 的原话）。

只读的 vfox 不会被询问。对运行旧版 vfox+、没有按 SDK 列出安装的电脑，网页端与手机端显示它的插件找到的内容和可添加的
插件。

页面触碰即醒（[怎么动](design-system.md#系统页导航与命令面板的动效)）：各块在页面显示时依次进入（桌面上只在图形处理器绘制窗口时），页面显示之后才列出的 SDK 立刻就位。
它不说页面原来没说的字，所以普查不会多数任何东西。

## 项目

项目是一个文件夹，它的 `.vfox.toml`（或 `vfox.toml`，或 `.tool-versions`、`.nvmrc` 等版本文件）指定了 vfox 在其中生效的版本。一个运行环境的项目是：应用连接过开发容器后它的项目
文件夹，然后是用户添加的文件夹（按[运行环境](environments.md)保存在设置里）。项目要求什么、缺什么，以 vfox 在该文件夹里的
回答为准（见 [CLI 契约](vfox-cli-contract.md#项目)）；第一次显示项目时询问，该环境的任务结束时再问一次。

列表-详情布局，与[工具链](#工具链)一样从 840 dp 起并排，更窄时一次一个窗格，详情带返回按钮。

- **列表**：页眉 `navProjects` 带 `projectsAdd`；每个项目一项：它的方块标记（名称前两个词的首字母，圆角方块，
  取头像的一组颜色，让项目彼此区分）与名称；名称之后是所在分组的标签（分组的名称，与网页界面相同，项目加入或离开分组时在弹簧上伸入或收起，
  不在分组里的项目没有此标签），名称旁还有一个标记，写缺的版本数，或表示出错；路径是该行的提示，
  状态（`projectsMissing`、`projectsTools`、`projectsNoFile`、`projectsChecking` 或错误信息）读给辅助技术听，并写在项目页上。
  需要看一眼的项目在前；什么都不缺的项目，在还有别的要看且搜索为空时，折叠在一行（`projectsReady`）下。项目有四个起，列表带搜索
  （`projectsSearchHint`，匹配名称与路径）。开发容器的项目在详情里带 `projectsContainerTag` 标记。列表下方是 `projectsSuggestions`：电脑创建的开发容器（对发行版则是它的 Docker 创建的）
  中尚未列出的项目文件夹，各带 `projectsAddSuggestion`。容器没有建议。
- **空**：花形上的 `projectsEmptyTitle`（手机端另有 `projectsEmptyBody`）配 `projectsAdd`，下方是建议。
- **详情**：方块标记、名称、路径（可选中、等宽）、刷新按钮；手动添加的项目有菜单 `projectsRemove`（文件保留），点它不问：提示条说 `projectsRemoved` 并带 `actionUndo`，撤销就把项目放回来（电脑把它记十分钟，所以
  手机和网页界面也能撤销）。电脑无法保存设置时项目仍已移除，网页界面照样提供撤销；撤销后照样打开项目，并说明为何没能保存。它能同时显示
  多条提示条，所以另有项目同名时，用文件夹路径称呼要移除的项目。安装能补上
  缺失时，填充按钮 `projectsInstallMissing` 为每个这样的工具排队 `vfox install --yes <插件>@<版本>`；缺的插件 vfox 会自己添加。
  不可交给 vfox 的工具（如版本是路径，见 [CLI 契约](vfox-cli-contract.md#进程)）从不安装：该项显示
  `projectsRefusedPath` 或 `projectsRefusedName`，不提供任何可运行的操作，`projectsInstallMissing` 与总览也不计入它。
  然后是工具的分段列表：头像、`<插件> <版本>`，以及 `projectsUses`（桌面端没有，行尾的标记已经说了）、`projectsNotInstalled`、`projectsPluginMissing` 或
  `projectsCandidates`（部分版本号或别名对应的已安装版本，以 `listSeparator` 相连）。项尾：一切正常时是填充的标记
  `succeeded`，有任务时显示它的进度（波浪进度条，下面是与任务条同样的 `taskStatusQueued`、`taskDownloading` 或
  `taskRunning`，以及图标按钮 `actionCancel`），带图标 `install` 的 `projectsInstall`，或使用候选版本、带图标 `check` 的
  `projectsUse`（多个候选时为拆分按钮，其菜单名为 `projectsMoreVersions`），在该文件夹中排队
  `vfox use --project <插件>@<版本>`。一项的任务是安装文件所要求的那个版本，或在本文件夹中让插件使用或停用版本的任务；
  插件的其他任务不在这里显示。插件已添加的项点击后在工具链中打开，没有显示任务时项尾还有菜单（`projectsToolActions`），
  其中的 `projectsRemoveTool` 在该文件夹中排队 `vfox unuse --project <插件>`：vfox 把这个工具从 `.vfox.toml` 里删掉。
  桌面端与手机端用同一个函数画这些项（`pages.ToolList`），用网页端的词；窗格窄得放不下两者时，桌面端把项提供的操作放到文字下方。列表下的 `projectsAddTool` 打开对话框（`projectsAddToolTitle`），选一个已安装插件及其一个版本，
  排队在项目中使用。缺失的版本写明实际使用哪个（`projectToolFallback`）。由版本文件要求的版本写 `projectToolLegacy`，没有“从项目移除”；只有版本
  文件、没有项目文件的目录照样列出其工具并计缺失，也列在 `overviewInUse`。路径单行显示、中间省略，旁边可复制。移除版本已安装的
  工具不问，带“撤销”；版本未安装的先问。
  项目文件和版本文件都没有时：`projectsNoFileTitle` 配 `projectsAddTool`。读不了的文件夹：
  `projectsError`、原因与重试。
- **添加项目**（`projectsAddTitle`）：字段 `projectsPath`，填该环境中文件夹的完整路径（`projectsPathAbsolute`、
  `useProjectInvalid`），环境能弹出选择器时带浏览按钮，另为每个建议提供一个筛选 Chip。网页界面与手机端应用只能添加建议的
  文件夹。刚添加的项目把键盘放在详情里的第一个按钮上，因为添加它的控件可能已随“没有项目”页面一起消失。
- **动效**：页面触碰即醒（[怎么动](design-system.md#项目的动效)）。列表显示时行一个接一个进来；项目的方块标记在指针、手指或键盘在它上面时呼吸、从行里浮起，
  行被按下时转动；缺工具的项目的方块标记在它的行显示时抖一次；被添加的项目从添加它的按钮落进列表，被移除的项目收起，带 `actionUndo` 的提示条随之进来；
  “已就绪”项目的那一行（桌面）与分组的列表在弹簧上打开与关闭，在网页界面里，工具的版本变化时滚动。尾巴（桌面 2 s，手机端应用 3 s，网页界面 8 s）过去之后什么都不动、
  也不要帧，减弱动态时每一行都是它终了的样子。它没有给任何屏幕添词。

## 工具链

列表-详情布局。页宽 ≥ 840 dp 时列表（360 dp）与详情并排。详情窗格从不为空：没选插件时显示
第一个有使用中版本的插件，没有就显示第一个插件（页面只是显示它，并不把它当作选中项），切换选中
fade through。完全没有插件时列表（此时是 `sdksEmptyTitle` 与它的动作）占满整页。并排时列表与详情
各自滚动：改选另一项时列表停在原处，详情从顶部开始（网页界面在字号更大时加宽列表，最多占页面的五分之二）。
窄页列表与详情沿横向 shared axis 互换，详情有返回按钮。

### 列表

- 页眉 `navToolchain`，带刷新按钮、*更新全部插件*（`pluginsUpdateAll`，运行时是加载指示器）、打开
  [系统里的 SDK](#系统里的-sdk) 的图标按钮 `systemTitle`（图标 `detect`）与打开[插件仓库](#插件仓库)的 `navAddPlugin`，以及按
  名过滤的搜索栏（`sdksSearchHint`）。
- 已安装插件分段列表：头像、名称、当前版本（`sdksCurrent`，没有时是一条短横线）。选中项高亮。
- 全局版本未安装的插件带警告色标签标出该版本（`missingVersion`）。
- 空：`sdksEmptyTitle` 配 `navAddPlugin`。

### 详情

- 页眉：72 dp 头像、名称与当前版本标签（插件版本 `sdkPluginVersion` 是选项页的第一行）。
  动作：更新插件（`sdkUpdatePlugin`，运行时变加载指示器）与菜单
  `actionOpenHomepage`、`sdkRemovePlugin`。窄面板动作移至头像上行。
- 主操作是填充的拆分按钮 `toolchainAddVersion`：按下显示[可下载的版本](#下载版本)，菜单里有 `toolchainDownload`、
  `toolchainLinkExisting`（[链接已装版本](#链接已装版本)）与 `availableInstallByName`
  （[按名称安装对话框](#选择与名称)）。
- 有[配置档案](architecture.md#插件配置档案)的插件，连接按钮组在 `sdkTabVersions` 与 `sdkTabOptions`
  （图标 `options`）间切换。页签淡入淡出切换。

全局版本未安装时，版本列表上方显示 `versionMissingGlobal` 和“安装”；有任务正在安装该版本（包括“安装并使用”）时，按钮换成加载指示。

**版本**列出已安装版本，新版在前，各带说明用途的标签：当前版本的 `versionGlobal`、每个使用它的项目的
`versionInProject`、`versionLinked`（第二行以它指向的文件夹结尾）、`versionCopyOf`，以及每个别名的 `@<别名>`。健康检查认为有
问题的版本带 `warning` 图标的标签：变化了的用 `driftTag`，其余用严重程度；它的菜单第一项是 `findingDetails`，显示该
[结果](#健康结果)。vfox 可运行时，页面展示某个插件的版本且健康检查的报告已过期，就会自己去请求这份报告，
不论此前访问过哪个页面：直接通过地址打开该页面，标签同样会显示。

- 当前版本有填充 `current` 图标与强调标签，其它行没有图标；菜单提供
  `versionUseInProject`、`versionUnuse`、`versionCopyPath`、`versionReinstall`
  （`vfox install --reinstall`）、`aliasSet`（[别名对话框](#选择与名称)）与 `versionUninstall`。
- 其它版本为分割按钮：`versionUse` 设全局默认；菜单提供 `versionUseGlobally` 与
  `versionUseInProject`。溢出菜单提供 `versionCopyPath`、`versionReinstall`、`aliasSet` 与
  `versionUninstall`。`versionCopyPath` 把 vfox 所说的该版本所在目录放进剪贴板（`vfox info <插件>@<版本>`；网页界面向电脑
  请求它，见[协议](remote-protocol.md#sdk-详情)），`versionUnuse` 放弃全局版本（`vfox unuse --global`）。
- 版本有任务运行时动作变加载指示器。
- 空：`sdkInstalledEmpty` 配 `sdkBrowseVersions`。能查找本机已装版本的插件，先显示 `detectTitle`（见[链接已装版本](#链接已装版本)）。
- 有配置档案的插件，版本名称会被拆开，标题下第二行显示发行版（`Temurin`、`OpenJDK`）与
  类型（`JavaFX`、`x64`、`OpenHarmony`）。

插件“触碰即醒”，也不因此多说一个字（[插件的动效](design-system.md#插件的动效)）：列表里的插件、待下载的版本与插件库的卡片在列出时依次进入；版本与选项从它们的标签页所在的一侧进入；
成为全局版本的那个版本的*全局*标签与对勾被印上去；使用一个版本的按钮在按下时被填满；安装会显示它的进度，结束时的对勾在进度原来的位置被印上去；*添加版本*的菜单从它的箭头里打开。
系统要求减少动态效果时这些都不动，变化立即就位。

#### 下载版本

这个视图替换页签，上方是返回版本列表的按钮（`sdkVersions`）与标题 `toolchainDownloadTitle`。首次打开跑 `vfox search`。
第一行放：

- **搜索按钮** `availableChoiceButton`（“发行版：Temurin”；选择项的标签来自档案，图标 `registry`）。
  档案里有这样的搜索时（`java`），它会打开[选择对话框](#选择与名称)来决定搜索列出什么；所选值成为
  `vfox search` 的参数，按插件保存在设置里（`searches`），所以重启后仍在，网页界面里也一样，之前选择的列表立即消失；
- 网页界面与手机端里还有 `availableInstallByName`，打开[按名称安装对话框](#选择与名称)，用于列表里没有的版本。
  桌面应用把它放在 `toolchainAddVersion` 的菜单里；没有版本可显示（搜索没有匹配，或插件一个也没列出）且输入过名称时，
  那条消息下的 `availableInstallNamed` 按原样安装该名称。

列表加载中或失败时这一行仍在，方便改选。随后是：

- 过滤框（`availableSearchHint`，匹配版本与备注）、连接按钮组
  `availableFilterAll` / `availableFilterTagged`（有备注如 LTS）/
  `availableFilterInstalled`。
- **筛选 Chip**：档案里每个维度只要有一个已列出的版本具有其值，就占一行，行首是维度标签
  （`Support`：LTS、JavaFX；`Channel`：stable、beta、dev、OpenHarmony；`Architecture`：x64、arm64），
  有 Chip 开启时显示 `availableClearFilters`。Chip 是 Material 3 的筛选 Chip
  （见[设计系统](design-system.md#组件)）：同一维度内的值是“或”，维度之间、过滤框与按钮组互相收窄。
- 一行说列表里显示了多少个版本（`availableCount`），三端都有：收窄时数字滚动，没有匹配时说 `0 versions`，辅助技术把它当作状态读出。
  插件一个版本也没列出时没有这一行和筛选条，说的是 `availableNone`（网页界面是 `noVersionsListed`），而不是没有匹配。
- 懒加载分段列表。每版备注成标签，附带工具（`npm 11.19.1`）；搜索列出多个发行版时，还有一个
  发行版标签。尾动作是一个拆分按钮：`versionInstall`，菜单里是 `versionInstallUse`（`vfox install --use`：
  装好后把该版本设为全局默认）；已安装为禁用 `versionInstalled`；安装中为波浪进度配
  `taskDownloading` 与取消按钮。

#### 链接已装版本

机器上已有的 SDK 可以链接进来，不必下载。能查找这类安装的插件（插件文件没有表明它不能；见
[插件配置档案](profiles.md#档案从哪里来)），向 vfox 查询但不链接任何东西（`vfox link --detect <插件>`，见
[CLI 契约](vfox-cli-contract.md#机器上的-sdk)）：查找时显示 `detectLoading`，之后每个安装列出版本、路径与说明，并带 `detectLink`，
排队 `vfox link <插件>@<版本> <路径>`；没有时 `detectNone`，插件说自己不能查找时 `detectUnsupported`。

- 没有任何已安装版本的插件页面上，在 `detectTitle` 下，带刷新按钮，找不到时带 `detectChooseFolder`。
- `systemByOtherTools` 下列出其他工具安装、插件自己没有发现的安装（见[系统里的 SDK](#系统里的-sdk)），不能查找的插件
  也有；链接或用 vfox 安装该版本的方式同上。
- `toolchainLinkExisting` 打开的对话框 `linkExistingTitle` 里，末尾是 `detectChooseFolder`。

`detectChooseFolder`，以及不能查找安装的插件的 `toolchainLinkExisting`，打开[链接对话框](#选择与名称)。

**选项**按插件的档案用分段列表构建。这里放设置，以及没有控件能说明的内容；按钮或对话框已经说过的不再重复
（名称怎么写在“按名称安装”对话框里说明，简写是那里的 Chip）：

- `optionsVariables`：插件读取的每个环境变量一项（Java 与 Flutter 的 GitHub 镜像、Node.js 的下载镜像、
  Flutter 的存储镜像与 OpenHarmony 仓库、Node.js 的 C 库，后者带 `optionsVariableAdvanced` 标签），显示变量名、值（若是
  已检查过的镜像则带镜像名）或 `optionsVariableUnset`（默认），以及 `optionsVariableChange`，打开
  [变量对话框](#选择与名称)。开关类变量改为在行尾放开关；
- `optionsLegacy`：vfox 配置里的开关 `configLegacyEnable`，标题下以标签显示插件让 vfox 读取的版本文件
  （`.sdkmanrc`；`.node-version` 与 `.nvmrc`）；策略有影响时（Node.js）再加 `configLegacyStrategy`。
  不读版本文件的插件没有这一节，不受策略影响的插件没有策略的选项；
- `aliasTitle`：该插件的别名（`vfox alias list <插件>`），打开页签时加载，每个带目标与 `aliasUnset`，
  以及 `aliasSet`，打开[别名对话框](#选择与名称)，另有刷新按钮再问一次；没有别名的插件只有这个按钮；
- `optionsTips`（须知），档案里没有控件能说明的几行；
- `optionsDocs`：用应用的语言打开该插件文档的链接。

### 确认与对话框

不能撤回的事，以及会让电脑向他人敞开的事，要先问：移除插件、卸载或重装版本、批量链接系统 SDK、
撤销已配对的设备、允许其他设备、公网隧道、退出。能撤回的事什么也不问：直接做，告诉结果的消息条带有*撤销*（`actionUndo`），
把通知标为已读或未读、取消全局版本、删除别名、从项目移除版本已安装的工具、把项目从列表里移除（电脑会记住被移除的项目十分钟，
设备因此能把它放回去）、忽略健康结果、把配置恢复默认、清除已完成任务都是这样。移除版本未安装的工具（撤销放不回去）和恢复列表型
配置（`vfox config` 写不回去）要先问。卸载和移除插件的确认框列出正在用它的项目；“在项目中使用”在每个项目下写它现在用该插件的
哪个版本，并预选打开对话框时所在的项目。

桌面端的“在项目中使用”有文件夹输入框和浏览按钮，下面列出各项目的路径以及它现在用该插件的情况：点一个项目即填入输入框。起初
选中打开插件时所在的项目，否则在只有一个项目时选中它。

“撤销”只在操作写入的值仍然保持时才写回原值：这之后在电脑上或别的设备上改过，就什么都不写，并提示 `undoChangedSince`；读不到
当前值时同样不写，并说明（`undoUnchecked`）。卸载“撤销”要写回的版本、删除它的插件，也算这样的改动。这个操作之后提出的改动，读到之前也算改过：写同一目标（插件的全局版本、某个别名、项目要求的版本）的任务，
在排队、运行中和成功之后都算；正在保存的配置值也算。“原值”指这个操作实际拿走的值：操作时已有写同一目标的任务在排队或运行、且之后
成功的，是那个任务写入的值，即使页面当时还显示着更早的值。失败的操作撤销时不写任何东西；任务还没运行的操作，撤销任务排在它后面。

撤销在操作所在的环境里做完，不管此时显示的是哪个环境：它读取、核对和写入的都是那个环境。全局版本、别名、项目里的工具、配置项重置这四种撤销
没有写回时，提示写明是哪一项（`undoAbout`，配 `undoItemGlobal`、`undoItemAlias`、`undoItemProject` 或配置键本身）和原因（`undoChangedSince`、
`undoUnchecked`、`undoNothingToRestore` 或电脑拒绝时的说法），显示的是别的环境时以环境名开头，并停留到被关掉。手机一次只连一台电脑：进行中的撤销在手机改连别的电脑或断开后
不再写任何东西，并说明：这四种用 `undoUnchecked`，其余用 `errPlaceChanged`。

提供撤销或取消某个运行环境中所做操作的提示条，在桌面端、网页界面或手机端 App 切换到别的环境后仍然保留，按钮仍作用于操作所在的环境。
显示的是别的环境时，文字前加操作所在环境的名称（`<环境名>: <原文>`），读屏软件听到的也带名称；切回那个环境后名称消失。电脑只列出
自身的运行环境时（例如页面仍停在一个已不再列出的环境上）同样带名称。任务结束提示也照此办理：电脑有多个运行环境时，提示本身写明任务所在的
环境（`taskInEnvironment`）；任务结束时电脑只列出自身的，则在显示别的环境期间把名称加在文字前，那个环境是后来才列出的也一样。网页界面对
常驻的失败提示这样做，很快消失的成功提示只在出现时定名。不同环境的提示条互不取代，即使文字相同。撤销或取消在进行中和结束后说的话（`undoRunning`、`undoAbout`、`planUndoneNothing`、电脑拒绝时的原因）
同样带名称。不属于某一个环境的提示不带名称：清除已完成任务、导入备份的撤销和添加 SSH 主机。手机端 App 改连别的电脑或断开时，收走
原来那台电脑的撤销和取消提示条（它们已经发不出去了），以及说它的任务如何结束的提示条（它们的 *查看* 打开的会是别的电脑的任务）。
那台电脑上“未撤销”的说明仍然保留。此后它、其他仍在显示且关于那台电脑某个运行环境的提示，以及那台电脑之后才到的消息（例如仍在进行
的请求失败了，或为何没有再发给它），都以手机配对那台电脑时用的名称开头：电脑自身的运行环境和不属于任何环境的消息写
`<电脑名>: <原文>`，其他运行环境写 `<电脑名> · <环境名>: <原文>`。

关于某个运行环境的请求失败时，无论此刻看的是哪个环境都会说出来；显示的是别的环境时，文字前加发出请求的环境名称：桌面端与手机端 App
像撤销的话那样随切换实时变化，网页界面在显示错误时带上名称。不属于某一个环境的失败（例如设备、更新或电脑设置的失败）不带名称，手机端 App 那时已离开那台电脑的除外。
电脑不再列出的环境仍用它原来的名称称呼，不会变成 ID。

在分组里使用某个版本的撤销对每个项目都遵守这条规则（`state.UndoGroupUse`，桌面端和网页界面相同）：重新读各项目的文件，只把仍要求 vfox 为这次使用写下的
版本（指定 `22` 时写下的是 `22.21.0`）的项目放回到它原先要求的版本，既没有 `.vfox.toml` 也没有 `vfox.toml` 的项目原先要求的是它的 `.tool-versions` 写的版本；其余的保持原样并指明，一类是原先的版本没有读到的
（`undoUnknown`），一类是读到了但无法原样写回的，例如 `.vfox.toml` 或 `.tool-versions` 里只写一部分（`22`）、用别名或并未安装的版本（`undoUnwritable`，见[契约](vfox-cli-contract.md#项目)），一类是其后被改过的（`undoChangedProjects`），一类是造不出命令的，例如文件里原先写着 `22.*`（`planUndoSkipped`，附原因），各占一行，按此次序，各类只列前四个项目和还有多少个（`groupUndoMore`）。撤销在读项目时，原处显示 `undoRunning`。撤销排入了任务时，先打开任务页再显示提示，提示留在那里，直到被关掉。使用之后从列表移除的项目，桌面端照样读出并放回；网页界面说不出电脑没有列出的文件夹，因此保持原样，并说明它已从列表移除（`undoRemovedProjects`，排在其后被改过的项目之后）。撤销进行中窗口换到了别的环境时，撤销仍在原环境里做完：它的每次读取、任务和写入都针对原环境，读到的东西不显示在另一个环境的页面上，网页界面这时也不跳到任务页。

- 移除插件：`sdkRemoveTitle` / `sdkRemoveBody`（含将删除的版本数），危险确认
  `sdkRemoveConfirm`。
- 卸载：`versionUninstallTitle` 配 `versionUninstallBody`，当前版本用
  `versionUninstallCurrentBody`。
- 重装版本：`findingReinstallTitle` 配 `findingReinstallBody`，危险确认 `versionReinstall`。vfox 不拥有的链接版本不提供
  重装。
- 项目中使用：`useProjectTitle` / `useProjectBody`，目录框配浏览按钮；目录必须存在
  （`useProjectInvalid`）。浏览器无法指定电脑上的文件夹，所以网页界面改为列出项目（`useProjectList`），让用户选其一，
  再用 `useProjectConfirm` 确认（没有项目时显示 `useProjectNone`）；只有一个项目时它已被选中。

对话框按弹簧从打开它的控件长出（[界面表面](design-system.md#界面表面)）。有多步的对话框（预演计划：先字段、再预览；网页界面新建分组：先名字、再分组）在各步之间像 shared axis 那样
动（见[动效](design-system.md#动效)）：靠后的一步从末端滑入并淡入，往回的一步从起端滑入，对话框打开时的第一步不动，因为对话框本身
就位。对话框按弹簧走向新一步需要的大小（桌面与手机是宽度，那里预演计划的字段比它的预览宽；Web 是高度），它的按钮交叉淡入淡出，原来是立即更换：走掉那一步的
按钮淡出，来的那一步的按钮淡入（[插件的动效](design-system.md#插件的动效)）。要求减少动态效果时，一步立即就位，大小与按钮也一样。

发送用户在其中输入或选择的内容的对话框（按名称安装、链接、别名、插件来源或文件、变量的值、搜索所列内容的选择、项目的工具、
电脑建议的文件夹）会一直留着，直到电脑接受；请求进行时它的按钮处于等待状态，再按一次不会再发送。电脑拒绝时，在第一个文本框下说明原因
（回答带错误码时，用页面语言的措辞，见[错误](remote-protocol.md#错误)），对话框保留已输入的内容；对话框已关闭后才到来的拒绝用消息说明。
应用没有附带的值，会在对话框之上询问，无论怎么回答，对话框都留在询问之下。[手机端应用](#手机端应用)也是这样。

#### 选择与名称

- **选择**（`searchChoose…`）：标题为选择项的标签（`Distribution`）的对话框，含过滤框
  （`searchChooseHint`，匹配简称、全称、名称与厂商，两种语言都可）和按档案顺序排列的选择列表，
  常用的在前；每项显示名称、厂商与简称，当前项带对勾，vfox 不带参数时列出的那一项带 `searchChoiceDefault`。
  选中即关闭对话框并列出该项。
- **按名称安装**（`installName…`）：字段 `installNameField`，接受 `vfox install` 中 `<插件>@` 后面的部分
  ，字段下是该插件档案里的指南（名称怎么写）；有档案的插件还有 `installNameExamples`，每个简写一个筛选 Chip，点击
  填入字段，并显示当前所输简写的含义。空名称（`installNameRequired`）会被拒绝；含空白或 `@`、以短横线开头、
  或是路径（含 `/` 或 `\`，或就是 `.`、`..`）的名称也会被拒绝（`installNameInvalid`）。vfox 会把版本原样拼进它的
  文件夹路径，并在安装某个版本前先删除它的文件夹，所以路径永远不会交给它；手机和网页界面在询问电脑之前就拒绝。
  链接对话框与别名对话框对它们所接受的名称说法相同。开关 `installUseAfter`（默认关）加上 `--use`。确认后排队
  `vfox install --yes [--use] <插件>@<名称>` 并打开任务列表。折叠项 `installNameAsCopy` 填写副本名称（`copyNameLabel`），
  加上 `--as <名称>`；桌面端与手机上，展开后没填名称则什么也不安装，用 `copyNameRequired` 要求填写。
- **链接**（`linkPath…`）：vfox 列出该版本用的名称（`linkVersionField`，规则同版本名称）与放着 SDK 的目录
  （`linkPathField`，带浏览按钮，必填），以及开关 `linkForce`（默认关），让已链接的版本指向别处
  （`--force`）。确认后排队 `vfox link [--force] <插件>@<版本> <路径>` 并打开任务列表。
- **别名**（`aliasSet`）：别名（`aliasField`，空字段里是 `aliasHint`）与它指的版本（`linkVersionField`，初值是打开
  对话框那一行的版本，否则是当前版本）。两者都遵守版本名称的规则。确认后排队
  `vfox alias set <插件> <别名> <版本>`；`aliasUnset` 排队 `vfox alias unset <插件> <别名>`。
- **变量**（`variable…`）：变量的说明与名称；地址类变量有等宽字段 `variableAddress`（地址必须以 `http://`
  或 `https://` 开头，`variableInvalidAddress`），文本类变量有等宽字段 `variableValue`（单行，`variableInvalidText`）；
  `variablePresets` 下档案里的每个值一个 Chip，再加一个取消变量的 Chip `variableDefaultOption`。选择类变量（`musl`、
  `glibc`）只能取这些值（`variableInvalidChoice`）。值会写入设置里的额外环境变量，设置页也会显示。
- **确认取值**（`variableConfirm…`）：设置应用没有内置的值（来自插件自带档案、在线目录或用户文件）之前，弹出带
  `warning` 图标的对话框，显示 `KEY=value`（`variableConfirmBody`），提供 `variableConfirmAction` 与取消。用户手动
  输入的值是自己的选择，不再询问。

## 插件仓库

工具链的一个页面，由 `navAddPlugin` 打开；它的返回按钮，以及在导航里选择工具链，都回到已安装插件。

- 页眉：`pluginsTitle`；动作：刷新、`pluginsAddCustom`。
- 搜索栏（`pluginsSearchHint`，匹配名称与主页）与连接按钮组
  `pluginsFilterAll` / `pluginsFilterOfficial` / `pluginsFilterCommunity`。
- 响应式网格卡：头像、名称、官方 `verified` 图标（tooltip `pluginsOfficial`）、仓库路径（桌面端仅社区插件有，官方插件由标记说明）、
  打开主页按钮、`pluginsAdd`（桌面端是图标按钮，文字是它的提示）——已安装显示 `pluginsAdded`（桌面端是对勾），点击在工具链中打开该插件。网页界面里每列至少宽 15 rem，
  字号更大时一行放得下的卡片更少。
- `pluginsAddCustom` 要来源（URL 或 `.zip` / `.lua` 文件路径，文件选择器限类型，
  标签 `pluginsCustomFileType`）与可选别名。vfox 会搬走本地 `.lua` 文件，故应用传
  临时拷贝（见 [CLI 契约](vfox-cli-contract.md#已知问题)）。

## 任务条

页面下方的一条栏，说明正在运行什么，并打开[任务列表](#任务)；窄窗口里在导航条上方。除总览与任务列表（它们自己显示工作）外的
每个页面，在有任务运行或排队，或有未看过的失败时显示。第一个任务来时它长进页面，工作结束时折出页面；任务运行、失败与成功用的是同一张卡片，
所以它的各部件从一个状态动到下一个（[任务与任务条](design-system.md#任务与任务条)）。

- 任务运行时：标记（安装所处阶段的形状，在随下载填满的环里转）、最新运行任务的标题（电脑有多个运行环境时后接 ` · ` 与环境名）、`taskDownloading` 或
  `taskRunning`（排队时 `taskStatusQueued`），然后是其他运行中任务的 `tasksDockRunning` 与排队任务的
  `tasksDockQueued`，都以 ` · ` 相连，然后是图标按钮 `actionCancel` 与文字按钮 `taskView`，它们下方是安装的各个阶段（四个形状，
  vfox 每说到一个阶段就依次填上一个）与随进度走的波（电脑没说进度时它不带数值地动）。两个计数变化时会滚动，整行以全文为名。
- 没有排队或运行中的任务但有未看过的失败时：带感叹号的标记、带任务标题的 `taskFailed`、最多两行 vfox 消息（vfox 什么也没说时没有）、
  `taskView` 与图标按钮 `tasksDockDismiss`。打开过任务列表或关掉任务条后，失败即视为看过。
- 最后一个运行过的任务成功之后，若没有别的话要说，1.4 s 内：带对勾的标记（敲响对勾）、任务的标题、`taskStatusSucceeded` 与 `taskView`；然后任务条折叠消失。

任务条收起时，继续显示它最后显示的内容。三个界面在其中用同样的词：网页端的词，运行中的任务是 `taskRunning`（中文“运行中”），
而任务列表说 `taskStatusRunning`（“进行中”）。桌面端与手机端用同一个函数画它（`pages.TaskDock`，见
[桌面端与手机端的页面](architecture.md#桌面端与手机端的页面)）。

## 任务

所有[运行环境](#运行环境)的任务列表，由任务条、总览的 `tasksAll` 与 snack bar 打开。返回按钮回到打开它的页面，导航仍选中
那个目的地。分段列表：先是运行中的，再是按开始顺序排列的排队任务，然后是已结束的（新在前），页眉
`tasksClearFinished`（可撤销：只撤回自己那一次清除，此后又清除过时什么也不放回，并提示 `tasksNotRestored`）。运行中被取消的任务，
进程结束后才算已结束：在那之前留在列表里，也不计入清除数。每任务展示：

- 标记：排队时在队列中的位置（每个运行环境从 1 单独计），其余每种状态一副脸，按[任务与任务条](design-system.md#任务与任务条)所说的画：
  沙漏（排队、没有队列位置）、在随下载填满的环里的安装所处阶段的形状（运行中）、`primary` 色圆盘上的对勾（成功）、
  `error` 色圆盘上的感叹号（失败）与划掉的圆（已取消）。任务成功时它敲响对勾，失败时它抖一下。插件的头像不再引领已结束的行：
  标题说明这一行讲的是哪个插件；
- 标题（`taskInstall`、`taskUse` 等）与状态文本，电脑有多个运行环境时状态文本前带环境名；失败的任务在其后用错误色显示 vfox
  的错误信息，最多两行（网页端在展开的行里，于输出上方完整显示）；
- 运行中的任务显示随进度走的波（波幅与速度跟着进度），安装还显示它的各个阶段（四个依次填满的形状）；任务结束后它们再停留 1.4 s，
  这时它的标记敲响对勾（失败时这一行抖一下），然后折叠消失；
- 在列表显示之后才来的行升到自己的位置并淡入；
- 桌面端有一个不展开就复制输出的按钮（`taskCopyOutput`）；
- 取消（排队或运行中）、重试（失败或取消；任务所在环境的 vfox [只读](#运行环境)时，桌面端改为提示 `environmentReadOnly`，
  电脑以 `vfoxOutdated` 拒绝）与展开输出开关：命令行与等宽可选输出
  块，配复制按钮；新的输出行到达时，输出块跟随到末尾，除非用户已把它从末尾向上滚动（滚回末尾后再次跟随）。已完成任务只保留最新 500 行，
  更早的只计数不显示（`taskDroppedLines`）。

其它页时任务完成弹 snack bar（`taskSucceeded`），电脑有多个运行环境时带环境名（`taskInEnvironment`）。失败（`taskFailed` 加 vfox 消息）
常驻至手动关闭，提供打开任务列表的 `taskView`；任务条正在显示该失败的页面除外。界面读过一次列表之后，首次出现在列表中的任务如果已经结束，同样
会提示：vfox 立即失败的任务会在界面再次读取列表之前就结束，而没有任务条的总览除了一行记录之外什么也看不到。手机会与不同的电脑配对，对每一台都重新开始：它读到某台电脑的第一份
列表时什么也不提示，因为在那之前已经结束的任务不算新消息。snack bar 位于任务条上方，选择工具栏显示时也位于它上方；网页端中，
与正在显示的消息相同的 snack bar 取代它，一个操作产生的多个任务不会叠出同样的消息。提供撤销某个运行环境中所做操作的 snack bar
不会这样被取代：文字相同的两条撤销的是两件事。

网页界面用错误色的消息说明请求为何失败（用电脑给出的原因），四秒后消失。它与 snack bar 排在同一叠里，
这一叠位于任务条和选择工具栏上方，随它们的高度而定；窄窗口上底部打开着对话框或底部面板时，这一叠显示在顶部。

## 通知

某个运行环境里需要人处理的事，以及后来怎样了。应用在运行 vfox 的电脑上只判定一次（[`mygo/core/notice`](../../../mygo/core/notice)，由环境的模型保管，
见[架构](architecture.md#通知)），各个界面只负责画出判定的结果，所以桌面端、手机和浏览器说的是一样的，在一处标为已读的在各处都是已读：
[总览](#总览)列出未读的通知，通知页列出所有已知的通知。

除项目、系统里的 SDK 和健康结果外，还有“缺失版本”一类通知：全局版本未安装。健康结果行除“标为已读”外有“忽略”；通知页底部
折叠“已忽略”，被忽略结果的“已解决”通知不再列出。

通知讲的是三件事之一：缺版本的[项目](#项目)（`overviewMissing`，错误）、vfox 可以链接的[系统里的 SDK](#系统里的-sdk)（`systemOverview`，提示），
或 vfox 健康检查的一条[结果](#健康结果)（严重程度是 vfox 给的）。它讲的是什么，就靠这个与别的通知区分：同一个项目、同一插件同一版本的同一检查项、系统里的 SDK。
它处于三种状态之一：

| 状态 | 是 | 出现在 |
| --- | --- | --- |
| 未读 | 需要处理且无人标为已读的事 | 总览，以及 `noticesGroupNew` |
| 已读 | 需要处理且已标为已读的事 | `noticesGroupRead` |
| 已解决 | 已不再需要处理的事 | `noticesGroupResolved` |

- 通知从它所讲的事被知道的那一刻起是未读的，标为已读就是人表示“我知道了”。它**只在有新情况时才重新变为未读**，绝不是因为时间过去了：
  项目缺了读的时候不缺的版本，检查结果更严重（警告变成错误）或消息、详情变了（又被改动过的 Flutter），系统里的 SDK 变多了。
  通知变好了，如缺的版本变少、检查结果变轻，不算新情况。页面里这样说（`noticesNoteRead`）。
- 通知所讲的事不复存在时（项目已有它要求的东西或已从应用中移除，vfox 不再发现那条结果，系统里的 SDK 已链接或已消失）就是已解决，不论读过与否，
  并说明从何时起（`noticesResolvedAt`）。已解决的通知再次出现，就是一条新通知，首次出现的时间也重新算。已解决的通知保留 30 天（`noticesNoteResolved`），
  应用至多保留 200 条通知，仍需处理的绝不丢弃。
- **没有读到的就是不知道的。** vfox 未就绪、项目还没看过、健康检查或系统 SDK 的查找还没答复（或正在重读）时，依赖它们的通知既不列出也不解决：
  正在重读的报告不会让列表空一下，不答复的 vfox 也不会让它说不清的事被当作已解决。查找系统 SDK 失败时，沿用它之前查到的结果；一样都没查到、
  而有一次失败的查找此前从未给出过结果时，这条通知除非正列在页面上，否则保持原样。应用启动后第一次询问时，上一次运行留下的通知要等它们的来源再次
  说它们仍成立才显示。
- 它们在两次运行之间保存在设置文件夹里（`notices.json`，每个运行环境各一份日志），并且是应用自己的：通知从不写入项目或 vfox 的配置。顺序同总览：
  未读、已读、已解决，前两者内最严重的在前，已解决的最新的在前。

### 通知页

一个独立的页面，由总览的 `noticesAll` 打开，返回按钮与[任务](#任务)的相同：返回打开它的那个页面，不改变导航。页面有标题 `noticesTitle`（网页界面与手机端另有一行
`noticesSubtitle`），有通知未读时页眉里还有图标按钮 `noticesMarkAllRead`。下面是 `noticesGroupNew`、`noticesGroupRead` 与 `noticesGroupResolved` 各组，
每组有标题与通知个数，后两组有说明（`noticesNoteRead`、`noticesNoteResolved`；网页界面与手机端在标题下，桌面端在标题旁的信息图标后面），各自是一个分段列表。没有通知的组不出现。
**已解决的在别的组存在时折叠在它的标题下**，像未安装的 shell 那样（点按标题展开，箭头转动），单独存在时则是展开的：该做的事在前，
历史在后，点一下就能看到。桌面端与网页界面里，展开过的组在离开页面后仍然展开，从某条通知打开的内容返回时能回到它那一行；
选择另一个运行环境后重新折叠，切回来时也是折叠的。

一条通知是一行，同总览里的那样，已读或已解决的更安静（不用错误配色；已解决的带 `succeeded` 标记）：所讲之物的头像或方块标记、`pages.Title`
（`overviewMissing`、`systemOverview`、检查结果的说明），下面一行是它说的内容（缺的版本；检查结果有多严重，桌面端交给行上的标记）与从何时起：`noticesSeen`、
`noticesReadAt` 或 `noticesResolvedAt`，用文字写出多久以前（`noticesAgoNow`、`noticesAgoMinutes`、`noticesAgoHours`、`noticesAgoDays`；桌面端对不到一分钟的不作说明），页面打开期间
随着时间过去会重新表述。未读行的末尾是 `noticesMarkRead`，已读行的末尾是 `noticesMarkUnread`（图标 `markUnread`），已解决的行没有按钮。点击
打开它所讲的东西，同总览（项目、系统里的 SDK 的页面、检查结果的详情）；它所讲的东西已不在时，如项目已被移除，则不可点击；已解决的检查结果在其插件已安装时打开该插件的页面。没有任何通知时，页面在
一个图标下写 `noticesEmptyTitle`，图标在一个 8 道光芒的形状上，被触碰时它会呼吸，同总览的标记（手机端另有 `noticesEmptyBody`）。取不到列表时写 `noticesLoadError` 与 `actionRetry`；向电脑发问的手机和网页界面，遇到比自己旧的电脑时
说 `phoneNoticesOld` 及其网页对应文字，并且不显示通知。

### 标记

标记从不是一个问题：直接做，用一个按钮撤销。每次标记（一条，或一次全部）都出一条提示条，说明标了什么（`noticesMarkedRead` 或 `noticesMarkedUnread`，带个数）
并给出 `actionUndo`，它把同样这些通知反向标记，作用于它们所属的运行环境，显示别的环境时也一样（见[确认与对话框](#确认与对话框)）。同一环境的新提示条取代旧的，所以那里能撤销的是最后一次标记。向电脑发问的界面里，标记是乐观的：通知立刻移动，
电脑的回答有最终决定权，并替换界面先前显示的；标记失败则把通知放回去，并在提示条里说明原因。焦点在离开的那条通知的按钮上时，
会移到下一条通知的按钮，没有下一条时移到前一条的；一条也没有时，网页界面移到这一分区的标题，桌面端和手机移到**全部通知**（在通知页上则移到返回按钮）。

通知按[动效](design-system.md#动效)的弹簧移动：页面像其他页面那样进入，它的各组与前几行依次上升到自己的位置（[怎么动](design-system.md#系统页导航与命令面板的动效)），在画过渡的界面（网页界面）里，被标记的通知按默认空间弹簧收起高度，
下面的随之上移，换组的通知也这样移动；不画过渡的（桌面端与手机，见[内存](memory.md)）则就地变化。开启减弱动效时一切就地变化。

## 设置

分段列表分组：

- **外观**：主题（`themeSystem` / `themeLight` / `themeDark` 连接按钮组）、动画（`settingsMotion`：
  `motionSystem` / `motionFull` / `motionReduced` 连接按钮组，见[动效](design-system.md#动效)）、
  `settingsSystemColor`（开关）、8 个颜色 swatch（桌面色开着时不显示，那时无可选；选其一即关桌面色；选中 swatch 变成
  花形）与语言（`languageSystem` / `English` / `简体中文`；语言名永远用本语言书写）。
- **其他设备**：一个分区，其第一项开关让 Docker 网关、手机与其他电脑连接（`settingsRemote`，开关，先要求确认，
  因为它把电脑开放给网络；端口被占用时副标题会说明原因，`webRemoteFailed`）。应用不在自己的电脑上提供
  网页界面，所以没有给它的开关。轻量模式（`settingsLightweight`，让应用关掉窗口后留在托盘里继续运行的开关；
  不论是否允许其他设备都能用）。允许其他设备时，列表增加端口（`settingsWebPort`，文本框，按 Enter 或离开文本框时保存，
  不是 1024 到 65535 的端口会被拒绝；换成与当前不同的端口时，有设备配对就先询问，这是破坏性的询问，说明所有已配对的设备都需要重新配对，
  `webPortConfirmTitle` 与 `webSessionsEndBody`，询问无论怎样关闭，文本框都会重新显示设置里的端口；电脑无法监听的端口会连同原因一起被拒绝，
  `webPortRefused`，什么也不保存：服务器带着原来的端口和设备继续运行；再次保存设置里已有的端口，会让没能监听它的服务器重试）、公网地址（`settingsWebPublicAddress`，文本框：反向代理、隧道或网关发布
应用所用的地址，配对链接与二维码会带上它）、公网隧道（`settingsPublish`，先要求确认的开关：Cloudflare 快速隧道；隧道自己结束时，
  副标题会说明它已停止及原因，`settingsPublishEnded`）、
*配对手机*（`webPair`：本机的地址，以及一个对话框，里面有配对链接的
  二维码、链接本身、本机有多个地址时的地址选择，和 `webPairNew`；网页界面的对话框还显示证书指纹，
  供另一台设备核对），以及证书（`webCertificate`：
  由应用生成，或用户自己的文件，SHA-256 指纹分行显示且可选中；更换证书，或改回应用生成的证书，和端口一样在有设备配对时先询问，
  `webCertificateConfirmTitle`；服务器无法使用的文件会连同原因一起被拒绝，`webCertificateRefused`，什么也不改变）。有设备配对之后，列表后面多出单独的一组：*已配对设备*（`webDevices`）。
  每台设备一行，前面是头像（每行都用同一个图标就分不出谁是谁），标题是设备是什么（`webDeviceBrowser`、`webDeviceGateway`、
  `webDevicePhone` 或 `webDeviceOther`，后面用间隔号接上它自报的内容，如*浏览器 · Firefox · Windows*），各行说明它什么时候配对、
  最近什么时候有请求（`webDeviceSeen`）、从哪个地址配对（`webDeviceFrom`）、由哪台设备邀请（`webDeviceInvitedBy`，那台设备已不再配对时
  是 `webDeviceInvitedByGone`），末尾是*撤销*按钮（`webDeviceRevoke`），点击后先确认，对话框是破坏性的那种（`webDeviceRevokeTitle`、
  `webDeviceRevokeBody`）。没有设备配对时这一组不显示：空列表说不出上面的二维码没说过的东西。网页界面在二维码加载好时把它缩放进来，一道光带从它上面扫过一次，设备这一组逐行进入；设置显示期间配对上的设备，那一行进来时被点亮片刻（见[外框的动效](design-system.md#外框的动效)）。网页界面本身就是连接的设备之一，
  所以它的页面遵循这些规则：关闭其他设备（`webRemoteOffTitle`）和改用另一个端口（`webPortTitle`）之前先询问，询问是破坏性的那种，并说明
  这个浏览器和所有已配对的设备都需要重新配对，因为两者都会结束电脑的全部会话，这个浏览器的也不例外；电脑先回答，页面随后用一条常驻的消息
  说明它已断开连接（`webRemoteOffDone`、`webPortChanged`），而不是无休止地重连，并给出*重新配对*（`pairAgain`），它通向网关的页面。
  电脑无法监听的端口会被拒绝（409，`refusalPortUnavailable`）且不保存任何内容：端口那一行用电脑的话说明原因，文本框恢复为已设置的端口。
  页面所连接的那台设备的行有标记（`webDeviceThis`），撤销它，或撤销邀请过它的设备之前，询问与其他设备相同
  （`webDeviceRevokeBody`，其中说明它邀请过的设备也会失去访问权限）；之后页面会说明自己的连接已结束（`webDeviceRevoked`），对其他设备也是如此。撤销按钮用错误色。轻量模式开启时，
  *退出 vfox+*（`webQuit`，在每个界面里都是填充色调的“tonal”按钮，因为它所要求的确认才是用错误色的那个）在确认之后结束应用，因为关闭窗口不再退出它。没有窗口时，应用在托盘里有一个
  图标（`trayToolTip` 说明它是什么），菜单有*打开 vfox+*（`trayOpen`）和*退出 vfox+*（`webQuit`，不再确认：没有窗口可以问）。图标是应用图标的狐狸，不带底板；见
  [架构](architecture.md#托盘)。轻量模式不需要其他设备：网页端与桌面端一样，它的开关和*退出 vfox+* 不等其他设备。
- **外观**（网页端）：浅色、深色或跟随系统（`settingsTheme`），以及动画：完整、减弱或跟随系统（`settingsMotion`），由浏览器保存；电脑自己的选择在它的应用里。
  **关于**显示电脑上 vfox+ 的版本与*已是最新*或*有可用更新 …*，点开是*… 的更新内容*（`GET /api/update`：说明按文本行给出，页面只当文本显示、从不当标记渲染，并带发布页；结果缓存十分钟），并链接源代码、文档和许可证。**备份**把设置写成浏览器的文件（`GET /api/backup`）或读入一个：文件将带来的变更先列出
  （`backupPreviewTitle`），应用后可撤销（`POST /api/backup/undo`）。
- **项目分组**（网页端与桌面端一样）：在项目列表下方（`projectGroups`），每个分组打开一个面板，添加和移出项目，并为全部项目设置版本
  （`POST /api/groups/use`，其*撤销*让每个项目回到之前所用的版本，或移除该工具）；项目行显示它的分组，项目菜单可把它加入分组或移出。
  容纳分组的区块随第一个分组出现而长出、随最后一个分组被删除而收起；列表里的分组，以及面板里的项目、版本和“还没有项目”那一行，像通知的行那样收起与长出；
  新建分组则像一步那样从问名字走到分组的面板。删除分组可撤销，撤销用一次请求（`POST /api/groups`，带 `projects`、`versions`、`index`）把分组原样放回：项目及其顺序、保存的版本和它在分组中的位置；其间加入了别的分组的项目留在那里。
- **SSH 主机**（桌面端）：用户添加、编辑和移除的[主机](#ssh-主机)。
- **vfox**：可执行文件及其来源（`settingsExecutableDetected`、
  `settingsExecutableCustom` 或 `settingsExecutableMissing`）与版本、浏览按钮，自定义
  可执行文件配 `settingsExecutableDetect`；额外环境变量 `KEY=VALUE` 行，校验
  （`settingsEnvironmentInvalid`）。保存会整体写入这些行，所以文本框跟随已保存的内容，插件的选项和其他设备
  也会改它：它们改动后文本框重新填入，已输入而未保存的内容保留，别处改过的每个变量在其中添加、修改或删去。
  它们属于当前显示的运行环境，电脑之外的环境在分区标题写明环境名
  （`environmentSettingsHeader`），vfox 路径在对话框中输入（`environmentExecutableChange`、
  `environmentExecutableTitle`）；下面的 vfox 配置也是该环境的。这些行的读法与桌面一致
  （`settings.ParseEnvironmentLines`）：空行与以 `#` 开头的行跳过，名称由字母、数字和 `_` 组成且不以数字开头，名称与值两侧的空白会去掉。
  网页界面与手机端 App 显示所显示环境的可执行文件与变量，但两者都不修改：电脑拒绝其他设备修改它们（`changeOnComputer`，见
  [远程协议](remote-protocol.md#概念)）。网页界面用等宽字体显示路径，未指定时显示 `vfoxExecutableDetected`；变量每行一个
  `KEY=value`，按名称排序，没有时显示 `extraEnvNone`；每一项下面都有 `changeOnComputer`（*请在电脑上修改。*），字号与页面正文相同。
  网页界面在读到设置之前说明正在读取，读取失败时说明原因并给出 `actionRetry`：还没读到的内容不会被说成没有。重新读取期间按钮保留，
  键盘焦点也留在上面；读到后按钮消失，焦点移到它所在的行。
- **vfox 配置**：[CLI 契约](vfox-cli-contract.md#配置)每键一编辑器——布尔开关（含
  `diagnostics.onUse`）、`legacyVersionFile.strategy` 与 `path.mode` 菜单（`pathModeLegacy`、
  `pathModeBaseline`、`pathModeAggressive`）、其余文本框（回车或失焦保存；清空重置；vfox 拒绝的值让位给它保留的值），未知键 `configOther`。保存列表或表的键
  （如 `path.preserve`、`diagnostics.ignore`）`vfox config` 无法设置，按 vfox 打印的样子显示，带 `configListReadOnly`，非空时
  带 `actionReset`。桌面应用只在 `path.mode` 为 `baseline` 或 `aggressive` 时显示 `path.preserve`。`aliases` 不在这里编辑：插件的别名在它的选项里。网页界面按同样的名称列出各键并附键名：布尔值用开关，`legacyVersionFile.strategy`（`specified`、
  `latest_installed`、`latest_available`）和 `path.mode` 用菜单，其余是带菜单的文本（*修改*的对话框在 vfox 拒绝时保持打开并说明
  原因；*恢复默认*可撤销），列表只读、*恢复默认*先问；很少改的键折叠在“高级”。开关和菜单立即变化，vfox 拒绝时退回。
  `github.baseUrl`（`configGithubBaseUrl`）打开带预设 `https://gh-proxy.org/https://github.com` 的对话框，只收 `http(s)` 地址，
  保存非空值前确认（`configGithubBaseUrlWarning`）。`storage.sdkPath` 显示当前目录和 `storageMigrate`：对话框输入新目录，说明
  后果（`storageMigrateBody`、`storageMigrateProjects` 与项目名、`storageMigrateRefused`），与现目录相同时显示
  `storageSameFolder` 并禁用按钮，执行任务 `migrate`。中断的迁移显示 `storageInterrupted` 和 `storageResume`（留下中断的任务从列表
  清除后也一样）；取消的迁移在 vfox 收尾结束前不说中断，结束后只有 vfox 没能撤回时才说。桌面端从命令面板打开时，对话框要等 vfox 答出版本所在目录，期间已离开
  该页面或该运行环境的话就不再弹出。
- **应用更新**（桌面端）：版本与检查新版本，有新版本时提供其安装包或发布页；以及更新镜像（`updateMirror`，GitHub
  下载的前缀）：回车或失焦保存的文本框，设置在别处改变时它跟随。既不为空、也不是 `http://` 或 `https://`
  地址的内容不会保存：文本框保留它，其下一行说明地址要怎么写（`variableInvalidAddress`）；已经存着的这种镜像同样提示。
- **关于**：应用名、版本与许可证，源码与 vfox 文档链接，依赖开源许可证含打包的
  Material Symbols 图标（Apache-2.0，Google）。

离开时保存的文本框，在仍有焦点时消失，也算离开：随所在分区消失，如其他设备被另一台设备关闭时的端口；或随窗口消失，
在应用退出或无窗口继续运行之前。此时会保存用户输入的内容，与离开文本框时一样（`kit.Env.Leave`）。

设置“触碰即醒”，且不因此多说一个字（[设置的动效](design-system.md#设置的动效)）：页面显示时各组依次进入；设置改动了的那一行，它的图标脉动一次、整行跟着轻轻鼓一下，无论是用户改的还是电脑改的；
外观里的颜色在出现时弹出，选中的那个有一圈环；*关于*的链接在指针经过时上升；版本的更新说明与备份的预览逐行进入，撤销备份的那一条弹进来；
网页界面把页面的颜色渐变成选中的主题的颜色。系统要求减弱动态时，这些都不动，变化立即就位。

## 无障碍

- 纯图标按钮都有 tooltip，同时作为无障碍名。
- 插件的标签页和“选择项目”列表支持方向键、Home、End，Tab 键只停一处。
- 选中项、开关、按钮组暴露选中状态。
- 标题标记为标题。
- 对话框和底部面板获得键盘焦点，打开期间一直保持，关闭后交还原处；它后面的内容收不到按键。网页界面在页面
  切换时（包括按浏览器的返回键）关闭浮在页面上的内容，确认对话框也在其中。
- 网页界面里，键盘焦点不会留在被页面切换隐藏或收起的东西上（如任务页面上收起的任务条；那样它会掉回文档开头）：它回到打开了重新显示的那个页面的元素上，
  否则落在页面的标题上；标题能接收焦点，却不是 Tab 键的一站。拿着焦点的东西仍在显示时，如打开了详情的那一行（详情在它旁边）
  或导航的某个按钮，焦点留在原处。文档的标题先写当前显示的页面，再写产品（*总览 · vfox+*），所以每个标签页和每条历史记录
  都有自己的标题。
- 文本框的边框用配色的 `outline`，在两种配色里相对页面和文本框自己的填充都至少 3:1（WCAG 1.4.11）；只有填充的话，
  它比页面深浅相差很小。
- 系统强制颜色时（Windows 高对比度，`forced-colors: active`），网页界面用系统颜色说出原本只由填充色说明的东西：打开的开关是
  `Highlight` 的轨道，加上 `HighlightText` 的滑块和滑块上的对勾，关闭的是带小滑块的轮廓；一组选项里被按下的按钮是 `Highlight`
  配 `HighlightText`；详情显示在列表旁的那一行、运行环境列表中选中的环境与单选菜单中选中的项，在起始端有一条
  `Highlight` 色条；加载指示器和 vfox 就绪的运行环境上的圆点用 `CanvasText`；按钮、图标按钮、一组选项里的各个按钮和搜索栏都有 `ButtonText` 的边。
- 平台要求减少动态效果时全部动效瞬时或静止，除非用户在桌面上选了完整动画（`motionFull`）；桌面上选了减弱动画
  （`motionReduced`）时也如此（见[设计系统](design-system.md#动效)）。
- 文本跟平台字号；布局换行不裁剪。网页界面的字号用 `rem`，跟随浏览器设置的字号；导航标签以及头像和
  图块上的字母最多放大到 130 %。

## 手机端应用

手机端应用（[`mygo/phone`](../../../mygo/phone)）的窗口是四个目的地，名称与图标与桌面相同，在屏幕底部的导航条上，
与上文的紧凑布局一样（手机端应用在任何宽度都用导航条），导航条上方是[任务条](#任务条)。

各目的地一次显示电脑的一个[运行环境](#运行环境)，带上述环境条与对话框；vfox 无法运行时目的地说明原因，电脑有多个运行环境时
任务列表写明每个任务所属的环境。

应用自己绘制各条栏，不用系统的页面：目的地的页面在状态栏下以自己的标题开头，标签上方的页面有一条带标题、返回按钮和操作的栏。
系统的返回键与预测性返回手势返回上一页。

标签上方的页面是 SDK 的详情、一个任务及其输出、任务的完整日志，以及配对页。已配对的手机在标签上方什么也不显示，除非它正在检查
保存的电脑（*正在连接电脑…*，带进度指示）。电脑没有响应时，标签上方的条会显示 *电脑没有响应。请检查网络，并确认电脑上的 vfox+ 正在运行。*
并提供 *重试*；这时标签仍然在屏幕上。原本正常的连接中断时，手机会重试，过了五秒仍未恢复才显示这条提示，短暂的中断因此不会让页面移动。

配对页在以下情况显示：手机没有电脑、需要重新配对（*需要重新配对*，卡片说明电脑不再接受这台手机；保存的会话无法读取时，例如应用从备份恢复之后，则说明这一点）、电脑的证书已经改变（*电脑的证书已经改变*）；另外，*配对新链接*
也在标签上方打开它。页面有简短的说明（*如何配对*）与一个配对链接的输入框，三个按钮填入它：*粘贴*、*拍照*（相机在取景框里实时读取二维码，快门*拍摄*是退回到拍照的办法；不是配对链接的二维码会被指出，相机继续读取）与
*相册*（二维码的图片）。*连接* 检查电脑，并打开对话框 *信任这台电脑吗？*。对话框在检查时显示 *正在检查电脑…*，之后依次显示链接里的地址（`host:port`）与电脑证书的指纹，各带名称，
并有 *取消* 与 *信任并配对*。链接指向的电脑不是手机已配对的那台时，一行红字会提醒，说出那台电脑的地址，并说明配对会替换它；
指向的是同一台电脑时，指纹与之前配对时的不同才提醒。主机相同就是同一台电脑，不论端口，所以换了端口的电脑重新配对时不会有提醒。
每个标签页的页头都有 *搜索* 按钮，用来打开命令面板（接了键盘时用 Ctrl+K）；面板列出所显示电脑的页面、已安装的 SDK 及其版本、项目与注册表里的插件，也有手机具备的桌面命令（检查健康、刷新、更新全部插件、清除已完成任务、全部标为已读、切换环境、添加插件、从来源添加…、添加项目、系统），*install java 21* 还会给出*按名安装 java@21*，
并读取与桌面端相同的词（*use go 1.22*、*install java 21*、*add zig*）。
只有人点击 *信任并配对*，手机才会配对。
链接只能用一次，所以链接配对成功之后、以及 *断开连接* 之后，输入框都会清空。手机若保存不下新配对的电脑或会话（例如密钥库被锁定），
原来配对的电脑及其会话保持不变。

配对页按[手机端的外壳](design-system.md#手机端的外壳)所说的动，页面上不添任何文字：它的各部分在页面显示时依次进入，*拍照* 的取景框从按钮里打开，
读到的码飞进链接输入框，配对成功时对话框先画一个勾再关闭。*上次的电脑* 的卡片在手指按下时取被按住的卡片的形状，长按它会复制电脑的地址（*已复制。*）。
栏上标签的页面从该标签所在的那一侧滑进来，对话框里的环境列表可以下拉刷新。四个标签页（总览、项目、工具链、设置）也可以下拉刷新：在顶部下拉会重新读它们展示的东西，
读取期间指示器一直转（[怎么动](design-system.md#系统页导航与命令面板的动效)）。

对话框属于它打开时手机所显示的电脑与运行环境：手机改为显示另一个环境或另一台电脑、或什么都不显示时（例如电脑不再列出所选环境、
手机与另一台电脑配对、电脑不再接受这台手机），它就关闭，按钮也不再起作用。选择运行环境的对话框只属于电脑，配对的对话框（电脑
正是靠它改变的）两者都不属于。发送人在其中所填内容的对话框（按名称安装、链接、别名、插件的来源或文件、vfox 配置项或变量的值、
项目的工具）会一直开着，按钮处于等待，直到电脑接受。电脑拒绝时，会在第一个输入框下说明原因，对话框保留所填内容：手机用界面语言说出拒绝的代码，带上电脑给出的值，
用的是网页界面的文字（`refusal…`，见[错误](remote-protocol.md#错误)）；对没有文字的代码、以及没有代码的应答（例如 vfox 的原话），
显示电脑的消息，即英文；端口输入框说明电脑无法监听的端口时也是这样；
对话框关闭之后才到的拒绝，以及页面不经对话框排队的任务被拒绝，都用 snackbar 说明。人发起的操作同样属于发起时的电脑与运行环境：
按钮或对话框排队的任务、安装项目所缺的版本，以及所选项目的每一条链接（手机一条接一条地发送，人可能在这期间离开），要么发到那里，要么不发。手机一旦改为显示
另一个环境或另一台电脑，或人主动断开，剩下的就不再发送，并用 snackbar 说明（`errPlaceChanged`：*你在此期间切换了环境或电脑，或断开了连接，这项操作剩下的部分没有执行。*）；手机显示的是同一台电脑的别的环境时，文字前加原来那个环境的名称。若是电脑自己不再让这台手机连接（撤销了配对，或换了证书），没发出去的请求改说那个原因。撤销不算剩下的部分：它在操作所在的环境里做完（见[确认与对话框](#确认与对话框)）。卸载版本与移除插件的确认以所做的事为标题，用
等宽字体写出插件名（卸载时还有版本），地方不够时它会断开；并说明会丢掉什么：`versionUninstallBody`，正在使用的版本是
`versionUninstallCurrentBody`，移除插件是带随插件一并删除的已安装版本数的 `sdkRemoveBody`。

设置里有 *这台手机* 分组，与其他分组一样是分段列表（*已连接到* 它配对的电脑，带 *断开连接*；以及 *配对新链接*）、其他设备的连接
（*连接*：*其他设备*；*端口*，自成一行的输入框，名称是 `settingsWebPort`，只有所填的不是端口时才写出范围（`phoneSetPortRange`）；*配对手机*，图标是
`qrCode`；轻量模式；以及 *退出 vfox+*，它退出电脑上的应用，按钮是 tonal 的，因为它要求的确认才是用错误色的那个）、*应用*
（*vfox 可执行文件*、*应用语言*、*界面语言* 与 *环境变量*）与 *vfox 配置*，即 vfox 的配置。应用语言是电脑的，手机在电脑上设置它。
界面语言是手机自己的偏好，只改变手机的界面：可以跟随系统的语言，也可以固定为英文或简体中文。换用另一种时立即就地
生效：页面保持滚动位置、已输入的内容与焦点，打开的对话框或菜单也改用新语言。卡片里的单选（各种语言）在标签放得下
时让各段分享卡片的宽度，放不下时改为下拉菜单。

关闭其他设备与更改端口都会结束电脑的所有会话，这台手机的也一样：两者都先询问（`phoneSetRemoteOffTitle`、`webPortConfirmTitle`），并说明
这台手机和所有已配对的设备都需要重新配对。端口框里是另一个端口、按回车或离开输入框时才询问，问过之后输入框恢复为电脑的端口。
电脑无法绑定的端口以 409 回答，什么也不保存：输入框用电脑的话说明原因（`phoneSetPortRefused`），手机仍保持配对。电脑改了端口或关闭了
其他设备之后，手机忘记它的会话并显示配对页（*需要重新配对*）。

连接下面的 *已配对设备*（`webDevices`）列出电脑所说的已配对设备（`GET /api/devices`，见[设备](remote-protocol.md)），每台显示它是什么、
何时配对与最近活动、来自哪里、由谁邀请，以及 *撤销*（`DELETE /api/devices/<id>`）；撤销要先询问，因为只有重新配对才能找回。
这台手机自己的设备带标记（`phoneDeviceThis`），撤销它、或撤销邀请过它的设备时，询问会说明这台手机的连接随之结束
（`phoneDeviceRevokeThisBody`）：手机随后忘记会话并显示配对页。较旧的 vfox+ 没有列表，就不显示这一组。连接里依赖开关的
行（端口、配对）以弹簧动画展开和收起，与通知一样；*已配对设备*这一组本身也随第一台设备的出现与最后一台设备的撤销而展开、收起。

*关于* 显示版本、*源代码* 与 *vfox 文档*（和桌面端一样在浏览器中打开）以及 *开源许可证*；后者打开带搜索（`phoneLicensesSearch`）的
对话框，按作品列出并折叠在各自名称下：点开某一项时通知以弹簧动画展开，搜索会展开含有所搜词的通知，“没有作品含有这些词”那一行随列表变空而长出、随列表有内容而收起（列表的行立即出现与消失，虚拟列表就是如此）。

*vfox 可执行文件* 与 *环境变量* 是显示电脑上现有内容的卡片，内容可以选中和复制：路径用等宽字体，未指定时显示
`settingsExecutableDetected`；变量每行一个 `KEY=value`，按名称排序，没有时显示 `phoneEnvironmentNone`；每一项下面都有
`phoneChangeOnComputer`（*请在电脑上修改。*）。只有电脑能修改它们，电脑拒绝手机的修改（`changeOnComputer`，见
[远程协议](remote-protocol.md#概念)），手机发送的设置补丁也没有它们的字段。

总览画与桌面相同的[图](design-system.md#图画)，数据来自电脑的[场景](remote-protocol.md#场景)：作为任务运行的工作，画在
[它所属功能的图画](design-system.md#各功能的图画)里，由任务种类决定而不是手机选择（安装的画面下面带它的阶段）；在用版本画成地图
或列成列表，由手机选择并记住。已保存的 `activity` 是旧版手机的选择，现在被忽略，也不再写入。手指只左右转动图，在图上竖直滑动
用来滚动页面。电脑上的 vfox+ 较旧时不回答场景，总览就只有任务行和列表；只说安装的电脑（没有 `doing`）仍然是传送带，和以前一样。

总览像桌面端那样列出未读的[通知](#通知)：每条带标为已读的按钮，另有一个把全部标为已读的按钮，以及通往全部通知的页面的入口，该页面在标签页之上打开，返回键和 Escape 都能关闭它；
总览标签上的角标数着未读的通知。它还列出电脑的[终端](#终端)。通知打开的[系统里的 SDK](#系统里的-sdk) 的页面，工具链的 `detect` 图标也能打开。比手机端应用旧的电脑没有通知可给，
这一分区会这样说（`phoneNoticesOld`）。

**只读。** vfox 低于 1.1.1 时，会改动它的各个页面（某个 SDK、它的下载版本、插件仓库、项目、系统里的 SDK、通知）顶部有横幅
（`environmentReadOnlyTitle`、`environmentReadOnly`），带 `installVfoxUpdate`（电脑能安装 vfox 时）与 `environmentUpgrade`，环境条上
给出二者之一。会改动 vfox 的控件不出现或禁用：更新与移除插件、链接和按名安装、添加插件、项目的工具、链接系统里的 SDK，以及该环境
任务的重试（改为显示 `phoneErrReadOnly`）。下载版本仍可浏览。插件的选项里 vfox 配置是禁用的，没有别名（这么旧的 vfox 读不出）；
插件变量是 vfox+ 自己的设置，仍可修改。

**旧版电脑端。** [清单](remote-protocol.md#总览)里没有 `installCopy` 时不提供任何副本安装入口（版本菜单、按名安装），因为旧版电脑会
忽略副本名、直接按版本本名安装；没有 `restoreClearedTasks` 时清除已完成任务没有“撤销”；没有 `ignoreFindings` 时不提供
忽略健康结果，没有 `moveStorage` 时不显示“到电脑上移动已装版本”那一行。

**搜索无结果**给出下一步：已装插件的搜索给 `phoneFindInRegistry`（打开按同样的词搜索的插件仓库）；插件仓库给
`phoneAddFromSource`；下载版本给 `phoneInstallNamed`（打开填好搜索词的按名安装，仅当它能作版本名且 vfox 非只读时）。

说“没有内容”的地方说法一致，都用状态消息（图标、标题和下一步该做什么）：任务列表（`phoneNoTasks`、`phoneNoTasksNext`）、没有输出的任务或日志
（`taskNoOutput`），以及注册表搜索无结果时说出所搜的词（`phoneNoPluginsFor`），并在 *从来源添加* 之外提供 *清除搜索*。

**返回**先取消系统里的 SDK 页上的多选，再按一次才离开页面。

**忙碌与乐观更新。** 添加插件、更新插件和全部更新在任务排队或运行期间显示加载指示。设置里的开关与下拉、发行版的选择立即显示
所选值，电脑拒绝时退回；上一个发行版的列表立即撤下。

**为另一部手机配对**（*配对手机*对话框）：电脑没有生成配对码时说明原因并可*重试*；链接的五分钟有倒计时（`phoneSetPairExpiresIn`），
过期的链接不再显示和复制，改为说明（`phoneSetPairExpired`）并提供 `webPairNew`。配对页上键盘的“前往”键即连接，*重新配对*直接核验
剪贴板里的链接，配对请求不因应用切到后台而取消。

**读屏**把复制命令的按钮按命令所属的对象命名（`phoneCopyCommandFor`），电脑上发现的安装行按版本和目录命名。

**关于**在许可证上方显示应用版本（`aboutVersion`）。

**已忽略的结果。** 从行或详情里重新显示某条结果后，提供撤销忽略的 snackbar 换成 `findingRestored`。

它的组件、颜色、形状与弹簧与桌面相同，见[设计系统](design-system.md#手机端应用)。

## 网关的页面

除了网页界面，网关（[架构](architecture.md#网关)）还提供几个自己的页面：给还没有配对的浏览器的、它的配对链接打开的、给已经配对的浏览器的，
以及对每一种被拒绝的请求的。它们用[设计系统](design-system.md#网关的页面)绘制，一次只用一种语言（[怎么选](i18n.md#网关的页面)），
每个页面不用脚本也能用。每个页面顶部是应用的标志和网关的名称，以及语言：*English* 和*简体中文*组成的连接按钮组，每个名称用它自己的语言写，
页面当前的语言是填充的。页面的标题既是它的标题，也是标签页的名字；标题上方的图标放在一个大形状上。

| 页面 | 在哪里 | 说什么、做什么 |
| --- | --- | --- |
| 配对此浏览器 | `/`，浏览器还没有配对 | 网关是什么，以及两行：打开网关打印的配对链接（在哪里看、怎么得到另一个），核对证书（网关的指纹，带*复制*）。 |
| 配对此浏览器吗？ | `GET /auth/connect/<token>`，一个仍可用的浏览器配对链接 | 按钮会做什么：把显示这个页面的浏览器与网关配对，之后网关在这里显示界面；链接只能用一次，五分钟后失效；要核对的证书，同上一个页面；*配对此浏览器*（提交这个链接的表单）与*取消*。只打开链接不会配对任何东西，所以分享出去的链接被预览时不会被用掉。 |
| 把网关与 vfox+ 配对 | `/`，浏览器已配对、网关没有配对任何实例 | 粘贴配对链接的输入框（以及在运行 vfox+ 的电脑上怎么得到链接）与*配对*，还有*配对另一个浏览器*。 |
| 会话已结束 | `/`，网关在它的实例那里的会话没有了 | 与该地址的会话已结束；网关运行期间会给会话续期，所以会结束，是因为 vfox+ 退出或重新启动、网关一整天都连不上它，或者在*设置 → 其他设备 → 已配对设备*里被撤销了；以及要用新链接重新配对。后面是输入框、*配对另一个浏览器*和*忘记此 vfox+*。 |
| 已与 vfox+ 配对 | `/`，网关已与某个实例配对 | 地址与*打开 vfox+*，以及一个列表：信任的证书（指纹，带*复制*；由机构签发的证书则没有这一行）、*配对另一个浏览器*（*生成链接*）、*与另一个 vfox+ 配对*（折叠再次配对用的表单：点一下展开，链接不能用时自动展开）和*忘记此 vfox+*（*忘记…*，会先询问）。 |
| 已配对的浏览器 | `/`，在上面三个页面的末尾 | 一个标题，以及每个与网关配对的浏览器一行，先配对的在前：浏览器与系统（或*浏览器*），发出请求的那个标着*此浏览器*，何时配对、最近一次请求在何时（*刚刚*、*5 分钟前*、*2 小时前*），来自哪里；此浏览器一行是*退出登录*（描边按钮），其他每行是*撤销*（警示色），都是立即提交的表单；最后一段说明撤销会结束什么。 |
| 信任此 vfox+ 吗？ | `POST /gateway/connect` 的应答 | 地址、为什么要核对它的证书、指纹（带*复制*）、建议（一致就信任；不一致就不要信任）、*一致，信任并配对*与*取消*。与该地址之前信任的不是同一个证书时，带警告并显示两个指纹。 |
| 配对另一个浏览器 | `POST /gateway/invite` 的应答 | 给另一个浏览器用的一次性链接，只能用一次、五分钟内有效，带*复制*，并有返回的路。 |
| 忘记此 vfox+ 吗？ | `GET /gateway/forget` | 会发生什么：网关忘记地址、会话和证书；与它配对的浏览器仍保持配对，在它重新配对之前看不到任何界面；vfox+ 不会收到通知，它会一直把网关列在*已配对设备*里，直到在那里撤销或会话结束。*忘记*（一个会提交的表单）与*取消*。页面自己不改变任何东西。 |

**什么被拒绝了。** 网关拒绝的请求是一个与其他页面版式相同的页面：说明它的状态码、标题、原因，有事可做时还有该怎么办，以及一条回去的路
（*回到网关*）。

| 状态码 | 标题 | 何时 |
| --- | --- | --- |
| `403` | 这个配对链接无法使用 | 配对链接无效、已经用过或已经过期。 |
| `401` | 此浏览器尚未配对 | 尚未配对的浏览器提交的表单。 |
| `403` | 这个请求来自另一个网站 | 来源不是网关自己的表单。 |
| `413` | 发送的内容太多了 | 超过 8 KiB 的表单。 |
| `408` | 请求送达得太慢了 | 请求体没有按时送到的表单。 |
| `400` | 网关无法读取这个请求 | 无法读取的表单。 |
| `404` | 没有这个页面 | 不属于网关的任何路径。 |
| `405` | 这个地址只供表单使用 | 用它不接受的方法请求了表单的地址。 |

人粘贴的链接出了什么问题（它不是 vfox+ 的链接、连不上实例、实例拒绝了链接、证书不是之前核对的那个……），会在网关页面顶部用一条横幅说明，输入框保留
粘贴的内容；横幅里带着系统给出的原因（标为英文），对容器自己的地址还会说明该怎么办。`/api/` 的路由像实例的一样用 JSON 应答，清单用纯文本：
读它们的是程序。

**用工具读页面。** 页面的 body 以不涉及任何语言的方式说明自己是哪一页：`data-page` 是 `intro`、`connect`、`home`、`trust`、`invite`、`forget`
或 `error`，页面 `home` 的 `data-state` 是 `unpaired`、`ended` 或 `paired`。`vfxtool gateway-check`、`gateway-shots` 与 `web-check` 凭它们读页面，
也凭配对链接页面上的按钮（`form[action^="/auth/connect/"] button`）和配对表单（`#link`、`form[action="/gateway/connect"] button`、角色为 `alert` 的元素）。

## 分组、预演、备份与小工具

- **分组**（项目页）：一节列出分组；点开分组是对话框，含其项目、添加项目、设置版本、重命名与删除。一个项目只属于一个分组，行上显示标签；行菜单可加入或移出（Alt+G 新建分组）。区块随第一个分组的新建而长出、随最后一个的删除而收起；列表里的分组，以及对话框里加入或移出的项目、分组保存的版本和“还没有项目”那一行，也这样长出与收起，用[动效](design-system.md#动效)的弹簧。设置版本会为每个能接受的项目排入一条 `vfox use --project`，其余项目连同原因列出。移出、删除、使用都有撤销，把项目从列表里移除也有，它会回到原来的位置和原来的分组。撤销按得晚了，也就是项目已被再次移动（在这里或在别的设备上）时，什么也不做，并说明设置已经变了；撤销删除时，若已有同名分组，会说明为什么放不回去；撤销使用时，原先的版本没有读到的项目保持原样并指明是哪些（`undoUnknown`），因为放回“什么也没有”会拿走那里可能有的版本；读到了但无法原样写回的（例如 `.tool-versions` 里 `use` 写不回去的写法）同样保持原样并指明（`undoUnwritable`）；其后被改过的项目（它的文件不再要求 vfox 为这次使用写下的版本，或读不了）同样保持原样并指明（`undoChangedProjects`）；分组记着的版本只在它仍是这次使用设下的那个时才放回。分组没了的时候，它的对话框会关上并说明。每一行都有的图标按钮，名字是它做的事加上所在的行（*移出分组 Alpha*），读屏软件一个接一个读它们时才分得清。同名的两个项目用它们文件夹里最短的、能区分它们的那一段来分辨（`app · a`、`app · b`；`state.NamesApart`，网页界面里是 `namesApart`）：用在添加项目的菜单里、加入、离开或移动的消息里、版本变更所跳过的项目列表里，以及把项目移出分组的按钮的名字里；在分组里没有重名的名字保持原样。
- **预演**（插件注册表页，Alt+P；网页界面与手机端 App 相同，由电脑算出：`POST /api/plan`）：输入或勾选 `plugin[@version]`，选择在何处使用，点预览。预览只读，显示插件、版本、生效版本、环境变量、冲突、无法执行的项与命令。应用后作为一次运行排队，可取消，完成后可撤销。网页界面与手机端 App 从注册表的**预演**按钮打开（按钮计数卡片图标*加入预演*选中的插件），也可从命令面板（*预演安装计划*）打开；它们说与桌面端相同的话（`planTitle` 及其系列键），网页界面用面板、手机端用对话框，字段与预览是两步（*预览*向前、*返回*往回，各按[动效](design-system.md#动效)里的 shared axis），运行的任务都结束之后它们说*已完成 N 条命令。*并带撤销，此时显示的是别的环境时也一样，这是它们从本来就在读的任务列表里看到的（手机端 App 在运行结束时不在前台，回来后也只说一次），所以不再向电脑多问什么。计划的撤销按相反的顺序撤回已成功的命令所做的事，电脑说不准效果的命令（之前的状态没有读到、之前用的版本无法原样写回（例如 `.vfox.toml` 或 `.tool-versions` 里只写一部分（`22`）或用别名的版本）、一次安装添加了不止一个版本、`use` 设定的值其后被改过或读不出来（这样的 `use` 可能还指着的版本，它的安装和插件也一并保留）、vfox 不接受的名字）原样保留，因为猜错会拿走人原有的东西。`use` 写下的正是原来的版本（例如项目要求但还没安装的版本）则不在此列：除了它略去的 `--unlink` 之外没有要撤回的东西，而 `--unlink` 会放回去。写回任何东西之前它会重新读一次 `use` 设定的值，绝不覆盖之后的改动（同一处另有排队或运行中的 `use` 时，以它将写的值代替现状，是预演设定的值就排在它之后撤回）；桌面端在主线程之外读取，期间提示*正在撤销…*（`undoRunning`）。它用原因点名这些命令（`planUndoSkipped`、`planUndoSkip`、`planUndoSkipUnknown`、`planUndoSkipUnwritable`、`planUndoSkipAmbiguous`、`planUndoSkipChanged`、`planUndoSkipUnread`、`planUndoSkipInUse`，名字用 vfox 自己的话），只列前四条，其余写作*另有 N 条*（`planUndoSkipMore`），这样一条留到被关掉的消息不会比窗口还高；提示条一直留到被关掉，即使其余的已被撤回；撤销发现没有可撤回的内容时会这样说（`planUndoneNothing`，例如那些版本本来就在），一次撤销处理过每一条已成功的命令之后，再撤销会被拒绝（`refusalPlanUndone`）。撤销排的每一个卸载和移除插件，轮到自己时都会再查一次：版本那时是当前全局版本、插件还装着任何版本（移除插件会把它们一起删掉），或这次运行里的 `use` 仍指着它时，任务不执行任何命令就失败（`not run: it is still in use`，读不到时为 `not run: it could not be checked`）。
- **编辑器**（设置，项目上按 Alt+E）：命令以文件夹作为最后一个参数。
- **备份**（设置）：导出不含密钥、设备与其他环境的设置，写入的文件是整个替换或原样不动，所以覆盖上一次的导出时不会留下写了一半的文件。导入先用设置页的词显示变更（它的标题、`#RRGGBB` 写的颜色、开或关、语言用它自己的名字），只增不删。应用时按设置那一刻的样子导入，所以对话框开着时别的设备改的东西仍在；导入没能保存时也提供撤销，设置在此之后又变了时，撤销什么也不做，并说明设置已经变了。
- **更新内容**（设置的更新行；网页端是*关于*里的版本行，电脑的回答在页面显示之后才到时，这一行长出）显示该发行版的说明。
- **which**：当 shell 实际运行的不是该版本时，SDK 页会说明运行的是哪个程序。
