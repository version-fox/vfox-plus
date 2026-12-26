# vfox CLI 契约

> [English](../../en/dev/vfox-cli-contract.md)

本文规定 vfox-plus 如何驱动 vfox 命令行工具：跑哪些命令、什么环境、如何读取输出、
如何报告错误。描述 **vfox 1.1.1**；捕获输出在
[`shared/fixtures`](../../../shared/fixtures)，期望解析结果在 `cases.json`。

最低支持 vfox **1.1.1**：1.1.0 新增 link、doctor、alias、path.mode、install --use
命令与插件 Detect、Fingerprint 钩子；1.1.1 新增 `current --json`、`doctor --ignore`、
`install --as`、`migrate`、`include-path`、`lib-path` 与 `github.baseUrl`，拒绝会损坏文件的
名称和版本，卸载时切换版本也不再需要 shell 钩子。更早版本的 vfox
[只读](environments.md#运行环境中的-vfox)：应用列出它已有的内容，不用它做任何改动。

## 运行 vfox

### 进程

- 直接 spawn 可执行文件，传参数向量。永不经 shell，避免名称与版本被解释。电脑之外的运行环境中，
  命令经一个固定的 shell 脚本[原样传递参数](environments.md#运行命令)。
- 立即关闭标准输入。vfox 发现不在终端即永不提问；开着 stdin 会让意外提问挂起。改变东西的命令在 Unix 上
  运行于自己的会话，它启动的任何东西都无法在应用的终端里提问，[取消](#取消)时也会全部结束。
- 标准输出与标准错误按 UTF-8 读取，坏字节替换。
- 先校验用户输入再传递：插件名以及添加插件时用的别名匹配 `^[a-z][a-z0-9_-]*$`，至多 64 字节（`core.IsValidPluginName`，
  插件配置档案、它的 schema 以及读取插件文件夹时用的也是它）；版本（`core.IsValidVersion`，分组记着的版本也按它来）不得以 `-`
  开头，不得含任何文字的空白（也包括不换行空格与垂直制表符）、控制字符或格式字符（NUL、转义符、零宽空格）、`@`，或 shell 当作不止是名字的字符（``$ ( ) & | ; < > ` ' " * ? ! [ ] { } #``），也不得是路径，即不得含 `/` 或 `\`，也不得是 `.` 或 `..`；配置键为点分隔标识符。
  防止 `--all` 之类插件名的选项注入。
- vfox 按小写名称查找插件，带大写字母名称添加的插件从此找不到
  （[version-fox/vfox#883](https://github.com/version-fox/vfox/issues/883)）。vfox 拒绝不是「字母开头、后跟字母、
  数字、`_` 与 `-`」的名称；应用对用户输入、配置档案或另一台设备给的名称都这样要求，并且要求小写。项目文件里
  带大写写法的工具就是同名小写插件，与 vfox 的读法一致。版本的名称，包括链接版本和版本别名，vfox 存在别处，
  仍按 `^[A-Za-z0-9][A-Za-z0-9._+-]*$`。
- 版本的第二个副本（`install --as`）的名称是一个版本名称，且不能只由数字和点组成，否则会被当成版本号。
- 版本不得是路径。vfox 从 1.1.1 起拒绝这样的版本
  （[version-fox/vfox#899](https://github.com/version-fox/vfox/issues/899)：此前，来自任何人的 `.vfox.toml` 里写
  `testsdk = "x/../../../../Documents"` 会删掉用户的 `Documents`），应用也不把这样的版本交给 vfox，无论它来自项目、
  插件配置文件（其简写同样不得是路径）、另一台设备还是用户填写的输入框。插件自己的 `PreInstall` 钩子把名称解析成
  什么版本，由 vfox 检查。

### 环境

从 GUI 环境出发，再：

| 变量 | 动作 | 原因 |
| --- | --- | --- |
| `__VFOX_SHELL`、`__VFOX_PID`、`__VFOX_CURTMPPATH`、`__VFOX_INITIALIZED` | 删除 | 激活 shell 设置。GUI 若从此类终端启动，否则会作用于该终端会话域。 |
| 用户变量（`extraEnvironment` 设置） | 添加 | `VFOX_NODEJS_MIRROR` 等下载镜像在 shell profile，桌面启动器不读。 |
| `NO_COLOR` | 置 `1` | 关掉多数输出颜色（<https://no-color.org>）。 |
| `__VFOX_SHELL` | 仅 `vfox use` 置 `bash` | 见[选择版本](#选择版本)。 |

其余透传，含 `VFOX_HOME`：设置时 vfox 把插件、缓存与配置放在该共享目录而非
`~/.vfox`。

Windows 的变量名不区分大小写，应用拼出环境时也一样：额外环境里名为 `PATH` 的变量会替换
应用自己的 `Path`，会话变量不论大小写都会删掉。因此传给进程的变量里不会有仅大小写不同的两个
（否则 Windows 只留后出现的那个，哪个都有可能）；其他系统上它们是不同的变量，全部传递。
变量按名字顺序交给进程，同一个环境总是同一个列表。

家目录（vfox 在其下放 `.vfox`）在 Windows 上是 `%USERPROFILE%`，不管 `HOME` 是什么
（有些 MSYS 的 shell 会设置它），其他系统上是 `$HOME`。应用读取已安装插件的文件夹、复制插件文件用的
vfox 临时目录、ssh 的配置以及选择器的起始位置用的是同一个查找。

### 工作目录

vfox 从工作目录读*项目*配置（`.vfox.toml`，启用时还有 `.nvmrc` 等旧版文件），不看父目录。
与项目无关的命令一律在不可能含此类文件的目录跑：**文件系统根**（Unix `/`，
Windows 系统盘根如 `C:\`）。不用家目录：asdf 用户家目录常有 `~/.tool-versions`。

项目域命令在项目目录跑。

### 会话目录

每次 vfox 调用创建 `<home>/.vfox/tmp/<yyyymmdd>-<pid>`（Unix `~/.vfox/tmp`，
Windows `%USERPROFILE%/.vfox/tmp`），`<pid>` 为父进程 PID。GUI 直接 spawn vfox，
每天共享一目录；vfox 清理旧的。

## 输出约定

- 命令返回的错误 exit code 1 打印到**标准错误**。失败前打印的内容（如安装失败原因）留在标准输出。
- 用法错误（`cli.Exit`）打印到**标准错误**，exit code 1。
- 下载进度条打印到**标准错误**。忽略 `NO_COLOR`，含 ANSI 颜色码，用回车重绘：
  `\rDownloading...  42% [====>     ] (1.2 MB/s) [3s:4s]\r      \r`。
- 树与状态字符为 UTF-8（`├ └ │ ─ ┬ ✓ ✗ —`）。

解析器因此：

1. 去 ANSI 转义（CSI、OSC 与两字节转义），即使有 `NO_COLOR`；
2. 按 `\n` **与**孤立 `\r` 分行；
3. 跳过所有不认识的行，不失败。

### 错误

失败命令（exit code ≠ 0）展示消息由其输出计算：

1. 取标准输出与标准错误的有意义行（非空、非下载进度行）。
2. 取最后一行；若为通用尾 `failed to install …` 且前面还有行，取前面更具体的一行
   （`failed to download maven@3.9.16 file, err:unexpected EOF`）。1.0.13 起尾在标准错误，
   该行在标准输出。
3. 无行可取则报 exit code。

插件钩子抛出的错误会连同 Lua 堆栈一起打印：

```text
plugin [PreInstall] method error: ~/.vfox/plugin/java/hooks/pre_install.lua:42: No JDK found for 99-tem on linux/amd64. …
stack traceback:
	[G]: in function 'error'
	~/.vfox/plugin/java/hooks/pre_install.lua:42: in main chunk
	[G]: ?
```

所以第 1 条还会去掉 `stack traceback:` 行与其后以制表符缩进的行，并去掉 `plugin [<hook>] method error:` 里的文件名与行号：
留下的是插件说的那句话 `No JDK found for 99-tem …`，而不是 `[G]: ?`。这对按名称安装很重要，因为名称写错了要由插件来报告。
夹具：`install-plugin-error`。

可执行文件根本起不来报 vfox 缺失。

## 查询

只读查询并发跑。

查询两分钟后结束，连同 vfox 启动的进程一起，和取消命令一样（见[取消](#取消)），界面随后说明 vfox 没有回答
（`vfox.TimeoutError`）。两分钟是四个网络回答的时间，每个按 vfox 默认等一个回答的时长 30 秒计（`plugin.http.timeout`，
涵盖插件发出的每个请求的连接、响应头与整个回答）：足够让一次搜索经过慢速网络取回好几份列表，也足够在有许多 SDK 的机器上跑 doctor 或探测。
这项设置没有上限，所以查询到了两分钟时会向 vfox 询问它（`vfox config plugin.http.timeout`），若用户把它调长了，就继续等到这项设置的四倍：
设为 `2m` 时，一次搜索最多可以用八分钟。按时回答的查询什么也不问；启动配置自己设了时限（`QueryTimeout`）的查询保持那个时限。
vfox 读取插件仓库（`vfox available`）时自己不设任何时限，所以那里卡住的连接靠这个时限来结束。任务不是查询：安装会在
`plugin.http.downloadTimeout` 允许的时间内下载（默认 30 分钟），并构建插件要构建的东西，它没有时限，直到 vfox 结束或任务被取消。
没人再等的查询立即结束：已安装 SDK、插件仓库、doctor 或某个项目的查询，在更新的加载取代它时（每个任务结束后项目都会重新读取），
或在它的环境改变或消失时。
在另一个运行环境里，结束的是进入该环境的程序（`ssh`、`wsl.exe`、`docker`）；它在里面运行的东西可能继续运行，直到自己结束，
因为 `wsl.exe` 和 `docker` 都不传递信号。

### 版本

```console
$ vfox --version
vfox version 1.1.1
```

版本为首个 `\d+.\d+.\d+…` 词。夹具：`version`。

### 已安装 SDK：`vfox list` 与 `vfox current`

两命令都跑，按插件名合并结果。

```console
$ vfox list
All installed sdk versions
├─┬maven
│ ├──3.9.16
│ └──3.8.9
├──mvn2
└─┬nodejs
  ├──24.11.1
  └──22.21.0
```

匹配 `^([│ ]*)[├└]─[─┬](.+)$` 的行为项；首组长度除以 2 为深度。深度 0 为插件
（叶 `├──name` 为无版本插件），深度 1 为上个插件的版本。vfox 1.1.0 起版本带链接与别名的注记，
解析时去掉：`17-system (linked → /usr/lib/jvm/java-17) [alias: j17]` 解析为 `17-system`；版本的第二个副本带着
它所装的版本，如 `3.12-db (3.12.7)`，解析为 `3.12-db`。顺序保留。
未装插件时 `vfox list` 失败 `you don't have any sdk installed yet` 而 `vfox current` 无输出；
这是空结果而非错误。夹具：`list`、`list-empty`。

```console
$ vfox current
maven -> 3.9.16
mvn2 -> N/A
nodejs -> 24.11.1
```

每行 `<名称> -> <版本>` 或 `<名称> -> N/A`。要求的版本没有安装时 vfox 说明原因，如
`ninja -> N/A (1.11.1 in project scope, not installed)`；应用从中读出版本和作用域。在文件系统根目录里只有全局设置
会要求版本，所以这样一行说的是一个没有安装的全局版本，应用会指出并提供安装。vfox 1.0.x 在版本前加 `v`，应用只对
低于 1.1.0 的 vfox 把它去掉（版本来自检查）；1.1.0 起 vfox 原样打印存储的名称，所以名为 `v9.9.9` 的链接版本在
`vfox current` 里和在 `vfox list` 里一样是 `v9.9.9`，也是当前版本。`vfox current <sdk>` 对单个插件打印
`-> <版本>`。`vfox current` 反映 global < session < project 作用域链，故必须在 `/` 跑。夹具：`current`、
`current-unset`、`current-empty`、`current-missing`。

### 项目要求什么：`vfox current --json`

```console
$ vfox current --json
{
  "sdks": [
    {"sdk": "maven", "required": "9.9.9", "scope": "global", "installed": false, "active": null},
    {"sdk": "nodejs", "required": "24.11.1", "scope": "global", "installed": true, "active": "24.11.1"}
  ]
}
```

每个已添加插件都列出：`required` 是设置里首先要求的版本（项目、会话、全局依次），`scope` 是写在哪里，
`installed` 是否已安装，`active` 是 vfox 放进 `PATH` 的版本——要求的版本没装时它和 `required` 不同。对确认是
1.1.1 或更新的 vfox，应用在项目文件夹里运行它（见[项目](#项目)），否则读 `vfox current` 的行。夹具：
`current-json`、`current-json-missing`。

### 插件信息

```console
$ vfox info nodejs --format '{{.Name}}{{"\x1f"}}{{.Version}}{{"\x1f"}}{{.Homepage}}{{"\x1f"}}{{.InstallPath}}{{"\x1f"}}{{.Description}}'
```

Go 模板以 ASCII 分隔符 `0x1F` 分隔字段（字段中不可能出现）。描述为末字段，可含换行；
多余字段拼回描述。夹具：`info`、`info-unknown`。

`vfox info <名称>@<版本>` 打印某版本安装目录，未安装打印 `notfound`。夹具：
`info-version-path`、`info-version-not-installed`。

`vfox info --json <名称>[@<版本>]` 回答一个 JSON 对象，至少有 `name`、`version`、`installed`、
`origin`（`installed` 或 `linked`）、`target`（链接指向的目录，安装的版本为空）与 `home`（运行时目录，
例如 `JAVA_HOME`）。GUI 读 `origin` 与 `target` 区分链接版本。夹具：`info-json`。

### 可安装版本

```console
$ vfox search nodejs
Available versions:
 - 26.12.0 [npm 11.20.0]
 - 24.22.0 (LTS) [npm 11.19.1]
 - 3.9.16 (installed)
```

标准输出非终端时 vfox 打印 plain 列表而非交互选择。每项以 ` - ` 开头，形为
`<版本>[ (<备注>)][ [<工具> <版本>,…]][ (installed)]`，从右解析：`(installed)` 后缀、
方括号附加（逗号分隔，每项 `<工具> <版本>`，版本可空）、圆括号备注。
版本为首词。夹具：`search-maven`、`search-maven-installed`、`search-nodejs`、
`search-unknown`。

版本安装态以 `vfox list` 为准而非 `(installed)`，免得每次重搜。搜索可能耗时数秒，
插件走网络（除非 vfox 缓存，`cache.availableHookDuration`）。

#### 搜索参数

```console
$ vfox search java
$ vfox search java tem
$ vfox search java all
```

插件名后面的内容会作为 `ctx.args` 交给插件的 `Available` 钩子；多数插件忽略它，但 vfox-java 接受发行版的
简称或全称（`tem`、`temurin`）或 `all`，列出那个发行版，而不是不带参数时列出的 jdk.java.net 上的 OpenJDK
（Linux loong64 上是 `loongnix`、`lnxabi1` 与 `lnxabi2`）。vfox 按参数列表分别缓存答案。应用传一个参数，取自
插件[配置档案](architecture.md#插件配置档案)里的选择项，默认项不传参数。每个参数都要检查：不能为空、
不能以 `-` 开头、不含空白与控制字符。`java all` 的列表有 2683 项，备注的形式有 `LTS`、`JavaFX` 与
`LTS, JavaFX`，版本名带发行版：`21.0.12.1+1-tem`、`25.0.4+9-librca-fx`。夹具：`search-java`、
`search-java-tem`、`search-java-all`、`search-flutter`（它的备注是通道，附带工具为 `[dart <版本>]`，最早的版本
是空的 `[dart ]`，分支的构建带 `(OpenHarmony)`）。

### 插件仓库

```console
$ vfox available
AVAILABLE PLUGINS

  bun                 ✗  https://github.com/arfaWong/vfox-bun
  nodejs              ✓  https://github.com/version-fox/vfox-nodejs

  Use 'vfox add <plugin>' to install
```

`^\s+(\S+)\s+([✓✗])\s+(\S+)\s*$`：名称、官方（✓）与主页。夹具：`available`。

### 配置

```console
$ vfox config --list
plugin.http.timeout = 0s
proxy.url =
proxy.enable = false
…
```

每行 `<键> = <值>`；值可空。未知键按文本展示编辑，GUI 跨 vfox 版本可用。
vfox 1.1.1 的键：

| 键 | 类型 | 说明 |
| --- | --- | --- |
| `proxy.enable` | `true` / `false` | |
| `proxy.url` | URL | |
| `registry.address` | URL | 空为官方仓库。 |
| `storage.sdkPath` | 目录 | 必须存在可写。 |
| `legacyVersionFile.enable` | `true` / `false` | `.nvmrc`、`.node-version`、`.sdkmanrc`、`gradle/wrapper/gradle-wrapper.properties` 等。 |
| `legacyVersionFile.strategy` | `specified` / `latest_installed` / `latest_available` | |
| `cache.availableHookDuration` | 时长（`12h`），`-1` 永久，`0` 关 | |
| `plugin.http.timeout` | 时长，`0s` 为默认（30 s） | |
| `plugin.http.downloadTimeout` | 时长，`0s` 为默认（30 min） | |
| `gitignore.enable` | `true` / `false` | 项目域加 `.vfox/` 到 `.gitignore`。 |
| `diagnostics.onUse` | `true` / `false` | `vfox use` 时警告被盖住与漂移的 SDK。 |
| `diagnostics.ignore` | 列表，如 `[]` | 不报告的检查 ID。 |
| `github.baseUrl` | URL | `vfox upgrade` 与插件下载访问 GitHub 的镜像，下载不做校验；空为 GitHub 本身。 |
| `path.mode` | `legacy` / `baseline` / `aggressive` | 1.1.0 起默认 `baseline`。 |
| `path.preserve` | 目录列表 | `baseline` 与 `aggressive` 下保留在前的目录。 |
| `aliases` | 映射，如 `map[]` | 版本别名；经 `vfox alias` 编辑，勿手改。 |

`vfox config <键> <值>` 设值，`vfox config --unset <键>` 重置。
1.1.0 起只写被设置的键。非法值按 vfox 消息失败，如 `cache.availableHookDuration: time: invalid duration "notaduration"`（夹具
`config-set-invalid-duration`）。设 section、列表或表格为键会失败（`aliases holds a list or a table, which
cannot be set from the command line: edit …`），所以 `diagnostics.ignore`、`path.preserve` 与 `aliases`
只能重置：解析器把它们（以及任何打印成 `[…]` 或 `map[…]` 的值）标记为列表，界面不为它们提供输入框。删不存在的键成功且不重写文件。未知键**静默成功**（exit code 0），故只提供
`--list` 打印过的键。夹具：`config-list`、`config-set`、`config-get`。

### 健康、别名与链接版本

```console
$ vfox doctor --json
{"ok": true, "findings": []}
$ vfox alias list
java@j17 -> java@17.0.9-tem
```

`vfox doctor [--json] [<sdk>[@<版本>]]` 检查 vfox 与已安装的 SDK。
给人看的输出是 `No problems found.` 或 `Found … errors, … warnings and … notices.`，每个发现带 `fix:`；
`--json` 回答 `{"ok": bool, "findings": [{id, severity, sdk, version, message, detail, hints, fix, ignored}]}`
（`sdk`、`version`、`detail`、`hints`、`fix` 与 `ignored` 为空时省略），仅未忽略的 error 才以 1 退出，报告照样写在
标准输出。所以应用在退出码为 0 或 1 时都读取报告；其他退出码，或退出码 1 却没有报告，才算失败。`--adopt` 只补写
缺失的收据（收据出现前安装的版本），以后能查漂移。

vfox 1.1.1 的检查项、`detail` 里的事实，以及应用对每一项能做什么（`vfox.DoctorFinding.Action`，各界面一致）：

| ID | 级别 | `detail` | `fix` | 操作 |
| --- | --- | --- | --- | --- |
| `sdk.drift` | 安装的为 `warn`，链接的为 `info` | 每个变化的事实：`{"head": "<原值> -> <现值>"}`（插件读不出时现值为空） | `vfox install --reinstall <sdk>@<版本>`；链接版本没有，因为 vfox 不拥有它 | 重装；链接版本无操作 |
| `sdk.no-receipt` | `info` | | `vfox doctor --adopt <sdk>@<版本>` | 收编 |
| `sdk.fingerprint-failed` | `warn` | | | 无 |
| `sdk.link-dangling` | `error` | `{"target": "<目录>"}` | `vfox uninstall <sdk>@<版本>` | 取消链接 |
| `sdk.payload-empty` | `error`，目录在时为 `warn` | `{"directories": "…"}` | 缺命令的安装版本给 `vfox install --reinstall …`；其他情况没有 | 有该 `fix` 时重装；否则无 |
| `sdk.envkeys-failed` | `error` | | | 无 |
| `sdk.install-interrupted` | `warn` | | `vfox install <sdk>@<版本>` | 安装 |
| `sdk.plugin-missing` | `warn` | | `vfox add <sdk>` | 添加插件 |
| `plugin.incompatible` | `warn` | | `vfox upgrade` | 无：vfox 按其安装方式升级 |
| `alias.dangling` | `warn` | | `vfox alias unset <sdk> <别名>` | 删除别名 |
| `path.shadowed` | `warn`，有意保留在前时为 `info` | `directory`、`commands`、`winner`、`source` | | 无 |
| `path.unusable` | `error` 或 `warn` | `path` | | 无 |

只有带 `Fingerprint` 钩子的插件会漂移：vfox-flutter 记录检出的提交（`head`），`flutter upgrade` 会移动它；
vfox-gradle 记录启动器 jar（`launcher`）。vfox 重装前先删掉旧副本，所以下载失败的重装会让这个版本消失；界面在执行前
说明这一点。`diagnostics.ignore` 屏蔽某项，之后它是 `ignored`。`vfox doctor --ignore <id>[:<sdk>[@<版本>]]` 只对
一次运行做同样的事；应用把用户忽略的发现按同样的写法、按运行环境存在自己的设置里，并自己应用到报告上，所以忽略和
取消忽略立即生效。

应用在总览展示时读取报告；读过之后，在任务结束、vfox 可执行文件或其配置变化、刷新时，以及窗口获得焦点或应用恢复时
发现报告超过期望的时效时重读。它从不向过旧的 vfox 要报告。

应用在未激活的 shell 里运行 vfox（见[环境](#环境)），所以 vfox 总会发现 `path.not-activated`：Linux、macOS 上是 `error` 且退出码为 1，Windows 上是 `warn`。它说的是发问的进程，而不是用户的终端（总览另有激活命令给用户看），所以应用去掉它，再按剩下的结果重新得出 `ok`。夹具：`doctor` 与 `doctor-json`（在已激活的 shell 里）、`doctor-json-not-activated`（应用运行时的情况）。CI 在 Linux、macOS 与 Windows 上用真实的 vfox 运行健康检查（[`activation_integration_test.go`](../../../mygo/core/vfox/activation_integration_test.go)）。

`vfox alias list [<sdk>]` 每行打印 `<sdk>@<别名> -> <sdk>@<版本>`，没有别名时打印 `No aliases defined. …`。
`vfox alias set <sdk> <alias> <version>` 命名已安装版本，`vfox alias unset <sdk> <alias>` 删除；别名可用在
版本可用的任何地方（`use`、`uninstall`、`info`），从不写入 `.vfox.toml`。夹具：`alias-list`。

`vfox list` 给链接版本（`17-system (linked → /opt/jdk)`）与别名（`[alias: j17]`）加注记，解析只取版本名。
`vfox info --json` 用 `origin` 与 `target` 区分链接与安装。

### 项目

项目是带 `.vfox.toml` 的文件夹（没有 `.vfox.toml` 时 vfox 读 `vfox.toml`），`[tools]` 写明每个插件的版本，值是字符串或带
`version` 的表。只差大小写的两个名称，vfox 和应用都取全小写的那个：

```toml
[tools]
nodejs = "24.11.1"
java = { version = "21-tem" }
```

应用像 vfox 一样用 TOML 解析器读取该文件（至多 256 KiB），再在该文件夹里问 vfox 哪些版本生效。文件可能来自任何人，
而解析器的耗时与表嵌套深度的平方成正比（BurntSushi/toml v1.6.0，vfox 用的也是它：8 KB 里嵌套 2000 层行内表要 0.3 秒，
32 KB 要 5 秒，没有任何括号、有 4 万段的一个键要十四分钟以上；
[version-fox/vfox#907](https://github.com/version-fox/vfox/issues/907)）。所以嵌套超过 32 层的文件不会被解析，也不会就它的项目去问
vfox，界面把这个项目显示为无法读取，并说明是哪一行。一层是表头的一段、键的一段（`a.b.c` 有三段），以及每个还没闭合的 `[`
和 `{`；项目文件至多三层。这个上限留出十倍的余量，是该解析器的 master 拒绝表的深度 128 层的四分之一（还没有哪个发布版本有这个限制）。
它允许一个文件花多少时间，由 `BenchmarkReadingTheDeepestProjectFile` 测量：一个 256 KiB 的文件，每一行都嵌套到上限允许的深度。
最贵的是共用一个前缀、各有 31 段的键，读一次要 0.48 秒，而同样大小、不嵌套的文件要 0.06 秒（在一台繁忙的 Ryzen 7 7840HS 上
跑五次的中位数）；耗时大致与上限同比增长，16 层 0.23 秒，64 层 0.73 秒，128 层 1.6 秒。所以更低的上限只能让有意做慢的文件少花
四分之一秒，却会拒绝更多 vfox 能读的文件。应用问 vfox 的是在该文件夹里运行 `vfox current --json`（旧版本的 vfox
用 `vfox current`），它对每个插件说明要求的版本、是否已安装、实际生效的是哪个。未安装、只写了一部分（`21`）或写的是
别名（vfox 在这里不解析它们）的版本即缺失，生效的可能是另一个版本，如全局版本。vfox 1.1.1 还会为项目文件没有提到的
插件读取项目里的版本文件，如 `.nvmrc`：应用同样显示这些工具，但不提供从项目中移除，因为它们不在项目文件里。

只有 `.tool-versions`、没有 vfox 项目文件的文件夹是例外：任何读取它的 vfox 命令都会在旁边写出一个 `.vfox.toml`，之后以
它为准。所以应用像 vfox 那样自己读取这个文件（每行一个名称和一个版本，`#` 起是注释，写了多个版本的行忽略），用已安装
版本和全局生效版本推断那里生效的版本，不在该文件夹里运行任何 vfox；旁边的其他版本文件（如 `.nvmrc`）在那里不读取。
没有任何一行写着一个工具和一个版本的 `.tool-versions` 交给 vfox，这时 vfox 什么也不写。对缺失的工具，应用提供写法只写一部分或用别名指到的已安装版本（`21` 指 `21.0.8`）供项目使用；
没有时提供 `vfox install --yes <插件>@<版本>`，它会先添加缺少的插件。应用从不运行 `vfox install --all`。
缺失工具的插件名或版本若不可交给 vfox（见[进程](#进程)），应用不安装它：界面说明原因，而不提供安装。

在只有 `.tool-versions` 的文件夹里 `vfox use --project`，写出的就是那个 `.vfox.toml`。`.tool-versions` 留着，但 vfox 不再读它，`.vfox.toml`
里一个工具也不剩时也一样：把插件删掉（`vfox unuse --project`）并不会让 `.tool-versions` 原来要求的版本回来。所以撤销使用（[分组](ui-spec.md#确认与对话框)里的和计划里的）要用
`vfox use --project` 把那个版本写回去，而且只在写回的结果与原文一致时才这么做，也就是它本身就是一个已安装版本的名字：vfox 写入的是名字所指的版本（`22` 记为 `22.21.0`，别名记为它所指的版本，
`latest` 记为它找到的版本），没有已安装版本对得上的名字则被拒绝。做不到时撤销让项目保持原样并说明，绝不把插件删掉。`.vfox.toml` 或 `vfox.toml` 要求而 vfox 在那里并未生效的版本（例如有人手写了只写一部分的版本）也一样：计划即使名字相同也会去使用它，而撤销这次使用不会在原处写下别的版本。若这次使用写下的正是原来的名字（原先要求的版本只是还没安装时就是这样），那么除了它略去的 `--unlink` 之外没有要放回的东西。任何命令都带不了的版本（`22.*`）指明原因。其他版本文件（如 `.nvmrc`）什么也不丢：插件从 `.vfox.toml` 删掉后
vfox 照样读它们。出于同样的原因，撤销分组里的使用时，项目文件是与 vfox 为这次使用写下的版本比较（任务成功后应用立即读出），而不是与当时指定的名字比较。

### 机器上的 SDK

机器上已有的安装用不带 `--yes` 的 `vfox link --detect <sdk>` 列出，不链接任何东西；因为没有人能确认，它以 1 退出：

```console
$ vfox link --detect java
Skipping 17.0.12: /opt/jdk-17 is already linked as 17-system
Skipping 21.0.12.1+1-tem: a version of that name is already installed
Found:
  java@21.0.4-ms  /opt/jdk-21  (Microsoft JDK (LTS))
Use the -y flag to link what was found in non-interactive environments
```

最后一行写到标准错误，其他行写到标准输出。插件的 `Detect` 钩子找到安装；vfox 把它已经知道的略过，在 `Found:` 之前
每个写一行 `Skipping`：

| 行 | 原因 |
| --- | --- |
| `Skipping <名称>: a version of that name is already installed` | 已安装 |
| `Skipping <名称>: <路径> is already linked as <版本>` | 已链接 |
| `Skipping <名称>: an alias of that name already points to <版本>` | 别名 |

提供的每个安装是 `<sdk>@<名称>`（vfox 用小写写 SDK 名）、两个空格、路径（可以含空格和括号），可选地再跟两个空格和
括号里的说明。没有新发现时 vfox 说 `No new <sdk> installations found.` 并以 0 退出，之前可能有 `Skipping` 行。没有
`Detect` 钩子的插件会说 `<sdk>: the plugin cannot detect SDKs installed elsewhere` 并以 1 退出。组织内插件返回的名称都是
vfox 接受的名称（`^[A-Za-z0-9][A-Za-z0-9._+-]*$`，且不是 `latest`），但插件可能返回任意文本，例如 `1.0 beta` 或
`17.0.2 (Oracle)`：应用照原样显示，但不用它作为链接的名称（见下文）。version-fox 组织的插件中带这个钩子的有
vfox-clang、vfox-cmake、vfox-dart、vfox-deno、vfox-dotnet、vfox-elixir、vfox-erlang、vfox-etcd、vfox-flutter、
vfox-golang、vfox-gradle、vfox-groovy、vfox-java、vfox-kotlin、vfox-maven、vfox-nodejs、vfox-php、vfox-python、
vfox-scala 与 vfox-zig。夹具：`detect-system-*`。

单个发现用 `vfox link <sdk>@<名称> <路径>` 链接，名称由用户决定，可以与找到的名称不同。vfox 拒绝已安装版本的名称，
链接版本的名称则要 `--force`，插件别名占用的名称也会被拒绝。应用先对照 `vfox alias list <sdk>` 与已安装版本检查
名称，以便用用户的语言说明原因。

应用用每个可能带这个钩子的已添加插件查找（文件表明没有钩子的插件不运行），一次几个，结果保留到任务、vfox 或其配置
改变它为止。它还在环境的 PATH 上查找[配置档案](profiles.md#格式)列出的命令（`commands`），推荐尚未添加的插件：在本机上
查 PATH 各目录，在其他环境里用一段 shell 脚本查。它忽略 vfox 放进 PATH 的 `.vfox` 与 `.version-fox` 之下的文件、
Windows 上打开应用商店的 `Microsoft\WindowsApps` 别名、macOS 上没有任何 JDK 时的 `java` 与 `javac` 占位程序，以及
WSL 发行版里 Windows 盘上的程序。

插件只能找到自己认识的位置，而且要先添加。因此应用还会在档案为每个插件列出的位置（[安装位置](profiles.md#安装位置)）
查找，不运行任何程序，如 nvm、fnm、Volta、SDKMAN!、asdf、mise、pyenv、conda、Homebrew、apt、Scoop 以及 Windows
和 macOS 安装程序的目录（`mygo/core/installs`）：本机上直接读文件系统，其他环境里用一段 shell 脚本
（`env.FindInstalls`，每次查四十处），WSL 发行版里略过 Windows 盘。安装是含有规则里某个程序的目录；版本取自目录名、
目录里的文件或文件名，或 dpkg 的数据库。指向同一目录的多条路径（如 `update-alternatives` 的链接、SDKMAN! 的
`current`）算一个安装，vfox 管理的内容不列出。应用按 SDK 把这些安装与插件探测到的结果放在一起（插件给出的名称优先），
未添加的插件还列出 PATH 上的命令：

- 已有链接版本指向其目录的安装不再列出。
- 除 SDK 外还装着其他程序的目录（如 `/usr`、`/usr/local`、`/opt/homebrew`、主目录或 Windows 的 shim 目录）只显示、
  不提供链接，否则 vfox 会把整个目录的程序排到 PATH 最前面。
- 链接时建议一个没有已安装版本使用的名称：插件给的名称或版本号，其次 `<版本>-<来源>`；没有版本，或版本无法变成 vfox
  接受的名称时，为 `system`，其次 `<来源>` 与 `<来源>-2`。总会有一个名称。
  名称照上文对照别名检查。
- 插件未添加时，应用先运行 `vfox add <名称>`，再链接。

CI 在 Linux、macOS 与 Windows 的 runner 上查找其他工具装的 SDK（runner 自带若干，如 JDK 与 Python，或 CMake、.NET 与
Node.js），漏掉其中任何一个就失败（见 [`machine_integration_test.go`](../../../mygo/core/installs/machine_integration_test.go)）。

### PATH 顺序

`path.mode` 决定什么留在 vfox 目录之前：`legacy` 保留一切（1.1.0 之前的行为），`baseline`（1.1.0 起默认）
只保留激活之后添加的，`aggressive` 只保留 `VIRTUAL_ENV`、`CONDA_PREFIX` 与 `path.preserve`。当 `node` 或
`java` 不是刚选的那个时，`vfox doctor` 报告 `path.shadowed`，插件的 `shadowHints` 解释是哪个别的管理器。

## 命令

改变状态的命令走任务队列，每个[运行环境](environments.md)一次一个，输出流式展示给用户。会拿走值的命令启动前，应用会在同一把锁内读取它：全局 `unuse` 的当前版本、`alias unset` 的别名目标、项目 `unuse` 的项目文件版本。撤销写回这个实值，而不是终端改动前客户端还显示的旧值（协议见 `taken`）。

| 操作 | 命令行 | 工作目录 | 说明 |
| --- | --- | --- | --- |
| 安装 | `vfox install --yes <名称>@<版本>` | `/` | 进度在标准错误。无版本失败（`install-without-version`）。版本可以是插件能解析的任何名称，见[插件能解析的名称](#插件能解析的名称)。 |
| 安装并使用 | `vfox install --yes --use <名称>@<版本>` | `/` | 同安装，然后像 `vfox use` 那样在会话域切换到它。切换需 `__VFOX_SHELL`；没有它则安装成功而切换失败。 |
| 重装 | `vfox install --yes --reinstall <名称>@<版本>` | `/` | 用全新副本替换已安装版本，用于漂移的 SDK（`flutter upgrade` 原地改了它）。拒绝链接版本。 |
| 卸载 | `vfox uninstall <名称>@<版本>` | `/` | 接受前导 `v`（`v24.11.1`）。卸载当前版本会让 vfox 切到另一已安装版本，并删除指向它的别名。全局 `.vfox.toml` 读不了时 vfox 拒绝卸载。 |
| 安装副本 | `vfox install --yes --as <名称> <插件>@<版本>` | `/` | 以 `<名称>` 再装一份该版本，之后按这个名称使用、起别名和卸载；名称规则见[进程](#进程)。加 `--use` 时装完切换到它。 |
| 移动版本 | `vfox migrate <路径>` | `/` | 移动已安装版本并设置 `storage.sdkPath`，见[版本放在哪里](#版本放在哪里)。 |
| include 与 lib | `vfox include-path <插件>@<版本>`、`vfox lib-path <插件>@<版本>` | `/` | 打印一个目录，只对带 `Paths` 钩子的插件；否则以 `… has no include directory: the plugin does not report one` 失败。 |
| 使用（全局） | `vfox use --global <名称>@<版本>` | `/` | 需 `__VFOX_SHELL`，见下。 |
| 使用（项目） | `vfox use --project [--unlink] <名称>@<版本>` | 项目目录 | 写 `.vfox.toml`；`--unlink` 记录 `unlink = true` 且不创建符号链接。不带时链接 `.vfox/sdks`，可改 `.gitignore`。 |
| 停止使用 | `vfox unuse --global <名称>` | `/` | |
| 从项目中移除 | `vfox unuse --project <名称>` | 项目目录 | 从 `.vfox.toml` 删除这个工具，并删除它在 `.vfox/sdks` 里的链接。 |
| 链接 | `vfox link <名称>@<版本> <路径>` | `/` | 把 `<路径>` 的 SDK（它的 `bin` 目录）作为 `<版本>` 使用；`--force` 让链接版本指向别处。卸载只删链接。 |
| 链接探测 | `vfox link --detect <名称> [--yes]` | `/` | 让插件的 `Detect` 钩子寻找[机器上的 SDK](#机器上的-sdk) 并链接；`-y` 不问就链接全部。 |
| 设置别名 | `vfox alias set <sdk> <alias> <version>` | `/` | 命名已安装版本，如 `java@j17`。 |
| 删除别名 | `vfox alias unset <sdk> <alias>` | `/` | 删除别名。 |
| 收编旧安装 | `vfox doctor --adopt [<sdk>[@<版本>]]` | `/` | 给收据出现前安装的版本补写缺失的收据，以后能查漂移。 |
| 添加插件 | `vfox add <名称>` | `/` | |
| 从来源添加 | `vfox add --source <URL或路径> [--alias <别名>] [<名称>]` | `/` | 名称默认插件自带名。本地文件原地读取。 |
| 移除插件 | `vfox remove --yes <名称>` | `/` | 连同全部已安装版本删除。无 `--yes` 失败（`remove-without-yes`）。 |
| 更新插件 | `vfox update <名称>` | `/` | 仓库缺它时退回插件的 `manifestUrl`。 |
| 更新全部 | `vfox update --all` | `/` | |

选项永远在位置参数前。

### 版本放在哪里

vfox 装到 `storage.sdkPath`，没有设置时装到 `VFOX_HOME` 或家目录下 vfox 文件夹里的 `cache`。只改设置会把已装版本
落在原处，所以应用用 `vfox migrate <路径>` 移动它们：

```console
$ vfox migrate /data/sdks
Migrated SDK install root and updated storage.sdkPath.
Retargeted global, current project, and session links. In other projects, rerun `vfox use` to relink.
```

旧目录里有 vfox 不管理的东西、有安装持有锁、目标就是当前目录（`… is already the install root`），或 `VFOX_HOME` 不是
家目录下的文件夹且用户配置没有设置 `storage.sdkPath` 时，vfox 拒绝移动。新目录里可以有其他文件。移动期间 vfox 在旧目录
里保留 `.vfox-migrating-to`（一个 JSON 对象，`dest` 是新目录）：中断的移动会留下它，之后 vfox 拒绝在那里安装和链接，
用同一路径再次运行 `vfox migrate` 即可完成。应用读这个文件来说明情况并提供继续。夹具：`migrate`、`migrate-same`。

### 插件能解析的名称

`<版本>` 不只是搜索列表里的名称。插件的 `PreInstall` 钩子把收到的内容变成安装包，而 version-fox 组织的
插件能理解的不止列出的名称：vfox-nodejs 接受版本的开头（`24`、`24.21`）与 `latest`；vfox-flutter 接受通道
`stable` 与 `beta`（可带架构后缀），并以通道指向的版本命名安装；vfox-java 接受版本加发行版（`21-tem`、
`temurin-21`、`21.0.8-tem`、`21-zulu-fx`）或抢先体验版（`28.ea-open`）；vfox-gradle 接受 `latest`；vfox-golang 接受 `latest` 与 `1.27rc3` 这样的候选版；vfox-python 接受 `latest`、`3.13` 或 `3.13t` 这样的部分版本号，以及 `graalpy-24.2.0` 这样的完整 GraalPy 名称。vfox-maven 接受 `latest`；vfox-php 接受 `latest`（在 Windows 上是最新发行版的线程安全构建）、版本的开头（`8`、`8.4`），在 Linux 和 macOS 上还接受 `-zts` 名称，如 `8.5.12-zts`，在 Windows 上接受 `-nts` 名称。vfox-dart 接受 `stable`、`dev` 与 `beta` 通道，它们解析为该通道上最新的版本，而一个发布在多个通道上的版本会为每个通道各列一次；vfox-kotlin 接受 `latest`（它是最新的发行版）与完整的版本名；vfox-dotnet 接受通道或发行版（`8`、`8.0`、`8.0.34`），可带 `-runtime` 或 `-aspnetcore` 后缀，预览版要用完整版本如 `11.0.0-rc.3`；通道与 `latest` 选的是最新的稳定版，只有通道里没有稳定版时才选预览版；vfox-cmake 接受 `latest`（它是最新的正式版，候选版排在它所属的正式版之后）与完整的版本名，不接受 `3.31` 这样的版本线。vfox-erlang 接受列表中的名称：`29.1.2` 这样的发行版，设置了 `USE_PREBUILT_OTP` 时也接受 `OTP-29.1.2` 这样的名称；`latest` 是列表中最新的发行版。列表可以读取时，列表中没有的名称会在下载前被拒绝；读取失败时由下载决定。两类名称不做此检查：`master`、`maint` 与 `maint-<number>` 分支（它们通过分支地址获取，完整的源码安装未检查），以及 macOS 上设置了 `USE_PREBUILT_OTP` 时的 `master-latest`、`maint-latest` 与 `maint-<number>-latest`（见 #39）；其他以 `latest` 结尾的名称会被检查（见 #34）。预编译安装按 `29.1.2` 记录，`vfox exec` 不会把 `OTP-29.1.2` 映射到它。`USE_PREBUILT_OTP` 接受 14.04 至 26.04 共七个 Ubuntu 版本；选项页签提供 20.04、22.04 与 24.04。vfox-clang 接受 `latest`，即列表标为 latest 的版本。vfox-deno 接受 `latest` 与 `2`、`2.1` 这样的版本线，后者解析为该线上最新的发行版；插件在解压后为 Deno 设置可执行位，所以 0.36.0 可以运行，0.2.3 之前的插件安装的 0.36.0 需要重新安装。vfox-scala 接受 `latest`（列表中的第一个版本），LTS 版本 `3.9.0` 以其版本号安装。vfox-zig 接受 `latest`（最新的稳定版）、`nightly`（master 分支的开发版）以及 `mach-latest` 这样的 Mach 名称。vfox-groovy 接受 `latest`（最新的正式版）与完整的版本名，如 `4.0.33`，不接受 `4` 这样的部分版本号。vfox-etcd 接受完整的发行版名称，如 `3.7.3`，可以带 `v`，以及列表第一行的 `latest`，但不接受 `3.5` 这样的部分版本号。vfox-elixir 接受 `latest`（列表第一行，Linux 上是 `1.20-latest`；使用预编译构建时 `latest` 会在下载前停止）、`1.20.5` 这样的完整版本名，以及使用预编译构建时列表显示的 `1.20.5-otp-29` 这样的名称，它们带有所需的 Erlang/OTP 版本；没有 `-otp-N` 后缀的名称（如 `1.20.5`）不会列出，如果手动输入，安装会警告它可能无法用你的 Erlang/OTP 运行。所以应用会安装用户输入的任何名称，
按其他版本一样检查（不能为空、不能以 `-` 开头、不含空白、不含 `@`、不是路径），并在之后从 `vfox list` 取已安装的名称，
因为通道不是已安装的名称。每个插件的[配置档案](architecture.md#插件配置档案)列出值得推荐的名称。

### 插件的环境

插件从 vfox 进程的环境里读环境变量，所以应用把设置里的额外环境传给每条 vfox 命令（见[环境](#环境)）：
`VFOX_JAVA_GITHUB_MIRROR` 与 `VFOX_FLUTTER_GITHUB_MIRROR`（加在 GitHub 地址前面的前缀，必须以 `http://` 或
`https://` 开头；vfox 会把其他值当成磁盘上的文件）、`VFOX_NODEJS_MIRROR`、`FLUTTER_STORAGE_BASE_URL` 与
`VFOX_NODEJS_LIBC`（`musl` 或 `glibc`）、`VFOX_GRADLE_MIRRORS`、`VFOX_GOLANG_MIRROR`（以 `/` 结尾）、`VFOX_PYTHON_MIRROR`、`VFOX_PYTHON_UV_BUILD_MIRROR`、`VFOX_PYTHON_USE_UV_BUILD`（`0` 或 `1`）、`VFOX_PYTHON_UV_LIBC`（`gnu` 或 `musl`）与 `VFOX_PYTHON_REGISTER_PY_LAUNCHER`（Windows 上设为 `0` 则关闭启动器注册）与 `VFOX_JAVA_JDKS_LINKS`（把 JDK 暴露给 Gradle 与 IDEA）。`VFOX_FLUTTER_OHOS_REPOSITORY`（网址或绝对路径）指定另一个仓库，vfox-flutter 从那里获取 OpenHarmony 构建；选项页签提供一个镜像 AtomGit。`PHP_WITH_PEAR`（PHP 7.4 及以后）、`PHP_WITH_MHASH`（PHP 8.4 及以后）与 `PHP_WITHOUT_PCRE_JIT`（取 `yes` 或 `no`）是 vfox-php 在 Linux 和 macOS 上的构建选项；PHP 7.4 之前默认构建 PEAR，用 `PHP_WITHOUT_PEAR` 关闭。插件的选项页签把这些开关写进同一个列表。`PHP_CONFIGURE_OPTIONS` 与 `MAKEFLAGS` 接受任意文本，所以选项页签不提供它们：在*设置 → 环境变量*里以 `KEY=VALUE` 的形式设置，应用会把这一列表传给每条 vfox 命令。vfox-dart、vfox-kotlin、vfox-dotnet、vfox-cmake、vfox-deno、vfox-scala 与 vfox-zig 不读取上述任何变量：它们的选项页签只有说明、可安装的名称与文档。vfox-groovy 读取 `VFOX_GROOVY_MIRROR`，选项页签提供 dlcdn.apache.org 这一个只保留当前发行版的 Apache 归档镜像。vfox-elixir 读取 `VFOX_ELIXIR_MIRROR`，Linux 上选项页签以 `hex` 值提供预编译构建。vfox-erlang 读取 `USE_PREBUILT_OTP`（Linux 上选项页签提供 `ubuntu-20.04`、`ubuntu-22.04` 与 `ubuntu-24.04`），`OTP_CONFIGURE_ARGS` 与 `MAKEFLAGS` 为自由文本，在*设置 → 环境变量*里设置。vfox-clang 读取 `Conda_Forge`（选项页签提供两个镜像），以及 `GITHUB_URL`（在*设置 → 环境变量*里设置，没有预设）。vfox-etcd 读取 `BUILD_WITH_FAILPOINT`，但选项页签不提供它，因为只有部分发行版能带 failpoint 构建；只有值 `yes` 会开启该构建，`1` 与 `YES` 会被拒绝，`no` 或留空则安装官方构建。vfox-cmake 的探测钩子读取 `CMAKE_HOME`，和 `PHP_CONFIGURE_OPTIONS` 一样在*设置 → 环境变量*里设置。vfox 按参数列表把搜索的答案缓存 `cache.availableHookDuration`，
无参数搜索的缓存按插件读取的环境变量区分，所以更换镜像后列表立即反映出来；带参数的搜索不缓存。

### vfox 1.1.1 不能被要求做的事

nvm-desktop 等管理器提供的两件事，vfox 没有对应机制，所以应用不提供：做一个控件只是许下 vfox 兑现不了的承诺。

- **按架构安装。** `vfox install --help` 只有 `--all`、`--yes`、`--reinstall`、`--use`、`--as`，没有架构；
  `vfox config -l` 没有这样的键；二进制也不读 `VFOX_ARCH`（它的 `VFOX_*` 变量只有 `VFOX_HOME`、
  `VFOX_ORIG_PATH` 和 shell 集成用的那些）。插件通过全局的 `RUNTIME.osType`、`RUNTIME.archType` 取得平台，
  它们是 *运行 vfox 的二进制* 的 `GOOS`、`GOARCH`（vfox-java、vfox-flutter 的文档都这样写；改写它们是测试插件的办法，
  见 [vfox.dev/plugins/create/testing](https://vfox.dev/plugins/create/testing.html)，不是安装的设置）。
  所以安装总是针对运行它的 vfox 的架构；要在 arm64 机器上装 x86 版，需要一个 x86 的 vfox，或插件自带的选项
  （那会出现在它的配置档的选项里，如镜像或插件读取的变量）。`--as` 只是给同一版本再起一个名字的副本，不改变装什么。
- **版本文件的名字。** vfox 只写 `.vfox.toml`。除它之外 *读* 的文件名（`.nvmrc`、`.node-version`、`.sdkmanrc`、
  `.tool-versions`、`gradle/wrapper/gradle-wrapper.properties` 等）由各插件声明（`LegacyFilenames`），
  不由用户决定。用户能决定的是 `legacyVersionFile` 的两个设置（`enable`、`strategy`），它们在三个前端的设置页里，
  并且每个插件的"选项"页还列出该插件读取的文件。有 `.vfox.toml` 的项目先读它；来自其他文件的版本显示为
  "来自版本文件"，不能在那里删除或写入。

### GUI 不跑的命令

| 命令 | 原因 |
| --- | --- |
| `vfox activate`、`vfox env` | Shell 集成：打印 shell 代码或会话环境。GUI 只展示[激活 shell](#激活-shell) 的方法；只有 Nushell（它的一次性命令自己写脚本）会在用户要求时[运行 `vfox activate`](#按需激活)。 |
| `vfox use --session`、`vfox cd` | 只在终端会话有意义。 |
| `vfox exec` | 运行程序后即结束，界面不运行它。版本提供可复制的命令 `vfox exec <sdk>@<version> --`；桌面端还可在该环境中打开终端。 |
| `vfox upgrade` | 替换 vfox 可执行文件，归包管理器或安装器管；vfox 按安装方式升级，或在用户要求时把最新版[安装](#安装-vfox)到用户目录。 |

### 安装 vfox

环境里没有 vfox、vfox 无法运行或低于 1.1.1 时，应用在用户要求时安装最新版本（`mygo/core/vfoxinstall`、
`mygo/state/installer.go`）：

1. 读取 `https://api.github.com/repos/version-fox/vfox/releases/latest`，版本须不低于 1.1.1，并按环境选取压缩包：
   `vfox_<版本>_linux_<架构>.tar.gz`（`x86_64`、`aarch64`、`armv7`、`i386`、`loong64`）、
   `…_macos_<架构>.tar.gz`（`x86_64`、`aarch64`）或 `…_windows_<架构>.zip`（`x86_64`、`aarch64`、`i386`）。
2. 说明将做什么：版本、放置 vfox 的用户程序目录（`~/.local/bin/vfox`、`%LOCALAPPDATA%\Programs\vfox\vfox.exe`，
   两处都在查找 vfox 的范围内），以及安装 vfox 的其他方式，供在环境的终端里运行，每种有名称、一句说明和可复制的脚本：
   先是不需要管理员的，然后是折叠成*更多方式*的、需要管理员的（`Command.Administrator`；界面说成“需要管理员”而不是
   “需要 sudo”，因为 Windows 上是要有管理员批准）：

   | 方式 | 适用 | 需要 |
   | ---- | ---- | ---- |
   | vfox 的安装脚本 | Linux 与 macOS，需有 `bash` 与 `curl`（或 `wget`） | 不需要管理员 |
   | 安装脚本，所有用户 | Linux 与 macOS，需有 `bash` 与 `curl`（或 `wget`） | 需要管理员：不带 `--user`，脚本装进 `/usr/local/bin`，自己调用 `sudo`（`WayScriptSystem`，界面称“安装脚本，所有用户”） |
   | Homebrew，`brew install vfox` | Linux 与 macOS | 不需要管理员 |
   | Scoop，`scoop install vfox` | Windows | 不需要管理员 |
   | WinGet，`winget install --id version-fox.vfox -e` | Windows | 需要管理员：这个包为整台机器安装（清单里是 `Scope: machine`、`ElevationRequirement: elevatesSelf`，装进 `%ProgramFiles%\vfox`），安装程序自己提权 |
   | apt、dnf 或 yum | Linux | 需要管理员（`sudo`；环境里的命令以 root 运行时去掉，多数容器如此，而容器里往往没有 sudo），它们添加的 vfox 仓库不签名 |
   | AUR，`yay -S vfox-bin` 或 `paru -S vfox-bin` | Linux | 需要管理员（助手会运行 `sudo`），且不能以 root 运行（它们拒绝），因此那时不提供 |

   版本默认是最新版，人也可以在*高级*里选别的（`Installer.Choose`）：这时按标签 `…/releases/tags/v<版本>` 读取发布，应用自己的
   安装与各个脚本都用它。安装脚本除了 `--user`、`--version` 与 `--vfox-installer-github-base-url` 没有别的选项，并从环境变量读取
   `GITHUB_TOKEN` 以放宽 GitHub API 的限流，所以这里没有更多可选的。

   安装脚本就是 vfox 文档里的那个（<https://vfox.dev/guides/quick-start.html>），这样运行：
   `(cd "$(mktemp -d)" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.1/install.sh | bash -s -- --user --version 1.1.1)`：
   `--user` 像应用一样装进 `~/.local/bin`，不用 sudo；`--version` 是所显示的版本；脚本取自该版本的标签而不是 `main`，因为标签之后不会再变，
   而 `main` 可能在用户把它管道给 `bash` 时变化（v1.1.1 的脚本有 `--user`、`--version` 与 `--vfox-installer-github-base-url`）；
   它在新的临时文件夹里运行，因为脚本会下载并解压到运行它的文件夹；它不核对下载内容的摘要，应用自己的下载会核对，所以对话框会说明这一点。
   设置了更新镜像时，脚本和它下载的内容都经由镜像，如快速开始所说：脚本取自 `<镜像>https://raw.githubusercontent.com/…`，
   并带 `--vfox-installer-github-base-url=<镜像>https://github.com`；这时要信任镜像，因为脚本会原样运行，对话框同样会说明。不是
   `https://` 地址的镜像（协议名不分大小写：`HTTPS://` 也是）不采用，命令照没有镜像时那样去 GitHub：脚本会原样管道给 `bash`，
   所以不能经过路径上任何人都能改动的通道获取，而 `http://` 镜像（设置接受它，用于应用按摘要核对的下载）不是这样的通道。这是
   所有不经摘要核对的内容共用的规则，档案的[在线目录](profiles.md)同样遵循（`update.HTTPSMirror`，
   见[自身更新](architecture.md#自身更新)）。这时安装方案会说明设置里的镜像没有采用（`Command.MirrorLeftOut`，
   即[远程协议](remote-protocol.md#安装-vfox)的 `mirrorLeftOut`），对话框在脚本的说明下单独用一行说明这一点
   （`installVfoxNoteMirrorLeftOut`），让设置了镜像的人知道脚本从 GitHub 获取。
   （更新包的 `MirrorURL` 把前缀放在地址前，中间一个斜杠。）

   脚本的哈希没有固定。命令取的是对话框所示版本（即最新版本）标签下的脚本，应用要到制定计划时才知道是哪个版本，而 vfox 的版本
   时而会改动这个脚本（1.0.11 与 1.0.12 改过；从 1.0.0 到 1.1.0 的其他版本沿用上一个版本的脚本）：应用若内置一个哈希，只能是它
   构建时已知的某个脚本的哈希，到第一个改动脚本的版本发布时，命令要么只能沿用旧的脚本，要么失败，直到应用更新为止。哈希能核对的
   也只有脚本本身。脚本经 https 获取：来自 GitHub，或来自 `https://` 地址的更新镜像，对话框会说明这时要
   信任镜像；而脚本下载的内容，脚本的哈希核对不到，因为脚本不核对它所下载压缩包的摘要，压缩包来自 GitHub 或提供脚本的那个镜像。
   经过核对的是应用自己的安装方式：它经 https 从 GitHub 的 API 读取版本信息，以及 GitHub 为每个压缩包公布的 SHA-256（`digest`），
   从不经由镜像（第 1 步）；没有 SHA-256 的压缩包一律不装；压缩包无论经由设置里的更新镜像（`http://` 或 `https://`）取得，还是在
   镜像失败或给出不同内容时直接从 GitHub 下载，都只在其 SHA-256 与之一致时才保留（第 3 步）。

   一种方式按 shell 能找到它的程序的地方算：WinGet 经由 `Microsoft\WindowsApps` 里的应用执行别名找到，而查找 SDK 的命令时不算这些别名。
   环境里的命令是否以 root 运行（`sudo` 与 AUR 取决于它），由查找该路径上文件的同一条命令用 `id -u` 一并询问（在其他环境里经它的连接）。
3. 用户确认后下载压缩包（设置了更新镜像时经由镜像），仅当其 SHA-256 与 GitHub 公布的一致才保留。取出程序写入目录
   （其他环境里经一段 shell 脚本的标准输入传送并核对大小），先写成新文件，能运行 `--version` 后才替换原有文件。不需要
   管理员权限。
4. 之后环境运行这个 vfox：清除设置里手选的可执行文件；若查找时会先找到别的 vfox，则在设置里选定它。

CI 在 Linux、macOS 与 Windows 的 runner 上，像在没有 vfox 的电脑上那样，把 GitHub 上的最新版本装进测试的家目录，
并核对安装方案列出了机器上有的方式，其中包括 Windows Server 2025 的 WinGet
（见 [`installer_integration_test.go`](../../../mygo/state/installer_integration_test.go)）。vfox 的脚本在没有 sudo 的容器里、
以普通用户、用真实网络与 vfox 1.1.0 试过：它把那个版本装进 `~/.local/bin`，不改动启动它的文件夹；经一个转发
`<镜像>https://…` 的镜像（如 vfox 提到的那些镜像）也一样（它向镜像要脚本、该版本的 API 与压缩包）。
Windows 上，发布的已安装包也会安装 vfox，CI 再从包外查看它，终端运行的就是那里的 vfox
（[`installer_package_integration_test.go`](../../../mygo/state/installer_package_integration_test.go)、
[Windows 打包](packaging-windows.md#产出什么)）。

### 选择版本

Linux 与 macOS 上，`vfox use` 在激活 shell 外拒绝运行：

```console
$ vfox use --global maven@3.9.16
vfox requires hook support. Please ensure vfox is properly initialized with 'vfox activate'
```

vfox 只检查 `__VFOX_SHELL` 非空。`--global` 或 `--project` 下 `use` 只改对应
`.vfox.toml` 与 `~/.vfox/sdks` 或 `<项目>/.vfox/sdks` 符号链接——正是 GUI 所需——并打印
`Now using maven@3.9.16.`。GUI 因此只给 `vfox use` 设 `__VFOX_SHELL=bash`。session 域无 shell 无意义，从不用。夹具：`use-global`、
`use-without-hook`。

*之后*打开的 shell 在激活 vfox 后生效；GUI 按用户的 shell 告知做法。

### 激活 Shell

`vfox activate <shell>` 认识 `bash`、`zsh`、`fish`、`pwsh`、`nushell` 与 `clink`。GUI 展示的就是
[快速开始](https://vfox.dev/guides/quick-start.html)里各自的做法（`core/vfox` 的 `Activations`）：

| Shell      | 放在哪里                     | 命令 |
| ---------- | ---------------------------- | ---- |
| Bash       | `~/.bashrc`                  | `eval "$(vfox activate bash)"` |
| Zsh        | `~/.zshrc`                   | `eval "$(vfox activate zsh)"` |
| fish       | `~/.config/fish/config.fish` | `vfox activate fish \| source` |
| PowerShell | `$PROFILE`                   | `Invoke-Expression "$(vfox activate pwsh)"` |
| Nushell    | 运行一次                     | `vfox activate nushell $nu.default-config-dir \| save --append $nu.config-path` |
| Clink      | 它的脚本目录                 | `clink info \| findstr scripts` 给出目录，把 [`clink_vfox.lua`](https://github.com/version-fox/vfox/blob/main/internal/shell/clink_vfox.lua) 放进去 |

列出哪些 shell 取决于运行 vfox 的系统：Windows 有 PowerShell、Bash（Git Bash）、Clink 与 Nushell；
macOS 与 Linux 有 Bash、Zsh、fish、Nushell 与 PowerShell。排在最前的是 `SHELL` 指出的那个（`nu` 即
Nushell），否则 Windows 为 PowerShell，macOS 为 Zsh，其他为 Bash。

新开的 shell 只有在 vfox 所在文件夹位于 `PATH` 里时，才能按 `vfox` 这个名字找到它。包管理器装的 vfox 是这样，应用
[安装 vfox](#安装-vfox) 所用的用户文件夹则不是（`~/.local/bin`，Windows 上是 `%LOCALAPPDATA%\Programs\vfox`）：
用户自己加进去之前，没有任何 `PATH` 含有它。用户的终端把包管理器安装的文件夹放在 `PATH` 里（`/usr/bin`、`/usr/local/bin`、
`/opt/homebrew/bin`、Linuxbrew、`/snap/bin`；Windows 上是 Program Files、Scoop 的 shims 与应用商店别名所在的 `WindowsApps`），
而桌面启动的应用往往没有，比如 Mac 的 Finder 启动的应用：这些文件夹里的 vfox 不论应用的 `PATH` 如何，都按名字找到。应用知道
vfox 在哪里、而它所在的文件夹不在本机的 `PATH` 里、又不是上面那些，或者程序不叫 `vfox` 时，它展示并写入的那一行就改为按完整路径调用程序（`Activation.Calling`），并按各 shell 读取一个词的方式加引号：

| Shell      | 带 vfox 路径的命令 |
| ---------- | ------------------ |
| Bash、Zsh  | `eval "$('/home/u/.local/bin/vfox' activate bash)"`；Git Bash 的 Windows 路径用斜杠，与 vfox 写进自己钩子里的一致：`'C:/Users/u/AppData/Local/Programs/vfox/vfox.exe'` |
| fish       | `'/home/u/.local/bin/vfox' activate fish \| source` |
| PowerShell | `Invoke-Expression "$(& '/home/u/.local/bin/vfox' activate pwsh)"`（Windows 上是 `& 'C:\Users\u\AppData\Local\Programs\vfox\vfox.exe'`） |
| Nushell    | `^'/home/u/.local/bin/vfox' activate nushell $nu.default-config-dir \| save --append $nu.config-path` |

`vfox activate` 打印的钩子都按 vfox 被启动时的路径调用 vfox，所以只需要由启动钩子的那一行说明 vfox 在哪里；Nushell 读取的脚本也是如此。
只有 vfox 的 Bash 与 Zsh 钩子在 shell 结束时按名字调用 `vfox env --cleanup`：文件夹不在任何 `PATH` 里时，shell 结束时会说一次
`vfox: command not found`，会话的临时文件夹由别的 shell 下一次 `vfox env --cleanup` 清理；把文件夹加进 `PATH` 既能避免这一点，也省得
输入路径。应用不会改用户的 `PATH`，Windows 上也一样（那里是注册表里用户的环境变量）。

CI 用真实的 vfox 在各个 shell 里执行对应的激活，分别在 vfox 所在文件夹位于 `PATH` 里与不在（用按路径调用 vfox 的那一行）时，
确认之后新开的 shell 能运行 SDK 的全局版本（激活之前不能）：
Linux 与 macOS 上是 Bash、Zsh、fish、Nushell 与 PowerShell，Windows 上是 PowerShell、Windows PowerShell、Git Bash
与 Nushell（见 [`activation_integration_test.go`](../../../mygo/core/vfox/activation_integration_test.go)）。Clink
的脚本不在其中。只有这些 runner 才验证到的是 Windows 路径的加引号：PowerShell、Windows PowerShell 与 Git Bash，以及 Git Bash 用的 `'C:/…'`。

### 查找 Shell

[`mygo/core/shells`](../../../mygo/core/shells) 像 Windows Terminal 查找 Windows 的 shell 那样查找一台机器上的
shell，判断每个是否已激活 vfox，在用户要求时在某一个里激活，并[列出](#未安装的-shell) vfox 支持而这台机器没有的 shell。
机器指本机（`shells.Local`）或应用已连接的[环境](environments.md)（`shells.Remote`）。查找 shell 不改任何东西，不运行交互式 shell，不加载 profile，不启动任何环境，
且有时间上限：总共 45 秒，其中每个 PowerShell 10 秒，其他程序 5 秒，其他环境的脚本 30 秒。

Windows 上：

| Shell | 在哪里找 | 问它什么 |
| ----- | -------- | -------- |
| PowerShell 6 及以上 | `%ProgramFiles%\PowerShell\*\pwsh.exe`（新版本在前，`-preview` 排在对应的正式版之后）；`PATH`；应用商店在 `%LOCALAPPDATA%\Microsoft\WindowsApps` 的别名，以及其下 `Microsoft.PowerShell_8wekyb3d8bbwe`、`Microsoft.PowerShell-LTS_8wekyb3d8bbwe` 与 `Microsoft.PowerShellPreview_8wekyb3d8bbwe` 文件夹里各软件包的别名；Scoop 的 shim（`SCOOP` 指向别处时也查 `%USERPROFILE%\scoop`）；`%USERPROFILE%\.dotnet\tools` 里的 .NET 工具；最后是 `%ProgramFiles(Arm)%\PowerShell` 与 `%ProgramFiles(x86)%\PowerShell` 里面向其他处理器的安装。`$PSHOME` 相同的程序算同一个安装；WindowsApps 本身的别名若没有应答，由各软件包的别名代替。 | 版本、`$PSHOME`、四个 profile 与执行策略 |
| Windows PowerShell | `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe` | 同上 |
| 命令提示符 | `%SystemRoot%\System32\cmd.exe`。Clink：`Software\Microsoft\Command Processor` 的 `AutoRun` 值（先计算机后用户）、`PATH`、`%ProgramFiles(x86)%\clink`、`%ProgramFiles%\clink`、`%LOCALAPPDATA%\clink` 与 Scoop | `cmd /d /c ver`（不执行 `AutoRun`）与 `clink info` |
| Git Bash | 下列位置的 `bin\bash.exe`：`SOFTWARE\GitForWindows` 的 `InstallPath`（计算机与用户，含 `WOW6432Node` 下的）、`%ProgramFiles%\Git`、`%ProgramFiles(x86)%\Git`、`%LOCALAPPDATA%\Programs\Git`、Scoop 的 `apps\git\current`，以及 `cmd` 或 `bin` 文件夹在 `PATH` 上的便携版 Git。`C:\Windows\System32\bash.exe` 启动的是 WSL，从不当作 Bash。 | `bash --version` |
| Nushell | `PATH`、`%ProgramFiles%` 与 `%LOCALAPPDATA%\Programs` 下的 `nu`、WinGet、Cargo 与 Scoop | `nu --no-config-file`：版本与配置文件夹 |
| WSL 发行版 | 发现阶段得到的[环境](environments.md#wsl)，只列出不进入：运行中为*未知*，否则为*未运行*。它们的 shell 在各自环境里查找。 | 无 |

以上涵盖
[Windows Terminal 的配置文件生成器](https://github.com/microsoft/terminal/tree/main/src/cascadia/TerminalSettingsModel)
查找的所有位置：它内置 `System32` 里的 Windows PowerShell 与命令提示符，查找 Program Files（含 x86 与 Arm）、应用商店软件包
（正式版与预览版，没有 LTS）、.NET 工具与 Scoop shim 里的 PowerShell，以及 WSL 发行版（不含 Docker Desktop 与 Rancher Desktop
自用的）；它没有 Git Bash 的生成器。它的 Visual Studio 开发者 Shell 不列出：它们运行的就是列表中的命令提示符或 PowerShell，
用的是同样的启动文件。它的 SSH 主机与 Azure Cloud Shell 也不列出，它们不是这台机器上的 shell。

PowerShell 以 `-NoProfile -NonInteractive` 询问，并去掉启动应用的 PowerShell 会传下来的 `PSModulePath` 与
`PSExecutionPolicyPreference`；它用 base64 回答，任何代码页都能原样传回。以它自己的 `$PROFILE` 为准，因为 Windows
可能把用户的文档文件夹挪到别处（如 OneDrive）；没有按时回答的，则按 Windows 给出的文档文件夹查看。

Linux 与 macOS 上，shell 是登录 shell、`PATH`、常见文件夹（`/usr/local/bin`、`/opt/homebrew/bin`、Linuxbrew、
`~/.local/bin`、`~/.cargo/bin`、`/snap/bin`、`/usr/bin`、`/bin`）与 `/etc/shells` 指到的 `bash`、`zsh`、`fish`、
`nu` 与 `pwsh`，每个文件只列一次，不含 WSL 挂载的 Windows 盘（`/mnt/<盘符>`）。各自用 `--version` 报版本；本机上还会问
PowerShell 与 Nushell 它们的文件在哪。在其他环境里，一个 `sh` 脚本一次找出登录 shell、各 shell 及版本、启动文件、用户编号与
`os-release`，所以查看只需在那里执行一条命令，只有启动文件从别处读取的文件才需要额外命令。

默认 shell 排在最前：登录 shell（`SHELL`，否则密码数据库里的记录；在其他环境里后者优先）。Windows 上是 PowerShell 6 及以上，
否则 Windows PowerShell；由 Git Bash 启动的应用（看它的 `SHELL`）则是 Git Bash。

### 未安装的 Shell

查找 shell 时还会得出 vfox 支持而这台机器没有的 shell（`shells.Offers`），界面据此[提供](ui-spec.md#终端)每个 shell 的官方
页面（用户在显示它的设备上打开），以及系统包管理器的命令（用户复制到那台机器上运行）。应用不安装任何东西。

Windows 上不提供 Zsh 和 fish，命令都用 WinGet：

| 何时提供 | 官方页面 | 命令 |
| -------- | -------- | ---- |
| 没有 PowerShell 6 及以上时：PowerShell 7 | <https://learn.microsoft.com/powershell/scripting/install/install-powershell> | `winget install --id Microsoft.PowerShell --source winget` |
| 没有 Git Bash 时：Git for Windows | <https://gitforwindows.org/> | `winget install --id Git.Git -e --source winget` |
| 没有 Nushell 时：Nushell 0.106.0 或更高（vfox 的要求） | <https://www.nushell.sh/book/installation.html> | `winget install Nushell.Nushell` |
| 有命令提示符而没有 Clink 时：Clink 1.3.10 或更高（没有它，cmd 只能用全局版本） | <https://chrisant996.github.io/clink/> | `winget install --id chrisant996.Clink -e` |

Linux 与 macOS 上，缺少下列任何一个就提供它：

| 提供 | 官方页面 | macOS（Homebrew） | Linux |
| ---- | -------- | ----------------- | ----- |
| Bash | <https://www.gnu.org/software/bash/> | `brew install bash` | `apt`、`dnf` 或 `apk`：软件包 `bash` |
| Zsh | <https://zsh.sourceforge.io/> | `brew install zsh` | `apt`、`dnf` 或 `apk`：软件包 `zsh` |
| fish | <https://fishshell.com/> | `brew install fish` | `apt`、`apk`，以及仅 Fedora 的 `dnf`：软件包 `fish` |
| PowerShell | <https://learn.microsoft.com/powershell/scripting/install/install-powershell> | `brew install powershell` | Alpine：`apk add powershell`，来自社区仓库，版本可能较旧。其他发行版的软件包在微软的仓库里，所以给出该发行版的页面而不是命令：[Ubuntu](https://learn.microsoft.com/powershell/scripting/install/install-ubuntu)、[Debian](https://learn.microsoft.com/powershell/scripting/install/install-debian)、[RHEL 与 Fedora](https://learn.microsoft.com/powershell/scripting/install/install-rhel) |
| Nushell 0.106.0 或更高 | <https://www.nushell.sh/book/installation.html> | `brew install nushell` | 只给页面：Fedora（0.99.1）与 Alpine（0.104.1）自带的软件包太旧，页面给出 Nushell 自己的 apt、dnf 与 apk 仓库 |

Linux 的包管理器按 `/etc/os-release`（否则 `/usr/lib/os-release`）的 `ID` 与 `ID_LIKE` 判断：Alpine 用 `apk`，Debian、Ubuntu 及其
衍生版用 `apt`，Fedora、RHEL 及其衍生版从版本 8 起用 `dnf`（CentOS 7 与 Amazon Linux 2 用 yum，只给页面）；其他发行版以及读不到
`os-release` 的系统也只给页面。`apt` 与 `dnf` 的命令前加 `sudo`，除非这台机器的命令以 root 运行（多数容器如此）；`apk` 的命令
不加（Alpine 上以 root 运行）。

### 激活状态

| 状态 | 含义 |
| ---- | ---- |
| `active` | shell 的某个启动文件激活了 vfox。 |
| `inactive` | 没有任何文件激活，或有东西让它不生效（见附注）。 |
| `notNeeded` | 没装 Clink 的 cmd：全局版本经由用户的 `PATH`（`vfox use --global` 写入注册表）到达新窗口（项目与会话版本需要 Clink）。 |
| `unknown` | 无法判断：启动文件读不了、`ZDOTDIR` 推算不出，或条目是运行中的 WSL 发行版。 |
| `notRunning` | 未运行的 WSL 发行版。 |

`vfox doctor` 说的是发问的进程，无法得知终端是否激活 vfox，所以应用读启动文件（UTF-8，或带字节顺序标记的 UTF-16）。
某行激活某个 shell，是指命令里 `vfox`（用户选了别的文件、程序不叫 `vfox` 时则是那个名字；带路径或不带、加引号或不加）后面接 `activate <shell>`；注释（含 PowerShell
的多行注释）不算。按名字调用的那一行，在 vfox 所在文件夹不在本机任何 `PATH` 里、且该 shell 读取的启动文件也没有把它放进去
（那个文件里有一行写着 `PATH` 与这个文件夹，写成全路径，或用 `$HOME`、`~`、`$env:LOCALAPPDATA`、`%LOCALAPPDATA%`）时，不算激活，见下面的附注；
按路径调用 vfox 的那一行总是算。Nushell 是否激活，看 `config.nu` 或 `env.nu` 是否读取 `vfox.nu`（一次性命令把它写进配置文件夹），或该文件
是否在 `autoload` 文件夹里。Bash、Zsh 与 fish 的启动文件用 `source` 或 `.` 读取的家目录下的文件也会跟进，最多三层。

| Shell | 命令行写入 | 另外读取 |
| ----- | ---------- | -------- |
| Bash | `~/.bashrc` | `/etc/bash.bashrc`、`/etc/bashrc`；登录 shell 还读登录文件与 `/etc/profile` |
| Git Bash | `~/.bashrc`，家目录为 `HOME`，否则 `HOMEDRIVE` 与 `HOMEPATH`，否则 `USERPROFILE` | 登录文件、Git 的 `etc\bash.bashrc` 与 `etc\profile` |
| Zsh | `${ZDOTDIR:-~}/.zshrc`；`ZDOTDIR` 可能来自 `.zshenv` | `.zshenv`、`/etc/zshenv`、`/etc/zshrc` 与 `/etc/zsh/`；登录 shell 还读 `.zprofile` 与 `.zlogin` |
| fish | `${XDG_CONFIG_HOME:-~/.config}/fish/config.fish` | 用户与 `/etc/fish` 的 `conf.d/*.fish` |
| PowerShell | `$PROFILE`，Linux 与 macOS 上如 `~/.config/powershell/Microsoft.PowerShell_profile.ps1` | 另外三个 profile |
| Nushell | `%APPDATA%\nushell`、`~/.config/nushell`（macOS 上 `~/Library/Application Support/nushell`）或 `XDG_CONFIG_HOME` 下的 `config.nu` | `env.nu`、`autoload/vfox.nu` |
| Clink | `clink info` 给出的某个脚本目录里的 `clink_vfox.lua`（否则看配置目录、Clink 目录与 `CLINK_PATH`） | cmd 的 `AutoRun`，它要启动 Clink |

此外用户应当知道的事，以附注给出，由界面说明：

- **执行策略**：`Restricted` 或 `AllSigned` 下 PowerShell 不运行任何 profile。
  `Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser` 允许用户自己的 profile。
- **Bash 的登录文件**：Git Bash 与 macOS 的终端、WSL 发行版和 [SSH 主机](environments.md#ssh-主机)把 Bash 当作登录 shell 启动，读取 `~/.bash_profile`、
  `~/.bash_login`、`~/.profile` 中第一个存在的，只有该文件加载 `~/.bashrc` 时才会读它。三者都不存在时，Git for Windows
  会写一个加载它的 `~/.bash_profile`，macOS 不会。否则 `~/.bashrc` 里的命令到不了这些终端，要在登录文件里加
  `test -f ~/.bashrc && . ~/.bashrc`。WSL 与经 SSH 的 Linux 主机上没有登录文件时按会加载处理。
- **vfox 不在 `PATH` 里**：那一行按名字调用 vfox，而新开的 shell 找不到它（`notOnPath`，带有 vfox 所在的文件夹，以及
  按路径调用它、用来替换的那一行）：这个 shell 处于 inactive。应用的早先版本曾为刚装好的 vfox 写下这样的一行。应用只往启动文件里追加、
  不改其中已有的内容，所以要由用户自己改那一行。
- **Clink**：没有注入它的 `AutoRun` 时，新开的 cmd 窗口不会启动它（`clink autorun install`）。
- **Nushell**：`config.nu` 读取的 `vfox.nu` 缺失，Nushell 会因此报错。
- 读不了的启动文件，或推算不出的 `ZDOTDIR`。

### 按需激活

只有用户要求并确认后，激活才会改文件：

- Bash、Zsh、fish 与 PowerShell：在启动文件末尾追加一条说明谁添加的注释和命令行；文件及其文件夹缺失时创建，保留原内容、
  编码（Windows PowerShell 写出的 UTF-16）与换行符（Windows 上新建的 profile 用 CRLF）；shell 已激活 vfox 时什么都不做。
  写入失败（如磁盘已满）时，文件保持原样，其他环境里也一样：已写入的那一部分会被截去，写入时新建的文件会被删除，
  不会留下半行让每个新开的 shell 都报错。这一行就是[查找 Shell](#查找-shell) 展示的那一行（`command`），不论客户端发来什么：新开的 shell 找不到按名字调用的 vfox 时，按路径调用它。
  Windows 上 PowerShell 的这一行不含 ASCII 之外的字符：Windows PowerShell 5.1 按系统代码页读取没有字节顺序标记的 profile，
  名为 José 的用户的路径不会按所写的样子读出来。路径开头是用户的某个变量（`LOCALAPPDATA`、`APPDATA` 或 `USERPROFILE`）所指的位置时，
  这一段写成该变量，ASCII 之外的其余每个字符写成它的编码：
  `Invoke-Expression "$(& ($env:LOCALAPPDATA + '\Programs\vfox\vfox.exe') activate pwsh)"`。
  这样 profile 无论是什么编码，读出来都一样；早先的版本用原样路径写下的那一行保持原样。
- Nushell：先 `mkdir $nu.default-config-dir`，并让 `config.nu` 以换行结束（否则 vfox 追加的注释会接在最后一行后面），
  再用 `nu --no-config-file` 运行一次性命令，vfox 所在目录排在 `PATH` 最前。`vfox.nu` 缺失时只重新写脚本，不动 `config.nu`。
- Clink：什么都不改，由用户把脚本复制进目录。
- WSL 发行版在其自身环境里激活。

CI 在 Linux、macOS 与 Windows 的 runner 上查找它们的 shell，并用真实的 vfox 与 Nushell 在启动文件位于测试家目录里的那些
shell 中激活，然后在 runner 用户自己的家目录里激活每个 shell（见
[`integration_test.go`](../../../mygo/core/shells/integration_test.go)）。单元测试用假的注册表、文件夹与
程序模拟 Windows，并用本机的 shell 运行其他环境的脚本。

### 下载进度

安装时按行（按 `\r` 分）读标准错误，匹配
`Downloading\.\.\.\s+(\d{1,3})%`。展示末值为确定进度，不记入可见日志。夹具：`install`。

安装的阶段由这些行得出：`Preinstalling …`（查找软件包）、进度条（下载）、`Verifying checksum …`、`Unpacking …` 与
`Install … success!`；版本走一遍，插件要求的每个附加文件再从 `Preinstalling` 走一遍。进度条写到标准错误，其他行写到
标准输出，两路分开读取，所以进度条的重绘可能晚于 vfox 随后说的话到达，第一次重绘也可能早于 `Preinstalling`：下载只接在查找
之后，下载之后也不会回到查找。

### 取消

运行中的命令靠结束 vfox 及它启动的所有进程来取消，例如插件的 `PreInstall` 钩子运行的构建。Unix 上 vfox 在自己的
会话里运行，没有应用的终端，所以它的进程组先收到 `SIGTERM`，五秒后没有结束的再收到 `SIGKILL`；Windows 上由作业（job）
包含 vfox 的进程，全部一并终止。任务按取消计，不论 exit code；整个进程组消失后任务才结束，该环境的下一个任务才能开始，
在电脑上最迟是取消后七秒。在其他环境里，命令以同样的方式在环境内部结束（见[运行命令](environments.md#运行命令)）。自行离开了进程组
或作业的进程，应用不负责结束。vfox 留下、仍占着它输出的进程不会让任务一直运行：vfox 结束后输出只再读五秒，任务的 exit
code 就是 vfox 的。

中断的 `vfox install` 残留取决于版本：

- 信号结束 vfox。部分目录保留，旁有 `.v-<版本>.installing` 标记；
  `vfox list` 不显示该版本，下次安装同版本先清理。

另一 vfox 进程（如终端）正安装同版本时拒绝安装：
`cannot install <名称>@<版本>: installation is in progress or cannot be locked: …`。

## 已知问题

这些对 vfox 1.1.1 成立。

- 插件 pre-install hook 连不上网（如坏代理），`vfox install` 可能报
  `Install maven@ success!` 而版本为空。任务输出与 exit code 一起作为用户所见。
- `vfox config` 未知键静默成功。只写被设置的键，把节、列表、表格当键、错误的布尔值与时长都以上述消息拒绝。
- 下载失败会写明 HTTP 状态（`unexpected HTTP status 403 Forbidden for <url>`），并隐去 URL 里的凭据
  （`user:xxxxx@host`、`?token=****`）。
- `vfox current` 原样打印存储的名称（不像 1.0.x 那样在前面加 `v`，以 `v` 开头的名称保持原样）；`uninstall`、`info`、`doctor` 与 `use` 在不指代别的名称时
  接受习惯上的前导 `v`。
- `vfox search` 把插件名后的每个参数都交给插件，以 `-` 开头的也是，并且不缓存这样的搜索。应用只为
  [配置档案的选择项](architecture.md#插件配置档案)传参数：vfox-java 把 `--no-cache` 当成发行版名称，所以不能给每个插件
  传一个“重新读取列表”的开关。
- 输出分两流：`vfox --version` 走标准输出，进度与用法错误走标准错误，命令返回的错误
  走标准错误（见[输出约定](#输出约定)）。

## 对真实 vfox 测试

跑真实 vfox 的测试不得碰测试者本机 vfox 安装。`HOME` 指向全新空目录跑 vfox，不设
`VFOX_HOME`。[`shared/test-plugin`](../../../shared/test-plugin) 离线插件加本地 HTTP
服务器覆盖仓库、添加插件、搜索、带下载进度安装、使用、卸载、移除，全离线。

## 更新本契约

vfox 变化时，`vfxtool capture` 重抓输出，更新 `cases.json` 与本文，跑解析器测试。见
[`shared/fixtures/README.zh-CN.md`](../../../shared/fixtures/README.zh-CN.md)。
