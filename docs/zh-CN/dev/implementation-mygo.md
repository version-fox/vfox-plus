# vfox+

> [English](../../en/dev/implementation-mygo.md)

vfox-plus 使用 [mygo](https://github.com/egoist/mygo)（Go 桌面应用框架）及其
**原生用户界面**（`ui` 包）构建：无 Web 视图、无 HTML、无 JavaScript。mygo 从
flexbox 布局的元素出发，用自研渲染器绘制窗口，经 GTK 4 打开，无需 C 编译器：
经 [purego](https://github.com/ebitengine/purego) 调用 GTK、GLib、Pango 与 Cairo，
故应用是仅链接 C 库、启动时加载 GTK 4 的约 24 MB 单 Go 可执行文件。mygo 没有
Material 3 Expressive 观感的部件；其元素与无样式部件之上全部为本项目 Go 手写：

| 目录 | 职责 |
| --- | --- |
| [`core/`](../../../mygo/core) | 模型、进程运行器、vfox 客户端及其输出解析、设置存储、带 ICU 消息的翻译目录、[插件配置档案](profiles.md)（`core/profile`：从 `shared/profile`、插件和用户的文件读取、合并并检查各插件的特有之处）、电脑之外的[运行环境](environments.md)（`core/env`）、总览图画的数据（`core/scene`）——无 UI |
| [`state/`](../../../mygo/state) | 可观察控制器、含各[运行环境](environments.md)模型的工作区、任务队列（每个运行环境一次一个改变状态的命令，流式输出、下载进度、取消、重试），以及据此布局总览的图画（`state/scene`） |
| [`ui/`](../../../mygo/ui) | 应用：窗口、带导航的 shell、页面与对话框 |
| [`ui/kit/`](../../../mygo/ui/kit) | 工具包：基于 mygo 元素与无样式部件的 Material 3 Expressive 组件 |
| [`ui/picture/`](../../../mygo/ui/picture) | 总览的[图画](design-system.md#图画)：安装的传送带与在用版本的地图，由桌面与手机端应用绘制 |
| [`ui/mcu/`](../../../mygo/ui/mcu) | 配色：Material 颜色工具的 Go 移植（HCT、CAM16、tonal spot） |
| [`ui/shapes/`](../../../mygo/ui/shapes) | 形状：`androidx.graphics.shapes` 圆角多边形及其形变的 Go 移植 |
| [`assets/`](../../../mygo/assets) | 二进制嵌入物：图标、翻译与许可证（构建时收集） |
| [`pair/`](../../../mygo/pair) | 给其他设备用的服务器：按设置通过 HTTPS 运行它的 `Host`、一次性配对链接及其二维码，以及配对后的设备得到的 API（SDK、仓库、带实时日志的任务、设置）。服务器不提供页面：界面（`/app`）由 Docker 网关提供给浏览器 |
| [`gateway/`](../../../mygo/gateway) 与 [`cmd/vfox-plus-gateway/`](../../../mygo/cmd/vfox-plus-gateway) | Docker 网关：把界面（`/app`，嵌入为单个页面）提供给与它配对的浏览器，并把它们的调用转发给它所配对的 vfox+ |
| [`web/`](../../../mygo/web) | 网页界面的源码（TypeScript、Vite）：构建写出 `gateway/webapp.html`，即网关嵌入的那个单页 |
| [`phone/`](../../../mygo/phone) | 手机端应用，mygo 的安卓原生应用，有自己的包（见[手机端打包](packaging-android.md)） |
| [`main.go`](../../../mygo/main.go) | 组装模型、给其他设备用的服务器与窗口。应用不接受任何参数 |
| [`automation_e2e.go`](../../../mygo/automation_e2e.go) | 仅在构建标签 `e2e` 下链接 mygo 的自动化插件：端到端测试、内存测量与截图经它驱动应用 |

分层见[架构](architecture.md)：`core` 不知道其它层，`state` 只知道
`core`，`ui` 在上。`core`、`state`、`ui/mcu` 与 `ui/shapes` 是无 UI 工具包的纯 Go，
解析器跑 [`fixtures`](fixtures.md) 通过。

## 依赖

- Go，即 [`go.mod`](../../../mygo/go.mod) 的 `go` 行要求的版本，CI 与各容器用的就是它；mygo 需要 Go 1.27。

- 运行时 GTK 4.14 或更高、fontconfig 与字体，以及 vfox 1.1.1 或更高：

  ```sh
  sudo apt install libgtk-4-1 fontconfig fonts-ubuntu fonts-noto-cjk
  ```

  不需要 GPU 驱动：没有 GPU 时 mygo 用处理器绘制（见[局限](#局限)）。

- C 编译器仅单元测试竞态检测需要（`go test -race` 需 cgo）；应用构建不用。

怎样在 Ubuntu 26.04（也包括 WSL2）上装齐这些，以及怎样在开发容器里拥有它们，见[开发环境](environment.md)。

## 日常命令

`vfxtool` 是构建、测试、打包应用的单一 Go 工具
（`../shared/tooling/cmd/vfxtool`）。构建一次放 `PATH`，或每条命令前加
`go -C ../shared/tooling run ./cmd/vfxtool`：

```sh
go -C ../shared/tooling build -o ~/.local/bin/vfxtool ./cmd/vfxtool
```

| 任务 | 命令 |
| --- | --- |
| 收集二进制嵌入的图标、翻译与许可证 | `vfxtool prepare`（`MYGO_SKIP_LICENSES=1` 跳过需 `go mod download` 的 Go 模块许可证） |
| 构建（`build/vfox-plus`） | `vfxtool build build/vfox-plus` |
| 交叉编译 Windows | `vfxtool build --goos windows --goarch amd64\|arm64 build/vfox-plus.exe` |
| 运行 | `vfxtool build build/vfox-plus && build/vfox-plus` |
| 格式检查（CI 有差异即失败） | `golangci-lint fmt --diff` |
| Lint（CI 有发现即失败） | `golangci-lint run` 与 `golangci-lint run --build-tags e2e`，以及 `go vet ./...` |
| 单元测试，与 CI 的跑法相同：带竞态检测，但不启动协程的包不带，两次运行各有半小时；再加第三遍，把卡一帧耗时的测试（图画、桌面的页面与控件、手机端应用的屏幕）不带竞态检测与覆盖率计数器、一次一个包地跑一次，预算按机器的速度放宽，最多 3 倍，处理器不足四个时再按比例放宽（两个放宽 2 倍；只有一个时这些测试跳过；多于四个时按四个计时） | `../shared/scripts/test-mygo.sh`（它写出 `coverage.out`；`-count=1` 等参数会传给三次运行，第三遍无论 `-run` 写什么都跑它的清单） |
| 屏幕普查（单元测试在 `-race` 下跳过它） | `go test ./ui -run TestTheScreensAreWithinTheBudgets` |
| 覆盖率门禁 | `vfxtool coverage coverage.out` |
| `.deb`、`.tar.gz`、`.msix`、`.msixbundle` | 见[打包](#打包) |

`vfxtool prepare` 从 [`shared/icons.json`](../../../shared/icons.json) 锁定的 npm 包里切出其中图标的 SVG
（描边与填充各一，见[用户界面如何工作](#用户界面如何工作)），复制 [`shared/i18n`](../../../shared/i18n) 的翻译目录，
并写许可证，全部放进 `mygo/assets`。它要联网两处，其中一处只有第一次需要：下载那个包（1.3 MB，按 SHA-512 校验，
存在用户缓存目录的 `vfox-plus/icons`，或 `VFOX_PLUS_ICONS` 指的目录——可事先放进去；`VFOX_PLUS_NPM_REGISTRY`
指定注册表镜像），以及 Go 模块许可证需要的 `go mod download`。`vfxtool prepare --fetch` 只下载那个包。
结果不提交；[`assets/assets.go`](../../../mygo/assets/assets.go) 的 `//go:embed` 缺失即构建失败。

发布二进制用 `CGO_ENABLED=0`、位置无关（`-buildmode=pie`，Windows 除外）、strip、
关 mygo 原生界面 inspector，约 17 到 24 MB，随系统而定。

## 沙箱

`vfxtool sandbox` 在一次性 Docker 容器跑 CI 检查、端到端测试与打包。只需 Docker，
不改变本机：镜像带 Go、golangci-lint、GTK 4、Xvfb 与 vfox（扩展共享基础镜像，见
[`shared/sandbox`](sandbox.md)），只读看仓库，在缓存卷保留
Go 模块与构建缓存。

| 命令 | 作用 |
| --- | --- |
| `vfxtool sandbox check` | 格式化、golangci-lint（含端到端标签）、`go vet`、单元测试（有协程的包带竞态检测，没有的不带，见 `shared/scripts/test-mygo.sh`）与覆盖率门禁；以及 vfxtool 的检查：`gofmt`、`go vet`、它的测试，和它在 Windows 上的构建与 `go vet` |
| `vfxtool sandbox e2e` | CI 的端到端场景：对着夹具（`fake`、`python`，以及配置档里的插件 `plugins`），对着真实 vfox（`real`），以及对着托盘宿主替身的托盘图标（`tray`） |
| `vfxtool sandbox package` | 发布构建与冒烟测试，`.deb` 与 `.tar.gz`（另有 arm64 的 `.deb`，由 `dpkg-deb` 检查其架构），由 lintian 检查，未签名的 `.msix`/`.msixbundle` 连同 `vfxtool sign-msix` 所需的输入（由 `validate-msix --self-sign` 检查），再装入干净 Ubuntu 26.04 容器 |
| `vfxtool sandbox measure` | Home 页与列出 Node.js 版本时的内存 |
| `vfxtool sandbox screenshots` | 各页截图，Java、Flutter 与 Node.js 选项的截图，以及其他设备设置（允许它们的提问、配对手机的二维码）的截图 |
| `vfxtool sandbox census <组>` | 普查的一组屏幕，用容器自己的字体：`census`、`widest`、`sweep-wide` 或 `sweep-rest`。CI 每组跑在一个任务里 |
| `vfxtool sandbox all` | `check`、普查的四组、`e2e` 与 `package` |
| `vfxtool sandbox shell` | 沙箱内交互 shell |
| `vfxtool sandbox clean` | 删除镜像、缓存卷与结果 |

结果写入 `dist/sandbox/mygo/<命令>/`。默认服务器慢时设 `SANDBOX_GOPROXY`
（如 `https://goproxy.cn`）、`SANDBOX_UBUNTU_MIRROR`（Ubuntu 归档）与
`SANDBOX_NPM_REGISTRY`（如 `https://registry.npmmirror.com`，图标的 npm 包）。

## 测试

- **单元测试**覆盖 `core`、`state`、配色与形状。门禁：`core` 与 `state` 合计语句
  88%，`ui` 75%，其组件与页面测试把 `ui` 带到约 90%；其他设备会访问的代码也有门禁：`pair` 86%、
  `gateway` 93%、`phone` 89%。每个门禁是上次设定时 CI 的单元测试对其代码的覆盖率减去约三个百分点后向下取整：
  `core` 与 `state` 91.6%，`pair` 89.9%，`gateway` 96.5%，`phone` 92.1%（2026-12-07），这样留下未测代码的改动会失败，
  只添了一点代码的改动不会。门禁的下限在
  [`shared/tooling/internal/coverage`](../../../shared/tooling/internal/coverage/coverage.go) 里：命令行上的最低值可以对
  `core` 与 `state` 要求更高，但不能更低。覆盖率文件里没有某个门禁所属区域的语句
  （`core` 与 `state` 各算一个）时，门禁同样失败，例如某个包搬到了别的目录：那时什么也没有测量，
  没有被测量的不算被覆盖。`vfxtool coverage` 会打印每个区域的语句数。
  解析器跑 [`shared/fixtures`](fixtures.md) **全部**用例。
- **组件与页面测试**无窗口跑 mygo 视图，用其 `ui.Tester` 在内存布局绘制、点击、输入、
  推进自有时钟（[`ui/kit`](../../../mygo/ui/kit/behaviour_test.go)）。
  [`ui/app_test.go`](../../../mygo/ui/app_test.go) 对捕获的 vfox 输出跑完整应用，每流一测：Home、
  导航、SDK 列表与详情、安装、使用、卸载、仓库、任务、设置、窄布局、vfox 缺失。设
  `VFOX_PLUS_SNAPSHOTS=<目录>` 让测试写页面 PNG。
- **mygo 信号的规则**有两道检查。每个建了 `ui.Tester` 的测试结束时都检查：视图没有在绑定之外读信号，没有在视图体、
  绑定或 effect 里写信号，没有建什么都不跟随的 effect，也没有在 `Update` 之外改 store（测试器的 `Untracked`、
  `OwnedWrites`、`StaticEffects` 与 `StoreWrites`）；`go tool mygo vet` 则在模块每个包的代码里找同样的错误，
  由 CI 的 `lint` 任务和沙箱的 `check` 任务运行。mygo 的命令行是模块的工具（`mygo/go.mod` 的 `tool` 指令），
  所以它就是构建应用所用的那个 mygo。
- **普查**（[`ui/census_test.go`](../../../mygo/ui/census_test.go)）在五种窗口里画每个屏幕，从 1280 dp 宽到应用能打开的
  最窄 360 dp，任何一个超出[设计系统的预算](design-system.md#预算)就失败（[怎么做](contributing.md#审查界面)）。
- **Golden 测试**比较 Go 配色形状与移植来源 JavaScript 库。[`ui/mcu/testdata`](../../../mygo/ui/mcu/testdata)
  存 82 种子色双主题配色，bit 一致；[`ui/shapes/testdata`](../../../mygo/ui/shapes/testdata) 存形状轮廓，
  尺寸 2% 内一致。各 `testdata` 说明重生成方法：配色需 Node.js 跑 JS 参考实现，形状
  `go run generate.go` 即可，无需 Node.js。
- **端到端场景**从外部驱动构建好的应用，像辅助技术那样。`vfxtool build --e2e` 以标签 `e2e`
  构建，链接 mygo 的[自动化插件](https://github.com/egoist/mygo/blob/v1.0.0-beta.12/docs/plugins/automation.md)
  （[`automation_e2e.go`](../../../mygo/automation_e2e.go)）：`MYGO_AUTOMATION` 指定 Unix 套接字时，
  应用在其上监听，应答这些请求：列出窗口元素（给屏幕阅读器的那些，带组件设的 key）、按下元素、
  填写输入框、发送按键、截取窗口。场景在 [`shared/tooling`](../../../shared/tooling)
  （`internal/e2erun`）；应用里没有场景代码，只有离线测试插件的配置档案、窄布局的窗口尺寸
  （`VFOX_PLUS_E2E_WINDOW`，形如 `宽x高`），以及让场景看到并回答应用在窗口之外做的事的那几处：
  剪贴板、文件选择器，和它去问的新版本（[这些变量](contributing.md#截图)）：

  ```sh
  vfxtool build --e2e build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run fake build/vfox-plus-e2e
  VFOX_PLUS_E2E_VFOX=/path/to/vfox xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool e2e-run real build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run python build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run plugins build/vfox-plus-e2e
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- vfxtool e2e-run tray build/vfox-plus-e2e
  ```

  只指定了 X 显示、没指定 Wayland 时（`xvfb-run` 就是这样），场景把应用固定在 X 上（`GDK_BACKEND=x11`）：否则 GTK 会自己找到
  桌面的 Wayland 合成器（例如 WSLg 的），把窗口开到那里。

  `fake` 对夹具假 vfox，先在应用从未运行过的电脑上（主目录是空的，没有设置文件夹，vfox 在 `PATH` 里找）安装一个版本，再在已有设置的电脑上跑，最后（`features`）在有项目的电脑上跑应用伸到窗口之外的功能：建一个项目分组、给分组设一个版本（`vfox use --project` 在每个项目的文件夹里运行，假 vfox 的日志说明了这一点；场景像 vfox 那样在撤销之前与之后写下项目的 `.vfox.toml`，因为撤销要重新读它们）并撤销；预览一份计划、应用它并撤销，最后一条命令先撤；复制 `vfox exec`，在 Linux 上打开终端，并用设置里的编辑器打开项目，这两者都是记下自己如何被启动的替身；把设置导出到场景选定的文件，改动之后再导入，并撤销；以及显示场景提供的新版本的发布说明。`fake` 的最后两个会话是图画的动效（`motion` 与 `motion-reduced`，
[`motion.go`](../../../shared/tooling/internal/e2erun/motion.go)）：在已经装过一个版本的电脑上（概览因此有两幅图画），它们在页面显示后，于入场结束时归于静止，静止时 3 秒内
一帧也不要，指针在上面时画帧，指针离开后再画一条尾巴的时间，键盘和滚轮也能唤醒它们；工具链的行没有帧数，就看窗口要不要帧；设置里把动效设为“减少”（以及一开始就是这个设置）时，什么都不动
（数值见[触碰即醒](design-system.md#触碰即醒)）。`python` 对同一个假 vfox，但机器上装着 Python，`real` 对带离线测试插件及其服务器的真实 vfox。`tray` 是托盘图标：在 Linux 上对着一个
  替身托盘宿主，它需要 `dbus-run-session` 给的会话总线（见[托盘](architecture.md#托盘)），
  在 Windows 上对着本机的任务栏。在 Linux 上 `tray` 还让宿主重启一次，`tray-late` 让宿主在窗口关闭之后才出现，图标两次都跟着宿主走。`lightweight` 单独测轻量模式（不允许其他设备）：只有开了该模式，窗口关闭后应用才带着图标继续运行，图标能把窗口带回来，再关掉该模式后，应用随窗口一起结束。`tray-gnome` 是同一个图标对着一个没有屏幕的真实 GNOME Shell，它在
  `shared/sandbox/gnome.Dockerfile` 的容器里（需要 Docker；构建产物以挂载方式放进去）：

  ```sh
  docker build --tag vfox-plus-gnome --file shared/sandbox/gnome.Dockerfile shared/sandbox
  docker run --rm --init --volume "$PWD:/repo:ro" --workdir /repo \
    --volume "$(command -v vfxtool):/usr/local/bin/vfxtool:ro" \
    --volume "$PWD/build/vfox-plus-e2e:/usr/local/bin/vfox-plus-e2e:ro" vfox-plus-gnome \
    vfxtool gnome-session vfxtool e2e-run tray-gnome /usr/local/bin/vfox-plus-e2e
  ```

  `vfxtool gnome-session` 只在容器里运行，在真实的电脑上会拒绝：以 root 运行时它会删掉 `/run/systemd/seats` 与
  `/run/systemd/sessions`（systemd-logind 在那里记录登录会话），在会话里它还会设置其用户的 GNOME 扩展。进程有 Docker
  创建的 `/.dockerenv`、Podman 创建的 `/run/.containerenv`，或者有 systemd-nspawn、LXC 与 Podman 设置的变量
  `container`，就算在容器里；容器不留这些痕迹时，用 `--in-container` 声明。

  Docker 镜像的网关（[网关](architecture.md#网关)）由 `vfxtool gateway-check` 对着应用检查。它启动允许了其他设备的端到端构建，把镜像作为带独立卷的容器运行（或用 `--binary` 运行程序，它监听本机 8080 端口），并做
  人在浏览器前做的事：先确认只看一眼链接的浏览器不会配对任何东西，再用网关日志里的链接、靠链接打开的页面上的按钮配对浏览器，
  粘贴应用的链接，核对指纹，再通过网关使用应用（它的页面、
  API、事件、一个任务）。它读网关页面时，凭页面的 body 对自己的说明（`data-page`、`data-state`），而不是凭页面上的字句，
  字句随浏览器的要求是英文或中文；指纹与警示则像人读它们那样读。它在界面打开时用 `docker stop` 停掉容器，再启动，看它是否仍然配对，最后退出应用，
  看网关此时怎么说。`gateway` 任务运行它：

  ```sh
  docker build -f mygo/Dockerfile -t vfox-plus-gateway mygo
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool gateway-check --image vfox-plus-gateway build/vfox-plus-e2e
  ```

  容器以 `--rm` 运行，所以容器一停，Docker 就把它连同退出码一起删除：检查用 `docker wait` 读这个必须为 0 的退出码，
  并在 `docker stop` 之前就发出。一次运行做出的东西在运行结束或失败时删除，被中断时也删除：Ctrl-C（SIGINT）或
  SIGTERM 会结束应用（还在启动中的也一样），删除它的沙箱、容器、网关程序与卷 `vfox-plus-gateway-check-<pid>`，
  并让命令以 130 或 143 的状态退出；输出经管道交给同一个 Ctrl-C 也会结束的程序（如 `tee`）时也一样。再按一次 Ctrl-C 则立即退出。`web-check` 与 `gateway-shots` 也这样做，并像人
  那样关闭它们的无头 Chrome，让它在临时目录里不留东西；`vfxtool smoke-test` 会结束应用和虚拟显示（连同它的会话
  总线守护进程）。

  同一个任务还用 `vfxtool web-check` 在运行器的无头 Chrome 里驱动网页界面（`mygo/web` 的单元测试只在假 DOM 上驱动它）。
  它启动允许了其他设备的端到端构建（在假 vfox 的“装有全部官方插件的机器”上）和网关程序，再次扮演浏览器前的人：在网关页面上
  配对，安装一个 Node.js 版本，用代理的 HTML 页面回应一次安装请求并读页面对它怎么说，驱动页面最近新增的功能（计划、GitHub 替身
  发布的新版本的更新说明、项目分组和备份），记录点击之后的每一帧，看面板的各步与其行的收起是否按弹簧在动、
  要求减少动态效果时是否根本不动（[动效](design-system.md#动效)），在五种窗口、两种语言、两种配色里给各页面
  做普查并对照[设计系统的预算](design-system.md#预算)，最后在另一个标签页里让网关忘掉应用，之后页面必须转到浏览器重新配对的地方。
  浏览器控制台里的错误会让它失败，只有某一步故意引起的请求失败除外（[审查界面](contributing.md#审查界面)）：

  ```sh
  go -C mygo build -o build/vfox-plus-gateway ./cmd/vfox-plus-gateway
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
    vfxtool web-check --binary build/vfox-plus-gateway --output build/web-check build/vfox-plus-e2e
  ```

  Dockerfile 在 Go 的官方镜像里构建程序，镜像是 `mygo/go.mod` 要求的那个 Go 版本，按摘要（digest）指定，由 Dependabot
  升级；vfxtool 有一个测试让两者保持一致。它的构建阶段运行在构建主机的平台上（linux/amd64 或 linux/arm64），为镜像的平台
  交叉编译，所以 arm64 主机无需模拟就能构建（`gateway-arm64` 任务在一台这样的机器上构建并启动它），
  `docker buildx build --platform linux/amd64,linux/arm64` 则两种都构建。Go 代理较慢的地方，可以用构建参数 `GOPROXY`
  指定从别处获取模块。

  `vfxtool gateway-shots` 照同样的路线走一遍，只是用无头 Chrome 代替人，并把每一步看到的画面留下来：用户指南里
  网关各页的截图，每页有英文和简体中文两张（像人那样用页面上的按钮切换），浅色或深色主题，宽度是一栏或手机的宽度
  （怎么运行见[截图](contributing.md#截图)）。

  端到端构建还会照 `VFOX_PLUS_E2E_CONTROL` 指定的文件里工具写下的话去做（`close`、`show`、`quit`：用户用关闭按钮和
  图标菜单所做的事），并在 `SIGUSR1` 时关闭窗口。Windows 上的场景由 `run-windows` 任务运行，用 `windows-builds` 任务交叉
  编译出的端到端构建。`vfxtool e2e-run` 准备
  全新空家目录，启动应用，等它的窗口出现，跑场景，再结束应用。等待超时即场景失败，并先打印窗口
  当时显示的元素。场景走真实组件、状态、进程 spawn、流式、取消（进程组先收 `SIGTERM`，Windows 上结束作业）、
  设置文件与 vfox 本体。`vfxtool measure` 与 `vfxtool screenshots` 以同样方式启动应用
  （见[如何测量](memory.md#如何测量)与[截图](contributing.md#截图)）。三者之一被 Ctrl-C 或 SIGTERM 中断时，会结束应用
  （还在启动中的也一样）并删除它的沙箱，命令以 130 或 143 的状态退出。`vfxtool measure-lightweight`（它在自己的家目录里启动应用）也一样。该构建保留原生用户界面的
  inspector，插件需要它而发布构建不带，所以大约大 0.4 MB。

## 用户界面如何工作

mygo 只构建一次窗口的视图：窗口元素包括容器（`ui.Row`、`ui.Column`、`ui.ScrollView`、
`ui.List`）、文本、无观感但处理指针键盘焦点的部件（`ui.ButtonBase`、`ui.SwitchBase`、
`ui.TextInputBase`、`ui.PopoverBase`、`ui.DialogBase`、`ui.TooltipBase`、`ui.ToastViewportBase`）。
它们显示的内容绑定到应用状态，视图从 store 与 signal（`ui.Store`、`ui.Signal`）读取：属性
给的是函数、signal、memo 或 store 的 Select 时就跟随它，只有读到变化之处的部分重新运行；
`ui.Show`、`ui.For` 与 `ui.Dynamic` 负责增减来去的部分。[`ui/kit`](../../../mygo/ui/kit) 在这些部件上
实现 Material 3 Expressive 观感，页面由其组件构成。

- **状态**在 `state.Workspace` 的各个模型里，它们经监听器在任意 goroutine 上告知变化。窗口把它们镜像进
  store（[`ui/mirror.go`](../../../mygo/ui/mirror.go)）：设置、给其他设备的服务、运行环境、任务，以及每个
  运行环境的 vfox、SDK、插件库、配置、健康检查、shell、机器上的 SDK 与项目。变化在主线程上重读，此前
  来了多少次都只读一次，并按所含内容的键协调进 store，只有显示变化之处的视图重新运行；每个任务有自己的
  条目，进度与输出只更新它。镜像随窗口而去，重新打开的窗口按当时的状态新建一个。
- **语言**是一个 signal，每段文本都读它（`App.T`）：来自设置，跟随系统时来自系统的 locale，以及应用就绪后
  mygo 告知的显示语言；文本就地重新显示，界面工具包在显示它的那一帧之后才被告知语言。goroutine 用当时的
  语言说出消息（`App.say`）。
- **组件**是 `kit.Ctx`（窗口环境）的函数，在调用处只构建一次元素并返回最外层，调用者可再加样式。
  组件的 spec 可以是值，只读一次：`kit.Button(k, kit.ButtonSpec{…})`；也可以是函数，组件跟随它：
  `kit.Button(k, func() kit.ButtonSpec {…})`，函数读到的内容变化时按钮就地更新（做法见 `ui/kit` 的包文档）。
  动作是 mygo 在帧之间执行的处理函数。
- **动效**是每动画值一阻尼弹簧，Material 3 Expressive 动效方案的 spatial 与 effects
  弹簧（[`motion.go`](../../../mygo/ui/kit/motion.go)），交给 mygo 的动画值（`ui.Animated`，经
  `Ctx.Animate`），概览的图画则在绘制时逐帧推进（`Spring.Step`）：精确解，中途变目标保持
  速度，只在动时绘制，静止窗口空闲。动不动由动画设置决定：跟随桌面（默认）、总是动、从不动
  （见[设计系统](design-system.md#动效)）。任何设置下视图都不做元素转场（转场的子元素画在图层里，占内存，
  见[内存](memory.md#动效与内存)）：页面即时切换。加载与波浪进度由 painter 逐帧绘制，
  什么都不动时静止（`Theme.Still`）。
- **浮层**——菜单、tooltip、对话框、snack bar——是 mygo popover、tooltip、dialog 与
  toast，管焦点、Escape 与外部按压；kit 定样式。
- **列表**虚拟：只构建可见行，记行高，千像素跳跃与单步同价。Node.js 版本列表 877 项。mygo 按行内容
  恰好放得下的宽度度量一行，却按列表的宽度排版，所以每一行把显示的内容放进与列表同宽的列中，度量与排版
  一致（[`parts.go`](../../../mygo/ui/parts.go)，`listWidth`）。List 不给容纳它的元素提供自身宽度：含 List
  的对话框取其内容在最宽时的宽度（`kit.DialogContentWidth`），行数少的则改用列。
- **registry**（[`registry.go`](../../../mygo/ui/kit/registry.go)）在测试要求时（`Registry.CollectText`）
  列出组件构建时注册的部件：角色、名称、状态、所在列表项或对话框。`Registry.Snapshot` 绘制一帧，
  按窗口显示的样子给出它们及其绘制位置，供屏幕普查度量；测试像人一样经 mygo 的 Tester 查找与操作部件。
  它不是无障碍树（mygo 给屏幕阅读器另有一套，端到端场景读的是那一套，见[局限](#局限)）。
- **颜色**运行时从种子色或桌面强调色按 Material 颜色工具（[`ui/mcu`](../../../mygo/ui/mcu)，
  tonal spot 2021）生成。mygo 自有部件（文本框、滚动条、tooltip）经其主题跟随。设置把浅色、深色交给桌面时，
  窗口同时有浅色与深色主题，mygo 随桌面外观的变化显示对应的一个（`kit.Env.SetThemes`）；桌面的文本缩放与
  减少动效的意愿从 mygo 的窗口偏好读取。
- **形状**——头像、swatch、加载指示器——是 Material 3 Expressive 多边形与形变，
  按路径绘制（[`ui/shapes`](../../../mygo/ui/shapes)）。
- **文本**由 Pango 用桌面 sans-serif 排版绘制：Ubuntu 上 Ubuntu Sans，中文字体按系统
  选（Noto Sans CJK），字重按 type scale，桌面文本缩放生效。
- **图标**是 `vfxtool prepare` 从一个 npm 包切出的 Material Symbols Rounded SVG，由 mygo 的
  `ui.Icon` 以文本颜色绘制，每个符号一个描边、一个填充；导航与按钮的填充动画是两者的交叉淡入淡出
  （[`ui/kit/icon.go`](../../../mygo/ui/kit/icon.go)）。SVG 在首次绘制该图标时才解析。

## 打包

发布二进制自包含一切。

Linux 上，共享工具 `vfxtool build-deb` 为 amd64 与 arm64（`--goarch`，拒绝另一种架构的程序）打包为 `vfox-plus_<版本>_amd64.deb` 与 `vfox-plus_<版本>_arm64.deb`，各带一个 `.tar.gz`（`vfox-plus-<版本>-linux-x64.tar.gz` 与 `-linux-arm64`）；压缩包里只有一个同名文件夹，装着程序、`LICENSE` 与第三方许可证，没有代表解压目标目录的条目。`.deb` 含
[`shared/packaging/linux`](../../../shared/packaging/linux) 的桌面入口、AppStream 元数据与图标；
版本取 [`VERSION`](../../../mygo/VERSION)，有测试保证与应用显示一致。应用窗口名
`dev.vfox.VfoxPlus`（Wayland 应用 ID 与 X11 窗口类取自程序名，应用在 mygo 启动 GTK 前
用 `g_set_prgname` 设置），与桌面入口对应。Go 模块、Go 标准库、移植代码与图标
许可证装为 `/usr/share/doc/vfox-plus/THIRD-PARTY-LICENSES` 并在应用内展示
（[`NOTICE.txt`](../../../mygo/NOTICE.txt) 存移植声明；其余由 `vfxtool golicenses` 为每个发布构建收集，
Windows 包与手机端应用也在其中，遇到不兼容 Apache License 2.0 的许可证即失败：见[依赖](architecture.md#依赖)）。
手机端应用在设置里展示同一个文件（[许可证](packaging-android.md#许可证)）。

包依赖 GTK 4.14 或更高，即 mygo 能运行的最早版本（`libgtk-4-1`，含 mygo 加载的 GLib、
Pango、Cairo 等）、fontconfig 与字体（`fonts-ubuntu` 或 `fonts-noto-core`），推荐中文
`fonts-noto-cjk`、桌面门户、打开链接的 `xdg-utils`，以及 `at-spi2-core`：GTK 4 经它的无障碍
总线为读屏器服务。包不依赖 WebKitGTK（mygo 只为显示网页的窗口加载它），也不依赖 GPU 驱动
（见[局限](#局限)）。列表即 `vfxtool runtask` 的 `Depends`
（`shared/tooling/internal/runtask`），CI 装入干净 Ubuntu 容器证明完备。

Windows 11 上，`vfxtool build-msix` 把交叉编译的可执行文件
（`vfxtool build --goos windows --goarch amd64|arm64`）打包为
`vfox-plus_<版本>_<架构>.msix` 与
`vfox-plus_<版本>.msixbundle`，含
[`shared/packaging/windows`](../../../shared/packaging/windows) 的清单、徽标与 bundle 布局。
发布时它以证书的发布者构建包，并用 Artifact Signing 签名（`vfxtool rebundle` 用签好名的包重新生成 bundle，
`vfxtool install-check --trusted` 安装它）；用户用 `Add-AppxPackage` 安装已签名的 bundle，见
[Windows 打包](packaging-windows.md#发布的签名)。
CI 在 Linux 交叉编译打包（未签名），用 `vfxtool validate-msix` 校验，并在 Windows Server 2025（x64）与 ARM 版 Windows 11（arm64）上校验并安装/卸载 bundle。

## 内存

`vfxtool sandbox measure` 测量：Docker 内 Ubuntu 26.04，Xvfb，1280×800 窗口，单进程，
端到端构建（发布构建加 inspector 与测量借以驱动应用的自动化插件，多占至多 1 MB PSS）。

| 状态 | RSS | PSS |
| --- | ---: | ---: |
| Home 页 | 62 MB | 56 MB |
| 列出 Node.js 版本 | 45 MB | 40 MB |

mygo 用处理器绘制，并让 GTK 用 Cairo 绘制、不碰 OpenGL 与 Vulkan：GDK 打开 OpenGL 或
Vulkan 连接即映射 Mesa 的驱动，软件驱动再加其编译器 LLVM，比应用本身还大（mygo 0.11.1 与
GTK 3 时，同构建 GDK 打开 OpenGL 时 Home 页 PSS 约 78 MB，不打开约 43 MB，其它相同）。这种
体量界面 CPU 绘制每帧零点几毫秒，不需要 GPU，内存不依赖本机
驱动。剩下主要是 Go 堆、GTK 及其 C 库，以及帧运行到的可执行文件（带区域数据）与库的页：应用在窗口启动完成后把文件的其余页
从自己的映射里去掉（[内存](memory.md#启动时只运行一次的页)），它们仍留在系统的页缓存里。Home 页在它地图的水还在流动时读数；版本列表有 877 个版本，
读数反而少 16 MB：它的帧停下来，应用把帧留在 Go 堆和 C 堆里的内存还给系统。mygo 0.11.1 加 GTK 3 把文件整个映射着，用同样方法读数为
65 MB 和 62 MB PSS（[内存](memory.md#结果)），mygo 1.0 在绘制时归还 C 堆、取消文件页的映射之前读数为 98 MB 和 83 MB。

## 局限

- **GPU 故意关闭。**有 GPU 时 mygo 用 Vulkan 绘制，并让 GTK 也用 Vulkan 合成，加载 GPU
  的 Vulkan 驱动（mygo 0.11 用 OpenGL 绘制，单是 GDK 的 OpenGL 连接就映射约 35 MB PSS）。
  vfox+ 页面 CPU 绘制零点几毫秒，故应用在启动 GTK 前设 `MYGO_GPU=0`，除非用户已设
  `MYGO_GPU`：此时 mygo 走 CPU，让 GTK 用 Cairo 绘制并关掉 GDK 的 OpenGL 与 Vulkan
  （`GDK_DISABLE=gl,vulkan`），不加载任何 GPU 驱动。`MYGO_GPU` 设为其它值时 mygo 在 GPU
  上用 Vulkan 绘制，`MYGO_GPU=1` 则在没有 GPU 时也用 Vulkan，由 Mesa 的 lavapipe 在 CPU 上
  绘制。没有 GPU 时（如 CI 的运行器与沙箱）除 `MYGO_GPU=1` 外都走 CPU。缩放的窗口是 CPU
  最贵的帧；今日机器一帧内画完。
- **标题栏是桌面的。**GTK 画标题栏（GNOME Wayland 客户端侧、X11 窗口管理器），随桌面风格；
  mygo 可把标题栏交给应用，本实现暂未用。
- **缩放**走 GTK 4：桌面按小数缩放时（Wayland 的小数缩放）取小数，否则取整数倍，来自
  `GDK_SCALE` 或桌面，加桌面文本缩放。
- **mygo 年轻**（写作时 v1.0.0-beta.12，API 尚变）：版本锁 [`go.mod`](../../../mygo/go.mod)，页面跟现行版本。
- **无障碍**走 GTK 4 的 `GtkAccessible`：mygo 把窗口的元素交给 GTK，GTK 经 `at-spi2-core` 的
  无障碍总线以 AT-SPI 提供它们，Orca 读窗口。GTK 4 不给非部件的元素 AT-SPI 的动作、可编辑文本、
  选择与表格，所以读屏器能读出一切，但按下、聚焦与输入只能经键盘。端到端场景经自动化插件读的是
  同一批元素，所以组件给它们命名（图标按钮 tooltip 即其名；任务行说出它的状态）。mygo 读屏支持
  未在此用 Orca 试过。
- **输入法**走 GTK 4（IBus、Fcitx、Wayland text input）。
- **Linux x86-64 跑全、测全、打包。**mygo 另有 Windows 与 macOS 后端，应用可为它们及
  Linux arm64 编译（`vfxtool build --goos windows --goarch amd64` 等）。Windows 在 CI 的 `run-windows`
  任务里跑 `fake`、`python`、`plugins` 与 `tray` 场景。Windows 11 打包为
  未签名 `.msixbundle`（x64 与 arm64），CI 校验，发布时签名；CI 的包用 `Add-AppxPackage -AllowUnsigned` 安装
  屏幕的普查在 CI 里也在 Windows（Server 2025 与 2022，以及 ARM 版 11）和 macOS（26 与 15，以及 Intel 上的 15）上取（`census` 任务）：
  一个平台的文字引擎和字体会把布局怎么样，要由那个平台的机器来说。`core` 已跨平台：进程终止（Unix 上进程组先 `SIGTERM` 再 `SIGKILL`，Windows 上结束作业）、无论应用怎样结束都随应用结束的进程（`StartBound`：Linux 上是父进程死亡信号，
  Windows 上是最后一个句柄关闭时结束其中进程的作业，macOS 上没有）、`PATH` 分隔
  （`:` 与 `;`）、vfox 查找（`vfox` 与 `vfox.exe` 及 Windows 回退目录）、设置位置
  （`~/.config` 与 `%APPDATA%`）。
- **手机端应用是 `mygo/phone`，不在此。**它的屏幕是 mygo 自己的，由 `ui/kit` 搭成，不是安卓 View，也不是 WebView。
  mygo 用 `mygo build -platform android` 为应用写出安卓工程，所以 APK 由本代码构建，见[手机端打包](packaging-android.md)。
  手机经[远端协议](remote-protocol.md#手机端应用)驱动 PC 上的 vfox-plus 实例，它的屏幕遵循[设计系统](design-system.md#手机端应用)
  （见[远端前端](architecture.md#远端前端)）。
