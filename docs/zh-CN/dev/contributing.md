# 参与 vfox-plus 贡献

> [English](../../en/dev/contributing.md)

感谢你的帮助！本仓库存放 vfox-plus 应用程序（见
[用户指南](../user/index.md)）；下文大多适用于它的各个部分。

## 基本规则

- 提交只署编写与评审的人。不要为 AI agent 或工具添加 `Co-authored-by`
  trailer；仓库工作流会拒绝它们（`vfxtool check-coauthors` 认得这些工具写入的名称与邮箱地址，
  所以名叫 Claude 或 Devin 的人不会被拒绝）。
- 代码注释、提交信息和 Pull Request 使用**英文**。用户可见文本走
  [`shared/i18n`](../../../shared/i18n) 中的翻译目录，提供英文和简体中文。
- 文档使用**英文并附简体中文译文**：`docs/` 里的每个文档，以及每个 `README.md` 与 `CONTRIBUTING.md`，
  都有中文对照版本（见[文档语言](#文档语言)）。给编程 agent 读的 `AGENTS.md` 是唯一只有英文的 Markdown 文件。
- 每个源文件开头都带有本仓库使用的 Apache-2.0 许可证头。用
  `docker run --rm -v "$PWD:/github/workspace" apache/skywalking-eyes:0.9.0@sha256:cd89ccbbcba2e87d3fb0e34b156b1da208d6c5ac1ada4e2d335e920022c765b8 header check`
  检查，用 `header fix` 补齐。
- 运行时依赖必须采用与 Apache License 2.0 兼容的许可证。
- 各层共享的行为——vfox CLI 契约、界面、设计标记、翻译、图标、设置——在
  本 `dev/` 目录和 [`shared/`](../../../shared/) 中规定。改代码时同步改规约。
- 文件使用 UTF-8、LF 换行并以换行结尾（见
  [`.editorconfig`](../../../.editorconfig) 和 [`.gitattributes`](../../../.gitattributes)）。
- 不提交二进制文件。截图等图片上传到图床后引用（见
  [截图](#截图)）；Windows 包的徽标等二进制构建输入在构建时生成。
  CI 会拒绝二进制文件。

## 工作流

配置机器（Ubuntu 26.04，单独使用或在 WSL2 中），或使用开发容器，见[开发环境](environment.md)。

1. 大改动先开 issue 或在已有 issue 下留言。
2. 从 `main` 建分支，Pull Request 保持聚焦。
3. 像 CI 的 `lint`、`unit` 与 `screens` 任务那样跑 Go 代码的检查（网页界面有它自己的，见 [网页界面](#网页界面)），列表见
  [mygo 实现](implementation-mygo.md#日常命令)：

    ```sh
    cd mygo
    golangci-lint fmt --diff
    golangci-lint run && golangci-lint run --build-tags e2e
    go vet ./...
    ../shared/scripts/test-mygo.sh && vfxtool coverage coverage.out
    go test ./ui -run TestTheScreensAreWithinTheBudgets
    ```

    改动 `shared/tooling/` 时，像 Repository 工作流那样用它自己的[配置](../../../shared/tooling/.golangci.yml)做 lint：

    ```sh
    cd shared/tooling
    golangci-lint fmt --diff
    golangci-lint run && GOOS=windows golangci-lint run
    ```

    [`shared/scripts/test-mygo.sh`](../../../shared/scripts/test-mygo.sh) 像 CI 那样跑单元测试：带竞态检测，
    但不启动协程的包（`ui/picture` 与 `phone/screens`）不带，两次运行各有半小时。第三遍把卡一帧耗时的测试单独再跑（图画、桌面的页面与控件、手机端应用的屏幕：脚本里的 `timed` 清单），
    不带竞态检测，也不带覆盖率计数器（带它们时这些测试跳过，因为两者都会拖慢预算所守的代码），并且一次一个包，免得有测试与别的测试并排计时；结果从不取自测试缓存（`-count=1`），否则会把上一次运行量到的时间重放一遍。预算是定它那台机器的数，
    测试按跑它的机器来放宽，最多 3 倍：看这台机器画空窗口、做一份固定的绘制所需的处理器计算（`mygo/internal/testsupport/frametime`；`go test -v` 会打印机器与由它得出的预算）慢多少。
    于是 CI 的运行器、被别的工作占着的电脑，守的是一帧在它们那里的花费，而不是在更快的机器上的花费；一帧花得超过预算的 3 倍，就是超了。
    页面第一次绘制、对话框打开的那几帧，处理器越少花得越多，这两项测量看不到：在 CI 运行器上，项目页显示时的第 95 百分位，4 个处理器是 7 到 9 ms，
    2 个是 8 到 9 ms，1 个是 14 到 15 ms；版本说明打开时的则依次是 9 到 13、11 到 14、16 到 20 ms，预算都是 16 ms。应用默认最多用四个处理器
    （`main.go` 的 `limitProcessors`），所以给帧计时的测试在运行期间也最多让进程用四个，否则处理器更多的运行器会量得比应用画得还快；处理器比四个少几倍，
    预算就放宽几倍：三个放宽 4/3，两个放宽 2。只有一个处理器时这些测试跳过并说明原因：绘制、垃圾回收和程序的协程要轮流用这一个处理器，
    放宽到那种程度的预算什么也守不住。两个倍数相乘，只有速度的那个封顶 3 倍，所以跑得起来的测试最多放宽 6 倍；
    有自己放宽规则的测试（桌面的总览、手机端应用的项目标签页与插件页）也这样按处理器放宽，与并排绘制的帧之比也一样；
    每次测量的日志两个都说，也说进程有几个处理器（`GOMAXPROCS`）。像沙箱那样只有两个处理器的容器、或只有三个处理器的运行器，
    守的是一帧在它们那里的花费，而不是在四个处理器上的花费。预算按的四个与应用的上限不一致时，`TestTheProcessorsOfTheBudgetsAreThoseThatTheApplicationIsKeptTo` 失败。直接跑
    `go test -race ./...` 会让这两个包也带上竞态检测，慢好几倍，而且每个包只有 `go test` 默认的十分钟：
    桌面的屏幕（`ui`）的测试带竞态检测时在 CI 的运行器上就超过过这个时间。

    只有 Docker、又不想动本机 vfox 安装时，用沙箱跑全部检查、端到端测试和打包，
    `vfxtool sandbox all`（见
    [sandbox](sandbox.md)）。

4. 在 Pull Request 中说明改了什么、怎么测试的。界面变化附浅色和深色主题截图。

## 手机端应用

手机端应用是 [`mygo/phone`](../../../mygo/phone)，由 mygo CLI 为安卓构建（见[手机端打包](packaging-android.md)）。在装好了 [`mygo/phone/versions.env`](../../../mygo/phone/versions.env) 所钉住工具的机器上，或在已装好它们的[开发容器](environment.md#开发容器)里，于仓库根目录构建：

```sh
vfxtool prepare --root mygo
vfxtool appicon mygo/phone/resources
cd mygo/phone && mygo build -platform android/amd64
```

`vfxtool prepare` 收集 `mygo` 模块编译进去、手机端应用会引入的翻译、图标与许可证，`vfxtool appicon` 写出应用的图标；
git 都忽略它们（开发容器创建时两个都已运行过）。APK 与 AAB 在 `mygo/phone/dist/android/` 里，用本机的 debug 密钥签名。要在 Linux 上不用模拟器看屏幕，于 `mygo/` 运行 `go run ./phone`，应用会在手机大小的窗口里打开。要在模拟器上与桌面应用配对，见[运行 App](environment.md#运行-app)。

检查改动用不到这两样：`mygo/`、`shared/` 与仓库自带 action 的每次改动，[`phone.yml`](../../../.github/workflows/phone.yml) 都会构建应用，在模拟器上对着假 vfox 驱动它，并把 APK、截图、各份日志与内存读数保存为该次运行的构件，所以很吃电脑资源的安卓构建与模拟器可以只放在 CI 里。

## 持续集成

| 工作流 | 触发 | 检查 |
| --- | --- | --- |
| [`repository.yml`](../../../.github/workflows/repository.yml) | 每次变更 | 没有 AI agent 或工具的 `Co-authored-by` trailer、许可证头（SkyWalking Eyes）、工作流（actionlint）、`shared/scripts` 里的 shell 脚本（ShellCheck，用钉住的发行版：`shellcheck -S warning shared/scripts/*.sh`）、vfxtool（针对 Linux 与 Windows 的 golangci-lint、`gofmt`、`go vet`、`go test`；它里面驱动 Chrome 的测试在没有 Chrome 时失败，因为那里设了 `VFOX_PLUS_REQUIRE_CHROME=1`，在没有 Chrome 的个人电脑上则跳过）、文档语言与链接（`vfxtool docs-check`）、Markdown（markdownlint）、共享 JSON、无二进制文件，以及对本仓库一个插件运行[插件仓库调用的工作流](profiles.md) |
| [`memory.yml`](../../../.github/workflows/memory.yml) | `mygo` 或 `phone` 工作流结束、Pull Request | 在 Pull Request 下评论应用内存及与 `main` 的差异（见[内存评论](memory.md#pull-request-中的内存)） |
| [`mygo.yml`](../../../.github/workflows/mygo.yml) | `mygo/`、`shared/`、`snap/`、`.github/actions/`、`.github/census-matrix.json`，以及每天夜里 | 格式化与 lint（golangci-lint，含端到端构建标签）和网页界面在一个任务里，单元测试在另一个任务里——有协程的地方带竞态检测，没有的地方不带（`shared/scripts/test-mygo.sh`）——与覆盖率门禁、Go 模块许可证、驱动构建好的应用的端到端场景（夹具与真实 vfox）、真实 vfox 在[开发容器、WSL 发行版与 SSH 主机](environments.md#测试)中的集成测试，以及 Windows 的 SSH 客户端的登录、从已安装的 Windows 包里安装 vfox，以及在 Linux 与 Windows 的运行器上安装 GitHub 上最新的 vfox 并找出其他工具装的 SDK、在 Linux 与 Windows 上用真实 vfox 执行[各 Shell 的激活](vfox-cli-contract.md#激活-shell)与[健康检查](vfox-cli-contract.md#健康别名与链接版本)、构建并对着应用运行的网关 Docker 镜像（另在一台 ARM 机器上构建）、在无头 Chrome 里对着应用与网关驱动的网页界面（它的流程，以及它各页面的普查，见[审查界面](#审查界面)）、内存测量、Windows 上对着假 vfox 运行的应用及其托盘图标（GNOME 上的托盘图标也测）、取桌面应用各屏幕的普查：Linux 上每次运行都取；Windows（Server 2025 与 2022，以及 ARM 版 11）上，推送到 `main`、每天夜里的运行和手动触发时才取全套，而改了屏幕绘制内容的 Pull Request 在 Linux 与 Windows 上取缩减的一套，其他 Pull Request 除 Linux 外都不取（[审查界面](#审查界面)）、发布构建与冒烟测试、amd64 的 `.deb` 与 `.tar.gz`（lintian 校验并装入干净 Ubuntu 容器），由这个 `.deb` 打包的 core26 classic snap（装好并启动），arm64 的 `.deb` 与 `.tar.gz`（lintian 校验，并核对程序的机器类型；没有 arm64 机器装它们），以及 Windows 11 未签名 `.msix` 和 `.msixbundle`（x64 与 arm64，Linux 上 `vfxtool validate-msix` 校验，并在 `vfxtool sign-msix` 的测试里由真正的 osslsigncode 在 Linux 上签名，Windows Server 2025（x64）与 ARM 版 Windows 11（arm64）上校验并安装/卸载） |
| [`sandboxes.yml`](../../../.github/workflows/sandboxes.yml) | `mygo/sandbox/`、`mygo/versions.env`、`shared/sandbox/`、`shared/scripts/test-mygo.sh`、`shared/tooling/` | 构建 Docker 沙箱并在其中分别跑各部分（`vfxtool sandbox check`、`e2e`、`package` 与普查的四组），每部分一个任务 |
| [`phone.yml`](../../../.github/workflows/phone.yml) | `mygo/`、`shared/`、`.github/actions/` | 为 x86_64 模拟器构建[手机端应用](#手机端应用)的 APK 与 AAB（用 debug 密钥签名），并在模拟器上对着假 vfox 驱动它：经深链与桌面应用配对，逐个访问四个标签页，检查从备份恢复的应用会要求重新配对，冷启动测五次取中位数、配对后测一次（见[手机端应用](memory.md#手机端应用)）；再在第二台模拟器上（它的后置相机拍的是电脑的配对码）让应用读码并配对，预演、预览、应用并撤销一个计划，在命令面板里用英文与中文各搜一次（见[持续集成](packaging-android.md#持续集成)）；手动触发时再拍它的指南用的图，对着装满官方插件的机器（[截图](#截图)）。Windows 运行器上的一个任务演练发布用的 APK 的签名（见[签名状态](packaging-android.md#签名状态)） |
| [`devcontainer.yml`](../../../.github/workflows/devcontainer.yml) | `.devcontainer/`、`.github/devcontainer-cli/`、`mygo/versions.env`、`mygo/phone/versions.env`、`shared/scripts/android-build.sh`、`shared/scripts/maven-central-mirror.gradle` | 构建[开发容器](environment.md#开发容器)，像编辑器那样启动并使用它：对照固定版本的工具、lint、虚拟显示里的端到端场景、手机端应用的构建，以及用到 Docker 的检查 |
| [`settings.yml`](../../../.github/workflows/settings.yml) | 每周一，以及手动 | GitHub 上发布所依赖的仓库设置，对照[仓库的设置](repository-settings.md)检查（`vfxtool check-settings`） |
| [`release.yml`](../../../.github/workflows/release.yml) | 在 `main` 上手动，或 `v*` 标签；改动发布所用之物的 Pull Request 用它做演练（见[发布](#发布)） | 设定版本并提交到 `main`，打 `v<版本>` 标签，打包（含 Linux arm64 与手机端 APK）并发布 GitHub release，自更新检查读取的就是它 |

Dependabot 负责更新 Go 模块、npm 包、GitHub Actions、各 Dockerfile 的镜像和开发容器的 feature；action 按提交 SHA 锁定，工作流以镜像形式运行的工具（markdownlint、SkyWalking Eyes）按摘要（digest）锁定。各 Dockerfile 的镜像按标签与摘要指定：它们的基础镜像，以及网关、沙箱与开发容器从中取 Go 和 golangci-lint 的官方镜像；一个 Pull Request 在所有含该镜像的 Dockerfile 里一起升级它，vfxtool 有一个测试让 Go 等于 `mygo/go.mod` 的 `go` 行，让 golangci-lint 等于 `lint` 任务安装的、`mygo/versions.env` 的 `GOLANGCI_LINT_VERSION`。npm 包指网页界面的包，以及开发容器 CLI：[`devcontainer.yml`](../../../.github/workflows/devcontainer.yml) 用 `npm ci` 按 [`.github/devcontainer-cli`](../../../.github/devcontainer-cli/package.json) 的锁文件安装它。Dependabot 读不到的东西钉在 [`mygo/versions.env`](../../../mygo/versions.env) 与 [`mygo/phone/versions.env`](../../../mygo/phone/versions.env) 里，由人手动升级：工具按版本与下载文件的校验和，Snapcraft 按它在 Snap Store 里的修订号（revision），同一个修订号永远是同一个构建。工作流用 `gh release download` 经 GitHub 的 API 下载发布文件，再对照这些校验和检查（`sha256sum --check`）；Dockerfile 用 `ADD --checksum` 下载它们。Go 的版本就是 `mygo/go.mod` 的 `go` 行要求的那个，别处不再钉住它：CI 的每个任务都从某个 `go.mod` 安装 Go（`actions/setup-go` 的 `go-version-file`），vfxtool 有一个测试让 `shared/tooling/go.mod` 的 `go` 行与各 Dockerfile 的 Go 镜像都等于它，只改其中一处就会失败。以这一行为准，是因为升级版本的两方都读它——Dependabot（随模块一起升级）与 `setup-go`；而 `mygo/versions.env` 里的版本只是一份只能由人手动升级的副本。仓库的检出不保留令牌（`persist-credentials: false`），这样作业之后运行的代码读不到 `.git/config` 里的令牌；只有发布里负责推送的那个任务保留它（vfxtool 有一个测试检查每一个检出）。

代码扫描用的是 CodeQL 的默认设置，仓库里没有它的工作流文件：每次推送到 `main`、每个 Pull Request 和每周一次，它分析 `actions`、`go` 与
`javascript-typescript`。发现一门它还没有分析的语言时，它会先开一次只做验证的运行（那次运行的工作流里写着 `VALIDATION RUN ONLY`），
验证成功就把这门语言收进来，失败就丢掉。

工作流用
[`install-linux-packages`](../../../.github/actions/install-linux-packages/action.yml) 安装
Ubuntu 包：下载的压缩包按包列表和周做缓存，每次 8 个文件并行下载，断点续传，
慢镜像、或发来的字节比文件还多的镜像自动切换（一发现超出文件末尾的第一个字节就断开，
并删除它发来的部分），15 分钟内完成。部分 runners 的 Ubuntu 镜像有时很慢：
2026-10-23 某次连接只有 40 KB/s，而别的连接几秒下载 90 MB。apt 不校验已在目录中的
压缩包，所以 action 按哈希逐个校验。失败的运行会保存已下载部分，下次继续。结果会被发布的
任务传 `cache: false`，这时 action 既不还原也不保存：还原缓存里的一个条目，会把它里面的一切
按它自己写明的路径解出来，压缩包的哈希管不到这些。

仓库里另有两个 action，装着许多任务都要运行的步骤。
[`build-vfxtool`](../../../.github/actions/build-vfxtool/action.yml) 用任务安装的 Go 把 vfxtool 构建到
`$RUNNER_TEMP/vfxtool`；[`prepare-assets`](../../../.github/actions/prepare-assets/action.yml) 先构建它，
再运行 `vfxtool prepare --root mygo`，图标的 npm 包按 `shared/icons.json`（它钉住包的版本与校验和）
放在缓存里。让沙箱的任务与 CI 的任务保持一致的测试（`TestTheTasksRunWhatTheJobsOfCIRun`）把这些
action 的步骤当作使用它们的任务自己的步骤来读。

手机端应用的构建（`phone.yml`、`devcontainer.yml` 与 `release.yml` 里）从 Google 的 Maven Central
镜像 `https://maven-central.storage-download.googleapis.com/maven2/` 读取 Maven Central，它提供的文件
与 Maven Central 上的完全相同：Maven Central 因为 GitHub 运行器的流量，有意对它们回答
`429 Too Many Requests`，2026-12-07 一次发布演练因此连续失败了三次。工作流在
`VFOX_PLUS_MAVEN_MIRROR` 里指明这个镜像（开发容器的任务把它交给容器），
[`shared/scripts/android-build.sh`](../../../shared/scripts/android-build.sh) 于是在构建期间把初始化脚本
[`maven-central-mirror.gradle`](../../../shared/scripts/maven-central-mirror.gradle) 放进 Gradle 用户目录
（见手机端应用的[持续集成](packaging-android.md#持续集成)）。没有这个变量时（比如在你的机器上），
它什么也不放，Gradle 直接读 Maven Central。

重建应用的 Pull Request 会收到一条内存评论及与 `main` 的差异，新提交会替换它
而不是追加。超过 CI 噪声的变化会加粗；小数字先读
[Pull Request 中的内存](memory.md#pull-request-中的内存)再下结论。

## 发布

一次发布就是手动运行一次 Release 工作流：

1. Actions、Release、Run workflow。分支保持为 `main`，任务会拒绝其他分支。输入不带 `v` 的版本号，例如 `1.0.0`。
2. 任务在改动任何东西之前先检查请求：版本须是 `major.minor.patch` 的形式，其中次版本号与补丁号小于 100（它们组成手机端的 `versionCode`，见[版本与更新](packaging-android.md#版本与更新)），比最新的标签新，且还没有对应的标签。签名用的四个仓库变量必须已设置（见[发布的签名](packaging-windows.md#发布的签名)）；`release` 环境的 secret 只有负责签名的任务读得到，由它先检查。发布只做 `go vet` 和冒烟测试，不跑测试，所以发布所用提交的 [`mygo`](#持续集成)、`phone` 与 `repository` 运行必须已通过（`vfxtool check-ci mygo.yml phone.yml repository.yml`）：`repository` 跑 vfxtool 的测试，其中包括制作发布的那些代码的测试。只有本仓库向 `main` 推送触发的运行才算数：Pull Request（包括来自某个 fork 的 `main` 分支的）与手动发起的运行都不算。这三个工作流里，手动发起的运行各有自己的并发组，所以它不会取消推送的那次运行（否则门禁会看到那次运行已被取消）。发布所用提交若因为没有改动某工作流关心的内容而没有它的运行，就看最近一个有运行的祖先提交，前提是中间的提交都没有改动这些路径；之前某次发布设置版本的提交会被跳过，因为它不会启动运行（见下）。运行未通过，或某个提交没有任何运行测试过，任务就停止发布，并指出是哪个提交、哪次运行。
3. 构建任务把版本写入 `mygo/VERSION`、`mygo/ui/app.go` 的 `Version` 常量、`mygo/phone/mygo.json` 的 `version`，以及 [metainfo](../../../shared/packaging/linux/dev.vfox.VfoxPlus.metainfo.xml) 的 `<releases>` 列表，并以发起运行的人的名义提交。它构建 [`mygo.yml`](#持续集成) 里那些打包的产物（amd64 与 arm64），Windows 的 `.msix` 包以其证书的发布者构建，手机端的 APK 用 debug 密钥构建（发布时由下一步替换），外加 `snap/snapcraft.yaml` 的 classic snap。它不推送任何东西。
4. `sign-windows` 任务等待批准，然后用 Artifact Signing 给 Windows 包签名，并安装 bundle 来检查（见[发布的签名](packaging-windows.md#发布的签名)），再用发布密钥签名 APK（见[签名状态](packaging-android.md#签名状态)）。它运行的 `vfxtool` 由它自己从本次运行的提交构建：构建任务运行过不是我们写的代码（mygo CLI、Gradle、以 root 运行的 snapcraft），所以持有发布身份的任务里不运行构建任务做出的任何程序。构建任务做出的包会原样被签名：签名说明的是，这些包是这个工作流做出来的。本任务与发布任务都不从 Actions 缓存里还原任何东西：构建任务能写这个缓存，而还原出来的条目会按它自己写明的路径解包，覆盖任何文件。所以 `setup-go` 与签名 action 都关闭缓存运行，vfxtool 的一个测试对每个持有凭据的任务都这样要求。发布时的构建任务同样不从缓存里还原：它做出的包会原样被签名，而在 `main` 上运行的任何任务都能写它会读到的条目。所以它的 `setup-go` 与 `install-linux-packages` 只在 Pull Request 的演练（见下）里使用缓存，演练不签名也不发布；vfxtool 的一个测试要求这个任务如此。
5. 发布任务检查发布的文件，并给 Linux 的包做构建证明。构建任务做的版本提交，只有恰好是发布任务自己推导出的那个提交时才会被采用：`vfxtool check-version-commit` 只接受这样的提交：它唯一的父提交是本次运行的提交，提交信息是 `Release v<版本>`，树是本次运行提交的树加上携带版本的四个文件（内容是 `vfxtool set-version` 写出的，连文件模式也一致），别无其他，因为构建任务是用构件把提交交过来的，`main` 没有保护，而这个任务要往它上面推送。（提交的作者与时间由构建任务决定：发布列表里那一条的日期由构建任务在启动当天写下，是检查唯一从提交里取的东西。发布列表里若已经有人为该版本手写了条目，不论属性按什么顺序写，都不会再添加一条，这时检查什么也不从提交里取。）没有设置版本的运行没有提交，它的文件必须已经写明该版本。只有这之后，它才把提交推到 `main`、打 `v<版本>` 标签，并以 `--generate-notes` 发布 GitHub release。release 含 Linux 的 `.deb` 与 `.tar.gz`（amd64 与 arm64）、APK、snap（amd64），以及每个架构已签名的 `.msix` 与已签名的 `.msixbundle`。自更新检查只读与这份应用的安装方式相符的 `.deb`、`.snap` 或 `.tar.gz`（见[自身更新](architecture.md#自身更新)），以及 `.msix` 或 `.msixbundle`；其余供手动使用。

APK 用发布密钥签名，每个 release 都是同一把（见[签名状态](packaging-android.md#签名状态)），所以新版本直接装在旧版本上；任务没有这把密钥就拒绝运行。发布的 secret 与 Windows 签名的身份都在 `release` 环境里。运行要在 `sign-windows` 签名 Windows 包与 APK 之前，等 `@version-fox/vfox-maintainers` 或 `@version-fox/vfox-committers` 的成员批准一次；发布紧接着进行，不再等第二次。谁来批准、发起运行的人可以批准它（唯一的维护者发起并批准每次发布）、管理员可以不经批准就让它继续，都是 GitHub 上这个环境的设置。[仓库的设置](repository-settings.md)记录了它们，以及 `main` 没有规则集、也没有保护，所以没有什么会拒绝版本提交的推送；[`settings.yml`](../../../.github/workflows/settings.yml) 每周检查它们，只要有一项与文档不符或会让发布失败，就失败。

勾选 `dry-run` 则构建、签名并安装全部东西，但不给 Linux 的包做构建证明，也不推送、不打标签、不发布：构建证明是公开且永久保留的，会为任何发布都不包含的包作保。签名或 secret 有改动时，先这样运行一次。在那之前，APK 的签名每次有改动都已由 [`phone.yml`](../../../.github/workflows/phone.yml) 的 `signing` 任务用发布的脚本和任务自己生成的密钥演练过：dry run 多出来的，是只有发布才有的部分，即它的 secret、Azure 的步骤与批准（见[签名状态](packaging-android.md#签名状态)）。

改动了发布所用之物的 Pull Request 会演练一次发布，且不用任何 secret。所用之物指：工作流本身、vfxtool 里发布的代码、制作包的工具、打包，以及手机端应用的构建，连同它固定的版本和它编译的 Go 模块（[`release.yml`](../../../.github/workflows/release.yml) 中 `pull_request` 的路径）。构建任务照发布时那样运行，构建手机端应用的每个 ABI，用固定修订版的 Snapcraft；版本取最新版本之后的那个（由 `vfxtool check-version` 给出，`set-version` 写入并做版本提交），Windows 包的发布者用一个演练自己的值代替证书的主题。它跳过 `check-ci` 的门禁与签名变量的检查，并在最后检查发布任务推送之前检查的东西：版本提交（`check-version-commit`）与发布的文件（`check-assets`），由未签名的包代替已签名的包。`sign-windows` 与 `publish` 不运行；运行的那个任务不指定环境，除本次运行的令牌外不读任何 secret，也没有写权限，vfxtool 的一个测试保证工作流如此。演练做不到的，是只有发布才有的部分：批准、Azure 登录、签名、构建证明与推送。

版本提交不会在 `main` 上启动 CI 运行：工作流自己的令牌推送的提交，GitHub 不会启动任何工作流。所以那个提交上不跑测试：下一次发布以它之前提交的运行为准，`check-ci` 认得它的提交信息与改动的文件，会跳过它。

推送 `v*` 标签会跑同样的几个任务，但不设置版本：标签指向的提交必须已经写明该版本，否则任务拒绝。

任务在推送之前失败，GitHub 上什么都没有改变：修好原因后重新运行。若在推送之后失败，版本提交可能已经在 `main` 上；下一次运行会发现文件已写明版本，不会再提交一次。删除失败运行留下的东西：标签（`git push origin --delete v<版本>`），若已发布了 release 再删除它（`gh release delete v<版本>`），然后重新运行。

## 文档语言

全部文档放在 `docs/` 下，先按语言、再按受众分类，英文为准、简体中文译文同一
Pull Request 提交。中文逐节对照，代码块、命令行、文件路径及
[i18n.md](i18n.md) 术语表保持不变。

| 英文（canonical） | 简体中文 |
| --- | --- |
| `docs/en/user/*.md` | `docs/zh-CN/user/*.md`（同名） |
| `docs/en/dev/*.md` | `docs/zh-CN/dev/*.md`（同名） |

用户指南（`user/`）给运行 vfox-plus 的人看：安装、使用桌面应用、浏览器与
手机端应用，绝不涉及源码构建、仓库布局、vfox CLI 契约等开发者话题。
开发者规约（`dev/`）给贡献者看：架构、契约、界面与设计规约、打包与工具链。

仓库根与源码目录只保留薄入口
（`README.md` 与 `CONTRIBUTING.md`、`mygo/README.md`，以及 `shared/` 和它各个文件夹的 `README.md`），由它们链入 `docs/`，
实质内容都在 `docs/` 里。给编程 agent 的说明 `AGENTS.md` 是唯一没有对照版本的 Markdown 文件，
`vfxtool docs-check` 也不要求它有。

每个文档顶部互链（英文用 `[简体中文](…)`，中文用 `[English](…)`），
`vfxtool docs-check` 校验映射；仓库工作流在缺对照时失败。新增文档同样成对添加。

`vfxtool docs-check` 还检查每个 Markdown 文档的链接：相对链接、图片以及 HTML 的 `href` 与 `src`
（双引号、单引号或不加引号）必须指向仓库里的文件或目录；指向 Markdown 文档的链接，其锚点必须是
GitHub 为该文档生成的锚点，来自它的标题（`## 在 Windows 11 安装` 的锚点是 `#在-windows-11-安装`）
或其中 HTML 的 `id`。路径越出仓库的链接是错误：GitHub 把它按 `/OWNER/REPO/blob/BRANCH/` 解析，那里没有仓库的
任何文件，例如 `README.md` 里的 `../docs/x.md` 指向一个不存在的页面。例外是仓库会链接的 GitHub 的两个页面：
从根目录起的 `../../releases` 与 `../../issues`，以及它们之下的一切（`../../issues/123`），
GitHub 按仓库的网址解析它们；在 `docs/en/dev` 里它们是 `../../../../../releases` 与 `../../../../../issues`。
`https://` 之类的网址链接不会访问。

## Markdown

CI 用 [markdownlint](https://github.com/DavidAnson/markdownlint) 检查每个文档，配置在
[`.markdownlint.yaml`](../../../.markdownlint.yaml)。推送前用 CI 的同一个镜像（按 digest 固定）检查：

```sh
docker run --rm --volume "$PWD:/workdir" \
  ghcr.io/igorshubovych/markdownlint-cli:v0.50.1@sha256:a5c590cf2782823187f45dc49c40c0e51c7343133b0a3a49b293767e58f88767 \
  --ignore-path .gitignore "**/*.md"
```

最要紧的两个习惯：

- **URL 写在尖括号里**，`<https://vfox.dev/>`，或作链接目标 `[vfox](https://vfox.dev/)`。
  GitHub 把裸 URL 一直识别到下一个空白，所以它后面的 `)`，以及中文里的全角 `）`、`，`、`。`，
  都会算进地址，预览里就是错误的 URL。
- **每个链接都用 `]` 闭合**：`[文字](目标)`。`[文字(目标)` 不是链接，会原样显示；
  `vfxtool docs-check` 对它报错。

表格单元格里的 `|` 哪怕在代码里也会结束单元格，要写成 `\|`。

## 常见改动

### 文本

在 [`shared/i18n/app_en.arb`](../../../shared/i18n/app_en.arb) 中添加或修改消息
（含 `description` 与占位符元数据），再译到
[`app_zh.arb`](../../../shared/i18n/app_zh.arb)。见
[i18n.md](i18n.md) 及术语表。桌面应用与手机端应用都读取它们，读的是 `vfxtool prepare --root mygo`
在 `mygo/assets` 中生成的副本：测试之前再运行一次，因为测试读取的是副本，副本与仓库里的文件不同时测试会失败。

### 图标

在 [`shared/icons.json`](../../../shared/icons.json) 中按含义添加 Material Symbol，符号名同
<https://fonts.google.com/icons>（`history`、`folder_open`），其余不用加：构建时 `vfxtool prepare`
从锁定的 npm 包切出 SVG；包里没有的符号会失败并列出这些图标。

手机端应用用同一个包里的符号，经同样内嵌的图标使用它们，所以不需要为它另外添加任何东西。它的启动器图标另有来源：
由 `vfxtool appicon mygo/phone/resources` 写出 `icon.png` 与 `icon-foreground.png`，由 [`mygo/phone/mygo.json`](../../../mygo/phone/mygo.json) 指定（见[应用图标](design-system.md#应用图标)）。

要换新版本的包，改该文件 `source` 里的 `version` 与 `sha512`。注册表给的校验和是 base64，文件里要十六进制：

```sh
version=1.2.98
curl -fsS "https://registry.npmjs.org/@iconify-json%2fmaterial-symbols/$version" |
  grep -o '"integrity":"sha512-[^"]*"' | cut -d- -f2 | tr -d '"' | base64 -d | od -An -v -tx1 | tr -d ' \n'
```

### 网页界面

网页界面是 TypeScript 加 Vite，源码在 [`mygo/web`](../../../mygo/web)。
构建把它打成 `mygo/gateway/webapp.html` 这单个文件供网关嵌入：改源码，在那里跑
`npm run build`，页面与源码一起提交。`npm test` 跑页面的单元测试；`npm run dev`
对着运行中的应用以热重载供页面（见[Node 与网页界面](environment.md#node-与网页界面)）。
`mygo/gateway` 的 Go 测试继续守构建产物的契约：设计 token 与弹簧（主题动了它们会失败），
以及 favicon 占位符。页面的文案放在它自己的 i18n catalog（`mygo/web/src/i18n-*`），按语言做类型检查，
不在 `shared/i18n` 里；测试守着它与桌面端共用的那些词保持一致（[i18n](i18n.md#目录的使用)）。需要检出里未必有的东西（`vfxtool prepare` 切出的图标，
或 Unix 的 shell）的测试，在你的机器上跳过，在设了 `CI` 的地方失败（`mygo/web/src/needing.ts`）：跳过是什么也没检查的绿色运行。

### vfox 输出

vfox 变化时用 `vfxtool capture` 重抓夹具，按
[`fixtures` 夹具](fixtures.md) 更新，并在
[vfox-cli-contract.md](vfox-cli-contract.md) 中记录。

### 图表

图表用 [Mermaid](https://mermaid.js.org/) 画在 `mermaid` 围栏代码块里，GitHub 会渲染
它；不要用字符画，也不要提交图片。[架构](architecture.md)、
[夹具](fixtures.md)与[远端协议](remote-protocol.md#任务)里的图定下了风格：复制其中
一个的 front matter（带主题），这样每张图在 GitHub 的浅色与深色主题下都一致；再给
图写 `accTitle` 与 `accDescr`，供读屏软件使用。

颜色代表角色：靛蓝（`#E4E0FF`）界面与等待，橙色（`#FFE9D0`）状态、资源与运行中，
青绿（`#D9F2EA`）核心与成功，红色（`#FFDAD6`）失败，灰色（`#ECEBF3`）自动化与已取消，
墨色（`#17123F`）应用之外的东西。长标签自己用 `<br/>` 断行（`wrappingWidth` 只限定
最宽的一行），占位符的尖括号写成 `#lt;版本#gt;`，要让子图里的节点排成一行，就用
`~~~` 把它们串起来。提交前用 Mermaid 11 和 12（[在线编辑器](https://mermaid.live)
或 `mmdc`）看一眼结果：GitHub 遇到解析不了的图，显示的是错误而不是图。

### 截图

文档图片不提交：托管在 [freeimage.host](https://freeimage.host)（免账号的免费图床，用它给所有人公开的匿名 key 上传）后
引用。

**桌面应用。** `vfxtool sandbox screenshots` 可复现地把图渲染到
`dist/sandbox/mygo/screenshots/`，画出 Ubuntu 26.04 里窗口的样子：在
[`gnome.Dockerfile`](../../../shared/sandbox/gnome.Dockerfile) 的容器里跑一个没有屏幕的 GNOME Shell 50，
带 Ubuntu 会话的设置（软件包 `ubuntu-settings`）与 Yaru 主题，GTK 4 和在 Ubuntu 上一样经会话的设置门户取得它们。
在 Wayland 上，窗口有 GTK 画的标题栏，
栏里是 Ubuntu 放进去的按钮（最小化、最大化与关闭：`button-layout` 是 `:minimize,maximize,close`），
还有阴影，背景是 Ubuntu 的默认壁纸。深色主题的图在桌面处于深色样式时拍（GTK 主题 `Yaru-dark`，配色方案
`prefer-dark`），所以标题栏是深色的，壁纸也是。窗口开着时样式一变，GTK 4 就不带任何主题地画窗口，所以图在两个会话里拍：
一个以浅色样式启动，一个以深色样式启动，两者跑同样的场景，各自只拍自己样式的图，其余的留给另一个。

端到端构建与静态的 `vfxtool` 在沙箱镜像里构建（任务 `screenshots-build`）。没有网络的 Shell 容器先用图所需的显示器与设置运行
`vfxtool gnome-session`（见
[`shared/tooling/internal/screenshots/capture.go`](../../../shared/tooling/internal/screenshots/capture.go) 里的
`SessionArguments`），再在这个会话里运行 `vfxtool screenshots`。它对着假 vfox 把端到端构建启动十三遍，经 mygo 的自动化插件
把它带到每个页面，页面沉降后向 Shell 问窗口在哪里（Wayland 上的客户端不知道自己的位置），再请它拍下这一块屏幕
（`org.gnome.Shell.Screenshot`，Shell 在不安全模式下提供）。会话经过设置，图里除了窗口什么都没有：没有通知横幅、没有动画、
屏幕不熄灭，窗口按要求的大小打开而不被最大化。没有这些设置的会话里，`vfxtool screenshots` 会拒绝运行，所以请用
`vfxtool sandbox screenshots`。

CI 不拍这些图，而各场景要等页面上写着的东西：通知列表、下载的百分比（`automation.Tree.Downloading` 读窗口说它的三种方式：版本行里的
*Downloading 45%*、传送带上的 *Download 45%*、任务列表里的 *Running · 45%*）、场景要按的文字。这些用词或页面顺序一变，就可能
让某个场景停住，或让页面停在一次按键把它移到的地方：改动之后，运行一次 `vfxtool sandbox screenshots`（约五分钟），看一看总览的图。
任务列表改了用词时，传送带的场景就这样在 30 秒时结束；中文总览图也曾被拍成滚动过的样子。

图里是一台装着 vfox 全部官方插件、每个插件有多个版本的机器（`VFOX_PLUS_FAKE_INVENTORY=official`，见
[假 vfox](fixtures.md#假-vfox)），以及五个项目：`polyglot-monorepo` 的 `.vfox.toml` 要求全部二十个插件、缺四个版本，
`payments-api`、`mobile-app`、`ml-research` 与 `legacy-services` 用到几个已安装的插件。这台机器的列表很长，所以除了
插件仓库与设置那次运行和窄布局的运行，这些图的窗口是 1280×1120 dp（应用打开时是 1280×820 dp）。Shell 的显示器是
1440×1300 px，能完整显示最高的窗口：连同 37 px 的标题栏，上方是 32 px 的面板。每张图是窗口连同它的标题栏与阴影，四周各加
48 px 壁纸：高窗口的图是 1376×1253 px，应用打开时那种窗口的图是 1376×953。显示器在窗口四周留不出这圈边距时，运行会失败，
而不是把图截短。这台机器还有其他工具安装的 SDK（`VFOX_PLUS_E2E_MACHINE=1`），应用按 SDK 列出它们。

| 运行 | 拍什么 |
| --- | --- |
| 工具链 | 工具链与可下载的 Node.js 版本、带导航标签的总览，以及深色主题下 Java 与 Node.js 的版本：`toolchain`、`download`、`dark-expanded`、`dark-toolchain`、`dark-download` |
| 插件仓库与设置，用应用打开时的窗口 | `plugins`、`dialog`、`settings`，以及简体中文设置 `zh-settings` |
| `VFOX_PLUS_FAKE_DELAY=20` | 安装中 `installing`、后面还有任务排队时总览的传送带 `conveyor`，以及任务列表 `tasks` |
| 项目 | 项目页，以及停在页首的总览（带页面标题与“待处理”，双主题、双语言）：`projects`、`overview`、`dark-overview`、`zh-overview`、`zh-projects` |
| `VFOX_PLUS_E2E_SHELLS=windows` | 带全部健康检查结果的总览 `system-overview`、有改动版本的详情 `finding-drift`、本机上不由 vfox 管理的 SDK `system`，展开了 Windows PowerShell 的 Windows 终端 `terminals`，以及展开的电脑上缺少的终端 `terminals-more` |
| `VFOX_PLUS_E2E_ENVIRONMENTS` | 电脑之外的两个 WSL 发行版、一个开发容器，以及设置里的一台 SSH 主机：某个发行版的总览 `environment`，全部环境的列表 `environments` |
| 没有 vfox 的电脑，发布信息由截图程序提供 | 说明此事并提供安装的页面 `vfox-missing`，以及安装会做什么（英文与简体中文）：`install-vfox`、`zh-install-vfox`，以及英文版里展开需要管理员的方式的 `install-vfox-more`；展开**高级**的是 `install-vfox-advanced` 与 `zh-install-vfox-advanced`，在它的字段里填了版本的是 `install-vfox-chosen` |
| 配置档案 | vfox-plus 为它认识的插件（Java、Flutter、Node.js）提供的功能：`java-installed`、`java-available`、`java-choose`、`java-temurin`、`java-install-name`、`java-all`、`flutter-available`、`options`、`options-mirror`、`zh-options`、`zh-java-available`、`options-aliases`、`alias-set`、`link-manual` |
| Python | Python 的选项与 GraalPy 构建的筛选：`python-options`、`python-install-method` 与 `python-graalpy-community`，深色主题下为 `dark-python-options` |
| `VFOX_PLUS_E2E_WINDOW=540x960` | 窄布局（窗口窄于 600 dp，且与壁纸正中的图案一样宽，否则更窄的窗口两侧会露出它）：滚动到“在用版本”的总览与一个插件的页面 `compact-overview`、`compact-detail` |
| 同上，看 Java | 窄布局下 Java 的发行版：`compact-java` |
| `VFOX_PLUS_E2E_ADDRESSES=192.168.1.20`，用假 vfox 的默认机器 | 其他设备的设置，像用户操作那样一步步走：尚未允许时的分区、允许其他设备连接前的询问、随之出现的设置，以及给手机配对的二维码：`web-interface`、`web-allow`、`web-remote`、`web-pair` |
| 同上，先选好语言 | 同样四张的简体中文版：`zh-web-interface`、`zh-web-allow`、`zh-web-remote`、`zh-web-pair` |

端到端构建可以用 `VFOX_PLUS_E2E_ADDRESSES`（逗号分隔的列表）被告知这台电脑的地址，而不是从网卡上读。图里
显示的是 `192.168.1.20`：家用网络常见的那种地址，每次运行都一样，也不属于任何一台机器；没有网络、因而没有
自己地址的沙箱，也就有了一个可以给手机配对的地址。它也可以被告知实际不存在的运行环境：`VFOX_PLUS_E2E_ENVIRONMENTS`
是一个 JSON 数组（见 [`mygo/environments_e2e.go`](../../../mygo/environments_e2e.go)），其中每个环境都在这台电脑上
运行假 vfox，设置里的 SSH 主机也一样；`ssh` 类型的环境可以说明无法连接的原因（`Failure`）。为了让图片不依赖机器上的程序，它在 PATH 上不查找任何用于推荐插件的命令，也不查找安装 vfox 的各种方式所需的程序，只认
`VFOX_PLUS_E2E_COMMANDS` 列出的命令，如 `python3=/usr/bin/python3,go=/usr/local/go/bin/go`
（[`mygo/commands_e2e.go`](../../../mygo/commands_e2e.go)）；它扮演 `VFOX_PLUS_E2E_SHELLS` 指定系统（`linux`、`windows` 或
`linux` 或 `windows`，不设时为本机系统）的 Shell，而不是机器上实际有的（[`mygo/commands_shells_e2e.go`](../../../mygo/commands_shells_e2e.go)）；它不查找其他工具安装的 SDK，只有设置了
`VFOX_PLUS_E2E_MACHINE` 时查找本机操作系统对应的假机器（[`mygo/internal/fakemachine`](../../../mygo/internal/fakemachine/fakemachine.go)，
见 [`mygo/installs_e2e.go`](../../../mygo/installs_e2e.go)）；安装 vfox 时从 `VFOX_PLUS_E2E_VFOX_RELEASES` 给出的地址读取发布信息，未设置时
不读取任何地方（[`mygo/releases_e2e.go`](../../../mygo/releases_e2e.go)）。装满官方插件的机器也有自带的 SDK，插件能找到它们，
`vfox doctor` 对它们有检查项。图里的假 vfox 与项目文件夹放在临时目录下的 `vfox-plus-demo` 里，所以每次运行图里显示的路径都一样；
这个文件夹已经存在时，命令拒绝启动；运行结束时（被 Ctrl-C 或 SIGTERM 中断时也一样）删除它。

`vfxtool e2e-run` 的场景用的是同一个构建，它们要看到并回答应用在窗口之外做的事，而窗口里的元素不显示这些。
端到端构建为每一件事设了一个变量，其他构建里它们都不起任何作用：`VFOX_PLUS_E2E_CLIPBOARD` 指定一个文件，
应用每次复制都把剪贴板读回来的内容写进去（运行器上没有读桌面剪贴板的程序）；`VFOX_PLUS_E2E_CHOOSER`
指定一个目录，应用在要打开桌面的文件选择器的地方（那是另一个窗口，没有工具能回答它）改为在这个目录里发问：把选择器的选项
（标题、起始位置、是保存文件还是选文件夹、过滤器）写进 `question.json`，然后等一个叫 `answer` 的文件，里面是用户选的路径，
空文件表示用户关掉了选择器，拿到答案后把两个文件都删掉；`VFOX_PLUS_E2E_UPDATE_API` 指定它去问最新版本的地址，该地址像 GitHub
的 API 那样应答，而其他构建问的是 GitHub（窗口用 [`mygo/ui/e2e.go`](../../../mygo/ui/e2e.go) 与
[`mygo/ui/update_e2e.go`](../../../mygo/ui/update_e2e.go)，应用提供的网页界面用
[`mygo/updates_e2e.go`](../../../mygo/updates_e2e.go)，`vfxtool web-check` 给它一个 GitHub 替身，它也不保留替身的回答，所以每个流程得到的都是替身此刻提供的）。应用在这台电脑上启动的程序同样是 `vfxtool` 的副本：以
`vfxtool` 之外的任何名字运行，且 `VFOX_PLUS_FAKE_LAUNCH_LOG` 指定了文件时，它把自己被启动时用的名字、参数和所在文件夹作为
一行 JSON 追加到该文件，然后以 0 结束，场景就是这样看到*在此打开终端*启动的终端（Linux 上应用最先尝试的
`x-terminal-emulator`）和设置里的编辑器的；`VFOX_PLUS_FAKE_LOG` 指定的文件则由[假 vfox](fixtures.md#假-vfox)
为每条被问到的命令追加一行，记着命令与它运行的文件夹；`VFOX_PLUS_FAKE_STATE` 指定的文件里，它记着自己安装、卸载、添加、
移除过什么，`vfox list` 随后就照着说；还记着自己在全局启用和停用过什么，`vfox current` 随后就照着说（撤销计划只拿掉
它看到计划多出来、并且仍是计划所设的东西）。需要这些的场景给 `appsession.Config` 一个 `Stage`
（[`shared/tooling/internal/appsession/stage.go`](../../../shared/tooling/internal/appsession/stage.go)），它在会话的沙箱里
做好替身与文件、设好这些变量，并读出里面记的东西（`s.Calls()`、`s.Launches()`、`s.Clipboard()`、`s.AwaitChooser()`、
`s.Answer(path)` 与 `s.Listed()`，后者是假 vfox 此刻列出的 `vfox list`）；场景失败时的报告会列出它们记的东西。`e2e-run fake` 的 `features` 场景用到它们。

要多拍一张，就在 `shared/tooling/internal/screenshots/screenshots.go` 里该运行的函数
（`toolchainPages`、`settingsPages`、`installing`、`projects`、`findings`、`installingVfox`、`environments`、`profiles`、`pythonPages`、`compactPages`、`compactProfiles` 或 `webInterface`）加一句
`c.shot(s, "名称")`。它之前的步骤像用屏幕阅读器的人一样点击、等待，靠用户看到的名字
（按钮的标签，或组件给它的 key）找控件，所以改了名的按钮会让场景失败，而不是拍出一张错的图。只构建可见范围附近行的列表
（插件列表就是这样）要转动滚轮直到那一行露出来（`choose`）。

README 与[用户指南](../user/index.md)引用 `overview`（简体中文是 `zh-overview`）、`projects`（`zh-projects`）、
`dark-overview`、`environments`、`conveyor`、`toolchain`、`dark-download`、`installing`、`tasks`、`plugins`、`settings`
（`zh-settings`）、`compact-overview`、`compact-detail`、`java-choose`、`java-temurin`、`flutter-available` 与 `options`；
浏览器里的网页界面 `web-wide-overview`，以及手机上的 `webapp-en`、`web-phone-project` 与 `web-phone-java-temurin`
（简体中文是 `webapp-zh`、`web-phone-zh-project` 与 `web-phone-zh-java-temurin`，见下）；还有安卓 App 的
`android-overview`、`android-projects` 与 `android-sdk`。[使用说明](../user/using.md)引用 `environments`、`projects`
（`zh-projects`）、`system`、`java-install-name`、`options-mirror`、`install-vfox` 与 `install-vfox-advanced`，中文版引用
`zh-java-available`、`zh-options`、`zh-install-vfox` 与 `zh-install-vfox-advanced`。
[其他设备指南](../user/remote.md)引用 `web-allow`、`web-remote` 与 `web-pair`（简体中文加前缀 `zh-`），以及手机上的
网页界面：`web-connections-pair` 与 `web-connections`（简体中文是 `web-zh-connections-pair` 与 `web-zh-connections`）。
[安卓 App 指南](../user/android.md)引用 App 的十一张图，[网关指南](../user/gateway.md)引用网关的图（见下）。其余的图
是改界面时用来看的，没有文档引用它们。

**网页界面。** 用应用的端到端构建（在虚拟显示里）与 headless Chrome 渲染，语言为截图固定，区域设置为 `C.UTF-8`
（`export LC_ALL=C.UTF-8`），与 CI 运行 Web 检查时相同：页面最后落到 `system-ui` 与 `monospace`，Chrome 按区域设置的语言向
fontconfig 要这两种字体，所以在中文区域设置下，连英文页面也会用中文字体绘制。`vfxtool webheap`
可以拍 `--tab` 打开的页面（`overview`、`projects`、`toolchain`、`registry`、`tasks`、`settings`），或 `--scene` 演出的场景：
`home`、`map`（滚动到“在用版本”的总览，手机高度的窗口里它排在“待处理”下面）、`project`、`connections`、`connections-pair`、`flutter-chips`、`java-available`、`java-choose`、`java-temurin`、
`java-install-name`、`options`、`options-mirror`、`options-aliases`、`options-legacy`、`settings-languages`、
`alias-set`、`link-manual`、`python-options`、`python-available`，以及在有自带 SDK 的机器上（装满官方插件的机器就是）的 `system`（本机 SDK）、
`finding`（有改动版本的详情）、`terminals`（电脑有 Windows PowerShell 时展开它，否则展开第一个终端）与 `terminals-more`（展开电脑上缺少的终端），以及页面最近新增的面板：`plan-preview`（插件仓库里的一个插件和一个链接版本放进计划，
预演里列出可能挡路的东西）、`palette-plan`（命令面板里找计划）、`backup-preview`（导入一份导出文件会改什么）、
`release-notes`（较新版本的更新说明，需要应用被告知有这样一个版本，见下）与 `group-sheet`（第一个项目分组，它得先存在）
（见 `shared/tooling/internal/webheap/scenes.go`，它的测试会对照
`mygo/gateway/webapp.html` 检查场景点击的元素）。场景的最后一步会等页面不比窗口宽，所以溢出的布局会让截图失败，而不是
拍出一张图。每张图都用自己的应用与 HOME，因为所选发行版保存在应用的
设置里，选了发行版的场景会改变它之后的每一张图。应用允许其他设备（连接卡片与给
手机配对的二维码需要它：`{"webRemote":true}`）；它被告知文档用的地址（见上）；端到端构建没有
命令行可打印链接，所以把配对链接写进 `VFOX_PLUS_E2E_LINK` 指定的文件。页面是网关提供的，所以 `shoot`
也启动网关：它用这个链接，像人在网关页面上那样与应用配对（`--application`）。图在装满官方插件的机器上拍，带它的五个项目（由
`vfxtool demo-projects` 创建），所以假 vfox 的库存是调用时给的变量；连接页不需要项目，拍时不带：

```sh
go -C shared/tooling build -o /tmp/vfxtool ./cmd/vfxtool
/tmp/vfxtool prepare --root mygo && /tmp/vfxtool build --e2e --root mygo /tmp/vfox-plus-e2e
go -C mygo build -o /tmp/vfox-plus-gateway ./cmd/vfox-plus-gateway

# 假 vfox，以及图里项目的文件夹（图里会显示它们的路径）和列出这些项目的设置。
demo=/tmp/vfox-plus-demo
/tmp/vfxtool demo-projects $demo /tmp/demo-settings.json
mkdir -p $demo/bin && cp /tmp/vfxtool $demo/bin/vfox

# shoot 名称 语言 宽,高 [webheap 的其他选项]
# INVENTORY=official shoot ... 让假 vfox 成为装满官方插件的机器，NOPROJECTS=1 是没有项目的机器，
# SHELLS=windows 是带 Windows 终端的机器。
shoot() {
  name=$1 lang=$2 window=$3; shift 3
  home=/tmp/shot-home
  rm -rf $home && mkdir -p $home/run $home/.config/vfox-plus && chmod 700 $home/run
  # demo-projects 写出的设置 {"projects":[...]}，接在其他设置后面。
  projects=$(cat /tmp/demo-settings.json)
  projects=",${projects#\{}"
  [ -n "${NOPROJECTS:-}" ] && projects='}'
  echo '{"webRemote":true,"vfoxExecutable":"'$demo'/bin/vfox"'"$projects" > $home/.config/vfox-plus/settings.json
  (
    export HOME=$home XDG_CONFIG_HOME=$home/.config XDG_RUNTIME_DIR=$home/run PATH=$demo/bin:$PATH NO_COLOR=1 \
      VFOX_PLUS_FIXTURES=$PWD/shared/fixtures/vfox-1.1.1 VFOX_PLUS_E2E_LINK=$home/link.txt \
      VFOX_PLUS_E2E_ADDRESSES=192.168.1.20
    [ -n "${INVENTORY:-}" ] && export VFOX_PLUS_FAKE_INVENTORY=$INVENTORY
    [ "${INVENTORY:-}" = official ] && export VFOX_PLUS_E2E_MACHINE=1
    [ -n "${SHELLS:-}" ] && export VFOX_PLUS_E2E_SHELLS=$SHELLS
    exec setsid xvfb-run -a dbus-run-session -- /tmp/vfox-plus-e2e >$home/app.log 2>&1
  ) &
  app=$!
  for i in $(seq 1 30); do
    LINK="$(grep -o 'http://127\.0\.0\.1:[0-9]*/auth/connect/[0-9a-f]*' $home/link.txt 2>/dev/null | head -1)"
    [ -n "$LINK" ] && break
    sleep 1
  done
  # 网关提供页面：它用自己的 HOME 运行，并打印把浏览器与它配对的链接。
  gw=/tmp/shot-gateway
  rm -rf $gw && mkdir -p $gw/config
  (export HOME=$gw XDG_CONFIG_HOME=$gw/config; exec /tmp/vfox-plus-gateway >$gw/log 2>&1) &
  gateway=$!
  for i in $(seq 1 30); do
    PAIR="$(grep -o 'https://localhost:8080/auth/connect/[A-Za-z0-9_-]*' $gw/log 2>/dev/null | head -1)"
    [ -n "$PAIR" ] && break
    sleep 1
  done
  /tmp/vfxtool webheap --server https://localhost:8080 --pairing "$PAIR" --application "$LINK" \
    --output /tmp/shot.txt --screenshot "$name.png" \
    --lang "$lang" --window "$window" --idle 0 --chrome "$(which google-chrome)" "$@"
  kill $gateway; wait $gateway 2>/dev/null
  kill -- -$app
}
INVENTORY=official shoot webapp-en en 412,915 --scene map
INVENTORY=official shoot webapp-zh zh 412,915 --scene map
INVENTORY=official shoot web-phone-java-temurin en 412,915 --scene java-temurin
INVENTORY=official shoot web-phone-zh-java-temurin zh 412,915 --scene java-temurin
INVENTORY=official shoot web-phone-project en 412,915 --scene project
INVENTORY=official shoot web-phone-zh-project zh 412,915 --scene project
INVENTORY=official shoot web-wide-overview en 1280,1150 --scene home
NOPROJECTS=1 shoot web-connections en 412,915 --scene connections
NOPROJECTS=1 shoot web-connections-pair en 412,915 --scene connections-pair
NOPROJECTS=1 shoot web-zh-connections zh 412,915 --scene connections
NOPROJECTS=1 shoot web-zh-connections-pair zh 412,915 --scene connections-pair
INVENTORY=official shoot web-python-options en 412,915 --scene python-options
INVENTORY=official shoot web-python-available en 412,915 --scene python-available
INVENTORY=official shoot web-zh-python-options zh 412,915 --scene python-options
INVENTORY=official shoot web-zh-python-available zh 412,915 --scene python-available
# 供查看的图，没有指南引用它们。
INVENTORY=official shoot web-system en 1280,800 --scene system
INVENTORY=official shoot web-finding en 1280,800 --scene finding
INVENTORY=official SHELLS=windows shoot web-terminals en 1280,800 --scene terminals
rm -rf $demo /tmp/shot-home /tmp/shot-gateway /tmp/shot.txt /tmp/demo-settings.json
```

（假 vfox 是重放夹具的 `vfxtool` 副本，排在 `PATH` 首位，也是设置里指定的那个，所以页面有内容、每次运行显示的路径一样；
`INVENTORY=official` 让它成为装满官方插件、并有其他工具安装的 SDK 的机器；
`setsid` 让应用成为自己进程组的组长，`kill -- -$app` 把它连同虚拟显示一起结束；
`--lang` 固定界面语言；`--window 412,915` 拍手机竖屏，默认是 CI 测量的 1280×800 桌面窗口，`web-wide-overview` 用更高的窗口，好露出“待处理”下面的地图；
`--idle 0` 跳过堆诊断用的、在打开页面上停 20 秒的等待（堆数字只做本地诊断，不进 CI 报告）；
`--dark` 用深色主题拍；
`--chrome` 接受任何讲 CDP 的 Chrome，不传则工具在 `$CHROME_BIN` 和 `PATH`
上自动找；vfxtool 里驱动 Chrome 的测试找不到时会跳过，除非 `VFOX_PLUS_REQUIRE_CHROME=1` 说明这台机器有 Chrome（CI 的那个任务就是这样），那时它们失败，这样丢了 Chrome 的运行器就不会变成什么也没测的绿色运行。）上传前看一眼图的尺寸
（`file webapp-en.png`）：不是每个 Chrome 都保持这么小的窗口。Chrome for
Testing 156 把 `--window 412,915` 拍成了 500×715 的图，同版本的
`chrome-headless-shell` 恰好是 412×915，尺寸不对时用 `--chrome` 传它。

工具的 Chrome 保留自己的沙箱；只有以 root 身份运行或在容器里时，它用不了沙箱，才不带沙箱运行。`--no-sandbox`
让它在其他不允许 Chrome 使用沙箱的电脑上也不带沙箱运行，比如内核不让它创建沙箱所需命名空间的电脑。它接受网关那张
没有人签名的证书，因此只去本机的网关：`--server` 与 `--pairing` 必须是回环接口上的地址（`localhost`、`127.0.0.1`、
`[::1]`），别的地址在工具启动 Chrome 之前就被拒绝；这个 Chrome 也解析不了别的任何名字与地址。

场景 `install-vfox` 用于没有 vfox 的电脑（设置中的 `vfoxExecutable` 并不存在）：它打开安装 vfox 的对话框。

**网关。** `vfxtool gateway-shots` 拍它各页的图：它做 `vfxtool gateway-check` 做的事（见[实现指南](implementation-mygo.md)），
只是用无头 Chrome 代替人，并把 Chrome 每一步显示的画面留下来。它写出 `gateway-intro`（还没有配对的浏览器）、
`gateway-connect`（浏览器配对链接打开的页面，先询问，再由它的按钮配对浏览器）、
`gateway-home`（浏览器已与网关配对，网关还没有配对任何东西）、`gateway-link`（粘贴了应用的链接）、
`gateway-trust`（要核对的指纹）、`gateway-paired`（网关已与应用配对）、`gateway-another`（折叠“再次配对”表单的那一行，已展开）、
`gateway-forget`（网关忘记它的应用之前的询问）、`gateway-invite`（另一个浏览器的链接）和 `gateway-error`（无法使用的配对链接），每张的高度都恰好是那一页的高度，
另有 `gateway-app`（通过网关看到的应用界面，桌面窗口的大小）。网关的页面一次只用一种语言，所以每页另有一张简体中文的图，名字是在 `gateway-` 之后加 `zh-`
（`gateway-zh-intro` 等，以及中文界面的 `gateway-zh-app`），中文指南用它们。中文页面像人那样选出来：用页面上的按钮（核对指纹的页面和链接页面
由这些按钮所属的表单用中文再显示一遍），或用链接 `?lang=zh`。`--dark` 在深色主题下拍图，像偏好深色的浏览器看到的那样；`--width 360` 拍手机宽度的图；
页面改动之前，要在这四种（浅色与深色，一栏与手机）里都看一遍。
图里显示的是应用的地址，网关真的会连它，所以这台电脑得有这个地址：`unshare -rn` 在自己的网络命名空间里运行命令，
你在里面是 root，里面只有一个回环接口，地址就加到那个接口上，不碰你的网络。电脑没有这个地址时，命令在启动任何东西
之前就会停下并说明。

```sh
go -C mygo build -o /tmp/vfox-plus-gateway ./cmd/vfox-plus-gateway
LC_ALL=C.UTF-8 unshare -rn sh -c 'ip link set lo up && ip addr add 192.168.1.20/32 dev lo &&
  xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool gateway-shots --binary /tmp/vfox-plus-gateway --output /tmp/gateway-shots /tmp/vfox-plus-e2e'
```

（应用的构建就是上面那个；要在仓库根目录运行，命令靠它找假 vfox 的夹具；`--chrome` 和 `webheap` 一样指定 Chrome，
`--no-sandbox` 也和那里一样让它不带沙箱运行。区域设置与网页界面的截图相同，原因也一样。）

**Android。** [手机端 App 指南](../user/android.md)用的图来自手动触发的 [`phone.yml`](../../../.github/workflows/phone.yml) `emulator` 任务（在它的页面点 *Run workflow*，或 `gh workflow run phone.yml --ref BRANCH`）；Pull Request 与推送不拍图：它们曾在第二次运行里对着一台小机器拍图，把应用再走一遍同样的标签页，占了任务 25 分钟里的 12 分钟。任务驱动应用，重新安装、对着它自己的电脑：桌面应用对着假 vfox 的端到端构建，由 [`shared/scripts/phone-desktop.sh`](../../../shared/scripts/phone-desktop.sh) 按拍桌面图的做法启动：独立的家目录，一份名为 `vfox` 的 `vfxtool` 副本排在 `PATH` 最前，设 `VFOX_PLUS_FIXTURES`、`VFOX_PLUS_FAKE_INVENTORY`，以及该机器的项目（`vfxtool demo-projects` 创建它们，并写进该家目录的设置）。`VFOX_PLUS_E2E_ADDRESSES=10.0.2.2` 是模拟器访问运行器用的地址。这次运行对着 `profiles`（装了 Node.js、Java 与 Flutter 的机器，两个项目）测量应用的内存（见[手机端应用](memory.md#手机端应用)），所以无论图里拍什么，内存都对着同一台电脑测量。手动触发时随后拍图，对着 `official`（装满官方插件的机器及其五个项目，也就是桌面图里的那台），所以各标签页里有的与真人看到的一样，并使用单独的模拟器。测内存那次、流程里的计划会话（计划与命令面板）和拍指南用图的模拟器都用 `-gpu lavapipe` 启动，此时应用所用的 OpenGL ES 由 ANGLE 在 SwiftShader 的 Vulkan 上绘制，Vulkan 由 Mesa 的 lavapipe 绘制：用 SwiftShader 自带的 OpenGL ES 渲染器（`-gpu swiftshader_indirect`）时，屏幕上画着 20 个插件的地图，模拟器进程会退出或卡死，12 月 23 日测内存的会话九个里坏了六个（见[模拟器的渲染器](memory.md#模拟器的渲染器)）。只有以图片当作相机画面的相机会话仍用 SwiftShader，相机是用它读出来的。测内存的那次运行、或流程的某个会话若因模拟器坏掉而失败（[`shared/scripts/phone-broken.sh`](../../../shared/scripts/phone-broken.sh)），就换一台新模拟器再跑一次：滚动带地图的概览时，模拟器进程退出过，System UI 也曾连续几分钟不响应；启动后处理器被抢光的模拟器上，安卓曾因 `system_server` 结束而带着所有应用一起重启；还有一台移动网络始终没有起来、WiFi 又时断时续的模拟器，最后没有任何网络能连上电脑。拍指南用图的模拟器运行 AOSP 的系统镜像（`default`），其中没有 Google 应用在首次启动后与这种更慢的绘制争抢处理器，导航方式为手势。绘制仍然很慢，这样的运行可能因系统提示进程无响应而失败：重新触发即可。之前测内存的那次运行即使失败，指南的图仍照常拍。模拟器失败、或流程的某个会话说它的模拟器坏了时，任务会打印运行器的核心转储记录与内核日志里与它有关的内容，加上最近一次核心转储的详情（`coredumpctl info`），并在模拟器写下的崩溃数据库不到 20 MB 时把它放进构件。测内存的那次运行与拍图的那次运行都运行 `vfxtool measure-apk`，后者带 `--pictures DIR`。带 `--loopback-link-file` 与 `--link-host` 时，该工具先经回环服务器与那台电脑配对、允许其他设备，之后每打开一次配对链接，都向电脑要一个给 `10.0.2.2` 的新链接。带 `--mobile-network` 时，从配对会话起设备只用它的移动网络：某些模拟器上它模拟的 WiFi 每隔几秒就掉线，在两种网络之间每切换一次，应用的连接就断一次。切换网络的命令失败时会重新下达（系统重启模拟器的电话进程期间就失败过）；切换不了、或这样连不上电脑时，保留 WiFi。它安装 APK，冷启动应用，再经深链 `vfoxplus://pair?link=…` 与它配对：点按*信任并配对*，逐个访问四个标签页，并为每个标签页保存一张截图与一份无障碍树的导出。配对成功后，应用在日志里写一行 `vfoxplus: paired host=… fingerprint=…`，`measure-apk` 等的就是这一行。首屏是构件 `screenshot-android`；标签页的截图与导出、手动触发的那次运行拍图时的（在 `shots-of-the-pictures` 里）、需要相机或键盘的流程的（在 `shots-of-the-flows-scan` 里：经相机配对，附每次尝试交给相机的图片和预览显示它的截图；在 `shots-of-the-flows-plan` 里：计划与命令面板；这两个会话在测内存的运行与拍图之间各用单独的模拟器运行，模拟器坏了又在新模拟器上再运行时，各有一份 `-again` 的，见[持续集成](packaging-android.md#持续集成)）、桌面应用的日志、应用的日志，以及配对后的内存，是构件 `phone-e2e-android`。

图是顺带拍下的，深色的图在系统的深色主题下拍，工具结束时会把主题还原。配对界面与下面三个标签页的图在读取配对会话的内存之前拍，其余在之后拍。一共十一张：

| 图 | 内容 |
| --- | --- |
| `android-pairing`、`android-dark-pairing` | 配对界面，浅色主题与深色主题 |
| `android-trust` | *信任这台电脑吗？*，带着地址与指纹，在点按它的按钮之前 |
| `android-projects`、`android-toolchain`、`android-settings` | 其中三个标签页 |
| `android-dark-overview` | 深色主题下总览的顶部，带“待处理” |
| `android-overview` | 滚动到在用版本的总览：项目、它们的版本与插件构成的地图 |
| `android-sdk` | 一个 SDK（`nodejs`）的页面，用返回键关闭 |
| `android-add-plugin` | 添加插件的对话框，有来源，也有上传文件 |
| `android-tasks` | 任务列表：SDK 页里启动的插件更新，以及缺版本项目的按钮启动的安装 |

让图保持一致靠的是工具的做法，因为应用和系统在被要求之后要过几秒才画出图里的内容，而模拟器又慢。每次切换主题之后，它不断查看状态栏以下的屏幕，直到屏幕变了、并且连续四次查看都不再变化为止，而不是等一个更慢的模拟器会超过的固定时间。比屏幕长的页面会被滑动，直到图需要的东西停在屏幕上该在的位置：总览顶部“在用版本”的标题、工具链里 `nodejs` 那一行，以及安装按钮，且连续两次读屏要看到它停在同一位置：滑过页尾的页面会弹回。滑动之后读到和滑动之前一样的画面时，先重读十秒，再考虑下一次滑动：忙碌的应用会有一阵子仍显示之前的画面，照它再滑一次就会滑过头。切换页签后等该页出现，没出现就再点一次页签。一次滑动是各自独立的事件（`input motionevent`）：按下、越过滑动阈值的移动、移到终点、停在终点的手指的几次移动，然后抬起。`input swipe` 要等应用接收每个事件，在忙碌的模拟器上，光是按下就比整个滑动还久，于是一个移动事件也没发出，应用打开了抬起处下面的东西；而忙碌的应用会一口气接收一次滑动的全部事件，手指若没有停住，页面就会被甩得远远超过终点。把它滑出屏幕的滑动（慢模拟器上页面会被甩出去）会反向滑回来；反向滑回时又把页面甩到尽头的，连续两次滑动画面不变后改回另一个方向。同一方向连滑四次始终看不到目标时也掉头，下一次加倍：忙碌应用的导出会漏掉控件，同样停在页尾的两次导出未必相同。没有任何文字标签的屏幕导出（应用忙得答不出画面上有什么时就会这样）会重新读取。没有硬件键盘的模拟器会在添加插件的对话框上弹出软键盘，工具把它收起来：安卓的返回键先关键盘，对话框保留。应用显示“电脑没有响应”的提示条时（慢模拟器上切换主题之后，连接中断超过几秒就会出现），它会把这张图重新拍一遍，最多三次。因此失败的健康检查在总览里原地显示同样的话，并一直留着：拍图前工具会让它重新检查。丢掉的点按会重做（CI 的慢模拟器上出现过）：90 秒内没有出现任何安装任务时（忙碌的电脑和应用显示它花过超过十秒），回到总览再点一次安装按钮（没点中按钮的点按可能打开了别的页面），任务列表里没有更新任务时再更新一次插件。打开页面或对话框的点按，只有在它之后十秒或更久的连续两次查看里屏幕仍显示被点的东西时才重做：慢模拟器可能显示点按之前的画面，照它再点一次会落在第一次点开的东西上。从标签页之上的页面返回的返回键也按同样的条件重按，条件是屏幕仍是这样一个页面（有返回按钮、没有标签栏）：系统盖到应用上的对话框会吃掉这个键，页面就停在原处。工具也只在屏幕显示这样的页面时才按返回键回到总览：正在重新绘制的应用，其导出可能缺少标签栏，这时在页签页上按返回键会退出应用。系统用某个进程“没有响应”的对话框盖住屏幕时（*System UI isn't responding*，机器负载高时会出现），工具在读屏幕的任何地方都像人那样点*Wait*；别的应用崩溃的对话框（饿着处理器的模拟器上 Google 的应用出现过，*Google keeps stopping*），则点结束该应用的按钮。这样的对话框接连出现时，滑动会等它们消失（最多六分钟），拍到它们的图会重拍。

构件 `phone-pictures` 里每张图都有两份：`raw/` 里是截下来的原样，1080×2400，带着模拟器的状态栏；`framed/` 里是加了框的，由 `vfxtool frame-phone --top 118 NAME.png OUT.png` 生成。它先裁掉状态栏（在这台模拟器上高 118 px）：状态栏显示的是真实时间，系统在那里画的东西每次运行也不一样（Android 的演示模式本可以固定它，但在 CI 的镜像上每次 `enter` 与 `exit` 都会让 System UI 抛异常，并随机让一部分监听者留在演示模式之外：一次运行里是两个 Wi-Fi 图标，下一次是一个）。指南展示的是应用本身。然后给图加上手机屏幕的圆角（半径 96 px，圆角外透明）与 5 px 的灰色边框（`#7A7A84`），因为浅色主题的米色屏幕在 GitHub 的白色页面上没有边缘。图都是英文的，两种语言的指南共用。CI 不往图床上传任何东西：从你手动触发的那次运行下载构件（`gh run download RUN -n phone-pictures`），按下面的方法上传 `framed/` 里的图，并替换两份 App 指南、两份 README 与两份用户指南首页里的链接。

要在自己的模拟器上拍（[自己的模拟器](environment.md#自己的模拟器)：API 37.0，1080×2400，420 dpi），就做手动触发的那次运行做的事。把 `vfxtool` 与端到端构建以 `vfxtool` 和 `vfox-plus-e2e` 的名字放进一个目录，在仓库根目录运行 `RUNNER_TEMP=目录 shared/scripts/phone-desktop.sh official`（在 Linux 上，需要 `xvfb-run` 与 `dbus-run-session`；它会停掉正在运行的任何端到端构建，并重建 `/tmp/vfox-plus-demo` 与那台电脑的家目录）。然后对 CI 构建出来的 APK（它的构件 `vfox-plus-android-amd64`）运行 `vfxtool measure-apk`，用[手机端应用](memory.md#手机端应用)里给出的选项，再加 `--pictures DIR` 与 `--loopback-link-file 目录/phone-e2e/official/loopback-link.txt --link-host 10.0.2.2`。端到端构建的回环链接只能用一次、从应用启动起五分钟内有效，所以每次运行前都要刚刚启动应用；模拟器上装着别的密钥签名的版本时，先卸载它（`adb uninstall dev.vfox.vfoxplus`）。工具点按的控件在无障碍树里（`adb exec-out uiautomator dump /dev/tty`），按英文与简体中文的标签查找：应用改了标签，工具要随之改（见[维护者注记](packaging-android.md#维护者注记)）。

**上传。** 上传新图：

```sh
curl -s -F key=6d207e02198a847aa98d0a2a901485a5 -F action=upload -F format=json \
  -F source=@dist/sandbox/mygo/screenshots/overview.png https://freeimage.host/api/1/upload | jq -r '.image.url'
```

输出 URL（形如 `https://iili.io/EW4KyCDZ.png`，就是图片本身，中间没有页面或跳转，GitHub 经它的图片代理显示），替换文档中的链接。
这个 key 是图床公开给匿名上传用的，不是秘密。图床不给删除图片用的 key，所以不可公开的东西不要传。图片保留到图床把它删掉为止，
它的条款允许这样做：图片可以用本节的命令重拍，链接坏了就换成新上传的链接。

指南原先用的 basepic.com 收免费上传（`curl -F image=@文件 https://basepic.com/api/v1/images`，应答里的 `image_url`），直到
2026 年 12 月它对每次表单上传都回 500，其余上传超过约 16 KB 就被截断：本节的图一张也传不上去，只有很小的图可以。要登录的图床不适合
这件事：图片由维护指南的人重拍，多一个账号就多一件要交接的事。

每张图只传一次，读了应答再传下一张：一个地址发了很多张图时，图床可能先是收下上传却不再提供图片，然后拒绝每次上传。freeimage.host
就对一台电脑这样做过，那台电脑一个半小时发了约 200 张图，因为脚本读不出应答（没有装 `jq`）而把每张图重复上传。
脚本依赖 `jq` 之前先确认装了它，上传其余图片之前先打开一张图的链接看看；传完指南的图以后，把每个链接请求一遍，看状态和内容类型
（`200 image/png`）。

### 审查界面

`vfxtool webheap` 可以给它截图的那个页面做普查：`-screenshot` 旁边加 `-audit census.json`，会以 JSON
写出人读到什么、什么读不到：词数、8 个词以上的句子和标题下的说明小字、对比度低于 WCAG AA 的文字、
一行里有两个带文字按钮的列表行、三行以同一图标开头的列表、不在字号阶梯上的字号、小于 24 px 的控件，
被省略号截断的标题和控件文字、画到行内边距之外的控件和文字，以及页面是否比窗口宽
（表达式在 `shared/tooling/internal/webheap/audit.js`），并写出每个数字由哪些东西构成。开着对话框的屏幕就是这个对话框：
它后面的内容是 inert 的，算作它自己那个屏幕的普查，和桌面应用一样。一个屏幕要满足的预算在
[设计系统](design-system.md#预算)里。

CI 用 `vfxtool web-check` 让网页界面满足这些预算，在 `mygo.yml` 的 `gateway` 任务里。它在假 vfox 的“装有全部官方插件的机器”上
启动端到端构建（带上其他工具装的 SDK 和图片里的五个项目），再启动网关程序，然后在无头 Chrome 里驱动页面。它给七个页面（导航的四个、插件仓库、任务列表和通知）
和十三个场景（`project`、`java-choose`、`options`、`alias-set`、`connections-pair`、`finding`、`system`、`terminals`，
以及页面最近新增的面板 `plan-preview`、`palette-plan`、`release-notes`、`group-sheet` 和 `backup-preview`）做普查，
窗口有五种：360 × 800、412 × 915、915 × 412、740 × 360 和 1280 × 800，英文和中文、浅色和深色配色各一遍，共 400 个屏幕；
每个屏幕都从在它的窗口里重新加载的页面开始，一种语言加一种配色为一组，四组同时进行，每组在自己的浏览器上下文里。
超出预算的屏幕会让任务失败，并写出超了什么；每个页面和每个场景都要满足每一项预算，中文的只要满足版面的预算。读数超预算的屏幕，
会在页面静止一秒后再量一次，以第二次为准（正在淡入的行，文字和淡入一样淡），运行会写出因此放过了哪些屏幕。普查之前，
它像人那样在网关页面上配对；安装一个 Node.js 版本（它的假 vfox 记得这件事，`VFOX_PLUS_FAKE_STATE`：此后这个版本就在机器上，后面的流程装的是另一个），等任务列表里的任务完成；再用代理的 HTML 页面（nginx 的 502）
回应一次安装请求，英文和中文各一次，页面必须用自己的话说 *Request failed (502).*（中文为“请求失败（502）。”）。
接着它像人那样驱动页面最近新增的功能，靠人读到的字和标签，而不是页面的结构，所以按钮改了名，按它的那一步会失败，并写出页面当时显示的东西
（[`webflows.go`](../../../shared/tooling/internal/gatewaycheck/webflows.go)）：

- **命令面板**：用两种语言各查一次，面板都给出 *Preview a plan*（*预演安装计划*），选中它就在插件仓库上打开计划的面板。
- **计划**：从插件仓库把一个插件加进计划，打开计划（它数着这个插件），在里面写下 `nodejs@22.20.0` 和 `flutter@system`
  （在这台机器上它是个链接），选“设为全局版本”，然后预览：预演列出要装的版本、要生效的东西、可能挡路的东西（那个链接）和命令。
  它应用计划，等命令都结束，再用提示条上的“撤销”撤销，之后卸载任务出现在任务列表里。
- **最新版本**：应用被告知一个 GitHub 替身的地址（`VFOX_PLUS_E2E_UPDATE_API`，只有端到端构建读它）。替身切断连接时（离线的
  电脑就是这样找 GitHub 的），应用给页面回 200 和空的版本，设置的“关于”组里没有版本那一行，控制台里也没有失败的请求。
  替身发布一个更新说明是 `<script>`、`<img onerror>`、`<svg onload>` 和 `javascript:` 链接的版本后，说明的面板把每一行都当作
  写下的文字显示，什么都不执行，也不会用它们生成任何元素。
- **动效**（[`webmotion.go`](../../../shared/tooling/internal/gatewaycheck/webmotion.go)）：点击之后页面画的每一帧都被记录，并要符合[动效](design-system.md#动效)的弹簧：
  在插件仓库上，计划的面板从字段走到预览再走回来；在项目页上，还没有分组时新建一个分组（容纳分组的区块长出，面板从问名字走到分组），
  给它加一个项目再移出，再新建第二个分组，然后先删第一个、再删最后一个（先是一行收起，然后是区块收起）。每个部分都要在好几帧里被看到处于
  起点与落点之间、只往一个方向走、超过终点不超过弹簧超调的量，之后页面运行的动画不比之前多；运行时会逐帧说出它看到了什么。浏览器被设为要求减少
  动态效果（`prefers-reduced-motion`）时，同样的步骤没有一帧看到它们在途中，新出现的部分在第一个有它的帧里就在自己的位置上（一步若从起点的偏移
  开始过一帧，像样式表会让它那样，就失败）。计划只做预演，也不留下分组。
- **醒着的图画**（[`webawake.go`](../../../shared/tooling/internal/gatewaycheck/webawake.go)，检查在 `chrome` 里的
  [`awakecheck.go`](../../../shared/tooling/internal/chrome/awakecheck.go)）：它在自己的标签页里数概览页 `requestAnimationFrame` 的调用
  （`chrome.CountFrames`，在页面加载之前打开），让图画满足[触碰即醒](design-system.md#触碰即醒)：页面显示后，要在 1.4 秒的入场与 8 秒的尾巴之内
  要完最后一帧，之后 10 秒一帧也不要；指针来到图画上，图画就要帧（至少是它每秒 30 帧的四分之一），指针在上面多久就一直要，比尾巴还久；
  指针离开，图画在尾巴之内要完最后一帧，之后不再要；隐藏的标签页（把标签页的窗口最小化，`chrome.Hide`）一帧也不要，指针停在图画上和处在一次触碰的尾巴里
  都是如此；浏览器要求减少动态效果（`prefers-reduced-motion`）时，一次触碰让图画画一帧，不再要更多。“正在用的”地图和安装的图画守同一条规则，
  拥挤与否都一样。这些检查有自己的测试，对着守规矩的页面和只在一处破规矩的页面
  （`awakecheck_test.go` 与 `webawake_test.go`），并对着这次构建的网关页面运行：网关内嵌 `webapp.html`，它由 `npm run build`
  从网页界面的源码生成。页面在图画画出第一帧之前一会儿就说自己准备好了，而入场正是从那一帧开始，电脑忙时这一会儿还会变长：
  所以流程先等那一帧（图画的画布有了画它时的大小），再取页面显示的时间，页面用减少动态效果重新加载之后也要再等一次。
  流程失败时，它会留下数帧的那个标签页的图 `pictures/flow-awake-tab.png`，上面是出问题的概览，和 `flow-awake.png`（其他流程所在的标签页）放在一起。
- **项目分组**：先做一个什么都没有的分组，它排在最前，删除它再按“撤销”（它没有项目也没有版本可以说明“这是放回”，只靠位置：它仍排第一），然后彻底删掉它；再做两个分组，给其中一个加一个项目、设一个版本，删除它再按“撤销”；分组的项目、它的版本和它在列表里的位置都和之前一样，
  既在应用保存的数据里，也在页面的列表里。
- **备份**：导出设置，改主题、编辑器和一个分组，再导入这份文件：预览用设置页的词指出那三处差异（*Theme: Dark → System*、*Editor command: …*、*Groups backend: …*，界面是英文时），应用之前什么都不变；应用后它们都回来了，“撤销”又把改动带回来。

这些留下的分组和版本，就是后面普查里场景 `group-sheet` 与 `release-notes` 打开的东西。普查之后，它在另一个标签页里让网关忘掉应用，正显示界面的
页面必须在 20 秒内转到网关的页面。浏览器控制台里的错误也会让它失败：`console.error` 的调用、没人捕获的异常、浏览器为页面写下的
错误，以及页面失败或被服务器拒绝的请求（DevTools 的控制台会显示它们），只有某一步故意引起的除外。加上 `--output DIR`，
它会写出每个屏幕的普查、超预算的屏幕和失败步骤的截图，以及 `summary.txt`，任务失败时把它们保存为制品 `web-check`。
在四个核上（CI 运行器就是四个核，`taskset -c 0-3`），一次运行在录动效之前用了 264 到 305 秒（录动效约多 20 秒，是在十六个核上量的，醒着的图画再多约 100 秒，几乎全在等待：两次入场连同各自 8 秒的尾巴，以及 10 秒的静止），其中普查 241 到 278 秒：四组同时进行，
它们大部分时间在等页面，所以十六个核用的时间和四个核差不多。
像任务那样运行它，并用任务的区域设置，因为预算数的行取决于它选的字体（应用和网关的构建见[截图](#截图)）：

```sh
LC_ALL=C.UTF-8 xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool web-check --binary /tmp/vfox-plus-gateway --output /tmp/web-check /tmp/vfox-plus-e2e
```

网关监听 8080 端口，应用会给出电脑的地址，所以在有别的程序监听这个端口的电脑上，请在自己的网络命名空间里运行它，并给应用
一个地址（`unshare -rn`，和[网关的截图](#截图)一样）：

```sh
LC_ALL=C.UTF-8 unshare -rn sh -c 'ip link set lo up && ip addr add 192.168.1.20/32 dev lo &&
  VFOX_PLUS_E2E_ADDRESSES=192.168.1.20 xvfb-run -a -s "-screen 0 1280x800x24" dbus-run-session -- \
  /tmp/vfxtool web-check --binary /tmp/vfox-plus-gateway --output /tmp/web-check /tmp/vfox-plus-e2e'
```

要审查整个界面，就按上文把每个页签（`-tab`）和每个场景（`-scene`）都拍一遍，浅色和深色（`-dark`）、
手机（`-window 412,915`）和宽窗口（`-window 1280,800`）各一遍，每张带自己的 `-audit` 文件，再把这些文件
放在一起看：总数显示字都在哪里，超预算的屏幕显示该看哪里。图也要看，并排放在一张图上：有的布局差，
差在还没有人量过的地方，普查里没有对应的数字。

桌面应用的普查在它的测试里（`mygo/ui/census_test.go`、`mygo/ui/kit/census.go`）。它不开窗口地画每个屏幕，
窗口就是[设计系统](design-system.md#预算)里写的那几种；从节点里读每段文字、每个图标和每个控件登记的位置，
文字怎么排的（字号、字重、颜色），以及单行文字想要的宽度；从窗口的图里读文字落在什么底色上。所以它能查到
网页普查查不到的几件事：图标表里没有的图标，以及一段文字画在另一段上面、或画出了它的控件之外，这些图上看得出、数字里说不出。
开着对话框或菜单的屏幕，就按对话框或菜单算。
比窗口还高的页面（设置、插件的选项、插件和 Java 发行版的列表：`censusWindow.heightFor`）画在和它一样高的窗口里，
折叠线以下的内容也算在内；页面仍然比窗口高时，普查就超预算（`Census.Taller`；带着一个比任何窗口能显示的行数都多的列表的页面，
Node.js 的版本，按它显示出来的行算）。其中六种窗口用系统文字缩放的 130 %、150 % 和 200 %，三种显示中文（场景用英文走到它的屏幕，
再在那里切换语言）。场景都画在这十四种窗口里，除非它指定了自己的窗口（`windows`：带标签的导航栏 `environments-expanded`
只画在有导航栏的六种窗口里）。以对话框、菜单或提示结尾的场景（`modal`、`tooltip`）还要多画在三种窗口里，那是应用能打开的最矮窗口：场景先在够高的窗口里走到
它的屏幕，再把窗口缩矮（`censusWindow.shrunk`），场景要打开的菜单（`open`）则是从它滚动到了的按钮上打开的，就像人做的那样。会滚动的列表
（`toEnd`）还要在末尾再画一遍，比它矮的窗口里的对话框内容也滚到末尾、再滚回一个窗口的高度，各画一遍。131 个场景在十四种窗口里是
1826 个屏幕，加上矮窗口共 1994 个，另有 235 个末尾和 162 个中间位置，约五分钟：每个屏幕的每一帧都由软件渲染器绘制，开竞态检测要慢三倍，而普查并不需要它，
所以单元测试在竞态下跳过普查，CI 和沙箱单独用一步来跑。新增一个场景至少要多画十四次（一个对话框连同矮窗口、末尾和中间位置是 23 次），
新增一种窗口每个场景都要多画一次，加之前先掂量；也别指望再开线程，渲染器已经在用多个核了。这台电脑有哪些地址，由测试告诉网页界面
（`pair.HostOptions.Addresses`）：一个 IPv4 和一个 IPv6，都取自专门留作文档示例的地址段，所以配对的屏幕在每台机器上都一样。

```sh
cd mygo
go test ./ui -run TestTheScreensAreWithinTheBudgets
```

超预算时会失败，并列出超了哪几项，以及造成超标的文字、行或控件。`VFOX_PLUS_CENSUS=目录` 把每个屏幕的普查
写到该目录：每屏一个 JSON 文件，外加每屏一行的 `summary.txt`，并把超出预算的屏幕的图
（`census.<屏幕>.<窗口>.png`）也存进去，好看看数字说的是什么；`VFOX_PLUS_SNAPSHOTS=目录` 再把每个屏幕的图都写出来。
新增一个屏幕，就在 `censusScenes` 里加一项。名为 `official-*` 的场景展示[装满官方插件的机器](fixtures.md#一台装满官方插件的机器)：五个项目与一长串排队安装；装一两个插件时没问题、装二十个就出问题的页面会超出它们的预算。

另有五个测试用别的窗口、别的文字取这些场景。`TestTheScreensAreWithinTheBudgetsInTheFontsThatTheSystemChooses` 用系统给 `sans-serif` 和
`monospace` 的字体画它们（日志里写着那是哪种字体），取三种窗口；
`TestTheScreensAreWithinTheBudgetsInTheWidestFontsThatTheSystemHas` 用系统和桌面拿来排界面的字体族里最宽的三个
（Verdana、DejaVu Sans、Geneva、Inter 等，由文字引擎量出来）画它们，同样三种窗口，其中最宽的一个再在三种中文窗口里画一遍，一共十二种窗口；
`TestTheScreensAreWithinTheBudgetsInATextThatIsWider` 用字距（`kit.Tracking`）把所有文字变宽，每种字号都宽五分之二，
十种窗口；
`TestTheScreensAreWithinTheBudgetsAtEverySizeOfText` 取普查没取的文字大小 115、130、150 和 175 %，四种宽度，英文和中文各一遍，
32 种窗口。它们都把每个场景画在自己的每种窗口里，没有矮窗口、末尾和中间位置：131 个场景分别是 393 个屏幕、最多 1572 个
（系统里宽字体族少的就更少）、1310 个和 4192 个，最后一个是普查屏幕数的两倍。这三个只在要求时才跑，用
`VFOX_PLUS_CENSUS_SWEEP=1 go test ./ui -run 'TestTheScreensAreWithinTheBudgets(AtEverySizeOfText|InTheWidestFonts|InATextThatIsWider)'`。
`TestTheScreensAreWithinTheBudgetsMeasureWhatTheyDraw` 很快，每次都跑：它向文字引擎问底栏标签的宽度，再把标签画进这个宽度的盒子里，
普查说一个标签被截断，靠的就是这一点。

CI 会要求它们。`mygo.yml` 的 `census` 在三台机器上取这些测试，每个平台用它自己的文字引擎和字体（Windows 上是 DirectWrite，Linux 上是 Pango）：Windows Server 2025 和 Windows Server 2022（x64），以及 ARM 版 Windows 11（arm64），也就是 GitHub 提供的最新和最旧的 Windows，以及各自的另一种架构。它在每台机器上是四个任务——屏幕（普查和系统字体）、最宽字体，以及字号扫描的两个分片（1280 dp 的窗口一片，其余的窗口一片）——同时运行，所以一次普查的时间是其中最长的那个，而不是它们相加。它们就是 [`.github/census-matrix.json`](../../../.github/census-matrix.json) 里 `full` 的 16 个任务，占了这个工作流的大部分分钟。GitHub 给公开仓库同时 20 个任务，所以 Pull Request 不取全部：`changes` 任务看这个 Pull Request 改了什么，改了桌面屏幕的绘制内容的（`mygo/ui/`、`mygo/state/`、`mygo/core/`、`mygo/internal/`、`mygo/` 下的 Go 文件、`mygo/go.mod` 与 `mygo/go.sum`、`mygo/assets/`，以及 `shared/` 里的翻译、图标（`icons.json`）、配置档与夹具，还有这个工作流和这份矩阵本身）取 `reduced`，四个任务：在 Ubuntu 和 Windows Server 2025 上取屏幕和最宽字体，两种文字引擎的差别就在这里；其他 Pull Request 一个也不取。推送到 `main`、每天夜里（UTC 03:17）的运行和手动触发取 `full`，所以 Pull Request 漏掉的，一天之内就会补上。Linux 在运行器自己的字体里的普查是 `screens` 任务，每次运行都取；没有协程的包的单元测试不带竞态检测，因此手机端应用的普查每个窗口都取，图片占多少内存也会测（`raceDetector`，`shared/scripts/test-mygo.sh`）。Linux 上装着桌面用来排文字的字体，与应用自己的字体并排。普查只等 `changes`（几秒钟）；每个平台上也跑 `kit` 的测试；打印它所在系统的版本；某一组一个屏幕也没跑时它失败；图则作为产物保存：一次运行失败时保存超出预算的屏幕的图，人工触发工作流（`workflow_dispatch`）时保存每个屏幕的图。沙箱也按同样的四组取普查，每组一个任务，用容器自己的字体。改了布局之后自己也要跑一遍，好在推送前就知道。
