# 手机端打包

> [English](../../en/dev/packaging-android.md)

手机端是 [`mygo/phone`](../../../mygo/phone)：mygo 的安卓原生应用。它的屏幕是 mygo 的原生用户界面，既不是 Android View，也不是 WebView。它与运行 vfox-plus 的电脑配对，然后经[远端协议](remote-protocol.md)显示那台电脑上的 SDK、插件与任务。用户装好 `.apk` 后与电脑配对，见[安装](../user/install.md#安卓)与[安卓 App](../user/android.md)。

应用由 mygo 构建：`mygo build -platform android` 从 `mygo/phone` 写出安卓工程，运行 Gradle，并把 APK 与 AAB 写到 `mygo/phone/dist/android/`。仓库里没有安卓工程。

## 布局

| 路径 | 内容 |
| --- | --- |
| `main.go` | 入口。在 Linux 上，于 `mygo/` 目录运行 `go run ./phone`，即可在手机大小的窗口里打开应用，供开发用。 |
| `app/` | 应用的模型：屏幕所显示的页面、标签页与后端。 |
| `screens/` | 由 mygo 绘制的屏幕：配对屏，四个标签页（总览、项目、工具链与设置）以及标签页之上的页面，还有命令面板（`palette.go`：[`ui/palette`](../../../mygo/ui/palette) 的匹配加上 kit 的对话框）。 |
| `pairing/` | 配对链接、电脑证书的指纹，以及从照片或图片中读出承载链接的二维码。相机的实时读取由 mygo 的相机插件完成（CameraX 与 ZXing，Apache-2.0），应用早已内置：插件对每个进入取景框的码报告一次，由 `screens/pairing_camera.go` 接收。 |
| `remote/` | [远端协议](remote-protocol.md)的客户端。 |
| `store/` | 应用在两次启动之间保存的内容。 |
| `i18n/` | 屏幕的语言；屏幕说的是 `shared/i18n` 目录中的英文与简体中文消息（[国际化](i18n.md)）。 |
| `resources/` | 图标的源文件。`vfxtool appicon` 在构建前写出它们（见[图标](#图标)）。 |
| `mygo.json` | 应用本身：名称、标识 `dev.vfox.vfoxplus`、slug、版本、URL 协议 `vfoxplus`，以及安卓的自适应图标。 |
| `versions.env` | 钉住的版本（见[钉住的版本](#钉住的版本)）。 |

## 配对

配对从一条配对链接开始。`vfoxplus://pair?link=<链接>`（协议名取自 `mygo.json`）打开配对屏，链接已经填好。用户核对地址与证书的指纹，然后点*信任并配对*（英文界面为 Trust and pair）。这是唯一信任证书、并完成配对的按钮。配对成功时，应用记一行日志：`vfoxplus: paired host=<主机> fingerprint=<指纹>`。

`vfxtool measure-apk` 走的就是这条路径。它查找那行日志，以及按钮与标签页的文字（见[维护者注记](#维护者注记)）。

## 构建

构建需要 [`mygo/phone/versions.env`](../../../mygo/phone/versions.env) 钉住的工具（见[钉住的版本](#钉住的版本)）：JDK 17、平台 36 与构建工具 37.0.0 和 35.0.0 的 Android SDK、NDK 30.0.16248370（r30；应用的 Go 代码由它的 clang 为各个 ABI 编译），以及 mygo CLI。[安卓](environment.md#android)一节说明怎样安装它们，[开发容器](environment.md#开发容器)里则全部装好了。mygo 为安卓工程运行的 Gradle，首次构建时要下载它的发行版与依赖，需要几分钟；它们留在 Gradle 的用户目录里：本机是 `~/.gradle`，容器里是 `/home/vscode/.gradle`。

在仓库根目录，用[沙箱](environment.md#沙箱)所说的方法构建 `vfxtool`，然后运行：

```sh
vfxtool prepare --root mygo
vfxtool appicon mygo/phone/resources
cd mygo/phone
mygo build -platform android
```

`mygo build -platform android` 生成 APK（发布签名并发布的就是它）与 AAB。`-platform android/amd64` 只生成 x86_64 的那一对，模拟器运行的就是它，CI 构建的也是它。资源要先准备、图标要先写，并且都要在仓库根目录做：手机端应用会编译 `mygo` 模块，它内嵌 `mygo/assets`，所以要先运行 `vfxtool prepare`（开发容器创建时已运行过）；`vfxtool appicon` 的路径相对于仓库根目录，若在 `mygo/phone` 里运行，图标会写到 `mygo/phone/mygo/phone` 下面。

配置里没有 keystore，所以 `mygo build` 用本机的 debug 密钥签名（Gradle 在首次构建时生成它）。这样的 APK 只供测试：发布时会替换它的签名（见[签名状态](#签名状态)）。产物在 `mygo/phone/dist/` 中，被 git 忽略。要把 APK 装到模拟器或手机上，用 `adb install -r`，见[运行 App](environment.md#运行-app)。

Maven Central 拒绝或卡住 Gradle 的下载时，像 CI 那样构建：用 CI 的脚本并指明一个 Maven Central 镜像，
Gradle 只在这一次构建里从镜像读取（见[持续集成](#持续集成)）：

```sh
cd mygo/phone
VFOX_PLUS_MAVEN_MIRROR=https://maven-central.storage-download.googleapis.com/maven2/ \
  ../../shared/scripts/android-build.sh -platform android
```

在 Linux 上，于 `mygo/` 目录运行 `go run ./phone`，会在手机大小的窗口里打开同一个应用，看屏幕时比模拟器快。

## 钉住的版本

| 变量 | 钉住的内容 |
| --- | --- |
| `MYGO_VERSION` | mygo CLI，用 `go install github.com/egoist/mygo/cmd/mygo@v<版本>` 安装。它必须与 `mygo/go.mod` 中 `mygo` 模块的版本一致：两者不同时 vfxtool 的一个测试会失败，例如 Dependabot 只更新了模块时。 |
| `JAVA_VERSION` | JDK，17：mygo 1.0 与 0.11 一样为安卓工程运行的 Gradle 9.1.0，以及 Android Gradle 插件 8.13，至少要它（mygo 用 17 到 25 都能构建）。CI 用 Temurin 17，开发容器用 Ubuntu 软件源里的 OpenJDK 17。 |
| `ANDROID_CLI_VERSION`、`ANDROID_CLI_SHA256` | Android CLI（`android`），Google 用它取代已弃用的 `sdkmanager`：开发容器以及 `phone.yml`、`release.yml` 的 job 用这个版本安装 SDK 包，核对校验和，并关掉它发给 Google 的使用数据（`--no-metrics`）。 |
| `ANDROID_SDK_PLATFORM`、`ANDROID_SDK_BUILD_TOOLS` | 平台 `android-36` 与构建工具 37.0.0，后者含 `aapt2` 与 `apksigner`。 |
| `ANDROID_GRADLE_BUILD_TOOLS` | 构建工具 35.0.0：Android Gradle 插件除上面那些之外还要它，缺了它会在构建中途下载，绕过这里的版本固定。 |
| `ANDROID_NDK_VERSION` | NDK，30.0.16248370（r30）。 |
| `ANDROID_EMULATOR_API`、`ANDROID_SYSTEM_IMAGE_TARGET` | [CI](#持续集成) 的模拟器：API 37.0（Android 17）、x86_64，用 AOSP 的 `default` 镜像，开机后没有 Google 的应用与应用抢处理器。 |
| `ANDROID_PICTURES_IMAGE_TARGET` | 拍指南用图的模拟器的系统镜像，也是 AOSP 的 `default`。 |

CI、开发容器及其检查（[`devcontainer.yml`](../../../.github/workflows/devcontainer.yml)）都读取这个文件，所以改动会传到它们全部。

## 图标

仓库里不放二进制文件。`vfxtool appicon mygo/phone/resources` 从应用图标的路径绘制 `icon.png` 与 `icon-foreground.png`（见[应用图标](design-system.md#应用图标)），两者都被 git 忽略。自适应图标的背景是 `#1B1268`，由 `mygo.json` 指定。CI 与[开发容器](environment.md#开发容器)在构建前写出图标。

## 许可证

被编进 App 的模块，其许可证要求在把程序交到人手里的地方附上它的声明，所以 App 自带这些声明。
它们在 `licenses.txt` 里：这个文件由 `vfxtool prepare` 写进 `mygo/assets`，由 App 嵌入，设置页在
*关于 → 开源许可*里展示它们。手机端是单独的 main 包，它编进的模块可能与桌面应用的不同。所以
`vfxtool prepare` 既检查并列出桌面各构建的模块，
也检查并列出 `./phone` 在 mygo 构建的每个 ABI 上的模块，一个文件供所有构建使用（[依赖](architecture.md#依赖)）。

APK 里还有不是 Go 模块的 Java 与 Kotlin 库，由 Gradle 构建进去：mygo 的应用外壳要 AndroidX、Material 和 Kotlin 协程，应用导入的插件要 CameraX 与 ZXing，另加它们各自依赖的库。它们的声明在
[`notices.txt`](../../../mygo/phone/internal/androidnotices/notices.txt) 里，应用在 `licenses.txt` 之后展示：逐个列出库与版本，除文件里另有说明的之外都是 Apache License 2.0；另附 CameraX 编进原生代码的 libyuv 的 BSD 许可证、Checker Framework 限定符的 MIT 许可证，以及 Jakarta Dependency Injection 的 `NOTICE` 文件。一个测试要求清单与 mygo 和各插件声明的依赖一致，所以升级 mygo 或应用新导入一个插件时，清单跟上之前测试会失败；`phone.yml` 还要求清单覆盖它构建出的 APK 在 `META-INF` 里写明的库，那是 Gradle 实际解析的结果。要重新生成清单，在 mygo 写出的 Android 工程里运行 `gradlew :app:dependencies --configuration releaseRuntimeClasspath`，并到新增库的 POM 与文件里查它的许可证：Apache License 2.0 以外的许可证，或 `NOTICE` 文件，单独成节。

## 签名状态

安卓只会把更新装在用同一把密钥签名的应用上，遇到别的密钥会拒绝（`INSTALL_FAILED_UPDATE_INCOMPATIBLE`）。所以 vfox-plus 的每个发布版本都用**发布密钥**签名：一把密钥，存为仓库 `release` 环境里的 secret，每次发布都用它。新版本直接装在旧版本上，应用数据与电脑的配对都保留。

APK 分两步签名，见 [`release.yml`](../../../.github/workflows/release.yml)：

- `build` 任务用 mygo 生成 APK，用运行器的 debug 密钥签名，并以 `vfox-plus-android-unsigned` 上传。这个任务没有任何 secret，所以发布密钥不会到达它。
- `sign-windows` 任务在批准之后用 [`shared/scripts/sign-apk.ps1`](../../../shared/scripts/sign-apk.ps1) 签名 APK。`zipalign -f -P 16 4` 重新对齐（原生库按 16 KB 页对齐），`apksigner sign` 用发布密钥替换 debug 签名。脚本随后检查签名，检查证书里已没有 `CN=Android Debug`，并用 `zipalign -c` 检查签名之后对齐仍然成立。任务把 APK 写到 `dist-android/vfox-plus_<版本>.apk`。`vfxtool check-assets` 在发布之前要求这样的文件恰有一个。

**演练。** 发布的签名在合并之前无法试：发布密钥在只有 `main` 与标签能用的环境里，Pull Request 演练发布时也是在没有这把密钥的情况下构建（见[发布](contributing.md#发布)）。所以每当手机端应用或这个脚本有改动，[`phone.yml`](../../../.github/workflows/phone.yml) 的 `signing` 任务就像发布那样在 Windows 运行器上运行同一个脚本。密钥由任务自己生成（一个口令谁也不知道的 PKCS12 keystore），APK 是 `build` 任务用 debug 密钥生成的那个。任务先检查构建出的 APK 确实是 mygo 的 debug 签名，再签名，最后检查结果带的是演练的证书，没有 debug 证书。演练够不到的是只属于发布的部分：密钥从哪里来（下面四个 secret）、给 Windows 包签名的 Azure 步骤、批准，以及版本。这些靠在 `main` 上对 Release 工作流做一次 dry run 来试：Actions，Release，Run workflow，勾选 `dry-run`（构建并签名一切，不推送任何东西）。改过签名之后做一次，设置好环境之后也做一次。

没有下面四个 secret，任务拒绝运行：`ANDROID_RELEASE_KEYSTORE_BASE64`（base64 编码的 keystore）、`ANDROID_RELEASE_STORE_PASSWORD`、`ANDROID_RELEASE_KEY_ALIAS` 与 `ANDROID_RELEASE_KEY_PASSWORD`。它们只放在 `release` 环境里，仓库其他地方没有，也只有 `sign-windows` 读取。keystore 写到运行器的临时文件中，无论结果如何都会删除。

运行要在 `sign-windows` 签名 Windows 包与 APK 之前，等 `@version-fox/vfox-maintainers` 或 `@version-fox/vfox-committers` 的成员批准一次；批准之后发布紧接着进行，不再等第二次。仓库管理员发起的运行可以跳过审批。只有来自 `main` 或 `v*` 标签的运行能使用这个环境。GitHub 不显示 secret 的值，维护者也不分享。如需这四个 secret 的实际值，请联系 <https://github.com/linghengqian>。

设置发布密钥只需一次。先在仓库设置里建 `release` 环境（Environments）：Required reviewers 选两个团队 `vfox-maintainers` 与 `vfox-committers`，勾选 "Allow administrators to bypass configured protection rules"，Deployment branches and tags 只允许 `main` 与 `v*`。然后把 keystore 与口令放进密码管理器，并另存一份：没有它们，以后的任何发布都不能升级已装的应用。

```sh
keytool -genkeypair -v -keystore vfox-plus-release.jks -alias vfox-plus \
  -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 vfox-plus-release.jks | gh secret set ANDROID_RELEASE_KEYSTORE_BASE64 --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_STORE_PASSWORD --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_KEY_ALIAS --env release -R version-fox/vfox-plus
gh secret set ANDROID_RELEASE_KEY_PASSWORD --env release -R version-fox/vfox-plus
```

`.jks` 文件不要放进仓库：`*.jks` 与 `*.keystore` 已被忽略。

## 版本与更新

安卓只接受用同一把签名密钥、且 `versionCode` 更高的更新。发布时，版本写进带有它的文件，其中包括 `mygo/VERSION` 与 `mygo/phone/mygo.json` 的 `version`（由 `vfxtool set-version` 完成），所以手机显示的版本与桌面应用相同。`versionCode` 是 mygo 的默认值，即 `主版本 × 10000 + 次版本 × 100 + 补丁号`，1.2.3 为 10203。因此次版本号与补丁号必须小于 100，否则版本码就不再随版本递增：0.100.0 的版本码会与 1.0.0 相同。`vfxtool check-version` 与 `vfxtool set-version` 会拒绝这样的版本，所以这样的发布在构建任何东西之前就停下。

由 debug 密钥签名的 APK，例如 CI 或你本机的 `mygo build` 生成的，不是发布版本：它不能升级到发布版本，发布版本也不能升级它。先卸载它，这同时也会忘掉与电脑的配对。

## 持续集成

[`phone.yml`](../../../.github/workflows/phone.yml) 构建应用，并在模拟器上驱动它。`mygo/`（应用、它所配对的代码与钉住的版本都在这里）、`shared/`、仓库的 action 以及这个工作流本身的每次改动都会让它运行：

- `build` 任务生成 x86_64 的 APK 与 AAB，用 debug 密钥签名，用 APK 核对[库的声明清单](#许可证)，再以 `vfox-plus-android-amd64` 上传。它与 `emulator` 任务用 [`shared/scripts/android-packages.sh`](../../../shared/scripts/android-packages.sh) 安装所需的 Android SDK 内容，最多试三次：Google 的这类下载中途断开过（`Premature EOF`）。构建本身，在这里、在开发容器的任务里和在发布里，都经 [`shared/scripts/android-build.sh`](../../../shared/scripts/android-build.sh)。它让 mygo 用钉住的 NDK 编译应用的 Go 代码：mygo 用 `ANDROID_NDK_HOME` 指明的 NDK，没有时用 SDK 里最新的那个，而 GitHub 的运行器把 `ANDROID_NDK_HOME` 设成了它们自己的 NDK（2026-12-07 这个工作流的 APK 就是用其中的 r27d 构建的，任务装好的钉住的 r28c 并没有用上），所以工作流有 `ANDROID_NDK_VERSION` 时，脚本让 `ANDROID_NDK_HOME` 指向 SDK 里的这个 NDK，SDK 里没有它就结束。Maven Central 因为 GitHub 运行器的流量，有意对它们回答 `429 Too Many Requests`（2026-12-06 一次开发容器任务因此失败，2026-12-07 一次发布演练连续失败了三次），所以这三个工作流在 `VFOX_PLUS_MAVEN_MIRROR` 里指明 Google 的 Maven Central 镜像（它提供的文件与 Maven Central 上的完全相同），脚本于是在构建期间把初始化脚本 [`shared/scripts/maven-central-mirror.gradle`](../../../shared/scripts/maven-central-mirror.gradle) 放进 Gradle 用户目录（`GRADLE_USER_HOME`，否则 `~/.gradle`）的 `init.d`，构建结束后再拿走。这个初始化脚本让 mygo 的项目为插件（`pluginManagement`、`buildscript`）和依赖（`dependencyResolutionManagement`）声明的每一个 Maven Central 仓库都改从镜像读取，并把镜像放在 Gradle Plugin Portal 之前——Portal 对自己没有托管的东西回答一个指向 Maven Central 的重定向；它不给任何项目添加仓库（该项目禁止这样做），`google()` 原样不动。没有这个变量时（比如在你的机器上），Gradle 用户目录里什么也不放。下载被拒绝时，脚本仍隔一分钟、再隔两分钟重新构建；别的失败它马上结束。
- `emulator` 任务在虚拟显示中，对着假 vfox 启动桌面应用的端到端构建，并设 `VFOX_PLUS_E2E_ADDRESSES=10.0.2.2`（模拟器访问运行器的地址）：各标签页里有的，与真人看到的一样，是已安装的 SDK、项目（`vfxtool demo-projects`）和可安装的插件（[`shared/scripts/phone-desktop.sh`](../../../shared/scripts/phone-desktop.sh)）。它启动模拟器（API 37.0、AOSP 镜像、x86_64，软件 GPU），重新安装应用并驱动它，运行 `vfxtool measure-apk`：它经回环服务器与桌面应用配对，之后每打开一次配对链接都向应用要一个给 `10.0.2.2` 的新链接（`--loopback-link-file`、`--link-host`），因为链接只有五分钟有效，冷启动与配对前的检查可能耗掉这么久。配对会话里它让设备只用移动网络（`--mobile-network`，前提是这样仍连得上电脑）：某些模拟器上它模拟的 WiFi 每隔几秒就掉线，在两种网络之间每切换一次，应用的连接就断一次；冷启动仍在设备起始的网络上进行。这次运行（[`shared/scripts/phone-memory.sh`](../../../shared/scripts/phone-memory.sh)）对着装了 Node.js、Java 与 Flutter 的机器：它安装 APK，冷启动五次并在每次启动后测量（那一行取中位数，见[手机端应用](memory.md#手机端应用)），在配对对话框开着时按返回键（对话框必须关上，应用必须仍在前台，`--check-back-key`），读配对链接的输入框向键盘要的是什么（地址键盘、不自动大写、不纠错，`--check-input-type`），然后经深链配对，逐个访问四个标签页并截图，测量配对后的内存，打开 Java 的发行版选择框，它必须在状态栏与导航栏之间（`--check-dialog-insets`），点按“在用版本”地图上的一个项目，它的项目页必须打开（`--check-map-tap`），在插件仓库页上用无障碍的粗体文字让安卓重建 Activity，之后仍须显示插件仓库、返回键须回到工具链且应用仍在前台（`--check-back-after-recreation`），最后重新启动已配对的应用，让系统为它做备份，清除它的数据，再恢复备份，就像换到一台新手机，之后应用必须要求重新配对（`--check-restore`）；应用的日志里有错误则失败。Pull Request 与推送不拍图。手动触发的运行随后用单独的模拟器、对着装满官方插件的机器，以同样的方式配对应用，并顺带拍下[手机端 App 指南](../user/android.md)用的图（`--pictures`，见[截图](contributing.md#截图)）。这次运行若因为模拟器坏掉而失败——模拟器不再响应（比如进程已退出）、安卓因 `system_server` 结束而带着所有应用一起重启、System UI 或桌面没有响应、或没有任何网络能连上电脑（[`shared/scripts/phone-broken.sh`](../../../shared/scripts/phone-broken.sh)）——任务换一台新模拟器连同内存把它再跑一次。失败那次留下的东西在 `phone-e2e-android` 里的 `first-measurement`。配对对话框说电脑没有响应时（模拟器的网络还没起来就可能这样；点按信任之后、配对途中网络断开也一样），它关掉对话框并重新打开链接，一共最多试三次，并在输出里说明；若在它关掉之前提示已换成了信任对话框（慢模拟器会显示上一次尝试的提示），就直接在那里确认；若没有出现任何对话框（模拟器可能在链接重新打开之后才处理关闭提示的点按），就再打开一次链接。点按信任按钮 10 秒或更久之后连续两次读屏仍看到信任对话框时，它再点一次（一共最多点三次，与打开页面的点按一样）：读屏与点按之间，系统的对话框（比如桌面没有响应的提示）可能盖到应用上，截走这次点按。失败的运行会保留屏幕、应用的日志，以及设备对自己网络的说法。冷启动读不到内存时（比如应用在读数之前就结束了），会保留设备日志、屏幕与 `dumpsys activity exit-info` 的报告，错误信息给出应用进程最近一次结束的记录，以及安卓是否重启过。这次运行的冷启动测量是构件 `memory-android`；截图、应用日志、失败的证据、配对后的测量，以及五次冷启动的读数与每次完整的 `dumpsys meminfo` 报告，是构件 `phone-e2e-android`；拍下的图是构件 `phone-pictures`，只有手动触发的运行才有，指南用的就是这一份。
- 需要相机或键盘的流程排在测内存的运行之后，分成两个会话，各用单独的模拟器、对着单独的电脑运行，由 [`shared/scripts/phone-flows.sh`](../../../shared/scripts/phone-flows.sh) 驱动，这样测内存的运行保持原有的模拟器与选项（`-camera-back none`；它用 lavapipe 绘制，见[模拟器的渲染器](memory.md#模拟器的渲染器)），内存报告用来对比的内存也就保持原样。相机会话（`phone-flows.sh scan`，电脑 `flows-scan`）运行 `--check-live-scan 文件`：它的模拟器用 `-gpu swiftshader_indirect`（测内存的运行以前也这样，相机就是用它读出来的），并以 `-camera-back imagefile:文件` 启动，把该文件里的图片当作后置相机的画面，并在每次打开相机时重新读取该文件。前一步先在那里写一张 1280×960 像素的白色图片（模拟器启动时就要读这个文件），并问模拟器的 `-help-camera-back` 是否列出 `imagefile`：37.3 版的模拟器列出，36.5 版没有，不认识它的模拟器根本起不来。它保留这个回答和模拟器的版本；版本是从模拟器的包里读的（`emulator -version` 会启动 QEMU，而 QEMU 需要 `libpulse`，运行器上没有）。计划会话（`phone-flows.sh plan`，电脑 `flows-plan`）运行 `--check-plan` 与 `--check-palette`，手机像测内存的运行那样经深链配对：这两项检查与相机无关。它的电脑用 `phone-desktop.sh --remember` 启动，让假 vfox 记住计划添加的插件（`VFOX_PLUS_FAKE_STATE`）：撤销计划只拿掉它在前后两次读到的列表里看到计划多出来的东西，无状态的假 vfox 什么也不会让它看到。它的模拟器用拍图那一步的选项，即 `-gpu lavapipe` 与 `-camera-back none`，同一个系统镜像，并像那一步一样等启动排下的事情做完。此前，用 SwiftShader 绘制的两台模拟器，测内存的那台与驱动计划的那台，它们的 QEMU 进程都因 SIGSEGV 在 RenderThread 里结束，后一台是在计划检查进行到 63 秒时；计划会话改用 lavapipe 之后的三次运行里都没有崩，测内存的运行也改用了它（见[模拟器的渲染器](memory.md#模拟器的渲染器)）。`vfxtool measure-apk` 在每个会话里带各自的检查标志运行，这些检查排在它测量与检查的其他一切之后。每一项在日志里以 `START` 开头成行（`live scan:`、`plan:`、`palette:`），接着是 `PASS`，或 `FAIL:` 与原因。各项检查彼此独立：相机没有配对成功时，改用深链配对手机，排在它后面的检查照样运行，工具最后列出所有失败的检查。脚本把检查的行再打印一遍，把 `warning:` 行变成这次运行的注解，把每项检查如何结束写进 `results.tsv`，任何一项始终没有说 `PASS` 就让它自己的这一步失败。再有一步，不管会话怎么样都会运行，把三项检查列进运行摘要，合成一张表，写明每项在哪个会话、第几次尝试里结束，没有通过的项的原因，以及相机校准量到的结果，并在有检查没有通过或没有运行时失败：被超时停掉、或根本没有启动的会话没有留下结果，只有这一步会说出来。
- 会话的模拟器在运行中坏掉时（CI 的模拟器有时会这样），会话在一台新模拟器上再运行一次，两次尝试的文件互不覆盖。工具几秒内就能发现：adb 的命令以缺少设备的方式失败（`device 'emulator-5554' not found`、`device offline`、`error: closed`，或没有按时结束），随后隔两秒两次查看设备（`adb get-state`，以及在设备上运行一条命令），两次都找不到，运行就以 `the emulator no longer answers` 结束：之后的命令立即失败而不会真的运行，接下来的等待屏幕会让整个运行退出，不对已经不在的设备做任何复原，检查所在的那一项之后的检查不再运行（也不会改用链接配对手机），读设备日志最多 20 秒。连接断开一下、到第二次查看时又恢复，不算丢失。上一次运行里，计划检查一直等到那九十秒用完也等不到屏幕，命令面板又等了九十秒，读设备日志又花了四分钟：工具在崩溃之后六分钟才结束。脚本（`--report-broken`）随后问 [`phone-broken.sh`](../../../shared/scripts/phone-broken.sh)（并告诉它脚本开始的时间）模拟器是不是坏了：QEMU 进程在这之后因信号结束（`coredumpctl`，前面各步的模拟器的记录更早）、`adb get-state` 不说 `device`、模拟器不运行任何命令，或旧的规则成立（安卓重启、System UI 或启动器不响应、没有网络）；工具自己说的设备状况也算。这一步随后正常结束并用一条注解说明，把 `measure-again=true` 写进步骤输出，并在这次尝试的文件旁写下 `broke.txt`，下一步在一台新模拟器上再运行该会话（`--again`），只运行一次：第二次尝试无论因为什么失败，它的这一步都失败。第一次尝试的文件留在原处（`flows-scan`、`flows-plan`），第二次的放进 `flows-scan-again` 与 `flows-plan-again`，这样模拟器坏掉的证据与新模拟器做的事并排保存，摘要对每项检查写明它在哪个会话、第几次尝试里通过。
- 没有任何东西坏掉时，相机会话约三分钟（上一次运行里：模拟器启动约一分钟，相机读出码用了 30 秒，配对后应用的内存再读 40 秒），它的这一步限时 12 分钟：相机什么也读不到时，三次尝试最多再多七分钟。计划会话限时 18 分钟，这是估计：还没有一次运行看到它结束，运行摘要会写明每个会话的脚本用了多久。任务限时 100 分钟，是各步所允许时间的总和，按每台可能坏掉的模拟器都坏一次、再运行一次来算：第一台模拟器之前的各步 4 分钟（上一次运行用了 2 分钟），两次测内存的运行各 13 分钟（7 分 43 秒与 6 分 48 秒，这两步没有自己的超时），两次相机会话各 12 分钟，两次计划会话各 18 分钟，它们之后的各步 4 分钟，合计 94（`TestThePhoneJobHoldsItsWorstCase` 把 `phone.yml` 里的超时加起来，并要求任务上方的注释写着这个和）。没有任何东西坏掉的运行比以前多一台模拟器，约一分钟启动、再约一分钟配对。
- 会话失败时，每次尝试的屏幕、导出、应用的日志与相机的报告在构件 `phone-e2e-android` 的 `shots-of-the-flows-scan` 与 `shots-of-the-flows-plan` 里，第二次尝试的在 `shots-of-the-flows-scan-again` 与 `shots-of-the-flows-plan-again` 里；旁边是工具的日志（`flows-scan-measure-apk.log` 等）、桌面应用的日志（`desktop-flows-scan.log`）、每项检查如何结束（`flows-scan-results.tsv`）、模拟器为什么坏掉（`flows-scan-broke.txt`）、脚本用了多久（`flows-scan-seconds.txt`）、三项检查的表（`flows-summary.md`），以及模拟器启动前对后置相机的回答（`camera-help.txt`、`emulator-version.txt`）。相机检查通过时，`shots-of-the-flows-scan` 里的 `live-scan-camera.txt` 写着校准量到的是图片的哪一部分，以及相机读出的那个码放在图片的什么位置。相机的截图里有配对链接的二维码，那个链接只能用一次、五分钟有效，地址只有那台模拟器连得上。说明模拟器怎么结束的那一步在有步骤失败、或会话说它的模拟器坏了时运行：它打印运行器最近的核心转储，`coredumpctl info` 对最近一次的说明（80 行），以及内核日志里提到 QEMU 或段错误的行，并把模拟器写下的崩溃数据库（`/tmp/android-*` 下的 `emu-crash-*.db`）在不到 20 MB 时打成 `.tar.gz` 放进构件，更大时只列出来。
- 这三项检查做什么。`--check-live-scan 文件` 经相机配对手机，取代那条不用相机就把链接填好的深链。它先检查照片的读取（mygo 的 `camera.ReadCodes`，只有手机才有）：相机显示一个深底浅色的二维码（实时读取读不出它），工具点*拍照*（Photo）再点*拍摄*（Take the photo），信任对话框必须打开并写着该码的地址；对话框随后关闭，不配对（`photoread.go`；日志里是 `live scan: photo:`）。应用的预览只显示相机所得图片放大后的一部分（CI 的模拟器上，屏幕上 995×735 像素的预览只显示 1280×960 图片里约 718×531 像素，从 x 1、y 214 起：画在图片正中、540 像素宽的码被它截掉一块，第一次运行什么也没读到），而显示哪一部分取决于模拟器。所以要把码画进图片某个窗口的那次尝试，先让相机显示一张渐变图（红色是像素的 x 除以五，绿色是它的 y 除以四，蓝色恒为 128），拍下预览，用它的颜色拟合从屏幕到图片的映射（缩放加平移，坐标轴可以是正的、对调的或镜像的），把预览显示的那一部分当作窗口：日志里的 `calibration:` 行说明它在哪里，`live-scan-N-calibration.png` 是那张截图（没量成时还有导出 `.xml`）。接着工具向电脑要一个配对链接和网页界面为它画的二维码（SVG），把整个码画在窗口正中（每个模块是整数个像素，四周留白；第一次尝试至多占窗口较短边的 60%，第三次 80%），写到 `文件` 里（先写新文件再改名，模拟器不会读到半张图；留作 `live-scan-N-picture.png`），把相机权限授予应用（`pm grant`；失败时回答系统的对话框），点*拍照*（Photo），等应用在码进入取景时读到它、填好链接并询问是否信任这台电脑。预览一显示出画面（相机给出第一帧之前它是黑的），就保存它的截图（`live-scan-N-viewfinder.png`），日志写出码的黑色在屏幕上的位置和校准说它应在的位置；码碰到预览边缘或不在该在的地方时，加一条警告。第二次尝试不需要窗口：它的图片里码能放几个就放几个（225 像素的小块，每个模块五个像素），这样不管预览在哪里，里面都有完整的码；窗口量不出来的那次尝试（预览一直是黑的，或相机改了颜色）也用这样的图片，并带一条警告。对话框必须写着链接的地址，它显示的指纹必须与应用配对后记下的一致。45 秒内没有出现对话框，工具换一个新的码再试，一共最多三次，并保留模拟器对相机的说法，放在各次尝试的记录之后（`live-scan-camera.txt`；扫码通过时也会留下这个文件，里面只有各次尝试的记录）。`--check-plan` 在工具链的插件仓库里选 `deno`，打开预演，预览（必须说明添加 `deno`，并列出执行它的命令），应用，等它的任务完成，在提供撤销的提示里点*撤销*（Undo；提示只停留八秒）：任务列表随后必须有移除 `deno` 的任务。`--check-palette` 在总览上按 Ctrl+K（`adb shell input keycombination KEYCODE_CTRL_LEFT KEYCODE_K`；10 秒内没有打开，工具改点标题栏的按钮打开命令面板，并用一条警告说明，这并没有证明那个快捷键），输入 `install java 21`，必须出现*按名安装 java@21*（Install java@21 by name）；然后在应用的设置里把应用的屏幕语言切到中文（*界面语言*（Interface language）那一组，不是由电脑保存的应用语言），再打开命令面板输入 `plan`，必须出现*预演安装计划*而不是 *Preview a plan*，最后把语言切回去（检查失败时也一样）。`adb shell input text` 只能输入 ASCII，所以中文这一半输入的是条目里的英文词，而不是它的中文标题。
- `signing` 任务在 Windows 运行器上用发布用的脚本和它自己生成的密钥演练发布的签名（见[签名状态](#签名状态)）。`shared/scripts/sign-apk.ps1` 有改动时它也运行。

[`release.yml`](../../../.github/workflows/release.yml) 生成发布用的 APK 并签名（见[签名状态](#签名状态)）。[`memory.yml`](../../../.github/workflows/memory.yml) 在 `mygo` 或 `phone` 结束时报告 Pull Request 的内存（见[Pull Request 中的内存](memory.md#pull-request-中的内存)）。

## 维护者注记

- `vfxtool measure-apk` 查找应用显示与记录的文字，英文与简体中文都有：确认按钮的标签、电脑没有响应的提示与关闭它的按钮的标签、配对链接输入框的标签（`--check-input-type`）、四个标签页的标签、Java 发行版选择框及进入它的各标签（`--check-dialog-insets`，`insets.go`），“在用版本”地图、它打开的项目页与返回按钮的标签（`--check-map-tap`，`mapcheck.go`，里面还记着该项目在地图上的位置；`--check-back-after-recreation`，`recreation.go`，像拍图的运行那样打开插件仓库），以及配对时记下的那行日志（见 `shared/tooling/internal/measureapk/measureapk.go`）。拍图的那次运行还要找总览上在用版本的标题*在用版本*（In use）、它打开的那个 SDK 的行（`nodejs`）与该页上更新插件的按钮*更新*（Update）、工具链、插件仓库与添加插件对话框里的按钮*添加插件*（Add plugin）、*从来源添加*（Add from source）与*取消*（Cancel）、总览上安装项目所缺版本的按钮*补齐*（Install）与打开任务列表的按钮*全部任务*（All tasks），以及更新插件和安装版本的任务名称（在紧挨着它的 `pictures.go` 里）。`phone-flows.sh` 的流程还要找：配对页上的*拍照*（Photo）按钮、取景界面的提示、说明与按钮、信任对话框的标题、*地址*（Address）与*指纹*（Fingerprint）两行及它的按钮，以及关于相机的对话框（`--check-live-scan`，`livescan.go`）；带插件名的按钮*加入预演*（Add to plan）与*移出预演*（Remove from plan）、*预演（N）*（Plan (N)）、*预览*（Preview）与*应用*（Apply）、预览里的文字、任务的名称（*添加插件 deno*，撤销它时是*移除 deno*：手机端说的是这项操作本身）以及*已完成 1 条命令。*（1 command done.）与它的*撤销*（Undo）（`--check-plan`，`plancheck.go`）；还有标题*命令面板*（Command palette）、条目*按名安装 java@21*（Install java@21 by name）与*预演安装计划*（靠它在英文里有的 `plan` 一词找到）、标题栏的*搜索*（Search）按钮，以及设置里*界面语言*（Interface language）那一组和它的*简体中文*按钮（`--check-palette`，`palettecheck.go`）。改应用里的这些文字时，要与这些文件在同一次提交中一起改，否则测量失败。
- `mygo/phone/versions.env` 与 `mygo/go.mod` 钉住同一个 mygo 版本。`JAVA_VERSION` 跟随 mygo 为项目运行的 Gradle：只有连同能运行新 JDK 的 Gradle 的 mygo 一起升级时，才提高它。
- 不要手改 `mygo.json` 的 `version`：`vfxtool set-version` 会与 `mygo/VERSION` 一起写它。
