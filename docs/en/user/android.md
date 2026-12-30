# The phone app

> [简体中文](../../zh-CN/user/android.md)

The phone app drives the vfox-plus on your PC from your phone. It is a native
Android app, named vfox+ on the phone: it is not a web page in a window. It draws
its own screens and calls the vfox-plus on your PC directly, so *Other devices*
must be turned on there. Links to other sites, such as the homepage of a plugin,
open in the browser of the phone.

## Install

Install the `.apk` of the latest GitHub release, as [Install](install.md#android)
describes. The phone app has the package name `dev.vfox.vfoxplus`, the same as the
earlier Android client, which showed the web interface in a window. The phone app
does not take over what that client kept, so once it has replaced that client you
pair the phone again. If Android refuses to install over that client, uninstall it
first.

## Pair the phone

The phone must reach the PC, on the same Wi-Fi or on another network route.

1. On the PC, open vfox-plus, go to *Settings → Other devices* and turn on
   *Other devices*. Confirm with **Allow** (允许).
2. Allow the port of other devices (8369 by default) in the firewall of the PC.
3. On the PC, tap **Show code** (显示二维码) next to *Pair a phone*. The PC shows a
   QR code and its link; **Copy link** (复制链接) copies the link.
4. On the phone, open vfox+. The pairing page has three ways to get the link, side by
   side.

   **Photo** (拍照) opens the camera in a viewfinder and reads the code live: point the
   camera at the code, inside the frame, and the app takes the link as soon as it sees
   it, with no tap. Android asks for the camera once. If you refuse, the app says
   *Camera access is off* and offers **Open settings** (打开设置), or a picture instead.
   A code that is no vfox+ link, such as a Wi-Fi code, is named *That code is not a
   pairing link.* and the camera goes on reading. If the code does not come into focus,
   or the camera cannot read it, tap **Take the photo** (拍摄) to read a photo of it. A
   phone without a camera that the app can use says *The camera is not available.*, and
   the picture and the pasted link are what is left.

   **Picture** (相册) chooses a picture of the code from the library of the phone.
   It can be any picture that the phone itself reads, such as a PNG, a JPEG or a HEIC
   picture.

   **Paste** (粘贴) pastes the link that you copied. Then tap **Connect** (连接). You can
   also type or paste the link into the field *Pairing link* (配对链接) and tap
   **Connect**.

   The camera, a photo and a picture need no **Connect**: the app checks the PC as soon
   as it reads the code.

5. The app checks the PC and shows *Trust this computer?* (信任这台电脑吗？) with the
   address that the link names and the SHA-256 fingerprint of the certificate of the PC.
   Check that the address is your PC's, and compare the fingerprint with the fingerprint
   that the PC shows in *Settings → Other devices*, in the *Certificate* (证书) row. When
   the phone is paired with another PC already, a line in red says that this is not that
   PC, and that pairing replaces it.
6. Only when the address is your PC's and the two fingerprints match, tap **Trust and
   pair** (信任并配对). The app
   saves the address and the fingerprint of the PC and, unless Android already trusts
   its certificate, pins it: from then on the app accepts that certificate only, and
   refuses any other one.

| The pairing page | The question that asks to trust the computer |
| --- | --- |
| ![The pairing page of the phone app, with the field for the pairing link and the buttons Paste, Photo and Picture](https://iili.io/Eqm2fbLM.png) | ![The question Trust this computer?, with the fingerprint of the certificate of the PC and the buttons Cancel and Trust and pair](https://iili.io/P6iXY3fb.png) |

The link works once and expires after five minutes. If the app says that the link is
invalid, already used or expired, make a new one on the PC. A link that the browser of the
phone opens instead, as it does when the camera app of the phone reads the code, pairs
nothing: the page says to paste it in the app, where it still works.

The deep link `vfoxplus://pair?link=…` opens the pairing page with the link filled in,
and checks the PC in the same way. It never pairs by itself: you still check the
address, compare the fingerprint and tap **Trust and pair**. A link that you did not
make yourself, one from a web page or a message, can open this question for any
computer: tap **Cancel** unless the address is your PC's.

## The four destinations

The bottom bar has four destinations, those of the desktop application: **Overview** (总览),
**Projects** (项目), **Toolchain** (工具链) and **Settings** (设置). While a task runs, waits or has
failed, a bar above them says so; tap it to open the list of the tasks. They show what the desktop
application shows, with the differences that
[What differs from the desktop application](#what-differs-from-the-desktop-application) lists.

| Overview | Projects | Toolchain | Settings |
| --- | --- | --- | --- |
| ![The overview of the phone app](https://iili.io/LkWwKWgC.png) | ![The projects in the phone app](https://iili.io/M8Nwo3fd.png) | ![The toolchain in the phone app](https://iili.io/tpwwyFMe.png) | ![The settings of the phone app](https://iili.io/mJdXT3D8.png) |

Where the computer, or a distribution, a container or a host of it, has no vfox, one that does not work or one
older than 1.1.1, the app offers **Install vfox** (安装 vfox) or **Update vfox** (更新 vfox), which the computer
carries out as [its application does](using.md#when-vfox-is-missing), where its vfox+ is new enough to.

**Overview** shows the version of vfox with a refresh button; **Activity** (进行中), the installations that
run with the stage that vfox is at (resolve, download, verify, unpack), on a **conveyor** (传送带), which
other work that runs replaces by itself with its own picture (an **orbit** 轨道仪表 for the version in use, a
**loom** 织机 for plugins, canal **locks** 船闸 for moving the versions, a **rhythm** 节拍 for an uninstall), with the
tasks that wait or run; **Needs attention** (待处理), the projects that miss versions, with **Install** (补齐),
the SDKs of the computer that vfox does not manage yet, with **View** (查看), which opens **SDKs on the
computer** (电脑上的 SDK): what other tools installed, by SDK, filtered by what installed them. Tap **Link**
(链接), or **Add and link** (添加并链接) where the plugin is not added yet, or select several and tap **Link N
selected** (链接所选); a folder that holds other programs too offers **Install with vfox** (用 vfox 安装) once its
plugin is added. Then the findings of the health check (the worst first, and the rest after
**Show all** 显示全部), each with what can be done about it, such as **Reinstall** (重装), **Adopt** (纳入) or **Unlink** (取消链接), and its details,
which say what changed. Each ends with a check mark, **Mark as read** (标为已读), for when you know: it leaves the list at
once, and the message that follows has **Undo** (撤销). **Mark all as read** (全部标为已读) marks every one that is new, and
**All notices** (全部通知) opens everything that has needed your attention, and what became of it, as [the desktop does](using.md#notices): the notices that are
new, read and resolved (未读、已读、已解决), each marked on the computer, so that a mark on the phone is a mark on the
computer and in the browser. Then **In use** (在用版本), a map of your projects, the versions that they use and the
plugins drawn as rivers, or the same as a **List** (列表): the global version of each SDK and the versions
that each project uses. Drag the map or the conveyor sideways to turn it, and tap a node of the map to open
what it stands for. Below them, **Terminals** (终端) lists the shells of the computer with whether vfox is
activated in each; open one for the command that activates it and tap **Copy** (复制). Clink also has **Get
clink_vfox.lua** (获取 clink_vfox.lua). **More shells** (更多终端) below them lists those that vfox works
with and that the computer lacks: **Download** (下载) opens the official page of one on the phone, and **Copy**
copies the command that installs it, to run on the computer. With a computer whose vfox+ is older, **Use the versions in a
terminal** (在终端中使用这些版本) says the same for the shell that you choose. While nothing runs,
**Recent tasks** (最近任务) lists the last three, and **All tasks** (全部任务) opens them all.

**Projects** lists the folders whose `.vfox.toml` names the versions that they use, which you add on
the computer; **Add project** (添加项目) offers those of its development containers. The page of a
project shows each version that its file asks for and what puts it right: **Install** (安装), **Use**
(使用) an installed version that the name stands for, or **Install missing** (补齐缺失) for all that
installing puts right. **Add tool** (添加工具) pins an installed version of a plugin in the project,
**Remove from project** (从项目中移除), in the menu of a tool, takes it out again, and
the refresh button reads the file again. **Remove from list** (从列表移除) forgets a project that was
added, at once and without asking; its files stay, and **Undo** (撤销) in the message that follows puts it back.

**Toolchain** lists the plugins that you have installed, with their current versions, and searches
them; **Update all** (全部更新) updates them, and **Add plugin** (添加插件) opens the plugin registry.
Search the registry, filter it with **All** (全部), **Official** (官方) or **Community** (社区), and tap
**Add** (添加) on a plugin; each card has a **Homepage** (主页) button, which opens the homepage in
the browser. **Add from source** (从来源添加) adds a plugin from a source URL (*Source URL*, 来源地址),
with an optional alias. Under **Upload & add** (上传并添加) in the same dialog, **Choose a file**
(选择文件) opens the file picker of the phone: choose a `.zip` archive or a `.lua` script of up to
32 MiB, and the app sends it to the PC, which adds the plugin from it, with the alias that you typed.
Any other file is refused at once.

Open a plugin to see its page. **Add version** (添加版本) downloads one, **Link one on this
computer…** (链接本机已有…) takes an SDK that is already on the PC under vfox-plus, and **Install by
name…** (按名称安装…) installs a version that the list of downloads does not show. A plugin that can
look for the SDKs of the PC lists those that it finds under **Found on this computer** (本机发现),
each with **Link** (链接), and those that other tools installed besides. The tab **Versions** (版本) lists the installed versions, with the tags
**Global** (全局), the project that uses one, **Linked** (链接) or the version that one copies; each
offers **Use globally** (设为全局), **Reinstall** (重装), **Name alias** (命名别名) and **Uninstall**
(卸载). The tab **Options** (选项), which appears when the plugin has options, holds **Plugin
variables** (插件变量), each with **Change** (更改), **Version files** (版本文件), **Aliases** (别名),
each with **Remove alias** (删除别名), **Notes** (须知) and **Documentation** (文档). Downloading a
version searches those that can be installed, filtered by the chips above the list, with
**Install** (安装) or **Install and use** (安装并使用).

The list of the tasks shows the changes that the PC runs as tasks, with their states. Tap a task to
open its output, then use **Cancel** (取消), **Retry** (重试), **Full log** (完整日志) or **Copy log**
(复制日志). **Clear finished** (清除已完成) forgets the finished tasks. When a task that was queued or
running finishes, a message says so, with **View** (查看): not a success while you see the list of the
tasks, nor a failure that the bar says. The message of a failure stays until you close it.

A dialog that sends what you typed (installing by name, linking a folder, naming an alias,
adding a plugin, changing a value of the configuration or a variable) stays open until the
PC accepts it. A PC that refuses says why under the first field, and the dialog keeps what
you typed. The app says the reason in its own language; a reason that it does not know, as
one that vfox gives, is in the words of the PC, which are English. A change that the PC
refuses without a dialog says why in a message, in the same way. A dialog also closes when it no longer belongs to what the phone shows: when
the environment that it was opened for is gone, when the phone pairs with another PC, or when
the PC stops accepting the phone.

Most changes that can be taken back do not ask first: they happen at once and the message that follows has **Undo**
(撤销), for as long as what they changed is as they left it. This holds for **Mark as read**, **Remove from list**,
**Remove alias** (删除别名), **Remove from project** where a version of the tool is in effect, giving up the global version
of a plugin, ignoring a finding of the health check and **Reset** (重置) of a vfox config value that had one. Nothing that
deletes files is among them.

Uninstalling a version and removing a plugin ask first, and name what goes: the plugin, with
its version for an uninstall, which says that the files are deleted, or, for the version in use, that vfox
switches to another installed version, if there is one; and for a plugin, how many installed versions
are deleted with it. A version for which a task waits or runs shows a spinner in place of its
actions, and the list of the versions to download shows how far an installation has come, with a
button that cancels it.

| The page of a plugin | Adding a plugin | The tasks |
| --- | --- | --- |
| ![The page of nodejs, with its installed versions](https://iili.io/RX3PYyTp.png) | ![The dialog that adds a plugin from a source or a file](https://iili.io/qEBTKeTx.png) | ![The list of the tasks](https://iili.io/c2zwtWoA.png) |

**Settings** has these sections, from the top:

- **This phone** (这台手机): *Connected to* (已连接到) the address of the PC, with
  **Disconnect** (断开连接), and **Pair a new link** (配对新链接).
- **Connections** (连接): the **Other devices** (其他设备) switch. Turning it on asks
  *Allow other devices?* (允许其他设备？) with **Allow** (允许). Turning it off asks
  *Stop other devices?* (停止其他设备的访问？) with **Stop** (停止): this phone loses its
  connection, and so does every device that was paired, which must pair again. Then come
  the **Port** (端口) field, **Pair a phone** (配对手机) with **Show code**
  (显示二维码), which shows the QR code of a pairing link for another device,
  **Lightweight mode** (轻量模式), and **Quit vfox+** (退出 vfox+). Quitting asks for a
  confirmation with **Quit** (退出); it ends vfox-plus on the PC, disconnects every device,
  and cancels the tasks that run.

  Another port asks *Use port 9000?* (改用端口 9000？) when you press Enter or leave the
  field: this phone and every paired device must pair again, with a new link. Tap **Change
  port** (更改端口) to go on, and the phone shows the pairing page once the PC has changed
  the port. A port that the PC cannot use, such as one that another program holds, is
  refused: the field says why and holds the port of the PC again. The range of the ports,
  1024 to 65535, is said only when what you typed is not one.
- **Paired devices** (已配对设备): the devices that are paired with the PC, each with where it paired from, when it paired
  and was last seen, and the device that invited it; this phone is marked *This phone* (这台手机). **Revoke** (撤销) asks
  *Revoke this device?* (撤销这台设备？) first, ends that device at once and every device that it invited, and says
  *… was revoked.* Revoking this phone, or a device that invited it, ends the connection of this phone: pair again with a
  new link. The section is left out while the list is read, and where the vfox+ of the PC is too old to have one; if the
  list cannot be read, it says so with **Retry** (重试). It is the same list as
  [on the PC](remote.md#paired-devices).
- **Application** (应用): **vfox executable** (vfox 可执行文件), **Application language**
  (应用语言), which the PC keeps, and **Interface language** (界面语言), which changes only
  the screens of this phone. Both offer *system* (跟随系统), *English* and *简体中文*. Then
  come **Environment variables** (环境变量), one `KEY=value` per line. The vfox executable and
  the environment variables choose the program that vfox-plus runs on the PC, so the app shows
  them as the PC has them, with *Change this on the computer.* (请在电脑上修改。), and only the
  settings of vfox-plus on the PC change them (see [Other devices](remote.md#other-devices)).
  Where the PC chose no vfox, the app says *Detected automatically* (自动检测), and where it
  has no variables, *None* (无). The mirror of a plugin is still set from the phone, in the
  options of the plugin.
- **vfox config** (vfox 配置): the settings of vfox on the PC. Open the **Actions** (操作)
  menu of one and choose **Edit** (修改) to change it, or **Reset** (重置) to remove it.
- **About** (关于): **Open-source licenses** (开源许可) opens the licenses of what the app is built
  from: the Go modules and the standard library, the ported code, the icons, and the Java and
  Kotlin libraries of Android, such as AndroidX, CameraX and ZXing. The field *Search licenses* (搜索许可证) finds the
  notices that have the word, in their title or their text, and opens them; without a match it says *Nothing matches “…”.*
  Tap a work to open or close its notice.

The app follows the dark theme of the phone, and its text size and motion follow the
system's settings.

| The pairing page in the dark theme | The overview in the dark theme |
| --- | --- |
| ![The pairing page of the phone app in the dark theme](https://iili.io/qh9XXvKE.png) | ![The overview of the phone app in the dark theme](https://iili.io/LxRBuYAE.png) |

## Search and commands

The **Search** (搜索) button at the top of each destination opens the command palette, the one of
the desktop application: type to find a page, an installed SDK, a project or a plugin of the
registry, and tap the entry to go there. The words of a query ask for an action: *use go 1.22*
switches the version in use, *install java 21* opens the versions of Java to download, searched
for 21, *add zig* adds the plugin, and *open app* opens the project. The palette lists the SDKs,
projects and plugins of the PC that the phone shows, and no *use* or *add* where its vfox is too
old to change anything. With a keyboard attached to the phone, **Ctrl+K** opens and closes the
palette, ↑ and ↓ choose an entry, **Enter** runs it and **Esc** closes it.

## When the phone cannot reach the PC

If the phone loses the PC, the app keeps trying. A PC that refuses the connection, or whose
address does not answer, is given up on within about ten seconds. A connection that was open and
goes silent without a word, as when the Wi-Fi drops, the PC sleeps or vfox+ hangs, is given up on
after about a minute. Then a strip at the top says *The computer did not answer. Check the network,
and that vfox+ runs on the computer.* and offers **Retry** (重试).

If the session has ended, the pairing page shows *This phone must pair again* (需要重新配对).
That happens after vfox-plus on the PC restarts, after *Other devices* is turned off, after the
phone is revoked on the PC, and when the session of 24 hours expires. A phone that you use does not
let it expire: the app renews the session each time it starts or comes back to the foreground, and
every six hours while it stays open, so a phone that you open once a day stays paired. A vfox-plus
that is older than the app cannot renew a session, which then ends after a day, so keep the two at
one version. A phone that the app was restored to from a backup must pair again too,
such as a new one: a backup holds the saved PC, but nothing that signs in. Copy the new link on the
PC, then on the pairing page tap **Paste** (粘贴) and **Connect** (连接).

If the certificate of the PC has changed, the app refuses to connect and shows *The
computer's certificate changed* (电脑的证书已经改变). Before you pair again, compare the
fingerprint in the settings of the PC, as in step 5.

## What differs from the desktop application

- **Projects** are added on the computer, but for the folders of its development containers, and the
  phone cannot copy an install path.
- **Terminals** are activated on the computer: the phone copies what activates them.
- **Groups of projects, the editor, `vfox exec` and the backup of the settings** are in the desktop
  application. The web interface has them too, except the editor and **Open terminal here**. The phone app has
  none of them, and no *What's new* for an update.
- **The install plan** is in the phone app too: **Plan** in the header of the registry, and **Preview a plan** in the
  command palette (Ctrl+K). The icon on a plugin card picks it for the plan; **Apply** queues the commands on the computer as one run,
  with **Cancel** until they have run and **Undo** once they have.
- **SSH hosts** are added, edited and removed on the PC; the phone connects to them. If OpenSSH
  needs a password or verification code, the prompt appears on the PC; the answer is not sent to
  the phone.
- **The certificate, the public address and the public tunnel** are set on the PC only.
- **Disconnect** forgets the PC on this phone only. The PC keeps the session until it
  expires, after 24 hours, unless you revoke the phone there (*Settings → Other devices → Paired
  devices*, where the phone is listed as a phone, with its model, such as *Pixel 9*); the PC does not
  revoke it by itself.
