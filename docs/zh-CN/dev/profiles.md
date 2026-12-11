# 插件配置档案

> [English](../../en/dev/profiles.md)

对每个插件，vfox 列出、安装、选择和删除版本的方式都一样，但插件能做的不止这些，而且 vfox 的输出里看不出来：`vfox search java tem` 列出 Java 的一个发行版，而 `vfox search java` 只列出 OpenJDK；`nodejs@24` 安装最新的 Node.js 24；插件还会读取把下载换到镜像上的环境变量。**插件配置档案**（profile，下称档案）把这些写成数据：一份 JSON 文件，vfox+ 的所有界面都读它。适配一个插件，或插件的新版本，只改数据，不改应用。

格式定义在 [schema.json](../../../shared/profile/schema.json)，文件在 `"$schema"` 里写上它，编辑器就能据此提示和检查；`vfxtool profile lint`
也按它校验每份档案（见[描述你的插件](#描述你的插件)）。

## 档案从哪里来

对已安装的插件，档案的每一部分取自下面第一个带有它的来源：

| 优先级 | 来源 | 位置 |
| --- | --- | --- |
| 1 | 用户 | 设置文件旁的 `profiles/<插件>.json`（Linux 为 `~/.config/vfox-plus/profiles/`，Windows 为 `%APPDATA%\vfox-plus\profiles\`） |
| 2 | 插件自带 | 已安装插件里的 `lib/vfox-plus.json`，vfox 打包插件时会带上它，随插件一起更新 |
| 3 | 在线目录 | 本仓库主分支上的 [`shared/profile`](../../../shared/profile) |
| 4 | 应用内置 | 应用发布时带上的同一批文件 |
| 5 | 推断 | 只用于 3 和 4 都没有描述的插件 |

每一部分整段取用：带 `variables` 的文件会替换后面来源的全部变量，指南、提示等其他部分保持不变。空列表（如 `"tips": []`）表示隐藏这一部分。

查找插件时先用 vfox 里的名称，找不到再用插件自己声明的名称，因此用别名添加的插件（`vfox add --alias`）仍能用上它的档案。

**在线目录。** 应用最多每天一次（上次失败则一小时后）从 `raw.githubusercontent.com` 获取 `index.json`，设置里的更新镜像是 `https://` 地址（如 `https://gh-proxy.org/`）时经由镜像；其中列出每份档案及其文件的 SHA-256。只下载与内置不同的文件，按索引校验后存进用户缓存目录（`vfox-plus/profiles`）。当应用内置的档案发生变化时缓存作废，避免旧缓存盖过应用更新带来的新档案。索引本身没有任何东西核对，而档案决定插件安装时用哪些变量和值（其中有镜像的预设），所以目录不能经过路径上任何人都能改动的通道获取：不是 `https://` 地址的更新镜像（如 `http://` 镜像，它用于应用按 GitHub 公布的 SHA-256 核对的下载）在这里不采用，和 vfox 的安装脚本一样，目录直接从 GitHub 获取（两者都由 `update.HTTPSMirror` 决定）。

**推断。** 对目录和应用都没有描述的插件，其他来源没写的部分会推断出来：变量取自已安装插件里读取设置项的 `os.getenv` 调用（`VFOX_*`、镜像、基础地址、代理），版本文件取自 `metadata.lua` 的 `PLUGIN.legacyFilenames`，指南与文档取自 `vfox info` 的描述和主页。任何插件，只要档案里没有筛选项，都会按列出的版本生成（注记，以及共有的 `-后缀`）。

**能力**由插件文件决定：除非插件有 hooks 目录却没有 `hooks/detect.lua`（单文件插件则是 `main.lua` 里没有 `Detect` 函数），否则提供 `vfox link --detect`。

## 格式

档案是一个不超过 256 KiB 的 JSON 对象：

```json
{
  "$schema": "https://raw.githubusercontent.com/version-fox/vfox-plus/main/shared/profile/schema.json",
  "schema": 2,
  "plugin": "example",
  "variables": [
    {
      "key": "VFOX_EXAMPLE_MIRROR",
      "label": {"en": "Download mirror", "zh": "下载镜像"},
      "help": {"en": "A mirror of example.org/dist.", "zh": "example.org/dist 的镜像。"},
      "presets": [{"value": "https://mirror.example.org/dist", "name": "Example"}]
    }
  ],
  "guide": {"en": "Write the release as the list shows it.", "zh": "按列表中的样子写版本。"}
}
```

`plugin` 写明用户文件或目录文件描述的是哪个插件，用 vfox 能保存的名称（`^[a-z][a-z0-9_-]*$`，至多 64 字节；见
[vfox CLI 契约](vfox-cli-contract.md#进程)）；插件自带的文件可以省略，它描述的就是所在的插件。不认识的字段会被忽略，因此更新格式的文件仍可读取。读不懂的部分只损失它自己：坏的条目丢掉该条目，整段没有可用内容时丢掉该段，改由下一个来源提供。

**文本**可以是一个字符串（所有语言都显示它），或按语言给出的对象：`{"en": "Mirror", "zh": "镜像"}`。应用支持英文和简体中文，缺中文时显示英文。
英文文本只有在旁边有中文文本时才可以为空，这时用中文文本代替它显示。

**平台。** 列表里的大部分条目可带 `"when": {"os": [...], "arch": [...]}`，取值同 `GOOS` 与 `GOARCH`（字符串或列表；缺省表示全部）。平台指 vfox 运行所在的平台。

| 部分 | 内容 |
| --- | --- |
| `search` | `vfox search` 里插件名后面的参数：`label`、`default`（不带参数时 vfox 列出的那个选项）、`choices`（`{value, name, maker, aliases, popular, everything}`）。带 `when` 的多个 search 让不同平台各用各的，取第一个匹配当前平台的 |
| `naming` | 版本名的读法（见下文），或 `"plain"` |
| `shorthands` | 除列表里的版本外，`vfox install <插件>@<名称>` 接受的名称：`{name, meaning}` |
| `variables` | 插件读取的环境变量（见下文） |
| `legacyFiles` | vfox 借助插件读取的版本文件 |
| `legacyStrategy` | vfox 的 `legacyVersionFile.strategy` 设置是否影响插件处理这些文件 |
| `facets` | 版本列表的筛选项：`{id, label, kind, values, pattern}`；`kind` 为 `note`（注记按逗号和分号拆开的部分）、`suffix`（版本号最后一个 `-` 之后的部分）或 `pattern`（`pattern` 的第一个分组或 `value` 分组在版本号里匹配到的内容） |
| `guide` | 几句话说明版本名怎么写 |
| `tips` | 首次安装前值得知道的事 |
| `docs` | 文档：`{title, url}`，`url` 为 `https://` 地址，或按语言给出 |
| `commands` | 插件的 SDK 带来的命令，如 `["java", "javac"]`：某个环境的 PATH 上有其中之一而插件未添加时，应用建议添加（[推荐](#推荐)）。每个都是不含目录、不含 Windows 扩展名的文件名，如 `python3` |
| `installs` | 其他工具（如 nvm、SDKMAN!、Homebrew、apt）把插件的 SDK 装在哪里（[安装位置](#安装位置)） |

### 推荐

除了已添加插件找到的 SDK（见[机器上的 SDK](vfox-cli-contract.md#机器上的-sdk)），界面还可以推荐尚未添加、但其
`commands` 在环境 PATH 上的插件。查找只读文件系统，忽略 vfox 自己的文件，以及 Windows 和 macOS 上为未安装程序
准备的占位程序。应用内置、在线目录或用户的档案里的插件都会被推荐；用其他名称添加的插件算作已添加。

### 安装位置

`installs` 写明插件的 SDK 在 vfox 之外装在哪里，界面据此列出这些安装并链接（见
[机器上的 SDK](vfox-cli-contract.md#机器上的-sdk)）：

```json
"installs": [
  {"source": "nvm", "path": "${NVM_DIR:-~/.nvm}/versions/node/*", "program": "bin/node", "when": {"os": ["linux", "darwin"]}},
  {"source": "apt", "path": "/usr", "program": "bin/node", "version": {"package": "nodejs"}, "when": {"os": "linux"}},
  {"source": "fnm", "path": "${FNM_DIR:-~/.local/share/fnm}/node-versions/*", "home": "installation", "program": "bin/node",
   "when": {"os": ["linux", "darwin"]}},
  {"source": "system", "path": "/usr/lib/jvm/*", "program": "bin/java",
   "version": {"file": "release", "pattern": "JAVA_VERSION=\"(?<version>[^\"]+)\""}, "when": {"os": "linux"}}
]
```

| 字段 | 内容 |
| --- | --- |
| `source` | 是什么装在这里，小写，如 `nvm`；界面认识常见来源的名称，`system`、`manual`、`installer` 按界面语言显示 |
| `path` | 可能放着安装的目录，各段用 `/` 分隔：从 `~`（主目录）、`/`、Windows 盘符或变量 `${NAME}`、`${NAME:-默认值}` 开始。一段里可以用 `*` 匹配该段名称中的任意字符。任何一段都不能是 `..` |
| `home` | 这类目录里可能作为安装根目录的子目录，相对路径；取第一个含有程序的。缺省时就是该目录本身 |
| `program` | 根目录里的文件，至少要有其中一个才算数。Windows 上不带扩展名的名称也代表同名的 `.exe`、`.bat`、`.cmd` |
| `version` | 版本写在哪里：`"name"`（默认：`path` 匹配到的目录名，数字前的 `v` 去掉）、`{"file": …, "pattern": …}`（根目录里的文件）、`{"names": …, "pattern": …}`（根目录里文件的文件名）、`{"package": …}`（系统软件包的已安装版本，取自 dpkg）或 `"none"` |

`home`、`program` 的路径，以及 `version` 的 `file` 和 `names`，都留在安装目录之内：不以 `/` 或 `~` 开头，
不含 `$` 或 `:`，任何一段都不能是 `..`，只有 `file` 和 `names` 可以含 `*`。
[schema.json](../../../shared/profile/schema.json) 接受的安装路径与应用相同，所以编辑器据它检查文件时，
会拒绝应用会略过的路径。

`pattern` 是 Go 的正则表达式（RE2），带分组 `version`，或分组 `major`、`minor`、`patch`（用点号连接）；只写
`{"pattern": …}` 时读目录名。版本须含数字且是 vfox 接受的名称；读不出版本的目录不算，因此 `current`
之类的链接会被略过。应用只读取这些目录和文件，不运行任何程序，并略过 vfox 自己安装的内容。

### 变量

`key`、`label`、`help`、`advanced`（只在特殊系统上需要）、`example`（空输入框里的提示）以及 `kind`：

| `kind` | 取值 | 字段 |
| --- | --- | --- |
| `url`（默认） | `http://` 或 `https://` 地址 | `presets`，只接受 `https://` |
| `choice` | 预设值之一 | `presets`：`{value, name}` |
| `toggle` | 开或关 | `on`（默认 `"1"`）、`off`（空表示不设置） |
| `text` | 一行文本 | `presets` |

### 版本名

`naming` 把版本名拆开显示，如 `21.0.12.1+1-tem` 显示 Temurin，`3.47.7-x64` 显示 x64：

```json
"naming": {
  "sources": [{"value": "tem", "name": "Temurin"}, {"value": "open", "name": "OpenJDK"}],
  "defaultSource": "open",
  "rules": [
    {"pattern": "^(?<version>.*?)(?:-(?<source>{sources}))?(?:-(?<flavor>fx))?$", "labels": {"fx": "JavaFX"}}
  ]
}
```

按顺序取第一个 `pattern`（Go 的正则表达式，RE2 语法）匹配版本名的规则。分组 `version` 是版本号，没有该分组时取整个名称；分组 `source` 指向 `sources` 之一，匹配不到时用 `defaultSource`；其他匹配到内容的命名分组各添加一个标记，名称按 `labels`（以小写后的匹配文本为键）给出。`flavors` 添加固定标记。`{sources}` 代表所有来源值组成的多选分支。

## 档案不能做什么

档案只是数据，无论来自哪里都遵守同样的规则：

- 不能提供改变程序运行方式的变量：`PATH`、`HOME` 及其他用户目录，shell（`BASH_ENV`、`PROMPT_COMMAND` 等），动态加载器（`LD_*`、`DYLD_*`），`VFOX_HOME` 与 `__VFOX_*`，语言运行时选项（`NODE_OPTIONS`、`JAVA_TOOL_OPTIONS`、`PYTHONPATH` 等），编译器和构建工具（`CC`、`MAKEFLAGS` 等），代理和证书，Git、npm 与访问令牌。完整列表见 [security.go](../../../mygo/core/profile/security.go)。这类设置由用户在设置页的环境变量里自己填写。
- 文档链接和 `url` 变量的预设地址只接受 `https://`，且要有主机名，不含空白或控制字符。搜索选项和简写必须是单个命令行参数：
  不能以 `-` 开头，不能含 ASCII 或 Unicode 的空白或控制字符。简写是 vfox 安装的版本，因此也不能含 `@`，不能是路径：
  不含 `/` 与 `\`，也不是 `.` 或 `..`（见 [CLI 契约](vfox-cli-contract.md#进程)）。版本文件的名称不能含控制字符。
- 应用没有内置的值（来自插件、在线目录或用户文件），设置前会展示并请用户确认。手动输入的值是用户自己的选择，不再确认。

## 描述你的插件

在插件里添加 `lib/vfox-plus.json`：vfox 打包插件时会带上 `lib`，档案随插件到达用户机器、离线可用，任何装了该插件的 vfox plus 都能用上。在本仓库的检出目录里对照插件检查它：

```bash
go -C shared/tooling run ./cmd/vfxtool profile lint --plugin /path/to/vfox-example
```

或在插件的 CI 里：

```yaml
jobs:
  profile:
    uses: version-fox/vfox-plus/.github/workflows/profile-lint.yml@main
```

[schema.json](../../../shared/profile/schema.json) 拒绝的内容、应用读不懂的内容、同一平台上重复的键、插件除档案和文档外任何文件都没有提到的变量，
都会让检查失败。schema 拒绝的值用它的 JSON 指针指明，并给出原因和拒绝它的 schema 关键字：

```text
lib/vfox-plus.json: error: /installs/0/path: the schema refuses it: 'not' failed (schema.json#/$defs/install/properties/path/not)
```

## 修改本仓库的档案

version-fox 组织的插件配置档案在 [`shared/profile/plugins`](../../../shared/profile/plugins)。修改后运行：

```bash
go -C shared/tooling run ./cmd/vfxtool profile lint --strict
go -C shared/tooling run ./cmd/vfxtool profile index
```

`index` 生成 `shared/profile/index.json`；它过期时 `core/profile` 的测试会失败。已安装的应用一天内就会从在线目录拿到改动，下个版本会内置它。

检查用 [jsonschema](https://github.com/santhosh-tekuri/jsonschema) 按 schema 声明的 JSON Schema 草案 2020-12 校验文件，
并像编辑器那样断言 `format`。除 schema 本身外它不加载任何文档：指向别的文件或地址的 `$ref` 会让检查失败，也不会为此下载任何东西。
schema 里的 `pattern` 在检查中由 Go 的正则表达式（RE2）读取，在编辑器里由 ECMA-262 的正则表达式读取，所以不用 RE2 没有的
前瞻和后顾：需要它们才能表达的条件用 `not` 表达，如 `shorthandName` 用它排除 `.` 与 `..`，安装路径用它排除 `..` 这一段
（`leavesItsFolder`）。它也不用 `\s`（RE2 里只是 ASCII 的空白，ECMA-262 里是 Unicode 的空白）或 Unicode 类别：解析器拒绝的空白与控制字符
（U+0000 到 U+0020、U+007F 到 U+00A0、U+1680、U+2000 到 U+200A、U+2028、U+2029、U+202F、U+205F 与 U+3000）列在一个字符类里，
每个都写成其码位的 JSON 转义，JSON 解码器在正则引擎读取 pattern 之前就把它变成字符本身，所以 RE2 与 ECMA-262（带不带 `u` 标志）读来一样。
测试让 schema 与解析器在安装路径、名称与地址中 BMP 的每个字符上保持一致（`core/profile`），并通过校验器检查一张名称、文本与地址的表
（`core/profile/cmd/profilelint`）。
