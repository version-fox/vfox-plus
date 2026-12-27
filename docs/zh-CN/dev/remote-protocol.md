# 远端协议

> [English](../../en/dev/remote-protocol.md)

本文规定给其他设备用的服务器（`mygo/pair`，应用在设置要求时运行）的 HTTP 接口：Docker 网关（`mygo/gateway`）
与手机端应用（`mygo/phone`）都按它编程。这个服务器只提供 API；网页界面是一个由网关提供的单页面
（见[网页界面](#网页界面)）。实现在 `mygo/pair/pair.go`（`Server`）、`host.go`（`Host`）、`web.go` 与 `webapi.go`。

## 概念

- **配对链接**是一次性 URL `/auth/connect/<token>`。令牌一次性有效，5 分钟后过期。
  持有链接的设备向它发 `POST` 来配对：服务器对 `POST` 返回 `204 No Content` 和 `Set-Cookie: vfox-plus-session=<session>`（`Secure`、
  `HttpOnly`、`SameSite=Lax`），不再重定向，因为这个服务器并不提供可以前往的页面（见[网页界面](#网页界面)）。
  在浏览器里打开链接不会配对任何设备（见[配对](#配对)）。链接由应用生成：设置里的*配对手机*给网络中的设备，设备把链接交给网关，或扫描它的二维码。
- **会话** cookie 认证除 `/auth/connect/*` 外的所有路由。会话自配对或自续期（`POST /api/session/renew`，见[设备](#设备)）起
  有效 24 小时；设备被撤销、其他设备被关闭或端口变化、应用退出或重新启动时，会话会提前结束。已结束的会话返回 401，需重新配对。
  链接和会话按电脑的挂钟时间计时：电脑睡眠的时间也算在内，所以本应在夜里结束的会话，在电脑早上醒来时已经结束（Go 用单调时钟比较两个
  `time.Now` 的读数，而 Linux 的单调时钟在睡眠时停止，所以服务器取时间时去掉了这个读数）。
- 已配对的设备能以运行 vfox+ 的用户身份在电脑上运行程序：`POST /api/plugins` 从任意 URL 添加插件，而插件是 vfox 运行的
  Lua 程序；与网关配对的浏览器还能让网关连接它的容器能到达的任何地址（见[网关](#网关)）。配对一台设备就给了它这么多，桌面和
  网页界面的设置在允许其他设备之前的询问会说明这一点；已配对的设备添加插件时，电脑不会再询问。添加插件、安装插件带来的版本，
  正是其他设备的用处，而插件无论怎样添加都是 vfox 运行的代码，所以电脑上再问一次，比配对之前的那次询问多不了什么。
- 决定运行哪个程序的设置只在电脑上修改：运行环境的 `vfoxExecutable` 与 `extraEnvironment`，此后运行的每个任务都用它们启动
  vfox。`PUT /api/settings` 对改动其中任一项的请求回答 403 `changeOnComputer`（见[设置与 vfox 配置](#设置与-vfox-配置)），
  网页界面和手机端 App 显示这两项，但不提供修改的办法。电脑前的人在电脑自己的设置里修改它们；在电脑上先问一句再让其他设备
  修改，只是请这个人同意自己就能做的事，而且点一下就过去了。插件配置档案列出的变量（例如它的镜像）仍可从已配对的设备设置
  （`PUT /api/sdks/<name>/variables`，见 [SDK 详情](#sdk-详情)）：档案指明每个键，改变程序查找位置或加载内容的键（`PATH`、
  `LD_PRELOAD`、`NODE_OPTIONS`）不能由档案列出，值也按变量的类型检查：地址、它的某个取值，或一行短文本。从设备安装 vfox
  （[安装 vfox](#安装-vfox)）会让运行环境使用它装好的 vfox：这是电脑核对过摘要的 vfox 发布版，放在电脑选定的路径上。
- 写操作路由另外拒绝浏览器的跨源请求，用 `net/http` 的跨源保护：`Sec-Fetch-Site`
  不是 `same-origin`（或 `none`），或没有该头时 `Origin` 的主机与所请求的主机不同，
  返回 403。两个头都不带（如 curl）的请求凭会话 cookie 直接放行。路由不接受的方法返回 405，不论来源。
  有一个测试以其他站点页面的身份，把每个非安全方法（`POST`、`PUT`、`PATCH`、`DELETE`）发给这个服务器和网关的每条路由：
  它从服务器本身取得路由，并有一张会改变状态的请求表，因此新增的路由在表中写明它改变什么之前，这个测试都会失败
  （`mygo/pair` 与 `mygo/gateway` 中的 `crossorigin_test.go`）。
- **远端服务器**是发布的构建里唯一的服务器（端到端构建还会为工具启动一个回环服务器），它的应用状态只与应用共享（见[架构](architecture.md#远端前端)）。它在 `webRemote`
  开启时监听 `0.0.0.0` 和设置 `webPort`（默认 8369）的端口，仅 HTTPS。关闭该设置会关掉服务器和它持有的所有连接；
  会话随之结束，端口变化时也一样。重启应用后配对不保留。
- 网页界面可以读取并修改其他设备如何连接、应用在没有窗口时是否继续运行，也可以退出应用
  （`/api/web`、`/api/quit`）。

## 配对

| 方法与路径 | 认证 | 含义 |
| --- | --- | --- |
| `POST /auth/connect/<token>` | 令牌 | 消费令牌、种会话 cookie，应答 `204 No Content`（不重定向）。无效、已用或过期令牌返回 403。 |
| `GET /auth/connect/<token>` | 无 | 一个说明这个链接是什么的页面：链接可用时 `200`，不可用时 `403`。它不用掉链接，也不种 cookie；`HEAD` 也一样。 |
| `GET /api/token` | 会话 | 为第二个浏览器增发一次性配对链接：`{url}`，按调用方 host 渲染。用这个链接配对的设备会被记为由调用方邀请（见[设备](#设备)）。来自其他站点的请求（`Sec-Fetch-Site` 既不是 `same-origin` 也不是 `none`，或 `Origin` 的主机不是本机）返回 `403` `crossSite`，也不生成链接：别的站点的页面用不掉开着的链接。其他方法返回 `405`，不生成链接。回答带 `Cache-Control: no-store`：缓存若留住它，下一个请求拿到的就是一个已经用掉的链接。 |

只有 `POST` 会配对设备并用掉链接，客户端发的也正是它：手机端应用、网关和仓库里的工具。`GET` 或 `HEAD` 是在浏览器里打开链接时
浏览器发的，也是链接预览机器人、邮件或聊天软件的扫描器发的：它们得到一个小页面，说明这是 vfox+ 的配对链接，粘贴到手机端应用或网关里
才会配对，在浏览器里打开它不会有任何作用；链接无效、已用或过期时，页面说明它无法使用，以及到哪里生成新的。页面同时用英文和简体中文
书写，各部分标明自己的语言，因为服务器不知道读它的人读哪种语言；页面不提令牌，带 `Cache-Control: no-store`，它的
Content-Security-Policy 不允许加载、运行、提交或嵌入任何东西。不论发多少次，它们都不会配对任何设备、不种 cookie，也不用掉链接。
其他站点的页面让浏览器发出的 `POST`，与所有会改变状态的请求一样被拒绝，返回 `403` `crossSite`，也不用掉链接：持有链接的页面
不能让显示它的浏览器配对。其他方法返回 `405`，`Allow: GET, HEAD, POST`。

设置里的配对二维码是远端服务器的配对链接，链接里带本机在某个网络上的地址（`Host.RemoteLink`），
画成二维码（`mygo/pair.QRMatrix`；网页界面的页面通过 `POST /api/web/pairing` 拿到 SVG 形式），
供手机端应用从照片或图片中读取，免去输入。其他设备默认关闭：设置在把电脑开放给网络之前先要求确认。

## 设备

服务器认得每台与它配对的设备，用列表给出的 ID 区分，并在被要求时结束某台设备的访问。

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/devices` | 会话仍有效的设备，先配对的在前：`{devices: [{id, kind, name?, address?, pairedAt, lastSeenAt, expiresAt?, invitedBy?, current}]}`。 |
| `DELETE /api/devices/<id>` | 撤销一台设备（需同源）。它的会话立即结束，它邀请过的设备（直接邀请或经由别的设备）的会话、这些设备生成的配对链接以及它们读取的流也一并结束。应答 `{revoked: [id, …]}`，即结束了的那些；没有这个 ID 的设备返回 404 `noSuchDevice`。设备可以撤销自己：它的下一个请求返回 401。 |
| `POST /api/session/renew` | 把调用方的会话换成新的（需同源）：应答 `204 No Content`，带新会话的 cookie，与配对的应答相同。新会话自此刻起有效 24 小时，设备在列表里仍是同一台。旧会话还会被接受十分钟（见下文），之后结束。没有有效会话的请求返回 401。 |

续期可以再问一遍。服务器把被续期换下的会话保留十分钟，但不超过它本来能有效到的时间：这十分钟里它对所有路由都仍是这台设备的会话，
带着它的续期得到的是第一次续期所生成的那个会话，而不是另一个。所以没收到应答的设备（连接断了、隧道抖了一下、请求超时）可以继续用
手里的会话，在及时再问时得知新会话。一台设备只有最近一次续期的会话和它之前的那个，不会更多：用较新的会话续期会立即结束较旧的，
撤销设备则两个都结束。十分钟一过，旧会话就返回 401，没来得及得知新会话的设备要重新配对。

十分钟是客户端自己重试所需的时间。网关等应答 20 秒，五分钟后再问一次，所以它的第二个请求在第一个之后 5 分 40 秒内到达电脑，
比宽限期结束早 4 分 20 秒，网关的一个测试保证这一点。手机在前台时每半分钟再问一次，每次最多等 10 秒：能试 15 到 20 次。
续期会换掉会话的值，旧值再多有效十分钟：设备每六小时续期一次时，一个值至多有效 6 小时 10 分钟，而不是会话的一整天。
要让离开了的设备（刚续期就睡眠的计算机、应答到达前应用就结束了的手机）也够用，宽限期得有几个小时，旧值就会在它那一天的大部分时间里
都有效：续期等于什么也没换。这样的设备要重新配对；这需要丢失一个应答，而设备每六小时、以及手机每次回到前台时才续期一次。
转入后台的手机照样会读完正在进行的续期的应答（见[手机端应用](#手机端应用)）。

一台设备长这样：

```json
{"id": "9f2c41d0a7b3e586", "kind": "phone", "name": "Pixel 9", "address": "192.168.1.20",
 "pairedAt": "2026-12-01T09:00:00Z", "lastSeenAt": "2026-12-01T10:15:00Z", "expiresAt": "2026-12-02T09:00:00Z",
 "invitedBy": "c01d7e4a52b9f368", "current": false}
```

- `kind` 是 `browser`、`gateway`、`phone` 或 `other`；配对时的请求说了更多信息的话，`name` 会写出来：浏览器是浏览器与系统
  （`Firefox · Windows`），手机是型号。它在各种语言里都一样，只含可显示的字符，至多 64 个字符。两者都来自配对链接那次请求的
  `User-Agent`：`vfox-plus-gateway` 是网关，`vfox-plus-phone/<version> (<model>)` 是手机，`Mozilla/…` 是浏览器，其余都是
  `other`，以其产品名为名称。属于前两种的客户端要这样自报家门；网关就是这样做的。
- `address` 是设备配对时的来源地址。`pairedAt`、`lastSeenAt` 与 `expiresAt` 是 UTC 时间；`expiresAt` 是会话不续期就结束的时间，
  会话与服务器同寿时省略。`lastSeenAt` 是设备最近一次请求的时间，也是它的事件流最近一次心跳的时间。
- `invitedBy` 是用其链接配对本设备的那台设备的 ID，电脑生成的链接则省略。那台设备可能已不在列表里，因为它自己的会话已经结束：
  会话结束的设备，只要它邀请的设备仍在配对、或它生成的链接尚未使用也未过期，就仍留在记录里（不列出），这样撤销祖先时仍能波及留下来的设备。
  `current` 对发出请求的设备为 true。
- 设备配对或被撤销时，`web` [事件](#事件)会告知。

撤销是提前结束会话的办法。桌面的设置会这样做（*已配对设备*里的*撤销*），任何已配对的设备也可以通过这条路由做到：已配对的设备
本来就拥有这个界面，凭它就能在电脑上运行程序（见[概念](#概念)），撤销另一台设备并不会让它多得到什么。

## 网页界面

这个服务器不提供页面。网页界面是一个单页面，无外部请求、资源全内联，由网关在 `GET /app` 提供
（见[网关](#网关)）。它遵循[设计系统](design-system.md)（种子色、形状、动效），图标为内联 SVG，
颜色取自应用的[配色](#配色)，并调用本文规定的路由。本服务器对 `/`、`/app` 与 `/manifest.webmanifest` 都返回 `404`。

页面的 Web 应用清单同样由网关提供：网关上的 `GET /manifest.webmanifest`（无需会话）给出
`application/manifest+json`，`Cache-Control: no-cache`：`name` 与 `short_name`
为 `vfox+`，`id` 与 `start_url` 为 `/app`，`scope` 为 `/`，`display` 为
`standalone`，颜色取自页面，图标只有一个：favicon，尺寸 `any` 的 SVG data URI。
Chromium 系浏览器据此提示把网页界面安装为应用。它无需会话，因为只写明应用名
与起始页，而且浏览器可能不借助链接它的页面就处理清单（规范提到了从同步服务安装），
那时没有会话 cookie。

## 运行环境

vfox 运行在电脑上，以及电脑能进入的[运行环境](environments.md)中：WSL 发行版、开发容器，以及用户在桌面应用中添加的 [SSH 主机](environments.md#ssh-主机)。这些路由列出并连接 SSH 主机；只有桌面应用能添加、编辑和移除它们。下文关于 vfox 的路由都是电脑本身的。每个其他运行环境在 `/api/environments/<id>/` 下有这些路由，ID 做 URL 编码。

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/environments` | 运行环境列表，电脑本身在前，其后是上一次[发现](environments.md#发现)找到的环境，最后是 SSH 主机：`{environments, discovering}`。 |
| `POST /api/environments/refresh` | 重新查找（需同源）并返回列表；超过两分钟返回 `504`。无法工作的 vfox（包括电脑本身的）会在后台重新检查。 |
| `POST /api/environments/<id>/start` | 启动未运行的环境，或连接 SSH 主机（需同源），运行后返回列表。失败返回 `502` 与 `{"error": "…"}`；电脑本身和未知 ID 返回 `404`。 |
| `/api/environments/<id>/inventory`、`…/sdks/<name>/…`、`…/projects`、`…/projects/install`、`…/scene`、`…/system`、`…/shells`、`…/doctor`、`…/doctor/ignore`、`…/notices`、`…/tasks`、`…/tasks/…`、`…/plugins`、`…/settings`、`…/config`、`…/storage` | 该环境中与下文同名路由相同的路由。未知 ID 返回 `404`。 |

`start` 连接需要密码、密钥口令、键盘交互式回答、是/否确认或触摸安全密钥的 SSH 主机时，桌面会显示原生提示，请求等待回答，最长两分钟。轻量模式下窗口已关闭时，桌面会重新打开窗口来显示提示。回答在电脑上输入，不放进此 HTTP 请求，也不会保存。网页和手机连接同样如此；取消提示会使启动失败。已连接的主机[共享连接](environments.md#共享连接)丢失后，某个请求需要它时可能再次询问，该请求同样等待回答。

一个运行环境为 `{id, kind, name, detail?, project?, running, starting?, vfox?, failure?}`，例如 `{"id": "wsl:Ubuntu", "kind": "wsl", "name": "Ubuntu", "running": true, "vfox": {…}}`：`kind` 为 `local`、`wsl`、`container` 或 `ssh`；电脑本身的 `name` 为空，客户端称之为*这台电脑*；`detail` 是容器的镜像（前面带运行它的 Docker 所在发行版），或 SSH 主机带端口的目标；`project` 是其项目文件夹；SSH 主机的 `running` 表示已连接，`starting` 表示正在连接；`vfox` 与[总览](#总览)中的相同，在有请求问过该环境的 vfox 后才出现。

`failure`（`{reason, command?, message?}`）说明电脑为何无法访问某个 SSH 主机：未连接时是最近一次连接失败的原因，连接后是此后无法检查 vfox 的原因。`reason` 是一种 [SSH 失败类型](environments.md#连接)（`authentication`、`unknownHostKey`、`changedHostKey`、`unreachable`、`unsupported`、`noClient` 或 `failed`；客户端把不认识的值当作 `failed`），`command` 在电脑的终端里连接该主机，`message` 是 ssh 或主机的原话。SSH 主机启动失败时返回的 `error` 用英文说明同样的内容，供不认识 `failure` 的客户端使用。

其他运行环境的清单会先连接该环境。无法运行 vfox 的环境（未运行、没有 vfox 或 vfox 无法工作）返回空的各节与 `complete: true`，原因在 `vfox` 中。vfox [过旧](environments.md#运行环境中的-vfox)时（电脑本身也一样），`POST …/tasks` 与 `POST …/plugins` 返回 `400` 与原因，其他需要旧版所缺功能的请求按 vfox 失败返回其错误（`502`）。

## 总览

`GET /api/inventory`（会话）一次返回已安装 SDK、插件仓库与 vfox
配置。每节自带加载与错误状态，与桌面界面一致。加载过的内容会保留；`?refresh=installed` 与 `?refresh=registry`（各界面的刷新按钮用它们，可以只带一个或两个都带）先重新加载那一节再回答，`?refresh=config` 重新读取 vfox 的配置（终端里可能改过）：

```json
{
  "vfox": {"availability": "unknown|checking|ready|outdated|notFound|broken|stopped", "version": "1.1.1", "error": "",
    "activations": [{"shell": "bash", "name": "Bash", "kind": "startup", "file": "~/.bashrc", "command": "eval \"$(vfox activate bash)\""}]},
  "installed": {"loading": false, "value": [{"Name": "nodejs", "Versions": ["24.11.1"], "Current": "24.11.1", "HasCurrent": true,
    "Marks": {"24.11.1": {"Aliases": ["lts"]}}}]},
  "registry": {"loading": false, "value": [{"Name": "nodejs", "Homepage": "https://…", "Official": true}]},
  "config": {"loading": false, "value": [{"Key": "proxy.enable", "Value": "false"}]},
  "complete": true,
  "features": ["installCopy", "restoreClearedTasks", "ignoreFindings", "moveStorage", "taskTaken"]
}
```

字段名沿用 Go 模型（`core.InstalledSdk`、`core.AvailablePlugin`、
`core.ConfigEntry`）。`Marks` 是 `vfox list` 在版本名之外对版本的说明，没有可说的内容时省略：`LinkedTo` 是链接版本指向的文件夹，
`CopyOf` 是副本所拷贝的版本，`Aliases` 是别名。保存列表或表格的配置项（如 `diagnostics.ignore`、`path.preserve` 与
`aliases`）带 `"List": true`（否则省略）：vfox 无法设置它，客户端只提供重置。`complete` 表示三节是否都在加载超时（2 分钟）内完成。加载失败的一节（如电脑离线时的插件源）3 秒内不再重试，其间的请求得到同一个失败。`activations` 是运行 vfox 的那台电脑上
各 shell [激活 vfox](vfox-cli-contract.md#激活-shell) 的方法，该用户的 shell 排在最前（`vfox.Activation`）：`kind`
为 `startup`（命令写入 `file`）、`once`（运行一次）或 `script`（命令给出 `url` 处脚本应放入的目录）。

`features` 列出客户端无法靠尝试得知的能力，因为旧版服务端会像听懂了一样回答：`installCopy`，带 `as` 的安装生成副本（旧版忽略
`as`，按版本本名安装）；`restoreClearedTasks`，`POST /api/tasks/finished/restore` 能撤销清除；`ignoreFindings`，健康检查结果可以
忽略（`/api/doctor/ignore`）；`moveStorage`，已装版本可以移动；`taskTaken`，任务响应带上命令移除的值，`GET /api/tasks/<id>?wait=taken`
会等到它读完。清单里没有列出的，客户端不提供。

## SDK 详情

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/sdks/<name>/info` | 插件元数据（`core.PluginInfo`）：`{Name, Version, Homepage, InstallPath, Description}`。未知插件 404；vfox 失败 502。 |
| `GET /api/sdks/<name>/versions[?search=<value>]` | 可安装版本（`core.AvailableVersion[]`）：`{Version, Note, HasNote, Additions: [{Name, Version}], Installed}`。不带 `search` 时，插件列出用户所做的选择（`PUT .../search` 保存的；没做选择则是插件的默认值）。`search` 是插件[配置档案](#插件配置档案)里某个选择项的值（`java` 是发行版的简称，或 `all`），仅对这一次请求成为 `vfox search` 的参数；未知的值，以及没有此类选择的插件收到任何值，都回答 400。有档案的插件，每个版本还带 `parts`（拆开的名称：`{version, source: {value, name: {en, zh}}, flavors}`）与 `facets`（`{<维度 id>: [值]}`，为空时省略），这样页面不需要自己的规则。搜索可能耗时数秒；超时 504。 |
| `GET /api/sdks/<name>/profile` | 插件的配置档案，见下。没有档案的插件回答 404。 |
| `PUT /api/sdks/<name>/search` | 选择插件列出什么：`{value}`，档案里某个选择项的值；插件的默认值也是一个选择，空值即默认值。应用把选择保存在设置里，从此插件列出的就是它，各个界面一致，重启后仍在。回答 `{value}`，即现在的选择。未知的值与没有 value 的请求体回答 400，搜索不带参数的插件（以及没有档案的插件）回答 404。已生效却无法保存的选择回答 500 `settingsNotSaved`。 |
| `GET /api/sdks/<name>/aliases` | 版本别名（`vfox.VersionAlias[]`）：`{sdk, alias, target, display}`。超时回答 504。 |
| `GET /api/sdks/<name>/path?version=<version>` | 某个已安装版本所在的目录（`vfox info <name>@<version>`），供用户复制：`{path}`。未安装的版本回答 404 `noSuchVersion`，vfox 不接受的版本回答 400 `invalidVersion`；vfox 失败 502，超时 504。 |
| `GET /api/sdks/<name>/detect` | 插件找到、vfox 还不知道的本机安装，不链接任何东西（见 [CLI 契约](vfox-cli-contract.md#机器上的-sdk)）：`[{version, path, note?}]`。不能查找的插件回答 404；vfox 失败 502 与 `{"error": "…"}`。每次都重新查找，[系统里的 SDK](#系统里的-sdk) 保留结果。链接其中一个是带其 `version` 与 `path` 的 `link` 任务。 |
| `GET /api/sdks/<name>/directories?version=<version>` | 插件为已安装版本报告的 include 与 lib 目录（`vfox include-path` 与 `vfox lib-path`，见 [CLI 契约](vfox-cli-contract.md#命令)）：`{include, lib}`，插件没有报告的一项为空；只有档案里 `capabilities.paths` 为 true 的插件会报告。vfox 不接受的版本回答 400 `invalidVersion`，vfox 失败 502，超时 504。 |
| `PUT /api/sdks/<name>/variables` | 设置档案里列出的一个环境变量：`{key, value}`，值为空即取消。插件不读取的变量、它不接受的值与没有 key 的请求体回答 400 并附原因，没有档案的插件回答 404。值会加入设置里的额外环境，已生效却无法保存的值回答 500 `settingsNotSaved`。值在变量的 `unvetted` 列表里时，客户端先展示并询问，再发送。其他设备就是这样设置变量的：额外环境作为整体只在电脑上修改（见[概念](#概念)）。 |

### 插件配置档案

`GET /api/sdks/<name>/profile` 回答应用对该插件了解的内容（见[插件配置档案](profiles.md)；档案如何查找、哪些部分靠推断见[架构](architecture.md#插件配置档案)）。
每段文字都有两种语言，`{"en": …, "zh": …}`（`zh` 与 `en` 相同时省略），页面按自己的语言设置选择：

```json
{
  "plugin": "java",
  "search": {"label": {"en": "Distribution", "zh": "发行版"}, "default": "open", "current": "tem",
             "choices": [{"value": "tem", "name": {"en": "Temurin"}, "maker": {"en": "Eclipse Adoptium"}, "aliases": ["temurin"], "popular": true}]},
  "shorthands": [{"name": "21-tem", "meaning": {"en": "The newest Temurin 21", "zh": "最新的 Temurin 21"}}],
  "variables": [{"key": "VFOX_JAVA_GITHUB_MIRROR", "label": {"en": "GitHub mirror"}, "help": {"en": "…"},
                 "kind": "url", "presets": [{"value": "https://gh-proxy.org/", "name": {"en": "gh-proxy"}}], "example": "https://gh-proxy.org/", "value": ""}],
  "legacyFiles": [".sdkmanrc"], "legacyStrategy": false,
  "facets": [{"id": "support", "label": {"en": "Support"}, "values": ["LTS"]}],
  "guide": {"en": "…"}, "tips": [{"en": "…"}], "docs": [{"title": {"en": "Versions and names"}, "url": {"en": "https://…"}}],
  "capabilities": {"detect": true, "paths": false},
  "installed": {"21.0.12.1+1-tem": {"version": "21.0.12.1+1", "source": {"value": "tem", "name": {"en": "Temurin"}}, "flavors": []}}
}
```

`variables[].value` 是 vfox 现在运行时用的值，`installed` 把已安装版本的名称拆开。`search.current` 是插件现在列出的选择项的值。
变量的 `kind` 是 `url`、`choice`、`toggle`（带 `on` 与 `off`，空的 `off` 表示取消变量）或 `text`；`unvetted` 列出来自应用未内置档案的值。
`capabilities.detect` 为 false 表示插件无法检测本机已装的版本，这时客户端不去查找（`detect`），也不提供 `linkDetect`；缺少 `capabilities` 时客户端按 true 处理。`capabilities.paths` 为 true 表示插件会报告版本的 include 与 lib 目录（见上面的 `directories`），缺少时按 false 处理。
旧版应用发送的 `naming`，新客户端会忽略。

用别名添加的插件（`vfox add --alias coffee java`）在 `/api/sdks/<name>/…` 的每个路径里都以别名称呼，并带有它所自出插件的档案：
服务器用 `vfox info` 问出它是哪个插件。它的搜索选择以别名为键保存。

## 任务

任务生命周期：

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
    accTitle: 任务生命周期
    accDescr: 任务先排队、再运行，最终为 succeeded、failed 或 cancelled；排队中的任务也可取消。
    direction LR
    [*] --> queued: POST /api/tasks
    queued --> running: 轮到它
    queued --> cancelled: 取消
    running --> succeeded: exit code 0
    running --> failed: 无法启动，或<br/>exit code ≠ 0
    running --> cancelled: 取消，<br/>进程被终止
    succeeded --> [*]
    failed --> [*]
    cancelled --> [*]

    classDef wait fill:#E4E0FF,stroke:#5A4BE8,color:#1E1470,stroke-width:1.5px
    classDef busy fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef good fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px
    classDef bad fill:#FFDAD6,stroke:#BA1A1A,color:#410002,stroke-width:1.5px
    classDef stop fill:#ECEBF3,stroke:#8E8BA8,color:#2B2840,stroke-width:1.5px
    class queued wait
    class running busy
    class succeeded good
    class failed bad
    class cancelled stop
```

每个运行环境同一时刻只跑一条变更命令，其余排队，不同环境之间并行。队列是进程内的，每条任务还在
vfox 进程运行时另持跨进程文件锁，两个用户的应用、或两个设置文件夹的应用共用一个 vfox 数据目录时变更依然串行：
对其命令可能改动的每个 vfox 数据目录各一把（其他环境的任务在环境里有 `flock` 时于环境内用它拿；见[架构](architecture.md#窗口与轻量模式)），
以及所在环境在设置旁的锁（电脑本身为 `tasks.lock`，其他环境为 `tasks-<哈希>.lock`）。任务在另一个进程持有其中某把锁时等待它，
此时显示为 `running`，没有进程；取消它会结束等待，它以 `cancelled` 结束，没有 `startedAt`，因为它的命令从未启动。
已在排队或运行的命令不会重复排队，但仅限它
是该插件上最后一条命令时：该插件上另一条命令之后再请求它，会再排一次，这样以用户最后的选择为准（使用 20、使用 22、再使用 20，
结果是 20；安装、卸载、再安装，结果是已安装）。没有插件的命令（如更新全部插件）对每个插件都算。

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/tasks` | 列出该环境的任务，最新在前，每条带最新 50 行日志。安装任务带 `stage`，见 [场景](#场景)。电脑本身的路由加 `?environment=all` 列出所有环境的任务。 |
| `POST /api/tasks` | 在该环境启动任务：`{operation, sdk?, version?, scope?, source?, alias?, path?, force?, yes?, use?, reinstall?, as?, unlink?}`。项目作用域 `use` 的 `unlink` 要求 vfox 不创建符号链接。201 返回该任务。 |
| `GET /api/tasks/<id>[?wait=taken]` | 单条任务，带最新 500 行日志。`wait=taken` 等待移除值的命令读取完（或请求超时）。电脑本身的路由（连同下面三个）接受任意环境的任务，其他环境的路由只接受它自己的。 |
| `GET /api/tasks/<id>/log` | 失败任务保留的完整日志，纯文本（未保留返回 404）。 |
| `POST /api/tasks/<id>/cancel` | 取消排队或运行中的任务。 |
| `POST /api/tasks/<id>/retry` | 重跑已结束的任务；它的重试已在排队或运行时，回答那个任务。任务所在环境的 vfox 过旧时，无论走哪个路由都以 `vfoxOutdated` 拒绝。 |
| `DELETE /api/tasks/finished` | 把该环境已结束的任务移出列表，电脑本身的路由加 `?environment=all` 移出所有环境的：`{cleared: true, clearing}`，`clearing` 是这次清除的编号，没有可清的时为 0。运行中被取消的任务，进程结束（此时才有 `finishedAt`）后才算已结束，在那之前留在列表里。 |
| `POST /api/tasks/finished/restore[?clearing=<编号>]` | 撤销一次清除（需同源），范围是该环境；电脑本身的路由加 `?environment=all` 时是所有环境：`{restored: <数目>}`。带 `clearing` 时只撤销那一次，此后又清除过则什么也不放回；不带时撤销最近一次。什么也没清除时客户端不提供撤销。清除的任务与失败任务的日志文件会保留到下一次真正清除了东西的清除，或应用结束为止。 |

任务形如（`environment` 是所属环境的 ID，电脑本身为 `local`；完整输出保留在磁盘上时带 `hasFullLog`）。队列把每个运行中的任务
完整输出落盘到系统用户缓存（`vfox-plus/tasks`），单文件封顶、只保留最新
20 个；仅失败任务保留，成功与取消的删除，被清除的已结束任务等到清除无法再撤销时连文件一起删：

```json
{"id": 3, "environment": "local", "operation": "install", "sdk": "nodejs", "version": "24.11.1",
 "commandLine": "vfox install --yes nodejs@24.11.1", "status": "running",
 "progress": 0.42, "createdAt": "…", "startedAt": "…",
 "log": ["…"], "droppedLines": 0}
```

失败的任务带 `errorMessage`，即 vfox 或电脑所说的话；失败有自己的原因代码时还带 `errorCode`（如 `planUndoRunInUse`，表示撤销因版本仍在使用而没有执行）。客户端按代码用自己的语言说出原因，遇到不认识的代码就显示 `errorMessage`，没有则不显示；比代码更旧的电脑不发 `errorCode`。

在项目文件夹里干活的任务（如 `project` 作用域的 `use` 与 `unuse`）带有 `path`，即该文件夹。`aliasSet` 与 `aliasUnset` 任务还带有 `alias`，即它所指的别名，任务标题会说出它。安装版本第二个副本的任务带 `copyOf`（来源版本），`version` 是副本的名称。
带 `unlink` 的项目 `use` 任务还会带 `unlink: true`。项目 `use` 成功后任务带 `wrote`：vfox 在项目文件里写下的版本，也就是命令所指名字对应的已安装版本（`22` 记为 `22.21.0`，别名记为它所指的版本）；没读到时省略，旧版电脑不带它。

拿走某个值的任务——`global` 作用域的 `unuse`、`aliasUnset`，或从项目移除工具的 `unuse`——带 `takenReady` 与 `takenKnown`。前者在电脑读完锁内的实际值前为 false，后者说明读取是否成功。`taken` 是读到的值：全局版本、别名所指的版本，或项目文件要求的版本。`takenKnown: true` 且 `taken` 为空，表示原本没有值；项目文件原来含 `unlink = true` 时，`takenUnlink` 也为 true。新版客户端等待读取完成后写回 `taken`，不再使用终端改动前页面显示的旧值；读取失败或电脑已找不到任务时，不会恢复旧值。重试会在运行时重新读取。旧版服务端不带这些字段，客户端保留旧行为。

操作：`install`（sdk + version，可选 `use` 装后即用、`reinstall` 全新重装；或 `as`，给这个版本的第二个副本起名（`vfox install --as`），与 `reinstall` 不能同用）、`uninstall`（sdk + version）、`use`
（sdk + version，`global` 作用域，或带某个[已列出项目](#项目) `path` 的 `project` 作用域；项目 `use` 可加 `unlink` 以要求 vfox 不创建符号链接）、
`unuse`（sdk，`global` 作用域（请求不写作用域时也是它），或带某个已列出项目 `path` 的 `project` 作用域——请求说不出跑 vfox 机器上的其他目录）、
`add`（`source` 为插件源里的插件名或远端 URL，+ 可选 `alias`；本地路径拒绝）、
`remove`（sdk）、`update`（sdk，空即 `--all`）、`link`（sdk + version + `path`，可选 `force`）、
`linkDetect`（sdk，可选 `yes`）、`aliasSet`（sdk + alias + version）、
`aliasUnset`（sdk + alias）、`doctorAdopt`（可选 sdk + version）、`migrate`（`path`，一个绝对路径的文件夹，vfox 把已安装版本移到那里并从此使用它，见[版本放在哪里](vfox-cli-contract.md#版本放在哪里)；相对路径回答 400 `notAbsolute`）、`addAndLink`（`source` 为插件源里的插件名，`links` 最多 100 个
`{version, path}`：先添加插件，vfox 添加成功后把每个目录链接为该版本，名称被占用时依次改用 `<版本>-system`、
`<版本>-system-2`……中 vfox 能接受的一个；回答的是添加插件的任务，链接是各自单独的任务。插件添加完成前再次请求，回答同一个
任务，各次请求的目录都会链接）。未知操作与缺字段回答 400。

应用先检查 `link` 的名称（vfox 回答期间会等待）：vfox 不接受的名称（`latest`，或字母、数字、`.`、`_`、`+`、`-` 以外的字符）、
插件别名占用的名称、已安装版本的名称，以及不带 `force` 时链接版本的名称，回答 400
并用英文说明原因，同时给出[代码](#错误)（`linkNameInvalid`、`linkNameInstalled`、`linkNameLinked` 或 `linkNameAlias`）。副本的名称（`as`）按同样的方式检查，且不能只由数字和点组成（`linkNameNumber`）。带 `yes` 的 `linkDetect` 链接找到的全部，没有这项检查：客户端用 `link` 逐个链接发现的安装。

## 系统里的 SDK

`GET /api/system`（会话）回答环境里 vfox 安装的版本之外有什么：每个已添加插件找到的安装（`vfox link --detect`，不链接任何
东西），以及因为 SDK 的命令在环境 PATH 上而可以添加的插件（`mygo/state/system.go`）。它像其他路由一样等待 vfox 检查
完成，但不等查找（可能很久）：它在后台开始需要的查找，回答当前已知的内容。知道得更多时[事件](#事件)说 `system`，客户端
再读一次。`?refresh=true` 全部重新查找，用于用户要求时：客户端发一次，之后读取不带它。

```json
{"vfox": {"availability": "ready", "version": "1.1.1", "activations": []}, "scanning": true,
 "plugins": [
  {"plugin": "java", "state": "done", "checkedAt": "2026-11-30T09:00:00Z",
   "found": [{"version": "21.0.4-ms", "path": "/opt/jdk-21", "note": "Microsoft JDK (LTS)"}],
   "skipped": [{"version": "17.0.12", "reason": "linked", "path": "/opt/jdk-17", "existing": "17-system",
                "message": "17.0.12: /opt/jdk-17 is already linked as 17-system"}]},
  {"plugin": "golang", "state": "failed", "error": "…", "checkedAt": "…",
   "found": [], "skipped": []},
  {"plugin": "mvn2", "state": "unsupported", "found": [], "skipped": [], "checkedAt": "…"},
  {"plugin": "nodejs", "state": "running", "found": [], "skipped": []}],
 "suggestions": [{"plugin": "python", "commands": [{"name": "python3", "path": "/usr/bin/python3"}]}],
 "outside": [
  {"plugin": "golang", "added": false, "commands": [], "installs": [
    {"version": "1.23.4", "name": "1.23.4", "path": "/usr/local/go", "sources": [{"id": "golang-org", "name": "go.dev"}]}]},
  {"plugin": "nodejs", "added": true, "commands": [], "installs": [
    {"version": "18.20.4", "name": "18.20.4", "path": "/home/u/.nvm/versions/node/v18.20.4",
     "sources": [{"id": "nvm", "name": "nvm"}], "note": "installed by nvm"},
    {"version": "18.19.1", "path": "/usr", "sources": [{"id": "apt", "name": "apt"}], "shared": true}]},
  {"plugin": "python", "added": false, "installs": [], "commands": [{"name": "python3", "path": "/usr/bin/python3"}]}]}
```

- `vfox` 同[总览](#总览)。只有 `availability` 为 `ready` 时才查找（[过旧](environments.md#运行环境中的-vfox)的 vfox 从不
  被询问，停止的环境不会被启动），否则 `plugins` 与 `suggestions` 为空。
- `scanning` 表示还有查找在运行或排队。同时只有少数插件在查找。
- `error` 说明为什么不知道已添加的插件，例如 `vfox list` 失败。
- `plugins` 是已添加插件，按清单顺序。`state` 为 `pending`（排队）、`running`、`done`、`unsupported`（插件不能查找：它的
  SDK 手动链接）或 `failed`。插件重新查找时，`found`、`skipped` 与 `error` 是上一次的结果。
- `found` 是 vfox 可以链接的安装，`skipped` 是 vfox 略过的，`reason` 为 `installed`（同名版本已安装）、`linked`（目录已
  链接为 `existing`，带 `path`）、`alias`（同名别名指向 `existing`）或 `other`，`message` 是 vfox 的原话。
- `suggestions` 是尚未添加、但其[档案](profiles.md)列出的命令在 PATH 上的插件，带每个命令及位置；用别名添加的插件在读过
  它的文件后算作已添加。添加它是以名称为 `source` 的 `add` 任务。查找方式是查看 PATH 的文件，在其他环境里用一段脚本。
- `outside` 按 SDK（按名称排序）汇总 vfox 不认识、可以链接的安装：插件找到的（`found`）和[档案](profiles.md#安装位置)
  所列其他工具安装位置里的（见[机器上的 SDK](vfox-cli-contract.md#机器上的-sdk)），以及未添加插件的命令。`plugin`
  是已添加插件使用的名称；`added` 为 false 时是 `addAndLink` 接受的名称。每个安装有 `version`（读不出时省略）、`path`、
  `sources`（每项含 `id` 和各语言通用的 `name`；`system`、`manual`、`installer` 和 `vfox`（只有插件发现）没有 `name`，
  由客户端按界面语言显示）、`note`，以及二者之一：`name`（链接时建议的版本名）或 `shared`（该目录除 SDK 外还有其他
  程序，客户端不提供链接）。旧版 vfox+ 的电脑不返回 `outside`，客户端改用 `found` 与 `suggestions`。

应用保留查到的结果，直到有变化：改变版本或插件的任务把涉及的插件标为过期，下一次请求用它们重新查找；vfox 可执行文件、
其配置或环境设置变化时全部丢弃。

## 终端

`GET /api/shells`（会话）回答环境里的终端、各自是否激活了 vfox 以及缺少哪些，即应用找到的结果（见
[查找 Shell](vfox-cli-contract.md#查找-shell)、[未安装的 Shell](vfox-cli-contract.md#未安装的-shell) 与
[激活状态](vfox-cli-contract.md#激活状态)）。这条路由只读：只有应用能在它自己的
机器上、经用户同意后为终端激活 vfox，其他设备只展示激活方法并复制命令。与[系统里的 SDK](#系统里的-sdk)一样，它不等查找
完成：什么都不知道时开始查找，回答当前已知的内容；有变化时[事件](#事件)说 `shells`。`?refresh=true` 重新查找。

```json
{"vfox": {"availability": "ready", "version": "1.1.1", "activations": []}, "loading": false, "loaded": true,
 "shells": [
  {"id": "pwsh:c:\\program files\\powershell\\7\\pwsh.exe", "family": "pwsh", "name": "PowerShell 7",
   "path": "C:\\Program Files\\PowerShell\\7\\pwsh.exe", "version": "7.5.4", "default": true, "vfoxShell": "pwsh",
   "kind": "startup", "file": "C:\\Users\\u\\Documents\\PowerShell\\Microsoft.PowerShell_profile.ps1",
   "command": "Invoke-Expression \"$(vfox activate pwsh)\"", "state": "active",
   "activatedIn": "C:\\Users\\u\\Documents\\PowerShell\\Microsoft.PowerShell_profile.ps1"},
  {"id": "wsl:Ubuntu", "family": "wsl", "name": "Ubuntu", "state": "unknown", "environment": "wsl:Ubuntu"}],
 "available": [
  {"id": "clink", "name": "Clink", "url": "https://chrisant996.github.io/clink/",
   "commands": ["winget install --id chrisant996.Clink -e"],
   "notes": [{"kind": "minimumVersion", "value": "1.3.10"}]}]}
```

- `vfox` 同[总览](#总览)。电脑之外的环境只在它的 vfox 回答时查找终端；电脑上的终端不论 vfox 状态都查找。
- `loading` 表示正在查找，`loaded` 表示已经找到过；`error` 说明最近一次查找为什么失败，`shells` 与 `available` 仍保留之前的
  结果。
- `available` 列出 vfox 支持而该环境缺少的东西，单独一个列表，不认识它的客户端不会显示任何新内容；旧版应用不回答它。每项为
  `{id, name, url, commands?, notes?}`：`id` 是 `bash`、`zsh`、`fish`、`pwsh`、`nushell`、`gitBash` 或 `clink`（仅 Windows，
  命令提示符缺 Clink 时），`url` 是官方页面，由客户端在自己的设备上打开（只接受 `http` 或 `https` 地址），`commands` 是用
  该环境包管理器安装它的命令，只有页面说明方法时没有。`notes` 的 `kind` 是 `minimumVersion`（vfox 支持 `value` 及以上版本）、
  `communityPackage`（软件包可能较旧）与 `microsoftRepository`（软件包在微软的仓库里，页面说明如何添加）。
- 终端为 `{id, family, name, path?, version?, default?, vfoxShell?, kind?, file?, command?, url?, state, activatedIn?,
  notes?, environment?}`：`family` 是 `pwsh`、`windowsPowerShell`、`cmd`、`gitBash`、`bash`、`zsh`、`fish`、
  `nushell` 或 `wsl`；`state` 是[激活状态](vfox-cli-contract.md#激活状态)之一；`kind`、`file`、`command` 与 `url` 说明
  怎样激活，同[总览](#总览)里的激活方式；`activatedIn` 是激活 vfox 的文件（终端并不读它时也给出）；WSL 发行版带它的
  `environment`。
- 提示为 `{kind, file?, command?, value?}`，`kind` 是 `executionPolicy`、`loginFile`、`mintty`、`globalOnly`、
  `clinkNotStarted`、`scriptMissing`、`unreadable`、`zdotdir` 或 `notOnPath`，由客户端用自己的语言说明。其中 `executionPolicy`、
  `loginFile`、`clinkNotStarted`、`scriptMissing` 与 `notOnPath` 让激活无法生效。`notOnPath` 表示 `file` 里的那一行按名字调用 vfox，而新开的
  shell 找不到它：`value` 是 vfox 所在的文件夹，`command` 是按路径调用它、用来替换的那一行。shell 的 `command` 就是应用写入的那一行：
  新开的 shell 按名字找不到 vfox 时，它按路径调用 vfox（见[约定](vfox-cli-contract.md#激活-shell)）。

## 安装 vfox

`GET /api/vfox/installer`（会话）回答环境里[安装 vfox](vfox-cli-contract.md#安装-vfox) 进行到哪里；尚无计划时先在后台开始
查找最新版本，`?refresh=true` 重新查找；只有它会越过失败重新查找，其他 `GET` 一直回答该失败，让每收到事件就重新读取的
客户端能得知它。`?version=1.1.1` 改为规划该版本的发布（按标签 `releases/tags/v1.1.1` 查找）而不是最新版，`?version=`
后面留空则回到最新版；不可能是版本号的词（除 ASCII 字母、数字与 `.-+` 之外的字符，开头的 `v` 不算）回答 400 `invalidRequest`，
有发布正在安装时再选版本也一样，回答 `installRunning`。这个选择持续一个计划的寿命（十分钟）、直到安装完成，或桌面的对话框再次
打开；不存在的发布与别的查找一样规划失败。`POST /api/vfox/installer`（会话、同源）带 `{"version": "1.1.1"}` 安装计划中的版本（版本号必须一致，否则
409），回答 202。两者都不等待：进展由[事件](#事件) `installer` 告知。旧版本 vfox+ 的电脑回答 404；`HEAD`（支持时回答
405）能在不启动任何操作的情况下得知这一点。

```json
{"vfox": {"availability": "notFound", "activations": [], "error": "…"}, "phase": "planned",
 "plan": {"version": "1.1.1", "page": "https://github.com/version-fox/vfox/releases/tag/v1.1.1",
          "path": "/home/u/.local/bin/vfox",
          "commands": [{"id": "script", "manager": "install script",
                        "script": "(cd \"$(mktemp -d)\" && curl -sSL … | bash -s -- --user --version 1.1.1)"},
                       {"id": "apt", "manager": "apt", "script": "echo … | sudo tee /etc/apt/sources.list.d/versionfox.list\n…",
                        "administrator": true, "unsigned": true}]}}
```

- `phase` 为 `idle`、`planning`、`planned`、`downloading`（知道大小时带 0 到 1 的 `progress`）、`writing`、`done` 或
  `failed`；`error` 用英文说明失败原因。`done` 之后环境使用 `plan.path` 处的 vfox，需要时写进其设置。
- `plan.path` 已有文件时 `plan.replaces` 为 true。`plan.commands` 是安装 vfox 的其他方式，供在环境的终端里运行，不需要管理员的
  在前（[约定](vfox-cli-contract.md#安装-vfox)列出了它们）：`id` 是方式的名称（`script` 为 vfox 的安装脚本，其余为 `homebrew`、
  `scoop`、`winget`、`apt`、`dnf`、`yum`、`aur`）；需要管理员的方式 `administrator` 为 true，客户端把它们收在“更多方式”后面；
  所添加的仓库不签名时 `unsigned` 为 true；脚本及其下载经由设置里的更新镜像时 `mirrored` 为 true；设置里的更新镜像不是 `https://`
  地址、安装脚本因而不经由它时，该脚本的 `mirrorLeftOut` 为 true：脚本取自 GitHub，客户端在脚本的说明下单独用一行说明这一点。
  为 false 的字段不发送。旧版本 vfox+ 不发
  `id`、`administrator` 与 `mirrored`，所以客户端照旧列出它的命令，不说它们不需要管理员；发这些字段而不发 `mirrorLeftOut` 的
  vfox+ 不说明它没有采用的镜像；不认识某个字段的客户端忽略它。
- 停止的环境不会被启动：在那里制定计划会失败。

## 健康检查

`GET /api/doctor[?sdk=<name>[&version=<version>]]`（会话）回答 vfox 与已安装 SDK 的健康状况，即 `vfox doctor --json`
的结果，去掉关于发问进程的检查项（见 [CLI 契约](vfox-cli-contract.md#健康别名与链接版本)）。超时回答 504，过旧的
vfox 回答 502。不带 `sdk` 的请求要的是桌面端与[通知](#通知)读取的整个环境的报告：报告正在读取时到达的请求等它读完，不再读一次；
读完之后到达的请求会再读一次，桌面端与其他设备也都会看到。请求等待期间报告被丢掉的（例如 vfox 不再可用，或环境被重新建立），
不会当作什么也没发现来回答：会再问一次 vfox，vfox 回答不了时按它给出的原因拒绝（502）。带 `sdk` 的请求只就那个插件问 vfox，不改变别的。

```json
{"ok": false, "findings": [{"id": "sdk.drift", "severity": "warn", "sdk": "flutter", "version": "3.47.7-x64",
  "message": "flutter@3.47.7-x64 has changed since vfox installed it (head: 9e4f1c0a6b7d… -> 7c1a2f9d0e8b…).",
  "detail": {"head": "9e4f1c0a6b7d8e2f3a4b5c6d7e8f9a0b1c2d3e4f -> 7c1a2f9d0e8b4a6c5d3e2f1a0b9c8d7e6f5a4b3c"},
  "hints": ["…"], "fix": ["vfox install --reinstall flutter@3.47.7-x64"], "ignored": false,
  "action": "reinstall"}]}
```

检查项为 `{id, severity, sdk, version, message, detail?, hints, fix, ignored, action, alias?, rule?}`；`severity` 为 `info`、
`warn` 或 `error`，`detail` 是检查看到的事实（如 `sdk.drift` 的每个变化事实 `<原值> -> <现值>`），`action` 是应用能为它
做什么，各界面一致（`vfox.DoctorFinding.Action`），以任务执行：

| `action` | 检查项 | 任务 |
| --- | --- | --- |
| `reinstall` | 已安装版本变了（`sdk.drift`）或没有命令（`sdk.payload-empty`） | 带 `reinstall` 的 `install`。vfox 先删掉旧副本，下载失败会让版本消失：执行前要说明。 |
| `adopt` | `sdk.no-receipt` | `doctorAdopt` |
| `unlink` | `sdk.link-dangling` | `uninstall`，只删链接 |
| `install` | `sdk.install-interrupted` | `install` |
| `addPlugin` | `sdk.plugin-missing` | 以名称为 `source` 的 `add` |
| `unsetAlias` | `alias.dangling` | 带 `alias` 的 `aliasUnset` |
| `none` | 其他，包括变化了的链接版本（vfox 不拥有它，不会替换）、`plugin.incompatible`（vfox 按安装方式升级）与 `path.shadowed` | `hints` 说明用户能做什么 |

用户不想看到的检查项在 vfox+ 里忽略：应用自己把规则应用到报告上，所以忽略和取消忽略立即生效。`POST /api/doctor/ignore`（会话、同源）带检查项的 `{id, sdk?, version?}` 将它隐藏，回答 `{rule}`，如 `sdk.drift:flutter@3.47.7-x64`，与 `vfox doctor --ignore` 的写法一致；`DELETE /api/doctor/ignore?rule=<rule>` 取消忽略，回答 `{restored: true}`。规则按运行环境保存在设置里，无法保存的改动回答 500 `settingsNotSaved`；请求体里没有检查项回答 400 `missingFields`。报告里被规则匹配的检查项是 `ignored`，带有匹配它的 `rule`，也不会让 `ok` 为 false。

## 通知

某个运行环境里需要人处理的事，以及后来怎样了，由电脑来判定（见[通知](ui-spec.md#通知)）：缺版本的[项目](#项目)、vfox 可以链接的
[系统里的 SDK](#系统里的-sdk)，以及[健康检查](#健康检查)的结果。网页界面与手机端应用只负责画出来。

`GET /api/notices`（会话）回答当前的通知，`POST /api/notices`（会话、同源）把通知标为已读或重新标为未读。其他方法返回 `405`。

```json
{"notices": [
   {"id": "project:/home/me/api", "kind": "project", "severity": "error", "path": "/home/me/api", "name": "api",
    "missing": [{"sdk": "nodejs", "required": "22"}], "state": "new", "first": "2026-12-09T10:00:00Z"},
   {"id": "finding:sdk.drift:flutter@3.47.7-x64", "kind": "finding", "severity": "warn",
    "finding": {"id": "sdk.drift", "sdk": "flutter", "version": "3.47.7-x64", "severity": "warn", "message": "…",
      "hints": ["…"], "fix": ["vfox install --reinstall flutter@3.47.7-x64"], "ignored": false, "action": "reinstall"},
    "state": "read", "first": "2026-12-08T09:00:00Z", "read": "2026-12-09T10:05:00Z"},
   {"id": "system", "kind": "system", "severity": "info", "found": 2, "state": "resolved",
    "first": "2026-12-01T08:00:00Z", "resolved": "2026-12-07T08:00:00Z"}],
 "unread": 1, "changed": []}
```

- 通知是 `{id, kind, severity, state, first, read?, resolved?}`，再加上其 `kind` 的字段。`kind` 为 `project`（`path`、`name` 与 `missing`：项目要求而
  vfox 无法生效的版本，每个是 `{sdk, required}`）、`system`（`found`：vfox 能链接的系统 SDK 的个数）或 `finding`（`finding`：
  [健康检查](#健康检查)的一条结果，带它的 `action` 与 `alias`）。只要同一件事仍需处理，`id` 就不变：`project:<文件夹>`、`system`，以及
  `finding:<检查项>:<插件>@<版本>`，别名再加 `:<别名>`；`path.shadowed` 与 `path.unusable` 按文件夹各出一条结果，再加 `:<directory>` 或 `:<path>`。
  即便如此仍 ID 相同的结果，按 vfox 给出的顺序加 `#2`、`#3`……。`severity` 为 `error`、`warn` 或 `info`。时间是 UTC 的 RFC 3339；`read` 在通知处于已读时才有，
  `resolved` 在已解决后才有。
- `state` 为 `new`（需要处理且无人标过）、`read`（需要处理且已标为已读）或 `resolved`（已不再需要处理）。回答按界面展示的顺序排好：未读的在前，
  然后是已读的，最严重的在前，严重程度相同的按来源顺序（项目、系统里的 SDK、按 vfox 顺序的检查结果），最后是已解决的，最新的在前。`unread` 是未读的个数。
  客户端不再重新排序。
- 已读的通知只在有**新情况**时才重新变为未读，别的情形都不会：项目缺了先前不缺的版本，检查结果更严重或其消息、详情变了，系统里的 SDK 变多了。
  找不到的通知变为已解决，不论读过与否；已解决的通知再次出现就是一条新通知。已解决的通知保留 30 天，电脑至多保留 200 条通知，仍需处理的绝不丢弃。
- 电脑没有读到的就是不知道的：vfox 未就绪、项目还没看过、健康检查或系统 SDK 的查找还没答复（或正在重读）时，依赖它们的通知既不列出也不解决。
  查找系统 SDK 失败时，沿用它之前查到的结果。
  通知取决于该运行环境的页面加载了什么，所以客户端仍像为自己的页面那样去请求 [`/api/projects`](#项目)、[`/api/system`](#系统里的-sdk) 与
  [`/api/doctor`](#健康检查)；`GET /api/notices` 不加载任何东西。
- `POST` 接受 `{"action": "read", "ids": [...]}`、`{"action": "read", "all": true}`（把所有未读的都标为已读）或 `{"action": "unread", "ids": [...]}`，
  回答与 `GET` 相同，另带 `changed`：状态确实变了的通知的 ID；未知的 ID 与已经处于该状态的通知不变，也不在其中。**撤销就是用
  `changed` 里的那些 ID 做相反的操作。** `read` 超过 200 个 ID（`unread` 不限个数，因为撤销 `all` 要发回它标过的全部 ID）、既非二者的操作、`all` 配 `unread`、没有 ID，回答 `400`（`invalidRequest`、`missingFields`）；
  别的站点的页面回答 `403`。标记会同时被所有设备看到：[事件](#事件)里有 `notices`。
- 标记以及通知后来的结果在电脑重启后仍保留，放在设置旁的 `notices.json` 里，每个运行环境各自一份（见[架构](architecture.md#通知)）。
- 早于通知功能的电脑回答 `404`：客户端说明电脑需要更新，不列出任何通知，也不自己生成列表。网页界面把这个路由的任何 `404` 都当作如此，
  只有说明运行环境不存在的那个（`noSuchEnvironment`）除外，它是另一种错误。

## 插件

`POST /api/plugins`（会话，需同源）从 JSON 体 `{source, alias?}`（仅远端 URL）
或 `multipart/form-data` 上传（`file` 加可选 `alias`，至多 33 MiB）添加插件。
vfox 得到上传内容的一份副本，放在该环境中 vfox 临时目录下仅其用户可访问的新目录里，由任务终结器删除（读取上传内容期间表单在临时目录里留下的文件，读完也会删除）；vfox 添加时会把文件搬走，
失败也一样，所以任务的重试（`POST /api/tasks/<id>/retry`）会重新写一份副本，任务为此保留上传内容（不超过 4 MiB 时）。从电脑上的文件添加的插件，
重试时会再次复制那个文件，取它当时的内容。无法重新复制的重试是一个带原因的失败任务。201 返回该任务。

## 项目

一个运行环境的项目（见[界面规约](ui-spec.md#项目)）：`.vfox.toml` 指定了 vfox 在其中生效版本的文件夹。请求点名项目只是为了
从应用持有的项目里挑一个，应用使用自己持有的路径；任何请求都不能让应用打开本机上它指定的文件夹。

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/projects` | 各项目与 vfox 对每个项目的回答，以及电脑建议的文件夹，见下。最多等 vfox 到加载超时；仍在询问、或在等 vfox 探测完成的项目带 `loading`。带 `?refresh=true` 时重新向 vfox 询问每个项目，因为它们的 `.vfox.toml` 也会被手工修改。 |
| `POST /api/projects` | 添加建议的（或已列出的）文件夹 `{path}`（需同源），或刚刚移除的：被 `DELETE` 忘掉的、或被应用移除的项目会按墙上时钟记住十分钟，电脑睡眠的时间也算在内（最近二十个），设备就是这样**撤销移除**的，因为移除不问；这段时间里不论谁再次添加它，包括手动输入这个文件夹的设备，都会发现它回到了原来所在的分组。其他文件夹回答 400 `projectNotSuggested`。回答列表。 |
| `DELETE /api/projects?path=<path>` | 忘掉添加的项目，文件保留（需同源）。未列出的项目 404。回答列表。列表属于设置：这个请求或 `POST` 造成的、无法保存的改动回答 500 `settingsNotSaved`，改动照样生效。 |
| `POST /api/projects/install` | 为已列出项目中只有安装能补上的每个版本排队 `vfox install`，`{path}`（需同源）：201 返回任务。未列出的项目 404，vfox 过旧 400。 |

```json
{"projects": [{"path": "/work/app", "name": "app", "source": "added", "loading": false, "file": true,
  "tools": [{"sdk": "maven", "required": "3.9.16", "current": "3.9.16", "plugin": true, "unlink": true},
            {"sdk": "nodejs", "required": "22", "fallback": "24.11.1", "plugin": true, "candidates": ["22.21.0"]},
            {"sdk": "python", "required": "3.12.7", "current": "3.12.7", "legacy": true, "plugin": true}], "missing": 1}],
 "suggestions": ["/home/me/other"]}
```

`source` 为 `added`，开发容器的项目为 `container`（不能忘掉）。`group` 为持有该项目的分组名称，不在任何分组里则省略；没有分组的旧版电脑同样省略，客户端不显示标签。`error` 说明项目为何读不了。`file` 表示是否有
`.vfox.toml` 或 `vfox.toml`。`unlink: true` 表示项目文件要求 vfox 不创建该版本的符号链接。没有 `current`（vfox 在该文件夹里生效的版本）的工具即缺失；`fallback` 是要求的版本没有安装时实际生效的版本（如全局版本），没有则省略。`legacy` 为 true 表示这个版本是项目里的版本文件（如 `.nvmrc` 或 `.tool-versions`）要求的、项目文件没有写这个工具：客户端不提供把它从项目中移除。缺失、没有 `candidates`（写法只写了一部分或用别名
指到的已安装版本）且没有 `refused` 时可以安装。工具可以交给 vfox 时没有 `refused`；插件名或版本是路径时它为 `path`
（见 [CLI 契约](vfox-cli-contract.md#进程)，vfox 会把它拼进自己的文件夹路径），不是 vfox 接受的名称或版本时为
`invalid`。客户端显示原因而不提供安装；任何请求都不会安装它。`plugin` 表示插件是否已添加；安装会添加它。

## 场景

`GET /api/scene`（会话）回答[总览](ui-spec.md#总览)里的图对某运行环境展示的内容，网页界面与手机端应用按这份回答绘制，与桌面自己画的
一样（`mygo/core/scene`，由 `mygo/state/scene` 布局）。
它像项目接口一样等待 vfox。

```json
{"pipeline": {"current": {"task": 4, "environment": "local", "sdk": "java", "version": "21-tem", "status": "running",
   "stage": "download", "progress": 0.42, "line": "Preinstalling java@21-tem..."},
  "queue": [], "ended": []},
 "doing": {"current": {"task": 5, "environment": "local", "sdk": "java", "version": "21-tem", "operation": "use", "scope": "global",
     "status": "running"},
   "queue": [], "ended": [{"task": 3, "environment": "local", "sdk": "", "version": "", "operation": "migrate",
     "target": "/data/sdks", "status": "succeeded", "ended": 1766563200000}]},
 "map": {"nodes": [{"id": "global", "layer": 0, "kind": "global", "state": "ready", "x": 0, "z": 0},
   {"id": "version:java@21-tem", "layer": 1, "kind": "version", "label": "21-tem", "sdk": "java", "state": "installing", "x": 0, "z": 0},
   {"id": "plugin:java", "layer": 2, "kind": "plugin", "label": "java", "sdk": "java", "versions": 2, "state": "ready", "x": 0, "z": 0}],
  "links": [{"from": "version:java@21-tem", "to": "plugin:java", "state": "installing"}]}}
```

- `pipeline` 是所有运行环境安装任务的传送带：`current` 为正在运行的那个（没有时省略），`queue` 为等待中的，最早的在前
  （与 current 同时运行的其他安装也在其中），`ended` 为最近结束的三个，最新在前。`stage` 是 vfox 说它到达的阶段：
  `resolve`、`download`、`verify`、`unpack` 或 `done`，在 vfox 说出之前省略。
- `doing` 对其他有[各功能的图画](design-system.md#各功能的图画)的任务也是这样：`current` 为正在运行且最后开始的那个（没有时省略），
  `queue` 为其余运行中或等待中的，最早的在前，`ended` 为每个类别最近结束的三个，最新在前。它为空时从回答里省去。它的包裹带
  `operation`，即任务给 vfox 操作起的名字（`use`、`unuse`、`addPlugin`、`removePlugin`、`updatePlugin`、`updateAllPlugins`、`migrate`
  或 `uninstall`；`pipeline` 里的包裹没有它，那就是在说安装），迁移还带 `target`，即版本要移到的文件夹，`use` 与 `unuse` 还带
  `scope`，即它们在哪里生效：`global` 为用户，`project` 为某个文件夹，由命令行上的标志决定（`vfox use --global|--project`）；其他
  包裹都省略 `scope`，客户端找不到它就不画作用范围（较旧的电脑不发它，较旧的客户端忽略它）。它没有 `stage` 与 `progress`，
  只有安装才有；`line` 与 `error` 是 vfox 打印的最后一行和它对失败说的话。没有图画的操作（`link`、`linkDetect`、`aliasSet`、`aliasUnset`
  与 `doctorAdopt`）两个列表里都没有。客户端显示哪一幅图画不是回答里的字段：各客户端按同一条规则，根据每个操作的类别来选
  （`scene.Choose`，以及 `mygo/web/src/family.ts` 里的 `choosePicture`）。
- 已结束的包裹（两个列表里都一样）带 `ended`：它的任务结束的时刻，自纪元起的毫秒数。没结束的包裹省略它，较旧的电脑也不发它。其他环境里的任务
  并行运行，所以先开始的任务可能最后结束；在已结束的任务里，客户端画[图画](design-system.md#各功能的图画)的是最后结束的那个：先看 `ended`，
  两个包裹有一个没说、或说得相同时，再看任务编号（随任务开始递增）。
- 新旧两边互相兼容。`pipeline` 与从前一样只装安装，地图的河流也只读它。不认识 `doing` 的客户端忽略它，把安装画成传送带；
  认识它、却从较旧的电脑得不到它的，画法相同。客户端不认识其 `operation` 的包裹，不进它的任何图画。
- `map` 把运行环境分成三层：`layer` 0 是全局版本（`kind` 为 `global`，由客户端命名）与项目，1 是它们使用、缺少或正在安装的
  版本，2 是插件。`state` 为 `ready`、`missing` 或 `installing`。`x` 与 `z`（-1 到 1）把节点放在它的平面上，顺序尽量少交叉；
  节点按层依次、按该顺序列出。

## 配色

`GET /api/theme`（会话）回答应用的配色方案，网页界面用它覆盖样式表里的默认值：

```json
{"seed": "#f28c1b",
 "light": {"primary": "#88521c", "on-primary": "#ffffff", "surface-container-low": "#fff1e8"},
 "dark": {"primary": "#ffb779", "on-primary": "#4c2700", "surface-container-low": "#221a14"}}
```

`seed` 是生成方案的颜色：设置跟随桌面强调色且应用已从窗口得知它时为强调色（应用没有窗口运行时保留它），否则为设置中
所选颜色。`light` 与 `dark` 按 `mygo/ui/mcu` 的标记名（`surface-container-low`）列出方案的全部颜色角色（示例只列三个），
写作 `#rrggbb`。配色属于应用而非某个运行环境，所以该路由没有 `/api/environments/<id>/` 形式。种子色变化时[事件](#事件)
发出 `web`。`GET` 之外的方法回答 `405`。

## 设置与 vfox 配置

| 方法与路径 | 含义 |
| --- | --- |
| `GET /api/settings` | GUI 设置：`{vfoxExecutable, extraEnvironment, language, updateMirror}`，其中 `vfoxExecutable` 与 `extraEnvironment` 是路由所在运行环境的，其他设备只能读取、不能修改。镜像给 GitHub 下载加前缀，如 `https://gh-proxy.org/`：用于按 GitHub 公布的 SHA-256 核对的版本下载；仅当它是 `https://` 地址时，也用于 vfox 的安装脚本与插件配置档案的在线目录（见[自身更新](architecture.md#自身更新)）。 |
| `PUT /api/settings` | 更新 `language`（`system`、`english` 或 `simplifiedChinese`）与 `updateMirror`。未知语言 400；与已存值不同、且既不为空也不是 `http://` 或 `https://` 地址的 `updateMirror` 同样返回 400 `invalidRequest`。会改动 `vfoxExecutable` 或 `extraEnvironment` 的请求返回 403 `changeOnComputer`，且什么都不改，请求里的语言和镜像也不改：它们由电脑在自己的设置里修改（见[概念](#概念)）。带着它们现有值的请求（例如客户端把读到的设置原样发回）会修改其余各项：可执行文件比较时去掉两端的空格，没有变量与 `{}` 相同。电脑无法保存的更改（例如文件夹不可写）返回 500 `settingsNotSaved`，带 `reason`：更改照样生效，直到 vfox+ 退出。 |
| `GET /api/web` | 其他设备如何连接，以及应用没有窗口时是否继续运行：`{remote, port, lightweight, listening, addresses[], publicAddress, tunnel, fingerprint, selfSigned, error}`。`remote`、`port` 与 `lightweight` 是设置 `webRemote`、`webPort` 与 `lightweight`；其余是远端服务器据此做成的样子：是否 `listening`、本机在各网络上的 `addresses`（IPv4 在前）、别的东西发布该服务器所用的 `publicAddress`（设置 `webPublicAddress`，或应用经 Cloudflare 快速隧道发布它时隧道的地址，此时 `tunnel` 为 true；没有则为空；隧道因其程序退出而自己结束时，会连同它的地址一起撤下，`web` 事件会告知）、其证书的 SHA-256 `fingerprint` 以及是否由应用自己生成（`selfSigned`），以及允许其他设备却连不上时的 `error`（端口被占用、证书加载失败）。 |
| `PUT /api/web` | 修改 `{remote, port, lightweight}` 中的任意项（同源）。`port` 不在 1024 到 65535 内返回 400 `invalidPort`。端口无法监听（例如已被占用）时返回 409 `portUnavailable`，且什么都不改：服务器先绑定端口，再保存设置。应答是新的 `GET /api/web`。会结束调用方连接的改动（关闭其他设备、更换端口）先应答、后应用：应答是完整的，带 `Connection: close`，服务器稍后才应用改动，所以 `listening` 与 `port` 说明的是应用之后的样子。会话随之结束，设备需要重新配对；客户端要在发请求之前说明这一点。其他改动在应答之前就已应用。已生效却无法保存的改动返回 500 `settingsNotSaved`，与 `PUT /api/settings` 一样；会结束连接的改动也是先这样应答、后应用。 |
| `POST /api/web/pairing` | 为网络中的设备生成配对链接（同源）：请求体可以指定 `host`，即 `addresses` 之一或 `publicAddress`；应答 `{url, svg}`，链接与 SVG 形式的二维码。其他设备连不上，或该地址不属于本机，返回 409。 |
| `POST /api/quit` | 退出应用（同源）：应答 202 `{quitting: true}`，随后很快退出。运行中的任务会被取消。 |
| `PUT /api/config` | 设置一个 vfox 键：`{key, value}`。vfox 失败 502 并带其消息。`storage.sdkPath` 以及包含它的 `storage` 节回答 403 `changeOnComputer`：只改路径会把已装版本落在原处，其他设备用 `migrate` 任务移动它们。 |
| `DELETE /api/config?key=<key>` | 重置一个 vfox 键为默认；`storage` 与 `storage.sdkPath` 回答 403 `changeOnComputer`。 |
| `GET /api/storage` | 该环境的版本安装在哪里（见[版本放在哪里](vfox-cli-contract.md#版本放在哪里)）：`{path, pending?}`。`pending` 是一次中断的移动要移到的文件夹，`migrate` 任务可以完成它；有 `migrate` 任务在排队或运行、或被取消的移动还没有 `finishedAt` 时不返回它。vfox 失败 502，超时 504。 |

## 事件

`GET /api/events`（会话）是 server-sent-events 流；其他方法返回 `405`。消息为 `event: <kind>` 加 JSON 负载：除电脑之外运行环境的
`inventory`、`vfox`、`projects`、`system`、`notices`、`shells` 与 `installer` 带 `{"environment": "<id>"}` 外，都是 `{}`。客户端按类型重拉变化的内容。类型：`hello`
（连接后）、`task`、`inventory`、`vfox`、`projects`（某运行环境的项目或 vfox 对其中一个的回答变了）、
`system`（对[系统里的 SDK](#系统里的-sdk) 的了解变了：每个插件查完时，以及有变化使结果过期时）、
`notices`（[通知](#通知)变了：出现了新的、已解决、因有新情况而重新出现，或有设备做了标记）、
`shells`（对[终端](#终端)的了解变了）、`installer`（[安装 vfox](#安装-vfox) 有进展）、
`environments`（运行环境列表或是否正在查找变了）、`settings`（[应用的设置](#设置与-vfox-配置)在电脑或某台设备上改了，打开着的页面
重新读取）、`web`（其他设备的连接、已配对的[设备](#设备)或[配色](#配色)的种子色变了）。
每 25 秒 `: ping` 心跳注释，防止代理掐掉空闲连接。客户端也靠它判断电脑还在：网络不声不响地断开时连接仍然是开着的，
电脑卡住而系统仍会应答时也是；单靠 TCP，前一种要几分钟才发现，后一种永远发现不了。手机端应用把 65 秒没有任何内容的流当作已断开
（见[手机端应用](#手机端应用)）。

流在打开它的会话结束时结束：该会话到期时（即使设备在此期间续了期；续期不会结束任何已经打开的东西，继续读的客户端用新会话重新连接），
以及它的设备被撤销时立即结束。再次发请求的客户端，若会话已没有，会收到 401。流的计时器在电脑睡眠时停止，会话却不停，所以每次心跳
也会查看会话：会话在睡眠中结束的流，在电脑醒来后 25 秒内结束。

## 错误

被拒绝或失败的请求，应答带状态码和一个 JSON 体，类型为 `application/json`：

```json
{"error": "Choose a port between 1024 and 65535.", "code": "invalidPort", "params": {"min": "1024", "max": "65535"}}
```

`error` 用英文说明原因。`code` 是原因的名字，`params` 是消息里提到的值，客户端用自己的语言说出来；只是转述另一个程序（如 vfox）
原话的应答，两者都省略。客户端说出它认识的代码，对其他代码显示 `error`：代码的含义不会变，所以新增的代码不需要新的客户端，只读
`error` 的客户端（有代码之前所有客户端都是这样）照样能用。网页界面对下面的每个代码都有两种语言的文字，服务器的一项测试保证它的列表与
这里的一致（`mygo/pair/refusal.go`）。手机端应用有同样的文字，它们是[共享目录](i18n.md)中的消息，键以 `refusal` 开头，只有两条用的是桌面端自己的消息（代码的表在
`mygo/phone/i18n/refusals.go`），它的一项测试保证它的代码、
以及这些文字提到的值，与服务器的一致。

`/api/` 下不是路由的路径也这样应答：对已配对的设备是 `404` `noSuchEndpoint`（比服务器新的客户端就会得到它），对其他人是 `401`
`notPaired`，与每条路由一样；[运行环境](#运行环境)的路由下也是如此。

客户端和服务器之间可能隔着反向代理、隧道或网关，而代理自己给出的应答不是这种 JSON：一个错误页面、一行纯文本、在应该是 `200`
的地方出现的要求登录的页面，或者根本没有应答。网页界面用页面的语言说出这样的失败，不显示原始内容：不是这种 JSON 的应答只说它的状态码
（*请求失败（502）。*）；例外是不超过 200 个字符的单行 `text/plain`，如代理的 `Too Many Requests`，原样显示；不是 JSON 的 `2xx`
说成应答不是来自服务器；连接丢失，或应答到达时被切断，说成连接已中断。

| 代码 | 状态 | 参数 | 原因 |
| --- | --- | --- | --- |
| `notPaired` | 401 | | 请求没有有效的会话。 |
| `crossSite` | 403 | | 另一个网站的页面发出了会改动东西的请求。 |
| `methodNotAllowed` | 405 | | 路由不接受这个方法。 |
| `noSuchEndpoint` | 404 | | 没有这个路由：服务器可能比客户端旧。 |
| `invalidRequest` | 400 | | 无法读取请求体。 |
| `requestTooLarge` | 413 | | 请求体超出服务器接受的大小（见[限制](#限制)）。 |
| `requestTooSlow` | 408 | | 请求体没有及时送达（见[限制](#限制)）。 |
| `timeout` | 504 | | vfox 没有及时回答；请求要改的东西仍可能改变（见[超时](#超时)）。 |
| `serverFailed` | 500、502 | | 服务器没能完成请求；`error` 说明原因。 |
| `vfoxOutdated` | 400、502 | `version`、`minimum` | vfox 比这项改动要求的旧：任务与插件返回 400，其他返回 502。 |
| `vfoxNotFound` | 502 | `reason` | 无法启动 vfox。 |
| `vfoxTimedOut` | 502 | | vfox 没有及时回答，已被停止。 |
| `environmentNotRunning` | 502 | | 运行环境没有运行。 |
| `environmentUnreachable` | 502 | `reason` | 无法连接运行环境。 |
| `noSuchEnvironment` | 404 | | 没有这个 ID 的运行环境。 |
| `missingFields` | 400 | | 请求缺少必需的内容；`error` 说明缺什么。 |
| `unknownOperation` | 400 | | 任务的操作未知。 |
| `scopeNotOffered` | 400 | | 在其他设备上，只能改全局范围和列出的项目。 |
| `pluginSourceRefused` | 400 | | 插件只能从插件库或网址添加，不能用电脑上的文件。 |
| `notInRegistry` | 400 | | 只有插件库里的插件才能连同要链接的安装一起添加（`addAndLink`）。 |
| `invalidPluginName` | 400 | `name` | 这个名称不是插件名称。 |
| `invalidAlias` | 400 | `alias` | 这个名称不能用作别名。 |
| `invalidVersion` | 400 | `version` | vfox 不接受这个名称的版本。 |
| `linkNameInvalid` | 400 | `name` | 这个名称不能用作链接版本的名称。 |
| `linkNameInstalled` | 400 | `sdk`、`name` | 已安装了这个名称的版本。 |
| `linkNameLinked` | 400 | `sdk`、`name`、`target` | 这个名称下已经链接了一个目录。 |
| `linkNameAlias` | 400 | `sdk`、`name`、`target` | 已有别名叫这个名称。 |
| `linkNameNumber` | 400 | `name` | 副本的名称只由数字和点组成。 |
| `notAbsolute` | 400 | `path` | 文件夹不是用绝对路径指定的。 |
| `noSuchTask` | 404 | | 没有这个 ID 的任务。 |
| `noTaskLog` | 404 | | 这个任务没有保存完整日志。 |
| `uploadUnreadable` | 400 | | 无法读取上传的文件。 |
| `projectNotSuggested` | 400 | | 在其他设备上，只能添加电脑建议的文件夹，以及刚刚移除的文件夹。 |
| `noSuchProject` | 404 | | 这个项目不在列表里。 |
| `noDirectory` | 400 | `path` | 没有这个文件夹。 |
| `installRunning` | 400 | | vfox 已经在安装了。 |
| `notPlanned` | 409 | | 要安装的版本不是计划好的那个。 |
| `noSuchPlugin` | 404 | `name` | vfox 不认识这个名称的插件：名称未添加时 vfox 会这么说，服务器把它作为 404 回答，而不是 vfox 的失败。 |
| `noSuchVersion` | 404 | `name`、`version` | 这个插件没有以该名称安装的版本。 |
| `noProfile` | 404 | `name` | 应用对这个插件没有更多了解。 |
| `noSearchChoice` | 400、404 | `name` | 插件没有可选择的列表范围。 |
| `unknownSearch` | 400 | `name`、`value` | 插件的列表里没有这个选择。 |
| `detectUnsupported` | 404 | `name` | 插件无法查找电脑上已有的安装。 |
| `unknownVariable` | 400 | `name`、`key` | 插件不读取这个变量。 |
| `variableNotAddress` | 400 | `key` | 变量需要以 `http://` 或 `https://` 开头的地址。 |
| `variableNotChoice` | 400 | `key` | 变量只能取列出的值之一。 |
| `variableNotText` | 400 | `key` | 变量只能是一行不太长的文本。 |
| `noPairing` | 404 | | 这个服务器不能配对其他设备。 |
| `noQuit` | 404 | | 这个服务器不能结束应用。 |
| `otherDevicesOff` | 409 | | 不允许其他设备连接。 |
| `noSuchAddress` | 409 | | 电脑在网络上没有这个地址。 |
| `noSuchDevice` | 404 | | 没有这个 ID 的已配对设备。 |
| `invalidPort` | 400 | `min`、`max` | 这个端口不是其他设备可以连接的端口。 |
| `portUnavailable` | 409 | `port`、`reason` | 无法监听这个端口，什么都没有改。 |
| `unknownLanguage` | 400 | | 应用没有这种语言。 |
| `settingsNotSaved` | 500 | `reason` | 设置的更改在应用退出前仍然有效，但设置无法保存。 |
| `changeOnComputer` | 403 | | vfox 可执行文件、环境变量和单独的 `storage.sdkPath` 只在电脑上修改；请求的任何部分都没有生效。 |
| `notExport` | 400 | | 文件不是 vfox+ 设置的导出，或是这个版本读不了的（见 `POST /api/backup`）。 |
| `nothingToUndo` | 409 | | 没有应用过导入，或设置在那之后又变了（见 `POST /api/backup/undo`）。 |
| `groupNameEmpty` | 400 | | 分组需要一个名字。 |
| `groupNameLong` | 400 | | 分组的名字太长。 |
| `groupNameTaken` | 409 | | 别的分组已经用了这个名字。 |
| `noSuchGroup` | 404 | | 没有这个分组。 |
| `noSuchGroupUse` | 404 | | 没有这次分组的改动：电脑保留最近二十次。 |
| `groupUseUndone` | 409 | | 这次分组的改动已经撤回。 |
| `planEmpty` | 409 | | 预演无事可做。 |
| `noSuchPlanRun` | 404 | | 没有这次已应用的预演：电脑保留最近二十次。 |
| `planUndone` | 409 | | 这个预演已经撤销过了：撤销处理过它的任务，没有成功的任务剩下。 |
| `gatewayNotPaired` | 401 | | 网关没有与任何 vfox+ 配对，或会话已结束（见[网关](#网关)）。 |
| `instanceUnreachable` | 502 | `address`、`reason` | 网关连不上 vfox+。 |
| `instanceCertificate` | 502 | `address`、`fingerprint`、`trusted` | vfox+ 的证书不是网关信任的那张。 |
| `instanceChanged` | 502 | | 请求进行期间，网关改为与另一个 vfox+ 配对。 |
| `sessionRenewed` | 503 | | 请求进行期间网关续了会话，而这个请求不能重发（见[网关](#网关)）。 |
| `gatewayRenews` | 403 | | 网关在 vfox+ 的会话由网关自己续期。 |

不是 JSON 的有：网关的页面，它们由浏览器打开、由人阅读（对无效配对链接的应答就是其中一个，一个说明原因和该怎么办的 `403` 页面；
见[网关](#网关)）；Web 应用清单；以及日志（文本）。

## 超时

一个请求等待 vfox 最多两分钟，不论它要等多少件事：计时从服务器读完请求之后开始，所有等待共用这一个时间（一次搜索、
它需要的版本、别名）。时间到了之后怎样，取决于路由。

- 能回答已有内容的路由就回答已有的，并说明这不是全部：清单带 `complete: false`，没完成的各节保持原样；项目与场景回答目前已知的内容。
- 其他路由不再等待，回答 504 `timeout`：健康检查、`/api/sdks/<name>/…` 的各种查询与 `detect`，以及会改动东西的请求，
  例如一个配置键，或任务添加的插件。改动的 504 表示它仍可能发生：vfox 在继续，[事件](#事件)会告知。
- 启动运行环境（`POST /api/environments/<id>/start`）有两分钟零十五秒：连接 SSH 主机本身最多等人回答它的提示两分钟，
  之后才说明失败的原因。
- 计划的撤销（`POST /api/plan/undo`）在客户端离开后（手机切到后台、网页被刷新）仍有这两分钟：随请求一起放弃的话，它什么也
  撤不回，也什么都不说。
- 任务没有时间限制：要多久就跑多久。

## 限制

一个请求最多能占用服务器多少，避免停住不动或说谎的客户端把服务器拖住。

- **请求体。** 请求体至多 1 MiB，插件文件（`POST /api/plugins`）除外，它可以到 33 MiB；导入备份（`POST /api/backup`）也除外，它可以到 2 MiB 加 4 KiB（2101248 字节）：导出文件至多 1 MiB，当作字符串发来时转义会让它翻倍。更大的返回 413 `requestTooLarge`；落在这个上限内却超过 1 MiB 的文件不是导出文件（400 `notExport`）。
- **请求体的时间。** 已配对的设备有一分钟发完请求体，插件文件有十分钟；更晚的返回 408 `requestTooSlow`。未配对的请求，或在读请求体之前
  就被拒绝的请求，只有一秒：未配对的一方不会发送请求体，所以服务器不等它就直接应答（`401`、`403`、`404`……），HTTP/1 下应答的同时关闭连接。
- **头与空闲连接。** 请求头有十秒送达，其中包括 TLS 握手。没有请求的连接两分钟后关闭。没有请求体的事件流不受这两者约束：
  它们与自己的会话同寿。

网关对它的浏览器用同样的时间：请求头、请求体与空闲连接。请求体的大小由实例来拒绝：网关转发过去的请求体，实例同样会拒绝过大的。

## TLS

远端服务器一律 HTTPS，`NewServer` 没有证书就拒绝监听回环之外的地址。设置里没有 `webCertificate`
与 `webKey` 时，应用在第一次允许其他设备时在设置旁生成自签名证书对
（`mygo/pair/tlscert.go`），设置里显示它的 SHA-256 指纹。浏览器与手机端应用在
信任证书前必须展示该指纹供核对。自带证书可免去警告。会话 cookie 恒为
`Secure`：回环来源可信，浏览器在纯 HTTP 回环上也会送回它；只有端到端构建提供这种回环服务，供工具使用。

## 手机端应用

`mygo/phone` 是本协议的原生客户端，面向安卓。它没有页面，也没有网页视图：屏幕是 mygo 自己的，它通过本文档的路由读取和修改电脑。
它一次只保存一台电脑。

- **配对。** 人把电脑在 *设置 → 其他设备 → 配对手机 → 显示二维码* 中显示的配对链接交给手机：粘贴，或用相机读取二维码（*拍照*），
  或从二维码的图片读取（*相册*），或打开深链 `vfoxplus://pair?link=…`。深链只把链接填好并开始检查；只有人点击 *信任并配对*，
  手机才会配对。链接的形式是 `https://host[:port]/auth/connect/<token>`，省略 scheme 的 `host[:port]/auth/connect/<token>` 也按 https 处理。
  带查询、片段、用户信息或别的路径的链接，在发出任何请求之前就被拒绝。
- **指纹。** 信任电脑之前，手机先查看它的证书。手机的任何连接都不会跳过证书校验（不使用 `InsecureSkipVerify`）：手机经 TLS 连接，
  用系统的根证书像校验任何证书那样校验它。电脑为自己生成的证书通不过这一关，而校验失败的连接的错误里带着对方出示的证书，手机按它的
  SHA-256 指纹展示，形式与电脑显示的相同：32 组大写十六进制数字，以冒号分隔。人把它与电脑 *其他设备* 下的指纹对比。对话框在它旁边显示链接里的地址 `host[:port]`（指纹说不出这一点），
  并在那台电脑的主机与手机已配对的电脑不同时，用红字说明这是另一台电脑。之后
  *信任并配对* 调用 `POST /auth/connect/<token>`，走的连接以这张证书为唯一的根：它像任何证书那样被校验，有效期与用途都查，
  校验时用的是它自己有的名称，因为电脑把自己的地址写进了证书，而手机可能用另一个地址访问电脑。手机把主机名、地址、指纹与这张证书
  （它是公开的）保存在电脑的记录里，之后每次连接的唯一根都是它。出示另一张证书时连接被拒绝，配对页会说明电脑的证书已经改变。
  系统根证书担保的证书（公网域名后的电脑）按原样信任，不固定，所以它续期时无需重新配对。网关以同样的方式信任证书（见[网关](#网关)）。
- **会话。** 配对成功时，接口以 `204 No Content` 应答，并设置会话 cookie `vfox-plus-session`。在安卓上，手机把它的值保存在 mygo 的机密存储里，用永远不离开这台手机的
  安卓 Keystore 密钥加密：系统备份应用、迁移到新手机时会复制应用的私有目录（mygo 无法让系统排除它），复制出去的内容无法用来登录。
  在电脑上运行时，应用把它保存在权限为 `0600` 的文件里。两种情况下它都与保存的地址和指纹分开（后两者不是机密）。每次调用与事件流都带上这个 cookie；手机不跟随重定向，所以 cookie 只发给电脑的地址。
  *设置 → 这台手机* 里的 *断开连接* 会在手机上忘掉电脑与会话。它不会结束电脑上的会话，那个会话会持续到过期，或手机在电脑上被撤销（见[设备](#设备)）。
- **续期。** 手机用 `POST /api/session/renew`（见[设备](#设备)）给会话续期：应用启动时、每次回到前台时，都在打开事件流之前续，
  这样事件流只打开一次、用的是新会话；应用留在前台时每六小时再续一次，这会让事件流重新打开，因为电脑会在打开事件流的那个会话本该到期时结束它。
  手机像保存最初的会话那样保存新会话并继续用它：它在电脑上仍是同一台设备，会话自续期起有效 24 小时，所以每天打开一次的手机不必重新配对。
  续期最多等 10 秒，免得不应答的电脑把事件流拖住。转入后台会结束其他调用，却不结束正在进行的续期：电脑收到请求时就换掉了会话，
  旧会话只再接受十分钟，所以手机会读完应答并保存新会话，在后台既不打开事件流，也不发其他请求。应用回到前台时，手机像每次回到前台那样
  为这个会话续期，再用续期得到的会话打开事件流。只有应用结束才会让续期半途而止。转入后台也不会结束人已经点下的撤销：
  手机在五分钟内照样读完写之前要读的内容、写入，并读取哪些没能撤回。同一时刻只有一次续期：回到前台所要的续期会等正在进行的那次（例如每六小时的那次）结束，
  如果那次已经续好了会话，就不再续。得不到可用应答的续期（连接断了、调用太晚、错误状态）什么也不改变：手机继续用手里的会话
  （电脑在处理了续期之后还会接受它十分钟），半分钟后或应用从后台回来时再问一次，得到的是第一个请求生成的那个会话。`401` 会结束配对，
  与任何调用一样（*需要重新配对*）。没有这个路由（`404`）的电脑比手机旧：手机不会再问它，会话一天之内就会结束。
- **名称。** 手机的每个请求都带 `User-Agent: vfox-plus-phone/<version> (<model>)`：配对链接、各种调用和事件流都一样。版本是 mygo
  打包应用时用的那个（`mygo.json`），型号是安卓给这台手机起的名字（`Build.MODEL`，比如 `Pixel 9`，读取它不需要权限）；
  不知道型号时（比如在电脑上运行）连同括号一起省略。电脑按配对那个请求的 `User-Agent` 列出已配对的设备（见[设备](#设备)），
  所以靠这一条，电脑才会把这台手机列为手机、以型号命名，而不是列成别的设备。会提前结束注释或请求头的字符（括号、无法显示的字符）
  会从型号里去掉，型号最长 64 个字符。型号在应用就绪后才知道，也就是启动后片刻：那一刻的请求带的是 `vfox-plus-phone/dev`，
  只有产品名；由人发起的配对在那之后。证书检查（*Probe*）只是一次 TLS 握手，不是请求，所以不带这个头。
- **事件。** 应用在前台时，手机带着会话保持 `GET /api/events` 打开，读取其中的 `event:` 行。每种类型把它所指的资源标记为过期：
  `hello`（全部，并且手机已配对）、`task`（任务）、所选运行环境的 `inventory`（清单、SDK 的版本、配置档案、别名与插件信息，
  以及健康检查）、所选环境的 `notices`（它的通知）、`vfox`（运行环境列表，以及所选环境的清单与健康检查）、`environments`（运行环境列表）、`installer`
  （该环境[安装 vfox](#安装-vfox) 的进展，以及所选环境的设置）、`settings`（所选环境的设置与健康检查）与 `web`（其他设备的连接方式）。
  事件除了运行环境外不带数据：屏幕下次读取时才重新加载资源。应用进入后台时流结束；回到前台时手机重新连接，并把一切重新加载。
  流断开后三秒重试一次。应答 `401` 表示电脑不再接受这个会话，手机会要求人重新配对。
  流 65 秒内没有任何内容（从发出请求时算起）也算断开：电脑每 25 秒发一次 ping，所以已经错过两次，不再等第三次，
  手机会在电脑沉默约一分钟后显示它无法连接。回调占用的时间不计入。流因沉默而断开时，手机还会关闭它保留的连接，因为其中可能有已经失效的。
  手机还让系统探测空闲的连接：沉默 15 秒后探测三次，每次间隔 15 秒。所以等待一台已经消失的电脑的调用（比如等 vfox 的长调用）
  也会在一分钟内失败，不必等到 150 秒的上限。
- **运行环境。** 手机一次显示一个运行环境，应用启动时和重新配对后是电脑本身。关于 vfox 的调用走所选环境的路由，任务列出所有环境的；
  vfox 过旧时，手机在请求电脑之前就拒绝改动。
- **调用。** 手机读取 `GET /api/inventory`、`GET /api/doctor`、`GET /api/notices`、SDK 的 `info`、`versions`、`profile` 与 `aliases` 路由、
  `GET /api/tasks` 与 `GET /api/tasks/<id>` 及其 `/log`、`GET /api/environments`、`GET` 与 `HEAD /api/vfox/installer`
  （见[安装 vfox](#安装-vfox)），以及 `GET /api/settings` 与 `GET /api/web`。它用本文档的其他路由改变电脑：
  `POST /api/vfox/installer` 安装 vfox；`POST /api/notices` 把通知标为已读或重新标为未读，并撤销它（见[通知](#通知)）；`POST /api/tasks` 启动任务，如安装、使用或卸载（见[任务](#任务)）；`POST /api/plugins` 添加插件，来源是一个地址，或是人用系统选择器选的文件（至多 32 MiB 的 `.zip` 或 `.lua`，按[插件](#插件)所述的表单发送，并声明其长度）；`PUT /api/sdks/<name>/search` 与
  `PUT /api/sdks/<name>/variables` 设置 SDK 的搜索与环境变量；`PUT` 与 `DELETE /api/config` 设置与重置一个 vfox 键；
  `PUT /api/settings` 设置应用语言，不发送 vfox 可执行文件和变量，它们只由电脑修改；`PUT /api/web` 修改其他设备的连接方式；`POST /api/web/pairing` 为另一台设备制作配对链接，
  手机以文字和二维码展示它；`POST /api/quit` 退出电脑上的应用，须经人确认。一次调用最多等待 150 秒，比服务器等 vfox 的两分钟（启动运行环境是两分钟零十五秒）后应答 `504` 的时间更长。
  手机接受最多 64 MiB 的应答，即最大的应答：完整的任务日志。
- **通知。** 手机立刻显示标记，那一行离开列表或回到列表，并按标记的先后一次一个地把它们发给电脑，这样撤销绝不会赶在它所撤销的前面。每个答复都替换手机先前显示的内容，
  失败的标记从中拿掉并说明原因。有标记在等待时，手机不去请求列表，因为那样得到的答复比标记还旧，期间到来的事件让列表在标记都答复之后再读一次。带撤销的提示条在电脑答复之后才出现，
  因为撤销要标记的是电脑改变了的那些 ID。通知页随着分钟过去重新说出它的时间，时钟在别的页面盖住它时停止。

## 网关

`mygo/gateway`（Docker 镜像，见[网关](architecture.md#网关)）把某个实例的界面，经 HTTPS 在 8080 端口提供给与它
配对的浏览器。它把本协议用了两次。对浏览器它是服务器：同样的一次性链接（`/auth/connect/<token>`，五分钟）
和会话（24 小时），cookie 是 `vfox-plus-gateway-<id>`：`<id>` 是网关第一次启动时生成、保存在 `gateway.json` 里的 16 个十六进制数字，
这样同一主机上的两个网关（不论端口，浏览器都会把同样的 cookie 发给它们）能把各自的浏览器分开。对某个实例的远端服务器它是客户端，和手机端应用一样：人粘贴
的配对链接、会话 cookie `vfox-plus-session`，以及由根证书或指纹信任的证书。它在请求的 `User-Agent` 里自报家门，`vfox-plus-gateway`，
实例据此把它列为网关（见[设备](#设备)）。

| 路由 | 由谁应答 | 说明 |
| --- | --- | --- |
| `GET /` | 网关 | 未配对的浏览器看到说明如何配对的页面；已配对的看到所配对的实例（或没有实例，或会话已结束）、下面的表单，以及与网关配对的浏览器，每个带*撤销*，发出请求的那个则是*退出登录*。页面的 body 说明它是哪一页（`data-page`，已配对浏览器的页面还有 `data-state`：`unpaired`、`ended` 或 `paired`）。 |
| `GET /auth/connect/<token>` | 网关 | 询问是否把显示它的浏览器与网关配对的页面（`data-page="connect"`），带网关证书的指纹和一个按钮，即提交这个链接的表单。它不用掉链接，也不种 cookie，`HEAD` 也一样：链接预览机器人或邮件、聊天软件的扫描器在人之前取到分享出去的链接，链接对它要配对的浏览器仍然可用。链接无效、已用或过期时 `403`，是一个说明原因和该怎么办的页面。 |
| `POST /auth/connect/<token>` | 网关 | 上面那个页面的按钮：配对浏览器，网关已与某个实例配对时 `303` 到 `/app`，否则到 `/`。其他站点的请求像网关的表单那样被拒绝（`403`），也不用掉链接；链接不可用时应答上面那个 `403` 页面。其他方法是 `405`，`Allow: GET, HEAD, POST`。 |
| `GET /api/token` | 网关 | 网关的会话：`{"url": "https://<请求的主机>/auth/connect/<token>"}`，给第二个浏览器的链接。来自其他站点的请求返回 `403` `crossSite`，不生成链接，与实例一样；回答带 `Cache-Control: no-store`。 |
| `POST /gateway/connect` | 网关 | 已配对的浏览器从页面提交，表单字段 `link` 是某个实例的配对链接。网关与它配对成功时 `303` 到 `/app`；没人担保它的证书、且不是以前信任过的那个时，`200` 并显示要核对的指纹；不是配对链接时 `400`（地址不是主机名或 IP 地址、加上 1 到 65535 的端口或不带端口，也不是）；实例拒绝时 `403`；连不上时 `502`。出了什么问题，用网关页面上的一条横幅说明，输入框里保留着那个链接。 |
| `POST /gateway/trust` | 网关 | `link` 和 `fingerprint`，来自显示指纹的页面：与指纹相符的证书配对（地址上的证书不是展示过的那个时 `409`）。 |
| `POST /gateway/invite` | 网关 | 一个带有给另一个浏览器的链接的页面。 |
| `GET /gateway/forget` | 网关 | 网关忘记实例之前的询问：一个说明会发生什么的页面（`200`），不改变任何东西。浏览器未配对时 `401`；网关没有配对任何实例时 `303` 到 `/`。 |
| `POST /gateway/forget` | 网关 | 对询问的回答：忘记实例及在它那里的会话；`303` 到 `/`。 |
| `POST /gateway/revoke` | 网关 | `id`，来自页面上已配对浏览器的列表：结束那个浏览器的会话，以及用它生成的链接配对的浏览器的会话，连同它们生成的链接。`303` 到 `/`；发出请求的浏览器结束的是自己的会话（*退出登录*）时，它的 cookie 也被拿掉。没有哪个浏览器有这个 ID 时，什么也不结束。 |
| `POST /gateway/language` | 网关 | 让作为表单应答的页面按请求的 `?lang=` 所说的语言再显示一遍：`page`（`trust` 或 `invite`）与页面带着的字段（`link`，`trust` 还有 `fingerprint`）。它不与任何东西配对，也不生成链接；其他页面一律 `303` 到 `/`。 |
| `GET /app` | 网关 | 界面的单页面，给与网关配对、且网关在某个实例上持有会话的浏览器：`200`、`Cache-Control: no-store`，不向实例发请求（页面自己调用 `/api/*`）。任何页面都不能把它放进框架（`Content-Security-Policy: frame-ancestors 'none'`：会话 cookie 的 `SameSite=Lax` 能挡住其他站点的框架，却挡不住同一站点的，比如同一主机的另一个端口），不嗅探它的类型（`X-Content-Type-Options: nosniff`），也不发送 `Referer`（`Referrer-Policy: no-referrer`）。`Accept-Encoding` 接受 gzip 的浏览器（按 RFC 9110：`gzip` 或 `x-gzip`，或 `*`，权重大于 0 且不低于原样页面的权重；读不出的权重算 0）收到压缩后的页面（`Content-Encoding: gzip`，`Content-Length` 是压缩后的长度），大小约为原来的三分之一，由测试保证在 400 KB 以内，因为页面是 `no-store`，手机每次访问都要经移动网络下载。其他浏览器收到原样的页面。两种回答都带 `Vary: Accept-Encoding`。压缩后的页面由第一个接受它的请求制作一次。没有配对的浏览器重定向到 `/`（`302`）。接受 `GET` 与 `HEAD`；其他方法返回 `405`，`Allow: GET, HEAD`。 |
| `GET /manifest.webmanifest` | 网关 | 页面的 Web 应用清单，给任何浏览器，无需会话。只接受 `GET` 与 `HEAD`，其他方法返回 `405` 与 `Allow: GET, HEAD`。 |
| `/api/session/renew` | 网关 | 对已配对的浏览器，不论什么方法，一律 `403` `gatewayRenews`。在实例那里的会话是网关的，网关自己续期（见下文）；浏览器续了，会话就从网关手里被拿走。 |
| `/api/*` | 实例 | 带着网关的会话转发。 |

网关的表单需要已配对的浏览器（`401`）、网关自己的来源（`403`），且不超过 8 KiB（`413`；读不出来的表单是 `400`，请求体迟到的是 `408`），应答是 HTML：
被拒绝的表单得到一个与其他页面版式相同、说明原因和该怎么办的页面。不属于网关的路径（`404`）、用表单不接受的方法请求它（`405`，带 `Allow`）也一样。
页面一次只用一种语言，英文或简体中文：请求里 `?lang=` 说的（人自己的选择，网关用 cookie `vfox-plus-gateway-language` 记住一年，这个 cookie 里没有别的东西，
只在人做了选择时才设置，网页界面也把它作为自己页面的语言来读写），否则是那个 cookie 里的，否则是 `Accept-Language` 最先要求的（所有中文标签都按简体中文），否则是英文。页面在 `lang` 与
`Content-Language`（`en`、`zh-CN`）里声明语言，是 `Cache-Control: no-store`，随 `Accept-Language` 与 `Cookie` 而变，并带着一条 Content-Security-Policy：
不放行任何来源（`default-src 'none'`），图标用内联数据，只让网关自己的表单提交，页面唯一的样式与唯一的脚本凭为这次应答生成的 nonce 放行
（`style-src` 与 `script-src` 都是 `'nonce-…'`，都没有 `unsafe-inline`）。网关在
`/api/*` 路由上的拒绝是[带代码的 JSON](#错误)，与实例的拒绝一样：浏览器未配对是 `401` `notPaired`；网关没有配对任何实例
或会话已结束时，每个路由都是 `401` `gatewayNotPaired`；另一个网站的请求是 `403` `crossSite`；请求体迟到是 `408`
`requestTooSlow`；连不上实例，或实例的证书不是信任过的那张时，是 `502` `instanceUnreachable` 或 `instanceCertificate`，
这时界面的页面仍然提供，并显示它的调用得到的结果。实例的应答原样转交，它的 `401` 也一样。
浏览器上能认出它的东西（cookie、`Origin`、`Referer`、`Forwarded` 头）都留在网关里，实例的 `Set-Cookie` 不会到达
浏览器。

**续期。** 网关在启动时和之后每六小时，用 `POST /api/session/renew`（见[设备](#设备)）续一次它在实例那里的会话：它在实例的
设备列表里仍是同一台，会话自续期起有效 24 小时。没有这个路由（`404`）的实例比网关旧，网关会这样说：它没法续期，会话一天之内
就会结束，那个实例需要更新。收不到应答的续期（连接断了、实例 20 秒没有响应、隧道回了一个错误）会让网关手里还是原来的会话，而
实例若已处理了这个请求，就已把它换掉。网关保留这个会话继续用，五分钟后再续期一次：实例会把被换下的会话再接受十分钟，并用第一次续期
所生成的会话应答第二次续期（见[设备](#设备)），网关因此保持配对。更旧的实例会让之前的会话立即结束，所以一个带着旧会话在路上的
浏览器请求会被实例拒绝，网关同样不把它当成会话已结束：它用新会话把请求重发一遍。为此网关留着请求体，至多 1 MiB；请求体更大的
（插件文件，或这么大的备份导入）返回 `503` `sessionRenewed`，由客户端重发。

**离开配对。** 网关转发的东西，随它为之转发的配对结束而结束。网关改与另一个实例配对、忘记了实例，或得知会话已结束（实例
返回 `401`，或续期这么说）时，进行中的请求（包括事件流）都会结束，到实例的连接也关闭。当时进行中的请求，在网关现在有了另一个实例时
返回 `502` `instanceChanged`，没有任何实例时返回 `401` `gatewayNotPaired`。实例也会结束被它撤销的网关的事件流（见[设备](#设备)）：
通过网关读取它们的浏览器看到流结束，再次请求时被告知网关没有配对。此时网页界面请求的是它的配色（`GET /api/theme`），`401` 会把它带到网关的页面（见[界面](ui-spec.md#通用状态)）。

**浏览器的会话。** 网关为一个浏览器转发的东西，也随这个浏览器的会话结束而结束，就像设备的事件流在实例处那样（见[事件](#事件)）：
浏览器被撤销或退出登录，或它的 24 小时到了，它读取的事件流就结束，它进行中的请求返回 `401` `notPaired`，应答已经开始的则中断。
到那时实例可能已经照请求做了。24 小时按墙上时钟计算，网关每 25 秒看一次：网关所在的电脑如果睡过了这个时间，醒来后 25 秒内
结束它转发的东西。

**受邀的设备。** 网关的浏览器是网关自己的，实例并不认识它们。用经网关生成的链接（在网关提供的界面里点*配对手机*，即
`POST /api/web/pairing`）配对的设备，会被记为由网关邀请，所以在实例那里撤销网关时，它也一并被撤销。

## 分组、备份与预演

- `GET /api/groups`、`POST /api/groups {name}`、`PUT /api/groups {name,newName}`、`DELETE /api/groups?name=`：环境的分组。`PUT /api/groups/members {name,path}` 把项目放入分组（会离开原分组），`DELETE /api/groups/members?path=` 将其移出。`POST /api/groups/use {name,sdk,version}` 返回 201 与 `{tasks,skipped,before,unwritable?,unlink?,remembered?}`：`id` 是这次改动的名字，供撤销使用；每个能接受该版本的项目一个 `vfox use --project` 任务、被跳过的项目及原因，以及撤销要用的信息。`before` 按路径列出任务涉及的每个项目原先要求的版本（没有 vfox 项目文件的项目是它的 `.tool-versions` 要求的版本），原先什么也没要求的项目是空字符串（撤销时用 unuse）；不在其中的项目没有已知的原版本，或原版本无法原样写回，撤销就让它保持原样，因为那里放回去的只是猜测，可能拿走本是用户的版本。`unwritable` 按路径列出任务涉及的项目里原版本读到了但无法原样写回的，例如它的项目文件或 `.tool-versions` 要求的版本 `use` 写不回去（见[项目](vfox-cli-contract.md#项目)），撤销对这些说无法原样写回（`undoUnwritable`），不说没有读到（`undoUnknown`）。`unlink` 按路径列出原先不带符号链接（`--unlink`）使用该版本的项目，放回时保留这个选项。`remembered` 是该分组原先为这个插件记着的版本，没有时省略。`PUT /api/groups/versions {name,versions}` 按插件名整体替换分组记着的版本（版本为空的插件被拿掉），撤销时就是用它放回 `remembered`；vfox 不接受的插件或版本会被拒绝（`invalidPluginName`、`invalidVersion`），超过一百个插件也是（`invalidRequest`），别的分组是 404 `noSuchGroup`；被拒绝时什么也不改。分组里的版本都是 vfox 接受的，至多一百个。撤销使用（桌面端和网页界面做法一样）只在项目的文件仍然要求 vfox 为这次使用写下的版本（任务的 `wrote`，任务没有时是请求里的版本）时才把项目放回：其后被改过、或文件读不了的项目保持原样并指明（`undoChangedProjects`，排在原先版本没有读到的项目 `undoUnknown` 和无法原样写回的项目 `undoUnwritable` 之后）；分组也只在它仍记着这次使用设下的版本时才取回原先的版本。撤销的请求都针对改动所在的环境（电脑以外的环境是 `/api/environments/<id>/…`），不论页面那时显示哪个环境。`POST /api/groups/use/undo {id}` 在电脑上整体撤回这次改动，客户端离开后仍会完成：返回 201 与 `{tasks,left}`，即撤销用的任务，以及没有动过的项目 `left`，每个带 `path` 与 `reason`（`unknown`、`unwritable`、`changed`，或 `refused` 并附电脑的 `message`）。一次改动只撤回一次，再撤是 409 `groupUseUndone`；电脑不再保留的改动（只留最近二十次）是 404 `noSuchGroupUse`。网页界面在电脑有这个路由时用它撤回，电脑答 404 时才逐个项目放回。
- `GET /api/update` 返回 `{current,version,newer,page?,notes,truncated?}`：应用的最新发行版及其自述。`notes` 是桌面端所显示的行（HTML 注释和多余空行已去掉，超过 4000 个字符处截断，`truncated` 标明；第一行本身超长时在字符处截断，所以只写了一行的发行版说明留下它的开头，而不是什么也没有）：这是他人写的文本，客户端只当文本显示、从不当标记；`page` 仅当它是 https 地址时才有。电脑把结果保留十分钟，失败的一次查询保留一分钟；`?refresh=1` 重新向 GitHub 询问，但一分钟内至多一次（其余时候用保留的结果回答），GitHub 在被询问期间到来的请求等同一次查询，其中某个请求放弃，查询仍继续。端到端构建在 `VFOX_PLUS_E2E_UPDATE_API` 指向代替 GitHub 的地址时不做这些保留（`CheckReleaseEveryTime`）：每个请求都重新问那个地址（正在进行的查询仍被共用），所以会改变所提供内容的场景得到的就是它此刻提供的；别的构建都不这样。连不上 GitHub 时返回 200，`version` 为空、没有说明，不算错误：离线是正常状态，失败的请求会出现在浏览器的控制台里。
- `POST /api/groups {name,projects,versions,index}` 带上后三项中的任何一项，就把被忘掉的分组原样放回：列出的项目（未列出的、以及现在在别的分组里的会被略去）按原顺序、它保存的版本、以及它在分组中的位置（`index`，从 0 数起，0 是第一位；超出末尾就是末尾）。没有项目也没有版本的分组，只有位置能说明这是放回，所以请求里带了 `index`（0 也算）就是放回分组，放回分组的客户端也总是带上它，排第一位时同样如此（网页界面就是这样做的）。三项都没有的请求，在最后建一个空分组（`index: null` 视为没带）；列出了项目或版本却没带 `index` 的请求，把分组放回到第一位。别的分组已用此名时返回 409 `groupNameTaken`。
- `GET /api/backup` 返回设置的导出，其中没有带凭据的变量：名字里含有 `TOKEN`、`SECRET`、`PASSWORD`、`PASSWD`、`CREDENTIAL`、`PRIVATE`、`COOKIE`、`SESSION`、`AUTH`、`API_KEY` 或 `ACCESS_KEY`（下划线可有可无）的，或者以 `KEY`、`PAT`、`PASS`、`PASSPHRASE`、`PWD` 为一个词（两侧是下划线，`PATH` 不算；值是路径的 `PWD` 是 shell 的工作目录，会保留）的，或者值里在地址中写了用户的（`http://user:secret@proxy`）。`POST /api/backup {bundle,apply}` 返回 `{differences, applied}`：差异，以及设置是否真的改了，`apply` 为 true 时才会改（设置本来就与文件一致时 `applied` 为 false：什么也没改，也没有可撤销的）。设备用它改的，只是设备本来就能通过设置、网页界面与分组的路由改的东西（偏好、搜索、已忽略的发现、分组，以及设置会接受的更新镜像），电脑独有的一概不改：编辑器、vfox 的变量和项目保持原样（`settings.ImportFromDevice`），分组的成员只取已列出的项目。差异就是这个结果的差异，所以不会列出应用时不会做的改动。设置不可能有的值，等同于文件没提它；项目超过 5000、已忽略的发现超过 5000、变量超过 1000、搜索超过 1000、分组超过 200，或一个分组里的项目超过 5000 的文件不是导出（400 `notExport`）。文件里分组记着的版本要符合命令接受的写法（vfox 接受的插件名与版本，即 `core.IsValidPluginName` 与 `core.IsValidVersion`），至多一百个：分组已有同一插件时以文件里的为准，别的插件在分组记着的版本不到一百个时加进去，分组已有的一个也不会被拿掉。搜索的选择只在插件名有效、选择是命令的有效参数（`core.IsValidSearchArgument`：不为空、不以 `-` 开头、不含空白）时保留；它是不是插件列出的选择，导入时不检查（导入不知道插件配置档案），`PUT /api/sdks/<name>/search` 仍会拒绝它（`unknownSearch`）。导入在应用的那一刻按设置当时的样子进行，作为一次修改，撤销也是：别的设备其间所做的修改既不会被盖掉，也不会被撤回。`POST /api/backup/undo` 在设置未再变化时撤销上次导入，导入没能保存时也可以（500 `settingsNotSaved`，设置此后照常使用）；无论保存结果如何，只能撤销一次；没有应用过导入、或设置在那之后又变了时，返回 409 `nothingToUndo`。拒绝码：`notExport`、`nothingToUndo`。
- 拒绝码：`groupNameEmpty`、`groupNameLong`、`groupNameTaken`、`noSuchGroup`、`noSuchGroupUse`、`groupUseUndone`。
- **预演**（见[预演](ui-spec.md#分组预演备份与小工具)）。预演由电脑用它已知的信息算出（`state.ComputePlan`），与桌面端相同，所以各客户端说的一样。四个端点都是 `POST`，要会话和同源，每个环境在自己的路由下也有。
  - `POST /api/plan {entries}` 返回 `{plugins,versions,uses,env,conflicts,problems,commands}`，这些列表一定存在：应用这些条目会做什么，按执行顺序，以及它排入的命令（`commands[].line`）。它什么也不运行。它会等它所依据的信息：vfox 说出已装了什么、以及条目要在其中使用版本的项目要求什么，没读到的东西不会拿来做预演（vfox 问不到的项目，是使用版本的那个条目的问题，而不是“什么也不要求”的项目）；注册表、系统里的 SDK 和其他项目只等几秒，没有回答就略去。vfox 说不出已装了什么时返回 502，没有及时回答时返回 504。条目是 `{sdk, source?, version?, scope?, project?}`：`source` 是插件网址（电脑上的文件会被 `pluginSourceRefused` 拒绝），`scope` 是 `global` 或 `project`，`project` 是列表里的文件夹（别的文件夹是 `noSuchProject`）。一个预演接受一到一百个条目；vfox 不接受的条目、或没有注册表列出的插件，放在 `problems` 里，不会让预演失败。
  - `POST /api/plan/apply {entries}` 按电脑此刻已知的信息重新算一遍，返回 201 与 `{id, plan, tasks}`：每条命令一个任务，按顺序，合起来是一次运行。电脑保留最近二十次运行。无事可做时返回 409 `planEmpty`；vfox 太旧的环境与其他修改一样拒绝它。
  - `POST /api/plan/cancel {id}` 取消这次运行里尚未结束的任务，返回 201 与它的任务。`POST /api/plan/undo {id}` 排入撤销这次运行中已成功任务所做之事的命令，后做的先撤：先前生效的版本，连同它原先的 `--unlink` 一并放回；卸载一次安装所装上的那一个版本，电脑靠安装开始前和成功后各读一次已装的 SDK 得知它（所以 `latest`、`22` 撤掉的是它们变成的版本，发现版本早已在那里的安装不撤任何东西）；移除预演添加的插件。返回 201 与 `{tasks, undone?, skipped?}`：撤销用的任务、这次撤销处理过的运行任务的 id（`undone`），以及已成功却不撤回的任务及原因（`skipped`：`{task, line, reason, message?}`，`reason` 为 `unknown` 表示原先的状态没读到，`unwritable` 表示一次 `use` 换掉的版本读到了但无法原样写回（`use` 写下的正是原来的版本时不算），`ambiguous` 表示这次安装装上的不止一个版本，`invalid` 表示 vfox 不接受这个名字，`changed` 表示一次 `use` 设定的内容已经不在了，`unread` 表示它设定的内容读不到、无法核对，`inUse` 表示一次安装或插件添加所带来的东西可能还被某次没撤回的 `use` 指着；客户端不认识的原因照原样显示 `message`。撤回 `use` 之前，电脑会重新读一次它设定的内容（全局生效的版本，或项目文件要求的版本）：只有仍然是那次 `use` 设定的值时才放回原值，已经等于放回后的值就什么也不做；其他情况一律保持原样：之后被别的 `use`、人或设备改过（`changed`），或读不到（`unread`）。同一处另有排队或运行中的 `use` 或 `unuse` 时，用其中最后一个将要写入的值代替现状：它正是这次运行设定的值时，撤回排在它之后；是别的值时按 `changed` 保持原样。同一次运行里设定同一处的几次 `use`，要等它们都不在排队或运行时，才用一条命令一起撤回。没撤回的 `use` 可能还指着的版本不卸载，装着它的插件也不移除（`inUse`）：原因是 `unknown`、`unwritable` 或 `unread` 的 `use`，以及现状仍是该版本（只写一部分也算，如 `24` 之于 `24.11.1`）的 `changed`。这样的 `use` 还在排队或运行时，两者都不动，留给撤回那个 `use` 的撤销。猜错会拿走用户已有的东西，所以不猜）。撤销排的每一个卸载和移除插件，轮到自己时都会再查一次：插件只要还装着任何版本就不移除（`vfox remove` 会连之后装的版本一起删掉），版本是当前全局版本时不卸载，这次运行里的 `use` 仍指着它时也不拿走（例如撤回 `use` 的任务失败或被取消了）。遇到这些情况，或读不到现状时，任务不执行任何命令就失败（`not run: it is still in use`、`not run: it could not be checked`），重试会再查一次；它还在排队时有人直接下了同一条命令，则照人的要求执行，不做这项检查。每个任务只处理一次，不论它何时结束：在还在运行的任务之后来的撤销会撤回那一个，还没有任务成功时 `tasks` 是 `[]`。撤销至少处理过这次运行的一个任务、且已没有成功而尚未处理的任务时，返回 409 `planUndone`；没有任何任务成功的运行没有可撤回的东西，每次撤销都返回 201 与 `tasks: []`。客户端在这次运行的任务都结束之后才提供撤销：来得更早的撤销只撤回已经结束、且没有还待运行的任务依赖的部分，其余留给下一次撤销。`use` 的插件已经不在，就没有可放回的内容；它设定的版本被卸载、vfox 换到了别的版本时，这次 `use` 按 `changed` 保持原样。电脑不再保留的运行是 404 `noSuchPlanRun`。
  - 拒绝码：`planEmpty`、`noSuchPlanRun`、`planUndone`。
