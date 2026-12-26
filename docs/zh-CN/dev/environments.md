# 运行环境

> [English](../../en/dev/environments.md)

vfox 把插件、SDK 版本和配置保存在它运行的那台机器上，而开发者可能有好几台这样的机器：电脑本身、电脑上适用于 Linux 的 Windows 子系统（WSL）里的各个发行版和开发容器，以及电脑经 SSH 访问的机器。vfox-plus 把每一个称为一个**运行环境**，各自独立管理其中的 vfox。[`mygo/core/env`](../../../mygo/core/env) 查找运行环境并在其中运行 vfox，`state.Workspace` 保存每个环境的状态，各界面一次显示一个环境，任务列表则包含所有环境的任务。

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
    accTitle: 应用如何在各运行环境中运行 vfox
    accDescr: 应用以子进程运行电脑上的 vfox；通过 wsl.exe 进入 WSL 发行版，通过 docker exec 进入开发容器，通过 ssh 进入主机，在其中经一个 shell 包装脚本运行 vfox。
    app(["<b>vfox-plus</b><br/>state.Workspace"])
    local(["电脑上的<br/><b>vfox</b>"])
    subgraph wsl["<b>WSL 发行版</b>"]
        direction LR
        w1(["sh 包装脚本"]) --> w2(["vfox"])
    end
    subgraph box["<b>开发容器</b>"]
        direction LR
        c1(["sh 包装脚本"]) --> c2(["vfox"])
    end
    subgraph host["<b>SSH 主机</b>"]
        direction LR
        h1(["sh 包装脚本"]) --> h2(["vfox"])
    end
    app -->|"子进程"| local
    app -->|"wsl.exe --exec"| w1
    app -->|"docker exec"| c1
    app -->|"ssh"| h1

    classDef own fill:#FFE9D0,stroke:#F28C1B,color:#3B2200,stroke-width:1.5px
    classDef tool fill:#D9F2EA,stroke:#13836B,color:#06332A,stroke-width:1.5px
    class app own
    class local,w1,w2,c1,c2,h1,h2 tool
    style wsl fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style box fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    style host fill:#F4F2FF,stroke:#B9B3F5,stroke-width:1.5px,rx:16,ry:16
    linkStyle default stroke-width:2px
```

## 种类与 ID

| 运行环境 | ID | 名称 | 何时列出 |
| --- | --- | --- | --- |
| 电脑本身 | `local` | *这台电脑* | 总是列出，排在最前 |
| WSL 发行版 | `wsl:<发行版>` | 发行版名 | Windows 上，用户装有发行版时 |
| 开发容器 | `container:<哈希>` | 项目所在文件夹名 | 某个 Docker 中有它时 |
| [SSH 主机](#ssh-主机) | `ssh:<随机值>` | 用户起的名字 | 用户添加后，排在发现的环境之后 |

容器的哈希是下列内容 SHA-256 的前 12 个十六进制数字：运行它的 Docker 所在发行版（电脑本身的 Docker 则为空）、项目文件夹和配置文件（标签 `devcontainer.local_folder` 与 `devcontainer.config_file`）。因此项目的容器重新构建后，设置和任务仍然保留；容器 ID（`env.Info.Instance`）表明它换过了。

## 发现

`env.Discover` 列出 WSL 发行版和开发容器，不改动任何东西：不启动发行版和容器，不安装、不写入。应用启动时、用户要求时（*刷新*；桌面和网页端的环境对话框打开时也会重新查找）、以及用户启动某个环境前后会执行发现，最长 30 秒。列不出的部分记入日志，其余照常列出，因此一个出错的引擎不会让其他环境消失。端到端构建只列出电脑本身，并且不经 ssh 扮演其设置中的 SSH 主机（`environments_e2e.go`），使场景不依赖运行它的机器。

### WSL

仅在 Windows 上，且用户注册过发行版（`HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Lxss` 下有子键）时才查找：没有发行版时运行 `wsl.exe` 会提示安装 WSL。应用运行 `%SystemRoot%\System32\wsl.exe`，而不是 `PATH` 里先找到的那个，设置 `WSL_UTF8=1`，旧版本写出的 UTF-16LE 也能读取。

- `wsl.exe --list --quiet` 列出发行版，`--list --running --quiet` 列出正在运行的；工具自用的发行版（`docker-desktop`、`docker-desktop-data`、`rancher-desktop`、`rancher-desktop-data`）不列出。
- 查看某个发行版内部前会再次确认它在运行，未运行则以 `env.ErrNotRunning` 拒绝：在停止的发行版里运行命令会把它启动。之后的命令同样如此：超过 5 秒没有确认发行版在运行时先再问一次，经由它的 Docker 访问容器的命令也一样；这时 vfox 的状态变为 `stopped`。
- 启动发行版执行 `wsl.exe --distribution <名称> --exec true`。
- 发行版里一段时间没有任何进程后（默认 15 秒，即 `.wslconfig` 的 `instanceIdleTimeout`），WSL 会自行停止它，下一条命令又会启动它。因此用户在 vfox-plus 中启动过的发行版，直到应用退出都视为已启动：计为运行中，它的命令会重新启动它，应用连接它时也会重新启动它。
- Windows 路径转换为发行版内路径：`\\wsl.localhost\<名称>\…` 和 `\\wsl$\<名称>\…` 转为 `/…`，盘符路径用 `wslpath` 转换。
- 发行版挂载的 Windows 盘（`/mnt/<盘符>/…`）上的 vfox，例如 WSL 追加到 `PATH` 里的 Windows 版 vfox，不属于该发行版，不会使用。

### 开发容器

即开发容器工具（VS Code、dev container CLI 等）打上 `devcontainer.local_folder` 标签的容器，来自电脑上的 `docker` 以及每个运行中发行版里的 `docker`（发行版可能有自己的引擎）。不会为查找而启动未运行的发行版。

- `docker context ls` 的上下文中只查看引擎位于本机的（`unix://` 和 `npipe://`），每个端点一次：其他的（例如经 SSH 的）可能要求输入密码，或连到用户并不用来开发的机器。`docker` 无法列出上下文时使用默认上下文。没有 `docker` 的机器就没有容器。
- 用 `docker ps --all --filter label=devcontainer.local_folder` 列出，`docker inspect` 描述。同一项目的多个容器只列出运行中的那个，否则列出最新的。两个引擎都列出的同一容器（Docker Desktop 与它集成的发行版会这样）只列一次。
- 暂停的容器视为未运行；启动时对暂停的执行 `docker unpause`，对停止的执行 `docker start`。
- 命令按开发容器工具的方式运行：用户取标签 `devcontainer.metadata` 中最后一个 `remoteUser`，否则最后一个 `containerUser`，否则镜像的用户；带上标签中的 `remoteEnv`，替换其中的[变量](https://containers.dev/implementors/json_reference/#variables-in-devcontainerjson)，值为 `null` 的删除该变量；工作目录是项目挂载到的文件夹，否则是用户主目录。
- 电脑上的路径经容器的挂载转换，取包含它的最深一层挂载，Windows 上不区分大小写；发行版里容器的路径先转换成发行版里的路径。没有任何挂载包含的路径在容器内不可见。

## SSH 主机

用户在桌面应用的设置中添加电脑经 SSH 访问的机器（[`sshHosts`](architecture.md#设置)）：目标（`~/.ssh/config` 里的名字、主机名或 `user@host`）、名称（默认取目标中的主机名），以及可选的端口和身份文件。支持 Linux 和 macOS 主机，不支持 Windows 等其他系统。只有电脑上能添加、编辑和移除主机，[网页端和手机端应用](remote-protocol.md#运行环境)只能列出并连接它们。添加主机的对话框会推荐 `~/.ssh/config` 及其 `Include` 的文件中 `Host` 行里的名字，不含通配符和否定模式（`env.SSHConfigAliases`）；不读取系统的配置。

发现不会查找 SSH 主机，用户要求（*连接*）之前不会连接任何主机，在此之前主机处于 `stopped` 状态。连接过的主机一直保持连接直到应用退出，改名后也一样，除非它拒绝让应用重新登录（见[共享连接](#共享连接)）。移除主机或改动它的目标、端口或身份文件会忘掉这个连接（`env.ErrForgotten`）；移除主机时它的设置也一并删除。

### 连接

应用运行电脑上的 OpenSSH 客户端（Windows 上装有 `%SystemRoot%\System32\OpenSSH\ssh.exe` 时用它，否则用 `PATH` 中的 `ssh.exe`），参数为：

```text
ssh -T -x -a -o BatchMode=no -o ConnectTimeout=10 -o ServerAliveInterval=15
    -o ServerAliveCountMax=3 -o StrictHostKeyChecking=yes -o LogLevel=INFO
    -o RemoteCommand=none -o ClearAllForwardings=yes -o PermitLocalCommand=no
    [-p <端口>] [-i <文件> -o IdentitiesOnly=yes] -- <目标> <命令>
```

`ConnectTimeout` 还覆盖与主机的第一次交换。经跳板机或代理命令（`ssh -G` 显示的 `ProxyJump` 或 `ProxyCommand`）时，这一步要等用户在中间那一跳登录完，所以这样的主机改用 120 秒。

- 登录沿用 OpenSSH 的密钥、代理和配置。`BatchMode=no` 与 `SSH_ASKPASS_REQUIRE=force` 让每个 SSH 进程的临时 askpass helper 把 ssh 的问题交给应用：密码、密钥口令和键盘交互式挑战（包括一次性验证码）用遮蔽输入的原生提示；是/否问题（`SSH_ASKPASS_PROMPT=confirm`，例如 `AddKeysToAgent ask`）给出**是**和**否**；通知（`none`，例如请触摸安全密钥）一直显示到 ssh 结束 helper（触摸之后它就会这样做）。Windows 的 `ssh` 会把这个提示类型留给之后的问题，所以只有像是/否问题那样以问号结尾、且不是服务器发来的问题才算是/否问题。helper 通过仅监听 loopback、带短时随机 token 的连接访问应用；回答仅暂存于内存，不进入设置、日志、命令参数或环境变量。即使连接由网页或手机发起，提示也显示在桌面应用上（它们同时提示到电脑上回答），远程请求会等待回答。连接以及对主机的每次短查看（读文件、运行查找命令）最多两分钟，包含用户回答的时间。
- 没有人回答的密码提示（被关闭，或显示后放置 90 秒）会结束发问的 `ssh`，该主机排队等待的提示也不再弹出、直接拒绝；否则 `ssh` 会发送空回答，输密码时还会再问两次。helper 只要拿不到回答，就自己结束发问的 `ssh`（经跳板机时是跳板机那个 `ssh`），所以应用放弃连接或退出时也不会发出空回答。应用还会连同它启动的 `ssh` 所启动的全部进程一起结束：Windows 上用作业（job）——那里子进程在父进程结束后继续运行，而 Git 的 `ssh` 在自己和 helper 之间另有一个进程；其他系统上则结束 `ssh` 所在会话的进程组（`SIGTERM`，五秒后 `SIGKILL`）。是/否问题被拒绝或放置时按“否”回答；放置的通知会消失而 ssh 继续等待，用户取消通知则结束本次登录。轻量模式下关闭窗口会取消窗口里显示的提示，下一个提示会重新打开窗口。
- 早于 8.4 的 OpenSSH 不认识 `SSH_ASKPASS_REQUIRE`，只在有显示、又没有终端可问时才向 helper 提问。因此在 Windows 以外，可能提问的 `ssh` 在自己的会话里启动，没有应用可能从中启动的那个终端；应用的环境中没有 `DISPLAY` 时应用会设置它。有了这个 `DISPLAY`，Windows 的 OpenSSH 从 8.1 起会向 helper 提问。在 CI 的 Windows 运行器上，PowerShell/Win32-OpenSSH 的 7.7.2.0p1、7.9.0.0p1 与 8.0.0.0p1 版本不提问就发送空密码，用密钥可以登录；7.7 与 7.9 的 `ProxyJump` 还会失败（"Bad stdio forwarding specification"）。在 Windows 上，用早于 8.1 的 Windows OpenSSH，或用早于 8.4 的其他 `ssh`（比如旧版 Git 的 ssh）登录失败时，会指出它的版本。
- 从不信任不认识的主机：主机密钥未知或已变更时拒绝连接，并告诉用户先在终端里连接一次（ssh 会在那里询问），同时给出命令。跳板机的 `ssh` 拿不到这些选项，其配置把 `StrictHostKeyChecking` 保留为 `ask` 时它会发问；应用不显示这个问题，直接回绝。跳板机配置为 `accept-new` 或 `no` 时按其配置办，和在终端里一样。应用从不关闭主机密钥检查。
- 目标不会被当作选项，也无法借它执行任何东西：只含字母、数字以及用户名和主机名里的符号，不以 `-` 开头，且放在 `--` 之后。端口范围是 1–65535；身份文件不含 ssh 会替换的 `%` 或 `${`。
- ssh 配置里除了运行命令之外的行为（端口转发、它自己的命令、终端）被关闭；其余配置（如 `ProxyJump`）照常生效。
- 同一主机最多 8 条命令同时建立连接，低于服务器开始丢弃连接的 10 个未认证连接上限（`MaxStartups`）；长时间运行的命令只在连接建立前占用名额，除非主机[共享连接](#共享连接)。

命令是 `sh -c 'eval "$(printf %b "$@")"' vfox-plus '…'`，用户的登录 shell（sh、Bash、Zsh、fish、csh 或 tcsh）会原样传递它：脚本放在每个最多 512 字符的单引号词里，引号、反斜杠、`!`、换行以及可打印 ASCII 之外的一切都写成八进制转义。脚本在登录 shell 启动文件打印的内容之后向标准输出写一行 `vfox-plus-output`，然后变成[包装脚本](#运行命令)。

无法连接的主机会说明原因，并给出在电脑终端里连接它的命令和 ssh 的原话（`env.SSHError`）：

| 失败类型 | 何时 | 告诉用户 |
| --- | --- | --- |
| `authentication` | 主机拒绝密码、二次验证或密钥，或其提示无人回答 | 检查回答，或配置密钥/代理 |
| `unknownHostKey` | 主机密钥尚未知 | 在终端里连接一次，核对并接受它 |
| `changedHostKey` | 密钥已变更或被吊销 | 核实它：可能有人在中间截获 |
| `unreachable` | 无法建立连接，或连接中断 | 检查地址、网络和 SSH 服务器 |
| `unsupported` | 主机运行的不是 Linux 或 macOS | 支持哪些系统 |
| `noClient` | 电脑上没有 ssh | 安装 OpenSSH 客户端 |
| `failed` | ssh 以其他方式失败 | ssh 的原话 |

Windows 服务器用 `cmd` 或 PowerShell 运行命令，它们没有 `sh`；在其上失败的命令之后会再运行 `cmd /c ver`，由它表明那是 Windows。

### 共享连接

在 Linux 和 macOS 上，已连接主机的命令共享一个连接，即 OpenSSH 的 `ControlMaster` 共享方式，所以要求密码或验证码的主机只问一次，而不是每条命令都问。应用用自己的一个 `ssh`（`-o ControlMaster=yes -o ControlPersist=no -o ControlPath=<套接字>`）持有这个连接，它在主机上运行 `cat` 并保持其输入打开：应用结束时（无论怎样结束）它随之结束，不会有已登录的连接比应用活得更久。每条命令以 `-o ControlMaster=no` 使用它。套接字放在一个新建的、仅用户可访问的目录里：路径足够短时在 `XDG_RUNTIME_DIR` 中，否则在 `/tmp`；目录随连接一起删除。

- 打开之前，应用用 `ssh -G` 查询主机的配置：配置了自己 `ControlPath` 的主机按配置共享，应用不另作处理。
- 由一条命令打开连接，同时需要它的命令等待，所以只问一次。丢失的连接（例如网络中断，由 `ServerAliveInterval` 发现）在下一条命令时重新打开。此时主机拒绝登录或提示无人回答的话，主机不再算已连接，用户重新连接之前不会再询问。
- 在共享连接上，每条命令一直占用名额直到结束：服务器在一个连接上最多开 10 个会话（`MaxSessions`），其中一个运行 `cat`。服务器允许得更少时，超出的命令单独建立连接，会重新询问。
- 连接在命令运行中断开时，该命令以 `unreachable` 失败。
- Windows 的 `ssh` 不能共享连接：每条命令单独登录，要求密码或验证码的主机每条依次询问；使用密钥或代理可以避免。
- 应用退出时不再有人回答提示。正在运行的任务先经共享连接结束，然后才关闭这些连接；结束命令需要重新登录时（Windows，或配置自行共享而当时没有可用连接的主机），命令会在主机上继续运行。

## 查看内部

`Environment.Connect` 查看运行中的环境，不做改动：电脑、WSL 与容器最长 30 秒；SSH 最长两分钟，以便用户回答认证提示：

1. 一段脚本打印系统和机器类型（`uname`）、用户在密码数据库中的条目，以及进程的环境变量（`/proc/self/environ`；没有它时，如 macOS，取 `awk` 看到的变量）。系统须为 Linux、macOS 或 FreeBSD，经 SSH 时须为 Linux 或 macOS。环境变量里缺少 `HOME` 和 `SHELL` 时取自密码数据库。
2. 按[在电脑上查找 vfox](architecture.md#查找-vfox) 的位置查找 vfox，使用该环境的 `PATH`。用户也可以为每个环境单独指定 vfox 路径。

结果是 `env.Connection`：平台（决定使用[插件配置档案](profiles.md)的哪些部分）、该环境的进程运行器和文件接口、环境变量、vfox、工作目录，以及电脑上的路径与它内部路径的对应关系。

## 运行命令

命令运行时没有任何由 shell 解析的命令行。运行器执行进入环境的程序（`wsl.exe --distribution <名称> --exec`、`docker --context <上下文> exec --interactive --workdir / --user <用户> <容器>`，或把同一条命令交给登录 shell 的 [ssh](#连接)），参数为

```text
sh -c '<包装脚本>' vfox-plus <目录> <yes|no> <程序> <参数>…
```

包装脚本是固定不变的一行脚本，它：

1. 向标准错误写出 `vfox-plus-process <pid>`，即它即将变成的进程；
2. 切换到指定目录；
3. 从输入读取环境变量的改动，每行一个 `NAME=value` 或 `-NAME`，到空行为止，因此令牌之类的值不会出现在本机其他用户可见的命令行上，也无需引号转义；
4. 用目标程序替换自身，若有剩余输入则交给它读取。有 `setsid` 且本进程还不是进程组组长时，改经 `setsid` 运行，
   使目标程序成为自己的会话和进程组的组长，它启动的一切都在这个进程组里；
5. 运行任务的 vfox 时，目标程序是一个 shell：`sh -c '<持锁脚本>' vfox-plus <vfox> <参数>…`，用的是改环境变量之前环境里的 `sh`。
   它像任务队列为电脑加锁那样（见[设置与任务](#设置与任务)），在环境内锁住 vfox 的各数据目录，前提是环境里有
   `flock`（util-linux 或 BusyBox 的；macOS 没有）。数据目录是主目录下 vfox 的文件夹（有 `~/.version-fox` 时是它，
   否则是 `~/.vfox`）、`VFOX_HOME`，以及 `vfox config storage.sdkPath` 给出的文件夹，每个只锁一次、只锁存在的，
   顺序与电脑上一样，按目录本身的 inode、再按设备号。shell 先依次用 `flock` 锁住每个目录本身，并在 vfox 自己的文件夹
   里面锁 `.vfox-plus.lock`（`storage.sdkPath` 的文件夹里绝不创建）；再按同一顺序锁目录旁边的文件
   `<目录>.vfox-plus.lock`：`storage.sdkPath` 的那个（共用它的其他机器看得到），以及本身锁不住的目录的。
   缺失的锁文件创建时与它所锁的目录一样可写，只能读的锁文件以只读方式打开后加锁，建不了或锁不了的就不用它。完全锁不住的目录会写一行
   `vfox-plus-unlocked <文件夹>`，任务把它显示在日志里；拿到锁后写 `vfox-plus-locked`；这两行都不算输出。在这一行之前
   被取消的任务没有开始时间就结束，和在电脑上等锁的任务一样；等待期间输出被关闭的 shell（SSH 连接断开就会关闭它）在写这一行时
   结束，什么也不运行。只有连接断开才会关闭输出：应用被强行结束时它的 `ssh` 还在运行、连接仍在，`docker exec` 在客户端结束后
   也仍保留命令的输出，所以当时在这样的主机或容器里等锁的任务，会在锁空出来后照常运行，和正在运行的任务会跑完一样。之后 shell
   以子进程运行 vfox，并为它关闭持锁的描述符，所以 vfox 一结束锁就释放，不管 vfox 留下了什么仍在运行（例如插件启动的守护进程）。
   命令被要求结束时它仍等 vfox 结束，所以 vfox 清理期间锁一直持有；这期间它自己不往命令的标准错误里写任何东西，例如 vfox 被
   信号结束时的 `Terminated`。一把锁都没拿到时，它直接用 vfox 替换自身。

于是参数原样传给 vfox。包装脚本那一行之前的内容来自 `wsl.exe`、`docker` 或 ssh（例如警告），会丢弃。没有这一行说明进入环境的程序在内部运行任何东西之前就失败了（`env.UnreachableError`，附它的信息）；退出码 126、127 表示目标程序无法启动（`core.ProcessStartError`）。取消命令时在环境内结束它以及它启动的一切，因为 `wsl.exe`、`docker exec` 和 ssh 都不转发信号（[moby#9098](https://github.com/moby/moby/issues/9098)）：另用一条同类命令（经 SSH 时另开一个连接）向程序所领的进程组发送 `SIGTERM`；它不领进程组时，则向它和 `ps` 列出的它启动的各进程发送；五秒后仍在运行的发送 `SIGKILL`。它们都结束后任务才结束，下一个任务不会与取消的任务留下的进程并行。在环境内等锁的任务也这样结束：它在第 5 步的 shell 启动的 `flock` 里等待，所以锁空出来后，那里不会留下任何会去运行 vfox 的东西。若 10 秒后命令仍在运行，再结束进入环境的程序；无法下达指令时（例如环境已联系不上），最多等 10 秒。

## 文件

除了运行 vfox，应用还要判断文件夹是否存在、读取已安装插件的文件（它自带的配置档案和 Lua 代码）、以及复制 vfox 要添加的插件文件：即 `core.Files`。在运行环境中这些由 shell 脚本完成，参数从不拼进脚本。文件夹以 base64 的 tar 包读出，最多 32 MiB、2000 个文件，不含 macOS 用来保存文件属性的附加文件（`COPYFILE_DISABLE=1`）；文件夹更大时，打包它的脚本写出 32 MiB 后即被结束，已写出的内容随之丢弃，不会读到底。脚本读到的内容由一个函数以 base64 打印，并返回读取它的程序的退出码——直接用管道接
`base64` 会丢掉这个退出码：用户无权读取的文件是权限错误，与电脑上一样；`tar` 读不完整的文件夹是错误，二者都不会读成空的。复制的文件写进 vfox 临时目录下新建的目录（`mktemp -d`，仅用户可读），之后只删除这个目录。电脑上的插件文件（最大 32 MiB）会先复制进去，再让 vfox 添加。用户要求[激活某个 shell](vfox-cli-contract.md#按需激活) 时，应用在启动文件末尾追加内容，文件及其文件夹缺失时创建，仅用户可读。环境里的 [shell 也由一个脚本查找](vfox-cli-contract.md#查找-shell)。

## 运行环境中的 vfox

每个运行环境中的 vfox 都按[同一份约定](vfox-cli-contract.md)运行。其他环境的客户端在运行第一个进程前连接环境，每次检查 vfox 时重新连接。除 `unknown` 和 `checking` 外，环境中 vfox 的状态为下列之一：

| 状态 | 何时 | 界面提供 |
| --- | --- | --- |
| `ready` | vfox 1.1.1 或更新版本可用 | 全部功能 |
| `outdated` | vfox 低于 1.1.1，电脑本身也一样 | 只读：客户端拒绝一切改动以及旧版 vfox 不认识的命令，返回 `vfox.OutdatedError` |
| `stopped` | 环境未运行，或 SSH 主机未连接 | *启动*或*连接*，只由用户发起 |
| `notFound` | 环境中没有 vfox | 重试、在电脑能安装时安装 vfox，以及 vfox 路径（在电脑的设置中填写） |
| `broken` | 无法进入环境，或 vfox 无法运行 | 原因，以及重试 |

新的一次发现会让启动过、停止过或重建过的环境重新连接，并对运行中环境里原本不可用的 vfox 重新检查：用户装好或修好 vfox 后，重新查找一次就是让应用复查的方式。连接 SSH 主机不需要发现：主机应答后即检查其中的 vfox。

SSH 主机不推荐项目文件夹，它的 shell 以登录 shell 启动。

## 设置与任务

- 电脑本身的设置位置不变（`vfoxExecutable`、`extraEnvironment`）；其他环境的设置按 ID 放在 `environments` 下，没有任何设置的环境没有条目。插件配置档案列出的变量设置到当前显示的环境上。主题、语言、更新镜像和各搜索的选项属于整个应用。
- 每个运行环境内任务一次执行一个，不同环境之间并行，因为各自有独立的数据目录。跨进程时，每条任务对其命令可能改动的每个 vfox 数据目录（主目录下 vfox 的文件夹、`VFOX_HOME` 和 `storage.sdkPath` 的文件夹；锁的具体形式见[架构](architecture.md#窗口与轻量模式)）各持有一把锁，这样共用一个数据目录的都会轮流执行：两个用户或两个设置文件夹的应用，以及换个方式看到的这台电脑本身，例如 SSH 主机就是这台电脑，或容器挂载了它的 `~/.vfox`。电脑本身的任务在启动 vfox 之前拿这些锁（见[架构](architecture.md#窗口与轻量模式)），其他环境的任务则在环境内由[包装脚本](#运行命令)用 `flock` 拿。每条任务还持有所在环境在设置文件旁的锁，电脑本身是 `tasks.lock`，其他环境是 `tasks-<哈希>.lock`；数据目录加锁之前的 vfox+ 只拿这一把：电脑本身的任务在数据目录的锁之后拿它，其他环境的任务在那些锁之前拿它。没有 `flock` 的环境（如 macOS 主机）只有这一把锁，它只对一个设置文件夹有效：在那里，任务不会等待另一个设置文件夹的任务、也不会等待电脑本身改动同一数据目录的任务。锁只在同一个系统内有效：两个系统经文件共享共用的文件夹，例如 WSL 发行版挂载的 Windows 驱动器，或 Docker Desktop 的容器挂载的 macOS、Windows 文件夹，在两个系统之间不加锁。两台机器经 NFS 之类的网络文件系统共用文件夹时，靠由服务器执行的锁文件互相等待：vfox 自己文件夹里面的那些，以及 `storage.sdkPath` 文件夹旁边的那个（父目录也在共享上时；见[架构](architecture.md#窗口与轻量模式)）。
- 任务记录所属环境，任务列表显示所有环境的任务。

## 测试

`core/env` 的测试在 Windows 之外的系统上针对模拟的 `wsl.exe`、`docker` 和 `ssh` 运行，包装脚本和各脚本由真实的 shell 执行，ssh 的命令则由机器上装有的登录 shell（sh、Bash、Zsh、fish、tcsh、csh 和 BusyBox）执行。机器自带的 OpenSSH 客户端（Windows 上也一样）还会登录测试在 127.0.0.1 上运行的 SSH 服务器（`ssh_server_test.go`）：密码、密码加验证码、经跳板机（它的未知密钥、慢回答、关闭提示和退出应用）、逐条命令询问的 `ssh`、ssh 先问是否把密钥加入代理再要密码，以及（Windows 除外）真正把密钥加入代理；askpass helper 另有不经 ssh 的测试。在 Windows 上，CI 还用 Git 的 ssh 登录，并在其中一台运行器上用 [`mygo/versions.env`](../../../mygo/versions.env) 钉住的 Windows OpenSSH 8.1 登录，它是能提问的最旧版本。三项集成测试在真实环境中运行真实的 vfox：添加插件、安装版本、在电脑上的项目里使用它，像任务一样在那里持有数据目录的锁，并取消命令，包括进程忽略信号的命令：

- Docker（Linux 上）：`VFOX_PLUS_TEST_DOCKER_VFOX=<Linux 版 vfox 1.1.1> go test -run TestDevelopmentContainersOfDocker -v ./core/env/`。为 `VFOX_PLUS_TEST_DOCKER_IMAGES` 中的每个镜像（默认是 `mygo/versions.env` 的 `ALPINE_IMAGE` 与 `DEBIAN_IMAGE`，CI 也用它们测试）创建一个带 `dev.vfox.vfox-plus.test` 标签的容器，测试后删除。
- WSL（Windows 上）：`VFOX_PLUS_TEST_WSL_DISTRIBUTION=<名称> go test -run TestDistributionsOfWSL -v ./core/env/`，需要一个专为测试准备、在 `/usr/local/bin/vfox` 装有 vfox 的发行版，测试会终止它。
- 本机的 OpenSSH 服务器（Linux 与 macOS 上）：`VFOX_PLUS_TEST_SSH_HOSTS=<user@127.0.0.1,…> VFOX_PLUS_TEST_SSH_PORT=<端口> VFOX_PLUS_TEST_SSH_KEY=<密钥> VFOX_PLUS_TEST_SSH_KNOWN_HOSTS=<文件> go test -run TestSSHHosts -v ./core/env/`，需要专为测试准备、`PATH` 上有 vfox 的主机；可选的 `VFOX_PLUS_TEST_SSH_PASSWORD_HOST` 与 `VFOX_PLUS_TEST_SSH_MFA_HOST` 再测试仅密码登录和“公钥+密码”。`VFOX_PLUS_TEST_SSH_PASSWORD` 是测试密码；这些主机的命令必须共享一个只询问一次的连接，被拒绝的提示也只问一次。测试只读取它自己写的 ssh 配置，还会区分未知/已变更主机密钥、认证失败和关闭的端口。

CI 三项都运行（[`mygo.yml`](../../../.github/workflows/mygo.yml)）：Linux 上用 Alpine 和 Debian 容器；Windows Server 2025 上用 Alpine 根文件系统导入的发行版，WSL 测试还会在已安装的 [MSIX 包](packaging-windows.md)上下文中再跑一遍，与应用在 Windows 上的运行方式一样；在 Linux 上还启动一个只监听 localhost 的 SSH 服务器，分别为以 Bash、fish 和 tcsh 为登录 shell的用户（它们的启动文件在每条命令前打印内容），以及只用密码登录、需要公钥和密码两步认证的用户。macOS 上另启动一个 SSH 服务器，让运行器的用户登录。`core/env` 的测试（含登录测试服务器的那些）在 Linux、macOS 和 Windows（x64 与 ARM）上运行，Windows 上分别用 Windows 自带的 OpenSSH 客户端和 Git 的 `ssh`（在 Git Bash 里设 `VFOX_PLUS_TEST_SSH_CLIENT=ssh.exe`）。Linux 上还在一个带终端（`script`）的 Ubuntu 20.04 容器里，用它的 OpenSSH 8.2 跑一遍。
