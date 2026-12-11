# 共享沙箱

> [English](../../en/dev/sandbox.md)

实现共用的 Docker 沙箱部分。沙箱在一次性容器跑 CI 检查、端到端测试与打包，
本机什么都不变：工具链与缓存不动，测试者的 vfox 安装与家目录不动。

| 文件 | 职责 |
| --- | --- |
| [`base.Dockerfile`](../../../shared/sandbox/base.Dockerfile) | 基础镜像：Ubuntu 26.04、虚拟显示器、字体、Debian 打包工具、锁定的 vfox 与非特权用户 `tester` |
| [`../../mygo/sandbox/Dockerfile`](../../../mygo/sandbox/Dockerfile) | 应用的沙箱镜像，基于基础镜像：GTK 4、锁定版本的 Go 与 golangci-lint |
| [`gnome.Dockerfile`](../../../shared/sandbox/gnome.Dockerfile) | 没有屏幕的 GNOME Shell（Ubuntu 的，带它的 AppIndicator 扩展、Yaru 主题、Ubuntu 会话的设置，以及 GTK 4 经由取得这些设置的设置门户）与非特权用户 `tester` 的镜像，`vfxtool gnome-session` 在其中运行托盘图标的端到端场景（CI 的 `tray-gnome` 任务），`vfxtool sandbox screenshots` 在其中拍文档的图。它不是实现的沙箱镜像：由 `vfxtool sandbox screenshots` 构建，构建产物与 vfxtool 以挂载方式放进去 |
| [`../tooling/internal/sandbox`](../../../shared/tooling/internal/sandbox) | 宿主侧（`vfxtool sandbox`）：构建镜像、在容器跑任务、跑安装测试 |
| [`../tooling/internal/runtask`](../../../shared/tooling/internal/runtask) | 容器侧（`vfxtool runtask`）：复制仓库、以 `tester` 跑命令、发布结果、启动虚拟显示器、冒烟测试与安装测试包 |

## 沙箱如何工作

- 镜像在基础镜像上分层。标签取 Dockerfile（它按摘要指定从中复制 Go 与 golangci-lint 的镜像）、
  锁定版本（`mygo/versions.env`）、vfxtool 源码与父镜像的哈希，一变即重建。基础镜像的标签取它的
  Dockerfile（它写明下载的 vfox 发布文件，并用 `ADD --checksum` 对照校验和）、Dockerfile 从仓库复制的
  文件（现在没有）、vfxtool 源码的哈希与 vfox 的版本，所以其中任何一个的改动都由下一次运行来试，
  而不是沿用仍是旧样子的镜像。
- 界面普查（`vfxtool sandbox census <组>`，以及 `all`）与 CI 的作业一样用 `-v` 运行它的测试，
  没有画出任何屏幕就失败：对 `go test` 来说，匹配不到任何测试的模式也算通过。
- 各任务运行的就是 CI 的作业运行的东西：`check` 对应 `mygo.yml` 的 `lint` 与 `unit` 作业以及
  `repository.yml` 对 vfxtool 的检查，`build`、`e2e`、`measure` 与 `package` 对应 `build` 与
  `windows-builds` 作业，普查对应 Linux 上的普查作业。vfxtool 的测试
  `TestTheTasksRunWhatTheJobsOfCIRun` 用替身代替每个任务启动的程序来运行它，读取这些作业的脚本，
  一方运行了另一方没有运行的命令就失败，除非写明沙箱为何做不到（snap 需要 snapd，网页界面需要
  Node.js，以及 Docker 的容器），或 CI 为何不做。
- 每个任务在新容器跑，仓库只读挂载于 `/src`，复制后以 `tester` 在副本工作。结果进
  `dist/sandbox/mygo/<任务>/`。
- 任务先删上一次运行的结果。rootless Docker 下 `tester` 写的文件属于宿主机上的从属用户，
  你无权删除；此时由镜像的一次性容器代删（容器里的 root 可以）。`vfxtool sandbox clean`
  在删镜像之前先这样清结果。
- `deps` 任务联网把依赖下载到 Docker 卷（Go 模块缓存与图标的 npm 包）；检查、测试与构建断网跑
  （`--network none`）。
- 文档的图不在那个没有桌面的镜像里拍：`vfxtool sandbox screenshots` 先在其中构建端到端应用与静态的
  `vfxtool`（任务 `screenshots-build`，与其他任务一样断网），再在 `gnome.Dockerfile` 的容器里拍，桌面的浅色样式与
  深色样式各一个容器；容器只读地看到仓库与构建产物，没有网络，图写到 `dist/sandbox/mygo/screenshots/`（见[截图](contributing.md#截图)）。
  `vfxtool sandbox clean` 也会删除这个镜像。
- 安装测试把 `.deb` 装入干净 `ubuntu:26.04` 容器，下载声明的依赖，在此启动应用：
  GUI 工具包部分库运行时加载，`ldd` 看不见，只有干净系统能证明依赖完备。

## 命令

`vfxtool sandbox` 至少接受 `check`、`e2e`、`package`、`all`、`measure`、`screenshots`、
`shell`、`image`、`clean`；用法文本列出各自作用。默认服务器慢时设 `SANDBOX_UBUNTU_MIRROR`
（如 `http://mirrors.aliyun.com/ubuntu/`）及实现的镜像变量如 `SANDBOX_GOPROXY` 与 `SANDBOX_NPM_REGISTRY`。
