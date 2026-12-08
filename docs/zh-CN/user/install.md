# 安装 vfox-plus

> [English](../../en/user/install.md)

vfox-plus 靠 [vfox](https://vfox.dev/zh-hans/guides/quick-start.html) 干活，没有它不能工作：可以先装 vfox，也可以在
应用运行后让它安装（见[找不到 vfox 时](using.md#找不到-vfox-时)）。

## Linux

需要 GTK 4.14 或更高（Ubuntu 24.04、Debian 13 及之后的版本都有）、fontconfig 与字体，以及
vfox 1.1.0 或更高：

```sh
sudo apt install libgtk-4-1 fontconfig fonts-ubuntu fonts-noto-cjk
```

vfox-plus 无窗口运行时（[轻量模式](remote.md#轻量模式)）显示的托盘图标不需要单独的包：在 GNOME 上由 Shell 的
AppIndicator 扩展画出，Ubuntu 默认启用它。桌面不显示托盘图标时，vfox-plus 就没有托盘图标，其他照常。

从[最新的 GitHub release](https://github.com/version-fox/vfox-plus/releases/latest) 下载适合你电脑（amd64 或 arm64）的 `.deb` 或 `.tar.gz`，二选一（Ubuntu 26.04 装包，示例为 amd64）：

```sh
sudo apt install ./vfox-plus*_amd64.deb
vfox-plus
```

或把 `.tar.gz` 解到任意位置：它只新增一个文件夹 `vfox-plus-<version>-linux-x64`（arm64 上是
`-linux-arm64`），里面是程序与许可证；运行其中的程序（示例为 amd64）：

```sh
tar -xzf vfox-plus-<version>-linux-x64.tar.gz
./vfox-plus-<version>-linux-x64/vfox-plus
```

release 里每个 `.deb` 与 `.tar.gz` 都带有构建证明，它说明是本仓库的发布工作流构建了它。要核对下载的文件，
用 [GitHub CLI](https://cli.github.com/)：

```sh
gh attestation verify vfox-plus_<version>_amd64.deb --repo version-fox/vfox-plus
```

apt 与 dpkg 不检查它：构建证明说明的是，这个文件就是工作流构建出的那一个。

GitHub release 的 classic snap（amd64）则手动安装（strict 限制会挡住 vfox-plus 所驱动的工具链，
所以不上架商店）：

```sh
sudo snap install --dangerous --classic vfox-plus_*.snap
```

这个 snap 基于 core26 基础（Ubuntu 26.04），第一次安装时 snapd 会把它一并装上。
它是经典 snap，运行在系统的库上：和 `.tar.gz` 一样，需要上面要求的 GTK 4。
旁加载的 snap 不会自动更新：新版本下载新的 `.snap`，同样命令再装一次。

vfox-plus 是桌面应用：不接受任何参数，需要桌面会话来显示窗口。想同时在手机上用，
在它的设置里允许其他设备（见[其他设备与轻量模式](remote.md)）；浏览器通过[网关](gateway.md)连接它。

## Windows 11

从[最新的 GitHub release](https://github.com/version-fox/vfox-plus/releases/latest) 下载 `.msixbundle`，用要使用它的账户的 PowerShell 安装。不需要管理员权限：`Add-AppxPackage` 把包安装给运行它的账户，所以在用另一个管理员账户提权的 shell 里运行，包会装给那个账户：

```powershell
Add-AppxPackage -Path .\vfox-plus_<version>.msixbundle
```

bundle 由 Windows 信任的证书签名，所以不需要 `-AllowUnsigned`。签名发布之前的版本发布者不同，因而是另一个包，
会与新版本并存：先把它卸载。查看已安装的包，并卸载其中一个：

```powershell
Get-AppxPackage -Name dev.vfox.VfoxPlus | Select-Object PackageFullName, Publisher
Remove-AppxPackage -Package <PackageFullName>
```

## 更新

应用启动时会查找较新的 release，也可以在设置（应用更新）里手动检查。有新版本时，“下载”会取回
更新你这份应用所用的文件，具体取决于它是怎么安装的，应用自己不安装任何东西：

| 安装来源 | 下载的文件 |
| --- | --- |
| `.deb`（程序是 `/usr/lib/vfox-plus/vfox-plus`） | 适合你处理器的 `.deb` |
| snap | `.snap`（amd64） |
| `.tar.gz`，或 Linux 上的其他拷贝 | 适合你处理器的 `.tar.gz` |
| Windows 11 | 适合你处理器的 `.msix`，没有则用 `.msixbundle` |

不会给一份应用下载另一种类型的文件，否则会在旁边再装出第二份。release 里没有你这种类型的文件时，只提供它的页面。
下载的文件会按 GitHub 为它公布的 sha256 摘要核对（走更新镜像也一样），并以它自己的名字保存——`apt`、
`snap` 和 Windows 都靠名字认文件——放在临时目录下新建的、只有你能进入的文件夹里。设置页显示这个路径，
“复制”把它放进剪贴板：照上文的方法安装，把其中的路径换成这个路径，例如：

```sh
sudo apt install /tmp/vfox-plus-update-<数字>/vfox-plus_<version>_amd64.deb
```

`.tar.gz` 则解压到旧版本所在的位置。

## 安卓

从[最新的 GitHub release](https://github.com/version-fox/vfox-plus/releases/latest) 下载 `vfox-plus_<版本>.apk` 到手机，打开它，并在安卓提示时允许安装。这个 APK 用本项目的发布密钥签名，每个版本都是同一把：新版本直接装在旧版本上，数据与和 PC 的配对都保留。（它所取代的旧安卓客户端用另一种形式保存配对，所以第一次装在它上面之后需要重新配对：见[手机端 App](android.md#安装)。）用别的密钥签名的 APK（例如开发构建）不能装在它上面：要先卸载它，这会忘记与 PC 的配对。要从电脑安装，先开启 USB 调试，再运行 `adb install -r vfox-plus_<版本>.apk`。

然后与 PC 上的 vfox-plus 配对，见[手机端 App](android.md)。

## Docker

Docker 镜像是[网关](gateway.md)：它把某台电脑上运行着的 vfox-plus 的网页界面，显示给
与它配对的浏览器。镜像里没有 vfox，也没有窗口，所以它不能代替上面的安装。从仓库构建（暂未发布）并
运行：

```sh
docker build -f mygo/Dockerfile -t vfox-plus-gateway mygo
docker run --rm -p 8080:8080 vfox-plus-gateway
```
