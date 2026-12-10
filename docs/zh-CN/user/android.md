# 手机端 App

> [English](../../en/user/android.md)

手机端 App 用手机操控 PC 上的 vfox-plus。它是安卓原生应用，在手机上名为 vfox+：它不是窗口里的网页，
而是自己绘制界面，并直接调用 PC 上的 vfox-plus，所以 PC 上要开启*其他设备*。界面里指向其他网站的链接
（如插件主页）会在手机的浏览器里打开。

## 安装

按[安装](install.md#安卓)所说，安装最新 GitHub release 中的 `.apk`。手机端 App 的包名是
`dev.vfox.vfoxplus`，与之前在窗口里显示网页界面的安卓客户端相同。手机端 App 不会接手那个客户端保存的
东西，所以替换那个客户端之后需要重新配对手机。如果安卓拒绝在那个客户端上覆盖安装，先卸载它。

## 配对手机

手机需要能到达 PC：同一 Wi-Fi，或其他网络路由。

1. 在 PC 上打开 vfox-plus，进入*设置 → 其他设备*，打开*其他设备*，并在随后的询问中点**允许**（Allow）。
2. 在 PC 的防火墙中放行其他设备的端口（默认 8369）。
3. 在 PC 上点*配对手机*旁的**显示二维码**（Show code）。PC 会显示一个二维码和它的链接；点**复制链接**
   （Copy link）即可复制链接。
4. 在手机上打开 vfox+。配对界面有三种获取链接的方式，并排放着。

   **拍照**（Photo）用相机拍下二维码。安卓会请求一次相机权限。如果拒绝，App 会提示*相机权限未开启*，
   并提供**打开设置**（Open settings），或改为选择图片。把相机对准二维码，点**拍摄**（Take the photo）。

   **相册**（Picture）从手机的相册中选一张二维码图片。只能读取 PNG 与 JPEG 图片。

   **粘贴**（Paste）粘贴你复制的链接，然后点**连接**（Connect）。也可以把链接输入或粘贴到*配对链接*
   （Pairing link）输入框里，再点**连接**。

   拍照或选图之后不需要点**连接**：App 读到二维码后就立即检查 PC。

5. App 检查 PC 后显示*信任这台电脑吗？*（Trust this computer?），并给出链接里的地址与 PC 证书的 SHA-256
   指纹。确认这个地址是你 PC 的地址，并把指纹与 PC 上*设置 → 其他设备*里*证书*（Certificate）一项下显示的
   SHA-256 指纹核对。手机若已经配对了另一台 PC，一行红字会说明这不是那台 PC，配对会替换它。
6. 只有地址是你 PC 的、两个指纹也一致时，才点**信任并配对**（Trust and pair）。App 会保存 PC 的地址与指纹；证书若不是安卓
   本来就信任的，还会固定它：此后只接受这个证书，拒绝任何其他证书。

截图用的是英文界面。

| 配对界面 | 询问是否信任这台电脑 |
| --- | --- |
| ![手机端 App 的配对界面（英文界面）：配对链接输入框，以及 Paste、Photo、Picture 三个按钮](https://basepic.com/rdHQH5Ky/android-pairing.png) | ![询问是否信任这台电脑的对话框：PC 证书的指纹，以及 Cancel 与 Trust and pair 两个按钮](https://basepic.com/cd84wMwv/android-trust.png) |

链接一次性有效，五分钟后过期。如果 App 提示链接无效、已使用或已过期，请在 PC 上重新生成。链接若是在手机的
浏览器里打开的（例如手机自带的相机 App 从二维码里读出链接后打开它），不会配对任何东西：页面会提示把它粘贴到 App 里，
在那里它仍然可用。

深链 `vfoxplus://pair?link=…` 会打开配对界面并填入链接，同样去检查 PC。它不会自行配对：仍需确认地址、核对指纹，
并点**信任并配对**。不是你自己生成的链接，例如来自网页或消息的，也可以为任何一台电脑打开这个询问：
地址不是你 PC 的，就点**取消**。

## 四个目的地

底部栏有四个目的地，与桌面应用相同：**总览**（Overview）、**项目**（Projects）、**工具链**（Toolchain）与
**设置**（Settings）。有任务在运行、排队或失败时，它们上方的任务条会说明，点它打开任务列表。它们显示的内容与桌面应用相同，
差别见[与桌面应用的区别](#与桌面应用的区别)。

| 总览 | 项目 | 工具链 | 设置 |
| --- | --- | --- | --- |
| ![手机端 App 的总览](https://basepic.com/xvYcxBQe/android-overview.png) | ![手机端 App 的项目页](https://basepic.com/sfvvYZYT/android-projects.png) | ![手机端 App 的工具链](https://basepic.com/Z9zTFB9j/android-toolchain.png) | ![手机端 App 的设置](https://basepic.com/PxeXfE9B/android-settings.png) |

电脑或它的发行版、容器、主机上没有 vfox、vfox 无法运行或低于 1.1.0 时，App 提供**安装 vfox**（Install vfox）或
**更新 vfox**（Update vfox），由电脑像[桌面应用那样](using.md#找不到-vfox-时)完成（电脑上的 vfox+ 足够新时）。

**总览**显示 vfox 的版本与刷新按钮；**进行中**（Activity）画出正在安装的版本及 vfox 所在阶段（解析、下载、校验、解压），
画法由页眉选择（**传送带** Conveyor、**轨道仪表** Orbit、**织机** Loom、**船闸** Locks 或**节拍** Rhythm），下面是排队与运行
中的任务；**待处理**（Needs attention）列出缺版本的项目（带**补齐**（Install））、电脑上 vfox 尚未管理的 SDK（带**查看**
（View），打开**电脑上的 SDK**（SDKs on the computer）页面：按 SDK 列出其他工具安装的版本，可按来源筛选，点**链接**
（Link），插件未添加时点**添加并链接**（Add and link），也可以多选后点**链接所选**（Link N selected）；目录里还装着其他程序
的安装，在插件添加后提供**用 vfox 安装**（Install with vfox）），以及健康检查的结果（最严重的在前，其余点**显示全部**（Show all）查看），各带能做的操作，如**重装**（Reinstall）、**纳入**
（Adopt）或**取消链接**（Unlink），点开看改了什么。每项末尾有一个对勾，**标为已读**（Mark as read），在你已经知道时点它：这一项立刻离开列表，随后的提示条带**撤销**（Undo）；
**全部标为已读**（Mark all as read）把所有未读的标掉，**全部通知**（All notices）打开所有需要你关注过的事以及后来怎样了，[同桌面端那样](using.md#通知)分未读、已读、已解决三组，标记记在电脑上，所以在手机上标的，电脑和浏览器里也是标过的。
接着是**在用版本**（In use），项目、它们使用的版本与插件组成的河流地图，也可以
换成**列表**（List）：每个 SDK 的全局版本与每个项目用到的版本。左右拖动地图或传送带可以转动它，点地图上的节点打开它代表的
东西。下面的**终端**（Terminals）列出电脑上的各种 Shell 以及是否激活了 vfox；展开一个查看激活命令并点**复制**（Copy）。
Clink 另有**获取 clink_vfox.lua**（Get clink_vfox.lua）。它下面的**更多终端**（More shells）列出 vfox 支持而电脑上没有的终端：
**下载**（Download）在手机上打开官方页面，**复制**（Copy）复制安装命令，到电脑上运行。电脑上的 vfox+ 较旧时显示**在终端中使用这些版本**（Use the versions
in a terminal），按所选 Shell 说明。没有任务在运行时，**最近任务**（Recent tasks）列出最后三个，**全部任务**（All tasks）打开
全部。

**项目**列出由 `.vfox.toml` 指定所用版本的文件夹，在电脑上添加；**添加项目**（Add project）提供电脑上开发容器的项目。
项目页写出文件要求的每个版本以及补救办法：**安装**（Install）、**使用**（Use）名称所指的某个已安装版本，或用**补齐缺失**
（Install missing）安装所有靠安装能补上的版本。**添加工具**（Add tool）把某个插件的已安装版本固定到项目里，工具菜单里的**从项目中移除**
（Remove from project）再把它删掉，刷新按钮重新读取文件。**从列表移除**（Remove from list）立刻忘掉添加过的项目，事先不问，文件保留，随后提示条里的**撤销**（Undo）把它放回来。

**工具链**列出已安装的插件及其当前版本，并可搜索；**全部更新**（Update all）更新它们，**添加插件**（Add plugin）打开
插件仓库。在仓库里搜索，用**全部**（All）、**官方**（Official）或**社区**（Community）筛选，在某个插件上点**添加**
（Add）；每张卡片上的**主页**（Homepage）按钮会在浏览器里打开插件主页。**从来源添加**（Add from source）按来源
地址（*Source URL*，来源地址）添加插件，别名可选。同一个对话框里的**上传并添加**（Upload & add）下面，**选择文件**
（Choose a file）会打开手机的文件选择器：选一个不超过 32 MiB 的 `.zip` 压缩包或 `.lua` 脚本，App 把它发给 PC，由 PC
按它添加插件，别名用你填写的那个。别的文件会被立即拒绝。

点开一个插件进入它的页面。**添加版本**（Add version）下载版本，**链接本机已有…**（Link one on this computer…）
把 PC 上已有的 SDK 纳入 vfox-plus，**按名称安装…**（Install by name…）安装下载列表里没有的版本。能在 PC 上查找
SDK 的插件，会把找到的列在**本机发现**（Found on this computer）下，每个带**链接**（Link），其他工具安装的也一并列出。**版本**（Versions）页签
列出已安装版本，带**全局**（Global）、使用它的项目、**链接**（Linked）或它所复制的版本等标签；每个版本可以**设为全局**
（Use globally）、**重装**（Reinstall）、**命名别名**（Name alias）或**卸载**（Uninstall）。**选项**（Options）页签只在
插件有选项时出现，包含**插件变量**（Plugin variables，每项都有**更改**（Change））、**版本文件**（Version files）、
**别名**（Aliases，每个都可以**删除别名**（Remove alias））、**须知**（Notes）与**文档**（Documentation）。下载版本
时可以搜索可安装版本，用列表上方的筛选 Chip 收窄，再**安装**（Install）或**安装并使用**（Install and use）。

任务列表列出 PC 上以任务运行的操作及其状态。点开一条任务即可看到它的输出，然后用**取消**（Cancel）、**重试**
（Retry）、**完整日志**（Full log）或**复制日志**（Copy log）。**清除已完成**（Clear finished）会忘掉已完成的任务。
排队或运行中的任务结束时会有消息提示，并带**查看**（View）按钮；正在看任务列表时不提示成功，任务条显示的失败也不再提示。失败的消息会一直保留，直到你关闭它。

发送你所填内容的对话框（按名称安装、链接文件夹、命名别名、添加插件、修改配置项或变量）会一直开着，直到 PC 接受。PC
拒绝时，会在第一个输入框下说明原因，对话框保留你填的内容。App 用自己的界面语言说出原因；它不认识的原因（例如 vfox 给出的）
则是 PC 的原话，即英文。没有对话框的修改被 PC 拒绝时，会以同样的方式用一条消息说明原因。
对话框与手机当前显示的内容不再对应时也会关闭：它所针对的环境已不存在、手机与另一台 PC 配对，或 PC 不再接受这台手机。

卸载版本和移除插件都会先询问，并写明会丢掉什么：插件名，卸载时还有版本号，并说明文件会被删除；若是正在使用的版本，则说明
vfox 会切换到另一个已安装的版本（如有）；移除插件时写明会一并删除多少个已安装的版本。有任务在排队或运行的版本，操作按钮的位置
显示加载指示；下载版本的列表里，正在安装的版本显示安装进度和取消按钮。

| 插件页面 | 添加插件 | 任务 |
| --- | --- | --- |
| ![nodejs 页面与已安装版本](https://basepic.com/iKak42wr/android-sdk.png) | ![从来源或文件添加插件的对话框](https://basepic.com/Xf9TqQ2y/android-add-plugin.png) | ![任务列表](https://basepic.com/8VL5Gjr4/android-tasks.png) |

**设置**从上到下有以下几节：

- **这台手机**（This phone）：*已连接到*（Connected to）PC 的地址，有**断开连接**（Disconnect），以及
  **配对新链接**（Pair a new link）。
- **连接**（Connections）：**其他设备**（Other devices）开关。打开时会询问*允许其他设备？*（Allow other
  devices?），点**允许**（Allow）；关闭时会询问*停止其他设备的访问？*（Stop other devices?），点**停止**
  （Stop）：这台手机会断开，所有已配对的设备也一样，它们都需要重新配对。然后是**端口**（Port）输入框、
  **配对手机**（Pair a phone）及其**显示二维码**
  （Show code，为另一台设备显示配对链接的二维码）、**轻量模式**（Lightweight mode），以及**退出 vfox+**
  （Quit vfox+）。退出前会要求用**退出**（Quit）确认；它会结束 PC 上的 vfox-plus，断开所有设备，并取消
  正在运行的任务。

  填入另一个端口后，按回车或离开输入框，会询问*改用端口 9000？*（Use port 9000?）：这台手机和所有已配对的
  设备都需要用新链接重新配对。点**更改端口**（Change port）继续，PC 改好端口后手机会显示配对页。PC 无法使用的端口
  （例如已被别的程序占用）会被拒绝：输入框会说明原因，并恢复为 PC 当前的端口。端口范围 1024 到 65535
  只在你填的不是端口时才会提示。
- **应用**（Application）：**vfox 可执行文件**（vfox executable）、**应用语言**（Application language，
  由 PC 保存）与**界面语言**（Interface language，只改变这台手机的界面）。两者都有*跟随系统*（system）、
  *English* 与*简体中文*。然后是**环境变量**（Environment variables），每行一个 `KEY=value`。vfox 可执行文件
  和环境变量决定 vfox-plus 在 PC 上运行哪个程序，所以 App 按 PC 上的样子显示它们，并注明*请在电脑上修改。*
  （Change this on the computer.），只有 PC 上 vfox-plus 的设置才能修改它们（见[其他设备](remote.md#其他设备)）。
  PC 没有指定 vfox 时，App 显示*自动检测*（Detected automatically）；没有变量时显示*无*（None）。插件的镜像仍可在
  手机上设置，在插件的选项里。
- **vfox 配置**（vfox config）：PC 上 vfox 的设置。打开某一项的**操作**（Actions）菜单，选**修改**（Edit）
  来更改它，或选**重置**（Reset）来删除它。
- **关于**（About）：**开源许可**（Open-source licenses）打开这个 App 所用全部组成部分的许可证：
  Go 模块与标准库、移植的代码、图标，以及 AndroidX、CameraX、ZXing 等 Android 的 Java 与 Kotlin 库。

App 跟随手机的深色主题；文字大小与动效跟随系统设置。

| 深色主题的配对界面 | 深色主题的总览 |
| --- | --- |
| ![深色主题下手机端 App 的配对界面](https://basepic.com/XWTXhXAq/android-dark-pairing.png) | ![深色主题下手机端 App 的总览](https://basepic.com/XAiNg7CA/android-dark-overview.png) |

## 手机无法连到 PC 时

如果手机与 PC 断开，App 会继续尝试。PC 拒绝连接，或它的地址没有应答时，大约十秒内就会放弃这次连接；原本已建立的连接
不声不响地中断（比如 Wi-Fi 掉线、PC 休眠或 vfox+ 卡住）时，大约一分钟后才会发现。之后顶部会出现一条提示：“电脑没有响应。请检查网络，
并确认电脑上的 vfox+ 正在运行。”并提供**重试**（Retry）。

会话结束后，配对界面会显示*需要重新配对*（This phone must pair again）。这发生在 PC 上的 vfox-plus 重新启动
之后、关闭*其他设备*之后、手机在 PC 上被撤销之后，以及 24 小时的会话到期之后。常用的手机不会让会话到期：应用每次启动或回到前台时
都会给会话续期，开着的时候每六小时再续一次，所以每天打开一次的手机一直保持配对。比应用更旧的 vfox-plus 不能续期，会话一天后就会结束，
所以请让两者保持同一个版本。从备份恢复应用的手机（包括换的新手机）也会要求重新配对：
备份里有保存的 PC，但没有任何能用来登录的内容。在 PC 上复制新链接，然后在配对界面点**粘贴**
（Paste），再点**连接**（Connect）。

如果 PC 的证书变了，App 会拒绝连接，并显示*电脑的证书已经改变*（The computer's certificate changed）。
重新配对之前，按第 5 步在 PC 的设置里核对指纹。

## 与桌面应用的区别

- **相机**拍下二维码，不是实时扫描。
- **项目**在电脑上添加（开发容器的文件夹除外），手机也不能复制安装路径。
- **终端**在电脑上激活：手机只复制激活命令。
- **SSH 主机**在 PC 上添加、编辑和移除；手机可连接它们。OpenSSH 需要密码或验证码时，提示会显示在 PC 上，回答不会发送到手机。
- **证书、公网地址与公网隧道**只在 PC 上设置。
- **断开连接**只在这台手机上忘记 PC。PC 上的会话会保持到 24 小时后过期，除非你在 PC 上撤销这台手机
  （*设置 → 其他设备 → 已配对设备*，列表里它显示为手机，带着它的型号，比如 *Pixel 9*）；PC 自己不会撤销它。
