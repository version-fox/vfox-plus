# 共享资源

> [English](../../en/dev/shared-resources.md)

vfox-plus 使用的资源。构建与测试从这里取用它们（`vfxtool prepare` 把应用要嵌入的放进 git 忽略的 `mygo/assets`），
所以每份在仓库里只存在一处。

| 路径 | 内容 | 规约 |
| --- | --- | --- |
| [`i18n/`](../../../shared/i18n) | ARB（带 ICU 消息的 JSON）翻译目录：`app_en.arb`（模板）与 `app_zh.arb`。 | [国际化](i18n.md) |
| [`icons.json`](../../../shared/icons.json) | 界面使用的 Material Symbols Rounded 图标，按含义命名，以及 `vfxtool prepare` 从中切出 SVG 的 npm 包（版本与校验和）。 | [图标](design-system.md#图标) |
| [`profile/`](../../../shared/profile) | version-fox 组织插件的配置档案（`plugins/`）、[格式](../../../shared/profile/schema.json)与 `vfxtool profile index` 生成的在线目录索引。`vfxtool prepare` 把档案复制进应用。 | [插件配置档案](profiles.md) |
| [`fixtures/`](../../../shared/fixtures) | 捕获的 vfox 输出与期望解析结果，`vfxtool capture` 捕获。 | [vfox 输出夹具](fixtures.md)、[vfox CLI 契约](vfox-cli-contract.md) |
| [`test-plugin/`](../../../shared/test-plugin) | 对真实 vfox 做端到端测试的离线 vfox 插件，及下载它的本地服务器协议。 | [离线测试插件](test-plugin.md)、[对真实 vfox 测试](vfox-cli-contract.md#对真实-vfox-测试) |
| [`packaging/linux/`](../../../shared/packaging/linux) | 应用的桌面入口、AppStream 元数据与图标，`vfxtool build-deb` 打包为 `.deb` 与 `.tar.gz`。 | [打包](implementation-mygo.md#打包) |
| [`packaging/windows/`](../../../shared/packaging/windows) | 应用的 MSIX 清单、徽标与 bundle 布局，`vfxtool build-msix` 为 Windows 11 打包为 `.msix` 与 `.msixbundle`，发布时签名。 | [Windows 打包（MSIX）](packaging-windows.md)、[打包](implementation-mygo.md#打包) |
| [`scripts/`](../../../shared/scripts) | 工作流运行的脚本：应用的单元测试（`test-mygo.sh`，沙箱也运行它）、Android SDK 的软件包、手机端应用的构建（`android-build.sh`，连同在 CI 里让 Gradle 从镜像读取 Maven Central 的初始化脚本）与 APK 的签名，以及它在模拟器上的运行。 | [持续集成](contributing.md#持续集成)、[手机端应用的持续集成](packaging-android.md#持续集成) |
| [`tooling/`](../../../shared/tooling) | `vfxtool`：构建、测试、测量并打包应用的 Go 工具：许可证收集、端到端运行器、内存测量、截图、离线测试服务器、Debian 与 MSIX 打包器、沙箱，以及对文档、CI 与发布的检查。不带命令运行时，它列出自己的命令。 | [图标](design-system.md#图标)、[如何测量](memory.md#如何测量) |
| [`sandbox/`](../../../shared/sandbox) | 实现的 Docker 沙箱的基础镜像（`vfxtool sandbox` 驱动）。 | [共享沙箱](sandbox.md) |

改动这里影响应用：跑其测试。
