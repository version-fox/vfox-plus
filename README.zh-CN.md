<div align="center">

<img src="shared/packaging/linux/dev.vfox.VfoxPlus.svg" width="128" height="128" alt="vfox+ 图标：靛蓝底板上 vfox 标志里的狐狸">

# vfox-plus

[English](README.md)

[vfox](https://vfox.dev)（跨平台版本管理器）的图形化前端，遵循
[Material 3 Expressive](https://m3.material.io/) 设计语言。

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/vfox-plus)

</div>

文档在 [`docs/`](docs/zh-CN/user/index.md)，先按语言、再按受众分类：

| | English | 简体中文 |
| --- | --- | --- |
| 用户指南 | [docs/en/user/index.md](docs/en/user/index.md) | [docs/zh-CN/user/index.md](docs/zh-CN/user/index.md) |
| 开发者规约 | [docs/en/dev/architecture.md](docs/en/dev/architecture.md) | [docs/zh-CN/dev/architecture.md](docs/zh-CN/dev/architecture.md) |
| 贡献指南 | [docs/en/dev/contributing.md](docs/en/dev/contributing.md) | [docs/zh-CN/dev/contributing.md](docs/zh-CN/dev/contributing.md) |
| 发布版本 | [docs/en/dev/contributing.md#release](docs/en/dev/contributing.md#release) | [docs/zh-CN/dev/contributing.md#发布](docs/zh-CN/dev/contributing.md#发布) |

从[用户指南](docs/zh-CN/user/index.md)（[English](docs/en/user/index.md)）开始：
功能、[安装](docs/zh-CN/user/install.md)、[使用](docs/zh-CN/user/using.md)、
[其他设备](docs/zh-CN/user/remote.md)、[手机端 App](docs/zh-CN/user/android.md) 与
[网关](docs/zh-CN/user/gateway.md)（Docker）。

## 截图

![vfox+ 总览：需要处理的事项与在用版本地图](https://basepic.com/aCAPYMcu/zh-overview.png)

| 项目与它的 `.vfox.toml` 要求的版本 | 深色主题的总览 |
| --- | --- |
| ![项目列表与其中一个项目要求的版本](https://basepic.com/JWQxSpnQ/zh-projects.png) | ![深色主题的总览](https://basepic.com/AdJ7LiK3/dark-overview.png) |

| WSL 发行版与开发容器 | 安装的传送带 |
| --- | --- |
| ![vfox 的运行环境：这台电脑、WSL 发行版、开发容器与 SSH 主机](https://basepic.com/wmc5DQ3S/environments.png) | ![传送带上正在安装的版本与排队的另一个](https://basepic.com/2wW6iYZh/conveyor.png) |

| 某 SDK 的已安装版本 | 可安装版本（深色主题） |
| --- | --- |
| ![已安装的 nodejs 版本](https://basepic.com/3Sqr2NTd/toolchain.png) | ![可安装的 nodejs 版本，深色主题](https://basepic.com/PJxDML3T/dark-download.png) |

| 正在安装 | 可跟随、可取消的任务 |
| --- | --- |
| ![正在安装 nodejs 版本](https://basepic.com/ZhM2wnK3/installing.png) | ![任务](https://basepic.com/XKpEtxyx/tasks.png) |

| 插件仓库 | 设置 |
| --- | --- |
| ![插件](https://basepic.com/qkTLsJgr/plugins.png) | ![设置](https://basepic.com/Luy2WE2k/zh-settings.png) |

| 窄窗口的总览 | 窄窗口 SDK 页 |
| --- | --- |
| ![窄窗口的总览](https://basepic.com/gxajniDv/compact-overview.png) | ![窄窗口 SDK 页](https://basepic.com/EVhKxtPu/compact-detail.png) |

| 选择要列出的 Java 发行版 | Temurin，用 Chip 筛选长期支持版 |
| --- | --- |
| ![Java 的发行版](https://basepic.com/mb9AFheW/java-choose.png) | ![Temurin 的长期支持版](https://basepic.com/v9HRHtdA/java-temurin.png) |

| Flutter 的通道与架构 | Node.js 的选项 |
| --- | --- |
| ![稳定通道的 Flutter 版本](https://basepic.com/2WWYrmsk/flutter-available.png) | ![Node.js 的选项](https://basepic.com/6jHH7rPc/options.png) |

| 浏览器里的网页界面 |
| --- |
| ![宽窗口里网页界面的总览](https://basepic.com/tL2qQbjg/web-wide-overview.png) |

| 手机上的网页界面 | 网页界面里的项目 | 网页界面里的 Java |
| --- | --- | --- |
| ![手机上网页界面的总览](https://basepic.com/iKvygww5/webapp-zh.png) | ![手机上网页界面里的项目](https://basepic.com/eQRmbgKk/web-phone-zh-project.png) | ![网页界面里的 Temurin 长期支持版](https://basepic.com/M2fnfbEZ/web-phone-zh-java-temurin.png) |

| 安卓 App | 它的项目 | 一个插件 |
| --- | --- | --- |
| ![安卓 App 的总览](https://basepic.com/xvYcxBQe/android-overview.png) | ![安卓 App 里的项目](https://basepic.com/sfvvYZYT/android-projects.png) | ![安卓 App 里插件的页面](https://basepic.com/iKak42wr/android-sdk.png) |

## 许可证

vfox-plus 采用 [Apache License 2.0](LICENSE)。Material Symbols 由 Google 以
Apache License 2.0 授权。
